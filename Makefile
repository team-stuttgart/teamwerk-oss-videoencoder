# TeamWERK-VideoEncoder: Bau und Release lokal auf dem Mac (Apple Silicon).
#
#   make test                       Tests der internal-Pakete (ohne GUI)
#   make run                        GUI starten (ffmpeg aus dem PATH)
#   make dist VERSION=1.91.0        macOS-DMG (Universal) und Windows-EXE nach dist/
#   make release VERSION=1.91.0     dist + Tag v1.91.0 + GitHub-Release mit den Dateien
#   make publish REMOTE=<ssh-ziel> [TAG=v1.91.0]
#                                   Dateien eines Releases auf den TeamWERK-Server
#
# Windows wird mit MinGW quer übersetzt (Fyne braucht CGo):
#   brew install mingw-w64
# Instanz-Werte eines Vereins (optional): APP_ID=…, DEFAULT_SERVER=…

VERSION        ?=
APP_NAME       := TeamWERK-VideoEncoder
ASSET          := teamwerk-videoencoder
APP_ID         ?= org.teamwerk.videoencoder
DEFAULT_SERVER ?=
# Go ab 1.27 (go.mod): die App läuft damit ab macOS 13 und Windows 10
FYNE_VERSION   := v1.7.2
WIN_CC         ?= x86_64-w64-mingw32-gcc
BUILD          ?= $(shell git rev-list --count HEAD 2>/dev/null || echo 1)

.PHONY: help test run dist dist-macos dist-windows release publish clean _version _instance

help:
	@sed -n '1,16p' Makefile | sed 's/^# \{0,1\}//'

test:
	go test ./internal/...

run:
	go run .

_version:
	@test -n "$(VERSION)" || { echo "VERSION=x.y.z fehlt" >&2; exit 2; }
	@echo "$(VERSION)" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$$' || { echo "VERSION ohne v: x.y.z" >&2; exit 2; }

# Als generierte Datei statt -ldflags: `fyne package` reicht unter Windows keine eigenen -ldflags durch.
_instance:
	@for v in "$(APP_ID)" "$(DEFAULT_SERVER)"; do \
	  echo "$$v" | grep -Eq '^[A-Za-z0-9.:/_-]*$$' || { echo "Ungültiger Instanz-Wert: $$v" >&2; exit 1; }; done
	@printf 'package main\n\nfunc init() {\n\tappID = "%s"\n\tdefaultServer = "%s"\n\tversion = "%s"\n}\n' \
	  "$(APP_ID)" "$(DEFAULT_SERVER)" "$(VERSION)" > zz_instance.go

dist: _version test dist-macos dist-windows
	@ls -l dist

# das fyne-Werkzeug einmal nativ (mit GOOS=windows gebaut liefe es auf dem Mac nicht)
build/fyne:
	GOBIN=$(CURDIR)/build go install fyne.io/tools/cmd/fyne@$(FYNE_VERSION)

dist-macos: _version _instance build/fyne
	scripts/build-macos.sh "$(VERSION)" "$(BUILD)" "$(APP_NAME)" "$(APP_ID)" "$(ASSET)"

dist-windows: _version _instance build/fyne
	WIN_CC="$(WIN_CC)" scripts/build-windows.sh "$(VERSION)" "$(BUILD)" "$(APP_NAME)" "$(APP_ID)" "$(ASSET)"

release: dist
	scripts/release.sh "$(VERSION)"

publish:
	scripts/publish.sh

clean:
	rm -rf build dist zz_instance.go
