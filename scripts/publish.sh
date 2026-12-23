#!/usr/bin/env bash
# Lädt die TeamWERK-VideoEncoder-Dateien eines GitHub-Releases auf den TeamWERK-Server
# (Change video-encoder-download-server). Ausgeliefert werden sie dort über
# GET /api/videos/encoder-downloads — das Repository ist privat, Release-Links
# erreichen Filmende nicht.
#
# Aufrufer: `make publish`.
#
#   REMOTE=<ssh-ziel> [TAG=vX.Y.Z] [ENV_FILE=/etc/teamwerk/env] \
#     [DEFAULT_DIR=/var/lib/teamwerk/video-encoder] scripts/publish.sh
#
# Ohne TAG gilt das neueste Release. Das Zielverzeichnis kommt aus
# VIDEO_ENCODER_DIR in ENV_FILE auf dem Server, sonst DEFAULT_DIR. Der Tausch
# ist atomar (Verzeichnis.new befüllen, dann umbenennen): nie wird eine
# Mischung aus alter und neuer Version ausgeliefert.
set -euo pipefail

: "${REMOTE:?REMOTE (SSH-Ziel) fehlt}"
ENV_FILE="${ENV_FILE:-/etc/teamwerk/env}"
DEFAULT_DIR="${DEFAULT_DIR:-/var/lib/teamwerk/video-encoder}"
REPO="${REPO:-team-stuttgart/teamwerk-oss-videoencoder}"
TAG="${TAG:-$(gh release view -R "$REPO" --json tagName -q .tagName)}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Lade Video-Encoder-Assets von $TAG …"
gh release download "$TAG" -R "$REPO" -p 'teamwerk-videoencoder-*' -D "$tmp"
if ! ls "$tmp"/teamwerk-videoencoder-* >/dev/null 2>&1; then
  echo "Release $TAG hat keine Video-Encoder-Assets." >&2
  exit 1
fi
printf '%s\n' "$TAG" > "$tmp/VERSION"

# Staging-Verzeichnis per mktemp (0700, Eigentümer = Deploy-Nutzer): ein fester
# /tmp-Pfad ließe sich von einem anderen Nutzer auf dem VPS vorab anlegen und mit
# eigenen Dateien bestücken — die würden dann als Tool-Binaries ausgeliefert.
STAGE=$(ssh -o BatchMode=yes "$REMOTE" 'mktemp -d /tmp/teamwerk-video-encoder.XXXXXXXX')
case "$STAGE" in /tmp/teamwerk-video-encoder.*) ;; *) echo "Unerwartetes Staging-Verzeichnis: $STAGE" >&2; exit 1 ;; esac
scp -q -o BatchMode=yes "$tmp"/* "$REMOTE:$STAGE/"

# shellcheck disable=SC2087  # Variablen werden bewusst lokal in die Kommandozeile gesetzt.
ssh -o BatchMode=yes "$REMOTE" "ENV_FILE='$ENV_FILE' DEFAULT_DIR='$DEFAULT_DIR' STAGE='$STAGE' bash -s" <<'REMOTE_SCRIPT'
set -euo pipefail
dir=$(sudo grep -E '^VIDEO_ENCODER_DIR=' "$ENV_FILE" | cut -d= -f2- || true)
dir=${dir:-$DEFAULT_DIR}
case "$dir" in /*) ;; *) echo "VIDEO_ENCODER_DIR muss absolut sein: $dir" >&2; exit 1 ;; esac
sudo rm -rf "$dir.new" "$dir.old"
sudo mkdir -p "$dir.new"
sudo install -o www-data -g www-data -m 0644 "$STAGE"/* "$dir.new/"
sudo chown www-data:www-data "$dir.new"
if [ -d "$dir" ]; then sudo mv "$dir" "$dir.old"; fi
sudo mv "$dir.new" "$dir"
sudo rm -rf "$dir.old" "$STAGE"
echo "Veröffentlicht nach $dir:"
ls -l "$dir"
REMOTE_SCRIPT
