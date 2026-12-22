---
title: "Interface language"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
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

| Entry point                                                 | Who                                                                 | Note                                                                                                                                           |
| ----------------------------------------------------------- | ------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| Settings → Appearance → Language: Auto, English, Tiếng Việt | Any user                                                            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                                                          |
| EN / VI switch on the welcome screen                        | First visit, or when reopened                                       | Sets the same setting; offers no Auto (`pwa/src/components/welcome-sheet.tsx#language`, `pwa/src/components/welcome-host.tsx#OpenWelcomeHost`) |
| Banner "Termote is now in Vietnamese…"                      | A browser that saved Vietnamese before the whole app was translated | `pwa/src/App.tsx#LanguageNotice`                                                                                                               |
| `node scripts/check-i18n.mjs` (in `pwa/`)                   | Developers, CI                                                      | Run by `pnpm lint` / `lint:ci` and the pre-commit hook (`pwa/package.json`, `lefthook.yml`, `.github/workflows/ci.yml`)                        |

## Behaviour

### Picking the language

- The setting holds `auto`, `en` or `vi`; the default is `auto`, and an unknown saved value reads as
  `auto` (`pwa/src/i18n/index.ts#LanguageSetting`, `#LANGUAGE_SETTINGS`, `#resolveLanguage`,
  `pwa/src/hooks/use-settings.ts#language`).
- Auto picks Vietnamese when the browser's first language starts with `vi`, English otherwise. Only
  the first language counts (`pwa/src/i18n/index.ts#detectLocale`, `#browserLanguages`).
- There are two resolved languages: one for the welcome screen and the tour, one for the rest of the
  app. The app uses the picked language only when the whole app speaks it, else English. Today both
  English and Vietnamese are full app languages, so the two are always the same
  (`pwa/src/i18n/index.ts#LOCALES`, `#Locale`, `#APP_LOCALES`, `#Locales`, `#resolveLocales`).
- On every change the page's `lang` attribute follows the app's language
  (`pwa/src/i18n/i18n-context.tsx#I18nProvider`).
- The language is also kept for push notifications: in Cache Storage for the service worker, or sent
  to the desktop app. Where Cache Storage is missing or refused, notifications stay in English
  (`pwa/src/i18n/i18n-context.tsx#I18nProvider`, `pwa/src/utils/notify-locale.ts#LOCALE_CACHE`,
  `#LOCALE_URL`, `#keepNotifyLocale`).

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
  (`pwa/src/i18n/translate.ts#createT`, `pwa/src/i18n/i18n-context.tsx#en`, `#vi`).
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

### What keeps the two catalogs level

- The Vietnamese catalog is typed against the English one with `satisfies Translation<Messages>`: a
  missing key fails the type check (`pwa/src/i18n/messages/vi/index.ts#vi`,
  `pwa/src/i18n/messages/types.ts#Translation`). Whether `tsc` also rejects an extra key brought in
  by a spread was not tried; an extra key fails the placeholder test below, since its English source
  is missing (`pwa/src/i18n/messages.test.ts`).
- Unit tests check that every Vietnamese message has the English placeholders and tags, that every
  English key is translated, and that every key has an area prefix (`area.name`); the prefix is not
  compared with the catalog file's area (`pwa/src/i18n/messages.test.ts`).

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

| Role                           | May                                                | May not |
| ------------------------------ | -------------------------------------------------- | ------- |
| Any device, view-only included | Pick the language for its own browser              | —       |
| Developer                      | Bypass `check-i18n` on one line with `i18n-ignore` | —       |

## Validation and messages

- Setting values: `auto`, `en`, `vi` only (`pwa/src/i18n/index.ts#resolveLanguage`).
- Labels: `settings.language`, `settings.languageDesc`, `settings.languageAuto`
  (`pwa/src/i18n/messages/en/settings.ts#settings.language`, `#settings.languageDesc`,
  `#settings.languageAuto`), `welcome.language`
  (`pwa/src/i18n/messages/en/welcome.ts#welcome.language`),
  `shell.languageNotice.body|english|dismiss`
  (`pwa/src/i18n/messages/en/shell.ts#shell.languageNotice.english`,
  `#shell.languageNotice.dismiss`).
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
- A new language would first cover only the welcome screen and the tour, and join the whole app once
  every area is translated (`pwa/src/i18n/index.ts#LOCALES`, `#Locale`, `#APP_LOCALES`).

## Open questions

1. `docs/code-standards.md#interface-text-i18n` lists eleven message areas; the catalogs hold
   fourteen: `desktop`, `jobs` and `worktree-setup` are not in the list
   (`pwa/src/i18n/messages/en/index.ts`). Should the standard be updated? — Lam Ngoc Khuong
2. An import or an applied agent proposal that brings `language: vi` shows the language banner once
   in that browser: they write through `writeSettingsPatch`, and only a pick in the UI
   (`updateSetting`) marks the banner seen (`pwa/src/utils/settings-registry.ts#applySettings`,
   `pwa/src/hooks/use-settings.ts#writeSettingsPatch`, `#updateSetting`, `pwa/src/App.tsx#App`). Is
   that intended? — Lam Ngoc Khuong
