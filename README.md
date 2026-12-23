# TeamWERK-VideoEncoder

Desktop-Tool (Windows, macOS), mit dem Spielvideos in TeamWERK landen. Seit dem
Change `video-offline-encoding-tool` ist das der **einzige** Upload-Weg — der
Browser-Upload ist entfallen.

1. Anmelden mit dem TeamWERK-Konto (E-Mail/Passwort; Trainer, sportliche
   Leitung oder Vorstand).
2. Datei per Dialog oder Drag & Drop wählen, Mannschaft und Titel/Spiel angeben.
3. Das Tool fragt beim Server das **Encodier-Profil** ab
   (`GET /api/videos/encoding-profile`) und encodiert **lokal** mit dem
   gebündelten ffmpeg, 8-bit `yuv420p`, Keyframes alle 4 s, AAC:
   - `h265-1080p` (Server-Default): libx265 Main@4.1, 1080p, CRF 28, `hvc1`-Tag,
   - `h264-720p` (Rückfall): libx264 High@4.0, 720p, CRF 26.

   Das Ergebnis geht über den bestehenden tus-Upload (`POST /api/videos` +
   `/api/videos/upload/`) hoch.
4. Der Server prüft Codec/Pixelformat per ffprobe und packt nur noch um
   (`-c copy` → HLS; H.264 als MPEG-TS, H.265 als fMP4). Eine Datei, die nicht
   aus dem Tool stammt, lehnt er mit `unsupported_input_format` ab.

**Umschalten auf H.264** (Gerät spielt HEVC nicht ab, z. B. Chromecast bis
Gen 3, Apple TV HD): auf dem Server `VIDEO_ENCODE_PROFILE=h264-720p` in
`/etc/teamwerk/env` setzen und den Dienst neu starten — kein Tool-Release nötig,
das Tool holt sich das Profil bei jedem Encode. Bereits encodierte Videos
bleiben, wie sie sind; ein älterer Server ohne die Route gilt als `h264-720p`.

Der Encode-Vertrag steht an zwei Stellen und muss zusammenpassen:
`internal/encode/args.go` (hier) und `probeInputFormat` in
`internal/videos/worker.go` (Server).

## Aufbau

Eigenes Repository (bis Version 1.90 unter `tools/video-encoder` in teamwerk-oss, Historie
übernommen). Der Server (teamwerk-oss) liefert die Dateien aus und prüft den Encode-Vertrag.

| Paket | Aufgabe |
|---|---|
| `main.go`, `ui.go` | Fyne-Oberfläche (einziger Teil mit CGo) |
| `internal/encode` | ffmpeg-Argumente, Quellanalyse (`ffmpeg -i`), Lauf mit Fortschritt |
| `internal/client` | Login/Refresh wie ein Browser (Cookie-Jar), API-Aufrufe, tus-Upload mit 401-Retry und Fortsetzen |
| `internal/ffmpegbin` | eingebettetes ffmpeg, Entpacken ins Cache-Verzeichnis beim ersten Start |
| `internal/progress` | Drosselung der Fortschrittsmeldungen, Restzeit |

Die `internal/`-Pakete sind reines Go und laufen ohne Fenstersystem (`make test`).

## Entwickeln

```bash
make test                       # = go test ./internal/...          # mit ffmpeg/ffprobe im PATH laufen auch die Integrationstests
make run                        # braucht C-Compiler (Xcode CLT / MinGW) für Fyne; nutzt ffmpeg aus dem PATH
```

Ohne eingebettete Binary nimmt das Tool das `ffmpeg` aus dem `PATH`. Einen
release-artigen Build mit eingebettetem ffmpeg bekommt man, indem man die
Dateien für die eigene Plattform nach `internal/ffmpegbin/bin/` legt (Namen und
Quelle: `internal/ffmpegbin/bin/README.md`, Prüfsummen in `scripts/fetch-ffmpeg.sh`).

Gegen einen lokalen `http://`-Server funktionieren Login und Upload, der
Token-Refresh nach 15 min aber nicht: das Refresh-Cookie ist `Secure`.

## Release

Gebaut wird lokal auf dem Mac (Apple Silicon), Windows mit MinGW quer übersetzt
(`brew install mingw-w64`). Go ab 1.27, die App läuft damit ab macOS 13 und Windows 10.
Die Versionen zählen von 1.90 (letzte Fassung aus teamwerk-oss) weiter.

```bash
make dist VERSION=1.91.0        # nach dist/, zum Ausprobieren
make release VERSION=1.91.0     # dist + Tag v1.91.0 + GitHub-Release (nur von main, sauber)
# auf den TeamWERK-Server, in teamwerk-oss: make publish-encoder TAG=v1.91.0
```

Dateien eines Releases:

- `teamwerk-videoencoder-<v>-macos.dmg` (Universal: Apple Silicon + Intel, ad hoc signiert)
- `teamwerk-videoencoder-<v>-windows-x64.exe`
- `teamwerk-videoencoder-<v>-ffmpeg-licenses-{macos,windows}.zip`

TeamWERK liefert sie unter „Video hochladen“ aus (`GET /api/videos/encoder-downloads`, Datei-
Whitelist in `internal/videos/encoder_downloads.go` von teamwerk-oss). Der User-Agent
`TeamWERK-Video-Encoder/<Version>` und die App-ID `org.teamwerk.videoencoder` bleiben trotz des
neuen Namens: am User-Agent erkennt der Server alte Versionen, an der App-ID hängen die
gespeicherten Einstellungen.

**Nicht signiert.** macOS zeigt beim ersten Start „nicht verifizierter
Entwickler“ (Rechtsklick → Öffnen), Windows SmartScreen „Unbekannter
Herausgeber“ (Weitere Informationen → Trotzdem ausführen).

## Lizenz des gebündelten ffmpeg

Gebündelt wird ein unveränderter statischer GPL-Build von ffmpeg
(<https://github.com/eugeneware/ffmpeg-static>), aufgerufen als eigenständiger
Prozess, nicht gelinkt. Lizenz- und Herkunftstext stehen im Tool unter
„Hilfe → Über“ und als Release-Asset. Vor der ersten öffentlichen Verteilung
von jemandem mit Lizenz-Erfahrung gegenlesen lassen (design.md, Entscheidung 4).
