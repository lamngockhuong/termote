# Testing on an Android Phone

How to check the PWA's terminal input on a real Android phone from a development machine: the
on-screen keyboard's own events, tapped key by key, and the exact bytes that reach the pane. An
emulator or a desktop browser does not send what a phone keyboard sends, and each keyboard app
sends something different (see [Keyboards](#keyboards)), so input changes such as
`pwa/src/utils/android-input.ts` are checked this way.

The scripts are in `scripts/dev/`:

| Script            | What it does                                                                                |
| ----------------- | ------------------------------------------------------------------------------------------- |
| `android-cdp.mjs` | Lists the phone's Chrome tabs, runs JavaScript in one, reloads it fresh, records its events |
| `android-tap.sh`  | Taps keys on the phone's keyboard from a key map, only while Chrome is in front             |
| `raw-bytes.py`    | Runs in the pane and prints every byte it receives, one read per line                       |

## Setup

### The phone

1. Turn on Developer options and USB debugging, plug the phone in, and accept the "Allow USB
   debugging" prompt on the phone. `adb devices` lists it as `device` (not `unauthorized`).
2. No `adb`? Download Android's platform-tools. On WSL, which sees no USB device, run the Windows
   `adb.exe` from WSL instead, for every `adb` command below and for `android-tap.sh`:

   ```bash
   export ADB=/mnt/c/.../platform-tools/adb.exe   # read by android-tap.sh
   adb() { "$ADB" "$@"; }                          # the commands below, in this shell
   ```

   With WSL's mirrored networking, `adb.exe reverse` reaches a server listening in WSL.

3. Name the phone, so no command reaches another device that is plugged in, and so an `adb`
   command fails rather than guesses when the phone is gone. `adb` reads `ANDROID_SERIAL` itself,
   `android-tap.sh` included; a Windows `adb.exe` gets it from WSL only through `WSLENV`:

   ```bash
   adb devices                                    # the phone's serial, first column
   export ANDROID_SERIAL=<serial>
   export WSLENV=ANDROID_SERIAL${WSLENV:+:$WSLENV}  # WSL with adb.exe only
   ```

### A throwaway server

Never test against your own server: build one and run it with its own home, XDG directories and
tmux socket, listening on 127.0.0.1 only, without sign-in.

Without sign-in, anything that reaches the port gets a shell as you: any process on this machine,
any other user of it, and, through `adb reverse`, any app on the phone. Its own home and socket
keep its state apart, not what its shell can do. Run it only on a machine and a phone you trust,
and only while you test; stop it as soon as you are done.

All the commands below run in one shell, so `$T`, `$SOCK` and `$SERVER` stay set; the server runs
in the background and logs to `$T/serve.log`.

```bash
T=$(mktemp -d)                  # absolute and new; short enough for the tmux socket in it
SOCK=$T/tmux.sock
pnpm install --frozen-lockfile --filter termote...
(cd pwa && ./node_modules/.bin/vite build --outDir "$T/pwa")
(cd server && go build -o "$T/termote" .)

R=$T/run; mkdir -p "$R"/home "$R"/xdg/{config,data,state,cache,runtime}; chmod 700 "$R"/xdg/runtime
env -u TMUX SHELL=/bin/bash HOME="$R/home" XDG_CONFIG_HOME="$R/xdg/config" \
  XDG_DATA_HOME="$R/xdg/data" XDG_STATE_HOME="$R/xdg/state" XDG_CACHE_HOME="$R/xdg/cache" \
  XDG_RUNTIME_DIR="$R/xdg/runtime" TERMOTE_MUX=tmux TERMOTE_NO_AUTH=true TERMOTE_BIND=127.0.0.1 \
  TERMOTE_PORT=7695 TMUX_SESSION=phone TMUX_SOCKET="$SOCK" TERMOTE_PWA_DIR="$T/pwa" \
  "$T/termote" serve >"$T/serve.log" 2>&1 &
SERVER=$!

sleep 2   # then go on only if this server holds the port
ss -ltnpH 'sport = :7695' | grep -q "pid=$SERVER," && echo ready || cat "$T/serve.log"
```

The server exits when it cannot listen on the port, and `adb reverse` would then send the phone
to whatever else listens there: `--fresh` would clear that origin and keys would reach that
terminal. So go on only after `ready`. A probe of the port is not enough, as it answers for any
listener; the check matches the listener's process to `$SERVER`. macOS has no `ss`; there,
`lsof` finds a listener only for that process:

```bash
lsof -nP -a -iTCP:7695 -sTCP:LISTEN -p "$SERVER" >/dev/null && echo ready || cat "$T/serve.log"
```

The tmux socket is new for each run, so the server never reaches a tmux server that already runs;
a Unix socket path has a length limit, which a `mktemp -d` directory stays under. `TERMOTE_MUX`
is set because a value inherited from the shell would pick another backend. `serve` reads
`TERMOTE_*` only because the new home has no saved config.

### Connect them

```bash
adb reverse --list; adb forward --list                       # 7695 and 9333 must be free here
adb reverse tcp:7695 tcp:7695                                # the phone's 127.0.0.1:7695 is the server
adb forward tcp:9333 localabstract:chrome_devtools_remote    # Chrome's DevTools on 127.0.0.1:9333
adb shell am start -a android.intent.action.VIEW -d http://127.0.0.1:7695/ com.android.chrome  # a tab of your own
node scripts/dev/android-cdp.mjs                             # tab ids and URLs
```

Chrome on Android refuses DevTools' `/json/new`, so the tab is opened with an intent.
`android-cdp.mjs` lists every tab of the phone's Chrome, including its owner's own. Use only the
id of the tab you opened. After a new PWA build, load it fresh, as the service worker keeps
serving the old one. `--fresh` unregisters every service worker and deletes every cache of the
tab's origin, so use a port that serves nothing else on the phone (7695 here):

```bash
node scripts/dev/android-cdp.mjs <id> --fresh 'http://127.0.0.1:7695/#/s/phone/0'
```

To raise the keyboard, tap the keyboard button at the left of Termote's toolbar (`adb shell input
tap` at its position); neither a tap on the terminal nor focusing the textarea from JavaScript
does.

## Testing

1. In the pane, start the byte printer: `python3 <checkout>/scripts/dev/raw-bytes.py`
   (Ctrl+] quits). From the machine, `tmux -S "$SOCK" send-keys -t phone ...`
   types into the pane and `capture-pane -p -t phone` reads it, so nothing needs the phone's screen.
2. Start recording the textarea's events: `node scripts/dev/android-cdp.mjs <id> --log`.
3. Write a key map for the keyboard under test. Take a screenshot
   (`adb exec-out screencap -p > shot.png`) with the keyboard up and note the centre of each key
   you need: one `name x y` line per key. A layout with a number row or a suggestion strip moves
   the letters, so each keyboard app, and each layout of it, gets its own map.
4. Tap: `scripts/dev/android-tap.sh keys-gboard.txt v i e e t j space n a m enter`.
   `adb shell input text` would not do: it skips the keyboard app, so no composition, suggestion
   or tone mark happens.
5. Read what happened: `node scripts/dev/android-cdp.mjs <id> --log-read` prints each event with the textarea's value
   when the event came (`at`, before Termote handles it) and just after (`after`, read in the next
   task, so a fast keyboard's next edit may already be in it), and the pane shows the bytes.
   `b'\x7f'` is a DEL, `b'\r'` Enter, and a Vietnamese letter shows as its UTF-8 bytes. Telex
   `vieetj nam` should give `v i e DEL ê t DEL DEL ệt ␠ n a m \r`.

To switch keyboards, note the current one first and set it back at the end:

```bash
adb shell settings get secure default_input_method
adb shell ime list -s
adb shell ime set com.google.android.inputmethod.latin/com.android.inputmethod.latin.LatinIME
```

A keyboard's languages and layouts (Telex or VNI) are changed in its own settings, opened from
the gear on the keyboard.

### Safety

- The phone belongs to someone: its other Chrome tabs, notifications and history are theirs.
  Read the page through `android-cdp.mjs` instead of screenshots where you can, and never record
  anything a screenshot shows outside the test tab.
- A tap off the keyboard can land in Chrome's address bar (which shows the browsing history) or in
  another app. `android-tap.sh` stops once Chrome is not in front, but only best effort: it checks
  before each tap, so a tap already sent is not undone, and another Chrome tab or Chrome's own
  menus still pass the check. Keep the test tab and its keyboard on screen while it taps; press
  Back if the address bar opened.
- `adb forward` to `chrome_devtools_remote` exposes the whole browser, not one tab: anything on
  this machine that reaches 127.0.0.1:9333 can open any of the phone's Chrome tabs and run code in
  it, the owner's included. Only the convention of using the test tab's id holds `android-cdp.mjs`
  to it. Forward only on a trusted machine, remove the forward as soon as the test ends, and test on
  a phone kept for testing when the owner's tabs must be out of reach.
- Play Store may update Chrome mid-test; it restarts and the DevTools connection drops. List the
  tabs again before going on.

### Cleanup

Close the tab (`curl http://127.0.0.1:9333/json/close/<id>`) and set the default keyboard back.
Then remove this test's mappings, and only those, before the server stops: once it no longer
holds the port, anything that listens there next would get the phone's connections.

```bash
adb reverse --remove tcp:7695 && adb forward --remove tcp:9333 &&
  R=$(adb reverse --list) && F=$(adb forward --list) &&
  awk '$2 == "tcp:7695" { f = 1 } END { exit f }' <<<"$R" &&
  awk '$2 == "tcp:9333" { f = 1 } END { exit f }' <<<"$F" &&
  { kill "$SERVER"; tmux -S "$SOCK" kill-server; rm -rf "$T"; }
```

Each list must come back (a failed `--list` stops the chain), and each port is matched in the
column of its own end: the phone's side for `reverse`, this machine's for `forward`, so another
mapping that only points at 7695 or 9333 does not count.

The server stops only if both mappings are gone; if not, find out why (`adb devices`) and remove
them before you stop it.

If the server stops on its own during the test, remove the reverse mapping at once, the same
way.

## Keyboards

What three keyboards sent to the terminal's hidden textarea, measured on a phone in Chrome. Every
one of them sends a key as `keydown` with keyCode 229 and then edits the textarea; Enter, and
sometimes Backspace, come as real keys.

- **Samsung Keyboard** composes the whole word. A suggestion, an autocorrect or a Telex tone mark
  changes the composition. Enter mid-word ends the composition, then comes as keyCode 13.
- **Gboard** types each letter as `insertText`, with no composition. A picked suggestion or a Telex
  tone mark deletes the characters it changes (`deleteContentBackward`, several at once), then
  inserts the new ones. Backspace comes as a real keyCode 8, even mid-word; Enter as keyCode 13.
- **SwiftKey** types each letter as `insertText` too, and picks a suggestion the same way as
  Gboard. A Telex tone mark is a short composition of the word so far, ended at once. Enter comes as
  keyCode 13.

So the textarea has to hold the word being typed, or a keyboard that deletes several characters
finds fewer than it typed; once the word ends, it has to keep it as the word before, or the keyboard
reads an empty field, the start of a sentence, and capitalizes the next word. SwiftKey capitalizes
the first letter of a field whatever `autocapitalize` says. Samsung Keyboard has a "Qwerty VNI"
layout; Gboard's Vietnamese has none (its QWERTY takes Telex).
