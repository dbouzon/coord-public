# SPEC-COORD-BANC-PILE-01 — Banc rail x net x lang : deux raccordements réels du connecteur (v0.3, figée)

Mission : M-COORD-BANC-PILE-01
Date : 19/12/2026 — v0.3 figée après PLAN_ACCEPTE du relecteur
Auteur : Vibe/Mistral (exécuteur), pilote : Denis Lamalice
Historique : plan 7 scénarios validé PLAN_ACCEPTE_AVEC_AJUSTEMENTS ; v0.1 A_CORRIGER (architecture) ; v0.2 A_CORRIGER (session multi-profils, décompte) ; v0.3 PLAN_ACCEPTE, figée. Spéc source : dossier Drive coord (01).

## 0. Corrections de la v0.3

1. Session multi-profils abandonnée : la négociation v2 ne supporte que le profil LANG (EncoderAccordDonnées/DécoderAccordDonnées), le profil RAIL n'a aucun chemin de négociation dans le code. Deux sessions distinctes, chacune par son chemin réellement supporté. Arbitrage protocolaire pour une session multiprofils : signalé au pilote (§6bis), hors mission.
2. Décompte corrigé : 7 scénarios, 17 vecteurs.

## 1. Objet

Deux raccordements réels du connecteur Net v2 n'étaient jamais éprouvés ensemble :
A. Négociation v2 (accord données profile LANG) puis paquets Lang admis sur la session négociée.
B. Dialogue rail complet en profil RAIL sur connexion TCP directe.
Le banc éprouve A et B, avec l'isolation fail-closed entre profils et les bornes réelles de chaque frontière.

## 2. Architecture

- Générateur Python déterministe coord-rail/banc/banc_rail_pile.py : vecteurs produits en dialogue avec le moteur de référence coord_rail11.py v1.2.2, figés en JSON (vecteurs_rail_pile.json). Empreintes JCS calculées par le code Go réel (coordlang.EmpreinteJCS) au rejouage : le banc ne duplique jamais la crypto.
- Tests Go go/internal/coordrail/banc_rail_pile_test.go : rejouent les vecteurs sur TCP loopback réel, connecteur double de test, codecs réels.
- Décodage typé uint64, garde anti-float64 (leçon PR #177). Vecteurs régénérables à l'identique, contrôle de fraîcheur.

## 3. Chemin exact des octets

Raccordement A (profil LANG, session négociée) : accord données (CBOR 1..1024 octets, session 16 octets non tous nuls) validé avant toute première trame ; paquet Lang JSON {id, empreinte, intention} en trame TCC profil LANG 0x01 ; admission par AdaptateurLang (décodage JSON strict, reçu coord.lang.admission.v1 corrélé id + empreinte).
Raccordement B (profil RAIL, TCP direct) : trames du moteur de référence en enveloppe TCC profil RAIL 0x02 (charge <= 5710), retour byte-exact.
Aucune conversion rail -> paquet Net n'existe dans le code : le banc n'en introduit pas.
Précision (v0.3, libellé) : l'accord découverte (cap coord.net.discovery.v1) appartient au flux DemanderCarte de la coordinatrice (port 49152), un échange séparé hors périmètre du banc ; le raccordement A rejoue le chemin réel du connecteur d'admission (HELLO CapAdmission -> accord données), conformément au §1 qui fait foi.

## 4. Scénarios (7) et vecteurs (17)

P1 — Raccordement A nominal : accord v2 -> paquet CONTRIBUTION admis, reçu corrélé. [1]
P2 — Raccordement B mission : REQ VIA -> PATCH x2 -> ANS, byte-exact, VIA préservé. [1 dialogue, 4 trames]
P3 — Isolation fail-closed entre profils (mission #170) : RAIL au lecteur LANG = refus ; LANG au lecteur RAIL = refus ; opcode hors espace RAIL = refus encodage et lecture. [3]
P4 — Paquet Lang JSON invalide : clé dupliquée, octets après l'objet, id absent : fermeture sans reçu. [3]
P5 — Bornes réelles séparées : charge RAIL 5710/5711 ; charge TCC LANG 65486/65487 ; corps CBOR d'accord 1024 (lu puis refus sémantique) / 1025 (refus lecture). La borne de longueur et la validité sémantique sont distinguées (précision du relecteur). [6]
P6 — Retransmission d'admission : reçu perdu -> rejeu même id/empreinte : ALREADY_ADMITTED, un seul dépôt effectif (compteur), reçu corrélé. [1]
P7 — Accords malformés rejetés au décodage, au-delà du refus de l'encodeur : session 15 octets, session tous nuls. [2]

Total : 1 + 1 + 3 + 3 + 6 + 1 + 2 = 17 vecteurs.

## 5. Limites de couverture assumées

Connecteur double de test appliquant les contrats réels avec les primitives des codecs réels ; le serveur de production coordnet (admission multi-connexions, résolution distribuée, recettes R1-R20, stress P1-P9) n'est pas dupliqué. Documentation en tête des fichiers du banc.

## 6. Qualification — VPS uniquement (règle du pilote)

Aucun job GitHub Actions. Qualification sur le VPS (workspace vibemcp) : go vet, go test du banc pile, moteur 74/74, TCC 23/23, régénération des vecteurs à l'identique.

## 6bis. Signalé au pilote (hors mission)

Le profil RAIL n'a pas de négociation v2 : une session multiprofils ou un accord v2 pour RAIL exigerait une décision protocolaire. À arbitrer séparément ; aucune modification de codec dans cette mission.

## 7. Périmètre hors mission

Aucune modification des codecs, de l'AdaptateurLang, du serveur de production. Aucune clé, fail-closed partout.

## 8. Critères de réception

17 vecteurs déterministes régénérés à l'identique ; tests P1-P7 PASS avec preuves explicites ; moteur 74/74 et TCC 23/23 inchangés ; limites de couverture documentées ; verdict de réception de l'IA partenaire sur le code réel.
