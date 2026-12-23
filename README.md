# TeamWERK-VideoEncoder

Desktop app for Windows and macOS that brings match videos into
[TeamWERK](https://github.com/team-stuttgart/teamwerk-oss), the management platform for handball
clubs. It compresses a video on your computer and uploads the result; the server only repackages
it for streaming. The app is the only way to upload videos.

The user interface is German.

## Documentation

| | |
|---|---|
| [User guide](docs/usage.md) | installing, uploading, solving problems |
| [Development](docs/development.md) | structure, building, contract with the server, releases |

Operators: how to publish a release on your server is described in the TeamWERK documentation,
`docs/operations/desktop-apps.md`.

## Licence of the bundled ffmpeg

The app bundles an unmodified static GPL build of ffmpeg
(<https://github.com/eugeneware/ffmpeg-static>), started as a separate process, not linked. Licence
and origin are shown in the app under *Über / Lizenzen* and attached to every release.

## Licence

[GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0-only), like
[TeamWERK](https://github.com/team-stuttgart/teamwerk-oss). If you pass on a changed version, you must
offer its source code as well. The bundled ffmpeg keeps its own licence (see above).
