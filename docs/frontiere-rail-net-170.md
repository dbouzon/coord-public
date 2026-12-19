# Frontière Rail/Net, manifeste de transmission minimal et périmètres TCC

Mission M-COORD-RAIL-NET-ALLEGE-01 (issue #170). Base : main `6a23680c3fdc9d086102b9386f39c1e8807b46a8`,
branche `mission/rail-net-allege-01`. Ce document fige les décisions de la mission.

## Frontière

- **Rail (Python, `coord-rail/`)** : grammaire, transitions, état métier, anti-rejeu
  MESSAGE_ID par acteur, HELLO métier (clé `lang`, II.6), CRC de présentation II.10
  (jamais sur le fil, périmètre figé). Le moteur est autonome, sans réseau, sans
  dépendance externe.
- **Net (Go, `go/internal/coordrail/`)** : connexion, négociation CNET, cadrage,
  enveloppe TCC v0.2 (encodage, décodage, CRC-32 IEEE filaire, limites), séquences
  par sens et par session. Périmètre **LANG uniquement** (premier jalon,
  `ProfilLang = 0x01`) : tout autre profil, notamment RAIL 0x02, est rejeté
  fail-closed. Cette mission ne crée ni transport RAIL Go ni liaison Python/Go ;
  toute extension est une décision séparée du pilote.

## Interface de passage

Net rend `EncoderTrameTCC`, `LireTrameTCC` (octets bruts conservés pour la
retransmission exacte) et `ValiderEnveloppeTCC`. Rail ne voit que la charge de
trame qu'il produit ou consomme. Le HELLO transport Go (`{v, machine, jeton,
cible, caps}`) ne transporte pas la clé `lang` : négociation transport et
paramètres métier sont séparés, les octets du fil sont inchangés.

## Ordre des rejets et bornes

- Go, `LireTrameTCC` : cadrage (io.ReadFull de l'en-tête 45 octets), puis
  PAYLOAD_LENGTH contrôlé avant allocation, puis CRC-32, puis version/flags, puis
  profil LANG. Le parseur Python de référence rejette E_FORMAT (tronquée),
  E_TAILLE, E_CRC, E_SESSION/E_REPLAY : mêmes premiers rejets, codes nommés.
- Bornes documentées séparément : **65 486** octets de charge = contrainte
  transport LANG en Go (`TCCChargeMax`, inchangée, plus stricte) ; **65 535** =
  limite filaire totale LANG et charge commune de la spec Rail §I.2 ; **5 710** =
  charge métier RAIL. Aucun plafond n'a été modifié par la mission.

## Anti-rejeu : garanties effectives

- SEQUENCE ordonne les trames, par sens et par session (client et serveur).
- Les contrôles d'identité (`ValiderEnveloppeTCC`) et d'intégrité précèdent toute
  mise à jour de compteur ; une trame invalide ferme la connexion sans effet
  métier ni consommation de séquence. La retransmission octet pour octet de la
  dernière demande est servie en cache (§9.1) sans nouvel appel au bus.
- **MESSAGE_ID n'est pas dédupliqué en Go** : aucun registre de déduplication
  n'existe dans cette mission (hors périmètre). La détection de rejeu par
  MESSAGE_ID reste une garantie du moteur Python Rail, par acteur et par session.

## Manifeste de transmission minimal (ce qui est envoyé à une IA)

- **À transmettre** : `coord-rail/coord_rail11.py` seul (moteur v1.2.1,
  66 843 octets), plus, seulement si nécessaire, les instructions métier
  applicables.
- **Exclus** : la référence TCC (`preuves/coord_rail11_stack/`), les tests, les
  specs, le packaging. Le moteur s'exécute sans réseau ni dépendance.
- Mesure : si le manifeste précédent incluant le stack comptait 94 006 octets
  (moteur + stack), le manifeste minimal fait gagner 27 163 octets (28,9 %).
  Si seul le moteur était déjà transmis, le gain de transmission est **nul** ;
  le gain réel de la mission est alors structurel (frontière, wheel)
  et doit être rapporté comme tel.

## Distribution

- Le `pyproject.toml` et la commande de construction vivent à la **racine du
  dépôt** (`python3 -m build` depuis la racine) : seul layout validé pour un sdist
  auto-suffisant (le stack hors de la racine de construction casse le sdist,
  cf. étude publiée dans #170).
- La référence TCC vit dans `preuves/coord_rail11_stack/` (paquet Python),
  **import public `coord_rail11_stack` conservé** dans le wheel de transition
  (version de distribution 1.3.0). Batterie :
  `PYTHONPATH=coord-rail:preuves python3 -m coord_rail11_stack.batterie`
  (23 tests, vecteurs historiques inchangés). Une suppression ultérieure
  nécessitera une décision de version de rupture et un guide de migration.
- Recettes : build wheel et sdist depuis la racine ; extraction du sdist hors du
  dépôt, reconstruction du wheel, installation en venv neuf, imports et batteries
  vérifiés hors arbre source.

## Conformité croisée

- Vecteur V2 (LANG) comparé octet pour octet, CRC compris, entre Python et Go
  (`cnetv2_tcc_test.go`, 105 octets, CRC `a5a00503`).
- V1, V1b et V3 (profil RAIL) restent en batterie Python uniquement : le codec Go
  LANG ne peut pas les encoder à l'identique. Rejets testés des deux côtés :
  CRC altéré, tronquée, bornes, profil.

## Suite — découpage en trois fichiers (mission M-COORD-RAIL-NET-MIN-01, #172)

La mission #172 affine la frontière interne de Rail sans la déplacer :
Coord Net conserve TCC et CRC filaire. Rail est désormais découpé en
`coord_rail_grammar.py` (grammaire pure, parsing, sérialisation, PATCH),
`coord_rail11.py` (moteur de session, API publique réexportée) et
`tests/test_coord_rail11.py` (batterie de 68 tests, hors wheel, livrée via
le sdist). La grammaire ne référence jamais la session : aucun import
circulaire ; Session._parse_turn délègue le parsing pur à parse_turn et
comptabilise rejets et avertissements (ordre et totaux inchangés, protégés
par les 68 tests). Le NACK cross-version est construit par la grammaire
(nack_intention) avec session_id et version injectés.


## Codec RAIL Go — mission M-COORD-RAIL-NET-MIN-02 (#174)

Le travail D du plan v2 livre le codec RAIL Go explicite comme capacité
isolée (go/internal/coordrail/cnetv2_rail.go) : profil 0x02, opcodes RAIL
(TRAME/DATA/FINDATA/RECU/MANQUE/REFUS), plafond métier 5 710 octets de
charge contrôle avant allocation, enveloppe TCC identique à LANG.
EncoderTrameTCC/LireTrameTCC (LANG) ne sont ni modifies ni appelés ;
isolation stricte vérifiée par test croisé (LANG refuse par le lecteur
RAIL et réciproquement). Vecteurs V1/V1b/V3 compares octet par octet à la
référence Python (preuves/coord_rail11_stack, Partie I.6) ; V2 (LANG)
déjà couvert au jalon 1. Aucun raccordement opérationnel Python/Go n'est
démontré par le codec seul.
