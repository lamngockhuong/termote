# Contributing to Termote

## Getting Started

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
make container-up   # or: make start (native, through the dev shim)
```

## Development Setup

### Prerequisites

- Node.js 22.22+ or 24.15+
- pnpm
- Go 1.27.5+ (an older Go downloads it when `GOTOOLCHAIN` is `auto`, the default)
- Docker (optional)

### Workspace Setup

This repo is a **pnpm workspace** (`pwa` + `website`) with a single root `pnpm-lock.yaml`.
Install everything once from the repo root:

```bash
pnpm install      # Installs all workspace packages and the git hooks (lefthook)
```

### PWA Development

```bash
# From repo root (workspace-aware):
pnpm --filter termote dev   # Dev server at http://localhost:5173
pnpm --filter termote build

# Or from the package directory:
cd pwa
pnpm dev          # Dev server at http://localhost:5173
pnpm tsc --noEmit # Type check
pnpm lint         # Biome
```

### Website Development

```bash
pnpm --filter @termote/website dev    # Docs site
pnpm --filter @termote/website build
make llms                             # On the release pull request: regenerate website/llms-full.txt and llms-small.txt
```

The site serves `llms-full.txt` and `llms-small.txt` from the files committed in the release tag. A docs pull
request leaves them as they are; on release-please's pull request, run `make llms` and commit both files just
before merging it (CI fails there while they differ from the build, and release-please rewrites its branch
whenever `main` moves, so run it again after that). The whole order: [Releasing](#releasing).

### Server Development

```bash
cd server
go build -o termote-dev .
./termote-dev serve  # Runs on :7680 (no saved config: reads TERMOTE_* env vars)
```

### Desktop App Development

The desktop app (`desktop/`, Wails v3) needs Xcode command line tools on macOS, GTK 4 with WebKitGTK 6.0 on
Linux, and WebView2 on Windows ([`desktop/README.md`](desktop/README.md#system-libraries)).

```bash
make build-desktop           # macOS, Linux: development build, desktop/termote-desktop
make build-desktop-windows   # Windows, from WSL: development build, desktop/termote-desktop.exe
make test-desktop            # go test ./... in desktop/
make desktop-dev-app         # macOS only: that build as "Termote Dev" in ~/Applications, with notifications
```

Quit the installed app before trying a development build: they share a config folder. Which server CLI the
build runs (on each OS), and why macOS needs the bundle for notifications:
[`desktop/README.md`](desktop/README.md#build-and-test).

## Code Standards

- **File naming**: kebab-case (`keyboard-toolbar.tsx`)
- **Hooks**: Prefix with `use-` (`use-gestures.ts`)
- **Components**: Functional components with TypeScript
- **Styling**: TailwindCSS utilities

See [docs/code-standards.md](docs/code-standards.md) for details.

## Formatting

```bash
make fmt         # Format markdown/mdx files
make fmt-check   # Check formatting (CI)
```

The git hooks check formatting, lint and types before a commit or a push (see
[docs/code-standards.md](docs/code-standards.md#git-hooks)). Skip them once with `LEFTHOOK=0` or
`--no-verify`.

The hooks run only while the branch checked out has the hook files of `origin/HEAD`, else `origin/main`
(the lefthook config, `scripts/check-gofmt.sh`, `scripts/staged-files.sh`, the dprint, npm and pnpm config, every
`package.json` and `pnpm-lock.yaml`, anything tracked under `node_modules`; the full list is in
[docs/code-standards.md](docs/code-standards.md#git-hooks)): on a branch that changed one, they name it and
skip, so a contributor's branch does not run its own hook code at your next commit or push. Read
that diff before running the checks by hand (`pnpm exec lefthook run --no-auto-install pre-commit`;
without `--no-auto-install` lefthook rewrites these hooks with its own). A clone set up
before 2.2.0 still has the hooks `lefthook install` wrote, which run any branch's hook files: run
`pnpm install` once, with `main` checked out (on another branch it runs that branch's scripts), to
replace them (`.git/hooks/pre-commit` then has a line naming
`scripts/install-git-hooks.mjs`). `pnpm install`
on a branch still runs that branch's scripts, of every workspace package and of what its lockfile
fetches: on a branch you do not trust, read its diff of every `package.json`, `pnpm-lock.yaml`, the npm
and pnpm config and `scripts/` first.

**MDX Caveat:** When editing MDX files with Astro components (`<Steps>`, `<Tabs>`), ensure closing tags are NOT indented:

```mdx
<Steps>
1. Step one
2. Step two

</Steps>   <!-- Correct: at line start -->
```

Indented closing tags break the build.

## Testing

```bash
make test              # All tests: go test, dev shim, install.sh, entrypoints
make test-go           # go test ./... in server/
make test-cli          # tests/test-termote.sh (dev shim behavior)
make test-install      # tests/test-install.sh (install.sh, fake curl)
make test-entrypoints  # Docker entrypoint tests

# E2E: a server of its own (HOME and XDG dirs, no saved config: serve
# ignores TERMOTE_* once one exists), started with TERMOTE_PASS or
# TERMOTE_NO_AUTH=1, which the specs read too
pnpm --filter termote test:e2e
```

## Commit Messages

Use [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add new gesture support
fix: resolve WebSocket reconnection issue
docs: update deployment guide
refactor: simplify session management
test: add e2e tests for sidebar
chore: update dependencies
```

## Pull Request Process

1. Fork and create feature branch from `main`
2. Make changes with tests
3. Run `make test` and `pnpm tsc --noEmit`
4. Submit PR with clear description

### PR Checklist

- [ ] Code follows project conventions
- [ ] Tests pass locally
- [ ] TypeScript compiles without errors
- [ ] Commit messages follow conventional format
- [ ] Documentation updated if needed

## Releasing

For the maintainer, in this order; what happens after the merge is in
[docs/release-guide.md](docs/release-guide.md).

1. On `main`, run `make i18n-status`. Nothing but Vietnamese may be missing, outdated or unstamped in an offered
   language, and nothing broken in any.
2. Fill what is left in a pull request to `main` and merge it
   ([docs/translation-glossary.md](docs/translation-glossary.md#fill-a-language)). Never on the release branch:
   release-please rewrites it.
3. Wait until release-please has refreshed its pull request (its commit is newer than that merge). It does so on
   every push to `main`, so merge nothing else until the release is out.
4. On the release branch, run `make llms` and commit `website/llms-full.txt` and `website/llms-small.txt`: the one
   commit that goes there. A later push to `main` drops it.
5. Approve the CI run of that commit if GitHub asks for it, and wait for `Check Website`. It fails on late
   translations first, before it compares the llms files.
6. Merge. `release.yml` checks the translations of the tagged commit again before it builds anything. If that
   fails, nothing was published: fill on `main`, delete the draft release and release a new patch version.

## Project Structure

```
termote/
├── pwa/           # React PWA frontend
├── server/        # Go server + CLI (PWA + terminal stream + API + auth)
├── desktop/       # Desktop app (Wails v3), reaches the server through `termote desktop-link`
├── scripts/       # Shell scripts
├── tests/         # Test suite
└── docs/          # Documentation
```

## Reporting Issues

- Use GitHub Issues
- Include: OS, browser, deployment mode
- Provide steps to reproduce
- Attach logs if applicable

## License

By contributing, you agree that your contributions will be licensed under MIT.
