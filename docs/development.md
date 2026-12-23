# Development

## Structure

| Package | Purpose |
|---|---|
| `main.go`, `ui.go` | interface with Fyne, the only part using CGo |
| `internal/encode` | ffmpeg arguments, analysis of the source (`ffmpeg -i`), joining parts, run with progress |
| `internal/client` | sign-in and token refresh like a browser (cookie jar), API calls, tus upload with retry and resume |
| `internal/pick` | selection of team and match |
| `internal/ffmpegbin` | embedded ffmpeg, unpacked to the cache directory at first start |
| `internal/progress` | throttling of progress messages, remaining time |

The `internal/` packages are pure Go and run without a window system.

```bash
make test     # tests of the internal packages; integration tests need ffmpeg and ffprobe in PATH
make run      # start the app; needs a C compiler (Xcode CLT or MinGW), uses ffmpeg from PATH
```

Requires Go 1.27 or later. To test with an embedded ffmpeg, see
[internal/ffmpegbin/bin](../internal/ffmpegbin/bin/README.md).

Against a local `http://` server, signing in and uploading work, but refreshing the token after
15 minutes does not, because the refresh cookie is `Secure`.

## Contract with the server

The server accepts only files in the agreed format and rejects others with
`unsupported_input_format`. **The contract is in two places that must match:**
`internal/encode/args.go` here and `probeInputFormat` in `internal/videos/worker.go` in
teamwerk-oss.

The **server** chooses the profile. The app asks `GET /api/videos/encoding-profile` before every
encode:

| Profile | Video |
|---|---|
| `h265-1080p` (server default) | libx265, Main@4.1, up to 1080p, CRF 28, tag `hvc1` |
| `h264-720p` | libx264, High@4.0, up to 720p, CRF 26 |

Both use 8-bit `yuv420p`, a keyframe every 4 seconds and AAC. An older server without the route
counts as `h264-720p`. Operators switch with `VIDEO_ENCODE_PROFILE`; no new release of the app is
needed.

The upload uses `POST /api/videos` and tus at `/api/videos/upload/`. `GET
/api/videos/upload-eligible-games` provides teams and matches.

Rules worth keeping:

- **401 on a chunk:** refresh exactly once, then send the same chunk again with a new body. If the
  refresh fails with 401 too, stop with `ErrSessionExpired` instead of looping.
- **Progress** arrives thousands of times per second. Throttle it before it reaches the interface;
  otherwise it slows down the upload.
- **Resume:** after a lost connection, `HEAD` returns the confirmed offset. Encoded file and tus
  session survive a failed run and a new sign-in.
- **Replacing** deletes the old videos only after the upload has succeeded.
- **Do not rename** the user agent `TeamWERK-Video-Encoder/<version>`, by which the server recognises
  outdated versions, or the app ID `org.teamwerk.videoencoder`, to which stored settings belong.

## Release

Releases are built on a Mac with Apple Silicon; Windows is cross-compiled with MinGW
(`brew install mingw-w64`).

```bash
make dist VERSION=1.91.0        # build to dist/ for testing
make release VERSION=1.91.0     # dist, tag v1.91.0, GitHub release; from a clean main only
```

`APP_ID` and `DEFAULT_SERVER` optionally preset values for one club.

A release contains:

- `teamwerk-videoencoder-<version>-macos.dmg` (universal, ad hoc signed)
- `teamwerk-videoencoder-<version>-windows-x64.exe`
- `teamwerk-videoencoder-<version>-ffmpeg-licenses-{macos,windows}.zip`

The server accepts only these name patterns (`internal/videos/encoder_downloads.go` in
teamwerk-oss). To publish a release on a server, run `make publish-encoder TAG=v1.91.0` in
teamwerk-oss.

## Bundled ffmpeg

`scripts/fetch-ffmpeg.sh` downloads the build with a pinned tag and SHA-256 checksums. When changing
it, adapt the tag and **all** checksums, and make sure that the build contains libx264 and libx265
on every platform. As a GPL build it must be distributed with licence text and source; have the
licence obligations reviewed before distributing the app publicly.
