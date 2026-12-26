// A theme of the user's own: what one may hold, and reading it from a file,
// either Termote's or a Windows Terminal color scheme. The server checks a
// proposed theme by the same rules (checkColorThemes, server/pwa_settings.go);
// both run server/testdata/pwa-settings-cases.json.
import { hiddenChars, trimName } from '../utils/prompt-templates'
import { contrast, luminance } from './color-math'
import { TEXT_CONTRAST } from './contrast-pairs'
import { ANSI_NAMES, type ThemeMode, type ThemeSide } from './derive-theme'

export interface CustomTheme {
  name: string
  dark?: ThemeSide
  light?: ThemeSide
}

// Every color a side may name, the first two required
export const SIDE_FIELDS = [
  'background',
  'foreground',
  'cursorColor',
  'selectionBackground',
  'accent',
  'surface',
  'surfaceRaised',
  'border',
  ...ANSI_NAMES,
] as const satisfies readonly (keyof ThemeSide)[]

export const THEME_NAME_MAX = 40
export const THEME_FILE_MAX_BYTES = 64 * 1024
export const THEME_FILE_VERSION = 1
// The text of a dark side stays as the file has it in the terminal, so it
// must at least show; a light side's is darkened
export const DARK_TEXT_CONTRAST = 3

const COLOR = /^#[0-9a-f]{6}$/i
const MODES = ['dark', 'light'] as const

export type ThemeProblem =
  | {
      code: 'tooLarge' | 'json' | 'format' | 'version' | 'name' | 'noSide'
    }
  // field as the file writes it: "dark.red", or "red" in a flat scheme
  | { code: 'missing' | 'color' | 'unknown'; field: string }
  // The colors are those of the other mode
  | { code: 'side'; mode: ThemeMode }
  // Contrast of the text (dark), of black (light), on the background
  | { code: 'text' | 'ground'; ratio: number }

function isPlainObject(v: unknown): v is Record<string, unknown> {
  return !!v && typeof v === 'object' && !Array.isArray(v)
}

const isColor = (v: unknown): v is string =>
  typeof v === 'string' && COLOR.test(v)

function validName(name: unknown): boolean {
  return (
    typeof name === 'string' &&
    name !== '' &&
    trimName(name) === name &&
    [...name].length <= THEME_NAME_MAX &&
    !hiddenChars(name, false).length
  )
}

const modeOf = (background: string, foreground: string): ThemeMode =>
  luminance(background) < luminance(foreground) ? 'dark' : 'light'

function sideProblem(
  side: Record<string, unknown>,
  mode: ThemeMode,
  prefix: string,
): ThemeProblem | undefined {
  for (const [field, value] of Object.entries(side)) {
    if (!(SIDE_FIELDS as readonly string[]).includes(field))
      return { code: 'unknown', field: prefix + field }
    if (!isColor(value)) return { code: 'color', field: prefix + field }
  }
  for (const field of ['background', 'foreground'])
    if (!Object.hasOwn(side, field))
      return { code: 'missing', field: prefix + field }
  const { background, foreground } = side as unknown as ThemeSide
  if (modeOf(background, foreground) !== mode) return { code: 'side', mode }
  if (mode === 'dark') {
    const ratio = contrast(foreground, background)
    return ratio < DARK_TEXT_CONTRAST ? { code: 'text', ratio } : undefined
  }
  // Text on a light side is black at most: a ground it does not read on
  // would need white text, and then nothing is left for white on a button
  const ratio = contrast('#000000', background)
  return ratio < TEXT_CONTRAST ? { code: 'ground', ratio } : undefined
}

// Why value is not a theme as one is kept, imported with the settings or
// proposed: nothing unknown in it, or undefined when it is one
export function themeProblem(
  value: unknown,
  prefix = (mode: ThemeMode) => `${mode}.`,
): ThemeProblem | undefined {
  if (!isPlainObject(value)) return { code: 'format' }
  for (const field of Object.keys(value))
    if (!['name', ...MODES].includes(field)) return { code: 'unknown', field }
  if (!validName(value.name)) return { code: 'name' }
  if (!MODES.some((mode) => Object.hasOwn(value, mode)))
    return { code: 'noSide' }
  for (const mode of MODES) {
    if (!Object.hasOwn(value, mode)) continue
    const side = value[mode]
    if (!isPlainObject(side)) return { code: 'color', field: mode }
    const problem = sideProblem(side, mode, prefix(mode))
    if (problem) return problem
  }
}

// A value without a problem as the app keeps it: fields in one order, colors
// in lower case, so that equal themes are the same JSON
export function toTheme(value: unknown): CustomTheme {
  const from = value as CustomTheme
  const theme: CustomTheme = { name: from.name }
  for (const mode of MODES) {
    const side = from[mode]
    if (!side) continue
    theme[mode] = Object.fromEntries(
      SIDE_FIELDS.flatMap((f) =>
        Object.hasOwn(side, f) ? [[f, side[f]?.toLowerCase()]] : [],
      ),
    ) as unknown as ThemeSide
  }
  return theme
}

// The colors of an object that a side may name; the rest is left out
const knownColors = (from: Record<string, unknown>) =>
  Object.fromEntries(
    SIDE_FIELDS.flatMap((f) => (Object.hasOwn(from, f) ? [[f, from[f]]] : [])),
  )

type Parsed = { theme: CustomTheme } | { problem: ThemeProblem }

function checked(
  candidate: Record<string, unknown>,
  prefix?: (mode: ThemeMode) => string,
): Parsed {
  if (typeof candidate.name === 'string')
    candidate.name = trimName(candidate.name)
  const problem = themeProblem(candidate, prefix)
  return problem ? { problem } : { theme: toTheme(candidate) }
}

// The theme in a file's text, or why there is none. Keys it does not know
// are left out: a Windows Terminal scheme may have more.
export function parseThemeFile(text: string): Parsed {
  if (new TextEncoder().encode(text).length > THEME_FILE_MAX_BYTES)
    return { problem: { code: 'tooLarge' } }
  let data: unknown
  try {
    data = JSON.parse(text)
  } catch {
    return { problem: { code: 'json' } }
  }
  if (!isPlainObject(data)) return { problem: { code: 'format' } }
  if (Object.hasOwn(data, 'termote')) {
    if (data.termote !== 'theme') return { problem: { code: 'format' } }
    if (typeof data.v === 'number' && data.v > THEME_FILE_VERSION)
      return { problem: { code: 'version' } }
    if (data.v !== THEME_FILE_VERSION) return { problem: { code: 'format' } }
    const candidate: Record<string, unknown> = { name: data.name }
    for (const mode of MODES) {
      if (!Object.hasOwn(data, mode)) continue
      const side = data[mode]
      candidate[mode] = isPlainObject(side) ? knownColors(side) : side
    }
    return checked(candidate)
  }
  // A Windows Terminal scheme: one side, which its own colors tell
  const side = knownColors(data)
  if (!Object.keys(side).length) return { problem: { code: 'format' } }
  const mode =
    isColor(side.background) && isColor(side.foreground)
      ? modeOf(side.background, side.foreground)
      : 'dark'
  return checked({ name: data.name, [mode]: side }, () => '')
}

// A theme as the file parseThemeFile reads
export function themeFile(theme: CustomTheme): string {
  return `${JSON.stringify({ termote: 'theme', v: THEME_FILE_VERSION, ...theme }, null, 2)}\n`
}
