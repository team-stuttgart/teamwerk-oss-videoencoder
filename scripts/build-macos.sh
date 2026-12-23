#!/usr/bin/env bash
# macOS-DMG (Universal: Apple Silicon + Intel, ab macOS 13 wie Go 1.27) mit App und ffmpeg-Lizenztexten,
# dazu die Lizenztexte als eigenes ZIP. Aufruf über `make dist-macos`.
set -euo pipefail
version=$1 build=$2 app=$3 appid=$4 asset=$5
cd "$(dirname "$0")/.."
# fyne package zählt Build in FyneApp.toml hoch: danach wiederherstellen (sauberer Release-Stand)
cp FyneApp.toml FyneApp.toml.orig
trap 'mv -f FyneApp.toml.orig FyneApp.toml' EXIT
export MACOSX_DEPLOYMENT_TARGET=13.0
rm -rf build/macos && mkdir -p build/macos/dmg dist
lic=build/macos/licenses
for arch in arm64 amd64; do
  case "$arch" in arm64) ff=darwin-arm64 ;; amd64) ff=darwin-x64 ;; esac
  scripts/fetch-ffmpeg.sh "$ff"
  CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" go build -trimpath -ldflags "-s -w" -o "build/macos/encoder-$arch" .
  mkdir -p "$lic/$ff"
  cp internal/ffmpegbin/bin/ffmpeg.{LICENSE,README,SOURCE} "$lic/$ff/"
done
lipo -create -output build/macos/encoder build/macos/encoder-arm64 build/macos/encoder-amd64
rm -rf "$app.app"
build/fyne package --os darwin --exe build/macos/encoder --name "$app" \
  --app-id "$appid" --app-version "$version" --app-build "$build"
mv "$app.app" build/macos/dmg/
cp -R "$lic" build/macos/dmg/ffmpeg-Lizenzen
# ad hoc signiert, sonst startet die Universal-App auf Apple Silicon nicht
codesign --force --deep --sign - "build/macos/dmg/$app.app"
dmg="dist/$asset-$version-macos.dmg"
mb=$(( $(du -sm build/macos/dmg | cut -f1) * 2 + 50 ))
hdiutil create -quiet -volname "$app" -srcfolder build/macos/dmg -megabytes "$mb" -ov -format UDZO "$dmg"
(cd "$lic" && rm -f "../../../dist/$asset-$version-ffmpeg-licenses-macos.zip" && zip -qr "../../../dist/$asset-$version-ffmpeg-licenses-macos.zip" .)
rm -f internal/ffmpegbin/bin/ffmpeg.*
echo "macOS: $dmg"
