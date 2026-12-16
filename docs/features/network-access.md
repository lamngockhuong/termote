---
title: "Network access"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Network access

The options that decide who can reach the Termote server over the network, and under which names. By
default the server listens on this machine only. `--lan` opens it to the local network,
`--tailscale` publishes it over Tailscale HTTPS, `--cloudflare` names a Cloudflare Tunnel the user
runs, `--proxy-client-header` tells the server which header a proxy puts the client's address in,
`--allow-host` adds a name the browser may use, and `--allow-local-user` lets another OS user of the
machine (a reverse proxy) connect. They are options of `termote start`, `restart` and, for most of
them, `termote container up`. This spec states each option, how the options combine, and what is
refused. Starting and saving options is in [server-lifecycle](server-lifecycle.md); sign-in is in
[authentication](authentication.md).

## Where it is reached

| Entry point                                | Who                | Note                                                                                                              |
| ------------------------------------------ | ------------------ | ----------------------------------------------------------------------------------------------------------------- |
| `termote start` / `restart` options        | The machine's user | Parsed in `server/cli_start.go:82-136`, checked in `:196-233`                                                     |
| `termote container up` options             | Same               | `server/cli_container.go:96-146`, `:150-257`; see [container-mode](container-mode.md)                             |
| Host check on every request                | Nobody (server)    | `server/guard.go:117-143`                                                                                         |
| Local-user check on every local connection | Nobody (server)    | `server/peer_user_listener.go:13-21`                                                                              |
| Tailscale mapping at server start and stop | Nobody (server)    | `server/tailscale.go:86-137`                                                                                      |
| `termote status`, `panel`                  | The machine's user | Show the addresses and the Cloudflare Access check (`server/cli_start.go:1687-1717`, `server/cli_panel.go:24-34`) |

All of these options are saved and kept until changed, like every start option
(`cli_start.go:138-191`).

## Behaviour

### Default: this machine only

Without `--lan` the native server binds `127.0.0.1` (`server/serve_config.go:19-22`). The browser must
then use `localhost`, `127.0.0.1` or `::1`, which are always allowed (`server/guard.go:16-18`).

### --lan

The native server binds `0.0.0.0` (`serve_config.go:19-22`) and also accepts, as Host, the IP address
the request arrived on, so a LAN client can type the machine's address even after a new DHCP lease
(`guard.go:20-29`, `:80-85`; `serve_config.go:44`). `start` prints one LAN link per IPv4 address and
warns that every device on the network can reach the sign-in page (`cli_start.go:1821-1822`,
`:1896-1900`). On Linux without lingering, it warns that the port is free after logout for another user
to take (`server/cli_service_systemd.go:112-124`). Connections from other machines are not checked for
their OS user (`peer_user_listener.go:19-20`).

### --no-auth together with remote access

Allowed natively with `--lan` or `--tailscale`, with a warning that anyone on that network gets a shell
(`cli_start.go:1817-1818`). Refused with `--cloudflare` (below).

### --tailscale <host[:port]>

Termote publishes `http://127.0.0.1:<port>` at `https://<host>:<port>` with
`tailscale serve --bg --https=<port>`; the HTTPS port defaults to 443 (`server/tailscale.go:15-21`,
`:27-37`). The Tailscale name is added to the allowed hosts (`serve_config.go:28-31`).

- **Checked at start.** `tailscale` must be on PATH, and an HTTPS port that already serves another
  target is refused with a hint to use another port, such as `host:8443`
  (`tailscale.go:164-184`). `start --dry-run` checks without publishing (`tailscale.go:157-162`;
  `cli_start.go:577-589`). A refused `tailscale serve` on Linux suggests
  `sudo tailscale set --operator=$USER` once; Termote never runs `sudo` (`tailscale.go:21`, `:139-145`).
- **Kept in step by the server.** The native server adds the mapping when it starts and removes it
  when it stops, only while the mapping still points at its own port, never with
  `tailscale serve reset` (`tailscale.go:86-137`). `stop`, `uninstall` and a changed or dropped name
  remove it the same way (`tailscale.go:236-258`; `cli_start.go:706-708`, `:1457-1459`).
- **Value check.** `host[:port]`, else "invalid --tailscale" (`tailscale.go:260-270`).
- `--no-tailscale` drops it; giving both is refused (`cli_start.go:120-122`).
- **Tailscale stopped.** When the mapping already exists but Tailscale is not running, `start` only warns
  that the address "answers once you run: tailscale up"; a `tailscale serve` refused because Tailscale is
  stopped suggests `tailscale up` or `--no-tailscale` (`tailscale.go:170-178`, `:228-234`).

### --cloudflare <host>

Termote never runs `cloudflared` nor holds a tunnel token: the user runs the tunnel pointed at
`http://127.0.0.1:<port>`, and `--cloudflare` only names its public hostname (`server/cloudflare.go:14-18`).

- The hostname is allowed as a Host, and failed sign-ins are counted per client by
  `CF-Connecting-IP` unless another header is set (`serve_config.go:32-34`, `:54-56`;
  `cloudflare.go:79-95`).
- It must be a DNS name of at least two labels, with no scheme, port or path (`cloudflare.go:97-107`).
- **Refused with `--no-auth`**: the tunnel would open the terminal to the Internet without a password
  (`cloudflare.go:58-69`).
- **Access check.** After start, and in `status` unless `--no-probe`, the CLI sends one
  unauthenticated request to `https://<host>/api/mux/health` and says whether Cloudflare Access answered
  (on), Termote answered (off, with a loud warning) or neither could be told (`cloudflare.go:146-208`;
  `cli_start.go:757-759`, `:1705-1713`). The check never fails the command.
- A warning at every start reminds the user to put Cloudflare Access in front (`cli_start.go:1824-1826`).
- `--no-cloudflare` drops it; giving both is refused (`cloudflare.go:37-46`).

### --proxy-client-header <name>

Names the header a proxy in front sets to the client's address, so failed sign-ins count per client
(`server/serve.go:80-85`). Natively the header is read only from connections over loopback, and of
`X-Forwarded-For` only the last entry counts (`server/serve.go:1268-1297`). The name must be an HTTP token of 1 to 64 characters, and cannot be `Host`,
`Cookie`, `Authorization` or `Proxy-Authorization` (`serve.go:1300-1330`). `--no-proxy-client-header`
drops it; giving both is refused (`cloudflare.go:42-44`).

### A port that does not move

With `--cloudflare` or `--proxy-client-header` set, a port in use is refused rather than moved to a free
one, because the tunnel or proxy points at it (`server/cli_port.go:69-74`; `cli_start.go:622-630`).

### --allow-host / --remove-host

Every request whose Host is not allowed gets 403 with "Host "…" is not allowed. The server log (termote
logs) names the command that allows it." (`guard.go:122-143`). The command to add the name goes to the
server log only, at most one line every 10 seconds, so a rebinding page cannot get it shown to the
victim (`guard.go:88-90`, `:117-121`, `:127-132`). The allowed names are loopback, the LAN arrival
address with `--lan`, the Tailscale and Cloudflare names, and the `--allow-host` names
(`serve_config.go:27-35`; `guard.go:31-45`). `start` lists them (`cli_start.go:1902-1914`).

- A name is a DNS name or an IP literal; `*` is refused, since the Host check cannot be switched off
  (`server/cli_config.go:766-778`).
- `--remove-host` matches without case (`cli_start.go:177-179`).
- The local socket's and the desktop socket's fixed names are refused over TCP even when listed
  (`guard.go:67-76`).

### --allow-local-user / --remove-local-user

On Linux and Windows, the native server checks the OS user behind every connection made from this
machine before reading it. It accepts only its own user, root or SYSTEM, and the users named here
(`peer_user_listener.go:13-21`). Windows also trusts SYSTEM and running services' processes whose token
this user cannot read; a per-user service is not one (`server/peer_user_windows.go:20-29`, `:221`).
A refused user is logged with the command that would allow it (`peer_user_listener.go:383`).

- A name being added must exist on the machine, else "no local user … on this machine"; a saved user
  deleted since does not stop a start (`cli_config.go:780-795`; `cli_start.go:217-223`).
- A connection whose owner cannot be found, or whose lookup takes more than 2 seconds, is refused
  (`peer_user_listener.go:23-32`, `:48-61`).
- `--remove-local-user` matches case-sensitively, unlike `--remove-host` (`cli_start.go:186-188`).
- macOS checks nothing, and `start` says the option has no effect there (`server/peer_user_other.go:7-10`;
  `cli_start.go:1866-1871`).
- Under WSL 2, any Windows program gets through: root is trusted, so NAT mode's relay passes, and
  mirrored mode's foreign loopback peer is let in (`server/peer_user_linux.go:46-58`,
  `server/peer_user_listener.go:34-37`; `cli_start.go:1829-1840`).
- On native Windows a service this user cannot open is refused, which includes `tailscaled` for a
  standard user, so `tailscale serve` does not reach the server there (`server/peer_user_windows.go:26-28`).
- The container has no such option (`cli_container.go:96-146`).

### --web=false

Described in [server-lifecycle](server-lifecycle.md#--webfalse), which owns it.

## Combinations

| Combination                                         | Native          | Container                                                                   |
| --------------------------------------------------- | --------------- | --------------------------------------------------------------------------- |
| `--cloudflare` + `--no-auth`                        | Refused         | Refused (`cli_container.go:213`)                                            |
| `--lan` + `--cloudflare` or `--proxy-client-header` | Allowed         | Refused (`cli_container.go:216-221`)                                        |
| `--lan` / `--tailscale` + `--no-auth`               | Allowed, warned | Allowed, warned (`cli_container.go:502`; `cli_start.go:1817-1818`, `:1921`) |
| `--web=false` + any remote access                   | Refused         | `--web` refused (`cli_container.go:129-131`)                                |
| `--allow-local-user`                                | Linux, Windows  | Not an option                                                               |
| `--x` + `--no-x` in one command                     | Refused         | Refused                                                                     |

## Permissions

| Role                             | May                                               | May not                     |
| -------------------------------- | ------------------------------------------------- | --------------------------- |
| The OS user who runs start       | Set every option here                             | Switch the Host check off   |
| Another OS user (Linux, Windows) | Connect only when named with `--allow-local-user` | Reach the port otherwise    |
| A browser                        | Reach the server under an allowed name            | Change any of these options |

## Data touched

The saved config (`LAN`, `Tailscale`, `Cloudflare`, `ProxyClientHeader`, `AllowHosts`,
`AllowLocalUsers`; `server/cli_start.go:709-731`), and Tailscale's own serve configuration.

## Known limits

- Termote does not run or configure a Cloudflare Tunnel, Cloudflare Access or a reverse proxy.
- No wildcard host.

## Open questions

1. `docs/deployment-guide.md:518-519` says the local-user check runs "at most 4 lookups at once". The
   code allows 64 lookups at once (`peer_user_listener.go:51-57`), and only Linux's sock_diag queries
   are bounded at 4 (`server/peer_user_linux.go:110`). Should the guide say so? Lam Ngoc Khuong.
2. Natively, `--lan` with `--no-auth` is only warned about, while `--cloudflare` with `--no-auth` is
   refused. Is that difference a decision, or should `--lan --no-auth` also be refused? Lam Ngoc Khuong.
3. `--tailscale` does not work on native Windows for a standard user (see the local-user section), and
   `start` does not warn about it. Should it? Lam Ngoc Khuong.
