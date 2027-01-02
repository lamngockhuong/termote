# Termote Makefile
# Usage: make <target>

.PHONY: help build build-pwa build-api build-desktop build-desktop-pwa build-desktop-windows desktop-dev-app perf desktop-syso test test-desktop test-go test-hc test-cli test-install test-homebrew-formula test-termote-plugins test-entrypoints test-herdr-plugin test-git-hooks test-site-installs test-site-locales test-i18n-status test-spec-refs test-perf check-spec-refs i18n-status i18n-export start container-up container-down uninstall health clean release release-dry fmt fmt-check brand-assets llms claude-chat-tags codex-chat-items

# Default target
help:
	@echo "Termote - Terminal Remote Control"
	@echo ""
	@echo "Build:"
	@echo "  make build          Build PWA and server"
	@echo "  make build-pwa      Build PWA only"
	@echo "  make build-api      Build server (embeds the PWA)"
	@echo "  make build-desktop  Build the desktop app (embeds the PWA's desktop build; see desktop/README.md)"
	@echo "  make desktop-dev-app  macOS only: the desktop app's development build as Termote Dev in ~/Applications"
	@echo "  make desktop-syso   Regenerate the desktop app's Windows resources (icon, manifest)"
	@echo ""
	@echo "Run:"
	@echo "  make start          Start the server as a service (native)"
	@echo "  make container-up   Run the server in a container (docker/podman)"
	@echo ""
	@echo "Test:"
	@echo "  make test              Run all tests"
	@echo "  make test-go           Test server/ (server + CLI) with go test"
	@echo "  make test-hc           Test the hc backend against a real hc (a core of its own per test)"
	@echo "  make test-cli          Test the termote.sh shim"
	@echo "  make test-install      Test the install.sh online installer"
	@echo "  make test-homebrew-formula Test the Homebrew formula generator"
	@echo "  make test-termote-plugins Test the plugin marketplace generator"
	@echo "  make test-entrypoints  Test entrypoint scripts"
	@echo "  make test-herdr-plugin Test the Herdr plugin launcher"
	@echo "  make test-git-hooks    Test the git hooks installer (prepare)"
	@echo "  make test-desktop      Test desktop/ (not part of make test: needs the desktop app's system libraries)"
	@echo ""
	@echo "Release:"
	@echo "  make release        Tag and push new release (VERSION=x.y.z)"
	@echo "  make release-dry    Show what would be released"
	@echo ""
	@echo "Format:"
	@echo "  make fmt            Format markdown/mdx files (dprint)"
	@echo "  make fmt-check      Check markdown/mdx formatting"
	@echo "  make check-spec-refs Check the code references of docs/features"
	@echo ""
	@echo "Translate:"
	@echo "  make i18n-status    What is missing or outdated in each language"
	@echo "  make i18n-export LOCALE=xx  The texts to translate into a language, as JSON"
	@echo ""
	@echo "Brand:"
	@echo "  make brand-assets   Regenerate icons and social images from assets/branding"
	@echo "  make llms           Regenerate website/llms-full.txt and llms-small.txt (after a docs change)"
	@echo ""
	@echo "Measure:"
	@echo "  make perf           RAM and CPU of the desktop app and the PWA in Chrome (macOS, Linux; Windows from WSL)"
	@echo "                      (about 45 min; PERF_ARGS=--real for your own server; docs/performance-measurement.md)"
	@echo ""
	@echo "Other:"
	@echo "  make health         Check service health"
	@echo "  make claude-chat-tags  Check the Chat view knows every Claude Code tag"
	@echo "  make codex-chat-items  Check the Chat view reads every Codex rollout item"
	@echo "  make clean          Stop and remove containers"
	@echo "  make uninstall      Uninstall all"

# Build targets
build: build-pwa build-api

build-pwa:
	@echo "Building PWA..."
	pnpm install --frozen-lockfile --filter termote...
	pnpm --filter termote build

# The PWA is embedded in the binary (server/webui); the copy replaces the old
# build so stale hashed assets are not embedded again.
build-api: build-pwa
	@echo "Building server..."
	find server/webui/dist -mindepth 1 ! -name .gitkeep -delete
	cp -R pwa/dist/. server/webui/dist/
	cd server && CGO_ENABLED=0 go build -ldflags="-s -w" -o termote .

# Not part of `make build`: needs the system libraries in desktop/README.md.
# The PWA's desktop build is embedded (desktop/frontend/pwa), replaced whole.
# Its version stays "dev" (no -X main.versionStamp): a build from source
# never updates itself; scripts/package-desktop.sh sets the release's.
build-desktop: build-desktop-pwa
	cd desktop && go build -ldflags="-s -w" -o termote-desktop .

# macOS: the development build as "Termote Dev" in ~/Applications, opened
# from Spotlight with notifications (scripts/dev/desktop-dev-app.sh)
desktop-dev-app:
	@[ "$$(uname -s)" = Darwin ] || { echo "desktop-dev-app is macOS only: use make build-desktop (Linux) or make build-desktop-windows (Windows, from WSL)" >&2; exit 1; }
	$(MAKE) build-desktop
	scripts/dev/desktop-dev-app.sh

build-desktop-pwa:
	@echo "Building the desktop app..."
	pnpm install --frozen-lockfile --filter termote...
	pnpm --filter termote build:desktop
	find desktop/frontend/pwa -mindepth 1 ! -name .gitkeep -delete
	cp -R pwa/dist-desktop/. desktop/frontend/pwa/

# The Windows app as a development build (DevTools kept, which the
# measurement's TERMOTE_DESKTOP_DEVTOOLS_PORT needs), from WSL: no cgo
build-desktop-windows: build-desktop-pwa
	cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH=$$(go env GOARCH) go build -ldflags="-s -w -H windowsgui" -o termote-desktop.exe .

# RAM and CPU before a release (docs/performance-measurement.md): on macOS, on
# Linux, and from WSL on Windows (the Windows app then), against the fixed demo
# server unless PERF_ARGS has --real
PERF_DESKTOP := $(if $(or $(WSL_DISTRO_NAME),$(wildcard /proc/sys/fs/binfmt_misc/WSLInterop),$(shell grep -i microsoft /proc/version 2>/dev/null)),build-desktop-windows,build-desktop)
perf: build $(PERF_DESKTOP)
	node scripts/perf/measure.mjs $(PERF_ARGS)

# The Windows resources linked into the desktop app (icon, manifest, version),
# committed as desktop/rsrc_windows_*.syso so a plain `go build` has them. Run
# after changing desktop/winres or the icon.
WAILS3 = go run github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
desktop-syso:
	cd desktop && for arch in amd64 arm64; do \
		$(WAILS3) generate syso -arch $$arch -icon build/windows/icon.ico \
			-manifest winres/termote-desktop.exe.manifest -info winres/info.json \
			-out rsrc_windows_$$arch.syso || exit 1; \
	done

# Run targets (through the checkout shim)
start:
	./scripts/termote.sh start

container-up:
	./scripts/termote.sh container up

container-down:
	./scripts/termote.sh container down

# Test targets
test: test-go test-cli test-install test-homebrew-formula test-termote-plugins test-entrypoints test-herdr-plugin test-git-hooks test-site-installs test-site-locales test-i18n-status test-spec-refs test-perf
	@echo ""
	@echo "All tests completed!"

test-go:
	cd server && go test ./...

# Not part of `make test`: the app's package needs the desktop app's system
# libraries. TERMOTE_DESKTOP_TEST_BIN=<a Termote binary> adds the test against
# a real server, started in temporary dirs of its own. The second run checks
# that a release build (-tags production) links Wails without DevTools.
test-desktop:
	cd desktop && go test ./...
	cd desktop && go test -tags production -run 'TestReleaseBuild' . ./internal/core

# Not part of `make test`: needs hc on PATH. Each test starts a core of its
# own in a temporary directory and stops it; your own core is never reached.
test-hc:
	cd server && TERMOTE_TEST_HC=1 go test -race -count=1 -run 'TestHcReal' .

test-cli:
	@chmod +x tests/test-termote.sh
	@./tests/test-termote.sh

test-install:
	@chmod +x tests/test-install.sh
	@./tests/test-install.sh

test-homebrew-formula:
	@chmod +x tests/test-homebrew-formula.sh
	@./tests/test-homebrew-formula.sh

test-termote-plugins:
	@chmod +x tests/test-termote-plugins.sh
	@./tests/test-termote-plugins.sh

test-entrypoints:
	@chmod +x tests/test-entrypoints.sh
	@./tests/test-entrypoints.sh

test-herdr-plugin:
	@chmod +x tests/test-herdr-plugin.sh
	@./tests/test-herdr-plugin.sh

test-git-hooks:
	@chmod +x tests/test-git-hooks.sh
	@./tests/test-git-hooks.sh

test-site-installs:
	@chmod +x tests/test-check-site-installs.sh
	@./tests/test-check-site-installs.sh

test-site-locales:
	@node --test tests/test-check-site-locales.mjs

test-i18n-status:
	@node --test tests/test-i18n-status.mjs

test-spec-refs:
	@chmod +x tests/test-check-spec-refs.sh
	@./tests/test-check-spec-refs.sh

test-perf:
	node --test tests/test-perf-api-name.mjs tests/test-perf-results.mjs

# The code references of docs/features: files and names, no line numbers
check-spec-refs:
	@node scripts/check-spec-refs.mjs

# What is left to translate (docs/translation-glossary.md); needs Node 24.
# i18n-export prints the texts of LOCALE to fill, as JSON.
i18n-status:
	@node scripts/i18n-status.mjs

i18n-export:
	@node scripts/i18n-status.mjs --export "$(LOCALE)"

# Format targets (dprint)
fmt:
	npx --yes dprint@0.60.1 fmt

fmt-check:
	npx --yes dprint@0.60.1 check

# Brand assets (needs rsvg-convert and ImageMagick)
brand-assets:
	@./scripts/build-brand-assets.sh

# The website's llms-full.txt and llms-small.txt, which deploy serves from the
# tag: regenerate them on release-please's pull request, just before merging
# it (CI fails there while they differ). Other pull requests leave them as
# they are.
llms:
	cd website && pnpm build
	cp website/dist/llms-full.txt website/dist/llms-small.txt website/

# Claude Code tags the Chat view would show raw (after a Claude Code update)
claude-chat-tags:
	@./scripts/claude-chat-tags.sh

# Codex rollout items and events the Chat view would not show (after a Codex update)
codex-chat-items:
	@./scripts/codex-chat-items.sh

# Health check
health:
	./scripts/termote.sh health

# Container runtime detection
CONTAINER_RT := $(shell command -v podman 2>/dev/null || command -v docker 2>/dev/null)

# Cleanup
clean:
	$(CONTAINER_RT) compose down 2>/dev/null || true
	$(CONTAINER_RT) stop termote 2>/dev/null || true
	$(CONTAINER_RT) rm termote 2>/dev/null || true
	rm -f docker-compose.override.yml

uninstall:
	./scripts/termote.sh uninstall

# Release targets
release-dry:
	@echo "=== Current version ===" && \
	grep '"version"' pwa/package.json && \
	echo "" && \
	echo "=== Recent tags ===" && \
	(git tag --sort=-version:refname | head -5 || echo "(no tags)") && \
	echo "" && \
	echo "=== Unreleased commits ===" && \
	git --no-pager log $$(git describe --tags --abbrev=0 2>/dev/null || echo "HEAD~10")..HEAD --oneline

release:
	@if [ -z "$(VERSION)" ]; then \
		echo "Usage: make release VERSION=1.2.3"; \
		exit 1; \
	fi
	@git fetch -q origin main && git merge-base --is-ancestor HEAD origin/main || \
		{ echo "HEAD is not on origin/main: release.yml only releases a commit on main"; exit 1; }
	@echo "Creating release v$(VERSION)..."
	git tag -a "v$(VERSION)" -m "Release v$(VERSION)"
	git push origin "v$(VERSION)"
	gh workflow run release.yml --ref main -f version="$(VERSION)"
	@echo ""
	@echo "Release v$(VERSION) triggered!"
	@echo "Monitor: https://github.com/lamngockhuong/termote/actions"
