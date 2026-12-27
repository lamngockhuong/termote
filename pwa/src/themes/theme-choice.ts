// The colour themes chosen in this browser, one for the light mode and one
// for the dark: the settings lightTheme and darkTheme.
import type { UiAccent } from '../ui-style'
import { BUILTIN_THEMES } from './builtin-themes'
import {
  type CustomThemes,
  customTheme,
  readCustomThemes,
} from './custom-themes'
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

const CUSTOM = 'custom:'
export const customChoice = (id: string): ThemeChoice => CUSTOM + id
// The id of the user's own theme a choice names
export const customIdOf = (choice: ThemeChoice): string | undefined =>
  choice.startsWith(CUSTOM) ? choice.slice(CUSTOM.length) : undefined

const builtin = (choice: ThemeChoice, mode: ThemeMode) =>
  BUILTIN_THEMES.find((t) => t.id === choice && t.mode === mode)

// The name and colors of a chosen theme, built in or among the user's own;
// none for 'auto', and for a theme that is not there or lacks that mode
function find(
  choice: ThemeChoice,
  mode: ThemeMode,
  themes?: CustomThemes,
): { name: string; side: ThemeSide } | undefined {
  const id = customIdOf(choice)
  if (id === undefined) return builtin(choice, mode)
  const theme = customTheme(id, themes)
  const side = theme?.[mode]
  return side && { name: theme.name, side }
}

// The modes whose choice is one of these themes, as they are to be saved, and
// that it has no colors for: such a choice goes back to the style's. Not
// compared with the theme there is: a save that went through in part has
// replaced it already, with the choice still to reset.
export function modesWithout(
  saved: CustomThemes,
  chosen: Record<'lightTheme' | 'darkTheme', ThemeChoice>,
): ThemeMode[] {
  return (['light', 'dark'] as const).filter((mode) => {
    const id = customIdOf(chosen[`${mode}Theme`])
    const theme = id === undefined ? undefined : customTheme(id, saved)
    return theme && !theme[mode]
  })
}

// Whether a choice may be saved for that mode: what the server checks too,
// which does not know the user's own themes
export function validThemeChoice(choice: ThemeChoice, mode: ThemeMode) {
  return (
    choice === AUTO_THEME ||
    customIdOf(choice) !== undefined ||
    !!builtin(choice, mode)
  )
}

// The name of a chosen theme, or undefined when there is none here (or among
// the given themes of the user's own)
export function themeName(
  choice: ThemeChoice,
  mode: ThemeMode,
  themes?: CustomThemes,
): string | undefined {
  return find(choice, mode, themes)?.name
}

// A theme as Settings offers it
export interface ThemeOption {
  choice: ThemeChoice
  name: string
  preview: ThemePreview
}

const previews = new WeakMap<ThemeSide, ThemePreview>()
export function sidePreview(side: ThemeSide, mode: ThemeMode): ThemePreview {
  let preview = previews.get(side)
  if (!preview) {
    preview = previewTheme(side, mode)
    previews.set(side, preview)
  }
  return preview
}

// The themes to choose from for a mode, the user's own first. Made once for
// the themes there are: Settings draws them on every change.
const options = new Map<
  ThemeMode,
  { themes: CustomThemes; list: readonly ThemeOption[] }
>()
export function themeOptions(mode: ThemeMode): readonly ThemeOption[] {
  const themes = readCustomThemes()
  const made = options.get(mode)
  if (made?.themes === themes) return made.list
  const list = [
    ...Object.entries(themes).flatMap(([id, theme]) => {
      const side = theme[mode]
      return side ? [{ choice: customChoice(id), name: theme.name, side }] : []
    }),
    ...BUILTIN_THEMES.filter((t) => t.mode === mode).map((t) => ({
      choice: t.id,
      name: t.name,
      side: t.side,
    })),
  ].map(({ side, ...option }) => ({
    ...option,
    preview: sidePreview(side, mode),
  }))
  options.set(mode, { themes, list })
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
  const side = find(choice, mode)?.side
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
