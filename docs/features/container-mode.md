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

| Entry point                             | Who                | Note                                                  |
| --------------------------------------- | ------------------ | ----------------------------------------------------- |
| `termote container up [options]`        | The machine's user | `server/cli_container.go:283-519`                     |
| `termote container down`                | Same               | `cli_container.go:724-747`                            |
| `termote container logs [-f\|--follow]` | Same               | `cli_container.go:749-766`                            |
| `termote container status`              | Same               | `cli_container.go:768-814`                            |
| The container runtime's restart policy  | Nobody (runtime)   | `--restart unless-stopped` (`cli_container.go:549`)   |
| `termote uninstall --purge`             | Same               | Removes the state volume (`cli_container.go:654-671`) |

Any other subcommand, or none, is refused with the list of the four (`cli_container.go:79-94`).

## Behaviour

### Runtime detection

podman is used when it is on PATH, else docker (`cli_container.go:943-951`). With neither, every
subcommand fails with "neither podman nor docker found" (`cli_container.go:320-323`, `:728-731`,
`:757-760`, `:772-775`).

### container up: options

The options are saved under the container's own part of the config, and a flag not given keeps its
saved value, as with `start` (`cli_container.go:148-183`, `:475-487`). Options: `--port`, `--lan`,
`--tailscale`/`--no-tailscale`, `--no-auth`, `--fresh`, `--cloudflare`/`--no-cloudflare`,
`--proxy-client-header`/`--no-proxy-client-header`, `--allow-host`/`--remove-host`,
`--allow-path`/`--remove-path`, `--workspace`, `--mux`, `--allow-herdr-no-auth`, `--user` and `--build`
(`cli_container.go:96-146`). It takes no positional argument (`cli_container.go:124-126`).

- **Port.** 7680 by default on every OS (`server/cli.go:21`; `cli_container.go:185-187`). A port in use
  moves to a free one unless it was chosen with `--port` or a tunnel or proxy is set; it never moves to
  the native server's saved port (`cli_container.go:341-371`).
- **Backend.** tmux, herdr or zellij. The first `up` asks in a terminal and picks tmux otherwise; the
  choice is saved (`cli_container.go:259-277`). `--mux hc` is refused: "--mux hc is not available in a
  container; run it natively", and any other unknown `--mux` is refused too (`cli_container.go:191-199`).
  `--mux herdr --no-auth` is refused unless `--allow-herdr-no-auth` is given (`cli_container.go:200-202`;
  `cli_start.go:265-268`).
- **Workspace.** The folder mounted at `/workspace`, which is also the working directory. Default
  `~/termote-workspace`; a relative path is made absolute; a path with `"`, `,` or a line break is
  refused (`cli_container.go:40-42`, `:222-236`). The folder is created if missing
  (`cli_container.go:462-466`). When it holds `.ssh`, `.gnupg`, `.aws` or `.config/gcloud`, a warning
  says these are reachable inside the container (`cli_container.go:982-993`).
- **Places.** `--allow-path` folders are mounted under `/places`, and one that holds or sits inside the
  workspace, or contains `,`, is refused (`cli_container.go:44-45`, `:237-251`, `:570-585`). See
  [files-and-changes](files-and-changes.md).

### container up: the run

1. **Checks first.** Auth, port and Tailscale are checked before the running container is replaced
   (`cli_container.go:329-395`). On Windows, a LAN port forward left from the previous `up` is removed
   first; when that fails while a proxy client header is set, `up` refuses
   (`cli_container.go:397-408`).
2. **Image.** From a git checkout it builds `termote:local`: the PWA, then a Linux binary for this
   machine's architecture, then the Dockerfile (`cli_container.go:36-38`, `:696-722`). Otherwise it
   pulls `ghcr.io/lamngockhuong/termote:<version of this binary>`, by the digest the release's signed
   checksums name from the first signed release on (`cli_container.go:32-34`, `:411-429`;
   `server/release_sign.go:40-43`, `:144-149`). A failed pull says a pre-release has no image until it is
   published (`cli_container.go:426-428`).
3. **Replace.** The old container is removed, the port is checked again (waiting up to 2 seconds for
   the runtime to release it), and the new one is started (`cli_container.go:431-473`).
4. **Secrets.** The password's argon2id hash (`TERMOTE_PASS_HASH`, never the password) and the settings
   are passed as environment variables of the runtime process, named with `-e` but never written on a
   command line or into a file, with `TERMOTE_CONTAINER_CLI_SOCKET_DIR` naming where the server opens its
   CLI socket (`runContainer` in `cli_container.go`).
5. **State.** Paired devices and push subscriptions live in a volume named `termote-state-<uid>`, so a
   new container keeps them (`cli_container.go:552-553`, `:644-652`).
6. **File ownership.** A rootful runtime runs the container as the user's uid:gid; rootless podman
   uses `--userns=keep-id`; rootless docker runs as the container's root, which is the host user
   (`cli_container.go:673-694`). On Windows neither `--user` nor `--userns` is passed
   (`cli_container.go:680-682`).
7. **Wait.** It waits up to 30 seconds for the server to answer, else points to
   `termote container logs` (`cli_container.go:47-49`, `:495-497`). It then prints the access info
   (`cli_container.go:502`).

On Linux with podman it says that nothing restarts the container after a reboot and points to Quadlet
(`cli_container.go:498-500`).

### Password and username

The container has its own password, never the native server's, and gets only its hash: the password
is printed once by `container up` in a terminal, and `termote container up --fresh` sets a new one. One
saved by an older version, which
shared the native password, is replaced, and the CLI explains which browsers and devices must sign in
again (`cli_container.go:329-336`, `:506-512`). `--no-auth` runs without a password but keeps the saved
one (`cli_container.go:480-484`). The username is shared: a new `--user` reaches the native server at
its next restart (`cli_container.go:301-304`, `:513-517`). See [authentication](authentication.md).

### Network access in the container

- `--lan` publishes the port on `0.0.0.0`. On Windows the port stays on localhost and the LAN goes
  through a `netsh` port forward made in an elevated PowerShell, removed again on `down` or when `--lan`
  is dropped (`cli_container.go:337-340`, `:397-408`, `:488-490`, `:740-744`; the forward itself
  `:1012-1030`, run elevated `:995-1000`).
- The allowed hosts are the LAN addresses with `--lan`, the Tailscale and Cloudflare names and the
  `--allow-host` names; unlike the native server, the LAN addresses are listed when the container
  starts rather than read per request (`cli_container.go:876-903`).
- The server inside trusts the proxy client header from any source, since a proxy on the host comes in
  through the bridge gateway (`server/serve.go:80-85`, `:191`). So `--lan` together with a proxy client
  header, including the one `--cloudflare` implies, is refused (`cli_container.go:216-221`).
- `--tailscale` is published once by `up`; no server re-applies it at boot, and tailscaled keeps a
  `--bg` mapping across reboots itself (`cli_container.go:389-395`). A changed name removes the old
  mapping (`cli_container.go:467-469`).

### container down

Removes the container (or says there is none), removes its Tailscale mapping, and on Windows its LAN
port forward (`cli_container.go:724-747`). The state volume and the saved options stay.

### container logs

Shows the last 50 lines of the container's log, and follows it with `-f` or `--follow`
(`cli_container.go:749-766`; `server/cli.go:24`).

### container status

Prints the runtime, image and state of the container, then asks its server for health through
`<runtime> exec termote /usr/local/bin/termote socket-request` and the container's own CLI socket, with no password
(`containerRequest` in `server/cli_container_request.go`); a container of an image from before that
command gets a message to run `termote container up`. It reports when
device pairing is off because the state volume is not usable (`cli_container.go:802-804`). It exits 1
when there is no container or its server does not answer (`cli_container.go:779-782`, `:808-813`).
With a container but no saved container config, it prints the runtime state, skips the health check and
exits 0 (`cli_container.go:785-789`).

## What differs from the native server

| Topic                       | Native                                       | Container                                                                                 |
| --------------------------- | -------------------------------------------- | ----------------------------------------------------------------------------------------- |
| Supervisor                  | OS service manager                           | Runtime restart policy `unless-stopped`                                                   |
| Default port                | 7680, Windows 7690 (`server/cli.go:437-444`) | 7680                                                                                      |
| Backends                    | tmux, herdr, zellij (not Windows), hc        | tmux, herdr, zellij; no hc                                                                |
| `--web=false`               | Allowed                                      | Refused (`cli_container.go:117-131`)                                                      |
| `--allow-local-user`        | Linux, Windows                               | Not an option; no local-user check (`server/serve.go:86-91`, `server/serve_config.go:57`) |
| Password                    | Its own                                      | Its own; username shared                                                                  |
| Files visible to shells     | The user's whole machine                     | `/workspace` and mounted Places                                                           |
| Commands marked native only | Available                                    | Not available (`server/cli.go:544-548`, `:565`)                                           |

## Permissions

| Role                                 | May                           | May not                                    |
| ------------------------------------ | ----------------------------- | ------------------------------------------ |
| The OS user                          | Every subcommand              | Run hc or turn the port off in a container |
| A browser signed in to the container | Use the container's terminals | See host files outside the mounts          |

## Validation and messages

| Rule                                | Where                      |
| ----------------------------------- | -------------------------- |
| No runtime                          | `cli_container.go:322`     |
| `--build` outside a checkout        | `cli_container.go:326-328` |
| `--mux hc`                          | `cli_container.go:195-196` |
| `--web`                             | `cli_container.go:129-131` |
| `--lan` with a proxy client header  | `cli_container.go:219-221` |
| Invalid `--workspace`               | `cli_container.go:234-236` |
| Port of the native server (Windows) | `cli_container.go:311-319` |

## Data touched

The container part of the saved config, the container named `termote`, the image, and the volume
`termote-state-<uid>` (`server/cli.go:20`; `cli_container.go:644-652`).

## Known limits

- With podman on Linux the container does not come back after a reboot unless the user sets up a
  Quadlet unit.
- `container down` keeps the state volume; only `uninstall --purge` removes it, and that fails while a
  container uses the volume, with a hint to run `container down` first (`cli_container.go:666-668`).

## Open questions

1. `termote help` says `--build` builds "from a checkout instead of pulling it" (`server/cli.go:624`),
   but from a checkout `up` builds even without `--build` unless `--build=false` is given
   (`cli_container.go:324-325`). Should the help say the checkout builds by default? Lam Ngoc Khuong.
2. The container's LAN allowlist is the host's IPv4 addresses at the time of `up`; a new DHCP lease
   needs another `up`. Is that accepted, or should the container follow the native server's per-request
   check? Lam Ngoc Khuong.
