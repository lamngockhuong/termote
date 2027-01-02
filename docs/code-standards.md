# Code Standards

## File Naming

- **kebab-case** for all files: `keyboard-toolbar.tsx`, `use-gestures.ts`
- Hooks prefixed with `use-`: `use-session.ts`, `use-font-size.ts`
- Types in `types/` directory: `session.ts`

## Component Structure

```tsx
// Functional components only
export function ComponentName({ prop1, prop2 }: Props) {
  // Hooks at top
  const [state, setState] = useState();
  const ref = useRef();

  // Callbacks with useCallback
  const handleAction = useCallback(() => {
    // ...
  }, [deps]);

  // Effects
  useEffect(() => {
    // ...
  }, [deps]);

  // Render
  return <div>...</div>;
}
```

## TypeScript

- Explicit interfaces for props and state
- Avoid `any`, prefer `unknown` or proper types
- Export types from dedicated files in `types/`

```typescript
export interface Session {
  id: string;
  name: string;
  icon: string;
  description: string;
}
```

## React Patterns

- `useState` for local state
- `useCallback` for handler functions passed as props
- `useMemo` for expensive computations
- `useRef` for mutable values and DOM refs
- `forwardRef` + `useImperativeHandle` for exposing methods
- `useSyncExternalStore` for persistent state (localStorage) — see `use-settings.ts`

## Persistent State (localStorage)

When storing user preferences:

```tsx
// Use useSyncExternalStore with listener pattern
const STORAGE_KEY = "termote-settings";
const listeners = new Set<() => void>();

export interface Settings {
  imeSendBehavior: "send-only" | "send-enter";
  toolbarDefaultExpanded: boolean;
  disableContextMenu: boolean;
  pollInterval: number; // seconds
}

const DEFAULTS: Settings = {
  imeSendBehavior: "send-only",
  toolbarDefaultExpanded: false,
  disableContextMenu: true,
  pollInterval: 5,
};

function getSnapshot() {
  const json = localStorage.getItem(STORAGE_KEY) ?? "";
  return json ? { ...DEFAULTS, ...JSON.parse(json) } : DEFAULTS;
}

function writeSettings(settings: Settings) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(settings));
  listeners.forEach((fn) => fn());
}

export function useSettings() {
  const settings = useSyncExternalStore(subscribe, getSnapshot, () => DEFAULTS);
  const updateSetting = useCallback(
    <K extends keyof Settings>(key: K, value: Settings[K]) => {
      writeSettings({ ...settings, [key]: value });
    },
    [settings],
  );
  return { settings, updateSetting };
}
```

**Key points:**

- Define explicit Settings interface with all properties
- Provide sensible defaults for all settings
- Cache values to avoid repeated JSON parsing
- Use explicit listener subscription for SSR compatibility
- Return DEFAULTS on server/SSR to avoid hydration mismatch

## Styling

- TailwindCSS utility classes only
- Mobile-first responsive: base → `sm:` → `md:` → `lg:`
- Touch targets: `touch-manipulation` class for buttons
- Safe areas: `pb-safe` for bottom padding
- Browser context menu: `utils/context-menu-guard.ts` blocks it everywhere except fields, links,
  images, selected text and elements marked `data-native-menu`. Mark a new region of text to read
  and copy (a viewer, a preview) with `data-native-menu`, never its header or toolbar

```tsx
<button className="px-3 py-2 bg-zinc-700 active:bg-zinc-600 touch-manipulation">
  Click
</button>
```

## Document Viewer Dependencies

The PDF, Excel and Word previews pin their parsers exactly; upgrade them on purpose:

- **SheetJS** comes from its own CDN, not the npm registry (the registry's `xlsx` stops at
  0.18.5, which has known vulnerabilities), so Renovate does not propose it. Upgrade with
  `pnpm --filter termote add -E https://cdn.sheetjs.com/xlsx-<version>/xlsx-<version>.tgz`; the
  lockfile keeps the tarball's integrity.
- **pdf.js** (`pdfjs-dist`): its character maps, standard fonts and JS decoders are copied to
  `assets/doc/pdfjs-<version>/` at build (`vite.config.ts`), a path named by the version because
  `/assets` is cached for a year. After an upgrade, check the `getDocument` options in
  `pwa/src/utils/pdf-options.ts` against the package's own `types/src/display/api.d.ts`, and that
  the E2E document specs see no CSP violation.
- **mammoth** and **`@xmldom/xmldom`**: keep xmldom at the version mammoth depends on, so the
  lockfile holds one copy.

## Imports Order

1. React/external libraries
2. Local components
3. Hooks
4. Utils
5. Types

```tsx
import { useState, useCallback } from "react";
import { Terminal } from "@xterm/xterm";
import { KeyboardToolbar } from "./components/keyboard-toolbar";
import { useGestures } from "./hooks/use-gestures";
import { sendKeyToTerminal } from "./utils/terminal-bridge";
import type { Session } from "./types/session";
```

## Error Handling

- Async operations: try/catch with graceful fallback
- API calls: `.catch(() => {})` for non-critical failures
- Console warnings for debug info: `console.warn('[module] message')`

## Comments

- Inline comments for non-obvious logic only
- Interface comments for API documentation
- No redundant comments

## Interface Text (i18n)

The PWA's words live in `pwa/src/i18n/messages/<locale>/<area>.ts`, one file per area (`common`,
`welcome`, `tour`, `shell`, `settings`, `files`, `chat`, `tasks`, `jobs`, `dialogs`, `errors`, `help`,
`desktop`, `worktree-setup`), so two changes to different areas never edit the same file. No i18n library: `src/i18n` keeps the
`i18next` shape (`t(key, vars)`, `{name}` placeholders, plural keys `_one`/`_other`).

- New interface text goes through `t()`, from `useT()`. Text with markup (`<b>`, `<kbd>`, a link) uses `<Trans k=… tags={…} />`, never
  `dangerouslySetInnerHTML`.
- English and Vietnamese are complete in every change; any other language may show English until the
  next release. So add the English key and the Vietnamese one in the same change, and no other. `vi` is typed against `en`: a key
  missing or extra fails `tsc`; `src/i18n/messages.test.ts` checks the placeholders and tags match.
  Vietnamese has one plural form, so it gives only `_other`. Any other language is typed with
  `PartialTranslation`: a missing key passes, an unknown one does not.
- The names of the app's parts (Terminal, Chat, Files, Changes, Tasks, Panes) come from `common`.
- Dates, times and numbers go through `src/i18n/format.ts` (`Intl` in the locale), never a fixed
  format.
- Check a Vietnamese translation with `check_translation.py` of the `kai:translate` skill.
- `make i18n-status` says what is missing or outdated in each language, by a hash of the English kept with each
  translation. An ordinary change does not touch those hashes; filling a language does
  ([translation-glossary.md](translation-glossary.md)).
- `pwa/scripts/check-i18n.mjs` fails on any text written straight into a file (JSX text, literal
  `aria-label`, `title`, `placeholder`, `alt`, `label`, `desc`). `pnpm --filter termote lint` and the
  `pre-commit` hook run it. A line that is not interface text (a key name, the product's name, a
  key cap) takes an `i18n-ignore` comment saying why.
- Unit tests and E2E run in English (`navigator.languages` is `en-US` in jsdom, Playwright sets
  `locale: 'en-US'`); `renderWithLocale(ui, 'vi')` from `src/i18n/test-utils.tsx` renders in
  Vietnamese.

`src/i18n/languages.ts` has a row per language (its name, the prefix of its website pages and docs, the
colon and the gap between sentences where the code joins two texts, what Excalidraw and the alert webhook call
it) and `LOCALES`, the offered ones. Nothing else names a language: read the row instead of testing for `vi`. To add one:

1. Write its area files and `src/i18n/messages/<locale>/index.ts`, which imports and spreads them (as `vi`'s does)
   in a default export with `satisfies PartialTranslation<Messages>`, and its row. Keep no text in `index.ts`
   itself: `make i18n-status` reads the area files it puts together. It is now a chunk of its own
   (`assets/i18n/`), which nobody downloads before picking it.
2. Try it with `VITE_I18N_PREVIEW=<locale>` on `pnpm dev` or `pnpm build`, which offers it in that
   build alone. CI refuses a release build made with the flag.
3. Add its words to `TEXT` in `public/notify-sw.js` (the worker words a push with no page open) and write
   `desktop/internal/core/texts/<locale>.json`. Both may lack texts, which show in English, and may come before
   the language is offered. In the desktop file a text may take its arguments in another order (`%[2]s`), and
   holds the tags, `<code>` contents and addresses of its English and no others: `texts_test.go` checks it. Its
   marks where the code joins texts are a row of `languageMarks` in `desktop/internal/core/text_marks.go`, if they are not
   English's. A development build of the desktop app takes any language that has a file.
4. Add it to `LOCALES` to offer it, and to the lists the tests hold equal to it
   (`src/i18n/language-lists.test.ts`): `language` in `server/pwa_settings_schema.json` and `locales` in
   `desktop/internal/core/prefs.go`. The desktop tests (`metadata_languages_test.go`) then ask for its name on
   macOS and in NSIS, and for what the system shows of the app: `CFBundleLocalizations` in
   `desktop/build/darwin/Info.plist`, the setup's texts in `desktop/build/windows/installer.nsi`, `Comment[<locale>]`
   in both `desktop/build/linux/*.desktop`, and the `entry.*` texts of the desktop file above. From then on a
   release waits for its missing and outdated texts: fill and stamp them all first
   ([translation-glossary.md](translation-glossary.md)).

### Website languages

`website/src/locales.mjs` lists the website's languages; read it instead of testing for `vi`. A component takes its
words from `website/src/texts/` with `textsFor(table, lang)`, English where a language has none: strings only, with
`{name}` where a value (`fill`) or an element (`parts`) goes, never HTML and never through `set:html`. To add a language:

1. Write its home, download and theme library pages (`src/content/docs/<prefix>/index.mdx`, `src/pages/<prefix>/`),
   each with a `translation-source:` comment naming the English file and its SHA-256 (`shasum -a 256`), and its words in
   `src/texts/`, in the same change as its row in `locales.mjs`: a page in `src/pages` is live as soon as it is there.
2. Its docs pages need no file: without one they show the English text, point search engines to the English page and
   stay out of the sitemap. Files added later are picked up by themselves.
3. Stamp the words (`node scripts/i18n-status.mjs --stamp <lang> --all`): a row in `locales.mjs` offers the language, so a
   release waits for its late words and pages.
4. Build the site with the demo and run `node scripts/check-site-locales.mjs website/dist .`, as CI does.

### Dialogs

Ask with `ConfirmDialog` (`pwa/src/components/ui/confirm-dialog.tsx`), never `window.confirm`, `alert` or
`prompt`: the desktop app's web view on macOS shows none of them and answers `confirm` "no" at once.
Biome's `noAlert` fails on them. What the desktop app asks before it acts on the computer stays a native
dialog, which a page cannot click ([`security-invariants/desktop.md`](security-invariants/desktop.md)).

## Git Hooks

`pnpm install` at the repo root installs [lefthook](https://github.com/evilmartians/lefthook) hooks
through `scripts/install-git-hooks.mjs` (the root `prepare` script); it skips them when `CI` is set,
with `LEFTHOOK=0`, outside a git worktree, or with `core.hooksPath` set (it warns). It writes the
`pre-commit` and `pre-push` hooks itself (never over a hook that is not lefthook's) instead of
`lefthook install`, and each runs lefthook only while the files that decide what it runs (any
`lefthook*`, `.lefthook*` or `.config/lefthook*`, `scripts/check-gofmt.sh`, `scripts/staged-files.sh`, `pwa/scripts/check-i18n.mjs`, any `dprint.json*` or
`.dprint.json*`, any `biome.json*` or `.biome.json*`, any `.npmrc`, any `pnpm-workspace.yaml`, any `.pnpmfile.*`, any `package.json` or
`pnpm-lock.yaml`, and any tracked `node_modules` or file under one, in any case: `.NPMRC` counts; and any name git quotes: a non-ASCII byte, a `"`, a `\` or a control character)
match `origin/HEAD`, else `origin/main` (never the local `main`, which a pull of a contributor's branch moves; with
neither, the hooks skip); otherwise it names the files, skips without failing the commit or push, and says how to run
the checks by hand. A branch changing any `package.json` or the lockfile therefore runs no hooks: `pnpm exec`
installs first when a workspace package's dependencies changed, running that package's own scripts.
[`lefthook.yml`](../lefthook.yml) holds the commands:

| Hook         | Runs when                        | Checks                                                                                                             |
| ------------ | -------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| `pre-commit` | a matching file is staged        | `biome check` and `check-i18n.mjs` (`pwa/src/**/*.{ts,tsx}`), `gofmt -l` (`server/**/*.go`), dprint (markdown/mdx) |
| `pre-push`   | the pushed commits touch the dir | `tsc --noEmit` (`pwa/**`); `go vet ./...` with `GOOS` linux, windows, darwin, `CGO_ENABLED=0` (`server/**`)        |

- Hooks only check; fix with `pnpm lint`, `gofmt -w` or `make fmt`, then stage again.
- `pre-commit` checks what is staged: lefthook sets unstaged changes aside while it runs.
- A `pre-commit` command gets its files from `scripts/staged-files.sh --glob <pathspec>`, never from
  `{staged_files}`: lefthook on Windows passes `run` to `sh -c` in double quotes without escaping, and
  a staged name holding a `'` would end them and run as shell code. On Windows, and wherever `uname`
  fails or prints nothing, it refuses a name holding `& % ^ ! | < > ( )`, which cmd.exe would read in a
  `.cmd` shim that `pnpm exec` or `npx` runs.
- `go test ./...` and the E2E suite stay in CI: minutes long, and they need tmux.
- Skip once with `LEFTHOOK=0 git commit ...` (or `git push`), or `--no-verify`.
- `pre-push` picks its commands from the files the pushed commits change, but checks the working
  tree: uncommitted changes count, and a push that only deletes files runs nothing.
- Git worktrees share one hooks directory, so the hooks apply to every worktree of the clone; in a
  worktree without `pnpm install` the hook prints `lefthook is not installed here` and checks nothing.

## Go Standards

File layout is flat `package main` in `server/`: server code (`serve.go`, `guard.go`,
`mux*.go`, `stream.go`, `pty_*.go`) and CLI code (`cli*.go`) share the package and its build
tags (`cli_unix.go`/`cli_windows.go`, `pty_unix.go`/`pty_linux.go`/`pty_bsd.go`/`pty_windows.go`).

### File Naming

- **snake_case** for Go files: `serve_test.go`, `integration_test.go`
- Test files: `*_test.go`
- Server files group by concern (`mux_tmux.go`, `mux_herdr.go`); CLI files by subcommand
  (`cli_start.go`, `cli_container.go`, `cli_update.go`, `cli_logs.go`, ...)
- Build tags split OS-specific code: `//go:build !windows` / `//go:build windows`

### CLI Conventions

The CLI carries every external dependency (process runner, HTTP client, clock-like state) in
a `*cli` struct (see `server/cli.go`) so tests can substitute fakes instead of touching the
real filesystem, network or OS processes:

- A subcommand is a `c.cmd*(args []string) error` method; `runCLI` maps a returned
  `*exitError` to a process exit code, anything else to exit 1
- Flags use the standard library `flag` package only (no third-party CLI/TUI library); a
  repeatable flag like `--allow-host` implements `flag.Value` (see `stringList`)
- User-facing output goes through `c.infof`/`c.warnf`/`c.errorf` (`[INFO]`/`[WARN]`/`[ERROR]`
  lines), with ANSI color only when stdout is a terminal. The fields of a report (`termote status`'s
  `Version: ...`) and a command's data (lists, JSON, a link) go to `c.out` without a prefix
- A change to the install layout (`server/install_layout.go`) or the saved config format
  (`server/cli_config.go`) needs a test that a real saved install and config still `update`
  and `start` correctly — see the installer's own test suite (`tests/test-install.sh`/`.ps1`)

### Server Security

- **Input validation**: pane/tab/group IDs and request bodies are size-limited (see
  `maxJSONBody`, `maxKeysLen` in `mux.go`)
- **HTTP methods**: enforced per route (`requireMethod`), wrong method gets a JSON 405
- **Constant-time comparison**: password verification uses `subtle.ConstantTimeCompare`
- **Request guards**: every `/api/` route passes through the Host allowlist and, for write
  methods, the Origin/`Sec-Fetch-Site`/Content-Type guard — see `guard.go` and
  [`system-architecture.md`](system-architecture.md#security-model)

### Testing

**Go:**

```bash
go test ./...              # Unit + integration tests
go test ./... -cover       # With coverage
```

CI runs `go test ./...` on Ubuntu, macOS and Windows (see `.github/workflows/ci.yml`). On Windows it splits the
server package's tests over three jobs with `TERMOTE_TEST_SHARD=<shard>/<total>` (`server/test_shard_test.go`).
To run one of its shards: `TERMOTE_TEST_SHARD=2/3 go test .`.

**PWA:**

```bash
pnpm test                         # Run all Vitest unit tests
pnpm test:e2e                     # Run Playwright e2e tests (TERMOTE_PASS or TERMOTE_NO_AUTH=true)
pnpm test:e2e:ui                  # Run e2e tests with UI debugger
```

The E2E specs run against a throwaway server with no saved config, started with `TERMOTE_PASS` (or
`TERMOTE_NO_AUTH=true`) in its environment; `pwa/playwright.config.ts` stops without either, since Termote
keeps only a hash of a saved password.

### Error Handling

- Return JSON errors with `jsonError(w, msg, code)`
- Validate all user inputs before passing to `exec.Command`
- Handle JSON decode errors explicitly (`decodeJSON` in `mux.go`): its limit covers the whole body, one JSON
  value with nothing after it but whitespace (`decodeJSONMax` answers 400 otherwise)

## Shell Script Standards

Two separate pairs of scripts, not one:

- **`scripts/install.sh`/`install.ps1`** are the release installers (curl|sh / irm|iex): they
  detect OS/arch, download the versioned archive for it, verify its `.sha256` (mandatory, no
  way to skip), lay it out under the versioned install root and print `termote start`. They
  never start the server and hold no `start`/`update`/service logic — that all lives in Go
  (`server/cli*.go`, see above).
- **`scripts/termote.sh`/`termote.ps1`** are checkout-only dev shims: they build the PWA if
  missing, rebuild `server/termote-dev[.exe]` when a Go source or the PWA build is newer than
  the start of its last build, then `exec` it with the same arguments. They never run an installed release, and flags use the
  same Go syntax on every OS (no `-Flag`-to-`--flag` mapping needed in 1.0).

Both use `$(uname)`/`$(uname -m)` for OS/arch detection on Unix, and `CDPATH= cd -P` plus a
manual `readlink` loop to resolve their own directory through a symlink.

### Shell Testing

```bash
make test-cli      # tests/test-termote.sh (dev shim behavior)
make test-install   # tests/test-install.sh (install.sh, fake curl)
make test-git-hooks # tests/test-git-hooks.sh (git hooks installer and hooks, fake lefthook)
make test-spec-refs # tests/test-check-spec-refs.sh (the check of docs/features' code references)
```

Test patterns: fake `termote`/`curl` executables, capture output with command substitution,
assert on the archive/checksum requested and the argument list passed through.
