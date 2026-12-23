#!/usr/bin/env bash
# Windows x64 auf dem Mac quer übersetzt (MinGW für CGo): EXE mit eingebettetem ffmpeg,
# GUI-Subsystem und Icon, dazu die ffmpeg-Lizenztexte als ZIP. Aufruf über `make dist-windows`.
set -euo pipefail
version=$1 build=$2 app=$3 appid=$4 asset=$5
cd "$(dirname "$0")/.."
# fyne package zählt Build in FyneApp.toml hoch: danach wiederherstellen (sauberer Release-Stand)
cp FyneApp.toml FyneApp.toml.orig
trap 'mv -f FyneApp.toml.orig FyneApp.toml' EXIT
command -v "${WIN_CC:-x86_64-w64-mingw32-gcc}" >/dev/null || { echo "MinGW fehlt: brew install mingw-w64" >&2; exit 1; }
rm -rf build/windows && mkdir -p build/windows/licenses dist
scripts/fetch-ffmpeg.sh win32-x64
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="${WIN_CC:-x86_64-w64-mingw32-gcc}" \
  build/fyne package --os windows --release --name "$app" --app-id "$appid" \
  --app-version "$version" --app-build "$build"
exe="dist/$asset-$version-windows-x64.exe"
mv "$app.exe" "$exe"
cp internal/ffmpegbin/bin/ffmpeg.{LICENSE,README,SOURCE} build/windows/licenses/
(cd build/windows/licenses && rm -f "../../../dist/$asset-$version-ffmpeg-licenses-windows.zip" && zip -qr "../../../dist/$asset-$version-ffmpeg-licenses-windows.zip" .)
rm -f internal/ffmpegbin/bin/ffmpeg.*
echo "Windows: $exe"
