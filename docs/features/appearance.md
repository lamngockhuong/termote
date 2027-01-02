---
title: "Appearance"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-26
---

# Appearance

Appearance covers how Termote looks on one browser: the colour mode (light, dark or following the
system), a colour theme for each mode, the interface style (Neutral, Terminal or Native) and its accent colour, the terminal's font
and font size, the icon font Termote ships for prompt themes, and how the page fits a phone with a
notch or a home-screen app on iOS. Each choice applies at once and stays with that browser.

Related: [settings.md](settings.md), [interface-language.md](interface-language.md),
[gestures.md](gestures.md), [terminal-stream.md](terminal-stream.md),
[settings-export-and-proposals.md](settings-export-and-proposals.md),
[virtual-keyboard.md](virtual-keyboard.md).

## Where it is reached

| Entry point                                                                                                      | Who                    | Note                                                                                                                                                                                                                    |
| ---------------------------------------------------------------------------------------------------------------- | ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Settings → Appearance: Interface style, Color mode, Light theme, Dark theme, Your themes, Accent color, Language | Any user               | `pwa/src/components/settings-modal.tsx#StylePreview`, `pwa/src/components/theme-picker.tsx#ThemePicker`, `pwa/src/components/your-themes.tsx#YourThemes`; Language is in [interface-language.md](interface-language.md) |
| Command palette: Color mode light, dark, follow the system; found by "theme" too                                 | Keyboard users         | `pwa/src/utils/app-commands.ts#theme`, `#allCommands`                                                                                                                                                                   |
| Settings → Terminal → Terminal font                                                                              | Any user               | `pwa/src/components/settings-modal.tsx#TerminalFontRow`                                                                                                                                                                 |
| A− / A+ in the header (desktop) or the More menu (phone)                                                         | Any user               | Shown only on the Terminal view, not while the pane layout view shows (`pwa/src/App.tsx#App`, `pwa/src/components/app-header.tsx#MobileHeader`, `#DesktopHeader`)                                                       |
| Pinch on the terminal; palette font larger/smaller                                                               | Phone; keyboard        | `pwa/src/App.tsx#gestureHandlers`, `pwa/src/utils/app-commands.ts#allCommands`; see [gestures.md](gestures.md)                                                                                                          |
| Agent proposal or settings import                                                                                | Any user, after review | Color mode, themes, style, accent, font and font size can arrive this way; see [settings-export-and-proposals.md](settings-export-and-proposals.md)                                                                     |

## Behaviour

### Colour mode

- Three choices, in this order: Light, Dark, System, picked in Settings right below the style
  (`pwa/src/components/settings-modal.tsx#ThemeRow`). The default is System
  (`pwa/src/contexts/theme-context.tsx#THEMES`).
- System follows the device's `prefers-color-scheme` and changes as soon as the device switches,
  without a reload (`pwa/src/contexts/theme-context.tsx#getSystemTheme`, `#ThemeProvider`).
- The chosen mode is set as a class on the page root before effects run, so the terminal reads the
  right colours (`pwa/src/contexts/theme-context.tsx#ThemeProvider`). An inline script in the page
  sets the same class before the app loads, so the page never flashes the other mode
  (`pwa/index.html`).
- A change made in another tab of the same browser shows at once
  (`pwa/src/contexts/theme-context.tsx#themeListeners`).
- The terminal gets the resolved mode (`pwa/src/App.tsx#App`).

### Colour themes

- Two settings, **Light theme** and **Dark theme**, each offering "Follow style" (the default) and the
  themes of its own mode: 10 light, 14 dark (`pwa/src/themes/builtin-themes.ts#BUILTIN_THEMES`,
  `pwa/src/themes/theme-choice.ts#themeOptions`). A theme changes colours only: the app, the terminal,
  code and Mermaid diagrams.
- Picking one applies at once in its own mode and never changes the other setting, even for a theme
  that has a counterpart there (`pwa/src/components/theme-picker.tsx#ThemeRow`).
- The setting of the mode on screen comes first and says "In use now"; the other says when it shows
  (`pwa/src/components/theme-picker.tsx#ThemePicker`).
- Each card is drawn in the theme's own colours, the first one in the style's
  (`pwa/src/components/theme-picker.tsx#ThemeCard`, `#stylePreview`).
- On a phone the setting of the other mode is folded to its name, the chosen theme and a button that
  opens it. A search in Settings that names it or one of its themes shows it open, in the results and
  in the page they lead to (`pwa/src/components/theme-picker.tsx#ThemeRow`).
- "Sources and licenses" opens the credits Termote serves (`pwa/public/theme-licenses.txt`); the
  desktop app opens them on GitHub (`pwa/src/utils/app-info.ts#APP_INFO`).
- A saved theme that is not known here, or is of the other mode, shows as "Follow style" and stays
  saved (`pwa/src/themes/theme-choice.ts#resolveThemeChoice`, `#themeName`).

### Themes of the user's own

- **Your themes** lists them, with their colours and "in use", and imports one from a file or pasted
  JSON (`pwa/src/components/your-themes.tsx#YourThemes`). They come first under Light theme and Dark
  theme (`pwa/src/themes/theme-choice.ts#themeOptions`).
- Two formats: Termote's (`termote: "theme"`, version 1, a name, `dark`, `light` or both), and one
  Windows Terminal colour scheme, whose colours decide which side it is
  (`pwa/src/themes/parse-theme.ts#parseThemeFile`). A file's unknown keys are ignored.
- A preview comes before anything is saved: each side in the colours the app would use, the 16
  terminal colours, those changed to be readable and those hard to read on a dark background
  (`pwa/src/components/theme-import-dialog.tsx#ThemeImportDialog`,
  `pwa/src/themes/theme-notes.ts#faintColors`, `#fittedColors`).
- **Save and use** saves it and chooses it for the modes it has. A theme of the same name, or the same
  id, is replaced under the id it had, so a mode that uses it keeps it; one the new theme has no
  colours for goes back to "Follow style". The preview warns of both and the button reads
  **Replace and use** (`pwa/src/themes/manage-themes.ts#saveAndUse`,
  `pwa/src/themes/custom-themes.ts#replacedTheme`).
- Export writes one theme as a file; a sample with every field can be downloaded
  (`pwa/src/themes/parse-theme.ts#themeFile`, `pwa/src/themes/sample-theme.ts#SAMPLE_THEME`).
- **More themes** opens the website's theme library in a new tab, in the language of the app; the app
  itself loads nothing from it (`pwa/src/components/your-themes.tsx#YourThemes`, `pwa/src/utils/site-links.ts#sitePageUrl`).
- Where another tab changed what would be replaced or deleted since the question was drawn, nothing is
  written: the preview shows the new state, the delete question closes.
- Delete asks first, and puts the modes that used the theme back to "Follow style"
  (`pwa/src/themes/manage-themes.ts#deleteTheme`).

### Interface style and accent colour

- Three styles: Neutral (default), Terminal and Native. Each has its own design tokens and its own
  accent colour for light and dark (`pwa/src/ui-style.ts#UI_STYLES`). Any style works with any mode.
- Accent colour: **auto** (the default, "follow style") keeps the style's own accent; seven others
  (indigo, blue, teal, green, orange, pink, violet) replace it on every style
  (`pwa/src/ui-style.ts#UI_ACCENTS`). Below the swatches, Settings writes the chosen colour's name,
  for someone who cannot tell the dots apart (`pwa/src/components/settings-modal.tsx#AccentDot`).
- While the mode on screen has a colour theme, **auto** is called "Follow theme" and takes the theme's
  accent; the dot shows the accent of each mode, the style's own where there is no theme. A chosen
  accent wins over the theme's (`pwa/src/components/settings-modal.tsx#AccentDot`,
  `pwa/src/themes/derive-theme.ts#deriveTheme`).
- The style and accent are applied before paint (`pwa/src/App.tsx#App`,
  `pwa/src/ui-style.ts#applyUiStyle`, `#applyUiAccent`), and also by the page's inline script before
  the app loads, with the same rules (`pwa/index.html`).
- After a change of style or mode, the browser's own bar colour (`theme-color`) takes the app's
  background (`pwa/src/App.tsx#App`, `pwa/src/ui-style.ts#syncThemeColor`).

### Terminal font

- A text field. The name is saved when the field loses focus or on Enter, with spaces around it
  trimmed; an unchanged name saves nothing
  (`pwa/src/components/settings-modal.tsx#TerminalFontRow`).
- Several names may be given, separated by commas. Each name is quoted for CSS unless it is already
  quoted or is a generic family such as `monospace`
  (`pwa/src/utils/terminal-font.ts#quoteFamilies`).
- The terminal tries, in order: the names given, then common system monospace fonts, then the
  bundled icon font, then `monospace` (`pwa/src/utils/terminal-font.ts#SYSTEM_MONO`,
  `#terminalFontFamily`). A name that is not installed on the device is skipped by the browser.
- A font change redraws the terminal in the new font
  (`pwa/src/components/terminal-view.tsx#TerminalView`).
- Empty is the default (`pwa/src/hooks/use-settings.ts#terminalFont`). The saved value is kept as
  written; a proposed or imported font has stricter checks (see Validation).

### Bundled Nerd Font icons

- Termote ships `Symbols Nerd Font Mono`, a font holding only the Nerd Font icons, limited by
  `unicode-range` to their code points; every other character keeps the monospace font
  (`pwa/src/index.css`, `pwa/src/utils/terminal-font.ts#SYMBOLS_FONT`).
- The font loads only when the first icon shows. When it, or any web font, finishes loading after
  glyphs were drawn, the terminal redraws them
  (`pwa/src/components/terminal-view.tsx#TerminalView`).

### Terminal font size

- Any whole number from 6 to 24 px; the default is 14. A−/A+, pinch and the palette change it by 2,
  and a proposal or import may set an odd size (`pwa/src/hooks/use-font-size.ts#FONT_SIZE_MIN`,
  `#useFontSize`, `server/pwa_settings_schema.json`). A stored value outside the range, or not a
  whole number, reads as 14 (`server/pwa_settings_schema.json`).
- On a phone the size appears in the More menu with A− and A+ that keep the menu open
  (`pwa/src/components/settings-menu.tsx#MenuGroup`); on desktop A−, the size and A+ sit in the
  header (`pwa/src/components/app-header.tsx#DesktopHeader`).
- The size is not in the Settings screen. It is shared by every terminal of the browser and follows
  a change made in another tab (`pwa/src/hooks/use-font-size.ts#listeners`).

### Phones with a notch and iOS home-screen apps

- The page reaches under the status bar and home indicator (`viewport-fit=cover`), and page zoom is
  off on purpose because the terminal uses pinch for its font size (`pwa/index.html`). An iOS
  home-screen app uses a translucent status bar (`pwa/index.html`).
- The header is padded by the top safe-area inset (`pwa/src/components/app-header.tsx#MobileHeader`,
  `#DesktopHeader`), the key toolbar by the bottom inset
  (`pwa/src/components/keyboard-toolbar.tsx#KeyboardToolbar`), and full-screen Settings on a phone
  by the top inset (`pwa/src/components/settings-modal.tsx#SettingsModal`).
- An installed app takes the whole screen height (`100lvh`), because an iOS home-screen app
  otherwise leaves a bare band under the bottom bars; the page does not scroll or bounce
  (`pwa/src/index.css`).

## Permissions

| Role               | May                                            | May not |
| ------------------ | ---------------------------------------------- | ------- |
| Full-rights device | Change every appearance choice for its browser | —       |
| View-only device   | Same: these are this browser's own choices     | —       |

## Validation and messages

| Value                                | Rule                                                              | Source                                                                                                                                             |
| ------------------------------------ | ----------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Color mode                           | Only `light`, `dark`, `system`; anything else reads as `system`   | `pwa/src/contexts/theme-context.tsx#THEME_VALUES`, `#resolveTheme`                                                                                 |
| Style, accent                        | Only the listed ids; anything else reads as `neutral` / `auto`    | `pwa/src/ui-style.ts#resolveUiStyle`, `#resolveUiAccent`                                                                                           |
| Light theme, dark theme              | `auto` or the form of a theme's id; anything else reads as `auto` | `pwa/src/themes/theme-choice.ts#resolveThemeChoice`                                                                                                |
| A theme of the user's own            | The rules below                                                   | `pwa/src/themes/parse-theme.ts#themeProblem`, `server/pwa_themes.go#checkColorThemes`                                                              |
| Font size                            | Whole number 6–24, else 14                                        | `pwa/src/hooks/use-font-size.ts#resolveFontSize`                                                                                                   |
| Terminal font (proposed or imported) | No spaces around it, at most 200 bytes, no hidden characters      | `pwa/src/hooks/use-settings.ts#TERMINAL_FONT_MAX`, `#resolveTerminalFont`, `#terminalFontProblem`, `pwa/src/utils/settings-registry.ts#checkValue` |

Rules of a theme, the same in the PWA and the server: a file of at most 64 KiB; colours `#rrggbb`;
`background` and `foreground` required; a name of 1 to 40 characters, none hidden; the dark side's
background darker than its text, the light side's lighter; dark text at least 3:1 on its background; a
light background black text reaches 4.5:1 on; at most 12 themes. Each refusal names the field and the
reason (`pwa/src/utils/theme-problem-text.ts#themeProblemText`).

Labels: `settings.style`, `settings.style.neutral|terminal|native`, `settings.accent`,
`shell.menu.theme|light|dark|system`, `settings.lightTheme`, `settings.darkTheme`, `settings.font`, `settings.fontDesc`, `shell.menu.fontSize`
(`pwa/src/i18n/messages/en/settings.ts#settings.styleDesc`, `#settings.fontDesc`,
`pwa/src/i18n/messages/en/shell.ts#shell.menu.fontSize`).

## Data touched

`localStorage` of the browser: `termote-theme` for the mode, `terminal-font-size` for the size, and
`uiStyle`, `uiAccent`, `lightTheme`, `darkTheme` and `terminalFont` inside `termote-settings`
(`pwa/src/contexts/theme-context.tsx#THEME_KEY`, `pwa/src/hooks/use-font-size.ts#FONT_SIZE_KEY`,
`pwa/src/hooks/use-settings.ts#Settings`); `termote-theme-paint` keeps the chosen themes' colours for
the first paint (`pwa/src/themes/apply-theme.ts`). `termote-color-themes` holds the user's own themes,
the colours of the file only, never the derived ones (`pwa/src/themes/custom-themes.ts#CUSTOM_THEMES_KEY`).
Nothing on the server.

## Known limits

- When the device switches between light and dark while keyboard focus is on a theme's card, the two
  settings change places and focus may be lost (`pwa/src/components/theme-picker.tsx#ThemePicker`).
- A terminal font must be installed on the device the browser runs on; a phone usually has none,
  which is why the icon font is bundled (`pwa/src/utils/terminal-font.ts#terminalFontFamily`).
- Font size has no row in Settings; it changes only from the header, the More menu, pinch or the palette.
- Where storage refuses the write, a new mode or size is not kept and does not show; nothing says
  so. Both writes swallow the error and re-read storage
  (`pwa/src/contexts/theme-context.tsx#setStoredTheme`, `#readStoredTheme`,
  `pwa/src/hooks/use-font-size.ts#setStoredFontSize`, `#readStoredFontSize`).
- Where storage is blocked, the inline script stops at its first, unguarded read (`pwa/index.html`),
  so the class, `data-ui-style` and `data-accent` are not set before the first frame. The module
  script still runs: the theme read falls back to system mode inside a try, and the class and style
  are set before paint (`pwa/index.html`, `pwa/src/contexts/theme-context.tsx#readStoredTheme`,
  `#ThemeProvider`). The page loads in system mode and the Neutral style; only the no-flash
  protection is lost. Read from the code, not tried in a browser.

## Open questions

1. The user doc's style table describes Terminal as "monospace labels, small corner radius" and
   Native as "large corner radius" (`website/src/content/docs/usage/settings.mdx#interface-style`);
   the token values behind those words are in `pwa/src/index.css` and were not checked one by one
   here. Should this spec state them? — Lam Ngoc Khuong
