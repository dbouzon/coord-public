# SPEC COORD Net v0.45.5 — transport TCP/IP (FIGÉE)

13/12/2026 — **Figeage prononcé par le pilote le 13/12/2026.** Filiation : v0.44 figée → v0.45 → v0.45.1 (Claude) → v0.46 (ChatGPT, écartée) → v0.45.2/v0.45.3 (pilote) → v0.45.4 → v0.45.5. Codage : mission M-COORD-NET-04.

## État des lieux au figeage

**Acquis figés et implémentés** : Coord Lang v4.2 (trame 5+LEN+CRC-8, VER 0x4, CRC-8 poly 0x07, vecteur « 123456789 » → 0xF4 ; classe 0x3 = OK/KO/PARTIAL, classe 0x0 = HELLO/ACK/PING/PONG — vérifiés, aucun opcode ajouté) ; patch v4.3 TRANSIT (paquet Net CBOR v0.44) ; patch v4.4 étiquetage compact ; COORD Net v0.44 (bus local + TRANSIT).

**Parcours 13/12** : v0.45 candidate ; pré-critique Gemini ACCEPTEE_AVEC_RESERVES_NON_BLOUUANTES ; v0.45.1 Claude (octet local, parent, HELLO) ; v0.46 ChatGPT écartée (usine à gaz) ; v0.45.2/v0.45.3 pilote (la carte puis l'échange direct) ; v0.45.4/v0.45.5 (ports).

## Arbitrages du pilote (13/12, tranchés)

1. La complexité est dans Coord Lang ; COORD Net est efficace, porté par TCP/IP, sans ARP.
2. Canal de contrôle = port unique de la coordinatrice : il sert la carte et rien d'autre.
3. La coordinatrice ne relaie pas ; aucune table n'est poussée ni synchronisée.
4. Le client demande la carte, puis discute en direct, en Coord Lang, sur le port du connecteur.
5. Le connecteur écoute lui-même son port et vérifie le HELLO ; un échange ouvert ne dépend plus de la coordinatrice.
6. Port fixe initial : 49152 (coordinatrice). Connecteurs : plage 49153-49280 (128), attribution demandée à la machine : tirage au hasard dans la plage, bind échoue-essaie jusqu'au succès ; le système arbitre (un bind ne réussit que sur un port réellement libre). Même mécanisme pour toute origine (coord-connect, coord A2A, coord pivot pour une API, process). Keepalive TCP système (15 s, 4 sondes).
7. Secrets dérivés HMAC par connecteur ; éphémères internes à la machine.
8. Le JSON de la coordinatrice est un format libre, enrichissable à volonté.

La plage 49152-49280 est dans la plage dynamique/privée IANA (49152-65535, RFC 6335 : aucun service enregistré) ; elle recouvre l'éphémère Linux (32768-60909), ce que le tirage + bind traite sans réglage système.

## 1. Principe

COORD Net transporte des trames Coord Lang sur TCP, sans sémantique de message, sans ouvrir la charge conversationnelle.

1. Une machine = un rail = une coordinatrice sur le port fixe 49152.
2. Chaque connecteur Coord Lang a son port TCP (49153-49280), attribué par la machine via la coordinatrice, sur lequel il écoute lui-même.
3. Le client demande la carte, puis se connecte directement au connecteur.
4. La coordinatrice ne relaie pas. Aucune table poussée ni synchronisée.

## 2. Déroulé

1. Connexion à host:49152, puis HELLO.
2. La coordinatrice renvoie la carte et ferme la connexion.
3. Connexion au port du connecteur, puis HELLO ; le client attend l'accord (0x06) avant toute trame. Tout octet envoyé avant le 0x06 entraîne la coupure.
4. Échange de trames Coord Lang ; la réponse revient sur la même connexion.
5. Échec de connexion ou HELLO refusé : redemander la carte une fois, puis erreur. La connexion peut être rétablee, mais aucune trame n'est renvoyée automatiquement.

## 3. Ports

1. Port fixe initial : 49152, celui de la coordinatrice.
2. Connecteurs : 49153-49280 (128). À l'enregistrement, la coordinatrice tire un port au hasard dans la plage et tente le bind ; port déjà pris : nouveau tirage ; le bind ne réussit que sur un port réellement libre. Publication dans la carte seulement après bind et listen réussis.
3. 49152 occupé : nouvelle tentative (1 s, ×2, plafond 60 s), consignée ; alerte pilote après 5 minutes ; aucun HELLO servi avant liaison.
4. Tout connecteur de longue durée enregistré peut demander un port, quelle que soit son origine.
5. Un port licéré n'est réattribué qu'après 24 h.
6. Le numéro de port n'apparaît jamais dans la trame. Le port n'est pas l'identité : l'adresse Coord Lang (UUID v7) reste l'identité.

## 4. La carte

Servie uniquement après un HELLO valide sur 49152 : longueur sur 4 octets gros-boutiste, puis JSON UTF-8 de 64 Kio au plus, puis fermeture.

```json
{
  "version": "0.45.5",
  "machine": "atelier-a",
  "revision": 12,
  "connecteurs": [
    {"nom": "llm-1", "adresse": "llm-1@atelier-a", "type": "llm", "octet": 1, "port": 49233},
    {"nom": "api-1", "adresse": "api-1@atelier-a", "type": "api", "octet": 2, "port": 49187}
  ]
}
```

La carte ne contient ni jeton ni chemin de fichier. `revision` croît à chaque évolution. Champs supplémentaires permis et ignorés par les clients qui ne les connaissent pas.

## 5. HELLO et jetons

1. Le pilote déclare les machines autorisées dans un fichier 0600 : machine -> jeton (32 octets aléatoires, CSPRNG).
2. Sur 49152, le client présente le jeton de sa machine.
3. Sur un port de connecteur, il présente le secret dérivé : `HMAC-SHA-256(jeton_machine, adresse_connecteur)`, 32 octets, l'adresse étant la chaîne UTF-8 exacte du champ `adresse` de la carte (Go : crypto/hmac + crypto/sha256).
4. La coordinatrice écrit pour chaque connecteur un fichier 0600 contenant seulement ses secrets dérivés. Le connecteur ne détient jamais les jetons des machines.
5. Retrait d'une machine ou rotation de son jeton : fichiers réécrits et rechargés, connexions ouvertes de cette machine fermées.
6. HELLO une fois par connexion, avant toute trame : magie CNET (4 o), longueur sur 2 octets gros-boutiste, puis CBOR de 1 024 octets au plus. Champs : v (1), machine, jeton, cible (coordinatrice ou adresse du connecteur attendu).
7. Si tout est valide : réponse 0x06. Sinon : coupure sans réponse, refus compté.
8. Le champ cible empêche une carte périmée de livrer au mauvais connecteur.

## 6. Trames et échanges

1. Format Coord Lang v4.2/v4.3 inchangé : 5 octets d'en-tête (6 si F1=1), charge, CRC-8. Maximum 65 542 octets sur le fil.
2. DST d'une demande = octet du connecteur. Tout autre DST (dont 0xFF et tout éphémère) est refusé.
3. SRC = numéro d'échange, choisi par l'appelant (0x00-0xFE), valable dans la seule connexion. La réponse reprend SRC et DST inversés.
4. Un numéro n'est pas réutilisé avant la réponse finale (OK ou KO). Demande avec un numéro encore ouvert : coupure.
5. Réponse de plus de 65 535 octets : trames PARTIAL (classe 0x3, op 0x2), puis OK (op 0x0, charge pouvant être vide). Les charges se concatènent dans l'ordre. KO (op 0x1) annule les parties reçues. Total : 16 Mio au plus.
6. L'identité réseau de l'appelant est celle du HELLO.
7. Le paquet Net (TRANSIT, UUID v7) reste possible pour un adressage de bout en bout ; non obligatoire en échange direct. Toute adresse source qu'il porte doit appartenir à la machine authentifiée.
8. Toute trame invalide coupe la connexion. Le CRC-8 détecte, il n'authentifie pas.

## 7. Éphémères

Un worker ou une mission reçoit un octet 64-254 sous bail de 24 h, sans port, rattaché à un connecteur parent (octet 0-63). Interne à la machine : absent de la carte, non adressable depuis le réseau. Bail expiré : rejet explicite ; octet non réutilisé avant 24 h. Le renouvellement exige la coordinatrice ; un éphémère expiré pendant son arrêt se ré-enregistre à son retour.

## 8. Connexions et limites

Connexion persistante ; reconnexion backoff 1 s, ×2, plafond 60 s, gigue ±20 %. Keepalive TCP : inactivité 15 s, intervalle 15 s, 4 sondes. HELLO complet en 5 s ; 32 connexions simultanées par port (protection anti-DoS, arbitrage pilote 13/12 : borne montée de 8 à 32), refus compté au-delà. 64 trames en attente par connexion. Trame commencée lue en 30 s. FIN reçu : drain puis fermeture.

## 9. Remise

Trois états émetteur : refusé (rien n'est parti), écrit (remis au système), incertain (coupure après écriture). Seule une réponse du destinataire prouve la remise. Aucun renvoi automatique ; un événement réseau ne reprend ni ne clôt jamais une mission (SEC-01).

## 10. Sécurité

Loopback seulement (127.0.0.1 / ::1) ; essai deux machines simulées 127.0.0.1/127.0.0.2 sur acte pilote. Avant toute sortie de machine : TLS sur chaque port, puis pare-feu ouvrant 49152-49280 aux seules machines connues. Ni secret ni contenu de charge dans les journaux.

## 11. Recettes

R1 carte avec jeton valide servie ; R2 jeton/secret absent ou faux : coupure sans réponse ; R3 carte périmée, mauvaise cible : refus, carte redemandée une fois ; R4 échange direct : même connexion, SRC/DST inversés ; R5 DST étranger, éphémère, 0xFF : rejet ; R6 CRC cassé : coupure, aucune remise partielle ; R7 coordinatrice arrêtée après connexion : l'échange continue ; R8 port proposé déjà pris : nouveau tirage, seul le port lié publié ; R9 plage épuisée : refus explicite ; R10 49152 occupé : backoff consigné, aucun HELLO, alerte après 5 min ; R11 coupure après écriture : incertain, aucun renvoi ; R12 9 connexions muettes : la 9e refusée, les autres fermées à 5 s ; R13 découpage TCP arbitraire : décodage identique ; R14 secret d'un connecteur présenté à un autre : coupure ; R15 réponses dans le désordre : rattachées par numéro ; R16 numéro réutilisé avant OK/KO : coupure ; R17 réponse de 200 Ko : PARTIAL puis OK, contenu identique ; R18 trame avant 0x06 : coupure ; R19 vecteur CRC-8 « 123456789 » : 0xF4 ; R20 trois origines (coord-connect, A2A, pivot) : même mécanisme, aucun croisement.

Tout rapport de conformité indique le SHA de l'implémentation, la plateforme, la commande exacte et le résultat de chaque test. Un PASS sans exécution consignée n'est pas recevable.

## Hors périmètre

ARP, table poussée, relais par la coordinatrice, fédération, découverte dynamique, fragmentation, bind(0) global, TLS mutuel d'infrastructure, réglage système de plage éphémère. TLS et ouverture réseau : version ultérieure, après acte pilote.

## Références

Coord Lang v4.2 ; patches v4.3/v4.4 ; COORD Net v0.44 ; RFC 9293 (TCP, flux, half-close) ; RFC 2104 (HMAC) ; RFC 6335 (plage dynamique/privée IANA) ; candidates v0.45 à v0.45.4 ; avis Gemini, Claude, ChatGPT du 13/12 ; Drive coord : 01-Specifications et 08-Coord-Net.
