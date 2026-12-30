# Security model

What Termote protects, what it does not, and what to do when a device is lost. The technical detail
behind each point is in [`system-architecture.md`](system-architecture.md).

## Termote is a remote shell, by design

Whoever signs in with full access has the rights of the OS user that runs the server: they run commands,
read and change files, set a new password (`termote restart --fresh`), change the configuration
(`termote start --no-auth`) and pair more devices, from the interface or by typing `termote pair` in a
terminal. A device paired from a terminal shows as "Paired with the password, kept when a browser signs
out", like one paired with the password.

No setting turns a full-access client into something less. The real boundary is the OS user: to limit
what Termote can reach, run it as another user with less access.

## Who can do what

| Signed in as             | Can                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The password             | Everything (full).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| A full device            | Everything the password can, except pairing another full device (it pairs view-only devices only) and signing a password browser out (it only lists them).                                                                                                                                                                                                                                                                                                                                                                                                                         |
| A view-only device       | Watch the terminal, read the Chat view and Files/Changes inside a git repository (not the home dir, only the files git tracks). It reads the names, descriptions and argument hints of the custom commands (those of `~/.claude` anywhere, the pane's project's only inside a repository and only the files git tracks) and, outside a repository too, the worktree list (paths and branches). It types nothing, changes nothing and downloads no file, but reads everything printed in the terminal; its Chat view shows the conversation's text, no tool call or command output. |
| Anyone, with `--no-auth` | Everything, as soon as they reach the port.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |

## What the server enforces

- It listens on `127.0.0.1` unless started with `--lan`.
- On Linux and Windows (native), a connection made from this machine (any loopback address, or the
  machine's own LAN address with `--lan`) is closed before its first byte is read unless the process at
  the other end runs as the server's OS user, root/SYSTEM, or a user named with
  `--allow-local-user` (a reverse proxy). A connection whose owner cannot be found, or that is no longer
  established, is refused too. On by default; refusals leave `local-user-refused` audit lines (at most one per user every 10 s).
- With `--lan`, the native server knows which networks you trust, by the router's address and MAC and the
  subnet, and `termote status` says when the machine is on another one. With `termote network block on` (off
  by default) it serves other machines only from the subnet of a trusted network it is on now: every other
  connection is closed before its first byte is read, and open terminals close when the machine moves to a
  network that is not trusted.
- The CLI reaches the native server over a socket only its own OS user can open (a `0600` Unix socket in
  a `0700` dir, or a named pipe whose ACL names that user and SYSTEM), after checking the server end
  runs as that user or root/SYSTEM (on Windows, that the pipe is owned by that user or SYSTEM). It sends no password there; `termote status` says `Via: socket`.
  The CLI sends no password anywhere: Termote keeps only an argon2id hash of it. With sign-in on the
  server does not run without that socket; without an answer there the CLI tries TCP without a password,
  which only a server with sign-in off answers, and otherwise says the socket did not answer.
- The container (`termote container up`) has a password of its own, apart from the native server's
  (only the username is shared). The container gets only its hash, and code running in the container
  can read that hash or use the container's own CLI socket, which opens the container only, never the
  native server on the host. The host's CLI reaches the container through `<runtime> exec` and that
  socket, sending no password, and treats what comes back as untrusted (bounded, one JSON object,
  control characters removed).
- Settings > Devices & sign-in and `termote signins` list the browsers signed in with the password (the
  sign-in form, Basic auth, a CLI link); each can be signed out, or every one but the current. A
  sign-out closes that browser's open terminals, one still opening included. A full device sees the list
  but signs no one out.
- `termote url --open` (and the Herdr panel) opens the app already signed in: the CLI asks the server
  for a single-use token (30 s), writes it into an HTML page only its user can read (`0600` in a `0700` dir; an owner-only ACL on Windows), and opens that
  page, which posts the token. The token is never in a command line, a URL, the output or the history;
  only a client signed in with the password itself (Basic auth, as the CLI) or over the local socket gets
  one, never a session cookie or a device.
- Every response, a refusal for an unknown host included, also carries `Cross-Origin-Opener-Policy`,
  `Cross-Origin-Resource-Policy` and a `Permissions-Policy` that turns off camera, microphone, location
  and the other device features the app never uses.
- Requests naming an unknown host are refused; writes and the terminal stream must come from the
  Termote page itself, and the stream needs a single-use token.
- Failed sign-ins and wrong pairing codes are rate limited. Behind `tailscale serve`, each tailnet user
  has a limit of their own, so one user's wrong passwords do not lock the others out.
- A view-only device is refused every write on the server, not only hidden buttons in the interface.
- With Zellij (`--mux zellij`), what you type and Chat messages reach a pane only through the terminal
  of a Termote Zellij client, never through process arguments, which other local users could read. A
  view-only device watches a Zellij pane through `zellij subscribe`, which cannot type.
- A Content-Security-Policy keeps the page from loading or running code from elsewhere.
- A paired device can carry a time limit (30 days by default when pairing): past it, the device is
  refused and its open terminals close within 15 seconds, also when the server's machine slept
  through the limit. A device paired by one with a limit never outlasts it. A password sign-in's
  open terminals close the same way when its 24 hours run out.
- Revoking a device also revokes every device it paired. Logging out on a device revokes only that
  device.
- Only the password (a password sign-in, or `termote pair` on the server) pairs a full device.
- Pairing, revoking a device or a sign-in, a device reaching its limit, signing in on the sign-in form or
  with a CLI link, and a refused local connection each leave an `audit:` line in the server log.

## What it cannot prevent

- **A full device used on purpose.** It has a shell: it can set a new password, pair devices from a
  terminal, edit the devices file or turn sign-in off. The limits above stop mistakes and clicks in the
  interface, not someone who means it.
- **Secrets printed in a terminal.** A view-only device reads whatever an agent or a command printed
  in the terminal. Its Chat view shows the conversation's words only, no tool call and no command
  output, but what the agent writes in its reply, and an open dialog's card, which shows what the
  terminal shows. A machine running an older Termote still shows it the tool results of that machine.
- **Other services on the same host name.** A cookie is not bound to a port: every service on that name
  receives Termote's cookies. Give Termote a host name of its own.
- **Programs of the same OS user.** Anything else running as that user reads the same files Termote does.
- **Another network namespace on the same machine, with `--lan`.** The check on connections from this
  machine knows only the addresses of the server's own network namespace. A process in another one that
  has an address of its own on the bridged network (an LXC container with `lxc-user-nic`, for one) is
  treated as another machine on the LAN and meets only the password. Rootless podman connects from the
  host's namespace and is checked.
- **A network that pretends to be a trusted one.** Blocking tells a network by its router's MAC, which can be
  copied by someone who knows it. The password stays the protection that counts; with `--no-auth` nothing
  is left behind it. Two networks whose routers share a virtual MAC (VRRP, HSRP), an address and a subnet
  look like one.
- **The first minute on another network.** When the network changes without a sign of it (no new address
  or route, no sleep), up to 60 seconds may pass before Termote notices. On a network
  it cannot identify, blocking refuses new connections at once, but one already open stays for about a minute
  more.
- **What blocking does not see.** It goes by the source address, not by the card a connection came in on: a
  VPN peer or a container with an address in the trusted subnet is served. A proxy or port forward on this machine (`tailscale serve`,
  `cloudflared`, Windows' `netsh interface portproxy` to `127.0.0.1`) connects from this machine, so whoever reaches it
  gets in as before. With blocking off, a VPN or a card whose router does not answer is reported as not
  identified only when no other network is identified. Under WSL 2's NAT networking and in a container
  there is no blocking. An older Termote installed by hand ignores it (`termote update` refuses to go there).
- **Machines added to this Termote.** Whoever controls this Termote controls every machine added with
  `termote machine add`, with the role they have here. The key installed on each machine runs only
  `termote bridge` (forced command, `restrict`) and signs in there as another Termote, never as its CLI:
  it cannot pair, revoke, sign in or out or subscribe to Web Push there. A full device here can still
  type into that machine's terminals.
- **Plain HTTP.** Without HTTPS (Tailscale, a Cloudflare Tunnel, or a proxy with a certificate), the
  password and cookies cross the network in clear text.
- **The audit lines are not proof.** `termote logs clean`, or any full device, deletes them. Behind a
  proxy (`tailscale serve`) the address they name is the proxy's, loopback; with a proxy client header
  the failed sign-in lines also name the address the proxy reported, which is only what it says.
- **Browser extensions.** An extension allowed on the page reads it and types into it as you. Termote
  cannot tell its input from yours.
- **Port forwarding tools.** VS Code Remote and Dev Tunnels, ngrok or Cloudflare Tunnel forward the port
  from a process of your own user: whoever reaches the tunnel reaches Termote, with only the password in
  the way. `--cloudflare` (or `--proxy-client-header` for ngrok) makes failed sign-ins count per client,
  so one stranger's wrong guesses no longer lock out everyone else (many addresses guessing together can
  still fill the shared limit below for a minute), but only Cloudflare Access (or the tunnel's own
  sign-in, such as private Dev Tunnels) keeps strangers from the sign-in page. `start` and `status`
  warn when a Cloudflare hostname answers without Access. A local process can set the client header
  itself; every attempt through a proxy client header or a tailnet login shares one cap of 30 a
  minute, and the rest of loopback (sign-ins on the machine itself, and a `tailscale serve` request
  without a login) has one of its own, so such a process gets 60 a minute in all; in a container the
  host's own sign-ins usually come from the bridge gateway and count under its address.
- **Proxies running as root or SYSTEM.** `tailscale serve`, `docker-proxy` and other root proxies are
  trusted (root reads the saved config anyway), so every local user can go through them. On Windows the
  same holds for a running service whose process the server's user can open but whose token it cannot
  read: the process the Service Control Manager runs, not one it starts in turn (a proxy under NSSM or
  WinSW is refused) and not a per-user service. Services that fetch a URL for whoever asks, such as BITS
  and WebClient (WebDAV), are among them: any local user can send a request through them. `tailscale serve`
  is not: a standard user cannot open the `tailscaled` process, so its connections are refused.
- **Which process a Windows socket belongs to.** On Windows, who owns a loopback connection, and who
  listens on a port before the CLI believes its answer, is read from the PID the
  system's TCP table names, checked against that process's start time. Microsoft does not document
  which process that PID is for a socket made in one process and bound in another after its handle was
  passed on, so a socket handed on that way, kept after its first process exited and bound once that
  PID went to another user's process, is not proven to be caught. The CLI never sends the password,
  but the single-use token of a sign-in link, which it gets
  over the pipe, still reaches the server over TCP: the browser posts it to the link's address, to
  whichever process listens there by then, and the CLI checks that listener by the same PID before it
  asks for the token. While the server listens, Windows does not let another account bind its port on
  the same address, nor on any address with `--lan` (the different-account table of Microsoft's
  [Using SO_REUSEADDR and SO_EXCLUSIVEADDRUSE](https://learn.microsoft.com/en-us/windows/win32/winsock/using-so-reuseaddr-and-so-exclusiveaddruse); `SO_EXCLUSIVEADDRUSE`
  changes none of its rows, so the server does not set it). What is left is the 30 s the token lives,
  in which the server would have to stop and another user's listener take the port.
- **`--no-auth` on Windows.** With `--no-auth` on the native server (`--allow-herdr-no-auth` with
  Herdr), the check of who
  owns a loopback connection is all that stands between another user signed in to the same machine
  and the server; the check rests on the PID above. If a connection passed it, that user would get a
  shell as the user running the server. Keep the password on a Windows machine anyone else signs in to.
- **The system clock on Windows.** That check compares two readings of the wall clock. Setting the
  clock back, which takes an administrator or the time service, between a socket's bind and the start
  of the process that later takes its PID lets the check pass; setting it back between a process's
  start and its bind only refuses that process until it binds again. Equal times are refused, so a
  process of your own that connects within one clock tick (about 15 ms) of starting is refused too;
  its next connection passes.
- **WSL 2.** Every Windows user reaches a server in WSL 2: in NAT mode through a relay running as root,
  in mirrored mode through a loopback whose client end WSL cannot see, which is let through.
- **macOS.** It does not check which local user makes a connection (that takes `lsof` for each one):
  another user of the Mac has only the password in the way.
- **Another local user slowing the server down.** Looking up who owns a connection reads the
  machine's socket tables once for all the connections waiting, so a flood of connections from
  another user does not multiply that work. It can still slow the server through other means (using
  up ports, CPU); Termote does not promise to stop a local denial of service.
- **The container and `termote serve` configured from the environment.** Neither checks the local user
  of a connection. The container's password hash is in its environment and its CLI socket signs in as
  the password does, so anything you run in the container can use that socket, or try to guess the
  password from the hash, and so reach the container.
- **Sessions live in memory.** Restarting the server signs every browser out (devices stay paired).
- **A sign-out ends the cookie, not the password.** A client that sends the password with every request
  (Basic auth) is signed in again at once; change the password for that.
- **What the app keeps on the device.** So that closing the app loses nothing, it keeps in the browser's
  storage the files open in Files and Changes and the unsaved text of files being edited, never a file
  shown as sensitive. Log out keeps it, so the next sign-in on this browser finds it again. On a shared
  computer, choose Log out and clear this device instead: it removes it in every tab (unsaved text
  included), with the tab list, the hidden workspaces and the command history, as Clear cache & reload
  does. A device revoked from elsewhere, or whose session ended, still holds it until the app is opened
  there again or 14 days pass: a file not marked sensitive can still hold a secret.
- **Two servers on one state dir** (the service and a `termote serve` started by hand). A revoke in one
  does not close the terminals open in the other; the other refuses the device from its next request.
  Writes to the paired devices take a lock first, so neither brings back a device the other revoked
  (an older release running beside it does not take the lock).

## Recommendations

- Use Termote from a browser profile without extensions. Installing the PWA does not keep them out: on
  desktop Chrome and Edge, the extensions of the profile it was installed from run in its window too.
- A reverse proxy running as another OS user needs `termote start --allow-local-user <name>`; until then
  its connections are refused and the log says so.
- Look at Settings > Devices & sign-in (or `termote signins`) from time to time.
- If you take the machine to networks you do not know, run `termote network block on`. Only
  addresses in the trusted network's subnet are served then: phones on another VLAN, Docker containers and a
  direct Tailscale address outside it are refused, at home too, and so is every IPv6 connection from another
  machine. Blocking does not stop `tailscale serve`; on Windows the local-user check above still can.
- Use HTTPS: `termote start --tailscale <host>`, or a proxy with a certificate.
- Give Termote a host name no other service uses.
- Pair a device view-only unless it must type.
- Keep the default 30-day limit; choose Never only for your own computers.
- Look at `termote devices` from time to time, and revoke what you no longer use.
- Read the `audit:` lines with `termote logs` (native) or `termote container logs` (container).

## If a device is lost

- **A browser signed in with the password:** sign it out in Settings > Devices & sign-in, or
  `termote signins` then `termote signins revoke <id>`. That also revokes every device it paired (and the
  devices those paired), whose list entries say "a signed-in browser (<id>)". If the browser is no longer
  listed (the server restarted, it logged out), `termote signins revoke <id>` with the id from those
  entries still revokes its devices. If one of them was full, check what it could have left behind, as
  below. A device a browser paired before 2.0.1 is listed as paired with the password instead, and
  signing that browser out leaves it: revoke it by hand in Devices or with `termote devices revoke`. If the
  password itself may be known (saved in that browser for Basic auth, written down), run
  `termote start --fresh` instead.
- **Unsaved text of files.** A full device keeps the files it had open and their unsaved text in its
  browser storage (never a file shown as sensitive), for 14 days after the last edit. Revoking it does
  not remove them, nor does Log out: if you get the device back, open the app there and choose Log
  out and clear this device, or clear the site's data in the browser.
- **View-only:** revoke it in Settings > Devices & sign-in or with `termote devices revoke <id>`.
- **Full:** revoke it, then run `termote start --fresh`: it sets a new password, which signs out every
  device and every session. A full device had a shell, so also check what it could have left behind:
  `~/.ssh/authorized_keys`, `crontab -l`, and the service units and login scripts of your user.

## Reporting a vulnerability

Report it privately through [GitHub Security Advisories](https://github.com/lamngockhuong/termote/security/advisories/new),
not in a public issue.
