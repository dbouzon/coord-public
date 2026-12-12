# COORD Net v0.44 — transport et adressage des participants (+ Coord Lang v4.3)

**Statut :** FIGÉE par le pilote le 10/12/2026 (acte de figeage, dépôt dans docs/ du repo)
**Date :** 10 décembre 2026
**Filiation :** COORD Net v0.43 (candidate) + Patch Coord Lang v4.3 v0.2 (opcode TRANSIT, réserves levées)
**Verdicts :** OpenAI ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES (patch), A_CORRIGER sur v0.43 (points O1/O2 arbitrés) ; Gemini ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES sur les deux, 0 objection. Convergence sur l'inversion, l'opcode TRANSIT, le bit 5 HELLO, l'interdiction F2 et 0xFF, le figeage conjoint.

## Objet

v0.44 fusionne la spec COORD Net v0.43 (inversion de l'empilement) et le patch Coord Lang v4.3 (opcode TRANSIT) en un seul ensemble cohérent :

- **COORD Lang = couche locale de remise** (l'« Ethernet » de la machine) : trame adressée par octet local.
- **COORD Net = couche bout-en-bout** (l'« IP ») : paquet adressé par UUID v7, voyageant toujours comme charge d'une trame Lang TRANSIT.

Arbitrage des divergences v0.43 (consigné) :
- **O1 OpenAI (fragmentation)** : non retenue. La complexité du réassemblage (états, saturation mémoire) est disproportionnée ; les gros corps passent par les blocs (RefBloc + SHA-256). Le refus fail-closed au-delà de la MTU est maintenu ; la fragmentation reste hors périmètre, ré-évaluable à part.
- **O2 OpenAI (table statique)** : non retenue. Le hub détient le registre et pousse la table à l'enregistrement et à chaque rotation : c'est déjà une synchronisation pilotée, sans les états non déterministes d'un ARP dynamique.

## Partie A — COORD Net v0.44 (reprise intégrale de la v0.43)

### A-T0. Principes

1. Un paquet COORD Net ne circule jamais seul : il est toujours la charge utile d'une trame COORD Lang.
2. La trame Lang est un conteneur de remise : elle n'est PAS le message. Le message bout-en-bout est le paquet Net.
3. Le hub route des paquets Net uniformes ; il ne voit jamais l'adressage local des machines d'extrémité.
4. Verbe « décharger » redéfini : le nœud décharge de la trame le paquet Net, puis du paquet Net la charge conversationnelle. Deux déchargements successifs, jamais confondus.
5. Le gain de tokens de la pile (prédiction pilote : -40 %) est indépendant de l'empilement : il provient du format binaire/CBOR de la charge, jamais montré en intégralité aux modèles. L'inversion est un choix de cohérence et d'efficacité de routage, pas un levier de tokens.

### A-T1. Composition et MTU (mesuré)

Mesures du 10/12/2026, encodeur fxamacker/cbor/v2, paquet minimal : 690 octets (755 avec corps 64 o, 1 716 avec 1 Kio, 6 922 en JSON).

- **MTU Net = 65 535 octets** (capacité de la trame Lang étendue F1=1).
- Un paquet Net dont le CBOR dépasse 65 535 octets est **refusé** par le rail émetteur (fail-closed) ; pas de fragmentation en v0.44. Un corps devant dépasser passe par les blocs (RefBloc + SHA-256), jamais par des paquets géants.
- Adresses au format UUID v7 canonique texte (interopérabilité, journaux) ; la compaction binaire des UUID est un chantier séparé, non bloquant (~450 octets minimum, toujours au-dessus de la trame standard).

### A-T2. Paquet Net

Structure CBOR inchangée depuis la v0.42 (champs 1-11, adresses canoniques, RefBloc, Usage), renommée conformément à la clause N4 : « paquet COORD Net transporté en trame TRANSIT ».

### A-T3. Résolution UUID vers octet (ARP statique)

1. Table locale au coordnode : UUID canonique → identifiant d'agent sur un octet (0x00-0xFE).
2. Allocation statique à l'enregistrement ; pas de bail, pas d'expiration, pas de diffusion. Le hub pousse la table à l'enregistrement et à chaque rotation.
3. Saturation : 255 unicast max (0xFF = diffusion inchangé). Un 256e agent est refusé à l'enregistrement (fail-closed), message explicite.
4. Révocation : le hub retire l'entrée et pousse la table ; l'octet libéré devient réutilisable après un délai de grâce fixé par le pilote (proposé : 24 h).
5. Destinataire sans octet résolu : rejet par le coordnode, jamais de livraison au mieux.

### A-T4. Routage

1. Hub-and-spoke inchangé : le hub voit des paquets Net, ne route que sur les UUID.
2. Émission : le coordnode enveloppe le paquet Net dans une trame TRANSIT vers son adaptateur de sortie. Arrivée : il décharge le paquet et le remet à l'agent via une trame Lang locale adressée par octet.
3. Le hub voit les documents en clair (dette de sécurité consignée) ; E2EE reste le jalon v0.5+.

### A-T5. Réception

1. Paquet valide reçu vers le bon nœud, service et octet local ; un alias ne produit jamais de destination différente.
2. Deux organisations ne peuvent pas créer le même alias sous le même parent ; UUID uniques, jamais réutilisés.
3. Un octet local n'est attribué qu'une fois à la fois.
4. Adresse d'un autre réseau : refus sans résolution externe.
5. Paquet > MTU : refus explicite fail-closed.
6. Rotation de clé : conserve l'adresse ; pas de ré-attribution immédiate d'octet après révocation (délai de grâce).
7. Compteur : la trame TRANSIT compte comme une trame, le paquet comme un paquet ; journaux distincts.

### A-T6. Ordre de codage

1. Coord Lang v4.3 d'abord : opcode TRANSIT + vecteurs 690, 755, 65 535 octets.
2. Coord Net v0.44 ensuite : enveloppe inversée, table T3, MTU T1.
3. Migrer le parcours v0.4 avec les deux instruments.
4. Déployer hub et coordnode sur la même machine, puis sur deux.
5. Vérifier refus hors réseau, révocation, rotation, saturation à 256, MTU, conservation des identifiants après restauration.

Hors périmètre : fédération entre hubs, annuaire mondial, découverte ouverte, E2EE, fragmentation Net.

## Partie B — Patch Coord Lang v4.3 (v0.2, réserves levées)

### B-0. Base

Coord Lang v4.2 est codé et testé sur le VPS (package go/internal/coordlan, 636 l.) : en-tête 5/6 octets, CRC-8, registre, HELLO/ACK. TRANSIT s'appuie sur le chemin OpExt existant : aucune modification du format binaire. Points de code : coordlan.go (constante + validation), codec.go (interdictions + remise en bloc), tests. La suite v4.2 doit passer sans modification, à l'exception près de l'assertion du test v4.2 qui interdisait le bit 5 du masque HELLO : la clause figée B-4 définissant ce bit, l'assertion est amendée en conséquence (bits 6-7 seuls réservés).

### B-1. Opcode TRANSIT (classe 0x0, OP 0xF)

1. Octet 3 = 0x0F. Charge = un paquet COORD Net CBOR complet, brut, non interprété par la couche Lang.
2. Uniquement en trame étendue F1=1 (règle v4.2 : les op 0xF sont les seules légitimes en F1=1). Schéma v2 « opcode étendu 2 octets » repoussé, validé par les deux IA.

### B-2. Contraintes de trame

1. F1=1 obligatoire ; trame 0x0F avec F1=0 : rejet.
2. F2 interdit (limitation volontaire, documentée ; réouverture = révision re-consultée).
3. F3 inchangé (AES-256-GCM zones grises, nonce préfixé, tag suffixé).
4. Charge ≤ 65 535 o ; CRC-8 inchangé, LEN_H compris.

### B-3. Sémantique de remise

1. Le destinataire n'ouvre jamais la charge conversationnelle : il décharge le paquet Net et le remet au module routage. Fail-closed sur CBOR invalide, **aucune panic Go** (erreur standard, rejet journalisé).
2. DST = 0xFF interdit : la diffusion relève de la couche Net, jamais de la trame locale.
3. Comptabilité : une trame TRANSIT = une trame ; le paquet Net compte à part.
4. Compteurs de rejet dédiés : TransitRejectedF1, TransitRejectedF2, TransitRejectedDST, TransitRejectedCRC, TransitRejectedCBOR — sans aucune donnée identifiable.

### B-4. Annonce de capacité

Bit 5 du masque HELLO = « TRANSIT/Net capable ». Un nœud sans bit 5 ne doit jamais recevoir de TRANSIT. Bits 6-7 : toujours réservés 0. Rétrocompatibilité : un nœud v4.2 pur ignore le bit 5 et ne reçoit jamais de TRANSIT. Dette consignée : négociation plus riche si les bits s'épuisent.

### B-5. Tests

Round-trip 690/755/65 535 o ; rejets avec compteurs ; non-panic sur CBOR invalide ; handshake bit 5 ; recette deux coordnodes sur une machine.

### B-6. Garde-fous inchangés

En-tête, CRC-8 (vecteur « 123456789 » → 0xF4), registre, opcodes v1, BNF et bascule 15/16, F3, mapping A2A, budget d'en-tête figé, routage déterministe pur Go.
