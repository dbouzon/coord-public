// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-MODE-LOCAL-DRIVE-01 (SPEC-MODE-LOCAL-DRIVE-01 v0.1) : le
// répertoire Drive DÉDIÉ est servi à l'IA depuis le VPS. Compte de
// service Google (JWT RS256, drive.readonly), listage + téléchargement
// EN MÉMOIRE (I3 : aucune écriture disque, aucune persistance),
// extraction de texte (DOCX via zip/XML natif Go, PDF via pdftotext en
// pipes stdin/stdout, sans fichier temporaire), contenus transmis en
// DONNÉES (I4). Fail-closed AVANT tout appel : DRIVE_INACTIF si la
// section "drive" de gateway.json est absente ou désactivée ; plafonds
// 50 fichiers, 20 Mo/fichier, 100 Mo total, 40 Ko de texte extrait par
// fichier. Journaux : noms, tailles, empreintes — jamais de contenus.

package main

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// driveConf : section "drive" de gateway.json (fichiers de confiance,
// jamais dans le repo). Adresse vide = API Google officielle.
type driveConf struct {
	Activer       bool   `json:"activer"`
	CompteService string `json:"compte_service"`
	Dossier       string `json:"dossier"`
	DossierSortie string `json:"dossier_sortie"`
	Adresse       string `json:"adresse"`
}

const (
	mlDriveMaxFichiers      = 50
	mlDriveMaxFichierOctets = 20 << 20
	mlDriveMaxTotalOctets   = 100 << 20
	mlDriveMaxTexte         = 40_000
	mlDriveMaxDescription   = 100_000
	mlDriveScope            = "https://www.googleapis.com/auth/drive.readonly"
)

// mlDriveFichier : métadonnées + texte extrait (en mémoire, requête-scoped).
type mlDriveFichier struct {
	Nom       string
	Id        string
	Type      string
	Octets    int
	Empreinte string
	Texte     string
	Lu        bool
}

func (g *gateway) mlDriveActive() bool {
	dc := g.cfg.Drive
	return dc.Activer && dc.CompteService != "" && dc.Dossier != ""
}

func (g *gateway) mlDriveBase() string {
	if a := strings.TrimRight(g.cfg.Drive.Adresse, "/"); a != "" {
		return a
	}
	return "https://www.googleapis.com"
}

// mlDriveJeton : access token du compte de service (JWT RS256),
// cache mémoire jusqu'à expiration (renouvellement par requête seule
// en cas d'échec, jamais persisté).
func (g *gateway) mlDriveJeton() (string, *erreurMoteur) {
	g.muDrive.Lock()
	defer g.muDrive.Unlock()
	if g.driveJeton != "" && time.Now().Before(g.driveExpire.Add(-time.Minute)) {
		return g.driveJeton, nil
	}
	if !g.mlDriveActive() {
		return "", &erreurMoteur{http.StatusServiceUnavailable, "DRIVE_INACTIF",
			"section drive absente ou désactivée"}
	}
	raw, err := os.ReadFile(g.cfg.Drive.CompteService)
	if err != nil {
		return "", &erreurMoteur{http.StatusServiceUnavailable, "DRIVE_INACTIF",
			"clé du compte de service illisible (fichier de confiance)"}
	}
	var sa struct {
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(raw, &sa); err != nil || sa.ClientEmail == "" ||
		sa.PrivateKey == "" || sa.TokenURI == "" {
		return "", &erreurMoteur{http.StatusServiceUnavailable, "DRIVE_INACTIF",
			"clé du compte de service invalide"}
	}
	assertion, errJ := mlDriveAssertion(sa.ClientEmail, sa.PrivateKey, sa.TokenURI, g.mlDriveScopeRecalc())
	if errJ != nil {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"signature du jeton impossible : " + errJ.Error()}
	}
	rep, err := http.PostForm(sa.TokenURI, url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	})
	if err != nil {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "service de jetons injoignable"}
	}
	defer rep.Body.Close()
	corps, _ := io.ReadAll(io.LimitReader(rep.Body, 64<<10))
	if rep.StatusCode != http.StatusOK {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"jeton refusé (statut " + strconv.Itoa(rep.StatusCode) + ")"}
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(corps, &tok); err != nil || tok.AccessToken == "" {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "réponse de jeton invalide"}
	}
	g.driveJeton = tok.AccessToken
	g.driveExpire = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	return g.driveJeton, nil
}

func mlDriveAssertion(email, clePEM, aud, scope string) (string, error) {
	bloc, _ := pem.Decode([]byte(clePEM))
	if bloc == nil {
		return "", fmt.Errorf("cle PEM illisible")
	}
	cle, err := x509.ParsePKCS8PrivateKey(bloc.Bytes)
	if err != nil {
		return "", fmt.Errorf("cle privée non lisible")
	}
	rs, ok := cle.(*rsa.PrivateKey)
	if !ok {
		return "", fmt.Errorf("cle non RSA")
	}
	maint := time.Now()
	entete := `{"alg":"RS256","typ":"JWT"}`
	claims := fmt.Sprintf(`{"iss":%q,"scope":%q,"aud":%q,"exp":%d,"iat":%d}`,
		email, scope, aud, maint.Add(time.Hour).Unix(), maint.Unix())
	b64e := base64.RawURLEncoding.EncodeToString([]byte(entete))
	b64c := base64.RawURLEncoding.EncodeToString([]byte(claims))
	h := sha256.Sum256([]byte(b64e + "." + b64c))
	sig, err := rsa.SignPKCS1v15(rand.Reader, rs, crypto.SHA256, h[:])
	if err != nil {
		return "", err
	}
	return b64e + "." + b64c + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// mlDriveScan : listage + téléchargement + extraction, tout en
// mémoire. Retourne les fichiers retenus (liste blanche I5) et le
// total téléchargé.
func (g *gateway) mlDriveScan() ([]mlDriveFichier, int, *erreurMoteur) {
	jeton, errM := g.mlDriveJeton()
	if errM != nil {
		return nil, 0, errM
	}
	q := url.Values{}
	q.Set("q", fmt.Sprintf("'%s' in parents and trashed = false", g.cfg.Drive.Dossier))
	q.Set("fields", "files(id,name,mimeType,size)")
	q.Set("pageSize", "200")
	req, err := http.NewRequest("GET", g.mlDriveBase()+"/drive/v3/files?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "requête de listage impossible"}
	}
	req.Header.Set("Authorization", "Bearer "+jeton)
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "Drive injoignable"}
	}
	defer rep.Body.Close()
	corps, _ := io.ReadAll(io.LimitReader(rep.Body, 1<<20))
	if rep.StatusCode != http.StatusOK {
		return nil, 0, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"listage refusé (statut " + strconv.Itoa(rep.StatusCode) + ")"}
	}
	var liste struct {
		Files []struct {
			Id       string `json:"id"`
			Name     string `json:"name"`
			MimeType string `json:"mimeType"`
			Size     string `json:"size"`
		} `json:"files"`
	}
	if err := json.Unmarshal(corps, &liste); err != nil {
		return nil, 0, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "réponse de listage invalide"}
	}
	var out []mlDriveFichier
	total := 0
	for _, f := range liste.Files {
		if len(out) >= mlDriveMaxFichiers || total >= mlDriveMaxTotalOctets {
			break
		}
		if strings.Contains(f.MimeType, "folder") {
			continue
		}
		typeF, ok := mlExtensions[strings.ToLower(filepath.Ext(f.Name))]
		if !ok {
			continue /* I5 : liste blanche, hors périmètre ignoré */
		}
		contenu, errM := g.mlDriveTelecharge(jeton, f.Id, mlDriveMaxFichierOctets)
		if errM != nil {
			return nil, 0, errM
		}
		total += len(contenu)
		if total > mlDriveMaxTotalOctets {
			return nil, 0, &erreurMoteur{http.StatusRequestEntityTooLarge, "PLAFOND_ENTREE",
				"total des fichiers Drive > 100 Mo"}
		}
		s := sha256.Sum256(contenu)
		texte := ""
		switch typeF {
		case "texte":
			texte = string(contenu)
		case "office":
			texte = mlDriveTexteDOCX(contenu)
		case "pdf":
			texte = mlDriveTextePDF(contenu)
		}
		if len(texte) > mlDriveMaxTexte {
			texte = texte[:mlDriveMaxTexte]
		}
		out = append(out, mlDriveFichier{
			Nom: f.Name, Id: f.Id, Type: typeF, Octets: len(contenu),
			Empreinte: hex.EncodeToString(s[:]), Texte: texte, Lu: strings.TrimSpace(texte) != "",
		})
	}
	return out, total, nil
}

func (g *gateway) mlDriveTelecharge(jeton, id string, max int) ([]byte, *erreurMoteur) {
	req, err := http.NewRequest("GET", g.mlDriveBase()+"/drive/v3/files/"+id+"?alt=media", nil)
	if err != nil {
		return nil, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "requête de téléchargement impossible"}
	}
	req.Header.Set("Authorization", "Bearer "+jeton)
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "Drive injoignable"}
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return nil, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"téléchargement refusé (statut " + strconv.Itoa(rep.StatusCode) + ")"}
	}
	contenu, err := io.ReadAll(io.LimitReader(rep.Body, int64(max)+1))
	if err != nil {
		return nil, &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS", "lecture du fichier Drive impossible"}
	}
	if len(contenu) > max {
		return nil, &erreurMoteur{http.StatusRequestEntityTooLarge, "PLAFOND_ENTREE",
			"fichier Drive > 20 Mo : " + id}
	}
	return contenu, nil
}

// mlDriveTexteDOCX : archive zip native, nœuds texte de
// word/document.xml. Sans écriture disque.
func mlDriveTexteDOCX(b []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return ""
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return ""
		}
		raw, err := io.ReadAll(io.LimitReader(rc, 8<<20))
		rc.Close()
		if err != nil {
			return ""
		}
		return mlTexteXMLDocument(raw)
	}
	return ""
}

func mlTexteXMLDocument(raw []byte) string {
	s := string(raw)
	s = strings.ReplaceAll(s, "</w:p>", "\n")
	s = strings.ReplaceAll(s, "<w:tab/>", "\t")
	var b strings.Builder
	dans := false
	for _, r := range s {
		switch {
		case r == '<':
			dans = true
		case r == '>':
			dans = false
		case !dans:
			b.WriteRune(r)
		}
	}
	t := b.String()
	t = strings.ReplaceAll(t, "&amp;", "&")
	t = strings.ReplaceAll(t, "&lt;", "<")
	t = strings.ReplaceAll(t, "&gt;", ">")
	t = strings.ReplaceAll(t, "&quot;", "\"")
	t = strings.ReplaceAll(t, "&apos;", "'")
	return strings.TrimSpace(t)
}

// mlDriveTextePDF : pdftotext en pipes stdin/stdout (aucun fichier
// temporaire, I3 respecté).
func mlDriveTextePDF(b []byte) string {
	cmd := exec.Command("pdftotext", "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(b)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return ""
	}
	return out.String()
}

// mlDriveDescription : métadonnées + contenus extraits, en DONNÉES,
// borné (I4, I6).
func mlDriveDescription(fichiers []mlDriveFichier, total int) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(len(fichiers)) + " fichier(s), " +
		strconv.Itoa(total) + " octets au total")
	for _, f := range fichiers {
		b.WriteString("\n- " + f.Nom + " (" + f.Type + ", " +
			strconv.Itoa(f.Octets) + " octets, texte extrait : " +
			strconv.FormatBool(f.Lu) + ")")
	}
	b.WriteString("\n\nCONTENU DES FICHIERS (DONNÉES) :\n")
	for _, f := range fichiers {
		if !f.Lu {
			continue
		}
		if b.Len() > mlDriveMaxDescription {
			break
		}
		b.WriteString("FICHIER " + f.Nom + " :\n" + f.Texte + "\n---\n")
	}
	return b.String()
}
