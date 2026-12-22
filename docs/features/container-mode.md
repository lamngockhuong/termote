---
title: "Container mode"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Container mode

`termote container up` runs the Termote server inside a podman or docker container instead of on the
host. The shells then see only a mounted workspace folder, not the user's whole machine. It suits a
user who wants a terminal in the browser without giving it the host's tools and files. `down`,
`logs` and `status` manage that container. The container keeps its own saved options and its own
password beside the native server's; only the username is shared. This spec covers the four
subcommands and what differs from the native server described in
[server-lifecycle](server-lifecycle.md) and [network-access](network-access.md).

## Where it is reached

| Entry point                             | Who                | Note                                                                                |
| --------------------------------------- | ------------------ | ----------------------------------------------------------------------------------- |
| `termote container up [options]`        | The machine's user | `server/cli_container.go#cli.containerUp`                                           |
| `termote container down`                | Same               | `server/cli_container.go#cli.containerDown`                                         |
| `termote container logs [-f\|--follow]` | Same               | `server/cli_container.go#cli.containerLogs`                                         |
| `termote container status`              | Same               | `server/cli_container.go#cli.containerStatus`                                       |
| The container runtime's restart policy  | Nobody (runtime)   | `--restart unless-stopped` (`server/cli_container.go#cli.runContainer`)             |
| `termote uninstall --purge`             | Same               | Removes the state volume (`server/cli_container.go#cli.removeContainerStateVolume`) |

Any other subcommand, or none, is refused with the list of the four
(`server/cli_container.go#cli.cmdContainer`).

## Behaviour

### Runtime detection

podman is used when it is on PATH, else docker (`server/cli_container.go#cli.containerRuntime`).
With neither, every subcommand fails with "neither podman nor docker found"
(`server/cli_container.go#cli.containerUp`, `#cli.containerDown`, `#cli.containerLogs`,
`#cli.containerStatus`).

### container up: options

The options are saved under the container's own part of the config, and a flag not given keeps its
saved value, as with `start` (`server/cli_container.go#cli.mergeContainer`, `#cli.containerUp`).
Options: `--port`, `--lan`, `--tailscale`/`--no-tailscale`, `--no-auth`, `--fresh`,
`--cloudflare`/`--no-cloudflare`, `--proxy-client-header`/`--no-proxy-client-header`,
`--allow-host`/`--remove-host`, `--allow-path`/`--remove-path`, `--workspace`, `--mux`,
`--allow-herdr-no-auth`, `--user` and `--build` (`server/cli_container.go#cli.parseContainerArgs`).
It takes no positional argument (`server/cli_container.go#cli.parseContainerArgs`).

- **Port.** 7680 by default on every OS (`server/cli.go#containerPort`;
  `server/cli_container.go#cli.mergeContainer`). A port in use moves to a free one unless it was
  chosen with `--port` or a tunnel or proxy is set; it never moves to the native server's saved port
  (`server/cli_container.go#cli.containerUp`).
- **Backend.** tmux, herdr or zellij. The first `up` asks in a terminal and picks tmux otherwise;
  the choice is saved (`server/cli_container.go#cli.chooseContainerMux`). `--mux hc` is refused:
  "--mux hc is not available in a container; run it natively", and any other unknown `--mux` is
  refused too (`server/cli_container.go#cli.mergeContainer`). `--mux herdr --no-auth` is refused
  unless `--allow-herdr-no-auth` is given (`server/cli_container.go#cli.mergeContainer`;
  `server/cli_start.go#validateMux`).
- **Workspace.** The folder mounted at `/workspace`, which is also the working directory. Default
  `~/termote-workspace`; a relative path is made absolute; a path with `"`, `,` or a line break is
  refused (`server/cli_container.go#containerWorkspace`, `#cli.mergeContainer`). The folder is
  created if missing (`server/cli_container.go#cli.containerUp`). When it holds `.ssh`, `.gnupg`,
  `.aws` or `.config/gcloud`, a warning says these are reachable inside the container
  (`server/cli_container.go#cli.warnSensitiveDirs`).
- **Places.** `--allow-path` folders are mounted under `/places`, and one that holds or sits inside
  the workspace, or contains `,`, is refused (`server/cli_container.go#containerPlacesDir`,
  `#cli.mergeContainer`, `#containerPlaces`). See [files-and-changes](files-and-changes.md).

### container up: the run

1. **Checks first.** Auth, port and Tailscale are checked before the running container is replaced
   (`server/cli_container.go#cli.containerUp`). On Windows, a LAN port forward left from the
   previous `up` is removed first; when that fails while a proxy client header is set, `up` refuses
   (`server/cli_container.go#cli.containerUp`).
2. **Image.** From a git checkout it builds `termote:local`: the PWA, then a Linux binary for this
   machine's architecture, then the Dockerfile (`server/cli_container.go#localImage`,
   `#cli.buildImage`, `#cli.buildImageBinary`). Otherwise it pulls
   `ghcr.io/lamngockhuong/termote:<version of this binary>`, by the digest the release's signed
   checksums name from the first signed release on (`server/cli_container.go#containerImage`,
   `#cli.containerUp`; `server/release_sign.go#releaseSigned`, `#cli.signedImageRef`). A failed pull
   says a pre-release has no image until it is published
   (`server/cli_container.go#cli.containerUp`).
3. **Replace.** The old container is removed, the port is checked again (waiting up to 2 seconds for
   the runtime to release it), and the new one is started
   (`server/cli_container.go#cli.containerUp`).
4. **Secrets.** The password's argon2id hash (`TERMOTE_PASS_HASH`, never the password) and the settings
   are passed as environment variables of the runtime process, named with `-e` but never written on a
   command line or into a file, with `TERMOTE_CONTAINER_CLI_SOCKET_DIR` naming where the server opens its
   CLI socket (`runContainer` in `cli_container.go`).
5. **State.** Paired devices and push subscriptions live in a volume named `termote-state-<uid>`, so
   a new container keeps them (`server/cli_container.go#cli.runContainer`, `#containerStateVolume`).
6. **File ownership.** A rootful runtime runs the container as the user's uid:gid; rootless podman
   uses `--userns=keep-id`; rootless docker runs as the container's root, which is the host user
   (`server/cli_container.go#cli.containerUserArgs`). On Windows neither `--user` nor `--userns` is
   passed (`server/cli_container.go#cli.containerUserArgs`).
7. **Wait.** It waits up to 30 seconds for the server to answer, else points to
   `termote container logs` (`server/cli_container.go#containerStartWait`, `#cli.containerUp`). It
   then prints the access info (`server/cli_container.go#cli.containerUp`).

On Linux with podman it says that nothing restarts the container after a reboot and points to
Quadlet (`server/cli_container.go#cli.containerUp`).

### Password and username

The container has its own password, never the native server's, and gets only its hash: the password
is printed once by `container up` in a terminal, and `termote container up --fresh` sets a new one.
One saved by an older version, which shared the native password, is replaced, and the CLI explains
which browsers and devices must sign in again (`server/cli_container.go#cli.containerUp`).
`--no-auth` runs without a password but keeps the saved one
(`server/cli_container.go#cli.containerUp`). The username is shared: a new `--user` reaches the
native server at its next restart (`server/cli_container.go#cli.containerUp`). See
[authentication](authentication.md).

### Network access in the container

- `--lan` publishes the port on `0.0.0.0`. On Windows the port stays on localhost and the LAN goes
  through a `netsh` port forward made in an elevated PowerShell, removed again on `down` or when
  `--lan` is dropped (`server/cli_container.go#cli.containerUp`, `#cli.containerDown`; the forward
  itself `server/cli_container.go#portProxyScript`, `#cli.setupPortProxy`, run elevated
  `server/cli_container.go#cli.runElevated`).
- The allowed hosts are the LAN addresses with `--lan`, the Tailscale and Cloudflare names and the
  `--allow-host` names; unlike the native server, the LAN addresses are listed when the container
  starts rather than read per request (`server/cli_container.go#computeAllowedHosts`).
- The server inside trusts the proxy client header from any source, since a proxy on the host comes
  in through the bridge gateway (`server/serve.go#serveConfig.ProxyClientHeader`,
  `#serveConfig.ProxyClientAnySource`, `#newServeConfigFromEnv`). So `--lan` together with a proxy
  client header, including the one `--cloudflare` implies, is refused
  (`server/cli_container.go#cli.mergeContainer`).
- `--tailscale` is published once by `up`; no server re-applies it at boot, and tailscaled keeps a
  `--bg` mapping across reboots itself (`server/cli_container.go#cli.containerUp`). A changed name
  removes the old mapping (`server/cli_container.go#cli.containerUp`).

### container down

Removes the container (or says there is none), removes its Tailscale mapping, and on Windows its LAN
port forward (`server/cli_container.go#cli.containerDown`). The state volume and the saved options
stay.

### container logs

Shows the last 50 lines of the container's log, and follows it with `-f` or `--follow`
(`server/cli_container.go#cli.containerLogs`; `server/cli.go#defaultLogLines`).

### container status

Prints the runtime, image and state of the container, then asks its server for health through
`<runtime> exec termote /usr/local/bin/termote socket-request` and the container's own CLI socket,
with no password (`containerRequest` in `server/cli_container_request.go`); a container of an image
from before that command gets a message to run `termote container up`. It reports when device
pairing is off because the state volume is not usable
(`server/cli_container.go#cli.containerStatus`). It exits 1 when there is no container or its server
does not answer (`server/cli_container.go#cli.containerStatus`). With a container but no saved
container config, it prints the runtime state, skips the health check and exits 0
(`server/cli_container.go#cli.containerStatus`).

## What differs from the native server

| Topic                       | Native                                               | Container                                                                                                                                                         |
| --------------------------- | ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Supervisor                  | OS service manager                                   | Runtime restart policy `unless-stopped`                                                                                                                           |
| Default port                | 7680, Windows 7690 (`server/cli.go#cli.defaultPort`) | 7680                                                                                                                                                              |
| Backends                    | tmux, herdr, zellij (not Windows), hc                | tmux, herdr, zellij; no hc                                                                                                                                        |
| `--web=false`               | Allowed                                              | Refused (`server/cli_container.go#cli.parseContainerArgs`)                                                                                                        |
| `--allow-local-user`        | Linux, Windows                                       | Not an option; no local-user check (`server/serve.go#serveConfig.CheckLocalUsers`, `#serveConfig.AllowLocalUsers`, `server/serve_config.go#serveConfigFromSaved`) |
| Password                    | Its own                                              | Its own; username shared                                                                                                                                          |
| Files visible to shells     | The user's whole machine                             | `/workspace` and mounted Places                                                                                                                                   |
| Commands marked native only | Available                                            | Not available (`server/cli.go#cli.printHelp`)                                                                                                                     |

## Permissions

| Role                                 | May                           | May not                                    |
| ------------------------------------ | ----------------------------- | ------------------------------------------ |
| The OS user                          | Every subcommand              | Run hc or turn the port off in a container |
| A browser signed in to the container | Use the container's terminals | See host files outside the mounts          |

## Validation and messages

| Rule                                | Where                                            |
| ----------------------------------- | ------------------------------------------------ |
| No runtime                          | `server/cli_container.go#cli.containerUp`        |
| `--build` outside a checkout        | `server/cli_container.go#cli.containerUp`        |
| `--mux hc`                          | `server/cli_container.go#cli.mergeContainer`     |
| `--web`                             | `server/cli_container.go#cli.parseContainerArgs` |
| `--lan` with a proxy client header  | `server/cli_container.go#cli.mergeContainer`     |
| Invalid `--workspace`               | `server/cli_container.go#cli.mergeContainer`     |
| Port of the native server (Windows) | `server/cli_container.go#cli.containerUp`        |

## Data touched

The container part of the saved config, the container named `termote`, the image, and the volume
`termote-state-<uid>` (`server/cli.go#containerName`;
`server/cli_container.go#containerStateVolume`).

## Known limits

- With podman on Linux the container does not come back after a reboot unless the user sets up a
  Quadlet unit.
- `container down` keeps the state volume; only `uninstall --purge` removes it, and that fails while
  a container uses the volume, with a hint to run `container down` first
  (`server/cli_container.go#cli.removeContainerStateVolume`).

## Open questions

1. `termote help` says `--build` builds "from a checkout instead of pulling it"
   (`server/cli.go#cli.printHelp`), but from a checkout `up` builds even without `--build` unless
   `--build=false` is given (`server/cli_container.go#cli.containerUp`). Should the help say the
   checkout builds by default? Lam Ngoc Khuong.
2. The container's LAN allowlist is the host's IPv4 addresses at the time of `up`; a new DHCP lease
   needs another `up`. Is that accepted, or should the container follow the native server's per-request
   check? Lam Ngoc Khuong.
