# Spec M-COORD-PIVOT-01 — Coord Pivot : API LLM HTTP JSON vers Coord Lang

Version 0.3 — Auteur : Mistral (pour le pilote Denis Bouzon)

## 0. Changelog et références épinglées

**v0.3** : correction structurante après inspection du registre réel des opcodes : les 12 opcodes CLRC/6 sont des verbes de gouvernance uniquement (PRESENCE:OBS, HB:OBS, MISSION:DEC, PLAN:REQ, CRIT:OBS/DEC/REJ, EXEC:DEC, EVID:OBS, VERD:DEC/REJ, ERR:REJ). Il n'existe **aucun opcode de message** : une requête de chat ne peut pas voyager sur une trame CLRC/6 sans nouvel opcode ou sous-type, interdit par le gel. **Le pivot devient donc un composant interne du moteur, invoqué par le hub, sans trame nouvelle** — exactement comme `connecteurs` aujourd'hui (appelé par `orchestre.go`, jamais via une trame). Conséquences : suppression du branchement `TraiteurLocal`/`TraiteurDistant` (P1/P3), remplacés par une interface Go interne ; P3 devient l'exposition via les surfaces existantes du moteur. Autres ajouts v0.3 : ordre des vérifications explicite, rejeu concurrent (erreur structurée E_EN_COURS), verrouillage par identifiant d'échange, serveurs factices avec seed et empreintes.

Références épinglées :
- Dépôt de référence : `dbouzon/coord-public`, `main` @ `14b47bb` (`14b47bbabf7c9f06ce366aaa486dd879625b792c`).
- Protocole : CLRC/6 gelé v1.0 (`docs/coord-lang/CLRC6-VERSION.md`), codec `go/internal/clrc6`, **intouchable**.
- Paquet d'accueil du pivot : **`go/internal/pivot`** (nouveau, même niveau que `connecteurs`).
- Transport du résultat : le contenu LLM normalisé est encapsulé par le hub dans les **payloads de gouvernance existants** (contenu de plan, preuve d'exécution) ; aucune trame, aucun opcode, aucun sous-type nouveau.

## 1. Objet et position d'architecture

Coord Pivot transforme une **API LLM HTTP JSON** en ressource adressable par le moteur, sous gouvernance des missions. Un adaptateur configuré, sans décision métier, sans état.

Frontières :
- **llmbridge / rail `coord.llm.v1`** : face **amont** — reçoit une requête HTTP du moteur, route vers des fournisseurs. Le pivot ne s'appuie pas sur lui.
- **Coord Pivot** : composant **interne** — le hub l'appelle quand un flux de mission exige un appel LLM (génération de plan, synthèse de preuve) ; le pivot traduit vers l'API en aval et rend une réponse normalisée.
- **connecteurs** : frères du pivot — même régime (appelés par le moteur, voûte obligatoire), mais spécialisés par fournisseur et sans séparation requête/réponse déclarative. Le pivot généralise en profil déclaratif.
- **Coord Connect** (applications locales) et **Coord A2A** (agents tiers) : inchangés ; le pivot n'ouvre aucune surface externe en P1/P2.

## 2. La fonction du pivot (P1)

Interface interne (Go), aucune trame :

```go
// internal/pivot
type Requete struct {
    Profil      string          // id du profil pivot (registre de confiance)
    Canonique   RequeteCanonique // sous-ensemble §3
    EchangeID   string          // identifiant d'échange, fourni par le hub (idempotence)
}
type Reponse struct {
    Contenu      string
    FinishReason string
    Usage        UsageTokens   // alimente la résolution budgétaire
}
func P(config *ProfilConfiance, req Requete) (Reponse, *RejetPivot)
```

**Ordre des vérifications, toutes fail-closed, en cas d'échec à une étape, aucune des suivantes n'a lieu :**
1. **Profil de confiance** : chargé (0600, hors dépôt), `id` connu du registre de confiance ; sinon `E_PROFIL_INCONNU`.
2. **Autorisation annuaire** : le profil pivot est annoncé dans l'annuaire (type du registre fermé existant `ai_connector` ou `service`, capacité explicite `llm-chat`) et autorisé pour ce flux de mission ; sinon `E_ANNEXE_REFUSEE` (détail annuaire, rejet métier standard).
3. **Idempotence (hub)** : l'échange `EchangeID` est enregistré au hub ; rejeu identique → réponse enregistrée renvoyée, effet non rejoué ; rejeu concurrent pendant un échange en cours → erreur structurée `E_EN_COURS` (jamais d'appel parallèle du même échange) ; contenu différent même EchangeID → `E_REJEU`, erreur métier.
4. **Sous-ensemble canonique** : requête validée contre le profil `openai-chat-v1` (§3) ; `stream:true`, `tools`, choix multiples, champs inconnus → `E_PAYLOAD`.
5. **Budget (hub)** : réservation = tarif de référence × estimation conservatrice (bornes tokens du profil et de la requête) ; estimation impossible ou plafond dépassé → `E_POLICY` (délégation voûte), **aucun appel**.
6. **Appel HTTP unique** (§4) : un seul essai, jamais de relance ; états persistés par le hub : `RESERVE → EMIS → RECU → CLOTURE`.
7. **Validation réponse** : schéma 2020-12 du profil ; hors schéma → `E_PAYLOAD`, réponse jamais transmise.
8. **Normalisation** : (contenu, finish_reason, usage) rendus au hub ; le hub encapsule dans le payload de gouvernance approprié du flux en cours (plan, preuve) ; journal complet ; résolution du budget au réel (borné par la réservation).

**Sémantique d'échec, sans exactly-once** : crash après `EMIS`, avant `RECU` → au redémarrage le hub répond l'erreur structurée **« issue inconnue »** (`E_ISSUE_INCONNUE`), **aucune relance automatique** ; la réservation est libérée. Tests : crash injecté à chaque étape.

## 3. Profil canonique P1 : `openai-chat-v1`

P1 limité à un seul profil : compatible OpenAI Chat Completions, **non-stream**.
- Champs de requête acceptés (liste fermée, `additionalProperties: false`) : `model` (requis), `messages` (liste `{role ∈ system|user|assistant, content}`, requis), `temperature` (0-2), `max_tokens` (> 0). Rejetés : `stream`, `tools`, `tool_choice`, `n`, `logprobs`, tout champ inconnu.
- Schéma de réponse 2020-12 : `choices[0].message.content` (chaîne), `choices[0].finish_reason` (enum fermé), `usage` (entiers). Multi-choix ou absence de `choices` → rejet.
- Normalisation : seules (contenu, finish_reason) montent au hub ; `usage` alimente le budget.
- **Registre de schémas fermé** : schémas 2020-12 embarqués dans `go/internal/pivot/schemas/`, versionnés, **empreintes sha256 fixées** (discipline `recette/clrc6/schemas/`). Le fichier de confiance **nomme** un profil du registre ; il ne transporte jamais de schéma.

## 4. Fichier de confiance et sécurité HTTP

Un fichier JSON par API, mode 0600, hors dépôt :

```json
{
  "id": "exemple-llm",
  "profil": "openai-chat-v1",
  "endpoint": "https://api.exemple.tld/v1/chat/completions",
  "methode": "POST",
  "auth": { "type": "bearer", "chemin_cle": "~/.coord/pivot/exemple-llm.key" },
  "champs_fixes": { "temperature": 0 },
  "budget": { "facturable": true, "plafond_centimes": 200, "tarif_reference": "0.001/token", "bornes_tokens": [4096, 1024] },
  "hotes_autorises": ["api.exemple.tld"],
  "borne_octets": 1048576,
  "timeout_ms": 120000
}
```

Règles (fail-closed) : HTTPS obligatoire (exception localhost factice uniquement) ; validation TLS stricte ; allow-list d'hôtes (`hotes_autorises`) ; **redirections interdites** ; bornes de corps et de temps ; URL, méthode et en-têtes **uniquement du profil de confiance** (la requête canonique ne fournit que les champs §3) ; secrets jamais dans le fichier (chemin seulement), **jamais dans le journal ni dans les erreurs** (expurgation). Le fichier de confiance lui-même est validé à son chargement (schéma du fichier, `id` unique) ; fichier invalide → `E_PROFIL_INCONNU`, aucun appel.

## 5. Budget

- Réservation pré-appel = **tarif de référence × estimation conservatrice** des tokens (bornes du profil, plafonnées par la requête) ; sans estimation possible → refus de l'appel facturable.
- Résolution dans tous les cas : réponse valide → règlement au réel borné par la réservation ; timeout → libération + `E_TIMEOUT` ; réponse fournisseur en erreur hors schéma → libération + `E_PAYLOAD` ; crash → reprise au redémarrage, `E_ISSUE_INCONNUE`, libération.
- Transitions journalisées (centimes, mission, EchangeID ; jamais de contenu).

## 6. Flux SSE (P2, après stabilisation de P1)

P2 ajoute le streaming **dans l'appel interne** : le pivot consomme le flux et rend la réponse complète à la fin ; **le hub ne publie qu'à la complétion**, aucune publication partielle n'existe.
- Parseur d'événements SSE conforme : séparateur lignes vides, CRLF/LF, **lignes `data:` multiples concaténées par événement**, `[DONE]` = **marqueur de fin, pas un chunk à valider**, EOF prématuré = erreur.
- P2 = **texte seul** : deltas `choices[0].delta.content` ; `choices[1+]`, `tool_calls`, `function_call` interdits → rejet immédiat. `finish_reason` et `usage` du terminal validés comme en P1.
- Borne d'accumulation compatible avec la limite réelle du payload de gouvernance hôte (défaut : la plus contraignante entre borne du profil et plafond de contenu du payload d'accueil).
- **Progression interne cadencée** : le pivot peut signaler au hub une progression limitée en débit (octets accumulés), sans publication ; le HB `0x13` ne concerne que les sessions CLRC/6 existantes, il n'est pas émis par le pivot (le pivot ne possède aucune session).
- Timeout inter-chunk borné → abandon, libération, `E_TIMEOUT` ; un seul essai.

## 7. Codes d'erreur (domaine pivot)

Registre fermé du domaine pivot, porté par le mécanisme de rejet du protocole cible (rejet métier + référence) ou par l'erreur structurée interne du hub, **sans nouvel opcode** : `E_PROFIL_INCONNU`, `E_ANNEXE_REFUSEE`, `E_EN_COURS`, `E_REJEU`, `E_PAYLOAD`, `E_POLICY`, `E_TIMEOUT`, `E_ISSUE_INCONNUE`. Codes internes au journal uniquement.

## 8. Exposition externe (P3)

Le pivot n'ouvre **aucune surface CLRC/6 nouvelle**. L'accès externe passe par les surfaces existantes du moteur : rail `coord.llm.v1` amont (llmbridge), rail A2A (agents tiers), connecteurs. P3 livre : annonce annuaire du profil pivot (type `ai_connector` ou `service` du registre fermé, capacité `llm-chat`, aucun secret ni URL sensible), job CI `pivot`, ligne « Coord Pivot » du README public, rapport de lot.

## 9. Plan de lots

- **P1** : `go/internal/pivot` (interface, profils, registre de schémas avec empreintes, sécurité HTTP, budget, idempotence hub avec états persistés), serveur factice buffer déterministe (seed figé, empreintes), tests sans clé ni réseau externe.
- **P2** : SSE §6, serveur factice streaming déterministe, tests de rejet (chunk malformé, EOF prématuré, `[DONE]` absent, bornes, timeout, choix multiples, tool_calls).
- **P3** : annuaire + CI + README + rapport.

## 10. Tests

- Factices buffer + streaming déterministes (seed figé, empreintes sha256 dans le manifeste du lot).
- Vecteurs : réponse conforme, hors schéma, `stream:true` rejeté, hôte non autorisé, redirection, corps hors borne, timeout, budget insuffisant (rejet avant appel), résolution de réservation par cas de figure.
- Idempotence et crash : rejeu identique (réponse enregistrée, effet non rejoué), **rejeu concurrent (E_EN_COURS)**, contenu différent (E_REJEU), redémarrage du hub, crash injecté à chaque étape (RESERVE/EMIS/RECU/CLOTURE) avec `E_ISSUE_INCONNUE` en cas de crash post-envoi.
- CI : job `pivot` sur coord-public, sans secret, échec = rouge.

## 11. Hors périmètre

Nouvelle trame, opcode, sous-type ou profil de transport CLRC/6 ; trames partielles ; retry/relance ; boucle function-calling (noyau) ; inférence embarquée ; surfaces externes nouvelles ; schémas arbitraires en configuration ; applications locales (Coord Connect) ; agents tiers (Coord A2A).

## 12. Historique

- v0.1 : brouillon initial.
- v0.2 : revue critique A_CORRIGER intégrée (références épinglées, llmbridge amont/pivot aval, profil unique + registre fermé 2020-12, état au hub sans exactly-once, budget estimé, sécurité HTTP, parseur SSE, codes pivot, annuaire).
- v0.3 : correction structurante — le registre réel des 12 opcodes ne contient aucun verbe de message : le pivot devient **composant interne du moteur** (interface Go, aucune trame), les branchements TraiteurLocal/TraiteurDistant sont supprimés, le contenu LLM monte par les payloads de gouvernance existants ; ajout de l'ordre des vérifications, du rejeu concurrent (E_EN_COURS), du verrouillage par EchangeID, des factices à seed et empreintes.
