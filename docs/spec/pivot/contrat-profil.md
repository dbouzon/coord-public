# Contrat de profil de confiance du pivot (M-COORD-PIVOT-01, lot P3)

Le **profil de confiance** est le fichier déclaratif qui porte toutes les
décisions d'un appel du pivot vers une API LLM. Il est la source unique du
`model`, des tarifs, des bornes, de l'endpoint et de l'habilitation SSE.

## Règles de gouvernance

- Mode **0600**, hors dépôt, hors sauvegarde : toute divergence de permissions
  ou tout champ inconnu au décodage (struct Go à champs fermés) est refusé.
- **Aucun profil de confiance de déploiement n'est publié dans ce dépôt.**
  La mise en service d'un profil réel (et de sa clé) est une décision du
  pilote, hors repository.
- Le `model` est imposé par le profil : une requête ne peut jamais le choisir.
- Le `champ_borne_sortie` est un mapping fermé lié au `model`
  (`max_completion_tokens` pour les modèles de raisonnement).
- Les champs fixes du profil priment sur la requête ; un conflit est rejeté,
  jamais écrasé silencieusement. `model`, `messages` et le champ de plafond
  de sortie y sont interdits.

## Champs

| Champ | Règle |
| --- | --- |
| `id` | identifiant du profil, requis, non vide |
| `profil` | `openai-chat-v1` (fermé) |
| `model` | imposé par le profil, non vide ; le model retourné par le fournisseur doit être identique, sinon rejet |
| `champ_borne_sortie` | `max_tokens` ou `max_completion_tokens` |
| `endpoint` | URL du profil seule : `https` (exception : factices localhost), sans query, userinfo ni fragment, hôte et chemin requis |
| `methode` | `POST` |
| `auth.type` | `bearer` (le secret n'est jamais dans le profil) |
| `auth.chemin_cle` | fichier de clé : mode 0600, liens symboliques refusés, chargé à chaque appel |
| `champs_fixes` | map optionnelle de champs supplémentaires imposés au fournisseur, conflit = rejet |
| `budget.facturable` | si vrai, tarifs et bornes requis, réservation et règlement systématiques |
| `budget.tarif_entree_micro_c` | micro-centimes EUR par token d'entrée |
| `budget.tarif_sortie_micro_c` | micro-centimes EUR par token de sortie |
| `budget.bornes_tokens` | `[entrée_max, sortie_max]` : entrée estimée hors borne = rejet ; sortie = plafond TOUJOURS envoyé au fournisseur |
| `hotes_autorises` | liste fermée : l'hôte de l'endpoint doit y figurer |
| `port_autorise` | port explicite requis (443/80 par défaut de schéma) |
| `borne_requete_octets` | taille max du corps de requête |
| `borne_reponse_octets` | taille max de la réponse (ou du texte accumulé en SSE) |
| `timeout_ms` | délai fournisseur ; en SSE, silence inter-chunk maximum |
| `rapprochement_max_heures` | délai avant passage en rapprochement d'une réservation non réglée (défaut 72) |
| `flux_sse` | habilitation explicite au flux SSE (`PFlux`), **faux par défaut** |

## Exemple factice (tests uniquement)

```json
{
  "id": "factice",
  "profil": "openai-chat-v1",
  "model": "factice-modele-1",
  "champ_borne_sortie": "max_tokens",
  "endpoint": "http://127.0.0.1:PORT/v1/chat/completions",
  "methode": "POST",
  "auth": { "type": "bearer", "chemin_cle": "/chemin/local/cle-0600" },
  "budget": {
    "facturable": true,
    "tarif_entree_micro_c": 1000,
    "tarif_sortie_micro_c": 4000,
    "bornes_tokens": [4096, 1024]
  },
  "hotes_autorises": ["127.0.0.1"],
  "port_autorise": PORT,
  "borne_requete_octets": 262144,
  "borne_reponse_octets": 1048576,
  "timeout_ms": 3000,
  "rapprochement_max_heures": 72,
  "flux_sse": false
}
```

Cet exemple ne fonctionne que vers des serveurs factices locaux des tests
(127.0.0.1, réponse déterministe). Ce n'est pas un profil de déploiement.

## Registre interne et autorisations

Le hub porte par ailleurs le manifeste `autorisations.json`
(`profils` : profil → flux habilités ; `demandeurs` : profil → demandeurs
habilités). Absent ou corrompu : tout est refusé (fail-closed). Les flux
habilités sont `plan` et `preuve` (spec v0.5 §1).

Licence : AGPL-3.0-only + option commerciale, copyright Denis Bouzon
(ORCID 0009-0007-8894-8902).
