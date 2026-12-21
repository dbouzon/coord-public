# COORD Manager — premier lot
*Lire ce document en [anglais](README.en.md).*

Service Go avec interface HTML embarquée. Ce lot fournit un catalogue de sources, un inventaire local déclaré et un contrôle ponctuel des ports IPv4 loopback. Les versions propres aux modules, l’installation et les paramètres modifiables restent à qualifier. Le SHA GitHub affiché désigne le dépôt entier.

## Démarrage

Depuis `go/` avec Go 1.27 selon le module du dépôt

```sh
go test ./cmd/coord-manager
go build -o coord-manager ./cmd/coord-manager
./coord-manager -api-catalogue ../docs/catalogue/api.json
```

Ouvrir l’URL loopback affichée et saisir le jeton de session affiché dans la console. L’interface ne conserve pas le jeton dans le stockage du navigateur. Le processus refuse une adresse d’écoute non loopback. Ne pas exposer ce prototype sur Internet.

## COORD OpenAPI

Le bandeau affiche COORD OpenAPI. Le paramètre `-api-catalogue` désigne le fichier public `docs/catalogue/api.json`. La fiche lit les fournisseurs et tarifs documentés via `GET /api/openapi/catalogue`, protégé par le jeton de session. Sans chemin valide, le serveur répond 503. Le bouton relit le fichier local sans contacter les fournisseurs. Les tarifs sont indicatifs. La collecte, la configuration et l’activation restent à réaliser.

## GitHub privé

La synchronisation est déclenchée par le bouton. Fournir `COORD_GITHUB_TOKEN` dans l’environnement du service avec un accès en lecture au dépôt si nécessaire. Ne jamais placer le jeton dans le dépôt. La synchronisation lit uniquement le commit de `main`.

## Inventaire facultatif

Passer `-inventory /chemin/inventory.json` pour afficher les versions déclarées. Exemple de format, avec un SHA réel à renseigner

```json
[
  {"id":"engine","version":"v1.5","commit":"0123456789abcdef0123456789abcdef01234567"}
]
```

Les identifiants sont ceux du catalogue. Ce fichier ne prouve pas qu’un service tourne. En son absence, l’état reste non configuré. Le contrôle des ports 49152–49280 teste des liaisons TCP IPv4 temporaires sur 127.0.0.1. Il ne consulte pas les quarantaines de COORD Net et ne réserve aucun port.

## Périmètre

Aucune installation privilégiée, mutation de service ou requête LLM. Les manifestes de distribution, la détection systemd, les réglages, les secrets et la négociation des protocoles restent à réaliser dans les lots suivants. La réception indépendante porte sur le SHA soumis.

## Licence

AGPL-3.0. Voir [LICENSE](LICENSE).
