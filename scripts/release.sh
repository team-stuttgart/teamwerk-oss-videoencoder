#!/usr/bin/env bash
# GitHub-Release vX.Y.Z mit den Dateien aus dist/ (vorher `make dist`). Aufruf über `make release`.
set -euo pipefail
version=$1 tag=v$1
cd "$(dirname "$0")/.."
[ -z "$(git status --porcelain --untracked-files=no)" ] || { echo "Arbeitskopie nicht sauber" >&2; exit 1; }
[ "$(git rev-parse --abbrev-ref HEAD)" = main ] || { echo "Release nur von main" >&2; exit 1; }
files=(dist/teamwerk-videoencoder-"$version"-*)
[ "${#files[@]}" -eq 4 ] || { echo "dist/ enthält nicht die 4 Dateien für $version: ${files[*]}" >&2; exit 1; }
git tag -a "$tag" -m "TeamWERK-VideoEncoder $version"
git push -q origin main "$tag"
prev=$(git describe --tags --abbrev=0 "$tag^" 2>/dev/null || true)
notes=$(git log --no-merges --format='- %s' ${prev:+"$prev..$tag"} | head -40)
gh release create "$tag" "${files[@]}" --title "TeamWERK-VideoEncoder $version" \
  --notes "${notes:-Erste Fassung als eigenes Repository.}"
echo "Release $tag angelegt. Auf den Server, in teamwerk-oss: make publish-encoder TAG=$tag"
