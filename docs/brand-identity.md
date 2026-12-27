# Termote brand identity

## Intent

Termote gives a developer a quiet, continuous presence beside a terminal running elsewhere. The identity expresses that watchfulness without illustrating a terminal window, a network diagram, or an AI agent.

The brand line is: **Your Terminal, Anywhere.**

## Core metaphor: Prompt Owl

The mark is an abstract, geometric owl face. Its two eyes are terminal prompts: `> <`. This makes the command line part of the symbol rather than a decorative reference.

The owl signals observation, intelligence, night-time developer culture and near-silent operation. It is not a mascot. The desired read is technical symbol first, owl second, terminal connection third.

## Canonical assets

The editable brand source of truth is [assets/branding/termote](../assets/branding/termote/README.md):

- Use [`logo/horizontal-lockup.svg`](../assets/branding/termote/logo/horizontal-lockup.svg) for product headers, GitHub and documentation.
- Use [`logo/symbol.svg`](../assets/branding/termote/logo/symbol.svg) where Termote is already identifiable.
- Use the appropriate asset under [`icons/`](../assets/branding/termote/icons/) or [`variants/`](../assets/branding/termote/variants/) for platform and colour-context needs.

The PWA, the website and the README consume derived copies. They are deployment assets, not the editable brand source.

## Derived assets

Edit a source under `assets/branding/termote/`, then run `make brand-assets`
([`scripts/build-brand-assets.sh`](../scripts/build-brand-assets.sh); needs `rsvg-convert` and ImageMagick) and commit what it writes. A second run leaves no diff.

| Source                          | Output                                                                                                |
| ------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `icons/favicon.svg`             | `pwa/public/favicon.svg`, `pwa/public/favicon.ico` (16, 32, 48), `website/public/favicon.svg`         |
| `icons/app-icon-dark.svg`       | `pwa/public/pwa-192x192.png`, `pwa/public/pwa-512x512.png` (manifest `any`)                           |
| `icons/app-icon-maskable.svg`   | `pwa/public/pwa-maskable-512x512.png` (manifest `maskable`), `apple-touch-icon.png` (PWA and website) |
| `icons/app-icon-monochrome.svg` | `pwa/public/pwa-monochrome-512x512.png` (manifest `monochrome`)                                       |
| `icons/notification-badge.svg`  | `pwa/public/badge-96x96.png` (notification `badge`)                                                   |
| `icons/menu-bar-icon.svg`       | `desktop/build/darwin/menu-bar-icon.png` (the desktop app's status icon on macOS, a template)         |
| `logo/symbol-knockout.svg`      | `website/src/assets/brand/symbol-{light,dark}.svg`, `symbol-blink-{light,dark}.svg` (hero, blinking)  |
| `social/banner-github.svg`      | `social/banner-github.png`, `website/public/og-image.png`                                             |

Some copies are inline rather than generated, and a test holds each to the source path:
`pwa/src/components/brand-mark.tsx` (sidebar, header and About) and `server/brand.go` (the `/login`
and `/pair` pages and their favicon, served before sign-in while every icon file sits behind it).
The website header draws the owl inline too, read from `symbol-light.svg` at build time by
`website/src/components/SiteTitle.astro`.

The interactive menu (`termote` with no command) draws the filled owl in Code Page 437 blocks
(`menuOwl` in `server/cli_menu.go`), scaled down to 30 columns and 14 rows: half blocks keep the
silhouette sharp and the shades `░▒▓` keep the `> <` eyes and the beak readable at that size. A
test holds it symmetric. Only the menu shows it;
`help`, `status`, `version` and `panel` stay plain for scripts, agents and the QR code.

Wherever the owl blinks (About, `/login`, `/pair` and the website hero on their own; the sidebar,
the app header and the website header when pointed at), the path is cut at each `Z` into the face,
the two eyes and the beak; the eyes are cut out through a mask and squash on their centre line, and
reduced motion stops it. The tests above hold the cut pieces to the source, and the generator and
`SiteTitle.astro` refuse a path that is not exactly those four pieces.

The README shows `social/banner-readme-light.svg` or `-dark.svg` through `<picture>`. GitHub's
social preview is uploaded by hand: Settings → Social preview → `social/banner-github.png`.

Banners and other non-runtime images stay out of `pwa/public/`: everything there is precached by
the service worker and embedded in the binary.

## Visual rules

- Prefer the monochrome mark: ink `#101316` on white, or white on ink.
- Keep the `> <` eye geometry intact and keep enough empty space that the silhouette reads at a glance.
- Preserve the supplied title-case wordmark: `Termote`. Wordmark and tagline are outlined paths from Inter (Bold for the wordmark, Regular for the tagline; SIL Open Font License), so they render the same everywhere without a font.
- Use the tagline only with lockups that have sufficient room; it is not part of the standalone symbol or favicon.

## Do not

- Add circular eyes, feathers, wings, outlines, shadows, gradients or a badge/container around the symbol.
- Turn the owl into a cartoon, realistic bird, esports mascot, cat or fox silhouette.
- Recolour each eye independently or replace the prompt eyes with generic terminal/window icons.
- Stretch, rotate or redraw the silhouette.
