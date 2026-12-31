# Installers of the terminal backends

`termote backend install` runs these copies. Termote never downloads an installer to run it.

Each is upstream's file, byte for byte: a test compares it with the SHA-256 below, and the scheduled workflow
`backend-scripts.yml` tells when upstream's differs. Do not edit them.

| File                | Source                                      | Copied     | SHA-256                                                            |
| ------------------- | ------------------------------------------- | ---------- | ------------------------------------------------------------------ |
| `hc-install.sh`     | https://releases.herdr.dev/core/install.sh  | 2026-12-31 | `9d29a920d796d11b00fde9ab0958b616179d88acc25edf0fde8b574bde0227d2` |
| `hc-install.ps1`    | https://releases.herdr.dev/core/install.ps1 | 2026-12-31 | `0eb72d7f9e8158142f5633d8039e3b9d02460581869858fdac95a20bbbc82fef` |
| `herdr-install.sh`  | https://herdr.dev/install.sh                | 2026-12-31 | `bf83668c944cff30b3365eee5a4fe15ff61a4b749ab0c73b98e7a203f70893dd` |
| `herdr-install.ps1` | https://herdr.dev/install.ps1               | 2026-12-31 | `369e0d2b5a5f976e11b512f3c4b610a2eba6119732b292a2f587ca8f80fe0baf` |

## License

The four scripts are the work of the authors of [herdr-core](https://github.com/herdrdev/herdr-core) and
[Herdr](https://github.com/herdrdev/herdr), under the Apache License, Version 2.0, unmodified. Its text is in
[`LICENSE`](LICENSE). Neither repository has a NOTICE file. `termote backend license` prints this page and the
license.

## Taking a newer copy

Read the whole difference first. Look for what it downloads and from where, how it checks it, what it writes, what
it starts, and which environment variables it reads: `backendScriptEnv` in `server/cli_backend_install.go` removes the
ones that would change those. Then replace the file, and its date and SHA-256 above.
