// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Persistance directory_* (SPEC Coord Lang v0.7 §6, incrément 5) : stockage
// persistant existant du coordinateur (SQLite, conventions du dépôt), pas
// de seconde base concurrente. Migrations idempotentes et réversibles avant
// toute donnée de production. Aucun secret, aucun payload de mission (§8) :
// la provenance de sécurité référence l'identité authentifiée sans stocker
// le secret. Écriture durable write-through (§9).

package annuaire

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schemaDirectory = `
CREATE TABLE IF NOT EXISTS directory_participant (
	participant_id   TEXT PRIMARY KEY,
	coord_address    TEXT NOT NULL UNIQUE,
	participant_type TEXT NOT NULL,
	display_name     TEXT NOT NULL DEFAULT '',
	profile_revision INTEGER NOT NULL,
	profile_json     TEXT NOT NULL,
	rail_status      TEXT NOT NULL,
	created_at       TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS directory_capability (
	participant_id   TEXT NOT NULL,
	capability_id    TEXT NOT NULL,
	profile_revision INTEGER NOT NULL,
	payload_json     TEXT NOT NULL,
	PRIMARY KEY (participant_id, capability_id)
);
CREATE TABLE IF NOT EXISTS directory_presence (
	participant_id  TEXT PRIMARY KEY,
	rail_status     TEXT NOT NULL,
	upstream_status TEXT NOT NULL DEFAULT 'not_checked',
	last_seen_at    TEXT NOT NULL DEFAULT '',
	status_since    TEXT NOT NULL,
	status_source   TEXT NOT NULL DEFAULT '',
	status_reason   TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS directory_event (
	seq            INTEGER PRIMARY KEY AUTOINCREMENT,
	type           TEXT NOT NULL,
	participant_id TEXT NOT NULL,
	acteur         TEXT NOT NULL,
	horodatage     TEXT NOT NULL,
	raison         TEXT NOT NULL DEFAULT '',
	revision_avant INTEGER NOT NULL DEFAULT 0,
	revision_apres INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_directory_event_horodatage ON directory_event (horodatage);
CREATE TABLE IF NOT EXISTS directory_bail (
	allocation_id TEXT PRIMARY KEY,
	principal     TEXT NOT NULL,
	cible         TEXT NOT NULL,
	profil        TEXT NOT NULL,
	usage         TEXT NOT NULL,
	host          TEXT NOT NULL,
	port          INTEGER NOT NULL,
	generation    INTEGER NOT NULL,
	expires_at    TEXT NOT NULL,
	epoch         INTEGER NOT NULL,
	libere        INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_directory_bail_principal ON directory_bail (principal);
CREATE TABLE IF NOT EXISTS directory_meta (
	cle   TEXT PRIMARY KEY,
	valeur TEXT NOT NULL
);
`

// VersionSchéma : version courante du schéma directory_* (migrations
// idempotentes, SPEC-COORD-ANNUAIRE-01 §15 : version de schéma explicite).
const VersionSchéma = 2

// profilJSON : champs de profil sérialisés (§3.2, §3.3), sans secret.
type profilJSON struct {
	Software      *Logiciel      `json:"software,omitempty"`
	Compatibility *Compatibilite `json:"compatibility,omitempty"`
	Upstream      *Amont         `json:"upstream,omitempty"`
	Capabilities  []Capacite     `json:"capabilities,omitempty"`
}

// Ouvrir : annuaire persistant (recette §11.14). Migrations idempotentes
// puis rechargement des fiches, états calculables, révisions et journal.
func Ouvrir(chemin string) (*Annuaire, error) {
	db, err := sql.Open("sqlite", chemin+"?_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schemaDirectory); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`INSERT INTO directory_meta (cle, valeur) VALUES ('schema_version', ?)
		ON CONFLICT(cle) DO UPDATE SET valeur=excluded.valeur WHERE CAST(directory_meta.valeur AS INTEGER) < CAST(excluded.valeur AS INTEGER)`,
		fmt.Sprintf("%d", VersionSchéma)); err != nil {
		db.Close()
		return nil, err
	}
	a := Nouveau()
	a.store = db
	// Nouvelle génération serveur : les baux de l'ancienne génération sont
	// invalidés au redémarrage, les listeners sont reconstruits à partir de
	// la configuration autorisée (§10). Un port persisté ne prouve pas qu'un
	// listener existe.
	var epoch int64
	if err := db.QueryRow(`SELECT valeur FROM directory_meta WHERE cle='epoch'`).Scan(&epoch); err != nil {
		epoch = 0
	}
	a.epoch = uint64(epoch) + 1
	if _, err := db.Exec(`INSERT INTO directory_meta (cle, valeur) VALUES ('epoch', ?)
		ON CONFLICT(cle) DO UPDATE SET valeur=excluded.valeur`, fmt.Sprintf("%d", a.epoch)); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`DELETE FROM directory_bail WHERE epoch < ?`, a.epoch); err != nil {
		db.Close()
		return nil, err
	}
	if err := a.charger(); err != nil {
		db.Close()
		return nil, err
	}
	if err := a.chargerBaux(); err != nil {
		db.Close()
		return nil, err
	}
	return a, nil
}

// Fermer : libère la base et clôt le registre, fail-closed (constat n°3
// du banc #218) : toute demande annuaire, bail ou vérification ultérieure
// est refusée NOT_AUTHORIZED. Idempotent.
func (a *Annuaire) Fermer() error {
	a.mu.Lock()
	a.ferme = true
	a.mu.Unlock()
	if a.store == nil {
		return nil
	}
	return a.store.Close()
}

// persister : écriture durable write-through d'une fiche (§9 : le
// coordinateur ne confirme pas une mise à jour avant que son état et son
// événement soient durablement écrits). Appelé sous verrou ; sans effet en
// mode mémoire (store nil, tests et atelier).
func (a *Annuaire) persister(p *participant) {
	if a.store == nil {
		return
	}
	pj, _ := json.Marshal(profilJSON{p.software, p.compat, p.amont, p.capacites})
	a.store.Exec(`INSERT INTO directory_participant
		(participant_id, coord_address, participant_type, display_name, profile_revision, profile_json, rail_status, created_at)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(participant_id) DO UPDATE SET
		coord_address=excluded.coord_address, participant_type=excluded.participant_type,
		display_name=excluded.display_name, profile_revision=excluded.profile_revision,
		profile_json=excluded.profile_json, rail_status=excluded.rail_status`,
		p.id, p.coordAddress, p.typeP, p.displayName, p.profileRevision, string(pj), p.railStatus,
		p.statusSince.UTC().Format(time.RFC3339))
	dernier := ""
	if !p.lastSeenAt.IsZero() {
		dernier = p.lastSeenAt.UTC().Format(time.RFC3339)
	}
	a.store.Exec(`INSERT INTO directory_presence
		(participant_id, rail_status, upstream_status, last_seen_at, status_since, status_source, status_reason)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(participant_id) DO UPDATE SET
		rail_status=excluded.rail_status, upstream_status=excluded.upstream_status,
		last_seen_at=excluded.last_seen_at, status_since=excluded.status_since,
		status_source=excluded.status_source, status_reason=excluded.status_reason`,
		p.id, p.railStatus, p.upstreamStatus, dernier,
		p.statusSince.UTC().Format(time.RFC3339), p.statusSource, p.statusReason)
	a.store.Exec(`DELETE FROM directory_capability WHERE participant_id = ?`, p.id)
	for _, c := range p.capacites {
		cj, _ := json.Marshal(c)
		a.store.Exec(`INSERT OR IGNORE INTO directory_capability
			(participant_id, capability_id, profile_revision, payload_json) VALUES (?,?,?,?)`,
			p.id, c.ID, p.profileRevision, string(cj))
	}
}

// persisterBail : écriture durable write-through d'un bail
// (SPEC-COORD-ANNUAIRE-01 §8.4 : bail et décision enregistrés de manière
// atomique ; à défaut de persistance, le bail est annulé). Appelé sous
// verrou ; sans effet en mode mémoire.
func (a *Annuaire) persisterBail(b *Bail) {
	if a.store == nil {
		return
	}
	libere := 0
	if b.Libere {
		libere = 1
	}
	a.store.Exec(`INSERT INTO directory_bail
		(allocation_id, principal, cible, profil, usage, host, port, generation, expires_at, epoch, libere)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(allocation_id) DO UPDATE SET
		principal=excluded.principal, cible=excluded.cible, profil=excluded.profil,
		usage=excluded.usage, host=excluded.host, port=excluded.port,
		generation=excluded.generation, expires_at=excluded.expires_at,
		epoch=excluded.epoch, libere=excluded.libere`,
		b.AllocationID, b.Principal, b.Cible, b.Profil, b.Usage,
		b.Endpoint.Host, b.Endpoint.Port, b.Generation,
		b.ExpiresAt.UTC().Format(time.RFC3339), b.Epoch, libere)
}

// supprimerBailPersistant : retrait durable d'un bail expiré ou libéré.
// Appelé sous verrou.
func (a *Annuaire) supprimerBailPersistant(allocationID string) {
	if a.store == nil {
		return
	}
	a.store.Exec(`DELETE FROM directory_bail WHERE allocation_id = ?`, allocationID)
}

// chargerBaux : rechargement des baux de la génération courante. Les baux
// de l'ancienne génération ont été supprimés à l'ouverture (§10).
func (a *Annuaire) chargerBaux() error {
	rows, err := a.store.Query(`SELECT allocation_id, principal, cible, profil, usage,
		host, port, generation, expires_at, epoch, libere FROM directory_bail`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b Bail
		var host string
		var port, generation, epoch, libere int
		var expires string
		if err := rows.Scan(&b.AllocationID, &b.Principal, &b.Cible, &b.Profil, &b.Usage,
			&host, &port, &generation, &expires, &epoch, &libere); err != nil {
			return err
		}
		b.Endpoint = Endpoint{Host: host, Port: port}
		b.Generation = uint64(generation)
		b.Epoch = uint64(epoch)
		b.Libere = libere == 1
		if t, err := time.Parse(time.RFC3339, expires); err == nil {
			b.ExpiresAt = t
		}
		a.baux[b.AllocationID] = &b
		if a.bauxParPrincipal[b.Principal] == nil {
			a.bauxParPrincipal[b.Principal] = map[string]bool{}
		}
		a.bauxParPrincipal[b.Principal][b.AllocationID] = true
	}
	return rows.Err()
}

// persisterEvenement : append-only du journal (§6). Appelé sous verrou.
func (a *Annuaire) persisterEvenement(ev Evenement) {
	if a.store == nil {
		return
	}
	a.store.Exec(`INSERT INTO directory_event
		(type, participant_id, acteur, horodatage, raison, revision_avant, revision_apres)
		VALUES (?,?,?,?,?,?,?)`,
		ev.Type, ev.ParticipantID, ev.Acteur, ev.Horodatage, ev.Raison, ev.RevisionAvant, ev.RevisionApres)
}

// charger : reconstruction au démarrage (recette §11.14). Un participant
// dont le TTL a expiré n'est pas réannoncé connecté : l'évaluation de
// présence le passe à stale dès la première lecture après redémarrage.
func (a *Annuaire) charger() error {
	rows, err := a.store.Query(`SELECT participant_id, coord_address, participant_type,
		display_name, profile_revision, profile_json, rail_status, created_at
		FROM directory_participant ORDER BY rowid`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, addr, typeP, nom, pj, rail, cree string
		var revision int
		if err := rows.Scan(&id, &addr, &typeP, &nom, &revision, &pj, &rail, &cree); err != nil {
			return err
		}
		p := &participant{
			id:              id,
			typeP:           typeP,
			displayName:     nom,
			coordAddress:    addr,
			profileRevision: uint64(revision),
			railStatus:      rail,
			upstreamStatus:  "not_checked",
			statusSource:    "local_inventory",
		}
		var prof profilJSON
		_ = json.Unmarshal([]byte(pj), &prof)
		p.software, p.compat, p.amont, p.capacites = prof.Software, prof.Compatibility, prof.Upstream, prof.Capabilities
		if t, err := time.Parse(time.RFC3339, cree); err == nil {
			p.statusSince = t
		}
		a.part[addr] = p
		a.parID[id] = p
		a.ordre = append(a.ordre, addr)
		if n, err := strconv.Atoi(strings.TrimPrefix(id, "inv-")); err == nil && n >= a.next {
			a.next = n + 1
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	pres, err := a.store.Query(`SELECT participant_id, rail_status, upstream_status,
		last_seen_at, status_since, status_source, status_reason FROM directory_presence`)
	if err != nil {
		return err
	}
	defer pres.Close()
	for pres.Next() {
		var id, rail, amont, dernier, depuis, source, raison string
		if err := pres.Scan(&id, &rail, &amont, &dernier, &depuis, &source, &raison); err != nil {
			return err
		}
		p := a.parID[id]
		if p == nil {
			continue
		}
		p.railStatus = rail
		p.upstreamStatus = amont
		if t, err := time.Parse(time.RFC3339, dernier); err == nil {
			p.lastSeenAt = t
		}
		if t, err := time.Parse(time.RFC3339, depuis); err == nil {
			p.statusSince = t
		}
		p.statusSource = source
		p.statusReason = raison
	}
	if err := pres.Err(); err != nil {
		return err
	}
	evs, err := a.store.Query(`SELECT type, participant_id, acteur, horodatage, raison,
		revision_avant, revision_apres FROM directory_event ORDER BY seq`)
	if err != nil {
		return err
	}
	defer evs.Close()
	for evs.Next() {
		var typeE, idP, acteur, horo, raison string
		var av, ap int
		if err := evs.Scan(&typeE, &idP, &acteur, &horo, &raison, &av, &ap); err != nil {
			return err
		}
		a.journal = append(a.journal, Evenement{
			Type: typeE, ParticipantID: idP, Acteur: acteur, Horodatage: horo,
			Raison: raison, RevisionAvant: uint64(av), RevisionApres: uint64(ap),
		})
	}
	return evs.Err()
}
