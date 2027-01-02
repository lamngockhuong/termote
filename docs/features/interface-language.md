---
title: "Interface language"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2027-01-02
---

# Interface language

The PWA speaks English or Vietnamese. A person picks one in Settings or on the welcome screen, or
leaves it on **Auto** to follow the browser's language. The choice changes every screen at once,
without a reload, along with dates, times, numbers and the words of push notifications. Every word the
PWA shows lives in a message catalog per language, and a check in the commit hook and in CI refuses
text written straight into the source.

Related: [settings.md](settings.md), [appearance.md](appearance.md),
[welcome-tour.md](welcome-tour.md).

## Where it is reached

| Entry point                                                 | Who                                                                 | Note                                                                                                                                                                                               |
| ----------------------------------------------------------- | ------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Settings → Appearance → Language: Auto, English, Tiếng Việt | Any user                                                            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                                                                                                              |
| EN / VI switch on the welcome screen                        | First visit, or when reopened                                       | Sets the same setting; offers no Auto; each choice is read out by the language's own name (`pwa/src/components/welcome-sheet.tsx#language`, `pwa/src/components/welcome-host.tsx#OpenWelcomeHost`) |
| Banner "Termote is now in Vietnamese…"                      | A browser that saved Vietnamese before the whole app was translated | `pwa/src/App.tsx#LanguageNotice`                                                                                                                                                                   |
| `node scripts/check-i18n.mjs` (in `pwa/`)                   | Developers, CI                                                      | Run by `pnpm lint` / `lint:ci` and the pre-commit hook (`pwa/package.json`, `lefthook.yml`, `.github/workflows/ci.yml`)                                                                            |

## Behaviour

### Picking the language

- The setting holds `auto` or an offered language, today `en` and `vi`; the default is `auto`
  (`pwa/src/i18n/index.ts#LanguageSetting`, `#OFFERED_LOCALES`, `pwa/src/i18n/languages.ts#LOCALES`,
  `pwa/src/hooks/use-settings.ts#language`).
- An unknown saved language, one a newer version offers, reads as `auto`. It stays in the storage
  through every other change of a setting, until a language is picked
  (`pwa/src/i18n/index.ts#resolveLanguage`, `pwa/src/hooks/use-settings.ts#unknownLanguage`,
  `#writeSettings`).
- Auto picks the offered language that has the language and the script of the browser's first
  language, English when none does or the tag is not valid. The script is worked out when the tag
  leaves it out, so `zh-TW` (Traditional) would never pick Simplified Chinese. Only the first language
  counts (`pwa/src/i18n/index.ts#detectLocale`, `#written`, `#browserLanguages`).
- The whole app, the welcome screen and the tour included, is in one language
  (`pwa/src/i18n/i18n-context.tsx#I18nProvider`, `#useT`).
- The page's `lang` attribute follows the language shown
  (`pwa/src/i18n/i18n-context.tsx#I18nProvider`).
- The language is also kept for push notifications: in Cache Storage for the service worker, or sent
  to the desktop app. Where Cache Storage is missing or refused, notifications stay in English
  (`pwa/src/i18n/i18n-context.tsx#I18nProvider`, `pwa/src/utils/notify-locale.ts#LOCALE_CACHE`,
  `#LOCALE_URL`, `#keepNotifyLocale`).
- A link to the docs opens the English page for a language the docs are not written in
  (`pwa/src/utils/site-links.ts#docsPageUrl`, `pwa/src/i18n/languages.ts#LANGUAGES`).

### Loading a language

English and Vietnamese come with the app and show from the first frame. Any other language is a file of
its own, fetched when it is wanted; no such language is offered today.

- Its catalog is fetched once. Until it is there the app stays in the language it shows, then the
  words, the `lang` attribute and the push language change together
  (`pwa/src/i18n/catalogs.ts#loadLocale`, `#LOADERS`, `pwa/src/i18n/i18n-context.tsx#I18nProvider`).
- At start the app waits for it at most 1 second, on the page's own background, then shows in English
  and changes when it comes (`pwa/src/i18n/catalogs.ts#renderWhenReady`, `#FIRST_RENDER_WAIT_MS`). The
  page preloads the catalog of the saved language (`pwa/vite.config.ts#catalogPreload`).
- When it cannot be loaded, the app is in English and a banner says so, with **Try again**; the banner
  of a new version takes its place when there is one. The app never reloads by itself for it, and keeps
  the saved language and the push language. It tries again when the browser is back online and when the
  page is shown again (`pwa/src/components/catalog-notice.tsx#CatalogNotice`,
  `pwa/src/utils/app-update.ts#onPreloadError`, `pwa/src/i18n/catalogs.ts#takeCatalogError`,
  `pwa/src/i18n/i18n-context.tsx#I18nProvider`).
- Another try asks for the file with a query (`?retry=1`): some browsers keep a failed import for as
  long as the page lives and would not ask the network for the same address again. Seen in Chromium 147
  and WebKit 26.0, not in Chromium 156 and WebKit 27.2; Firefox was not tried. The page names the files
  to the app (`pwa/src/i18n/catalogs.ts#importCatalog`, `pwa/vite.config.ts#catalogPreload`).
- The service worker never installs it upfront, and keeps it once fetched, without that query, so a
  picked language works offline (`pwa/vite.config.ts#CATALOG`, `scripts/check-precache.mjs#FORBIDDEN`).

### The one-time banner

- A browser whose saved language is Vietnamese and that has not yet seen the banner shows it under
  the top bar, saying the whole app now speaks Vietnamese, with **Switch to English** and **Got it**
  (`pwa/src/App.tsx#LanguageNotice`, `pwa/src/components/language-notice.tsx#LanguageNotice`).
- Either button ends it for good. Picking any language in Settings or on the welcome screen also
  marks it seen, so a language picked now never brings the banner
  (`pwa/src/hooks/use-settings.ts#updateSetting`).

### How a string is looked up

- Each message has a key named after its area (for example `settings.poll`), stored in one file per
  area and language under `pwa/src/i18n/messages/<locale>/` (`pwa/src/i18n/messages/en/index.ts#en`,
  `#Messages`, `#MessageKey`).
- The lookup takes the key in the picked language; a key that language lacks is read in English; a
  key English lacks too shows the key itself, with a warning in development
  (`pwa/src/i18n/translate.ts#createT`, `pwa/src/i18n/catalogs.ts#tFor`).
- `{name}` placeholders are replaced by the values given; a placeholder with no value stays as
  written (`pwa/src/i18n/translate.ts#interpolate`).
- A `count` value picks the plural form through the language's plural rules, using the key with the
  language's plural suffix (`_one`, `_other` and so on), else `_other`, else the plain key
  (`pwa/src/i18n/translate.ts#lookup`). Vietnamese gives only `_other`
  (`pwa/src/i18n/messages/types.ts#Translation`, `#BaseKey`).
- A message with markup (`<b>`, `<kbd>` and the like) is drawn by a function per tag; an unknown tag
  shows its text alone, and the message is never parsed as HTML (`pwa/src/i18n/trans.tsx#Tags`).
- Dates, times, numbers and relative times ("5 minutes ago") are written with `Intl` in the picked
  language (`pwa/src/i18n/format.ts#formatDateTime`).

### What keeps the catalogs level

- The Vietnamese catalog is typed against the English one with `satisfies Translation<Messages>`: a
  missing key fails the type check (`pwa/src/i18n/messages/vi/index.ts#vi`,
  `pwa/src/i18n/messages/types.ts#Translation`). Whether `tsc` also rejects an extra key brought in
  by a spread was not tried; an extra key fails the placeholder test below, since its English source
  is missing (`pwa/src/i18n/messages.test.ts`).
- Unit tests check that every Vietnamese message has the English placeholders and tags, that every
  English key is translated, and that every key has an area prefix (`area.name`); the prefix is not
  compared with the catalog file's area (`pwa/src/i18n/messages.test.ts`).
- Any other catalog may lack keys, each then shown in English. The type check and the unit tests refuse
  a key English does not have, and other placeholders or tags
  (`pwa/src/i18n/messages/types.ts#PartialTranslation`, `pwa/src/i18n/messages.test.ts`).
- A script says which texts of each language are missing, or were translated from an English text that has
  changed since: the PWA's, the push words, the desktop app's and the website's. A release waits for them in an
  offered language other than English and Vietnamese, and for a broken text in any
  (`scripts/i18n-status.mjs#report`, `#release`, `scripts/i18n-rules.mjs#messageProblems`,
  `.github/workflows/ci.yml`).

### `check-i18n`

- The script reads every `.ts` / `.tsx` file under `pwa/src` that is not a test, a type declaration,
  a message catalog or the test helper, or only the files given (the hook passes the staged ones)
  (`pwa/scripts/check-i18n.mjs#checked`, `#countFiles`).
- It counts as interface text: words between JSX tags on one line, a line of words alone under a
  line that ends a tag, and a literal with words in `aria-label`, `title`, `placeholder`, `alt`,
  `label`, `desc` or `description`. A literal that looks like a message key is not counted
  (`pwa/scripts/check-i18n.mjs#countText`).
- A line containing `i18n-ignore`, or the line under it, is skipped, as are comment lines
  (`pwa/scripts/check-i18n.mjs#countText`).
- On any find it prints each file with its count and exits 1 (`pwa/scripts/check-i18n.mjs#main`).

## Permissions

| Role                           | May                                                                                                                        | May not                                                                |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| Any device, view-only included | Pick the language for its own browser                                                                                      | —                                                                      |
| Developer                      | Bypass `check-i18n` on one line with `i18n-ignore`; offer an unfinished language in a local build with `VITE_I18N_PREVIEW` | Release such a build: CI refuses it (`pwa/vite.config.ts#previewMark`) |

## Validation and messages

- Setting values: `auto`, `en`, `vi` only (`pwa/src/i18n/index.ts#resolveLanguage`). Each language is
  listed by its own name (`pwa/src/i18n/languages.ts#LANGUAGES`).
- Texts the code joins (a name and its description, a list, two sentences) take the marks of the
  language, and Simplified Chinese gets a space where a value meets the other script
  (`pwa/src/i18n/languages.ts#LANGUAGES`, `pwa/src/i18n/translate.ts#interpolate`; in the desktop app
  `desktop/internal/core/text_marks.go#marksOf`, `#formatText`). The
  review sent to an agent stays in English, marks included (`pwa/src/utils/review-message.ts#reviewMessage`).
- Labels: `settings.language`, `settings.languageDesc`, `settings.languageAuto`
  (`pwa/src/i18n/messages/en/settings.ts#settings.language`, `#settings.languageDesc`,
  `#settings.languageAuto`), `welcome.language`
  (`pwa/src/i18n/messages/en/welcome.ts#welcome.language`),
  `shell.languageNotice.body|english|dismiss`
  (`pwa/src/i18n/messages/en/shell.ts#shell.languageNotice.english`,
  `#shell.languageNotice.dismiss`), `shell.catalog.missing|retry|retrying`
  (`pwa/src/i18n/messages/en/shell.ts#shell.catalog.missing`, `#shell.catalog.retry`,
  `#shell.catalog.retrying`).
- `check-i18n` message: `check-i18n: put interface text in src/i18n/messages and read it with t() …`
  (`pwa/scripts/check-i18n.mjs#main`).

## Data touched

`language` and `languageNoticeSeen` in the browser's `termote-settings`
(`pwa/src/hooks/use-settings.ts#Settings.language`, `#Settings.languageNoticeSeen`); the
`termote-prefs` cache entry `/__locale` for the service worker
(`pwa/src/utils/notify-locale.ts#LOCALE_CACHE`).

## Known limits

- Server and CLI messages are English only; this spec covers the PWA.
- Auto reads the browser's languages when the app renders; it does not listen for a later change of
  the browser's language (`pwa/src/i18n/i18n-context.tsx#I18nProvider`).
- A catalog that failed to load because the server was unreachable, with the device itself online, is
  tried again by itself only when the page is shown again (`pwa/src/i18n/i18n-context.tsx#I18nProvider`).
- After an update a language other than English and Vietnamese needs the network once: the new
  version's catalog is not installed with it (`pwa/vite.config.ts#CATALOG`).

## Open questions

1. An import or an applied agent proposal that brings `language: vi` shows the language banner once
   in that browser: they write through `writeSettingsPatch`, and only a pick in the UI
   (`updateSetting`) marks the banner seen (`pwa/src/utils/settings-registry.ts#applySettings`,
   `pwa/src/hooks/use-settings.ts#writeSettingsPatch`, `#updateSetting`, `pwa/src/App.tsx#App`). Is
   that intended? — Lam Ngoc Khuong
