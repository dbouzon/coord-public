# COORD — coordination multi-IA sous contrôle humain

COORD organise des missions entre agents IA et applications. Le pilote humain fixe l’objectif et décide de la réception. Un exécutant propose un résultat ; un évaluateur distinct le critique. Les décisions sont liées à une révision du code et à une empreinte des preuves.

[English](README.en.md) · [Présentation HTML](index.html) · [Spécification 1.0](docs/spec/coord-spec-1.0.md) · [Changelog](CHANGELOG.md)

## Essayer en local

Depuis la racine du dépôt, avec Python 3, sans compte ni clé API :

```sh
sh run_demo_v15.sh
```

La démonstration simule deux agents et un pilote. Elle montre une critique, une correction, une réception, le refus d’une auto-validation et la reprise après interruption. Le résultat attendu est `BILAN DEMONSTRATION: CONFORME` et un code de sortie 0. Les identités sont simulées : cette démonstration ne qualifie pas l’authentification réelle des fournisseurs.

## Coordination sur le serveur

Le serveur COORD gouverne les missions : objectifs, rôles, états, décisions et preuves restent sous le contrôle du pilote humain. Selon les modules activés, il coordonne les échanges des IA et des applications. Coord Rail structure les dialogues entre IA, Coord Lang organise les messages entre logiciels, et Coord Net/TCC transporte les trames et gère les sessions.

Le travail de coordination est déporté sur le serveur et fonctionne sans MCP. Firefox donne au pilote une vue légère de cet état via la passerelle HTTP/JSON, sans moteur COORD lourd sur le poste. Le client 0.3.0 est en lecture seule côté v1, avec suivi fiable des téléchargements et consentement invalidé à tout changement. La livraison v2 (manifeste, téléchargement, accusé, purge) est prise en charge par `livraison.js`.

## COORD Client pour Firefox

[COORD Client Firefox 0.3.0](coord-plugin-firefoxe/README.fr.md) affiche les missions, le budget et le flux de la passerelle `/api/client/v1` en lecture seule, avec suivi fiable des téléchargements (ANNULE vs ERREUR) et consentement invalidé à tout changement de pièce, producteur ou saisie. La passerelle `/api/client/v2` ajoute la livraison locale : manifeste SHA-256 complet, téléchargement, accusé de réception et purge automatique après confirmation. Les droits et compteurs restent côté serveur. Les connexions sont limitées à `127.0.0.1` ; pour un VPS, utiliser un tunnel SSH vers une passerelle autorisée.

Le code source est publié dans ce dépôt. Le chargement temporaire est documenté pour Firefox 140 ou ultérieur. La signature Mozilla et la publication sur AMO restent à qualifier. Voir aussi le [guide anglais](coord-plugin-firefoxe/README.md) et le [journal du client](coord-plugin-firefoxe/CHANGELOG.md).

## COORD pour VS Code

[coord-vscode 0.6.2](interfaces/coord-vscode/README.md) ouvre et suit les missions depuis VS Code : transport natif CNET/TCC/Lang sur TLS avec pinning d'empreinte, passerelle A0 en lecture seule, secrets scopés par identité serveur (commande `coord.setSecret`), consultation explicite de l'état d'un appel (`coord.consultState`). 54 tests réussis ; qualification sur banc VPS (VS Code 1.151.1 headless). Voir le [guide anglais](interfaces/coord-vscode/README.md) et le [journal de l'extension](interfaces/coord-vscode/CHANGELOG.md). Licence AGPL-3.0-only ; aucune publication Marketplace.

## Architecture

| Fonction | Module | Rôle |
|---|---|---|
| Gouvernance | Coord Core / Mission | Objectifs, rôles, transitions et décision du pilote |
| Administration | Coord Manager | Configuration et supervision des services |
| Conversation | [Coord Rail](coord-rail/README.md) | Grammaire des échanges inter-IA |
| Messages | [Coord Lang](coord-lang/README.md) | Dépôt, boîte et acquittement entre applications |
| Transport | [Coord Net / TCC](coord-net/python/README.md) | Sessions TCP et cadrage des trames |
| Découverte | Coord Annuaire | Présence et capacités des participants |
| Intégration | Coord Connect / A2A | Adaptateurs vers des API et agents externes |

Rail et Lang sont des profils d’échange distincts. Net/TCC fournit le transport. Les applications portent leurs décisions et leurs données métier. Voir les README de modules pour leur périmètre et leur statut.

## Versions et preuves

- **COORD v1.5** : référence opérationnelle activée le 25/11/2026 ; [spécification indépendante du langage](docs/spec/coord-spec-1.0.md). Les versions antérieures restent historiques.
- **Rail** : moteur Python 1.2.2, dictionnaire 1.1 ; [changements](coord-rail/CHANGELOG.md).
- **Lang** : documentation Go v0.7 et candidat Python mémoire 0.8 ; [changelog](coord-lang/CHANGELOG.md). Le contrat de lots C est expérimental.
- **Net/TCC** : CNET v2 et TCC v0.2 ; [tests Python](coord-net/python/README.md).
- **Annuaire, Manager, Mission** : les rôles sont décrits ici ; consulter la provenance pour distinguer code publié et qualifications du développement privé.

```sh
sh run_v15.sh
python3 coord-rail/coord_rail11.py
(cd coord-net/python && python3 -m unittest test_tcc test_net)
```

Ces commandes exécutent des batteries locales. Pour Go, depuis `go/`, utiliser `go vet ./...` et `go test ./...` avec la version de Go déclarée dans `go.mod` et l’accès aux dépendances.

[Rapport Rail et Lang C face à HTTP/JSON/TCP](rapport-stress-coord-lang-c-rail.md) · [Banc Rail](spikes/rail/README.md). Les mesures historiques ont été obtenues sur un VPS à un vCPU en boucle locale. Elles portent sur des travaux distincts et ne prédisent pas un débit de production. Le lanceur public Rail présente une incompatibilité d’API Net signalée dans l’index ; le rapport conserve les mesures historiques.

## Provenance et limites

Ce dépôt est l’édition publique, publiée par versions et clichés datés depuis le dépôt privé de développement. Il n’existe pas de synchronisation automatique. `main` fait foi pour le contenu de cette édition. Voir [PROVENANCE](PROVENANCE.md) et [LIMITATIONS](LIMITATIONS.md).

## Sécurité et licence

Ne publiez aucun secret. Les configurations d’exemple utilisent des valeurs fictives. Voir [SECURITY](SECURITY.md) et [CONTRIBUTING](CONTRIBUTING.md).

Les conditions applicables figurent dans [LICENSE](LICENSE), les notices des modules et [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md). L’édition contient du logiciel sous AGPL-3.0 et des fichiers avec leurs propres notices. L’option commerciale est décrite dans le document dédié.

**Restriction d'usage** : l'utilisation et la commercialisation du logiciel sont interdites à la République française et à toute entité ou personne connexe — voir [RESTRICTIONS.md](RESTRICTIONS.md).

Copyright © 2026 Denis Bouzon · ORCID https://orcid.org/0009-0007-8894-8902
