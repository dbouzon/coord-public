# coord-a2a v1.1 « Raccord » — notes de release

**Date :** 15 décembre 2026. **Statut :** fusionné sur main (PR #32, merge a242beae, tête vérifiée 67c04a37).
**Spécification :** SPEC-COORD-A2A-RACCORD-01 v0.6 candidate (arbitrages du pilote du 15/12/2026 intégrés). La spécification A2A COORD v1.0 figée reste intacte et fonctionnelle.

## Ce qu'apporte cette release

Le rail A2A de COORD gagne sa couche de raccord durcie, conforme aux arbitrages D-1/D-2/D-3 du pilote :

- **Limites chiffrées (§2.9)** : délai d'appel 30 s, redirections 3xx REFUSÉES (REDIRECTION_REFUSEE), réponses plafonnées à 1 MiB sans troncature silencieuse (REPONSE_TROP_GRANDE).
- **Phases d'émission (§4.3)** : réservation durable AVANT le réseau (RESERVATION_OUVERTE), émission consignée au moment exact de l'émission (APPEL_EMIS) ; après crash, diagnostic exact remonté au pilote, résolution pilote uniquement, aucun renvoi automatique.
- **Durabilité (§4.1)** : GetTask immédiat exigé, identifiant stable ; TACHE_NON_DURABLE fail-closed ; durabilité validée AVANT toute projection d'état (§4.2).
- **Auto-réception (§4.6)** : critère OU — même URL, même agentId ou même identité TLS, chacun suffisant au REFUS_AUTO_RECEPTION.
- **Rattachement (§4.5)** : requestId durable sur chaque délégation.
- **D-1 — voûte optionnelle à champ libre** : classification FACTURABLE / NON_FACTURABLE par participant, modifiable à chaud par le pilote, journalisée ; bascule FACTURABLE refusée sans voûte armée (BASCULE_REFUSEE) ; champ vide signalé CLASSIFICATION_IMPLICITE.
- **D-2 — conservation paramétrable** : corps A2A conservés uniquement sur activation pilote justifiée, chiffrés AES-GCM au repos, nommés par empreinte SHA-256, accès par rôles, journal des bascules.

## Preuves (VPS, Go 1.27.5, factices/loopback uniquement, 0 €)

go vet OK, go build OK, go test : tous paquets verts (rail, agents, annuaire, claudecode, adaptateurs, connecteurs, mistral, runner) ; batterie raccord R1..R9 verte. Fidélité du push vérifiée octet à octet (3 fichiers re-téléchargés identiques).

Empreintes SHA-256 des sources :

- raccord.go : 2b907c5807248cf1a35289568915dd70e644c12056b584d8a5a7ce6f188f23fd
- raccord_test.go : 2e1bf291c4318459c6027f47f5a1a5424c30dcd5c2ac42e9f3361653632ad1a0
- rail.go : 403708e3097c5f77e5e556c96857cdae7cdad542895d70d34df80f0e656997a4

## Non couvert (déclaré)

Interface du manager pour D-1/D-2 (registres et journaux existent), mise à jour de CONFORMITE-A2A.md (noms A2A 1.0), go test -race local (couvert par CI), qualification croisée Gemini-sur-VPS (D-3, après cette base).

## Compatibilité

Ajouts uniquement : rail.go enrichi de deux champs durables (Phase, RequestID), aucun comportement existant modifié ; frontière publique inchangée ; boucle locale et factices uniquement, aucun appel facturable.

Licence : AGPL-3.0 + option commerciale (voir LICENSE et NOTICE).