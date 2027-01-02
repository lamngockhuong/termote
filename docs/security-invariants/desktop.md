# Security invariants: desktop app

Part of the [security invariants](README.md): the desktop app (`desktop/`, Wails v3), its proxy between the
webview and the server's desktop socket, and the PWA's desktop build. The server's side is Desktop socket in
[access](access.md) and Desktop link in [machines](machines.md).

- **Desktop proxy token** (`desktop/internal/core/proxy.go`, `desktop/main.go`,
  `pwa/src/utils/desktop-net.ts`): every request of the webview to `/api/*` and to the app's own
  `/desktop/*` routes must carry `X-Termote-Desktop` with the launch's token, or the proxy answers 403
  `desktop_refused` before anything reaches the server. The token is 32 random bytes (`crypto/rand`, hex),
  new at each launch, held in memory only (never in a file, a URL, argv or a log line), one for every window
  of the app. Go puts it into each window's main frame only, once its Wails runtime is ready (`WindowRuntimeReady`, `window.__termoteDesktopToken`
  then the `termote-desktop-token` event), and only when that document's scheme and host are the app's
  (Wails reports the runtime ready for any main-frame document that says so); the page takes it off the window at once and adds it to its own
  fetch and XMLHttpRequest calls to the app's origin only. A sandboxed frame (the Mermaid page) never gets
  it. The proxy compares it with `crypto/subtle.ConstantTimeCompare` and deletes the header before the
  request is forwarded, so the server never sees it. `/desktop/held-reply` (a done notification's reply
  that was not sent, Desktop notification answers) is one of these routes: the token, the origin check and
  a 1 KB body limit, like the others.
- **Desktop proxy** (`desktop/internal/core/proxy.go`, `webview_args.go`, `desktop/main.go` `windowsOptions`): the
  page's requests to its own origin reach only this middleware, never the network. On Windows that origin is an
  ordinary http host, which WebView2 hands to the app only while the window's `WebResourceRequested` handler
  answers; Wails drops that handler as soon as a window starts to close (the page still runs, and its polls,
  Stream frames with terminal input, and `/api/*` calls carrying the token kept going) and lets through a request
  it cannot read, and WebView2 sends any such request to the network, where `*.localhost` is the loopback. So
  every WebView2 of the app starts with `--host-resolver-rules="MAP wails.localhost ~NOTFOUND"`
  (`WebView2BrowserArgs`): a request the app answers never resolves the host, and one it does not answer fails
  instead of reaching whatever listens on the loopback's port 80. It is one `AdditionalBrowserArgs` of the app's
  Windows options, so it holds for every window, at startup, on a reload and at shutdown; a test fails when it is
  missing. macOS and Linux serve the custom scheme `wails://`, which has no network route. The Wails asset
  middleware routes by path.
  `/api/*` needs the token, an Origin equal to the page's own (`wails://localhost`, Windows
  `http://wails.localhost`) or none, and a `Sec-Fetch-Site` of `same-origin` or none; `/api/mux/desktop`
  and below answer 404 (the event feed is read by Go only); a request with `Upgrade` answers 501 (the
  terminal goes over Streams). It is forwarded to `http://termote.desktop` over the link
  (`httputil.ReverseProxy` with `Rewrite`, no redirect followed): Host `termote.desktop`, the page's
  cookies and `Referer` removed, the app's cookies attached, `Origin: http://termote.desktop` on a write
  (or when the page sent one) and `Sec-Fetch-Site: same-origin`, so the server's `writeGuard` and
  `crossSiteRejection` run unchanged. `/wails/*` (runtime calls and Streams) is refused to another
  Origin, so the sandbox frame's `null` gets 403 without resting on Wails' own checks. `/wails/runtime`
  takes no token, so it reaches Wails only for the calls the PWA makes (`runtime_filter.go`): Clipboard `SetText` and `Text`, Browser `OpenURL` only for an http, https or mailto link or exactly Termote's Microsoft Store page (`storePageURL`; its `args` read as Wails reads them, a map's `url` key), Window `FilesDropped` (what the runtime sends for a file dropped on the window), whose paths come back only to the window that sent it (Wails sets `x-wails-window-name` to that window's own name on every request, over the page's); any other object or method (a window's title, closing or hiding
  it, events, dialogs, bound calls), any method but POST, and anything the proxy cannot read answer 403
  `desktop_refused`, closed by default, logging the object and method numbers only. The call is read as
  Wails reads it: `json.Unmarshal` of the whole body (a key given twice keeps its last value, as for
  Wails), or the query's `object` and `method` when the body is empty; a query naming another call than
  the body is refused. A body sent whole is capped at 2 MiB (the runtime splits above 512 Ki UTF-16 units,
  up to 1.5 MiB of UTF-8), 413 above. A body the runtime split (`x-wails-chunk-*`) is kept by the proxy
  itself, never by Wails: within Wails' own limits on a part (1 MiB), the parts (1024) and the whole
  (64 MiB, also the sum of every kept part), at most 16 bodies at once for 60 s each, and at most 4 runtime requests served at once, whole or a part (429 `too_busy`, before the body is read); a bad index, a total
  that changed or a part sent twice drops the body. Once every part came, the whole body is checked as
  above and handed to Wails as one request, so no later part can name another call than the one checked.
  The object and method numbers are Wails' constants: a test fails when Wails or `@wailsio/runtime` is not
  3.2.0. A failure to reach
  the server answers 502 `desktop_unreachable` and logs only the path and Go's error. `/desktop/offline`,
  `/desktop/starting`, `/desktop/retry`, `/desktop/app-old`, `/desktop/crashed` and `GET`/`HEAD /desktop/update` take no token and show only the
  target's label, the CLI's first line, or the app's own update's output (`GET`/`HEAD /desktop/app-log/view`: the
  app's own log, Desktop app log), HTML-escaped, under `pagePolicy`
  (no script, no frame), in the page's language: their words are constants the app embeds
  (`texts/<locale>.json`, read into `nativeTexts` by `texts.go`), written into the HTML unescaped, and every value
  put into one is escaped first. So a translation holds the tags, attributes, `<code>` contents and addresses of its
  English and no others, and no other `<`, `>` or `&`, which `texts_test.go` checks for every file, one of a language
  not offered yet too; `/desktop/retry` starts the target's process at most once every 2 s,
  `/desktop/update?start=1` only asks for the app's update, and `/desktop/update?check=1` (reads the server's
  version again) and `GET /desktop/app-old?start=app&key=<k>` (asks to update the app itself) share the retry's 2 s
  (see Desktop update and Desktop self-update). `GET`/`HEAD /desktop/server` takes no token either: the
  progress page of a server action, and with `?start=1&key=<k>` only the offline page's Start, which asks
  the app (see Desktop server control). `GET`/`HEAD /desktop/install` likewise: the progress page of an
  install, and with `?start=1&key=<k>` only the offline page's Install, which asks the app (see Desktop
  install). `GET`/`HEAD /desktop/html-frame?key=<k>` takes no token: an HTML preview's frame, the page one
  key was made for, once (Desktop HTML preview frame). Every other `/desktop/*`
  route (`save`, `signin`, `prefs`, `badge`, `update-check`, `POST /desktop/update`, `server-status`,
  `POST /desktop/server`, `window`, `window/main`, `title`, `image`, `POST /desktop/html-frame`) needs the token and the same Origin checks as `/api/*`. Every other path is the embedded PWA; a path without an extension (`/login`,
  `/pair`) gets `index.html`, where the PWA shows its own sign-in screen. No Wails service is bound (the
  notification and dock services are started by hand): the page reaches Go only through these routes, Streams, and the clipboard and browser-open calls, which the
  runtime filter above now holds it to.
  `GET`/`HEAD /desktop/starting` (`connect_page.go`) is the startup page: it only reads the current connection's state
  (`ConnectState`, `connect_state.go`) and the current target, starts nothing, and shows only constant words, the
  distro name, a version that matched `X.Y.Z[-pre]` (at most 64 bytes) and the health's backend and status only when each is one word of `[0-9A-Za-z_-]`, at most 32 bytes, all escaped by `pageShell` under `pagePolicy`. A state of another target than the current one shows as
  waiting. While the connection runs it reloads itself every second with `<meta http-equiv="refresh">` to
  `/desktop/starting` only, never to `/` or another page: only Go sends the main window on. Once the connection is
  over it stops reloading and offers a link to `/desktop/retry`. Serving it uses up the offline page's one-time keys
  (`ForgetPageKeys`), as any page of another state. A retry is a connection of its own (`beginConnect`); once it reached
  the target, still the current connection, a `GET` from the main window (`SenderID`, from Wails' window header), whose
  answer loads the page, takes the deep link the startup page held for that target (`Retry` returns it), only when
  `ValidLink` takes it, else `/`. A `HEAD`, another window's request or a retry a newer connection replaced takes none
  for its answer; while the startup page still shows, such a retry's connection sends the main window on to that link
  itself, as any connection that reached the target does, so the link is delivered once, by Go.
- **Desktop windows and device permissions** (`desktop/windows.go`, `desktop/main.go`,
  `desktop/internal/core/windows.go`, `desktop/webview_gone*.go`, `pwa/src/utils/desktop-net.ts`,
  `pwa/src/utils/desktop-windows.ts`):
  the webview never opens a window itself. The page's `window.open` answers null, and a click on a link of
  the app with a target that opens a new window, or on a link of a scheme other than http, https or mailto (Termote's Microsoft Store page, `STORE_PAGE_URL`, aside),
  is stopped in the capture phase (a handler stopping the click cannot let it through): WebView2 would
  open a window of its own that the app does not serve, whose requests to `wails.localhost` would then fail
  (the host resolver rule of Desktop proxy) rather than reach the app, the page in it never working. A link
  to another host goes to the system browser. Only Go opens a
  window, when the page asks `POST /desktop/window` (token, Origin and `Sec-Fetch-Site` as every
  `/desktop/*` route, POST only, `application/json`, 4 KB, no unknown field), and only on a link of the app
  (`ValidWindowLink`, matched on the raw string): `/`, an optional `?machine=` and 16 lowercase hex digits,
  then nothing, or a fragment `#/s/` or `#/overview` of `[A-Za-z0-9%-_.!~*'()/?=&]` only (what
  `encodeURIComponent` leaves, and the fragment's separators), the whole link at most 3584 bytes; else 400
  `bad_link`. Go joins it to the app's own origin and opens a Wails window there; the page never names an
  origin. At most 8 such windows (the main one not counted), a place held under the lock before the window
  is made so concurrent requests cannot pass the limit (429 `too_many_windows`), one every 250 ms (429
  `too_fast`, which the page leaves silent); none without a target or after the main window closed (409
  `not_ready`). Every window, the main one too, is built from the same options (`windowOptions`): the
  camera, the microphone and the location denied without asking on every OS (Wails would grant every kind
  on Windows, and media capture on Linux, to any document of the window), clipboard reads and
  notifications allowed as before, any other kind asks; the same Reload and Quit shortcuts, and the same keys
  of the interface size and full screen (`desktop/zoom.go`: `CmdOrCtrl+=`, `CmdOrCtrl+plus`, `CmdOrCtrl+-`,
  `CmdOrCtrl+0`, F11; on macOS and Linux without a tray host the View menu's items carry them, Ctrl+Cmd+F for
  full screen on macOS). Wails consumes a key one of them matches, so it never reaches the page or the
  terminal: Windows always did, Linux does through the fork's fix (Desktop release build). The interface size
  is one level for every window (Desktop app settings), given through Wails' `SetZoom` (the window's `Zoom`
  option, and again when the page starts loading on macOS, which ignores that option, or when the runtime
  reports ready showing another level); it changes only the webview's display factor, never a document, the
  token or a device permission, and `ZoomControlEnabled` stays off (no Ctrl+wheel or pinch zoom of WebView2's
  own). Full screen is a window's state only and is not kept. Each window's
  token hook and closing hook are set in `Window.OnCreate`, which Wails runs before the window does, so a
  page that loads at once still gets its token, under the same main-frame and origin check; the same hook
  starts watching the end of its page's process (Desktop webview recovery). The window that
  sent a request is the ID in `x-wails-window-id`, which Wails sets on every request from the native window
  it came from, over whatever the page sent (`x-wails-window-name` is set the same way; this code never reads it). `POST /desktop/window/main` (same checks) sends the main window to a
  `ValidWindowLink` and closes only the window that sent it, and only when that is a window Go opened (403
  `not_a_window` from the main window or an unknown ID). Go sends it there with a fixed script
  (`mainLinkScript`) that gets the link only as JSON data (the app's origin, the link's path and query, its
  fragment, the whole URL), never as code, and acts only when the main window's document has the app's
  scheme and host (as the token): when the link has a fragment and the document shows the same path and
  query, it sets `location.hash` (WKWebView would load the page again on any URL Go sets, dropping the
  terminal streams), otherwise it loads the app's origin joined to the link. The windows Go opened close, and the proxy waits for them and for any being opened (2 s at most) **before** it reaches another target; from then until the main window was sent to the new target no window opens (409 `not_ready`), so none loads the new target on a link of the old; they close too when the main window shows
  the offline page (but for one with unsaved changes: Desktop unsaved changes) and after the app's update. Closing the main window while the app keeps running in the
  background (Desktop app settings: the setting on, and a tray icon or macOS's Dock to show it again) only
  hides it (`windowClosing` cancels the close): the windows Go opened stay, and still close at every place
  above. Otherwise, and always once the app quits (`quitting`, set by `quit` and by Wails' `ShouldQuit`,
  which every quit asks first, macOS's Quit and Cmd+Q too) or Windows ends the session, closing the main
  window closes all of them, and a window being opened then closes as soon as it is made (an epoch counter),
  so the app quits as before (on macOS, whose option to quit with the last window is off so a hidden window
  never ends the app, `windowClosing` quits it). The hidden main window keeps its document and its token as
  before; nothing else is loaded into it, and showing it again (the tray icon, its Open Termote or the macOS status icon's, the Dock
  icon, a notification) only shows it. A link, like a title, is never logged.
  At the app's start and on a target change, the main window shows the PWA first; when the connection is not over and
  the link has not greeted after 400 ms, Go sends it to `/desktop/starting` (never while it shows the offline page),
  and Go alone sends it on: to `/` once the target was reached, to `/desktop/offline` when it was not. A link that runs
  already is no proof of a server (desktop-link outlives it), so the server is asked, and a link nothing answers on
  is started again, which tells why (`Backend.Check`). The navigations
  go through one lock (`navMu`, never taken on the main thread), and each carries the connection's number (`seq`),
  taken with the target under the lock where the target changes (`beginConnect`). Every effect of a connection's end
  (the offline page and state, closing the windows Go opened, the menu's version, the version watch, the web mode
  read after it, the startup page's end) runs under `navMu` only while its number is still the current connection to
  that target
  (`unreached`, `connectionEnded`), and its check writes the offline page's word only then. The version watch is the
  target's: a target change resets it under `d.mu`, and a connection's end sets it under `d.mu` only while its backend
  is still the target, before the menu waits for the main thread: a connection that is no
  longer the current one (another target, a retry, the event feed's) changes nothing. A deep link that comes while the
  startup page shows is held (one, the newest) with the target it was resolved for, and loaded instead of `/` only by a
  connection that reached that target, also through the offline page's retry; a link resolved for a target that is no
  longer the current one is dropped, and a target change drops the one held. A link sent at once goes in the same
  `navMu` hold that checked its target (`sendLink`, only ever on a goroutine), and a target change sends the window to
  the new target's start under `navMu` too, so a link of the old target never shows on the new one. A page that replaces the startup page (a
  notification's pane, the crashed page, a link a window Go opened hands to the main window) drops its state first
  (`replaceMain`, off the main thread), so reaching the target does not send the window on to `/` over it. `endSwitch` runs only after the main window was sent to the new
  target, so no window opens on a link of the old one while the startup page shows.
- **Desktop window titles** (`desktop/windows.go`, `desktop/internal/core/windows.go`,
  `pwa/src/utils/desktop-net.ts`): each window's title follows its page's `document.title`, which the page
  sends with `POST /desktop/title` (token, Origin and `Sec-Fetch-Site` as every `/desktop/*` route, POST
  only, `application/json`, 2 KB, no unknown field; 204). Go sets the title only of the window in
  `x-wails-window-id` (Wails' value, not the page's), and only when it is the main window or one Go opened
  (403 `not_a_window`). The title is untrusted (a tab named by a program in a pane, an agent's title, a file
  name, a tab of another machine): `cleanTitle` removes what the notifications' rule removes plus every
  control, format, private-use, surrogate and unassigned character, variation selectors and blank fillers
  (`U+034F`, `U+115F`, `U+1160`, `U+3164`, `U+FFA0`, `U+2800`), turns every kind of space into one plain
  space, trims, and keeps 128 characters. Go then cuts the page's part to 80 characters and always adds its
  own `" — Termote"` after it (and the target's label from its own list when there are several; this computer's label is Go's own word for it in the page's language, never the page's text), so no text can remove the app's name from the title string (a wide page title can still push it past what the OS shows of a narrow window); the offline page, the startup page, and a page that told nothing yet, show `Termote` (with the target's label); while the main window shows the offline or the startup page a title it sends (a late request of the page before) is dropped, until Go sends that window back to the PWA. The title goes only to the native title API, on the main thread,
  for a window Go finds by ID then, never into JS or HTML, and is never logged. This is the only way a page
  changes a window's title: the runtime filter refuses `Window.SetTitle` (Desktop proxy), and Wails'
  native message channel has no title command.
- **Desktop unsaved changes** (`desktop/unsaved.go`, `desktop/internal/core/windows.go` `serveUnsaved`,
  `pwa/src/utils/desktop-unsaved.ts`): closing the web view runs no `beforeunload`, so the page tells with
  `POST /desktop/unsaved` (checks and limits as `/desktop/title`; `{"unsaved": bool}`, 204) whether it holds
  changes of files the device does not keep. Only that boolean goes, never a file's name or text, and it
  counts only for the window in `x-wails-window-id` (403 `not_a_window`). While one is set, a quit (Wails'
  own too, `shouldQuit`), closing a window that does not hide, an update's restart (before anything is
  swapped in; 409 `restart_declined`), Reload of that window and a change of target (`chooseTarget`; a
  `termote://` link's own question says it instead) ask first in a native dialog a page cannot click, Cancel its default,
  one question at a time; its words are the app's own (`texts/<locale>.json`). The page can only make the app ask, never quit, and never
  stop a quit the user confirms. Nothing is asked once the app quits for good, as Windows ends the session
  (`sessionEnding`), or for windows Go closes itself. The state is dropped as a new page loads and as its
  window closes, and does not count under the offline and startup pages. When a connection ends without
  reaching the target (`unreached`), a window whose state is set keeps its page (`leaveUnreached`): the main one
  is not sent to the offline page, one Go opened is not closed. A kept main page also keeps its badge count and
  its word on the hidden workspaces, which it posts only when they change; the menu and the other windows
  change as always. Once its changes are gone, or the event feed is back, the target is tried again, and the
  offline page shows if it still is not reached. So a page can only put off the offline page, which grants it
  nothing: the proxy reaches no server meanwhile. Once the user agreed to a reload or a
  change of target, Go runs one constant script in the page (`letGoScript`) that makes it drop its `beforeunload` question, so the
  web view does not ask again. A reload or navigation the page starts itself asks in the page's own dialog
  (`pwa/src/utils/leave-guard.ts`): WKWebView runs no `beforeunload` question.
- **Desktop webview recovery** (`desktop/internal/core/renderer_gone.go`, `desktop/webview_gone*.go`,
  `desktop/internal/core/proxy.go` `serveCrashed`, `servePage`): when the process of a window's page ends (a
  crash, out of memory, the OS killing it), the app only ever loads again the page that window's own view
  holds, in that view, or the app's own pages below; it never takes a URL from the page, the server or the
  event, and never navigates elsewhere. On Linux (GTK 4 and WebKitGTK 6.0, cgo; Wails watches nothing there)
  the app finds the window's `WebKitWebView` by walking the GTK window's children at most 8 levels deep
  (none found: logged once, the window runs as before), on the main thread at the first load's start and
  again when the runtime is ready (once per window), connects its `web-process-terminated`, `destroy` and a
  weak reference, and calls `webkit_web_view_reload` on that view (its URL and the pane in its hash kept)
  only on the main thread and only while the view is still in its table: `destroy`, its finalization and the
  window's closing remove it, so a freed view is never used. A reload runs at once, then at most once every
  30 s per window: an end within 30 s of the last reload waits for the rest, with at most one reload waiting,
  so a page that keeps ending neither loops fast nor stays blank; an end the webview asked for
  (`TERMINATED_BY_API`) is none, and a reload the user asks (Reload, its shortcut) drops the one waiting.
  Closing the main window into the background keeps the watch (a hidden window is the one the OS ends
  first). On macOS WebKit's view reloads the page itself (Wails, no limit): the app counts the ends
  (`events.Mac.WebViewWebContentProcessDidTerminate`), and the 4th within 5 minutes sends the main window to
  `/desktop/crashed` and closes a window Go opened; the count then starts again. `/desktop/crashed` is one of
  the app's own pages: GET or HEAD only (405 otherwise), the page policy (no script, no frame), the app's
  words in the page's language and a link to `/`, nothing of the target. On Windows the app adds nothing:
  Wails reloads, after the browser or the renderer process ended, the last URL Go set (not the page's), with
  no limit when the page loads and ends again, a known limit. That URL may be `/desktop/offline`: the
  offline page, loaded once the last check reached the target, uses up the keys of its Start and Install
  buttons as any page of another state and goes on to `/` (a page that reloads there, no redirect). The
  token reaches a reloaded page only through `giveToken` at its runtime's readiness, under the same
  main-frame and origin check. The log names the window's ID and the reason (`crashed`, `memory`), never a
  URL or a title.
  That URL may also be `/desktop/starting`: while the connection runs it reloads only itself, and once the connection
  is over it shows the steps and a link to `/desktop/retry`, never going anywhere by itself.
- **Desktop file drop** (`desktop/windows.go`, `pwa/src/utils/file-drop.ts`, `pwa/src/hooks/use-file-drop.ts`,
  `server/files_wsl.go`): every window takes a file drop (`EnableFileDrop`), acted on only over an element marked
  `data-file-drop-target` (the terminal, the Chat composer). Go hands the dropped paths and that mark to the page
  with `ExecJS` only when the page is on the app's own origin (as the token), both as JSON data, never as code
  (`fileDropScript`); the drop passes through the runtime's `FilesDropped` call, which the Desktop
  proxy lets through. The page takes them as text the user typed: the terminal types them (quoted as below), the Chat
  composer shows a chip each and adds them to the message. Termote uploads, reads or opens
  none of them from its path: the agent reads the file itself. Where the page's own drop event carries the files
  (WebView2, Windows), the images among them are uploaded as a browser's are, and the paths with their names in that
  drop's next path event (within 5 s) are left out; Go reads no file for it. A view-only client takes no drop, and a page showing another
  machine refuses one (that machine cannot see this computer's files). A forged event only puts text into the page's
  own input, which the page can do anyway. The terminal types a path as it is only when it holds no character a shell
  treats specially, else single-quoted (POSIX `'\''`; for a drive or share path PowerShell's, every quote it reads as a single
  one, `'` and `‘ ’ ‚ ‛`, doubled; cmd.exe panes are not a target, single quotes protect nothing there), never inside double
  quotes (`$(...)`, backticks and `$var` still expand there); a path with a control character is refused, in the
  composer too. Under WSL the snapshot's caps carry `wslMounts` and `wslShare` (the
  drives' mount and the distribution's share `detectWSLWindows` read), never to a view-only client or over the
  machine bridge; a drive path maps under the mount, a path in the distribution's own share loses the share, any
  other share is refused. A chip opens its file in Files only through the existing routes (the pane's root, a
  Place, or `files/mentioned` once the transcript names it). A row dragged from the Files tree
  (`setDraggedPaths`, its own type `application/x-termote-paths`, mouse only) carries the server's absolute path
  the tree already shows, in any client and machine: taken without the WSL mapping or the other-machine refusal,
  never with a control character, never read or uploaded. A browser learns no dropped file's path: only images
  go up, through Image uploads ([`files-write.md`](files-write.md)).
- **Desktop device cookie** (`desktop/internal/core/pairing.go`, `autopair.go`, `device_name.go`,
  `targets.go`): the app signs in through the server's own `/pair` (a code from
  `termote pair --role full --expires never`; the form's `name`, kept only when the code has none, is the
  app's device name below) or `/login`, posted by Go from `POST /desktop/signin` (JSON, 4 KB limit, token
  required); the password is never logged or stored. `{"auto": true}` (with neither `code` nor `username`, else 400; `user` only with
  `auto`) has Go pair the app itself: it runs the target's `termote pair --json --role=full --name=<name>
  --expires=never` (60 s, an answer over 4 KB refused), where `<name>` is `Desktop (<computer>)`
  (`device_name.go`): the computer's host name is untrusted, cut at its first dot, stripped of invalid
  UTF-8, control and format characters, trimmed and bounded so the whole name stays within the server's 64
  bytes, plain `Desktop` when nothing is left; it is one argv element (never a shell; inside WSL the
  script's `"$@"`), not secret, and a CLI refusing it (`--name must be ...`, or `pair takes no
  arguments` should the name ever be split) gets the same command once more with plain `Desktop`, so the
  name never keeps the app from pairing; nothing else of the argv changes. It redeems the code on `/pair`
  like a typed one, only when the answer parses, the code is `^[0-9A-Z]{5}-[0-9A-Z]{5}$`, `role` is
  `full` and `target` is `native` (a container's code never redeems on the server `desktop-link` reaches). On 2.38.x only, whose
  CLI refuses `--json`, it runs the same command without it, only when `status --json` names a service
  (`supervisor`, so `pair` does not pick the container), and takes the one code on the one `Code:` line
  saying `full access` (ANSI stripped). The code lives in Go's memory only: never logged, never in an argv,
  never sent to the webview, never written. It runs on a target's **first run only**: once the app signed
  in there (kept as `signedIn` in `settings.json` after any success, never cleared; a cookie file of the
  target from an earlier version counts too), a page's `{"auto": true}` answers `auto_signed_out` and runs
  nothing, and only `{"auto": true, "user": true}`, the page's "Pair automatically" button, pairs again,
  so Log out, a revoke or a new password keeps its effect until the user asks (an upgrade that saves the
  password as a hash signs the app's device out the same way, once: the button pairs it again). Either first waits for an
  attempt in flight on the target, then reads `/api/mux/devices` with the app's cookie (`SessionFull`): a full
  session answers OK at once and mints nothing, so a sign-in screen that opened while the app paired itself
  again after a new password goes on signed in (the server refuses to pair a browser already signed in). A script of the main frame
  holds the token and could send `user: true` too; accepted, since it can already use the proxy, and any
  process of the user can run `termote pair` (see agents.md). Per target and launch: one attempt in
  flight (a second request waits for its answer), a code minted at most once per 30 s and 3 times (the
  user's press restarts the count once; a failure that minted nothing does not count), an attempt started at most once per 2 s, minted or
  not (a CLI that fails fast must not start a process per request): within a gap `auto_wait`, past
  the count `auto_limit` (until the app restarts). A request of another backend of the same target (switched
  away and back during an attempt) gets `auto_wait` rather than the previous backend's answer. The app never revokes a device itself: a code carries no device id, and a revoke cascades
  to the devices that one paired; `termote devices` lists each `Desktop` record. Failures answer a fixed
  reason (`auto_signed_out`, `auto_old`, `auto_refused` with the CLI's first stderr line, control
  characters removed, at most 200 characters, `auto_container`, `auto_wait`, `auto_limit`, `auto_too_many_devices`,
  `auto_too_many_codes`, `unreachable`, `failed`) and the target's label; the page shows it as text. After
  `auto_signed_out` it shows only that reason and the button, the manual form behind a "Sign in another way"
  link (hiding it changes nothing Go allows); after any other reason the manual form shows at once. Every `Set-Cookie` the server answers, there or through the proxy, is taken by Go and removed
  from the response, so the webview never holds a session or device cookie; the proxy also strips any
  cookie the page sends. The cookies are kept per target in `<user config dir>/termote-desktop/
  cookies-<target>.json` (on Windows `%LocalAppData%`, never the roaming `%AppData%`, and the file takes
  that folder's per-user ACL: Go's modes are not ACLs there): mode 0600 in a 0700 dir, written through a temp file and a rename, at most 16,
  names `^[A-Za-z0-9_.-]{1,64}$`, a past expiry or a negative Max-Age deletes. Signing out or revoking
  the device on the server makes the next request 401, and the page shows the sign-in screen again.
- **Desktop Content-Security-Policy** (`desktop/internal/core/csp.go`): the app sets the server's
  headers on the files it serves itself, worked out once from the embedded files. The app page's policy is
  the server's with `connect-src 'self'` (no WebSocket, no other host), `frame-src` naming each
  `assets/mermaid-sandbox-*.html` by full URL (`'none'` without one), `manifest-src 'none'`,
  `frame-ancestors 'none'`, and its inline scripts by SHA-256 only (`frame-src` also names exactly
  `<origin>/desktop/html-frame`, the HTML preview's frame, never a `/api/` prefix; without a sandbox page
  that URL alone); the sandbox page keeps the server's
  sandbox policy (`sandbox allow-scripts`, its own script by hash, `X-Frame-Options: SAMEORIGIN`).
  Every file also gets `nosniff`, `Referrer-Policy: no-referrer`, COOP and CORP `same-origin` and the
  server's `Permissions-Policy`. The offline page has a policy of its own: inline styles, nothing else.
- **Desktop HTML preview frame** (`desktop/internal/core/html_frame.go`, `pwa/src/utils/html-preview.ts`):
  the webview's frame of an HTML preview never sends or holds the launch's token. The page asks `POST
  /desktop/html-frame` (token, Origin and `Sec-Fetch-Site` checked as for `/api/*`; body `{url}` at most
  4 KiB) for a key to the `files/html` URL it would frame: `url` must match
  `^/api/(mux|machines/[0-9a-f]{16}/mux)/panes/[^/?#]+/files/html?` with a query, without a scheme, host,
  user, fragment, backslash, `.`/`..` segment (escaped too), `%2F`/`%5C` or any `check` parameter, else
  400. The key is 32 random bytes (base64url), kept with the URL and whether it has `scripts=1` (exactly)
  for 60 s, at most 16 waiting (a new one drops the oldest), compared in constant time against every key
  and used up by one `GET`/`HEAD /desktop/html-frame?key=<k>`; never logged. That GET (no token) reads the
  stored URL over the link with the app's cookies (as Desktop save reads `url`) and sends only a 2xx's
  bytes, at most 4 MiB and 4 KiB (the server's storage script in a page whose scripts run), with headers Go sets, none of the server's: the server's HTML preview policy for
  the stored `scripts` (the same strings, a test reads the server's test that pins them), `X-Frame-Options:
  SAMEORIGIN`, `nosniff`, `Referrer-Policy: no-referrer`, COOP/CORP `same-origin`, the app's
  `Permissions-Policy`, `no-store` and `text/html` (`; charset=utf-8` only when the server sent exactly
  that). A key unknown, used or expired (404), no target, a refusal or a page too large (502) answer a
  short page of the app's words under `pagePolicy`, never the server's text. The frame's origin is
  `null`: `/api/*` and every other `/desktop/*` need the token it does not have, and `/wails/*` refuses
  its Origin (403)
- **Desktop terminal relay** (`desktop/internal/core/streams.go`): the Wails stream `termote-term` takes
  one opening frame naming a path and query; only `^/api/(mux|machines/[0-9a-f]{16}/mux)/stream$` without
  a scheme, host, user, fragment or escaped path is relayed (else close 4403). Go opens the WebSocket
  itself over the link with the app's cookies and the server's same-origin headers, so the server's
  stream token and Origin checks run as for the web build; a refusal reaches the page as 4000 + the
  status. Frames are relayed as they are, at most 32 MiB each; either side closing closes the other.
- **Desktop save** (`desktop/internal/core/save.go`): `POST /desktop/save` (token required) asks where
  with the system's save dialog, on the window that sent the request (`x-wails-window-id`) when Go opened
  it, else on the main window, then writes the request's body, or the server's answer at `url`, to the
  path the user chose (a link written through to its file), through a temp file beside it and a rename; a
  file replaced keeps its permissions, a new one is 0644. A body the page sends is capped at the server's
  `files/upload` cap (100 MiB, a test compares the two): 413 `too_large` before the dialog when its length
  says so, else when it passes the cap, with no file left. `url` must be a relative `/api/` path
  (no scheme, host, user, fragment, backslash or `..` segment, never `/api/mux/desktop`), read with the
  app's cookies like any proxied request. The name the page offers is cut to its last element, without
  control, reserved, invisible or direction characters (the notifications' rule, so a name cannot show
  another extension than it has), at most 200 characters with its extension kept; the page never names the
  path written.
- **Desktop open with system app** (`desktop/internal/core/open_file*.go`, `pwa/src/utils/desktop-open.ts`,
  `pwa/src/components/files-view.tsx`, `file-actions-menu.tsx`): Files' **Open with Default App** and **Show in
  Finder | Explorer | Folder** are offered only when the tree answers `localOpen` (Opening a file with the
  system's app in [files-read](files-read.md): the desktop socket, not the bridge, full role, a server on the
  host) and the page is the desktop build, never for a sensitive file not shown nor a path the tree reads
  through a link. `POST /desktop/open-file` `{pane, place, root, path, reveal, run, select}`: token, Origin and
  `Sec-Fetch-Site` as every `/desktop/*` route, POST and `application/json` only, 16 KiB, no unknown field
  (400); `pane` a pane id as the held reply takes it (`validPaneID`), `place` `[A-Za-z0-9_-]{1,64}`, `root`
  and `path` non-empty, at most 4096 bytes, valid UTF-8, no NUL or line break (400). No target → 503
  `desktop_unreachable`; a target other than this computer's (WSL) → 409 `use_windows`; one open at a time
  (429 `busy`); 20 s for the server and the opener. The app posts `files/open-local` itself, with its cookie
  and the server's own Origin, the root and Place in the query; a refusal reaches the page as its status, its
  code when it is a word and the `root` of a 409, nothing else of the body; the server's 501 (a server under
  WSL) → 409 `use_windows`. The path opened is only the answer's `abs`, which must be absolute, at most 4096
  bytes, valid UTF-8, without NUL or a line break, `kind` `file` or `dir`, `id` two decimal numbers, else 502
  `open_failed`. Right before the opener runs the app opens `abs` itself and refuses it (409 `changed`) unless
  it is still that item: on macOS and Linux `open(O_NOFOLLOW|O_NONBLOCK)` then `fstat` (a link, a FIFO,
  another device and inode or kind refused); on Windows a handle opened with `FILE_FLAG_OPEN_REPARSE_POINT`
  (any reparse point refused), its volume serial, file index and kind. Unless `run` or `select`, what the
  name does not show asks the user (403 `runs_program` with `why`; the page asks **Run this file as a
  program?**, Cancel focused, and posts again once with `run`): on macOS, read on that descriptor
  (`fgetxattr`), `com.apple.FinderInfo` with the bundle or alias flag, or on a file a type or creator code
  (a short one counts), a non-empty `com.apple.ResourceFork` or `com.apple.LaunchServices.OpenWith`
  (`metadata`), `com.apple.quarantine` (`downloaded`); on Linux a file's first 4 KiB read from that
  descriptor: ELF, `#!`, `MZ`, a Java class, a first group `[Desktop Entry]`, `[KDE Desktop Entry]`,
  `[Desktop Action`, `[Flatpak Ref]` or `[Flatpak Repo]` (`content`), so `application/x-executable`,
  `x-shellscript`, `x-desktop` and the like ask whatever the name. The openers, argv only, never a shell,
  `ShellExecute` or PATH, cwd `/` (Windows: the system directory), the app's environment, an exit status
  read (except Explorer's) for at most 10 s, after which one still running is left to end: macOS
  `/usr/bin/open <abs>` or `open -R <abs>` (`abs` starts with `/`, never an option); Linux the portal's
  `org.freedesktop.portal.OpenURI.OpenFile` (`OpenDirectory` to show) with that descriptor, so nothing reads
  the path again; only when there is no session bus, portal or method, `gio open`, else `xdg-open`, from
  `/usr/bin` or `/bin`, after an `lstat` of `abs` matches the id once more (to show: the file manager's
  `org.freedesktop.FileManager1.ShowItems` with an escaped `file://` URI, else the folder holding it opened
  the same way); a portal that refused or did not answer is the answer, never passed by; Windows
  `<GetWindowsDirectory>\explorer.exe` with a command line written by the app, the path quoted as an argument
  of its own after `/select,` (Explorer drops `/select,` from a quoted argument; a path holding `"` refused).
  An opener's error goes to the app's log only; the page gets 500 `open_failed`, never its words. Not covered: on macOS and
  Windows, and on Linux without a portal, the opener reads the path again after the check, so a swap in that
  gap is opened (as files/open-windows); what changes after the read (a folder's contents, a file's bytes or
  attributes, LaunchServices' own database or a handler chosen for the type, a type's app picked by content
  on Linux where the name is viewable) is the system's, as when the user opens the file themselves; a file
  manager showing a folder draws thumbnails of what it holds.
- **Desktop remote images** (`desktop/internal/core/remote_image.go`, `pwa/src/utils/desktop-image.ts`,
  `pwa/src/hooks/use-markdown-image.ts`, `pwa/src/components/markdown-preview.tsx`): an https image of another
  host that a previewed Markdown file names stays a link until the user presses **Show images from other hosts**
  above that preview (desktop build only, shown when the file names one); the choice lives in that preview's
  state, for that file in that tab, and is kept nowhere (no localStorage, files persistence or setting), so
  another tab, another file or a reload asks again. Then `GET /desktop/image?url=` (token, Origin and
  `Sec-Fetch-Site` as every `/desktop/*` route; GET only) reads it on the user's machine, near the screen and
  three at a time like the file images. The URL must be absolute https, port 443 or none, without userinfo or
  fragment, at most 2048 bytes, its host not an IP address of the ranges below; the client has no cookie jar,
  sends no Referer and no token, a generic User-Agent, takes no system proxy, and its `net.Dialer.Control`
  refuses loopback, private, link-local, CGNAT, unique-local, site-local, unspecified, multicast, the
  IPv4-carrying IPv6 ranges (IPv4-compatible, NAT64, 6to4, Teredo) and IPv4-mapped addresses on the address actually dialled (after DNS, so a rebinding name is refused
  too); at most three redirects, each checked as the first URL. 5 s to connect, 15 s in all, 5 MiB (413
  `too_large`, by the header and by what is read), 40 megapixels by the image's header (`too_large`), an SVG
  at most 256 KiB of the body read (`too_large`: it has no pixel count, and a small SVG that is costly to draw is
  an accepted risk), four at once (429 `too_busy`). The type comes from the bytes only: PNG, JPEG, GIF, WebP, or SVG when its first
  element is `<svg`; anything else is 415 `not_image`. The answer carries the type Go read, `Cache-Control:
  no-store`, `nosniff` and `Content-Security-Policy: sandbox; default-src 'none'`, and none of the host's
  headers (no cookie, CSP or CORS header passes). A refusal is 400 `refused`, an unreachable host or a status
  but 200 is 502 `unreachable`; the log names Go's error kind only (`RemoteErrKind`: fixed words, never the answer's text), never the host, the path or the query. The page
  shows a raster image from a `blob:` URL (revoked once replaced or unmounted) and an SVG as a `data:` URL,
  read again by `imageSource`, inside an `<img>`, so its CSP (`img-src 'self' data: blob:`) is unchanged; one
  that cannot be read stays the link. An http image never loads.
- **Desktop notifications** (`desktop/internal/core/notify.go`): Go reads `GET /api/mux/desktop/events`
  with the app's cookie and shows a native notification per event, with the service worker's words and
  name rules (control, format and invisible characters removed, 64 characters, a workspace hidden on
  this device named nowhere, names read from `snapshot?peek=1`, job titles from `jobs?all=1`). A job's
  notification (`readJob`, the machine's `jobs?all=1` for an event with a valid `machineId`) shows only
  the generic body (`jobFallback`, `jobOther`) when the job's workspace (`workspaceNow`, else
  `workspace`) is hidden on this device: its group in that server's `snapshot?peek=1` has a hidden key
  (`hiddenKey` with that machine's id), or its checkout's for a linked worktree (`groupHidden`, shared with
  a pane's names and the waiting agents menu). With a hidden key and no readable snapshot the body is generic too (`workspaceHidden`);
  with nothing hidden no snapshot is read for a job, and a job with no workspace, or one no longer in the
  snapshot, keeps its title, as the service worker does. A tab nobody named (`autoNamed`) goes by the title
  Claude Code or Codex gave its conversation (`shownTabName`, `desktop/internal/core/tab_name.go`; at most 32
  graphemes, never a path, a lone word or a command line, then cleaned as any name), by the page's own rule:
  `autoTabName` in Go, the page's and the service worker's are held to the same cases
  (`pwa/src/utils/tab-auto-name-cases.json`). The title may name the project, so the tab keeps the backend's name
  in a workspace hidden on this device or a linked worktree whose checkout is, and while the page has not told
  which ones are hidden (`Prefs.HiddenKnown`, read before the list); without a snapshot no name shows at all. No
  title is logged, and it chooses nothing: the link, the buttons and the reply follow the event's ids. On Linux
  the body shows as written: a daemon with `body-markup` gets `&`, `<` and `>` escaped, once, by the app's own
  D-Bus client for what it sends (`Send`) and by `DaemonBody` for what Wails sends, which passes the body
  through as it is; `DaemonBody` asks the daemon that owns the name at that moment, one without buttons too, and
  gives the body unescaped to one that does not read markup or does not answer. The notifications read the snapshot themselves
  (`readSnapshot`, every event a new request, a machine's too); they never take the shared reader of keeping
  the computer awake and the waiting agents menu (`readTargetSnapshot`). The reads and the notification of
  each event run on a worker of what the event is about (`notify_worker.go`: one job at a time, the newest
  waiting one replacing an older), never on the feed's loop, which only ends the pane's answer tokens
  (Desktop notification answers) before it hands the event on. A `blocked` notification of a pane whose
  workspace is not hidden here may also carry the dialog's title, its cleaned body and its options' labels,
  with buttons (Desktop notification answers); a hidden workspace's keeps the names-only body. The page
  tells Go its language, hidden workspaces and finished-turn choice through `POST /desktop/prefs` (token
  required, 64 KB limit, unknown values ignored, at most 1024 hidden keys). The language only picks which of
  the app's own word tables (`texts/<locale>.json`) the dialogs, the menu and the app's pages use: no text of the page
  reaches them. Only a language the app offers is taken (`speaks` in `prefs.go`, the list `locales`); a development
  build also takes one that has a file, never a release build. It is kept in `settings.json` (`locale`; `SetLocale`), so the next start's
  menu and dialogs speak it before a page loads; a saved value the app does not speak reads as `en`
  (`SavedLocale`). A click opens only a link Go
  built itself and that matches `ValidLink` (a pane of this server or a machine, that pane's Chat with the
  exact suffix `?view=chat` and nothing after it, or the Plan, alone or with `&job=` and a job's id of 16 hex digits), always in the main window. No native notification shows while any window of the app is on screen and focused, asked
  of each window as it is at that moment (the page shows its own banner); a hidden window is not on screen.
  The notice that the app still runs, sent once the first time the main window hides (`closeHint`), is one
  of the app's own texts with the fixed link `/`, kept as sent in `settings.json` only once it was. On
  Windows,
  Wails registers the toast activator for the current user only (`HKCU\Software\Classes\CLSID\<app
  GUID>\LocalServer32`, naming the running exe); the manifest runs the app `asInvoker`, never elevated.
- **Desktop notification answers** (`desktop/internal/core/notify_answer.go`, `notify_reply.go`,
  `held_reply.go`, `notify_worker.go`, `pwa/src/hooks/use-desktop-held-reply.ts`,
  `notify_linux.go`, `notify_categories_darwin.go`, `screen_lock*.go`, `desktop/main.go`): a `blocked`
  notification has buttons only for a card that `agent/prompt` gave a `promptId` (role full; never a
  view-only device's card, never Codex on tmux) and whose session `agent/transcript?head=1` names (read at
  most 1 MiB, for a server without `head=1`); both are read on the event's worker, the dialog up to 3
  times 400 ms apart, within 3 s, else the notification is the names-only one. `planAnswer` keeps the
  server's `notificationMayChoose` rules (a test shares its cases' names): only `permission` or `select`,
  no `fields`, one question (no tab row, or the question's own tab and Submit with the question's open);
  never an option that `grants`, the free-text option or "Chat about this"; on a permission dialog only
  the first "No…" option ("Deny") and, when the first option reads `^Yes(, (proceed|once))?( \([a-z]\))?$`
  and the card is not cut (no `cut`, no body starting with "…", not OpenCode, body not over 240
  characters in the notification), "Allow once"; on a `select` 1 to 3 options (none with more, none on a
  `cut` card), each button only a number, the labels listed in the body (64 characters each). The body
  is cleaned (control, format and invisible characters removed, spaces joined, 240 characters). Go keeps,
  in memory only, a record under a 128-bit `crypto/rand` token: the target, the machine and pane, the
  session, a SHA-256 fingerprint of the card (kind, title, body, `cut`, each option's index and label,
  the steps; not the `promptId`), the option of each button, 10 minutes; at most 256 records, and only
  the latest token of a pane counts. Every `blocked` or `done` event of a pane ends its token on the
  feed's loop, before the checks that may show nothing (a focused window, finished turns off, a hidden
  workspace); a card read while an event came or a reset happened gets no token; the end of a read of the feed and the next read,
  a change of target, and on Linux a new owner of the daemon's name end every token. The notification's
  data holds the link and the token only, never the `promptId` nor an option's number. A click is taken
  on the OS's thread only to copy the action and the token (at most 8 handled at once, more dropped) and
  answered on a goroutine (35 s): nothing while the screen is locked (macOS
  `CGSessionCopyCurrentDictionary`, Windows `WTSQuerySessionInformationW` `WTSSessionInfoEx`, Linux
  logind's `LockedHint`; a state that cannot be read counts as locked on macOS and Windows, unlocked on
  Linux, whose lock screens show no buttons); the token must be known, unused, unexpired, the pane's
  latest and of the current target, one click of a pane at a time; Go reads the dialog and the session
  again, both must match, then posts `agent/answer` with the `promptId` just read, the option from the
  record (never from what the OS returns) and `"via": "notification"`, so the server applies the same
  rules (`via: notification` under Agent chat in [agent chat](agent-chat.md)). A refusal at any step sends
  nothing and shows one of the app's own notices (out of date, changed, locked, view only, refused, not
  confirmed, failed) with the pane's link; the log names that outcome only, never the dialog, an option,
  the token or the `promptId`. The categories are fixed and hold no word of a question (Wails keeps them in
  a 0644 file on Linux and in the registry on Windows): `termote-perm-yes-no`, `termote-perm-no`,
  `termote-choice-1..3`, registered at start and on a change of language; Windows through Wails, macOS
  with the app's own cgo (buttons with `UNNotificationActionOptionAuthenticationRequired`, the body
  replaced by "Agent needs you" on the lock screen, other categories kept), Linux none: the app's own
  D-Bus client sends each notification's buttons and takes `ActionInvoked` and `NotificationClosed` only
  from the current unique owner of `org.freedesktop.Notifications` (`GetNameOwner`, then
  `NameOwnerChanged`) on `/org/freedesktop/Notifications`, never from another connection (a test fakes
  one); a daemon without `actions` gets no buttons. Once a pane had such a notification, its later ones go
  through that client so `replaces_id` replaces it. An answered notification is removed on macOS and
  Linux; Windows cannot remove or replace a toast (Wails has no way), so only its token ends. By the
  user's choice (2026-12-13) the dialog's text stays in the OS's notification store after the answer:
  Action Center (whose toast also copies the whole notification, body and data, into each button's
  arguments), Notification Center, the daemon's history. Scope: a process running as the same user can
  already read the app's cookie file or run `termote pair` and call `agent/answer` itself (as
  `agents.md` says), so these checks remove an easy path, not a barrier: such a process can still call
  Windows' toast activator with arguments read from Action Center's database, or take the daemon's name
  on Linux, and pick at most a safe option of the latest notification within 10 minutes.
  A `done` notification of a pane whose workspace is not hidden here gets a reply field (macOS, Windows:
  the fixed category `termote-reply`, `TEXT_REPLY`, registered as the others, on macOS with
  `UNNotificationActionOptionAuthenticationRequired`) or a Reply button (Linux, `termote-reply-open`, through
  the app's own D-Bus client, which only opens the pane's Chat) when `agent/transcript?head=1`, read on the
  event's worker, names an agent that takes a message (claude, codex, opencode), a session and a cursor.
  Its record, in the same store under the same token rules, holds the target, the pane, that session and
  that cursor, 30 minutes. The reply is taken on the OS's thread only to copy the token and the text, and
  sent on a goroutine (7 min 45 s, past the server's longest wait for a queued message): Go cleans it as
  the server's `cleanText` does (CRLF and CR to LF, no control character but newline and tab) and also
  drops the spaces, control, format and invisible characters before its first character, then checks
  the screen lock, the token (known, unused, unexpired, the pane's latest, the current target, one send of
  a pane at a time), a first character "!" (refused, as the server's `shellEscape`) and 16 KB, and posts
  `agent/message` with that text, the cursor read when the notification was shown and `"via":
  "notification"` alone: never `replaceDraft`, an image or `starting`, so the server sends it to that
  session only and never over a draft. On `session_changed` Go reads `head=1` once: the same session (the
  server restarted and cannot check the old cursor) gets the message once more with the new cursor,
  another session does not. A reply that is not sent (a draft, another session, not ready, a "!", too
  long, locked, out of date, any failure) is kept, in memory only (never on disk, never in a log), one per
  target, machine and pane, the newest in place of an older one, 30 minutes, at most 64, each cut to
  64 KB; a reply to a token
  ended by an event or a reset is kept too (the ended reply records stay known for that, at most 256), one
  to a token Go never issued is not. Go then shows one of its own notices with the pane's Chat link; a
  click opens it and dispatches the fixed page event `termote-desktop-held-reply` (no data, the app's
  origin only). The page asks `GET /desktop/held-reply?machine=&pane=` (a valid machine id, a pane id of
  at most 256 bytes that `ValidLink`'s pattern takes once encoded) when a pane's Chat opens and on that
  event, gets `{text, id}` of the current target's reply or 204, puts it after the composer's draft
  (nothing replaced, never sent) and confirms with `POST {id}`: only then, and only that reply (a random
  64-bit id; an older id leaves a newer reply), is it dropped. The log names the outcome only, never the
  reply, the token or the cursor. Scope: as for the buttons, a process of the same user that calls
  Windows' toast activator with a token read from Action Center can send any text to that session within
  30 minutes, which it could already do with the app's cookie file.
- **Desktop icon badge** (`desktop/internal/core/badge.go`, `launcher_entry.go`, `desktop/badge.go`,
  `pwa/src/utils/app-badge.ts`): `POST /desktop/badge` (token and Origin checks as above, 1 KB limit,
  `no-store`) takes only `{"count": n}` with n a JSON number written as a whole number from 0 to 9999 (no
  string, fraction, exponent or `null`; else 400 and nothing changes); other fields are ignored. Go shows
  only that number, never text from the page: `BadgeLabel` makes the dock's or the overlay's label (`99+`
  past 99), the Linux LauncherEntry signal carries the count as an int64 and a boolean, for the fixed app
  URI `application://termote-desktop.desktop` on the session bus. 0 clears the badge. The same count is
  applied once (a failure is retried at the next post); a failure is logged as Go's error only and the page
  still gets 204. Wails' dock service is started by hand on the main thread, never registered, so the page
  cannot call its methods (hiding the dock icon among them). Every window's page posts the same count (the
  server's); the last post wins.
- **Desktop targets and web access** (`desktop/internal/core/targets.go`, `webtoggle.go`,
  `remote_access.go`, `transport.go`, `desktop/web_restore.go`): the app runs only the target's `termote` (found on PATH or where the installer or
  Homebrew puts it), and `brew` to update a Homebrew install (Desktop update), through `Target.Tool` (and
  the installer it carries, through `Target.Installer`: Desktop install): the
  name must be `termote` or `brew`, bare or a clean absolute path ending in one, else nothing runs; inside
  WSL through `wsl.exe -d <distro> --exec /bin/sh -lc <script> <name> <args>`, the name and the
  arguments passed as `$0` and `$@`, never through the shell's parsing (a test runs the script with `;`,
  `$()` and spaces); the fixed script runs `exec "$0" "$@"`, and only for `termote` not on the login
  shell's PATH it runs `${XDG_DATA_HOME:-$HOME/.local/share}/termote/current/bin/termote` when that is
  executable. On this computer the candidates after PATH are `~/.local/bin`, the installer's
  `current/bin` under `XDG_DATA_HOME` (absolute) or `~/.local/share`, then Homebrew's. Inside WSL `wsl.exe`
  always runs, so the link reads the shell's exit 127 or a last `termote: not found` as not installed
  (`Link.Shell`, set for a WSL target only). The link's command is computed again at each start (`NewLinkFunc`), so after an
  update it runs the install's new current version (on Windows `versions\<v>\bin\termote.exe`). Distro names come from the registry or
  `wsl.exe -l -q` and must match `[A-Za-z0-9._-]{1,64}` without a leading `-`. It runs `desktop-link`,
  `status --json`, `restart --web`/`--web=false`, `pair --json --role=full --name=<name>
  --expires=never` (on 2.38.x the same without `--json`; once more with plain `Desktop` when the CLI refuses the
  computer's name; see Desktop device cookie), `pair --json --role=<view|full> --name=<name>
  --expires=<1d|7d|30d|90d|never>` (Desktop phone access), `update --check --json`,
  `update`, and for a Homebrew install `brew upgrade termote` then `termote restart` (Desktop update),
  `status --json --no-probe` (again without `--no-probe` when a CLI before it refuses the flag while
  parsing), `stop`, `restart`, and `start` or `start --web=false` (Desktop server control) only, without a
  console window. `start` runs only when status names no service, with the PATH read from the user's own
  shell: once a service is registered every change goes through `restart`, so the service keeps the
  environment it was registered with (a login shell or `wsl.exe` lacks the user's PATH); a server without `restart --web` gets a message to update Termote; a refusal of
  the CLI changes nothing and is shown as the CLI wrote it (colour codes and `[WARN]`/`[INFO]` lines
  dropped). Web access off while LAN, Tailscale, Cloudflare or a proxy header is saved runs as a change of
  the start options (`restart --dry-run --json`, then `restart --web=false --lan=false ...`; `start` when
  no service is registered; restored when the server does not come back), only after a native dialog that
  lists each way in with its current addresses, with Cancel the default, and for Cloudflare or a proxy
  header asks to stop the tunnel or proxy that points at the port. What the app remembers
  of these (`remote_access.go`, `remoteAccess` in `settings.json`, per target; no secret) is written only after a
  change it applied succeeded (never after a refusal or a rollback), as the CLI's dry run named it and never as the
  page sent it: what was on when web access went off (LAN, the Tailscale and Cloudflare names, the proxy header),
  replaced at each web access off and dropped once it is on, and apart from it the last name each option ran with.
  Both are checked with the rules of the start options (`StartChange.Validate`) each time they are read: a name that
  fails counts as none, and what was on with such a value counts as nothing. The page reads the last names only
  (`lastNames` of `GET /desktop/start-options`, Desktop start options), and no route takes either from it. Turning
  web access on never opens anything again by itself: from the menu, with something on at web access off, a native
  dialog lists it (never a name whose option was off then) and offers this computer only, as before, and Cancel, the
  default; "as before" is never the default, nor the first button where Wails may fall back to a Yes/No MessageBox
  (whose Yes is the first button). With room for two buttons only (`maxButtons`) a yes or no about opening again, No
  the default, comes before the question about this computer only. As before runs as a change of the start options
  (dry run before the question, then `restart --web=true --lan=true ...`, restored when the server does not come
  back), and never with `--trust-network` (`StartChange.LeaveTrust`, which the page cannot send): the computer may be on
  another network than then, and only the user trusts one. The dialog also names sign-in being off, devices that
  have to pair again, a port that moved and the tunnel or proxy to start again. A refusal (a Termote without
  `--dry-run` too) is shown with this computer only on offer. While it checks and restarts, the app tells its own page (origin checked
  as for the token) one of two fixed phase names with `ExecJS` (`pageProgress`); the page shows a notice
  only for a phase it knows (`pwa/src/utils/desktop-progress.ts`), never text the app sent.
  Open in Browser and Copy &lt;address&gt; (enabled only while status reports a healthy server with the web port
  on) take the addresses from `status --json` `urls` (Copy: `primary`, which an older Termote lacks) through `WebLinks`, which keeps only a plain `http`/`https`
  link with a host, no user info and no control character; the app opens or copies that link as is, never
  with the password or a sign-in token, the clipboard written on the main thread. The addresses belong to
  the current backend: a target change and a failed check clear them, a status read for a replaced backend is
  dropped, and Copy copies the address its label names (both read on the main thread). They are read again when
  the feed says the server's computer has new addresses (kind `addresses`), when its numbers show lost events and when it
  connected again
  (`desktop/web_address.go`): one read at a time, at most 3 tries, only for the current connection, never at an
  interval. A read that fails offers none, and a read never replaces what one begun after it showed. The app also puts that
  address, "" for none, on each window's own page with `ExecJS` (`webAddressScript`, origin checked as for the
  token, the address as a string literal), when the page is ready and each time it changes, numbered so that a script
  Wails runs late never puts an older address back. The page's Copy link
  uses only its origin, and only when it is `http` or `https` (`pwa/src/hooks/use-desktop-web-address.ts`),
  followed by the open machine's id and the link of what is on screen: never the password, a sign-in token, user
  info or a query of the address. Without an address the item is hidden.
  A Termote older than 2.38.0 prints its help on
  stdout before refusing `desktop-link`: the link reads the first stdout line, and `Termote vX.Y.Z -` below
  2.38.0 makes the offline page name it as too old with its version (the process reads to its end and exits
  on its own; after 3 s it is killed and the pipe closed), telling `termote update` (and
  `brew upgrade termote && termote restart`), or below 1.10.0, whose `update` checks no signature, the
  installer; every value in the page is HTML-escaped. The app never opens a listening socket of its own.
- **Desktop server control** (`desktop/internal/core/opgate.go`, `server_control.go`, `server_page.go`,
  `userpath.go`, `desktop/server.go`, `desktop/main.go`, `pwa/src/utils/desktop-server.ts`,
  `pwa/src/components/server-section.tsx`): each target has one operation gate (`OpGate`) shared by the web
  access toggle, the Updater and the update of the app, server actions and start options: one kind holds a target at a
  time (holds of one kind may overlap, each kind keeping its own one-at-a-time rule), a second kind is
  refused with `ErrBusy` (`{"code":"busy"}`, 409) before anything is asked or run. A hold that waits on a
  native dialog ends after 10 min unanswered; after Yes it holds until the action ended. The CLI keeps the
  same rule across processes (`update.lock`, Update check and lock in [release.md](release.md)), and its
  refusal is shown as written. `GET /desktop/server-status` and `POST /desktop/server` need the token and
  the Origin checks of `/api/*`; the POST body is JSON of at most 1 KB naming `action` `start`, `stop` or
  `restart`, any other value 400 `bad_action`: the page names a verb, never an argument, so nothing of the
  page reaches an argv. Stop and restart ask first in a native dialog a page cannot click (every device
  connected loses its terminals); start from Settings runs at once, and does nothing when status already
  reads a server that answers (`ServerStatus.answers`: health `ok`, or `degraded`, only its terminal backend not
  answering; the waits after a start, a change of options and of web access take the same). Start runs `restart` when status names a service, else `start` (keeping the saved
  options when `configured`) or `start --web=false`; restart's "not set up yet" moves on to `start`. Before
  the first start (no service, nothing `configured`) the offline page offers the target's backends (Desktop
  backend choice), and the link the user followed names the one passed as the one argument
  `--mux=<backend>`, checked again against `muxChoices` before the argv is built, and only to a first `start`: a
  saved backend is never changed. When the target's Termote cannot list them, Start runs `start --dry-run --json
  --web=false` with the same PATH `start` gets, and keeps of its `availableMuxes` only those of `muxChoices`. With
  two or more the confirmation becomes a native
  dialog with a button for each backend and Cancel, the dry run's `mux` the default; with one the
  confirmation stays and `start` gets that one. Cancel must always be there: when the backends and Cancel do
  not fit the platform's dialog (`maxButtons`: macOS keeps 4, a Windows without TaskDialog falls back to a
  two-button MessageBox) the confirmation stays and `start` gets the dry run's `mux`. (A TaskDialog call that
  fails at run time also falls back to Yes/No inside Wails: Yes is the first backend, No is Cancel.) A dry run
  that fails, prints no list or lists none leaves `start` as before, without `--mux`. Before
  `start` the app reads the user's PATH once: the login shell (`$SHELL`; on macOS without it `dscl . -read
  /Users/<user> UserShell`, the name holding no `/`; in WSL `getent passwd`) only when it is a clean absolute
  path named `sh`, `bash`, `zsh`, `fish`, `dash` or `ksh`, run as `-ilc` with a fixed command that prints
  `printenv PATH` between two marks, else `/bin/sh -lc`; 10 s each, its output kept to 1 MB, the line taken
  only bounded (16 KB), without a control character and with an absolute dir. `start` then runs with that
  PATH and without any `TERMOTE_*` (this computer), or inside WSL through `wsl.exe -d <distro> --exec
  /bin/sh -lc <script> termote <PATH> start ...`, whose fixed script finds termote as above (`command -v`,
  else the install's `current/bin` for `termote` only, else exit 127), sets PATH from `$1` and runs it,
  the PATH an argument, never parsed as code. Without the user's own PATH the page says
  the terminals may miss tools and how to start by hand. Nothing started, stopped or restarted is ever
  killed: the CLI bounds its own waits, the page leaving does not cancel it. The answer is the CLI's first
  line (300 runes), `server_failed` (502). `GET /desktop/server?start=1&key=<k>` (no token: the offline
  page's Start, a link) is taken only on GET while the offline page tells the target is not running (not
  `Missing`, not `Old`, not reached), with a one-time key of the page Go served last (Desktop backend choice), at
  most once per 2 s; it only
  asks the app, which asks in the native dialog and starts after Yes, then the window goes to
  `/desktop/server`, after No back to `/desktop/offline` (both through `writeGoTo`). `GET /desktop/server`
  is the progress page of the target's last action under `pagePolicy`, the target's label and the CLI's
  output HTML-escaped; after a start that failed it offers the offline page's button and links again, once what is there was
  read anew. Each target runs one status read at a time, its answer kept 2 s. The action is bound
  to the target it started on: once the user picked another target, the refresh and navigation after it
  are skipped. The Settings section exists only in the desktop build (`isDesktop()`).
  A target change uses up the offline page's keys (`ForgetPageKeys`) and sets the offline page's
  state back to the new target, not reached, so no button or text of the old target's offline page acts on or shows
  for the new one.
- **Desktop start options** (`desktop/internal/core/start_options.go`, `start_options_confirm.go`,
  `start_options_page.go`, `cli_contract.txt`, `autopair.go` `PairAgain`, `desktop/server.go`,
  `pwa/src/utils/desktop-start-options.ts`, `pwa/src/components/start-options-section.tsx`): Settings reads
  and changes the target's start options by running its own CLI as the same OS user. `GET
  /desktop/start-options`, `POST /desktop/start-options/preview` and `POST /desktop/start-options` need the
  token and the Origin checks of `/api/*`; a POST body is one JSON object of at most 8 KB with only
  `StartChange`'s fields (unknown fields, a second value, a wrong type: 400). The page sends typed values,
  never an argv: Go checks each one (port 1-65535; the backend among those the target's OS runs, no zellij on
  Windows; host names by a strict pattern with an optional port, at most 253 bytes; a header name; the
  username and the local user names by the CLI's own patterns; folders absolute on the target's OS, at most
  4 KB, without a control character; at most 64 entries a list; a typed password of at least 8 characters, at
  most 256 bytes, valid UTF-8 without a control character, the refusal never naming it) and builds each flag as one argument
  `--flag=value`, or `--no-x` to clear, so no value becomes another flag; the lists become `--allow-x` and
  `--remove-x` against what was read. Read runs `restart --dry-run --json` (without a service `start
  --dry-run --json`), Preview the same dry run with the flags; both and Apply run with the user's PATH read
  as for server control (kept 5 min). The dry run's JSON never holds a password. Apply holds the target in
  the operation gate as its own kind (`options`), runs the dry run again, then asks in a native dialog a page
  cannot click, naming what the change lets in: sign-in off, the web port opened while sign-in is off, the LAN, Tailscale, Cloudflare, an added host,
  an added local user, herdr or hc without auth, a proxy client header and devices that must pair again are
  marked ⚠, and with any of them Cancel is the default button; an added folder, a backend change, a port
  change and the restart are said plainly. The read also
  gives the page `lastNames`, the names Tailscale, Cloudflare and the proxy header ran with last, checked as above and
  behind the same token and Origin checks; a body that sends them is refused as any unknown field. The page shows
  them beside switches that are off, and sends a name only while its switch is on, so the dialog and the command are
  about exactly what the switches say. After Yes it runs `restart <flags>` when a service is registered
  (never registering it again, so the service keeps its PATH), else `start <flags>` with the user's PATH
  (either writes the `audit: start_options` line of Config persistence in `access.md`),
  and waits up to 45 s for a healthy server on the new port and web mode. A refusal before anything changed
  (the options read again equal the ones before and the server answers) is the CLI's last `[ERROR]` line
  (else its last stderr line), without control characters, at most 200 runes, `cli_refused` (502); a
  failure after that, or a server that does not come back, runs `restart` with every option read before and
  the reverse of the lists' changes, never `--fresh` nor the typed password, and the error says so (with the rollback's own line
  when it failed too, and `termote logs server`). Nothing it runs is killed, and the page leaving does not
  cancel it. When the dry run said `devicesWillSignOut`, the app pairs itself again once it ended, as a
  press of "Pair automatically" (the per-launch limits of Desktop device cookie hold; `auto_limit` is shown),
  only while the same target is still chosen. A password the user typed (`password`, which implies a new one)
  becomes `--fresh --password-stdin`: only Apply's command gets it, as the first line of its standard input
  (`RunCommandInput`); it is never in an argv, a dry run, the preview's JSON (`StartPreview.Password` is
  `json:"-"`), the dialog's text or a log, and the page keeps it out of its draft and forgets it once the switch
  goes off or the options are read again. A Termote without `--password-stdin` answers 426 `old`. A Termote without `--dry-run` answers 426 `old`: the page
  offers Settings > About. `desktop/internal/core/cli_contract.txt` lists every command and flag the app
  runs; `server/cli_desktop_contract_test.go` checks each against `termote help` and the command's parser,
  `TestCLIContract` in the app that it builds no other. The backend list of Settings is the dry run's
  `availableMuxes` plus the backend in use, in `muxChoices`' order (every backend of the target's OS when the
  CLI prints no list): it only narrows what the page offers, Go's check of the value is unchanged and the
  CLI refuses a backend it cannot run. The Settings section exists only in the desktop build
  (`isDesktop()`).
- **Desktop phone access** (`desktop/internal/core/phone.go`, `phone_page.go`, `autopair.go` `pairArgsFor`
  `parsePairJSONRole`, `desktop/server.go`, `pwa/src/utils/desktop-phone.ts`, `pwa/src/components/phone-section.tsx`):
  Settings > Devices & sign-in > Pair a device lists where a phone reaches the target, Tailscale first, and makes a
  pairing code for one of those addresses. `GET /desktop/phone/addresses` and `POST /desktop/phone/pair` need the token and the Origin
  checks of `/api/*`, answer `no-store`, and a POST body is one JSON object of at most 1 KB with only
  `address`, `role`, `name` and `expires` (unknown fields, a second value: 400). The addresses come only from
  the target's own `status --json --no-probe` `urls`: a LAN entry must be `http://<IPv4>:<port>`, Tailscale and
  Cloudflare `https://<host>`, nothing after the port, no user info; loopback, unspecified and link-local
  addresses and `localhost` are dropped. A LAN address held here by an interface whose name marks it virtual
  (Docker, bridges, VMs' host-only networks, VPN tunnels, `vEthernet`) is left out and counted; one in
  100.64.0.0/10 is labelled a Tailscale address. A WSL target counts as NAT unless `[wsl2] networkingMode` in
  the user's `.wslconfig` is `mirrored`, and then every LAN address is left out (the page tells how to turn
  mirrored mode on; the app never edits `.wslconfig`). The page sends an index into that list, never a URL:
  Go reads the list again, refuses an index outside it (400) before any dialog or command, and builds the
  link `<address>/pair?code=<code>` and its QR code (`rsc.io/qr`, a PNG data URL) itself. `role` is `view` or
  `full`, `expires` one of `1d`, `7d`, `30d`, `90d`, `never`, `name` 1-64 bytes of valid UTF-8 without
  control characters or spaces around it (empty: `Phone`); each is one argument `--flag=value`. Before the
  dialog the app's own session must be a full device or the password: `GET /api/mux/devices` through its
  cookie must answer 200 (403 `not_full`, 401 `signed_out`, 501 `signin_off`), and sign-in must be on
  (`status`'s `auth`). Then a native dialog a page cannot click names the device (quoted, `%q`: the page
  chose the name, which must not read as the dialog's own words), its access, how long it stays signed in and
  the address; a full device's code adds a ⚠ line and makes Cancel the default. Only one
  dialog of this feature is open per target at a time (else 409 `busy`), and at most 5 codes per 10 minutes
  per target are made, counted after Yes and apart from automatic pairing's limits (past them 429 `limit`,
  no dialog). The code is redeemed only when the answer parses, the code matches
  `^[0-9A-Z]{5}-[0-9A-Z]{5}$`, `role` is the one asked and `target` is `native` (else `container`, no code).
  The code, its link and QR go only to the page that asked; they are never logged, never in an argv, never
  written. The bare address's QR code carries no secret. The page's "Turn on access from your network"
  goes through Desktop start options (`lan` and `web` true) with its own dialog. The Settings group exists
  only in the desktop build (`isDesktop()`); the pair sheet links to it in place of the link it hides there.
- **Desktop machines, logs and skills** (`desktop/internal/core/machines.go`, `logs.go`, `skills.go`,
  `tools_page.go`, `desktop/tools.go`, `pwa/src/utils/desktop-tools.ts`, `pwa/src/components/machines-section.tsx`,
  `logs-section.tsx`, `skills-section.tsx`): Settings > Machines, Skills and the logs in Termote on this computer run the target's own CLI, argv
  only, each value one argument `--flag=value` after the subcommand's fixed words. Every route needs the token and
  the Origin checks of `/api/*`, answers `no-store`, and a POST body is one JSON object of at most 4 KB with only
  that route's fields (`alias`, `label`, `id`, `enabled`, `cancel`, `agent`, `action`; unknown fields, a second value: 400).
  Each change holds the target in the operation gate (another change: 409 `busy`) and asks in a native dialog a
  page cannot click. The page sends an alias, a label, a machine id or an agent, never a command, a flag or a host
  key. _Add_: the alias must match the CLI's `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` (never a leading `-`) before
  the first dialog, which asks to connect before anything reaches the network; then `machine add <alias>
  --scan-host-key --json`, every fingerprint checked against `SHA256:` and 43 base64 characters, and a second
  dialog shows them (Cancel the default unless the user's known_hosts already hold the key). Only after its yes
  does Go keep the alias and fingerprints itself, per target, at most 30 minutes; check and add read them from
  there (`--host-key=` each), so a page can neither name another key nor skip the dialogs. The check
  (`--dry-run --json`) and the add re-run the questions; only `allow-key` (no value), `allow-install` (`latest`
  or a version) and `allow-update` (a version) are taken (else the check fails), each asked in its own dialog
  whose words are the CLI's (one paragraph, control characters dropped, bounded), and only a yes adds its flag;
  `--yes`, `--no-check`, `--print-key` and `--remote-exe` are never sent. A machine that takes only a password
  is never sent a password: the app shows the user's own public key (`machine user-key --json`) with the steps
  to add it themselves, and makes one (`--create`, no passphrase) only after a dialog that says so (Cancel the
  default). _Suggestions_: `GET /desktop/machines/hosts` runs `machine ssh-hosts --json` (the target's own
  `~/.ssh/config` Host names, never a HostName, User or other line; a Termote without it answers none), keeps
  only names the alias rule takes, each once, at most 200, from an answer of at most 64 KB; the page shows
  them in the add form only, and a pick fills the alias field: it connects nothing, the dialogs above still ask.
  The browser and paired phones never get them (desktop build only, the token). _Remove_: the id must be one `machine status --json` lists; a dialog picks `--yes` (its key leaves
  the machine) or `--keep-remote-key`, Cancel the default. _Disable_ and _Enable_ (`POST /desktop/machines/enabled {id, enabled}`):
  the id must match the machine id rule, then `machine disable|enable <id>`, without a dialog: it adds no machine, key or
  host key, and enabling only reaches one the user added through the dialogs above or the CLI. The list shows ids, labels and status, never an
  alias. _Logs_: `GET /desktop/logs?which=server|all&lines=50..2000` runs `logs <which> --lines=N
  --max-bytes=262144` (each log read from its end), keeps the last 2 MiB of the answer, drops a cut first line,
  ANSI sequences and invalid UTF-8; nothing of it is logged or written, only what the user saves through
  Desktop save. The page reads again every 3 s only while following and visible, one read at a time, slowing
  to 15 s while nothing changed. `POST /desktop/logs/clean` asks first, then `logs clean --json`, which empties
  each log (truncate, never remove: the server keeps appending to its open file); any file it names as not
  emptied fails it. _Skills_: `agent` is `claude` or `codex` and `action` `install` or `uninstall` (else 400),
  then `skills <action> --agent=<agent>` and the status again; no dialog, since the skill goes only into a
  directory Termote writes and marks as its own, and uninstall removes nothing else. A Termote without these
  flags answers 426 `old`. The three groups exist only in the desktop build (`isDesktop()`); after an add or a
  removal the sidebar's list (`use-machines.ts`) is read again at once. `which=server|all` is always the target
  server's logs; the app's own log has its own routes (Desktop app log).
- **Desktop app log** (`desktop/internal/core/app_log*.go`, `desktop/main.go` `startLog`, the Wails `Logger`,
  `pwa/src/utils/desktop-app-log.ts`, `pwa/src/components/desktop-app-log.tsx`): every line the app logs goes to
  `<config>/logs/desktop.log` (the folder 0700, the files 0600; on Windows the ACL of the user's
  `%LOCALAPPDATA%`), rotated to `desktop.log.1` past 1 MB, a crash's trace to `crash.txt` there
  (`debug.SetCrashOutput`; the runtime's own trace, not scrubbed, and never served to the page, which only learns
  that it holds one). The files stay on the machine and are never sent anywhere: the user saves them through
  Desktop save or opens the folder. Only the primary holds the file and rotates it (the role set after
  `claimPrimary`, dropped before an update's handoff lets go of the running lock), by the file's own size, other
  copies' lines included, and renames only the file it holds (a name that holds another file is opened again,
  `TestAppLogRotateOnlyTheHeldFile`); any other copy opens, checks the name still holds the file it opened (else opens it
  again), appends one line and closes (`TestAppLogRecheck`, `TestNames`). Only the primary keeps a `crash.txt`
  past 1 MB as `crash.txt.1`, once it is (`CrashLog`, `TestCrashLog`), and every 30 s it points the log and the
  crash output at their names again when the user removed a file or the folder. On Windows every handle is opened with `FILE_SHARE_DELETE`, so another handle never
  blocks a rename, and a rename that fails anyway keeps the lines (emptied with a line saying so past 2 MB),
  never drops them (`TestAppLogRotatesWithAnotherHandleOpen`, `TestAppLogRenameFailsKeepsLines`). No line holds a
  password, a token, a cookie, clipboard text, a URL or its query, a path under a home folder, a window title, a
  target's label or a CLI's stderr (the one exception: a failed macOS update names what `ditto` or `codesign` said
  of the downloaded package): the app's own lines are written without them (an error naming a path, a URL, a
  host or address, a certificate or a program as its operation and kind, `ErrKind`, `TestErrKind`; what an HTTP
  client's error quotes of another host's answer, such as a malformed status line, becomes fixed words,
  `RemoteErrKind`, `TestRemoteErrKindMalformedAnswer`), and every
  line, Wails' too, passes `ScrubLogLine`, which replaces a URL (also `mailto:`) and any path under the user's
  home, `/home/`, `/Users/`, `C:\Users\` or `\\wsl$\`, a folder named with a space included
  (`TestScrubLogLine`, `TestScrubLogLineOwnHome`, `TestLogOutputScrubsAndIgnoresStderr`). Wails' own logger (`NewWailsLogger`) passes Warn and Error, and at
  Debug and Info only messages starting with `tray` (the fork's tray and menu lines), never a runtime call, a
  request or an asset line; every record's `url`, `uri`, `args`, `arg`, `message`, `details`, `path`, `file`,
  `payload`, `filename`, `label` and `title` become `<dropped>`, groups and `With` attributes too (`TestWailsLoggerFilter`, with a
  marker in clipboard text, a request query, a launch argument and a file name). The fork's tray lines (Windows) say at
  Warn why a tray menu did not open (one still showing for a second or more, `TrackPopupMenuEx`'s last error, no
  position) and trace the right click at Debug (the event's number, where the menu is placed,
  `SetForegroundWindow`'s result, how long it tracked, whether a command came back): fixed messages, numbers and
  booleans under the keys `error`, `event`, `source`, `ok`, `ms`, `known` and `dropped`, never a coordinate, a
  label or a menu's text; only the tray's menu writes them, through one queue of 256 lines and one goroutine, so
  the UI thread never writes the file (`TestWailsTrayLinesReachTheLog` reads every call from the linked Wails,
  refuses another key, and runs each line through this filter). `GET /desktop/app-log` and
  `POST /desktop/app-log/open` take the token, an Origin and `Sec-Fetch-Site` as every `/desktop/*` route,
  answer `no-store` and need no target (`TestAppLogPageReads`). `GET` answers the end of `desktop.log.1` then
  `desktop.log` (at most 512 KB, a cut first line dropped; read again, three times at most, when the log was rotated
  or made meanwhile, `TestReadAppLogRotatedWhileRead`), which crash file holds a trace (`crash.txt` or `crash.txt.1`), and the folder's
  path (its real name: a Store copy's redirected folder, `realFolder`, `TestRealFolder`); neither route logs a read, so following the log does not feed it. `POST` takes an empty JSON object only
  (a field such as a path: 400), opens exactly `<config>/logs` with Explorer from the Windows directory, `open`
  or `gio`/`xdg-open` from `/usr/bin` and `/bin` (argv, no shell), at most once per 2 s (429 `too_fast`); the
  OS's error is logged only (`TestAppLogPageOpensFolder`). The menu's "Open Logs Folder" runs the same function.
  `GET`/`HEAD /desktop/app-log/view`, which the offline page links to, is the same read as a page Go writes,
  for when no Termote answers and the PWA is not loaded: no token (a page without script has none), refused to
  another Origin or a cross-site `Sec-Fetch-Site`, any other method 405, `pagePolicy` (no script, no frame),
  `no-store`, every value HTML-escaped; it takes nothing and changes nothing, and opening the folder stays the
  menu's (`TestAppLogViewPage`). `POST /desktop/app-log/dump` writes a goroutine dump into the same folder
  (Desktop goroutine dump and watchdog).
  Each connection logs one `startup:` line per step (`waiting`, `wsl`, `link`, `health`, `done`, `failed`): the step's
  name, the milliseconds since it began, the clock time, whether the target is WSL, a failure's kind (`missing`,
  `old`, `not_running`, `timeout`, `other`), and the checked version and backend. It never holds the target's label,
  the distro, a link's stderr or message, or an argv (`TestCheckLogsNoLabelOrStderr`).
- **Desktop debug mode** (`desktop/internal/core/debug.go`, `desktop/debug.go`, the Desktop app settings'
  `debug`): debug mode lowers Wails' level to Debug (still only messages starting with `tray`, through the
  Desktop app log's filter and its dropped attributes: the fork's tray lines) and writes the app's own trace of the tray's left click, a menu rebuild's wait, and a window shown,
  hidden, focused, minimised or closing (a hook set before the one that may cancel the close, `TestWindowClosingTracedBeforeCancel`): a window's id and kind (`main` or `other`, fixed when it is created), a duration, never a title,
  a URL, a path or text, and every line still passes `ScrubLogLine` (`TestDebugTraceKeepsNoPayload`, with a
  marker in a window title, clipboard text and a request query). The trace is handed to a goroutine through a
  queue of 256 lines that never waits (a full queue drops the line and the next line written says how many),
  so a trace point on the main thread does no file I/O (`TestDebugTrace`); the menu's wait is measured on the
  caller once `InvokeSync` returned. The tray keeps Wails' own right-click handler (`TestTrayKeepsDefaultRightClick`).
  It is on while the setting is, which turns itself off 24 h after it was turned on (`debugSince`, Go's own: the
  page cannot set it, 400 `bad_settings`; one more than a minute ahead of the clock counts as expired; checked at
  start, by a timer when it ends and at least every hour, and the running app turns debug mode off then even when
  the file cannot be written: the store then reads that setting as off for the run, the clock set back
  included, and saves it off at the next hourly check; read and applied under one lock, at the clock's time when a
  check's is behind, and expiry turns off only the setting it checked; `TestSettingsDebugExpires`,
  `TestSettingsDebugRetiredUnsaved`, `TestAppSettingsDebug`, `TestDebugExpiresWhileRunningUnwritable`,
  `TestDebugCheckWithAStaleTime`, `TestDebugWait`), or for one run with
  `TERMOTE_DESKTOP_DEBUG=1` (removed from the environment once read, so no child inherits it) or `--debug`,
  taken only when no argument is a `termote://` link, beside which a link is no link either (`TestDebugLaunch`).
  The log's first line says how it is on (`debug=off|setting|env|flag`), and the settings' `debugRun` (`env`,
  `flag` or left out) lets the page say the switch does not turn the run's own way off.
- **Desktop goroutine dump and watchdog** (`desktop/internal/core/dump*.go`, `watchdog.go`, `primary.go`
  `SendDump`, `app_log_page.go`, `desktop/dump.go`, `desktop/console_windows.go`, `desktop/main.go`): a dump is
  every goroutine's stack (`runtime/pprof`'s goroutine profile at debug 2: function names, `file:line`, argument
  words, never heap content) under a header of the time, the app's version, the OS and arch, the reason (`cli`,
  `settings` or `watchdog`) and, on Windows, the process's GDI and USER object counts (`GetGuiResources` on
  itself; counts only). It is written by the app into its own logs folder, never anywhere else and never sent:
  `goroutines-<YYYYMMDD-HHMMSS.mmm>.txt`, a name the app makes from its clock alone, opened `O_EXCL` with 0600 (a
  name taken gets `-<n>`, at most 100 tried; never over another file, `TestDumpNameClash`), a dump that failed
  removed; only the 5 newest dumps are kept, the one just written always, ordered by their names, and only
  regular files named exactly as the app names them are ever removed (`TestDumpKeepsNewest`,
  `TestDumpPruneByName`). One dump at a time (`busy`), and the user's (`cli`, `settings`) at most one per 10 s
  written (`too_fast`; a dump that failed does not count; `TestDumpBusyAndRate`, `TestDumpFails`). Three ways ask for one, none of which takes a name, a path or a format:
  `termote-desktop --dump` (taken only when no argument is a `termote://` link, and read before anything else;
  it starts no app and takes no lock) sends the fixed line `termote-desktop/1 dump` over the instance channel
  (Desktop single instance) and prints the path made of the logs folder and the base name the running copy
  answered, which it takes only in the form the app makes (`validDumpName`, `TestValidDumpName`); without a
  console of its own (a `windowsgui` build) it writes to the redirected stdout and stderr, or attaches to the
  console of the terminal it was run from, never a message box; it logs one line in `desktop.log` and ends 0
  once written, else 1 (`TestDumpCommand`, `TestRunDumpNoCopy`). `POST /desktop/app-log/dump` takes the token, an
  Origin and `Sec-Fetch-Site` as every `/desktop/*` route, an empty JSON object only (a field: 400), needs no
  target and answers `{file}` (409 `busy`, 429 `too_fast`, 500 `dump_failed`, the error logged only;
  `TestAppLogPageDump`); the page takes a file name only in the dump's form. The watchdog posts a probe to the
  main thread every 2 s (at most one waiting); one that has not run 10 s after it was posted logs one line and
  writes one dump for that stall (one line instead when another dump is being written), and one line once it
  ran (`TestWatchdogStallAndRecovery`, `TestMainStalledBusy`); a gap between two
  ticks past three periods (the computer slept) starts the wait again (`TestWatchdogSleepIsNoStall`). It runs
  only in the primary, from `ApplicationStarted` (the target's picker included), and stops on every quit
  (`ShouldQuit`, `quit`, `afterShutdown`) and when Windows ends the session; a stall while the app or the session
  ends writes nothing (`TestMainStalled`, `TestWatchdogStartStop`, `TestWatchdogStopsOnShouldQuitAndShutdown`). Its log lines run off the main thread.
- **Desktop backend choice** (`desktop/internal/core/backends.go`, `install.go`, `install_page.go`, `desktop/install.go`,
  `desktop/main.go` `check`): the offline page tells which terminal backends the target has, and has one main button
  and links for the others. When the link fails because no server runs there or Termote was never started there
  (the two texts of `desktop-link` in `cli_messages.txt`, which a test on each side ties to the app and the CLI), and status
  names no service and nothing `configured`, the app runs `backend list --json` with the PATH `start` gets, at most 20 s in all, its
  output at most 1 MB; only ids of `muxChoices` are kept, each once, and every text of it is cut to 200
  characters, one line, and HTML-escaped. An older Termote, an error or a timeout gives the Start of before. Each
  button and link carries a 128-bit key of its own, made for the page Go served last, and Go keeps what it
  stands for (`OfflineChoice`): the page sends back the key alone, so nothing of a page names a backend or reaches an
  argv. Keys are compared in constant time, one press uses up all of the page's, a key works only on its own
  route (start, or install), and any other page or a target change clears them. The link only asks the app, which
  asks in a native dialog a page cannot click; Cancel is the default. A backend is installed by the target's own
  Termote, `backend install <id> --yes` (Backend install in [mux.md](mux.md)), the id checked against
  `muxChoices`, only when the CLI said it can, and only the one the dialog named: with **Install Termote** that is
  `DefaultBackend` (herdr-core; Herdr on Windows on ARM, by the machine's own processor) or the link's, and only when it is
  not there; when that one cannot be installed the install fails and the page offers the others, it never takes
  another by itself; when the backends cannot be read, a first start gets the chosen one, or fails. The dialog says that herdr-core is an early version, that its files are not signed (Linux,
  Windows), and that it turns on systemd linger (Linux, WSL). No route of the server installs a backend, and the
  app's are links of its own page: a browser or a phone cannot. The run holds the operation gate (kind `install`), its environment
  is the app's without `TERMOTE_*`, `GH_TOKEN` and `GITHUB_TOKEN`, its output goes through a file, and
  the app never kills it: the CLI ends an installer that hangs (Backend install), which the page shows as a failed
  download.
  A failure shows what the installer said, a retry and the same choices, read again first; the app never
  retries on its own (`TestOfflineChoiceKeys`, `TestInstallWithBackend`, `TestInstallBackendFromPage`).
- **Desktop backend switch** (`desktop/internal/core/backend_switch.go`, `desktop/server.go#desktop.switchBackend`;
  `GET`/`POST /desktop/backend`): the app moves its target to another backend, and back, with the target's own
  `termote backend switch` (Backend switch in [mux.md](mux.md)). Both routes need the page's token and the app's own
  origin, as every `/desktop/` route of the page. The offer is `switch` of `backend list --json`; a Termote without it
  offers nothing, so an older one gets no button. The page sends a backend's id alone, at most 1 KB: it has to be one of
  `muxChoices` and, read again, one the CLI offers now, before it reaches an argv. The app then runs the CLI's
  `--dry-run --json` and asks in a native dialog a page cannot click, Cancel the default, which says what is made, what is
  skipped, what runs on unseen, what is installed first and that every connected device drops for a moment; names and
  folders in it lose control characters and are cut. Only after the yes does `--yes` run. When agents can go along the dialog has
  a button of its own for that, never the default (a second question where the platform shows two buttons), and only it adds
  `--agents`; the page cannot ask for it. What the page shows of an agent after the move is its name, its workspace, a state
  and a reason the app knows (`cli_messages.txt`, a test on each side) and the command to resume it, shown, never run
  (`TestSwitchBackendAgents`, `TestSwitchAgents`). The operation gate
  (kind `backend`) holds the target from before the preview until the end; the environment is the app's without
  `TERMOTE_*`, `GH_TOKEN` and `GITHUB_TOKEN`; the app never ends a switch that runs. A start that failed and a move cut
  short are told by exit 7 and 8 (`cli_messages.txt`, a test on each side), with the JSON's `cause` as the only reason the
  page shows, one line and cut; and the CLI, not the app, puts the old backend
  back. A browser, a phone and a machine's view have no such route: they show the command to copy, written by the page
  itself, never taken from a server's answer (`TestProxyBackend`, `TestSwitchBackend`).
- **Desktop install** (`desktop/internal/core/install.go`, `install_page.go`, `installer/`,
  `desktop/install.go`, `desktop/main.go`): the app installs Termote on a target whose offline state is
  `Missing` by running the release installer it carries, never one fetched: `installer/install.sh` and
  `install.ps1` are embedded copies of `scripts/`, which `TestCopiesMatchScripts` keeps equal byte for byte
  (CI runs the desktop tests when either script changes). The script is written to a new file of the
  user's temporary dir (`os.CreateTemp`, mode 0600) and removed once the run ended; it runs as `/bin/sh -s`
  with that file on stdin (Linux, macOS), `wsl.exe -d <distro> --exec /bin/sh -s` likewise, or on Windows
  `powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File <file>` (whose `throw` ends the
  run with exit 1: a Windows test runs the copy so against a local server with a wrong sha256 and checks it
  stops, with no `current.txt` and no version written). Its environment is the app's without any `TERMOTE_*`
  (no pinned version, no skipped signature check) and without `GH_TOKEN` or `GITHUB_TOKEN`, names compared
  without case, so it lists the releases itself and takes the newest stable one, checking its sha256 and
  signature as the script always does; a machine where the signature cannot be checked is refused as the
  script says, with no way around it from the app. No value of a page reaches the argv or the environment.
  Nothing installed is ever killed; its output goes through a temporary file (not a pipe), so quitting the
  app does not stop it. `GET /desktop/install?start=1&key=<k>` (no token: the offline page's Install, a
  link) is taken only on GET while the offline page tells Termote is not installed (`Missing`, not reached,
  a target named), or not running when the key stands for a backend alone, with a one-time key of the page Go
  served last (Desktop backend choice), at most once per 2 s; it
  only asks the app, which holds the target in the operation gate (kind `install`, 10 min while the dialog
  waits) and asks in a native dialog a page cannot click, naming the script, what it downloads and where
  it installs, and the backend that comes with it; after Yes the window goes to `/desktop/install`, after No back to `/desktop/offline`. One
  install per target is asked or runs at a time. After the installer ended well the app reads the new install's
  backends, installs the one the dialog named when the target has none (Desktop backend choice), and starts Termote
  as the offline page's Start does (Desktop server control: `start --web=false` with the user's PATH when no service
  exists), all under the same hold. The Yes to the install covers the start: only when the installed release cannot
  list its backends, and the target runs two or more, it asks which, and Cancel there starts nothing. `GET /desktop/install` is the progress page under `pagePolicy`: the
  target's label and the installer's output HTML-escaped, the output kept as the update's (200 lines of
  500 runes, escapes and control characters removed). A failure shows what the installer or the start
  said, with a retry and the offline page's choices; the app never retries on its own.
  As in Desktop server control, a target change uses up the page's keys, and so does the startup page when
  it is served.
- **Desktop update** (`desktop/internal/core/release.go`, `updater.go`, `update_page.go`,
  `version_watch.go`, `opgate.go`, `desktop/main.go`, `pwa/src/hooks/use-update-check.ts`,
  `pwa/src/utils/desktop-update.ts`): which release is newest the app never asks GitHub (its own update
  downloads from fixed release addresses only, see Desktop self-update): `GET /desktop/update-check` (token) runs
  the target's `termote update --check --json` (60 s; stdout kept to 1 MB while read, refused over 16 KB), at most once an hour per
  target (10 min after a failure; `?force=1` at most every 30 s), one at a time; it keeps only versions
  matching `X.Y.Z[-pre]`, a known install kind, and a command equal to `termote update` or
  `brew upgrade termote && termote restart` (any other is dropped). A 2.38.x CLI's `flag provided but not
  defined: -check` answers `tooOld`. The answer adds the app's own part (`app`: its version, whether it can
  update itself and why not), computed at each answer and never kept with the target's. In the desktop app
  the server's update always runs through the app's own Updater, in the background, never as the PWA's task in
  a tab (the browser keeps the task): from the
  old-termote page (`GET /desktop/update?start=1`, a link with no token, taken only on GET while the
  target's offline state is `Old` from 1.10.0 on, whose `update` checks signatures, else back to the
  old-termote page `/desktop/offline` while `Old`, `/` otherwise), and from Settings by
  `POST /desktop/update` (token). The body is optional JSON of at most 1 KB (400 otherwise) and nothing in it
  is read; where the app can update itself the same request asks in the dialog of Desktop self-update
  instead, and the answer adds `choice` and `serverStep` (`updater`: the app runs `termote update`, `none`:
  only the app updates). While the app's new version downloads or waits ready (Desktop self-update), `POST`
  updates the server alone through the same dialog when the target's check says it is behind and its install
  updates itself (the stage is kept), and otherwise starts nothing and answers 409 `update_ready`, showing the
  ready update again. The PWA's bar reads
  `GET /desktop/update-status` (token, same origin, `no-store`): the state, the app's version, the bytes of its
  download or of the server's, a message (plain text, escaped by React) and whether `/desktop/update` has more to show;
  a ready update the user hid reads as idle. `POST /desktop/update-restart` and `POST /desktop/update-cancel`
  (token, same origin, an empty or `{}` body of at most 1 KB, else 400) answer 204, or 409 with a code
  (`update_not_ready`, `update_failed` when the restart did not go on, its reason in the status, `update_running`). Cancel never stops the server's part (the Updater never kills
  `termote update`) nor a restart: it cancels the app's download, hides a ready update (it still installs
  on quit, unless it started on its own: Desktop self-update), or clears a run that ended (`SelfUpdater.Clear`, `Updater.Clear`, which drops finished runs
  only). The Updater holds the target in the operation gate (Desktop server control) from its
  `Begin` until its run ended, and the update of the app holds it while it is asked or its server's part runs
  (never while the app alone downloads or waits ready); while web
  access or a server action holds the target, `Begin` refuses (409). Either only
  asks: nothing runs before Yes in a native dialog a page cannot click; a pending dialog counts as a run
  (one per target, compare-and-swap) for 10 min at most (a dialog never shown must not block the target),
  starts are at least 2 s apart. Both answer only once the user did (`Updater.Answered`, bounded by those
  10 min and the request's context): after Yes, `POST` is 202 `{"started":true}` and `start=1` goes on to
  `/desktop/update`, whose own reload (`1;url=/desktop/update`) starts nothing; after Cancel, `POST` is 200
  `{"started":false}` (the PWA stays where it was) and `start=1` goes back to `/desktop/offline`. `start=1`
  and a reached `/desktop/retry` never answer a 3xx, which WebKitGTK does not follow from the
  app's scheme handler: a 200 page under `pagePolicy` whose `0;url=` meta refresh names a fixed path of the
  app (`writeGoTo`), so nothing of the request picks where it goes. The wait changes no state. A run the PWA
  started leaves the windows alone at its end (only the link starts again; the PWA's own health check reloads
  it); only a run the old-termote page started, where no PWA loads, sends the main window back to `/`. It runs the target's
  `termote update`; on its Homebrew refusal a second native dialog, then `brew upgrade termote` and
  `termote restart` by absolute path from the prefix of the Termote it runs (`<prefix>/Cellar/termote/<v>/
  bin/termote` or `<prefix>/opt/termote/bin/termote`, `<prefix>/bin/brew` must exist; inside WSL by name
  through the login shell). It never kills what it runs (killing `update` after it switched `current`
  would skip its rollback): past 10 min the page says it is still running. The run's stdout and stderr are
  a temporary file the app reads as it grows, never a pipe the app holds, so quitting the app does not end
  the run by SIGPIPE; a check in flight when the run ends is not kept. The page shows the run's last
  200 lines, escape sequences and control characters removed, HTML-escaped, only for a run the app started. The
  app asks that run for its download's progress (`update_progress.go`): `TERMOTE_UPDATE_PROGRESS=1` in its
  environment (`termote update` alone: brew's upgrade and `termote restart` get none), never a flag (an older `update` would refuse it), and through `wsl.exe` by naming that one
  variable, and nothing else of the app's, in `WSLENV` after what the user's own names. What the target writes
  is not trusted: a line starting with `::termote-progress::` never shows in the output, whole or partly
  written, and only two whole numbers of at most 10 digits are read from it, the size over 0 and at most 1 GiB,
  the count at most the size; anything else, any other line and the run's end read as no download, and nothing
  but the last pair is kept. Both constants equal the CLI's (a server test compares them). After a successful
  run, and when the event feed connects again and the server reports another version that holds for two reads 5
  s apart (an update that rolls back changes it twice), the app starts its link again under the link's start
  lock. A server whose `apiVersion` differs from the page's makes the desktop page open `/desktop/app-old` (the
  app is older than Termote there; `?termote=older` when the server's is the older API: Termote needs the
  update) instead of reloading the same embedded page. While the app's own update runs or waits ready (`server`,
  `app`, `cancelling`, `ready`, `restarting`), `/desktop/app-old` sends the window to `/desktop/update` instead
  (`writeGoTo`): a release that bumps the API leaves the PWA once the server restarts, and the progress and the
  restart stay reachable, with no app-old ⇄ `/` loop. The app
  adds no runner for the terminal backend: its update is the PWA's `mux-update` task on the target's
  server (Mux backend update in [mux.md](mux.md)), and where no tab can run it (`unsupported_shell`,
  `no_client`, psmux) Settings shows the command, never `POST /desktop/update`.
- **Desktop self-update** (`desktop/internal/core/self_update.go`, `self_download.go`, `release_key.go`,
  `self_swap.go`, `self_swap_<os>.go`, `instance_lock*.go`, `version_compare.go`, `packaged*.go`, `targets.go`,
  `desktop/main.go`,
  `scripts/package-desktop.sh`, `app_settings.go`): the app replaces itself only after the user's click: its
  Restart (below) or its quit, for a version staged on its own or after a native dialog a page cannot click.
  On its own (`BeginAuto`, `AutoStageVersion`, `desktop/main.go:autoStage`) it only stages, never replaces and
  never touches the server: after each update check the page asks for (`/desktop/update-check`, its answer
  waiting only for the download to start, so the page then reads it and shows its bar), only while `autoDownloadUpdates` is on (default), where the app can update itself
  (`installer.Supported`: never a Store copy, the `.deb`/`.rpm` install, a copy run from the DMG or a `dev`
  build), only to a signed release newer than the app (1.10.0 or later) that the target's own check reports,
  the version "App only" would take, and only a stable release while the app runs one (`preRelease`: a
  pre-release the check or the server names is dropped before the choice, and `BeginAuto` refuses one again;
  the dialog still takes it), so a target cannot move a stable app to a pre-release without a click, never the version the user skipped (`skippedUpdate`), never while
  an update is asked or runs (`SelfUpdater.active`) or the target's server is updated (`Updater.Busy`), and
  once per version per launch at most when it fails (its failure only logged, the bar shows nothing). It takes
  no operation gate on the target. ✕ during that download cancels it, removes the stage and keeps its version
  in `skippedUpdate` (written by Go only: never downloaded on its own again, a newer one is, and the dialog
  still takes it); ✕ on its ready copy hides it and marks it dismissed: the quit then discards it instead of
  installing it, and the next launch stages it again (the stage is never kept across launches). Turning the
  setting off cancels such a download (not a ready copy) without skipping its version. The dialogs:
  "Update server and app" (the target's check says a newer release exists, or could not
  tell, and names an install that updates itself: never a `checkout` or an `unknown` one, which `termote update`
  refuses, and never a check of another Termote than the server the app reaches (`ServerInstall`: the CLI the app
  runs reports another version than that server, or no command for a release or Homebrew install, its service
  running another binary), which counts as `unknown`; for those no server update dialog opens at all), "App only" (to the newest release the target's own
  `update --check` reports (the target's own claim, taken only as a signed release newer than the app: `Stage`
  checks the signed listing), or the server's version when newer or the check is unknown, when that is a release
  newer than the app, 1.10.0 or later, whatever version the server runs: the PWA's `apiVersion` check catches a
  server the app no longer speaks to, and the dialog says the server stays on its version), or Cancel, the
  default. Each dialog answers only the update it was shown for (an id): once the request that asked gave up
  (Cancel, its context, 10 min), that update is dropped and a later click of the dialog does nothing. The
  server goes first (the Updater above, never a task in a tab; a Homebrew server updates by `brew` the same
  way); the app then moves to exactly the version the Updater's run found at its end (its run already checks
  the new version holds; not reached, the page offers to read it again, and a version then read twice 5 s
  apart counts: an update that rolls back changes it twice), never back (`compareVersions`, the server's own,
  a test compares the bodies; `Stage` refuses a version at or below the app's); a failed or rolled back server
  update leaves the app as it is. The app's part runs in the background: its download reports its bytes over
  the answer's `Content-Length` (-1 when absent or past the limit), and once the package is downloaded,
  checked and unpacked beside the app (the stage; macOS's `ditto` and `codesign --verify` included), the
  update waits ready and replaces nothing until the user's Restart (the bar's `POST /desktop/update-restart`,
  or the details page's `GET /desktop/update?restart=1&key=<k>`, a link with no token taking only the
  ready update's own key: 32 hex digits Go made when that update became ready, compared in constant time and
  used up by the restart, never valid for another update, so content of the window that loads a link cannot
  restart the app) or the app's quit. Cancel
  during the download cancels it and removes the stage. The staged copy has one owner
  (staged → committing → committed or discarded): a commit, an install on quit and a discard each act only
  while it is staged, and a discard during a commit waits for it and does nothing, so a quit during a restart
  never discards half a swap; a new update of the app is refused while it downloads or waits (`update_ready`),
  but the Updater's server-only update runs beside a stage of the app alone (`StagedOrStaging`; `Busy` is false
  for it): when that server ends on a release newer than the staged version (`ServerSettledBeside`, from the
  Updater's end and the version watch, only while `autoDownloadUpdates` is on), the stage is cancelled or
  discarded without skipping its version and that newer one is staged on its own; an equal or older version
  keeps it. Nothing else drops it but cancel, quit or its commit's failure. A commit another copy of the
  app refuses (`ErrOtherCopies`, before the marker or any rename: nothing swapped) keeps it staged, the update
  lock still held and `running.lock` back to shared: the update waits ready again with the reason, a new restart
  key, and still installs on quit; any other commit failure discards it. While it waits the update
  holds no operation gate on the target: web access and server actions go on. `GET /desktop/app-old?start=app&key=<k>` (no token, a link) takes only a
  one-time key: 32 hex digits Go made for the app-old page it served last (a new one each time, none when the
  page offers no button), compared in constant time and used up, so content of the window that loads a
  link (an image in a message) cannot raise the dialog. Nothing else of the request counts: it goes on only
  when the app reads the target's health itself at that moment and finds a signed release newer than the app
  to go to (the same rule as "App only"), the app is a release build, 2 s passed and no update runs, then asks the same dialog with "App
  only" and Cancel; a 200 `writeGoTo` page, never a 3xx. A development build (version `dev`) never updates
  itself. The version is stamped by `scripts/package-desktop.sh` (`-X main.versionStamp=termote-desktop-version=<v>`,
  which the script checks in each binary it built). The app downloads only
  `https://github.com/lamngockhuong/termote/releases/download/v<V>/` plus `checksums.txt`,
  `checksums.txt.sig` and its own package's fixed name (`termote-desktop-<V>-<os>-<arch>.AppImage` or
  `.zip`); `<V>` must match `X.Y.Z[-pre]` and be 1.10.0 or later. Redirects stay on HTTPS, at most four
  (five requests), no cookie or credential is sent; the listing is capped at 64 KiB, its signature at 1 KiB,
  the package at 200 MiB. The listing's Ed25519 signature is checked with the pinned `releasePublicKey`
  (equal to the server's, a test compares) before anything is read from it, and the package's sha256 is
  computed as it is written (a new file, `O_EXCL`, 0600) and must equal the signed listing's, else the file is
  removed. At the end of the stage (while the app is up, never at the restart or at quit), for "Update server
  and app" only, the app reads the server's version again and stops when it is not that version any more
  ("App only" may go past the server). Every path renamed or removed comes from `os.Executable` and its OS rule, never from the page, the
  server or the marker (the one exception, the update's temporary directory named in the marker, is removed
  only when it sits beside that path and its name starts with `.termote-desktop-update-`): Linux only when the exe is `$APPDIR/usr/bin/termote-desktop`, `$APPDIR` is a FUSE
  mount and `$APPIMAGE` a regular file whose sha256 is the running version's in its signed listing (the
  AppImage keeps its name); Windows only for an exe named `termote-desktop.exe` (WebView2 keeps the app's
  data under that name) in a folder the user can write, and not while Smart App Control is on or
  evaluating (the zip's one exe extracted with no `..`, absolute or backslash path, its size bounded);
  macOS only outside App Translocation, in a writable folder, with the same bundle id and the new bundle's
  version, `codesign --verify` and `ditto` (tried on a Mac with the release's bundles, in `/Applications`
  too; `darwinSwapEnabled` stays as the switch); elsewhere the app only says a newer version exists. A copy run
  from an MSIX package (the Microsoft Store's: `core.Packaged()`, `GetCurrentPackageFullName` read once per
  process, true only when it names a package, false on any error and on other OSes) never updates itself:
  `Supported` refuses it first, whatever its version or exe, `Stage` refuses before any lock, download or
  file, and `AtStart` touches no marker, result or leftover; its update is the Store's, and Settings, the
  app-old page (no releases link, no button) and the server-only dialog say so (Settings links to its Store page when a newer app exists), the dialog also warning that
  the app may not open the server's new version until the Store updates it (the user still chooses; the
  server's update is unchanged). It keeps its own config folder `%LOCALAPPDATA%\termote-desktop-store` and
  its WebView2 data under it (`webview2`, Wails' `WebviewUserDataPath`), so it never opens a zip or setup
  install's `running.lock`, `self-update.lock`, settings or cookies, and pairs again as its own device; an
  unpackaged copy keeps `%LOCALAPPDATA%\termote-desktop` and WebView2's own folder. The running copy is renamed to
  `<it>.old` and the new one, prepared beside it in a `.termote-desktop-update-*` directory, takes its name; a
  failed second rename puts the old one back at once. Every running copy holds `running.lock` shared
  (flock, `LockFileEx` on Windows); an update takes `self-update.lock` exclusively from its stage (once no
  other copy runs, checked once) until it is restarted, installed on quit or discarded (the uninstaller
  refuses meanwhile), and `running.lock` exclusively only from its commit. Only one copy runs per config dir
  (Desktop single instance): a launch while it downloads or waits ready only shows the running copy's
  window and ends, so the commit's refusal while another copy holds `running.lock` stays as a second line
  (close the other windows first, then Restart again; the staged copy is kept). It lets go of `running.lock`,
  `primary.lock` and the instance channel (`ReleaseRunning`) only to start the new copy, which waits up to
  10 s for `primary.lock` (it has the nonce) and otherwise ends, so the old copy gives up on it as on one that
  never came up; the old copy keeps `self-update.lock` until it ends. A launch without the nonce that finds
  `primary.lock` free while another process holds `self-update.lock` (a handover) lets the lock go again and
  waits up to 15 s for the new copy, whose window it then shows, rather than taking its place; the old version
  that `giveUp` starts again waits the same way until the old process ended. Before the first rename it writes
  `update-pending.json` (the paths, both versions, a random 128-bit nonce, a deadline) in the app's config
  dir; the new copy gets the nonce (`TERMOTE_DESKTOP_UPDATE_NONCE`, on macOS `--termote-update-nonce=`) and
  once its main window exists creates `update-<nonce>.result` with `ok`; the old copy, after 180 s or when
  the new one exits, creates it with `abandoned`, renames the new copy to `<it>.failed`, puts itself back and
  starts again, after killing a new copy that still runs (hung), so the two never share the data. On macOS,
  where `open -n` gives no process, that copy is found by the nonce on its command line (`pgrep`/`pkill -f`,
  this user's processes only; the nonce is hex), which also tells the old copy that it ended early. The result
  file is created with `O_EXCL`: whichever side creates it decides, never both. A marker whose path is not
  this copy's is never acted on, and kept (that copy may be handing over) unless its deadline passed and
  its path no longer exists; the new copy removes the nonce's variable once read. A new copy that finds
  `abandoned` ends while the old copy runs (it holds the update lock); alone, it puts the old version back
  and starts it itself, or, with nothing to go back to, removes the marker and runs on, so the app never
  ends at every start. Putting the old version back never leaves no file at `<it>`. A start after the deadline with no
  result (the old copy died) tries the new version once more, then puts the old one back. Install on quit:
  when the app quits (its windows and tray icon gone, no handoff stored) while an update waits ready, even
  hidden, it swaps the staged copy in with renames only (no network; on Windows each rename is retried for
  about 1 s in all, not 5 s, and a failure leaves `<it>` as it was and discards), writes a deferred marker
  (`deferred`, its deadline the quit's time) and starts nothing; a download going on is cancelled and its
  stage removed (the quit waits 5 s at most), a restart going on is waited for (5 s at most) and nothing more
  installed. The end of the session discards instead: Windows' `WM_QUERYENDSESSION`/`WM_ENDSESSION` (seen
  through Wails' `WndProcInterceptor`); Wails v3 tells no such event on macOS or Linux, where an install at
  the session's end rests on those renames being short. The next launch runs the new version and confirms
  it as a handed-over start does (`ok` once its main window exists); `<it>.old` goes at the start after that,
  once alone. A deferred version that never confirmed is put back at its second start, but only while no
  other copy holds `running.lock` (a hung new copy: it logs and runs on, never two versions on one data
  folder). The old version meeting a deferred marker (killed between the marker and the swap) removes the
  marker and the stage. A stage a killed process left (a `.termote-desktop-update-*` directory beside
  `<it>` that no marker names) goes at a later start, once that copy is alone. The settings,
  sign-ins and cookies stay: they live in the config dir, not beside the exe. Manual rollback: rename
  `<it>.old` back over `<it>` (`termote-desktop.exe.old`, `Termote.app.old`, `<name>.AppImage.old`).
- **Desktop app settings** (`desktop/internal/core/app_settings.go`, `pwa/src/utils/desktop-app-settings.ts`,
  `pwa/src/components/desktop-app-section.tsx`): the app's own settings live in its `settings.json` (`App`,
  beside the target; written 0600 through `SettingsStore`, holding no secret), never in the page. `GET` and
  `POST /desktop/app-settings` take the token, an Origin and `Sec-Fetch-Site` as every `/desktop/*` route,
  and answer `Cache-Control: no-store`; any other method is 405. `POST` takes only `application/json` (415
  otherwise), at most 4 KB (413), one JSON object of the fields the page may change, today only
  `closeToBackground` (a boolean), `autoDownloadUpdates` (a boolean: the app downloads its new version on its
  own, Desktop self-update; turning it off cancels such a download), `debug` (a boolean: Desktop debug mode),
  `awake`, an object of two booleans `whileWorking` and `onBattery`, and
  `shortcuts`, an object of two strings `toggle` and `nextWaiting` (a chord, `""` for none; a field left out
  or null keeps its value), and `zoom`, a number that must be one of the fixed levels 0.5, 0.67, 0.75, 0.8,
  0.9, 1, 1.1, 1.25, 1.5, 1.75, 2 (`desktop/internal/core/zoom.go`; any other number is 400 `bad_settings`,
  checked first, and changes nothing; 1 is kept as none); an unknown field (in `awake` and `shortcuts` too), a wrong type or a second value
  is 400 `bad_settings` and changes nothing. A chord the app does not take is 400 `bad_shortcut`, one the OS
  refuses 409 `shortcut_taken`; either is checked before any other field of the body, which then changes
  nothing (Desktop global shortcuts). What Go alone decides (`closeHintShown`, `skippedUpdate`, the version the user cancelled during its
  automatic download, neither shown nor written by the page, `closeAvailable`,
  `platform`, `awakeState`, `shortcutState`, `shortcutMode`) the page cannot write. Both answer the settings
  in effect: the choice (on by default), `autoDownloadUpdates` (on by default), whether the app can keep running with its window closed (macOS, or a
  tray icon; Linux without a tray host quits whatever the setting says), the OS, the two awake choices (on
  while agents work, off on battery, by default), `awakeState` (`supported`, `holding`, `working`,
  `onBattery`, and `reason`, one of the fixed `holding`, `holdingPending`, `off`, `battery`, `noAgents`, `unreachable`,
  `unsupported`, `failed`), the two chords (none by default), `shortcutState` (for each, one of the fixed
  `none`, `active`, `taken`, `requested`, `refused`, `unsupported`) and `shortcutMode` (`direct`, `portal`,
  `unsupported`), and `zoom`, the interface size every window shows (a level read from the file that is not
  one is shown as the nearest), `launchAtLogin` (the switch), `launchAtLoginState` (one of the fixed `on`, `off`,
  `disabledBySystem`, `unverified`, `unavailable`, `managedByPolicy`, read from the OS at each answer, never kept
  in the file),
  `launchAtLoginReason` (when unavailable, one of the fixed `dev`, `dmg`, `translocated`, `extracted`, `temp`,
  `store`) and `startupSettings` (the app can open Windows' list of startup apps). `POST` takes
  `launchAtLogin`, a boolean, handled after the zoom check and before every other field: refused (400
  `bad_settings`) where this copy cannot be registered, the user turned it off in the OS or the organization's
  policy holds the other way, failed (500 `save_failed`, the error logged only), not finished by WinRT in time
  (200 with the state read again, the error logged only), it changes nothing else of the body (Desktop launch at
  login); and
  `openStartupSettings`, only `true` and only where `startupSettings` is (else 400 `bad_settings`, checked
  first), which has Go open the fixed URI `ms-settings:startupapps` (its failure logged only). The Termote menu's two awake checkboxes write the same two choices through
  `SettingsStore`, and the keys of the interface size and the View menu step `zoom` one level through
  `SettingsStore.StepZoom`, one change at a time. A field added later is added to this entry in the same change.
- **Agent start flags** (`server/agent_start_flags_routes.go`, `server/agent_start_flags_store.go`,
  `pwa/src/components/agent-start-flags-section.tsx`, `/api/mux/agent-start-flags`): the extra flags an agent
  starts and resumes with (Starting an agent, agents.md). `GET`: `crossSiteRejection`, `requireWriteRole`
  (view-only 403), `Cache-Control: no-store`; the tokens and each kind's version only when `canGrant`, else
  only their count; `editable` is `canGrant` on the desktop socket; a file that cannot be read is 409
  `flags_unreadable`, a server without a state dir 503 `flags_unavailable`. `PUT` `{kind, flags, version}`
  (`writeGuard`, 16 KB body): a request that did not arrive on the desktop socket (`isDesktopSocket`, set from
  the connection's listener only, never from a header), or one without `canGrant` (the desktop app's paired
  full device has it), is 404 as if the route did not exist; view-only 403 `view_only`; an unknown kind 400
  `invalid_kind`; a list `checkStartFlags` refuses 400 `invalid_flag` with the `index` of the first bad token
  (32 for a list longer than 32); another version than the saved one 409 `flags_conflict`; a file it cannot read
  or a newer format 409 `flags_unreadable` and the file stays as it was. The write is the whole file under its
  lock (`lockStateFile`, 503 `busy` past the wait), then `writeStateFile` (atomic, 0600), the kind's version
  plus one (a failed write 500 `flags_save_failed`, logged only). Each save logs `audit: agent_start_flags` with the kind, the count, the SHA-256 of the list and
  who, never a token. The PWA shows the section only in the desktop app (`isDesktop()`) and only where
  `editable`. Threat model: the desktop socket is reachable only by this user's processes (Access), which can
  already write the file or run the agent themselves; a browser, a phone, another machine over the bridge
  and the CLI cannot change the list, and the deny list keeps a mode the only way to loosen an agent.
- **Desktop keep awake** (`desktop/internal/core/awake*.go`, `desktop/internal/core/notify.go` `snapshot`,
  `desktop/internal/core/app_settings.go`, `desktop/awake.go`, `desktop/main.go`): Go reads only the current
  target's own `GET /api/mux/snapshot?peek=1` with the app's cookie (`readTargetSnapshot`, shared with the
  waiting agents menu, 3 s timeout), never `/api/machines/...`: a machine's agents never keep this computer
  awake. It uses only
  each pane's `agent.status`, to count the `working` ones (a workspace hidden on this device counts, and is
  still named nowhere); no name is read for it or logged. Only when that read succeeded and counts none does it
  ask the same server `GET /api/mux/pending-work` (`awake_pending.go`: 3 s timeout, 4 KiB at most; never while an
  agent works, the choice is off, or on battery without "also on battery"): an older server's 404, a view-only device's
  403 or any other answer below 500 but 200 is no pending work. No answer (unreachable, too slow, 5xx, one that cannot be
  read) keeps a hold there is for that one ask, under the bounds below; the second in a row lets go, and it never
  starts a hold, nor takes one again that was let go while the server was asked. That answer never decides how long: the
  app holds at most 60 minutes after it last saw an agent working, 65 with an `until` later than that (never for
  a check), in wall time, whatever `until` says; with no agent seen on this target yet only `job` holds, from the
  first read; past the bound the server is not asked. It reads every 15 s only while the choice is on,
  the power source allows it and the target runs here (`awakeEligible`: this computer or one of its WSL
  distros; a target on another computer must answer false), and at once on the feed's `done`/`blocked`, its
  reconnect, a change of target or choice, and on Windows a change of power status or a resume. The hold is only "no idle
  sleep": macOS `IOPMAssertionCreateWithName(PreventUserIdleSystemSleep)`, Windows `PowerCreateRequest` +
  `PowerSetRequest(PowerRequestSystemRequired)`, Linux the portal's `org.freedesktop.portal.Inhibit.Inhibit`
  with flag 4 (suspend), else `org.freedesktop.login1.Manager.Inhibit("idle", "Termote", reason, "block")`;
  never the display, never logind's `sleep` (it would block a sleep the user asks for). No external command
  runs (`caffeinate`, `systemd-inhibit`): the hold belongs to the process (an assertion, a handle, a D-Bus
  connection or a descriptor) and ends with it. D-Bus calls go only to the fixed names `org.freedesktop.portal.Desktop`,
  `org.freedesktop.login1` and `org.freedesktop.UPower` (its `OnBattery`; an unknown power source counts as
  plugged in), each bounded by 5 s. The reason given to the OS is the fixed English
  `Termote: coding agents are working`. It lets go at once when no agent works and no pending work may hold, the choice is off, the
  computer runs on battery without "also on battery", the snapshot cannot be read, the target changes, the
  server is unreachable, or the app quits (`quit` and Wails' `ShouldQuit` stop the watcher first). A hold
  that fails is logged once and shown as `failed`; nothing else is retried faster than the read. Each hold
  and each release logs one line in `desktop.log`, carrying only the count of working agents, or the kind of
  pending work (one of four fixed words, any other text the server sends logged as `other`, and `unanswered` when it gave no
  answer; its error is never logged), and whether the
  computer runs on battery (`awake: holding`) or the fixed reason (`awake: let go`, an `Awake*` reason, `limit`, `unanswered` or
  `quit`): never a pane, workspace or target's name.
- **Desktop waiting agents menu** (`desktop/internal/core/waiting.go`, `desktop/internal/core/notify.go`
  `readTargetSnapshot`, `desktop/internal/core/prefs.go` `HiddenKnown`, `desktop/waiting.go`, `desktop/main.go`):
  the Termote menu (the tray icon's or macOS's status icon's, and a submenu of the menu bar) lists the agents of the current target's own
  server whose pane's `agent.status` is `blocked` or `done`. Go reads only that target's
  `GET /api/mux/snapshot?peek=1` with the app's cookie, never `/api/machines/...` (`readTargetSnapshot` takes no
  machine): every 15 s, at once after a feed event with no `machineId` (`OnTargetEvent`) and when the feed
  connected again. `readTargetSnapshot` is shared with keeping the computer awake: a read in flight is joined
  only when it started at or after the poke that asked for it (a read asked after an event is a new request
  started after it), and nothing is kept once a read ended (no cache in time). A read of an old target that
  ends after a change of target is dropped (`Reset` counts generations); the list is emptied when the target
  changes or cannot be reached. A row is named as a notification is (`cleanName`: control, format and invisible
  characters removed, 64 characters; the pane's name, else its agent's, else "Agent"; then workspace / tab and
  the status in the app's own words); a tab nobody named goes by its conversation's title, through the same
  `shownTabName` (Desktop notifications), only in a row: never for a hidden workspace or an unknown list. A pane in a workspace hidden on this device, or in a linked worktree whose
  checkout is hidden (`groupHidden`, the notifications' rule), has no row and no name anywhere, only a count. Until
  the page posted the hidden workspaces since it last loaded (`Prefs.HiddenKnown`: set by a `POST /desktop/prefs`
  carrying `hidden`, cleared on a change of target, when the target cannot be reached, when the main window
  reloads, and when its page's process ends on Linux and macOS), no agent is named at all: the menu and the
  tooltip show only a count. No question of an agent and no text of its screen is shown (the snapshot holds
  none, and no other route is read); the tooltip of the tray icon or status icon adds only the count. A row opens only the
  `paneLink` Go built for that pane (no `?machine=`), through `open` and so `ValidLink`, in the main window;
  the count lines only show the main window. Names go into labels with each OS's access key mark doubled
  (`MenuLabel`: `&` on Windows, `_` on Linux, whose GTK and D-Bus tray menus read them; Wails passes labels
  through as they are). At most 10 rows; the menu is built again only when the list changed, at most once in
  500 ms. No name or title is logged: a failed read logs that it failed, and the count of failed reads once it reads
  again.
- **Desktop global shortcuts** (`desktop/internal/core/global_shortcuts.go`,
  `desktop/internal/core/portal_shortcuts_linux.go`, `desktop/internal/core/app_settings.go`,
  `desktop/shortcuts.go`, `desktop/windows.go` `toggleMain`, `pwa/src/hooks/use-desktop-next-waiting.ts`,
  `pwa/src/utils/next-waiting.ts`): there are only two fixed actions, `toggle` and `nextWaiting`, and none has
  a key until the user picks one: nothing is registered with the OS before that. The page only chooses the
  key of an action (Desktop app settings); `AcceleratorFromChord` takes at most 64 bytes, modifiers from
  `Mod`, `Ctrl`, `Alt`, `Shift`, `Meta` once each with at least one besides `Shift`, and a key from the
  allowlist (A-Z, 0-9, F1-F24, Space, the arrows, `,` `.` `/` `;` `'` `[` `]` `\` `-` `=` `` ` ``), never one
  of the app's own keys in its windows (`appAccels`: Reload and Quit, `CmdOrCtrl+Shift+R` and
  `CmdOrCtrl+Shift+Q`, and the interface size, `CmdOrCtrl+=`, `CmdOrCtrl+Shift+=`, `CmdOrCtrl+-` and
  `CmdOrCtrl+0`; on macOS full screen's Ctrl+Cmd+F too, F11 having no modifier), and never the other action's key:
  no single key, no key without a modifier, no key of the app can be grabbed. A chord read back from
  `settings.json` goes through the same check before it is registered. Keys are registered through Wails'
  `GlobalShortcut` only after the app started, so the OS answers at once; a change registers the new key
  first and lets the old one go only once it held and was kept (one the OS refuses leaves the old key
  registered and kept). The app learns only presses of the exact combinations it registered (Windows
  `RegisterHotKey`, macOS `RegisterEventHotKey`, which needs no Accessibility permission, X11 `XGrabKey`); it
  watches no other key. Under Wayland it uses only the desktop portal `org.freedesktop.portal.GlobalShortcuts`,
  whose version it reads first (`org.freedesktop.DBus.Properties.Get` on `org.freedesktop.portal.Desktop`,
  5 s); without it nothing is registered and the state is `unsupported`. The portal decides the final key
  (`requested`); its refusal reaches the app's error handler, recognised by Wails 3.2.0's `global shortcuts:`
  prefix (a test keeps the text, the release guide asks to check it on an upgrade). A callback takes no data:
  `toggle` only shows the main window or, when it is in front, hides it (macOS hides the app, Linux without
  a tray host minimises it); `nextWaiting` only brings the main window forward and dispatches the fixed event
  `termote-desktop-next-waiting`, with no detail, in a document whose scheme and host are the app's (as
  `giveToken`). The page then reads its own snapshot again (at most 2 s) and opens the next pane whose agent
  is `blocked` or `done`, among the panes it already shows, never one of a workspace hidden on this device
  nor of a machine. A key kept that the OS refuses at start gets one native notice per run naming the key;
  Wails unregisters every key when the app quits.
- **Desktop single instance** (`desktop/internal/core/primary*.go`, `instance_lock.go`, `desktop/instance.go`,
  `desktop/main.go`): one copy of the app runs per config dir, the one holding `primary.lock` exclusively
  (flock, `LockFileEx` on Windows; taken without waiting, before `AtStart` and any window). The Store's copy
  and a zip or setup install's have config dirs of their own, so each is a single instance of its own; a
  developer's build shares the installed one's. Another launch takes no lock it keeps: it sends the running
  copy one line over the instance channel, `termote-desktop/1 show`, and ends with code 0 once answered
  `ok`; nothing of the launch travels (no argument, path or environment variable) but a checked `termote://`
  link, as `termote-desktop/1 open <query>` (Desktop deep links). The channel opens to the
  current user only: on macOS and Linux a Unix socket `instance.sock` (0600) in the config dir (0700), or,
  when that path is too long for `sun_path`, a socket named from a hash of the config dir in
  `termote-desktop-<uid>` under `$XDG_RUNTIME_DIR` (absolute only), else the temp dir, kept only when it is a dir (not a link) this user owns that no one else
  may open; on Windows a named pipe `\\.\pipe\termote-desktop-<SID>-<hash of the config dir>`, owned by the
  user's SID, its ACL letting only that user and SYSTEM open it, remote clients refused (go-winio). Its
  name taken (another user made it first): the primary listens on the name with a random 128-bit part added
  and writes it to `instance.pipe` in the config dir (a name of exactly that form is followed), as the
  server does (CLI local socket). A launch sends only to a pipe whose object is owned by the current user or
  SYSTEM (`pipeTrusted`), then lets that pipe's server process bring its window forward
  (`AllowSetForegroundWindow`). The primary answers each connection on its own goroutine, at most 16 at once (one
  more is answered `busy` within 100 ms and closed, `TestPrimaryTooManyConnections`), and reads at most 2048 bytes within 2 s; shows and
  open lines are answered one at a time, and one that waits 2 s for the one before it (a show stuck on a hung main
  thread) is dropped unanswered, so its launch reports the copy does not answer. The fixed dump line
  `termote-desktop/1 dump` (Desktop goroutine dump and watchdog) never waits for that turn: it is answered within
  10 s, `ok dump <base name>`, `busy`, `too-fast` or `failed`, even while a show hangs
  (`TestPrimaryDumpWhileShowBlocks`); a copy from before dumps closes it unanswered and the launch says that copy is
  too old, while a time run out or a connection cut is reported as no answer (`TestPrimaryDumpOldSlowNone`). A line other than the show line, an open line or the dump line is
  dropped unanswered and never logged; an open line whose
  query `ParseDeepLinkQuery` refuses is dropped the same way (one fixed log line, no value). A window is shown
  at most once every 250 ms; an open line within that gap still opens its link (the later of two wins), only
  the window is not brought forward again. The primary answers `ok open`, or `busy` while it quits: the
  launch then tries again for the handover's time and gives up by showing the window. A primary from before
  deep links closes an open line unanswered: the launch then sends the show line, so it never shows the
  no-answer dialog. A show only brings the main window forward (as the `toggle` shortcut does), and nothing while
  the first target is being chosen; while the app quits it does not answer, so that launch tries again and
  runs once the old process is gone. A socket file is removed only by the copy holding `primary.lock` (one
  an ended copy left, before listening, and its own on close); the channel closes before `primary.lock` goes.
  A launch tries the lock and the channel for 5 s; a copy that holds the lock but never answers is never run
  beside: the launch shows a native dialog of the app's own words (`instance.noAnswer`, in the saved language)
  in an app with no window, and ends. A launch at login (`--autostart`, Desktop launch at login) claims with
  `ClaimQuiet`: finding the lock held (or an update handing over to its new copy) it ends at once with code 0,
  sends no `termote-desktop/1 show` and shows no dialog; with an update's nonce it is `Claim`. A show asked
  before the running copy's app started (its main window may start hidden) is kept, and done once it started;
  never one while the first target is being chosen.
- **Desktop launch at login** (`desktop/internal/core/autostart*.go`, `startup_task*.go`, `activation*.go`,
  `self_swap_linux.go` `appLocation`, `app_settings.go`, `primary.go` `ClaimQuiet`, `desktop/main.go`,
  `desktop/instance.go`, `desktop/build/windows/installer.nsi`, `desktop/build/windows/msix/AppxManifest.xml.in`):
  off until the user turns it on in Settings > Desktop app (`POST
  launchAtLogin`, with every check of that route). The app writes exactly one registration of a fixed name per
  OS, in the user's own profile, with no administrator right and no program run to write it: the value
  `Termote` of `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, the file
  `~/.config/autostart/termote-desktop.desktop` (`$XDG_CONFIG_HOME` only when absolute; 0644, its folder made
  0700, written through a temporary file renamed over it, a link there replaced, not followed) and
  `~/Library/LaunchAgents/app.ohnice.termote.autostart.plist` (0644, the same write, no `launchctl`). Its content
  is Go's, from the app's own path, never from the page: the path as self-update finds it (`appLocation`: the
  `.deb`/`.rpm`'s exact `/usr/bin/termote-desktop`, else the AppImage file only when the exe is
  `$APPDIR/usr/bin/termote-desktop`, `$APPDIR` a FUSE mount and `$APPIMAGE` a regular file, so variables
  inherited from another AppImage are not trusted; the exe on Windows, links resolved; the bundle's executable on
  macOS), and the one fixed flag `--autostart`; a path that is relative or holds a control character (or a `"`
  on Windows) is never written. Each format is escaped by its own rules: the Run value's path quoted; the
  `.desktop`'s `Exec` one quoted argument (`"`, `` ` ``, `$`, `\` escaped, then `\` again for the string type,
  `%` doubled) with `TryExec` the same path, `Hidden` and `NoDisplay` never written, its `Comment` and each
  `Comment[<locale>]` the app's own constant texts (`desktopComments`), which nothing reads back: a file is known by
  its name and what its `Exec` runs, so one an older version wrote is still read, repaired and removed; the plist built with
  `encoding/xml`, with `RunAtLoad` and no `KeepAlive`. Never registered: a build from source (`dev`), a copy in a
  disk image (`/Volumes/`) or run by App Translocation, an AppImage extracted or not mounted, a copy under the
  temporary folder (resolved, short names and links followed). The Microsoft Store copy (package identity) never
  writes the Run value nor any file for this: it uses only the one StartupTask its manifest declares
  (`TermoteStartup`, `Enabled="false"`), turned on or off only when the user changes the switch, through WinRT
  `StartupTask.RequestEnableAsync`/`Disable` (no cgo; the IIDs and vtable places are the Windows SDK's, a test
  keeps them). Every WinRT call runs on one goroutine of its own, locked to its thread, which enters the
  multithreaded apartment once and never the main thread Wails keeps in a single-threaded one; an operation is
  waited for at most 5 s, then canceled, and the state is read again. `DisabledByUser` is `disabledBySystem`
  (never turned on again), `DisabledByPolicy` and `EnabledByPolicy` are `managedByPolicy`, changed neither way.
  Its launch at login is known by Windows' activation kind (`AppInstance.GetActivatedEventArgs`,
  `ActivationKind.StartupTask`), read once before the instance lock, only with package identity and without an
  update's nonce, never from an argument. At start (after
  `ApplicationStarted`) the app rewrites a registration that is on only when the file it runs is gone or is
  this copy's `.old` of self-update; it never takes over one that runs another copy still there. The state is
  read from the OS at each answer: Task Manager's and Settings' `StartupApproved\Run` (a first byte odd is off),
  the StartupTask's `State`,
  and `Hidden=true` or `X-GNOME-Autostart-enabled=false` in the `.desktop`'s `[Desktop Entry]` group, are
  `disabledBySystem`, which the app never writes over nor turns on again (it only removes on off); macOS's
  Login Items cannot be read, so a registration there is `unverified`. Turning it on when a registration exists
  writes nothing. `--autostart` counts only without an update's nonce, and only makes the main window start
  hidden (minimised on Linux without a tray host; shown when a target is to be chosen), with no notice sent,
  makes the launch claim quietly (Desktop single instance) and, on Linux, waits up to 30 s for a tray host
  (`NameOwnerChanged` of `org.kde.StatusNotifierWatcher`). The offline page goes back to `/` only once the event
  feed connected and the target was reached again. Uninstalling the setup removes its Run value (Desktop
  installers). Windows' startup list is opened only by Go, with the fixed URI `ms-settings:startupapps`
  (`ShellExecute`, from the zip, setup and Store copies alike), never from a string of the page.
- **Desktop deep links** (`desktop/internal/core/deep_link.go`, `link_handler*.go`, `primary.go`, `notify.go`
  `linkRe`, `self_swap.go` `nonceArg`, `app_settings.go`, `desktop/deep_link.go`, `desktop/main.go`,
  `desktop/instance.go`, `pwa/src/utils/deep-link.ts`, `pwa/src/hooks/use-local-sessions.ts`, `pwa/src/App.tsx`,
  the package files): any web page can ask the OS to open a `termote://` link (the browser asks first), so a
  link only chooses which tab or pane the app shows. Its only form is `termote://open?group=<g>&tab=<t>[&pane=<p>]
  [&view=<v>][&target=local|wsl:<distro>]` (scheme in any case; host exactly `open`; no user, port, path but `/`,
  fragment or other name; no name twice; each value non-empty, not `.` or `..`, at most 256 bytes of valid
  UTF-8 with no control or bidi character; the raw link at most 4096 bytes and its query at most 1024 once
  written again). `termote url` prints such a link for a session when the server's web port is off (Web off,
  `access.md`), with the same bounds and views. A view the app does not know is dropped and the link kept; anything else refuses the whole
  link, logged as one fixed line with no value. The app reads it only from `os.Args`, once, when exactly one
  argument starts with `termote:`, and on macOS from Wails' `ApplicationLaunchedWithUrl`; Wails' URL event is
  ignored on Windows and Linux. A launch with an argument that starts with the scheme never reads an update's
  nonce (`nonceArg`) nor counts as a launch at login (`AutostartLaunch`), so a link split into arguments
  cannot pose as a self-update handover or start the app hidden. A second launch sends only the query
  written again from the checked fields (Desktop single instance), and the primary checks it again. The link
  becomes only `/#/s/<g>/<t>[/<p>]?[view=<v>&]local=1`, every value `encodeURIComponent`'d, and is opened only
  when `ValidLink` takes it (`linkRe`: that exact form, never with `?machine=`, never a file, Settings, a dialog
  or another address); in the running page it is assigned only when the page is the app's own origin at `/`.
  `local=1` makes the PWA choose the pane in the app only: it never calls the server's `select` while that
  would move tmux's focus, which every client attached to that session shares. On tmux, a pane in another window or not
  the focused one is not opened: the page says so in a toast whose Open button (the user's click) selects it as a
  click in the sidebar does; Herdr, Zellij and herdr-core choose in the page alone. One link waits at a time,
  the newest replacing an older one, at most 60 s, until the app started and its first target is chosen. A
  link to another target than the one open (`target`, `wsl:<distro>`; WSLg's own distro is `local`) switches
  only after the native dialog's Switch (`link.switch*`, the app's own words); a target the app does not have
  is dropped. A link that comes while that dialog is open replaces the waiting one and the dialog's answer is
  dropped (Wails cannot close a dialog). The scheme is registered only by an installer (setup's
  `HKCU\Software\Classes\termote`, the `.deb`/`.rpm`'s menu entry, the macOS bundle's `CFBundleURLTypes`
  `app.ohnice.termote.link`, the Store package's `windows.protocol`) or by the user's button in Settings >
  Desktop app (`POST linkHandler`, with every check of that route) for a zip copy or an AppImage: the four
  values of `HKCU\Software\Classes\termote` (command `"<exe>" "%1"`), or
  `termote-desktop-appimage.desktop` (`NoDisplay`, `Exec="<AppImage>" %u`, its comments constants too, written as the
  launch-at-login file is) in `$XDG_DATA_HOME/applications` plus `xdg-mime default` for `x-scheme-handler/termote` (argv only, 5 s).
  The path is the one launch at login registers, never from the page; a build from source, a copy in the
  temporary folder or an extracted AppImage cannot register, and an installer's copy has nothing to change.
  Removing deletes the key or the file only when it runs this copy, and from `mimeapps.list` only the
  `[Default Applications]` line naming that file; another copy's or app's registration stays.
  While the main window shows the startup page, an opened link is held rather than loaded (Desktop windows and device
  permissions), with the target it was resolved for: it is loaded once that target was reached, also through the
  offline page's retry from the main window, and dropped on a target change; a link whose delivery resumes after the
  target changed is dropped rather than opened on the new one.
- **Desktop installers** (`scripts/package-desktop-installer.sh`, `desktop/build/windows/installer.nsi`,
  `desktop/build/linux/nfpm.yaml`, `desktop/internal/core/uninstall_entry*.go`, `self_swap_darwin.go`,
  `self_swap_linux.go`): every installer is built from the release's own self-update package, checked
  against its `.sha256` first, and the script checks each holds that package's binary byte for byte (the
  DMG's bundle also passes `codesign --verify`); the app never updates itself from an installer. The
  Windows setup is per user (`RequestExecutionLevel user`) into the fixed `%LOCALAPPDATA%\Programs\Termote`,
  with no directory page, so its files never share a folder with another program's. Setup and uninstaller
  refuse (Retry/Cancel, a silent run cancels) while any copy of the app, installed or portable, holds
  `running.lock` or `self-update.lock` in `%LOCALAPPDATA%\termote-desktop` (opened with no sharing, which a
  held lock fails; a missing file is free, any other error counts as held); setup also refuses while
  `update-pending.json` is left. Both messages say to choose Quit Termote in the tray icon's menu: a copy
  whose window was closed may still run there. It never opens the exe to probe it. Each refuses another architecture (the
  amd64 setup takes x64 and Arm Windows, the arm64 one Arm only). Inside `$INSTDIR` only, by exact name or
  exact prefix, setup and uninstaller delete what self-update leaves (`termote-desktop.exe.old`, `.failed`,
  `.termote-desktop-update-*` folders, `.termote-desktop-write-*` files); the uninstaller deletes only the
  names it installed, its two shortcuts (the Desktop one only when it made it), its key
  `HKCU\...\Uninstall\TermoteDesktop`, then `RMDir` (never `/r`) `$INSTDIR`, and the update marker and
  results only when the marker's `cur` is this install's exe (they name files now gone; another copy's
  marker is how that copy recovers, so it stays); it deletes the value `Termote` of `HKCU\...\CurrentVersion\Run`
  (and of `Explorer\StartupApproved\Run`) only when it is exactly the command the app writes for this
  install's exe (`"$INSTDIR\termote-desktop.exe" --autostart`), whatever `/PURGE` says; another copy's stays.
  Setup registers the `termote` scheme in `HKCU\Software\Classes\termote` (its command
  `"$INSTDIR\termote-desktop.exe" "%1"`, Desktop deep links); the uninstaller deletes that key only when its
  command is exactly that one, so another copy's registration stays. The app's data, shared by every unpackaged copy (`%LOCALAPPDATA%\termote-desktop`
  and WebView2's `%AppData%\termote-desktop.exe`, fixed paths in the script), goes only on the user's tick
  (unticked by default) or `/S /PURGE`, and only after the running check passed; the CLI's
  `%LOCALAPPDATA%\termote` and a Store copy's `termote-desktop-store` are never touched. Self-update replaces only `termote-desktop.exe`, so a file added
  beside it in the zip needs an installer and uninstaller change in the same change: the script refuses a
  zip entry the uninstaller does not delete. A release build writes its version into that key's
  `DisplayVersion` only once its start is final (`ConfirmStart`: no update pending, or the update
  confirmed), and only when the key's `InstallLocation` equals its own exe's folder (case-insensitive,
  cleaned); errors are logged only. The `.deb`/`.rpm` run no maintainer script; their menu entry
  (`termote-desktop-package.desktop`, installed as `termote-desktop.desktop`) declares
  `x-scheme-handler/termote` and `Exec=termote-desktop %u`, which the system's own desktop-file-utils trigger
  reads, and CI checks both lines in the built `.deb`. The AppImage's entry declares no scheme.
  A copy whose exe is exactly `/usr/bin/termote-desktop` is the package's, decided before `$APPIMAGE` (which
  may be inherited) and without running `dpkg` or `rpm`, and is told to download the new package; a macOS
  bundle in an unwritable folder under `/Volumes/` (its mounted DMG) is told to drag it out. None of the
  installers is signed (as the packages)
- **Desktop release build** (`scripts/package-desktop.sh`, `desktop/devtools_release_test.go`): no window of
  a release package can be inspected (no Web Inspector on macOS, so Safari's Develop menu does not list it;
  no WebView2 DevTools on Windows; no WebKitGTK inspector on Linux). Wails 3.2.0 decides this by build tag,
  not by window: without `production` it enables DevTools in every window on macOS and Windows whatever
  `DevToolsEnabled` says, and on Linux whenever it runs in debug mode. So the script builds every platform
  with `-tags production` and refuses a binary whose `go version -m` does not show `-tags=production`
  (`check_build`, beside the version stamp check); one tag covers every window the app opens, the main
  window and each one `POST /desktop/window` opens, with no per-window option to forget. The tag also drops
  the "Open Developer Tools" menu item and Wails' `FRONTEND_DEVSERVER_URL` dev proxy (a debug build would
  serve its pages from whatever URL that variable names) and makes Wails discard its own log, so the app
  sends Wails errors to its own log (`ErrorHandler`). `TestReleaseBuildHasNoDevTools` (run with
  `-tags production` by `make test-desktop` and CI's `desktop-test`) checks the linked Wails drops DevTools
  under the tag, `TestDevBuildHasDevTools` that a development build keeps them; `make build-desktop` and
  `go test` keep DevTools for development. A development build started with `TERMOTE_DESKTOP_DEVTOOLS_PORT`
  (a port from 1024 to 65535, anything else ignored) adds `--remote-debugging-port` to `WebView2BrowserArgs`
  (`devtools_port_dev.go`); the `production` tag compiles `devtools_port_release.go` instead, which adds
  nothing, and `TestReleaseBuildIgnoresDevtoolsPort` checks it with the variable set. Chromium listens on
  `127.0.0.1` only, and no `--remote-allow-origins` is passed, so a WebSocket a web page opens (it sends an
  Origin) is refused with 403; any local program of any user can still drive the window, its token and session
  included, which is why only a development build, and only on request, opens it. On macOS and Linux a
  development build started with `TERMOTE_DESKTOP_DRIVE_SOCKET` opens the drive instead (`drive_dev.go`,
  `desktop/internal/core/drive_dev.go`): a Unix socket (0600) that runs any JavaScript in the main window, token and
  session included, minimizes it, and hands over the URLs, sizes and times of the page's requests, never a body.
  `ListenDrive` takes only an absolute path that does not exist yet, in a folder that is no link, the user's own and
  closed to everyone else (0700), or the app ends: only the same user reaches it, who can already debug the app. The
  variable is removed from the environment once read. The `production` tag compiles `drive_off.go` instead and none
  of the drive's code; `TestReleaseBuildHasNoDrive` checks it with the variable set. Never give the drive a TCP
  port, nor compile it into a release. Apart from these, every
  build on Windows, a release one too, keeps Wails' own in-process DevTools protocol session on each window
  (`CallDevToolsProtocolMethod`, no port), which cancels a request the page aborts: it enables the Network,
  Fetch, Runtime, Page and Target domains on the page and on each worker it attaches to. With the Network
  domain's default buffers the renderer keeps a copy of every response body, the token-bearing API answers
  included, up to about 200 MB a page, that nothing releases (wailsapp/wails#6688). Until a Wails release
  fixes it, `desktop/go.mod` replaces Wails v3.2.0 with a fork's commit (its module sum in `go.sum`) that only
  passes `maxTotalBufferSize` and `maxResourceBufferSize` of 0 to every `Network.enable`;
  `TestWailsKeepsNoResponseBodies` reads the Wails source the build links and fails when a call keeps the
  defaults, or when the require moves off v3.2.0 while that replace stays. The same fork carries two key
  fixes the app's own keys need: on Windows a punctuation key also matches the accelerator written with the
  character it types (the key matching part of wailsapp/wails#6547; v3.2.0 matched only `OEM_PLUS` and
  `OEM_MINUS`, so `CmdOrCtrl+=` and `CmdOrCtrl+-` never fired), and on Linux GTK4 a digit or punctuation key
  matches at all, and a key a window or menu binding claims is consumed (the webview's key controller runs in
  the capture phase and returns TRUE) instead of reaching the page too. `TestWailsMatchesAppKeys` reads the
  linked source and fails without them. Drop each fork commit with the Wails version that has its fix, and
  the replace with the last
- **Desktop Microsoft Store channel** (`scripts/package-desktop-msix.ps1`, `desktop/build/windows/msix/`,
  `.github/workflows/desktop-msix.yml`, the `desktop-msix` jobs of `release.yml` and `ci.yml`): the Store's
  bundle holds the published release's own exes and nothing built for it. `desktop-msix.yml` takes only a
  published stable release (no draft, no pre-release), checks `checksums.txt.sig` with the key `install.sh`
  pins and each Windows zip's sha256 against that listing, and runs with `contents: read`, no `secrets:` and
  no environment; its pack job runs only the Windows SDK's `makeappx` and the script, never a Go build or a
  dependency of the project. The script extracts exactly `termote-desktop-<v>-windows-<arch>/termote-desktop.exe`
  and `LICENSE` from each zip, refuses an exe without the `termote-desktop-version=<v>` stamp or of another
  machine type, and checks its own bundle before writing anything: both arch packages, each manifest's
  identity and version, each exe equal byte for byte to its zip's. The identity (`MSSTORE_IDENTITY_NAME`,
  `MSSTORE_PUBLISHER`, `MSSTORE_PUBLISHER_DISPLAY_NAME`, repository variables) reaches the script through
  `env:` only, never pasted into `run:`; an empty one fails the job, and the script takes only allowlisted
  values (`^[A-Za-z0-9.-]{3,50}$`, `^CN=[A-Za-z0-9 .,=-]+$`, plain words), so none can break out of the
  manifest's XML. The placeholder publisher `CN=Termote Dev` and a pre-release version are refused without
  `-AllowPrerelease`, which only CI's pull request job passes. The bundle is a workflow artifact, never a
  release asset nor in `checksums.txt`, and is uploaded unsigned (the Store signs it). Only the maintainer
  submits in Partner Center, with phishing-resistant MFA; the uploaded file's sha256 must equal the
  artifact's `.sha256`, and the exe a Store install runs must equal the signed zip's. The manifest asks only
  `runFullTrust`, declares two extensions, the `windows.startupTask` `TermoteStartup` off by default (Desktop
  launch at login) and the `windows.protocol` `termote` (Desktop deep links; Windows starts the packaged exe with
  the link as its one argument), and admits Windows 11 only (`MinVersion` 10.0.22000.0, the builds where a packaged app's
  child processes, the CLI included, were measured to write the real profile). The packaged app itself:
  Desktop self-update
