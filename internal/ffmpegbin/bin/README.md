# Embedded ffmpeg

`go:embed` includes this directory in the app. The repository contains only this file. Before
`go build`, the release build (`scripts/build-*.sh` with `scripts/fetch-ffmpeg.sh`) adds the files
for the target platform:

| File | Contents |
|---|---|
| `ffmpeg.gz` | static GPL build of ffmpeg, unpacked at first start |
| `ffmpeg.LICENSE` | licence of the build |
| `ffmpeg.README` | origin and configuration of the build |
| `ffmpeg.SOURCE` | download URL and SHA-256 of the file used |

Source: <https://github.com/eugeneware/ffmpeg-static/releases>; tag and checksums are pinned in
`scripts/fetch-ffmpeg.sh`. The files are in `.gitignore`; never commit them.

Without these files, the app uses `ffmpeg` from `PATH`. To test a build like a release, run
`scripts/fetch-ffmpeg.sh <darwin-arm64|darwin-x64|win32-x64>`.
