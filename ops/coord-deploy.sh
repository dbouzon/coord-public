#!/bin/bash
# coord-deploy — déploiement sécurisé de COORD sur le VPS (spec M-COORD-DEPLOY-01 v0.2, actualise bare-local 03/12/2026)
# Copyright 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
#
# Usage :
#   coord-deploy <sha8> --front <nom-front> [--notes "..."]   bascule vers une release déposée
#   coord-deploy --build <sha> --front <nom-front> [--notes "..."]  fetch + tests + build + bascule
#   coord-deploy --sante                                        contrôles santé seuls
#   coord-deploy --retention [--dry-run]                        rétention 5 + archive
#   coord-deploy --rollback                                     liste les blocs rollback disponibles
#
# Garanties (spec v0.2) : étape 0 = pré-contrôle santé AVANT toute écriture (refus si état
# dégradé) ; verrou ; seuils disque ; backups horodatés ; contrôles santé bloquants ;
# rollback automatique vers l'état vérifié sain ; journalisation en whitelist stricte +
# grep anti-fuite ; messages [CODE] message — remédiation ; aucun secret affiché/journalisé.

set -euo pipefail

PRIVE="/srv/coord/private"
UNIT="/etc/systemd/system/coord-front.service"
LOCK="/run/coord-deploy.lock"
LOG_DIR="$PRIVE/recette"
DEPLOY_LOG="$LOG_DIR/deploys.log"
REL="$PRIVE/release-actuelle.txt"
URL_LOCAL="http://127.0.0.1:8090/api/sante"
URL_LOCAL_ETAT="http://127.0.0.1:8090/api/console/etat"
URL_PUBLIC="https://coord.anhydra.fr/api/sante"
SEUIL_DISQUE_KO=1048576          # 1 Go (tous modes)
SEUIL_DISQUE_BUILD_KO=1572864    # 1,5 Go (mode build)
SEUIL_RAM_MO=700                  # RAM disponible minimale pour le build
REPO_GIT="/home/ubuntu/repos/coord.git"   # bare local du VPS : reference unique
REPO_DIR="$PRIVE/workspace/deploy-src"
REPO_GO_DIR="$REPO_DIR/go"   # le module Go vit sous go/ dans le repo
GOCACHE_DIR="$PRIVE/workspace/gocache"
KEEP_RELEASES=5
KEEP_FRONTS=5
DATE=$(date +%Y%m%d-%H%M%S)

die() { # $1 = CODE, $2 = message, $3 = remédiation
  printf '[%s] %s — %s\n' "$1" "$2" "$3" >&2
  exit 1
}
info() { printf '[INFO] %s\n' "$*"; }

sante_active() {
  systemctl is-active coord-front >/dev/null 2>&1
}
sante_http() {
  curl -fsS --max-time 10 "$1" >/dev/null 2>&1
}
etat_sain() {
  sante_active && sante_http "$URL_LOCAL" && sante_http "$URL_LOCAL_ETAT" && sante_http "$URL_PUBLIC"
}
disque_libre_ko() { df -k / | awk 'NR==2 {print $4}'; }
ram_dispo_mo() { free -m | awk '/^Mem:/ {print $7}'; }

# Journalisation en whitelist stricte : champs typés uniquement, aucune sortie brute.
journaliser() { # $1 verdict $2 sha $3 front $4 duree $5 empreinte_index $6 detail-court
  local bloc
  bloc=$(printf '%s | %s | %s | %s | %s | %s | %s\n' \
    "$(date -Is)" "$1" "$2" "${3:-}" "${4:-}" "${5:-}" "${6:-}")
  # Grep anti-fuite systématique avant écriture (spec v0.2 §3.N1-6).
  if printf '%s' "$bloc" | grep -qEi 'sk-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{36,}|github_pat_|AIza[0-9A-Za-z_-]{35}|COORD_SMTP_CLE|secret_session|BEGIN (RSA|OPENSSH)'; then
    die "JOURNAL_FUITE_POTENTIEL" "bloc de journal rejeté par le filtre anti-fuite" "contacter le pilote, ne pas relancer"
  fi
  mkdir -p "$LOG_DIR"
  printf '%s\n' "$bloc" >> "$DEPLOY_LOG"
}

verrou_acquerir() {
  if [ -e "$LOCK" ]; then
    local age pid
    pid=$(cat "$LOCK" 2>/dev/null || true)
    age=$(( $(date +%s) - $(stat -c %Y "$LOCK" 2>/dev/null || date +%s) ))
    if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
      die "VERROU_OCCUPE" "un déploiement est en cours (pid $pid)" "attendre la fin ou vérifier $LOCK avec le pilote"
    fi
    if [ "$age" -gt 1800 ]; then
      info "verrou périmé (>30 min, pid mort) : nettoyage"
    else
      die "VERROU_OCCUPE" "verrou récent sans processus vivant" "attendre 30 min ou vérifier $LOCK avec le pilote"
    fi
  fi
  echo $$ > "$LOCK"
}
verrou_liberer() { rm -f "$LOCK"; }
trap verrou_liberer EXIT

mode_sante() {
  if etat_sain; then info "état sain (actif, sante 200 local+public, etat 200)"; exit 0
  else die "PRECONTROLE_ETAT_DEGRADE" "état courant NON sain" "coordonner avec le pilote avant toute opération" ; fi
}

# --- Pré-contrôles communs à tout déploiement (étape 0 + 1 de la spec) ---
precontroles() { # $1=sha $2=front $3=binaire
  # Étape 0 : santé de l'état courant AVANT toute écriture.
  if ! etat_sain; then
    journaliser "REFUS_ETAT_DEGRADE" "$1" "$2" 0 "-" "precontrole"
    die "PRECONTROLE_ETAT_DEGRADE" "l'état en service n'est pas sain : déploiement refusé, la décision est remise au pilote" "lancer coord-deploy --sante, diagnostiquer, décision pilote"
  fi
  # Étape 1 : cohérence + seuil disque.
  local libre; libre=$(disque_libre_ko)
  [ "$libre" -ge "$SEUIL_DISQUE_KO" ] || die "DISQUE_INSUFFISANT" "disque libre ${libre} Ko < seuil ${SEUIL_DISQUE_KO} Ko" "libérer de l'espace ou lancer coord-deploy --retention (décision pilote)"
  [ -x "$3" ] || die "MANIFESTE_INVALIDE" "binaire absent ou non exécutable : $3" "déposer la release dans $PRIVE/releases/<sha>/ (mode --build pour la construire sur place)"
  [ -d "$PRIVE/fronts/$1/$2" ] || die "MANIFESTE_INVALIDE" "front absent : $PRIVE/fronts/$1/$2" "déposer le front et son manifeste avant déploiement"
  [ -f "$PRIVE/fronts/$1/$2/index.html" ] || die "MANIFESTE_INVALIDE" "index.html absent dans le front" "front incomplet, redéposer"
}

# --- Bascule (étapes 2-3) ---
BAK_UNIT=0   # 1 si l'unit a été réécrite (un rollback doit alors restaurer le backup)
bascule() { # $1=sha_complet_ou_8 $2=front $3=binaire
  local bin="$3" frontdir="$PRIVE/fronts/$1/$2"
  # Backups horodatés SI modification (l'unit ne change que si les chemins changent).
  if grep -qF "$bin" "$UNIT" && grep -qF "$frontdir" "$UNIT"; then
    info "unit déjà sur ces chemins : pas de backup ni de rewrite nécessaire"
  else
    BAK_UNIT=1
    cp -a "$UNIT" "$UNIT.avant-$DATE"
    [ -f "$PRIVE/config/gateway.json" ] && cp -a "$PRIVE/config/gateway.json" "$PRIVE/config/gateway.json.avant-$DATE"
    # Réécriture sécurisée : on régénère la ligne ExecStart depuis les chemins validés.
    # Aucune expansion non quotée ne touche un chemin racine (leçon DEP-01).
    local new_unit="$UNIT.nouveau-$DATE"
    awk -v bin="$bin" -v front="$frontdir" '
      /^ExecStart=/ {
        n = split($0, a, " ")
        out = "ExecStart=" bin
        skip = 0
        for (i = 2; i <= n; i++) {
          if (skip) { skip = 0; continue }
          if (a[i] == "-front") { out = out " -front " front; skip = 1; continue }
          if (a[i] ~ /^-front=/) { out = out " -front=" front; continue }
          out = out " " a[i]
        }
        print out
        next
      }
      { print }
    ' "$UNIT" > "$new_unit"
    # Validation de l'unit réécrite : une seule ExecStart, chemins présents et existants.
    [ "$(grep -c '^ExecStart=' "$new_unit")" -eq 1 ] || { rm -f "$new_unit"; die "MANIFESTE_INVALIDE" "unit réécrite invalide (ExecStart != 1)" "restaurer depuis $UNIT.avant-$DATE" ; }
    grep -qF "$bin" "$new_unit" && grep -qF "$frontdir" "$new_unit" \
      || { rm -f "$new_unit"; die "MANIFESTE_INVALIDE" "chemins absents de l'unit réécrite" "restaurer depuis $UNIT.avant-$DATE" ; }
    mv "$new_unit" "$UNIT"
    systemctl daemon-reload
  fi
  systemctl restart coord-front
}

# --- Contrôles post-bascule (étape 4) ---
sante_post() { # $1=frontdir
  local i
  for i in 1 2 3 4 5; do
    sleep 2
    if sante_active && sante_http "$URL_LOCAL" && sante_http "$URL_LOCAL_ETAT"; then
      sante_http "$URL_PUBLIC" || return 1
      # Empreinte du front servi vs déployé : sur un asset servi verbatim
      # (le binaire génère la page d'accueil /, index.html n'est pas servi brut).
      local servi depose temoin
      temoin="$1/style.css"
      [ -f "$temoin" ] || temoin="$1/js/app.js"
      servi=$(curl -fsS --max-time 10 "https://coord.anhydra.fr/${temoin#$1/}" | sha256sum | cut -d' ' -f1)
      depose=$(sha256sum "$temoin" | cut -d' ' -f1)
      [ "$servi" = "$depose" ] || return 1
      return 0
    fi
  done
  return 1
}

# --- Rollback automatique (étape 5) : retour vers l'unit/config sauvegardées ---
rollback_auto() { # $1=date des backups
  info "échec des contrôles santé : rollback automatique"
  local ok=0
  if [ -f "$UNIT.avant-$1" ]; then
    cp -a "$UNIT.avant-$1" "$UNIT"
    ok=1
  fi
  if [ -f "$PRIVE/config/gateway.json.avant-$1" ]; then
    cp -a "$PRIVE/config/gateway.json.avant-$1" "$PRIVE/config/gateway.json"
  fi
  systemctl daemon-reload
  systemctl restart coord-front
  sleep 3
  if etat_sain; then
    journaliser "ROLLBACK_OK" "-" "-" 0 "-" "retour état précédent sain"
    info "rollback effectif : état précédent rétabli et sain"
  else
    journaliser "ROLLBACK_ETAT_DEGRADE" "-" "-" 0 "-" "retour non sain : décision pilote"
    die "SANTE_ECHEC_ROLLBACK" "rollback exécuté mais l'état n'est pas sain" "urgence pilote : minssh/console, diagnostics systemd et /srv/coord/recette/deploys.log"
  fi
  # Un backup n'est requis que si l'unit a été réécrite (sinon rollback = restart seul).
  if [ "$BAK_UNIT" -eq 1 ]; then
    [ "$ok" -eq 1 ] || die "SANTE_ECHEC_ROLLBACK" "pas de backup d'unit pour $1 alors que l'unit avait été réécrite" "urgence pilote : restaurer une unit connue saine"
  fi
}

# --- Mise à jour de release-actuelle.txt (étape 6, gabarit) ---
maj_release_txt() { # $1=sha $2=front $3=binaire $4=notes
  local bin_sha
  bin_sha=$(sha256sum "$3" | cut -d' ' -f1)
  if [ -f "$REL" ]; then cp -a "$REL" "$REL.avant-$DATE"; fi
  {
    printf 'RELEASE ACTUELLE — coord.anhydra.fr — %s\n' "$(date +%Y-%m-%d)"
    printf '=================================================\n\n'
    printf 'Release      : %s\n' "$1"
    printf 'Front servi  : %s/fronts/%s/%s\n' "$PRIVE" "$1" "$2"
    printf 'Binaire      : %s\n              sha256 %s\n' "$3" "$bin_sha"
    printf 'Unit         : coord-front.service\n'
    printf 'Notes        : %s\n' "${4:-déploiement coord-deploy}"
    printf 'Journal      : %s\n' "$DEPLOY_LOG"
    printf '\nRollback (retour à l état du %s)\n' "$DATE"
    printf '1. sudo cp -a %s.avant-%s %s\n' "$UNIT" "$DATE" "$UNIT"
    printf '2. sudo systemctl daemon-reload && sudo systemctl restart coord-front\n'
    printf '\nPrecedent   : release citée dans %s.avant-%s\n' "$REL" "$DATE"
  } > "$REL"
  info "release-actuelle.txt mis à jour (précédent sauvegardé .avant-$DATE)"
}

# --- Rétention (rétention 5 + archive, jamais de suppression) ---
retention() { # $1 = dry_run(1) ou réel(0)
  local dry="$1" base="$PRIVE/archive/$DATE"
  local -a a_archiver=()
  local r f
  # Releases : celles citées dans REL et ses 3 derniers backups sont protégées.
  local -a proteges=()
  proteges+=("$(grep -m1 '^Release' "$REL" | awk '{print $3}' || true)")
  for f in $(ls -t "$REL".avant-* 2>/dev/null | head -3); do
    proteges+=("$(grep -m1 '^Release' "$f" | awk '{print $3}' || true)")
  done
  local count=0
  for r in $(ls -t "$PRIVE/releases" | grep -v '^release-actuelle'); do
    count=$((count+1))
    [ "$count" -le "$KEEP_RELEASES" ] && continue
    case " ${proteges[*]} " in *" $r "*) continue ;; esac
    a_archiver+=("releases/$r")
  done
  count=0
  for r in $(ls -t "$PRIVE/fronts"); do
    count=$((count+1))
    [ "$count" -le "$KEEP_FRONTS" ] && continue
    a_archiver+=("fronts/$r")
  done
  if [ ${#a_archiver[@]} -eq 0 ]; then info "rétention : rien à archiver"; return 0; fi
  if [ "$dry" -eq 1 ]; then
    info "rétention DRY-RUN, seraient archivés :"
    printf '  %s\n' "${a_archiver[@]}"
    return 0
  fi
  local libre; libre=$(disque_libre_ko)
  [ "$libre" -ge "$SEUIL_DISQUE_KO" ] || die "DISQUE_INSUFFISANT" "rétention refusée : disque libre ${libre} Ko < seuil" "décision pilote"
  mkdir -p "$base"
  for r in "${a_archiver[@]}"; do
    mv "$PRIVE/$r" "$base/$(echo "$r" | tr '/' '_')"
    info "archivé : $r"
  done
  journaliser "RETENTION" "-" "-" 0 "-" "${#a_archiver[@]} elements archives"
  info "rétention : ${#a_archiver[@]} élément(s) déplacés vers $base (aucune suppression)"
}

# --- Build sur le VPS (N2) ---
build() { # $1=sha_complet $2=front $3=notes
  local libre ram
  libre=$(disque_libre_ko)
  [ "$libre" -ge "$SEUIL_DISQUE_BUILD_KO" ] || die "DISQUE_INSUFFISANT" "build refusé : disque libre ${libre} Ko < ${SEUIL_DISQUE_BUILD_KO} Ko" "lancer --retention (décision pilote)"
  ram=$(ram_dispo_mo)
  [ "$ram" -ge "$SEUIL_RAM_MO" ] || die "DISQUE_INSUFFISANT" "build refusé : RAM dispo ${ram} Mo < ${SEUIL_RAM_MO} Mo" "attendre la baisse de charge ou déposer le binaire manuellement"
  GO_BIN="$(command -v go || true)"
  [ -n "$GO_BIN" ] && [ -x "$GO_BIN" ] || die "BUILD_OUTIL_ABSENT" "toolchain Go absente sur le VPS" "installer la toolchain officielle (décision pilote, cf. spec §3.N2)"
  # Fetch depuis le bare LOCAL (reference unique). GitHub (dbouzon/coord)
  # est un miroir de backup pousse par backup-vers-github.sh : jamais lu ici.
  mkdir -p "$REPO_DIR" "$GOCACHE_DIR"
  export GOCACHE="$GOCACHE_DIR"
  if [ -d "$REPO_DIR/.git" ]; then
    git -C "$REPO_DIR" fetch --depth 50 origin || { rm -rf "$REPO_DIR"; git clone "$REPO_GIT" "$REPO_DIR"; }
  else
    git clone "$REPO_GIT" "$REPO_DIR"
  fi
  git -C "$REPO_DIR" checkout --detach "$1" \
    || die "BUILD_SHA_INTROUVABLE" "sha $1 introuvable" "verifier le sha sur le bare local (git -C /home/ubuntu/repos/coord.git log main)"
  local t0 bin_dir
  t0=$(date +%s)
  nice -n 19 "$GO_BIN" -C "$REPO_GO_DIR" vet ./cmd/coord-front/ \
    || die "BUILD_TEST_ECHEC" "go vet a échoué" "corriger sur une branche mission, relancer après fusion"
  nice -n 19 "$GO_BIN" -C "$REPO_GO_DIR" test ./cmd/coord-front/ \
    || die "BUILD_TEST_ECHEC" "go test a échoué" "corriger sur une branche mission, relancer après fusion"
  bin_dir="$PRIVE/releases/$1"
  [ -d "$bin_dir" ] || mkdir -p "$bin_dir"
  nice -n 19 env CGO_ENABLED=0 GOFLAGS=-trimpath \
    "$GO_BIN" -C "$REPO_GO_DIR" build -trimpath -o "$bin_dir/coord-front" ./cmd/coord-front/ \
    || die "BUILD_TEST_ECHEC" "go build a échoué" "diagnostiquer via le journal de build"
  chmod 755 "$bin_dir/coord-front"
  local duree=$(( $(date +%s) - t0 ))
  journaliser "BUILD_OK" "$1" "$2" "$duree" "$(sha256sum "$bin_dir/coord-front" | cut -d' ' -f1)" "ram_dispo_${ram}Mo"
  info "build terminé en ${duree}s (binaire $bin_dir/coord-front)"
}

# ============================================================
MODE="" SHA8="" SHA_COMPLET="" FRONT="" NOTES="" DRY=0
while [ $# -gt 0 ]; do
  case "$1" in
    --sante) MODE="sante" ;;
    --retention) MODE="retention" ;;
    --dry-run) DRY=1 ;;
    --rollback) MODE="rollback" ;;
    --build) MODE="build" ;;
    --front) FRONT="$2"; shift ;;
    --notes) NOTES="$2"; shift ;;
    -*) die "ARG_INVALIDE" "option inconnue : $1" "consulter coord/ops/README-deploy.md" ;;
    *) if [ -z "$SHA_COMPLET" ]; then SHA_COMPLET="$1"; else die "ARG_INVALIDE" "sha donné deux fois" "un seul sha par appel" ; fi ;;
  esac
  shift
done

[ "$(id -u)" -eq 0 ] || die "PRIVILEGES" "coord-deploy doit être exécuté en root (sudo)" "relancer avec sudo"

case "$MODE" in
  sante) mode_sante ;;
  retention) retention "$DRY" ;;
  rollback)
    info "blocs rollback (derniers backups d'unit) :"
    ls -t "$UNIT".avant-* 2>/dev/null | head -5 || info "(aucun)"
    info "procédure : cf. bloc Rollback en tête de $REL"
    ;;
  build|"")
    [ -n "$SHA_COMPLET" ] || die "ARG_INVALIDE" "sha manquant" "coord-deploy <sha> --front <nom> | --build <sha> --front <nom> | --sante | --retention"
    [ -n "$FRONT" ] || die "ARG_INVALIDE" "--front manquant" "indiquer le nom du front (ex. front-v3-38)"
    SHA8=$(echo "$SHA_COMPLET" | cut -c1-8)
    verrou_acquerir
    if [ "$MODE" = "build" ]; then
      build "$SHA_COMPLET" "$FRONT" "$NOTES"
      BIN="$PRIVE/releases/$SHA8/coord-front"
      [ -x "$BIN" ] || BIN="$PRIVE/releases/$SHA_COMPLET/coord-front"
    else
      if [ -x "$PRIVE/releases/$SHA8/coord-front" ]; then BIN="$PRIVE/releases/$SHA8/coord-front"
      elif [ -x "$PRIVE/releases/$SHA_COMPLET/coord-front" ]; then BIN="$PRIVE/releases/$SHA_COMPLET/coord-front"
      else die "MANIFESTE_INVALIDE" "binaire introuvable pour $SHA_COMPLET" "lancer en mode --build ou déposer la release" ; fi
    fi
    # Le front du mode build doit exister : le --build ne construit pas le front.
    precontroles "$SHA8" "$FRONT" "$BIN"
    t0=$(date +%s)
    bascule "$SHA8" "$FRONT" "$BIN"
    if sante_post "$PRIVE/fronts/$SHA8/$FRONT"; then
      duree=$(( $(date +%s) - t0 ))
      journaliser "DEPLOIEMENT_OK" "$SHA8" "$FRONT" "$duree" "$(sha256sum "$PRIVE/fronts/$SHA8/$FRONT/index.html" | cut -d' ' -f1)" "${NOTES:+notes_fournies}"
      maj_release_txt "$SHA8" "$FRONT" "$BIN" "$NOTES"
      retention 0 || true
      info "déploiement réussi en ${duree}s : release $SHA8, front $FRONT"
    else
      journaliser "DEPLOIEMENT_ECHEC" "$SHA8" "$FRONT" 0 "-" "controles sante"
      rollback_auto "$DATE"
      die "SANTE_ECHEC_ROLLBACK" "déploiement échoué : rollback automatique effectué (état précédent rétabli)" "diagnostiquer depuis deploys.log et les sauvegardes .avant-$DATE"
    fi
    ;;
esac
