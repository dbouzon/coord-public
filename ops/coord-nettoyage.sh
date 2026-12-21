#!/usr/bin/env bash
# coord-nettoyage — nettoyage SAIN du disque système (sda1) du VPS COORD.
# Version maison (pilote 09/12/2026), même philosophie que coord-deploy :
# rien de supprimé sans dry-run préalable, codes d'erreur stables, aucune
# donnée métier dans la sortie (emails, secrets, noms de missions).
#
# Copyright 2026 Denis Bouzon — SPDX-License-Identifier: AGPL-3.0-only
#
# Actions (standard, idempotentes, sans perte de données métier) :
#   1. cache APT (paquets .deb)             : apt clean
#   2. paquets orphelins + vieux kernels     : apt autoremove --purge
#   3. journal systemd plafonné              : journalctl --vacuum-size
#   4. anciennes révisions snap désactivées  : snap remove
#   5. option --retention : coord-deploy --retention (ARCHIVE, jamais
#      de suppression : invariant maison)
#   6. option --archives J : purge MANUELLE PILOTE (décision du 09/12/2026,
#      VPS light, GitHub = sauvegarde de référence) des blocs de
#      /srv/coord/private/archive plus vieux que J jours. Les releases
#      actives et les 5 dernières ne sont JAMAIS touchées : seul le
#      contenu du dossier archive est concerné, et tout y est
#      reconstruisable depuis le git (coord-deploy --build).
#
# Usage :
#   coord-nettoyage --dry-run    # diagnostic seul, AUCUNE écriture
#   coord-nettoyage              # exécution (après un dry-run lu)
#   coord-nettoyage --retention  # + archivage des releases COORD
#   coord-nettoyage --archives 15 # + purge des blocs d'archive > 15 jours
#
# Codes : [OK], [DRY_RUN], [ARG_INVALIDE], [NETTOYAGE_ECHEC], [DISQUE_ETAT].

set -euo pipefail

JOURNAL_QUOTA="200M"
LIBRE_MIN_MO=1024
MODE_DRY=0
MODE_RETENTION=0
ARCHIVES_JOURS=0

while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run) MODE_DRY=1 ;;
    --retention) MODE_RETENTION=1 ;;
    --archives)
      shift
      case "$1" in
        ''|*[!0-9]*) echo "[ARG_INVALIDE] --archives exige un nombre de jours"; exit 1 ;;
        *) ARCHIVES_JOURS="$1" ;;
      esac
      ;;
    *) echo "[ARG_INVALIDE] option inconnue : $1"; exit 1 ;;
  esac
  shift
done

libre_maintenant() { df -BM --output=avail / | tail -1 | tr -dc '0-9'; }
taille_rep() { du -sm "$1" 2>/dev/null | cut -f1 || true; }

AVANT=$(libre_maintenant)
if [ "$MODE_DRY" = 1 ]; then echo "== coord-nettoyage (DRY-RUN) =="; else echo "== coord-nettoyage (EXECUTION) =="; fi
echo "disque / : $AVANT Mo libres"

CACHE_APT=$(taille_rep /var/cache/apt/archives)
echo "1. cache APT : $CACHE_APT Mo dans /var/cache/apt/archives"
if [ "$MODE_DRY" = 0 ] && [ "$CACHE_APT" -gt 0 ]; then
  apt-get clean || { echo "[NETTOYAGE_ECHEC] apt clean"; exit 1; }
fi

if [ "$MODE_DRY" = 1 ]; then
  echo "2. autoremove (simulation, 10 premières lignes) :"
  apt-get -s autoremove --purge | grep -E '^(Remv|[0-9]+ mis)' | head -10 || true
else
  echo "2. autoremove :"
  apt-get autoremove --purge -y | tail -3 || { echo "[NETTOYAGE_ECHEC] autoremove"; exit 1; }
fi

USAGE_JOURNAL=$(journalctl --disk-usage 2>/dev/null | head -1 || echo "journal illisible")
echo "3. journal systemd : $USAGE_JOURNAL (plafond $JOURNAL_QUOTA)"
if [ "$MODE_DRY" = 0 ]; then
  journalctl --vacuum-size="$JOURNAL_QUOTA" >/dev/null 2>&1 || { echo "[NETTOYAGE_ECHEC] journalctl vacuum"; exit 1; }
fi

if command -v snap >/dev/null 2>&1; then
  SNAPS=$(snap list --all 2>/dev/null | awk '/désactivé|disabled/ {print $1, $3}' || true)
  if [ -n "$SNAPS" ]; then
    echo "4. révisions snap désactivées :"
    echo "$SNAPS"
    if [ "$MODE_DRY" = 0 ]; then
      snap list --all | awk '/désactivé|disabled/ {print $1"--"$3}' | \
        xargs -r -n1 snap remove >/dev/null 2>&1 || { echo "[NETTOYAGE_ECHEC] snap remove"; exit 1; }
    fi
  else
    echo "4. snap : aucune révision désactivée"
  fi
fi

if [ "$MODE_RETENTION" = 1 ]; then
  echo "5. coord-deploy --retention :"
  if [ "$MODE_DRY" = 1 ]; then
    coord-deploy --retention --dry-run || echo "   (à lancer en root avec sudo)"
  else
    coord-deploy --retention || { echo "[NETTOYAGE_ECHEC] retention"; exit 1; }
  fi
fi

if [ "$ARCHIVES_JOURS" -gt 0 ]; then
  DOSSIER_ARCHIVE="/srv/coord/private/archive"
  if [ -d "$DOSSIER_ARCHIVE" ]; then
    VIEUX=$(find "$DOSSIER_ARCHIVE" -mindepth 1 -maxdepth 1 -type d -mtime +"$ARCHIVES_JOURS" 2>/dev/null || true)
    TAILLE_ARCHIVE=$(du -sm "$DOSSIER_ARCHIVE" 2>/dev/null | cut -f1 || true)
    if [ -n "$VIEUX" ]; then
      echo "6. archives > $ARCHIVES_JOURS jours (dossier : $TAILLE_ARCHIVE Mo) :"
      echo "$VIEUX" | sed "s|$DOSSIER_ARCHIVE/||" | head -10
      N_BLOCS=$(echo "$VIEUX" | wc -l)
      [ "$(echo "$VIEUX" | tail -1)" = "" ] && N_BLOCS=$((N_BLOCS-1))
      echo "   ... $N_BLOCS bloc(s) concerne(s)"
      if [ "$MODE_DRY" = 0 ]; then
        echo "$VIEUX" | xargs -r rm -rf || { echo "[NETTOYAGE_ECHEC] purge archives"; exit 1; }
      fi
    else
      echo "6. archives : aucun bloc plus vieux que $ARCHIVES_JOURS jours"
    fi
  else
    echo "6. archives : dossier $DOSSIER_ARCHIVE introuvable"
  fi
fi

APRES=$(libre_maintenant)
GAGNE=$((APRES-AVANT))
if [ "$MODE_DRY" = 1 ]; then
  echo "== dry-run terminé : aucune écriture =="
  echo "[DRY_RUN] $AVANT Mo libres (aucun changement)"
else
  echo "== terminé : $GAGNE Mo libérés, $APRES Mo libres =="
  if [ "$APRES" -lt "$LIBRE_MIN_MO" ]; then
    echo "[DISQUE_ETAT] ATTENTION : moins de $LIBRE_MIN_MO Mo libres"
  fi
  echo "[OK] gain=$GAGNE Mo libre=$APRES Mo quota_journal=$JOURNAL_QUOTA"
fi
