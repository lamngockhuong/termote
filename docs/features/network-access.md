---
title: "Network access"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-26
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

| Entry point                                | Who                | Note                                                                                                                         |
| ------------------------------------------ | ------------------ | ---------------------------------------------------------------------------------------------------------------------------- |
| `termote start` / `restart` options        | The machine's user | Parsed in `server/cli_start.go#cli.parseOptionArgs`, checked in `server/cli_start.go#cli.validateStart`                      |
| `termote container up` options             | Same               | `server/cli_container.go#cli.parseContainerArgs`, `#cli.mergeContainer`; see [container-mode](container-mode.md)             |
| Host check on every request                | Nobody (server)    | `server/guard.go#hostGuard`                                                                                                  |
| Local-user check on every local connection | Nobody (server)    | `server/peer_user_listener.go`                                                                                               |
| Tailscale mapping at server start and stop | Nobody (server)    | `server/tailscale.go#applyTailscale`, `#releaseTailscale`                                                                    |
| `termote network`                          | The machine's user | Trusted networks and blocking (`server/cli_network.go#cli.cmdNetwork`)                                                       |
| Banner under the PWA's top bar             | A full device      | Shown on a network that is not trusted (`pwa/src/components/lan-network-banner.tsx`)                                         |
| Settings > LAN network                     | A full device      | Trusted networks and blocking (`pwa/src/components/lan-network-section.tsx`)                                                 |
| Network check on every LAN connection      | Nobody (server)    | `server/lan_network_gate.go`                                                                                                 |
| `termote status`, `panel`                  | The machine's user | Show the addresses and the Cloudflare Access check (`server/cli_start.go#cli.cmdStatus`, `server/cli_panel.go#cli.cmdPanel`) |

All of these options are saved and kept until changed, like every start option
(`server/cli_start.go#mergeSaved`).

## Behaviour

### Default: this machine only

Without `--lan` the native server binds `127.0.0.1` (`server/serve_config.go#serveConfigFromSaved`).
The browser must then use `localhost`, `127.0.0.1` or `::1`, which are always allowed
(`server/guard.go#loopbackHosts`).

### --lan

The native server binds `0.0.0.0` (`server/serve_config.go#serveConfigFromSaved`) and also accepts,
as Host, the IP address the request arrived on, so a LAN client can type the machine's address even
after a new DHCP lease (`server/guard.go#hostAllowlist.names`, `#hostAllowlist.localAddr`,
`#hostAllowlist.allows`; `server/serve_config.go#serveConfigFromSaved`). `start` prints one LAN link
per IPv4 address and warns that every device on the network can reach the sign-in page
(`server/cli_start.go#cli.warnExposure`, `#cli.showAccessInfo`). On Linux without lingering, it
warns that the port is free after logout for another user to take
(`server/cli_service_systemd.go#cli.lanLingerWarning`). Connections from other machines are not
checked for their OS user (`server/peer_user_listener.go`).

### Trusted networks and blocking

Native with `--lan` only. The server reads the machine's IPv4 networks every 15 seconds and after a sleep
(`server/lan_network_monitor.go#lanMonitor.run`) and tells each by its router's address and MAC and its
subnet (`server/lan_network.go#lanNetwork`). The state is one of (`server/lan_network.go#concludeLAN`):

| State          | When                                                                    |
| -------------- | ----------------------------------------------------------------------- |
| `trusted`      | Every network identified is trusted                                     |
| `unknown`      | One identified network is not trusted                                   |
| `unidentified` | On some network, but no router's MAC could be confirmed                 |
| `offline`      | On no network                                                           |
| `unsupported`  | The system does not show the networks (WSL 2's NAT networking, for one) |

A first read that finds `unidentified` after `trusted` or `offline` is made again at the next tick, about 3 seconds
later (`server/lan_network_monitor.go#lanMonitor.tick`): Wi-Fi that signs in again takes the default route away for a
moment. Until a second read agrees, there is no banner and no log line, and the API and `termote network` say
`checking`; with blocking on, new connections from other machines are refused meanwhile all the same.

- `--lan` typed in a terminal (stdin and stdout both are one) trusts the networks the machine is on then, and says so. Passed by a program
  it trusts nothing unless `--trust-network` is given, which needs LAN access on
  (`server/cli_start.go#cli.stopAndSave`, `server/cli_network.go#cli.trustNetworkNow`). A network that
  cannot be identified only gives a warning.
- `termote network` shows the state, `trust` trusts the current networks (with the id
  `termote network` shows, only the ones it showed: refused once the machine is on others), `forget <id>` stops trusting one,
  `block on|off` turns blocking on or off (`server/cli_network.go#cli.cmdNetwork`). They go to the running
  server over its local socket, so they work over SSH. `termote status` adds a line on an `unknown` or
  `unidentified` network.
- The PWA warns with a banner on an `unknown` or `unidentified` network, to a full device only
  (`pwa/src/components/lan-network-banner.tsx#LanNetworkBanner`). **Trust this network** trusts the one the banner
  is about, and is refused once the machine is on another, whose banner then shows. **Turn LAN off** shows the
  command to run, or restarts Termote in the desktop app after its dialog. **Later** hides it for that network in
  that tab until the server restarts; there is no Later while Termote asks for no sign-in and refuses nobody. With
  a machine open, the banner is still about the Termote the page was opened on, and says so.
- Settings > LAN network lists the trusted networks, the cards on a network not identified, and has the blocking
  switch. It is not there without LAN access, in the container, or with a server that predates it
  (`pwa/src/hooks/use-mux-api.ts#fetchLanNetwork`). A change that may cut the page off asks first
  (`pwa/src/utils/lan-network.ts#opensOverLan`); when the connection closes before the answer,
  the page reads the state again and does not call it an error (`pwa/src/hooks/use-lan-network.ts#useLanNetwork`).
- The desktop app passes `--trust-network` only when the user turns LAN access on in its options, and its dialog
  says so; never when it puts options back after a failed change
  (`desktop/internal/core/start_options.go#StartChange.Flags`). A network trusted by that change stays trusted,
  and the error says so (`#StartOptions.Apply`).
- Blocking is off by default. When on, another machine is served only from the subnet of a trusted network
  this one is on now (`server/lan_network_gate.go#lanMonitor.lanVerdict`), and not when another card is on
  a network not identified with an overlapping subnet. The source address decides, not the card it came in
  on: a VPN peer, another VLAN, a Docker container or a direct Tailscale address is refused unless its
  address is in that subnet. The refused machine is told nothing; the server log
  says `lan-network-refused`. Open connections close at once on an `unknown` network or
  when their source is in no network the machine is still on, and after five reads
  in a row (about a minute) on an `unidentified` or `offline` one (`server/lan_network_gate.go#lanMonitor.sweep`).
- With blocking on and every network trusted, Termote names the subnets whose devices can connect
  (`server/lan_network_monitor.go#lanStatus.served`), each network's when the machine is on several: in the notice
  after **Trust this network**, under the switch in Settings > LAN network, and in `termote network`,
  `termote network trust`, `termote network block on` and a `--lan` typed in a terminal
  (`server/cli_network.go#servedSentence`). With blocking off it says nothing of the kind, as other subnets are
  served too; nor when a card on a network not identified shares a part of one, since only some of its addresses
  can connect. Settings reads the networks again every 30 seconds while that group is on screen
  (`pwa/src/components/lan-network-section.tsx#LAN_READ_MS`).
- With `--no-auth`, only the machine itself may trust a network or change blocking
  (`server/lan_network_routes.go#lanNetworkAPI.here`).
- `update` refuses a release that does not know blocking while it is on with LAN access
  (`server/cli_network.go#cli.lanGuardDowngrade`), and checks again right before the switch, holding the lock
  blocking is saved under until that release runs (`#cli.holdLANGuard`).

### --no-auth together with remote access

Allowed natively with `--lan` or `--tailscale`, with a warning that anyone on that network gets a
shell (`server/cli_start.go#cli.warnExposure`). Refused with `--cloudflare` (below).

### --tailscale <host[:port]>

Termote publishes `http://127.0.0.1:<port>` at `https://<host>:<port>` with
`tailscale serve --bg --https=<port>`; the HTTPS port defaults to 443
(`server/tailscale.go#splitTailscale`, `#tailscaleServeArgs`). The Tailscale name is added to the
allowed hosts (`server/serve_config.go#serveConfigFromSaved`).

- **Checked at start.** `tailscale` must be on PATH, and an HTTPS port that already serves another
  target is refused with a hint to use another port, such as `host:8443`
  (`server/tailscale.go#cli.tailscaleCheck`). `start --dry-run` checks without publishing
  (`server/tailscale.go#cli.checkTailscale`; `server/cli_start.go#cli.planStart`). A refused
  `tailscale serve` on Linux suggests `sudo tailscale set --operator=$USER` once; Termote never runs
  `sudo` (`server/tailscale.go#cli.tailscaleOperatorHint`).
- **Kept in step by the server.** The native server adds the mapping when it starts and removes it
  when it stops, only while the mapping still points at its own port, never with
  `tailscale serve reset` (`server/tailscale.go#applyTailscale`, `#releaseTailscale`). `stop`,
  `uninstall` and a changed or dropped name remove it the same way
  (`server/tailscale.go#cli.removeTailscale`; `server/cli_start.go#cli.stopAndSave`,
  `#cli.cmdStop`).
- **Value check.** `host[:port]`, else "invalid --tailscale" (`server/tailscale.go#validTailscale`).
- `--no-tailscale` drops it; giving both is refused (`server/cli_start.go#cli.parseOptionArgs`).
- **Tailscale stopped.** When the mapping already exists but Tailscale is not running, `start` only
  warns that the address "answers once you run: tailscale up"; a `tailscale serve` refused because
  Tailscale is stopped suggests `tailscale up` or `--no-tailscale`
  (`server/tailscale.go#cli.tailscaleCheck`, `#cli.tailscaleServeHint`).

### --cloudflare <host>

Termote never runs `cloudflared` nor holds a tunnel token: the user runs the tunnel pointed at
`http://127.0.0.1:<port>`, and `--cloudflare` only names its public hostname
(`server/cloudflare.go`).

- The hostname is allowed as a Host, and failed sign-ins are counted per client by
  `CF-Connecting-IP` unless another header is set (`server/serve_config.go#serveConfigFromSaved`;
  `server/cloudflare.go#proxyFlags.header`, `#proxyClientHeader`).
- It must be a DNS name of at least two labels, with no scheme, port or path
  (`server/cloudflare.go#cloudflareHostRe`, `#validCloudflareHost`).
- **Refused with `--no-auth`**: the tunnel would open the terminal to the Internet without a
  password (`server/cloudflare.go#proxyFlags.validate`).
- **Access check.** After start, and in `status` unless `--no-probe`, the CLI sends one
  unauthenticated request to `https://<host>/api/mux/health` and says whether Cloudflare Access
  answered (on), Termote answered (off, with a loud warning) or neither could be told
  (`server/cloudflare.go#probeCloudflareAccess`, `#classifyAccess`, `#cli.reportCloudflareAccess`;
  `server/cli_start.go#cli.reportStarted`, `#cli.cmdStatus`). The check never fails the command.
  Access answers before the tunnel, so the line for on adds that the tunnel was not checked
  (`server/cloudflare.go#describeAccess`).
- A warning at every start reminds the user to put Cloudflare Access in front
  (`server/cli_start.go#cli.warnExposure`).
- `--no-cloudflare` drops it; giving both is refused (`server/cloudflare.go#proxyFlags.checkSet`).

### --proxy-client-header <name>

Names the header a proxy in front sets to the client's address, so failed sign-ins count per client
(`server/serve.go#serveConfig.ProxyClientHeader`, `#serveConfig.ProxyClientAnySource`). Natively the
header is read only from connections over loopback, and of `X-Forwarded-For` only the last entry
counts (`server/serve.go#proxyClientIP`). The name must be an HTTP token of 1 to 64 characters, and
cannot be `Host`, `Cookie`, `Authorization` or `Proxy-Authorization`
(`server/serve.go#maxProxyHeaderLen`, `#canonicalProxyHeader`, `#validProxyClientHeader`).
`--no-proxy-client-header` drops it; giving both is refused
(`server/cloudflare.go#proxyFlags.checkSet`).

### A port that does not move

With `--cloudflare` or `--proxy-client-header` set, a port in use is refused rather than moved to a
free one, because the tunnel or proxy points at it (`server/cli_port.go#autoPortAllowed`;
`server/cli_start.go#startPlan.portErr`).

### --allow-host / --remove-host

Every request whose Host is not allowed gets 403 with "Host "…" is not allowed. The server log
(termote logs) names the command that allows it." (`server/guard.go#hostGuard`). The command to add
the name goes to the server log only, at most one line every 10 seconds, so a rebinding page cannot
get it shown to the victim (`server/guard.go#rejectLogEvery`, `#hostGuard`). The allowed names are
loopback, the LAN arrival address with `--lan`, the Tailscale and Cloudflare names, and the
`--allow-host` names (`server/serve_config.go#serveConfigFromSaved`;
`server/guard.go#parseAllowedHosts`). `start` lists them (`server/cli_start.go#cli.showAccessInfo`).

- A name is a DNS name or an IP literal; `*` is refused, since the Host check cannot be switched off
  (`server/cli_config.go#hostNameRe`, `#validateHostName`).
- `--remove-host` matches without case (`server/cli_start.go#mergeSaved`).
- The local socket's and the desktop socket's fixed names are refused over TCP even when listed
  (`server/guard.go#hostAllowlist.allows`).

### --allow-local-user / --remove-local-user

On Linux and Windows, the native server checks the OS user behind every connection made from this
machine before reading it. It accepts only its own user, root or SYSTEM, and the users named here
(`server/peer_user_listener.go`). Windows also trusts SYSTEM and running services' processes whose
token this user cannot read; a per-user service is not one
(`server/peer_user_windows.go#serviceProcessID`, `#trustedPeerIDs`). A refused user is logged with
the command that would allow it (`server/peer_user_listener.go#localPeerCheck.refused`).

- A name being added must exist on the machine, else "no local user … on this machine"; a saved user
  deleted since does not stop a start (`server/cli_config.go#localUserNameRe`,
  `#validateLocalUserName`; `server/cli_start.go#cli.validateStart`).
- A connection whose owner cannot be found, or whose lookup takes more than 2 seconds, is refused
  (`server/peer_user_listener.go#errPeerNotFound`, `#errPeerAbsent`, `#errPeerTimeout`,
  `#peerLookupSlots`, `#peerLookupTimeout`).
- `--remove-local-user` matches case-sensitively, unlike `--remove-host`
  (`server/cli_start.go#mergeSaved`).
- macOS checks nothing, and `start` says the option has no effect there
  (`server/peer_user_other.go#peerOwner`; `server/cli_start.go#cli.showLocalUsers`).
- Under WSL 2, any Windows program gets through: root is trusted, so NAT mode's relay passes, and
  mirrored mode's foreign loopback peer is let in
  (`server/peer_user_linux.go#foreignLoopbackPossible`,
  `server/peer_user_listener.go#foreignPeerID`; `server/cli_start.go#noAuthReach`).
- On native Windows a service this user cannot open is refused, which includes `tailscaled` for a
  standard user, so `tailscale serve` does not reach the server there
  (`server/peer_user_windows.go#serviceProcessID`).
- The container has no such option (`server/cli_container.go#cli.parseContainerArgs`).

### --web=false

Described in [server-lifecycle](server-lifecycle.md#--webfalse), which owns it.

## Combinations

| Combination                                         | Native          | Container                                                                                                                  |
| --------------------------------------------------- | --------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `--cloudflare` + `--no-auth`                        | Refused         | Refused (`server/cli_container.go#cli.mergeContainer`)                                                                     |
| `--lan` + `--cloudflare` or `--proxy-client-header` | Allowed         | Refused (`server/cli_container.go#cli.mergeContainer`)                                                                     |
| `--lan` / `--tailscale` + `--no-auth`               | Allowed, warned | Allowed, warned (`server/cli_container.go#cli.containerUp`; `server/cli_start.go#cli.warnExposure`, `#cli.showAccessInfo`) |
| `--web=false` + any remote access                   | Refused         | `--web` refused (`server/cli_container.go#cli.parseContainerArgs`)                                                         |
| `--allow-local-user`                                | Linux, Windows  | Not an option                                                                                                              |
| `--x` + `--no-x` in one command                     | Refused         | Refused                                                                                                                    |

## Permissions

| Role                             | May                                                                                    | May not                     |
| -------------------------------- | -------------------------------------------------------------------------------------- | --------------------------- |
| The OS user who runs start       | Set every option here                                                                  | Switch the Host check off   |
| Another OS user (Linux, Windows) | Connect only when named with `--allow-local-user`                                      | Reach the port otherwise    |
| A browser                        | Reach the server under an allowed name; a full device: trust networks, change blocking | Change any of these options |

## Data touched

The saved config (`LAN`, `Tailscale`, `Cloudflare`, `ProxyClientHeader`, `AllowHosts`,
`AllowLocalUsers`; `server/cli_start.go#cli.stopAndSave`), Tailscale's own serve configuration, and
`lan-networks.json` beside the config: whether blocking is on, and at most 64 trusted networks with their
router's address and MAC (`server/lan_network_store.go#lanFile`). No API answer or log holds a MAC.

## Known limits

- Termote does not run or configure a Cloudflare Tunnel, Cloudflare Access or a reverse proxy.
- No wildcard host.
- A router that never answers (most VPNs have none) leaves its network `unidentified`: it cannot be
  trusted. On macOS that includes a router that works but ignores packets to a closed UDP port, since
  only that answer confirms its MAC there (`server/lan_network_darwin.go`).
- WSL 2 with mirrored networking has not been verified for trusted networks and blocking.
- Only IPv4 networks are told apart. `--lan` also accepts IPv6 connections: with blocking on, every one
  from another machine is refused, at home too; with it off, a network with IPv6 only gives no warning.

## Open questions

1. `docs/deployment-guide.md#connections-from-other-local-users` says the local-user check runs "at
   most 4 lookups at once". The code allows 64 lookups at once
   (`server/peer_user_listener.go#peerLookupSlots`), and only Linux's sock_diag queries are bounded
   at 4 (`server/peer_user_linux.go#sockDiagSlots`). Should the guide say so? Lam Ngoc Khuong.
2. Natively, `--lan` with `--no-auth` is only warned about, while `--cloudflare` with `--no-auth` is
   refused. Is that difference a decision, or should `--lan --no-auth` also be refused? Lam Ngoc Khuong.
3. `--tailscale` does not work on native Windows for a standard user (see the local-user section), and
   `start` does not warn about it. Should it? Lam Ngoc Khuong.
