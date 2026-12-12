# Mise en service coordhub — preparation (M-COORD-NET-03, 10/12/2026)

Etat : PREPARATION UNIQUEMENT. Aucun service lance, aucun port ouvert,
aucune modification systeme effectuee par la mission. Tout ce qui suit
s'execute par le pilote depuis un terminal root du VPS.

## 1. Binaire coordhub

Le paquet coordnet fournit la librairie (NouveauHub, OuvrirRegistre) ;
le point d'entree cmd/coordhub reste a creer a la mise en service
(petit main.go : flags -db et -adresse, AjouterNoeud via CLI admin).
Alternativement, le hub peut etre embarque dans un service existant.

Construire (toolchain /usr/local/bin/go) :
  cd /srv/coord/depot/go && go build -o /srv/coord/private/coordhub/coordhub ./cmd/coordhub

## 2. Jetons de nceuds (fichiers de confiance, jamais en depot)

  /srv/coord/private/config/coordhub.env :
    # vide ou variables d'environnement du service
  Enregistrement des nceuds (empreinte SHA-256 seule en base) :
    coordhub -db ... -admin-noeud <nom> <jeton>   (a implementer avec cmd)
  Chaque jeton : aleatoire >= 32 octets, genere par le pilote,
  depose hors du repo (fichier de confiance chmod 600).

## 3. Systemd

  cp deploy/coordnet/coordhub.service /etc/systemd/system/
  systemctl daemon-reload
  systemctl enable --now coordhub   # activation = decision pilote

## 4. Caddy TLS (seulement pour un reseau reel multi-VPS)

  cp deploy/coordnet/Caddyfile (adapte) /etc/caddy/
  systemctl reload caddy
  Pare-feu : ouvrir UNIQUEMENT 443/tcp vers Caddy ; le hub reste en
  loopback ; les nceuds distants sortent en HTTPS (aucun port ouvert).

## 5. Recette avant mise en service reelle

  go run ./cmd/harnais-coordnet v042   # CONFORME attendu
  Puis recette T8.3 sur deux machines reelles (des que provisionnees).

Securite : aucun secret en depot ; jetons en empreinte SHA-256 en base ;
fail-closed ; logs sans jetons ; SEC-01 : toute activation est pilote.
