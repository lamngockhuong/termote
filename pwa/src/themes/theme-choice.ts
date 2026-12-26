// The colour themes chosen in this browser, one for the light mode and one
// for the dark: the settings lightTheme and darkTheme.
import type { UiAccent } from '../ui-style'
import { BUILTIN_THEMES } from './builtin-themes'
import {
  type DerivedTheme,
  deriveTheme,
  previewTheme,
  type ThemeMode,
  type ThemePreview,
  type ThemeSide,
} from './derive-theme'

// No theme: the UI style's own colours
export const AUTO_THEME = 'auto'

// 'auto', a built-in theme's id, or custom:<id> for one of the user's own
// (server/pwa_settings.go has the same form for the last)
export type ThemeChoice = string
const THEME_CHOICE = /^(custom:)?[a-z0-9-]{1,40}$/

// A saved choice, kept whenever it has the form of one, known here or not: a
// newer version or another tab may have saved it, and it is theirs to lose.
export function resolveThemeChoice(value: unknown): ThemeChoice {
  return typeof value === 'string' && THEME_CHOICE.test(value)
    ? value
    : AUTO_THEME
}

const builtin = (choice: ThemeChoice, mode: ThemeMode) =>
  BUILTIN_THEMES.find((t) => t.id === choice && t.mode === mode)

// Whether a choice may be saved for that mode: what the server checks too,
// which does not know the user's own themes
export function validThemeChoice(choice: ThemeChoice, mode: ThemeMode) {
  return (
    choice === AUTO_THEME ||
    choice.startsWith('custom:') ||
    !!builtin(choice, mode)
  )
}

// The name of a chosen theme, or undefined when there is none here
export function themeName(
  choice: ThemeChoice,
  mode: ThemeMode,
): string | undefined {
  return builtin(choice, mode)?.name
}

// A theme as Settings offers it
export interface ThemeOption {
  choice: ThemeChoice
  name: string
  preview: ThemePreview
}

// The themes to choose from for a mode. Made once: Settings draws them on
// every change.
const options = new Map<ThemeMode, readonly ThemeOption[]>()
export function themeOptions(mode: ThemeMode): readonly ThemeOption[] {
  let list = options.get(mode)
  if (!list) {
    list = BUILTIN_THEMES.filter((t) => t.mode === mode).map((t) => ({
      choice: t.id,
      name: t.name,
      preview: previewTheme(t.side, mode),
    }))
    options.set(mode, list)
  }
  return list
}

// The accent a chosen theme has of its own, or undefined when there is none
// here
export function themeAccent(
  choice: ThemeChoice,
  mode: ThemeMode,
): string | undefined {
  return themeOptions(mode).find((o) => o.choice === choice)?.preview.accent
}

// By palette, so by its colours and never by the theme's id: a theme whose
// colours change comes with a new palette object, and every effect that
// depends on what this returns runs again. The same palette and accent always
// give the same object.
const derived = new WeakMap<ThemeSide, Map<UiAccent, DerivedTheme>>()

// Every colour of the chosen theme, or undefined for 'auto' and for a theme
// that is not here or is of the other mode
export function chosenTheme(
  choice: ThemeChoice,
  mode: ThemeMode,
  accent: UiAccent,
): DerivedTheme | undefined {
  const side = builtin(choice, mode)?.side
  if (!side) return undefined
  let byAccent = derived.get(side)
  if (!byAccent) {
    byAccent = new Map()
    derived.set(side, byAccent)
  }
  let theme = byAccent.get(accent)
  if (!theme) {
    theme = deriveTheme(side, mode, accent)
    byAccent.set(accent, theme)
  }
  return theme
}
