// Every setting an agent may propose (termote settings propose) and that
// Export/Import carries, across the four places they are stored: read them,
// compare a set of values with them and apply it, at once in every view.
// The list is server/pwa_settings_schema.json's; settings-registry.test.ts
// checks the two match and runs server/testdata/pwa-settings-cases.json.

import {
  readStoredTheme,
  resolveTheme,
  setStoredTheme,
  type Theme,
} from '../contexts/theme-context'
import {
  readStoredFontSize,
  resolveFontSize,
  setStoredFontSize,
} from '../hooks/use-font-size'
import {
  DEFAULTS,
  DEVICE_ONLY_KEYS,
  readSettings,
  SETTING_RESOLVERS,
  type Settings,
  terminalFontProblem,
  writeSettingsPatch,
} from '../hooks/use-settings'
import { applyShortcutsPatch, readSavedShortcuts } from '../hooks/use-shortcuts'
import {
  CUSTOM_THEMES_MAX,
  type CustomThemes,
  customTheme,
  readCustomThemes,
  sameTheme,
  savedEntries,
  validThemeId,
  writeCustomThemes,
} from '../themes/custom-themes'
import type { ThemeMode, ThemeSide } from '../themes/derive-theme'
import { type CustomTheme, themeProblem, toTheme } from '../themes/parse-theme'
import {
  AUTO_THEME,
  customChoice,
  customIdOf,
  modesWithout,
  themeName,
  validThemeChoice,
} from '../themes/theme-choice'
import { isApplePlatform } from './platform'
import { hiddenChars } from './prompt-templates'
import {
  COMMAND_IDS,
  type CommandId,
  isCommandId,
  isRefusedChord,
  parseChord,
  readSaved,
  type SavedShortcut,
  SHORTCUTS_VERSION,
} from './shortcuts'

export type SettingStore =
  'settings' | 'theme' | 'font-size' | 'shortcuts' | 'color-themes'

interface Entry {
  store: SettingStore
  resolve: (value: unknown) => unknown
  read: () => unknown
}

const DEVICE_ONLY: readonly string[] = DEVICE_ONLY_KEYS

function settingsEntry(key: keyof Settings): Entry {
  return {
    store: 'settings',
    resolve: SETTING_RESOLVERS[key],
    read: () => readSettings()[key],
  }
}

// Each key's store, resolver and reader: the settings of termote-settings
// but the device-only ones, the colour mode, the terminal font size, the
// user's own color themes and the shortcuts. A diff lists them in this order:
// the themes come before the settings that choose one.
export const REGISTRY: Readonly<Record<string, Entry>> = {
  theme: { store: 'theme', resolve: resolveTheme, read: readStoredTheme },
  terminalFontSize: {
    store: 'font-size',
    resolve: resolveFontSize,
    read: readStoredFontSize,
  },
  customThemes: {
    store: 'color-themes',
    resolve: (v) => v,
    read: readCustomThemes,
  },
  ...Object.fromEntries(
    (Object.keys(DEFAULTS) as (keyof Settings)[])
      .filter((k) => !DEVICE_ONLY.includes(k))
      .map((k) => [k, settingsEntry(k)]),
  ),
  shortcuts: {
    store: 'shortcuts',
    resolve: (v) => v,
    read: readSavedShortcuts,
  },
}

// Why a value is not applied: this version does not know the key (the
// server is newer), the value is not one it can keep, the chord does not
// work on this device, the setting belongs to the device alone, the color
// theme chosen would not be here, or there is no room for one more
export type SkipReason =
  'unknown' | 'invalid' | 'device' | 'deviceOnly' | 'noTheme' | 'themesFull'

export interface SettingChange {
  key: string
  // For shortcuts: the command whose shortcut changes
  command?: string
  // For customThemes: the theme added or replaced, and whether a setting
  // names it now
  themeId?: string
  inUse?: boolean
  // For a chosen theme of the user's own: its name once the rows apply
  chosenName?: string
  // and its colors, which another tab may change under the same name
  chosenSide?: ThemeSide
  before: unknown
  // undefined: back to the default (a shortcut)
  after: unknown
  skip?: SkipReason
}

function isPlainObject(v: unknown): v is Record<string, unknown> {
  return !!v && typeof v === 'object' && !Array.isArray(v)
}

export function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (Array.isArray(a) && Array.isArray(b))
    return a.length === b.length && a.every((v, i) => sameValue(v, b[i]))
  if (isPlainObject(a) && isPlainObject(b)) {
    const keys = Object.keys(a)
    return (
      keys.length === Object.keys(b).length &&
      keys.every((k) => Object.hasOwn(b, k) && sameValue(a[k], b[k]))
    )
  }
  return false
}

// A chord the app refuses on every platform: the browser keeps it, or text
// editing uses it (the server refuses the same)
function refusedEverywhere(chord: string): boolean {
  return !!isRefusedChord(chord, true) && !!isRefusedChord(chord, false)
}

// Whether one command's entry is valid wherever it is applied: null, or
// {key?: normal chord | null, inTerminal?: boolean} with something in it
function validShortcutEntry(entry: unknown): boolean {
  if (entry === null) return true
  if (!isPlainObject(entry) || !Object.keys(entry).length) return false
  return Object.entries(entry).every(([field, v]) => {
    if (field === 'inTerminal') return typeof v === 'boolean'
    if (field !== 'key') return false
    if (v === null) return true
    return typeof v === 'string' && parseChord(v) === v && !refusedEverywhere(v)
  })
}

// The mode whose color theme a setting chooses
export const THEME_MODE: Readonly<Record<string, ThemeMode | undefined>> = {
  lightTheme: 'light',
  darkTheme: 'dark',
}

const chooses = (mode: ThemeMode, id: string) =>
  readSettings()[`${mode}Theme`] === customChoice(id)

// The rows of the themes in value, adding to planned those that can apply:
// one row each, and none for a theme value does not name, which stays. named
// takes those value has that will be here, changed or not.
function themeChanges(
  value: Record<string, unknown>,
  planned: Record<string, CustomTheme>,
  named: Record<string, CustomTheme>,
): SettingChange[] {
  const rows: SettingChange[] = []
  // One this version cannot read is replaced like any other, and shows
  const saved = savedEntries(Object.keys(value))
  for (const [id, entry] of Object.entries(value)) {
    const known = customTheme(id, planned)
    const before = known ?? saved[id] ?? undefined
    const row = { key: 'customThemes', themeId: id, before }
    if (!validThemeId(id) || themeProblem(entry)) {
      rows.push({ ...row, after: entry, skip: 'invalid' })
      continue
    }
    const after = toTheme(entry)
    if (sameTheme(before, after)) {
      named[id] = after
      continue
    }
    if (!known && Object.keys(planned).length >= CUSTOM_THEMES_MAX) {
      rows.push({ ...row, after, skip: 'themesFull' })
      continue
    }
    planned[id] = after
    named[id] = after
    const inUse = (['light', 'dark'] as const).some(
      (mode) => chooses(mode, id) && (known?.[mode] || after[mode]),
    )
    rows.push({ ...row, after, ...(inUse && { inUse }) })
  }
  return rows
}

// Whether a choice, valid as such, names a color theme this browser would not
// have: applied, it would show nothing
function missingTheme(
  key: string,
  value: unknown,
  themes: CustomThemes,
): boolean {
  const mode = THEME_MODE[key]
  return (
    !!mode && value !== AUTO_THEME && !themeName(value as string, mode, themes)
  )
}

// Why value cannot be key's anywhere, or undefined when it can: the check
// the server makes too
export function checkValue(
  key: string,
  value: unknown,
): SkipReason | undefined {
  if (DEVICE_ONLY.includes(key)) return 'deviceOnly'
  const entry = Object.hasOwn(REGISTRY, key) ? REGISTRY[key] : undefined
  if (!entry) return 'unknown'
  if (key === 'shortcuts') {
    if (!isPlainObject(value) || !Object.keys(value).length) return 'invalid'
    return Object.entries(value).every(
      ([id, e]) => isCommandId(id) && validShortcutEntry(e),
    )
      ? undefined
      : 'invalid'
  }
  if (key === 'customThemes') {
    if (!isPlainObject(value)) return 'invalid'
    const themes = Object.entries(value)
    return themes.length > 0 &&
      themes.length <= CUSTOM_THEMES_MAX &&
      themes.every(([id, theme]) => validThemeId(id) && !themeProblem(theme))
      ? undefined
      : 'invalid'
  }
  if (!sameValue(entry.resolve(value), value)) return 'invalid'
  // Any saved choice is kept; a proposed one must be of its mode
  const mode = THEME_MODE[key]
  if (mode && !validThemeChoice(value as string, mode)) return 'invalid'
  // The PWA keeps any directory name; a proposed one must hide nothing
  if (
    key === 'findExcludes' &&
    (value as string[]).some((n) => hiddenChars(n, false).length)
  )
    return 'invalid'
  // Any saved font is kept; a proposed one has the server's limits
  if (key === 'terminalFont' && terminalFontProblem(value as string))
    return 'invalid'
}

// The changes one command's shortcut entry makes on this device
function shortcutChange(
  id: string,
  entry: unknown,
  apple: boolean,
): SettingChange | undefined {
  const saved = readSavedShortcuts()
  const before = isCommandId(id) ? saved[id] : undefined
  const row = { key: 'shortcuts', command: id, before }
  if (!isCommandId(id)) return { ...row, after: entry, skip: 'unknown' }
  if (!validShortcutEntry(entry))
    return { ...row, after: entry, skip: 'invalid' }
  if (entry === null)
    return before === undefined ? undefined : { ...row, after: undefined }
  const kept = readSaved(
    { v: SHORTCUTS_VERSION, keys: { [id]: entry } },
    apple,
  )[id]
  if (!sameValue(kept, entry)) return { ...row, after: entry, skip: 'device' }
  return sameValue(kept, before) ? undefined : { ...row, after: kept }
}

// What values would change here: one row per setting (per command for the
// shortcuts, per theme for the color themes) whose value differs, those that
// cannot apply marked skip
export function diffSettings(
  values: Record<string, unknown>,
  apple = isApplePlatform(),
): SettingChange[] {
  const rows: SettingChange[] = []
  // The themes there will be once the rows apply
  const planned = { ...readCustomThemes() }
  const named: Record<string, CustomTheme> = {}
  const order = Object.keys(REGISTRY)
  const keys = Object.keys(values).sort(
    (a, b) =>
      (order.includes(a) ? order.indexOf(a) : order.length) -
      (order.includes(b) ? order.indexOf(b) : order.length),
  )
  for (const key of keys) {
    const value = values[key]
    if (
      key === 'shortcuts' &&
      isPlainObject(value) &&
      Object.keys(value).length
    ) {
      for (const [id, entry] of Object.entries(value)) {
        const row = shortcutChange(id, entry, apple)
        if (row) rows.push(row)
      }
      continue
    }
    if (
      key === 'customThemes' &&
      isPlainObject(value) &&
      Object.keys(value).length
    ) {
      rows.push(...themeChanges(value, planned, named))
      continue
    }
    const skip =
      checkValue(key, value) ??
      (missingTheme(key, value, planned) ? 'noTheme' : undefined)
    let before =
      !skip || skip === 'invalid' || skip === 'noTheme'
        ? REGISTRY[key]?.read()
        : undefined
    // Not an object of themes: the names there are, never their colors
    if (key === 'customThemes')
      before = Object.values(readCustomThemes()).map((theme) => theme.name)
    if (skip) rows.push({ key, before, after: value, skip })
    else if (!sameValue(before, value)) {
      const mode = THEME_MODE[key]
      const id = mode && customIdOf(value as string)
      const chosen = id === undefined ? undefined : customTheme(id, planned)
      rows.push({
        key,
        before,
        after: value,
        ...(mode &&
          chosen && { chosenName: chosen.name, chosenSide: chosen[mode] }),
      })
    }
  }
  // A mode that chose one of those themes, which has no colors for it, unless
  // a row that applies chooses another
  const settings = readSettings()
  for (const mode of modesWithout(named, settings)) {
    const key = `${mode}Theme` as const
    if (!rows.some((r) => r.key === key && !r.skip))
      rows.push({ key, before: settings[key], after: AUTO_THEME })
  }
  return rows
}

// Apply the rows that are not skipped, each store written once; every view
// shows them at once. Returns how many were applied. When the browser's storage
// refused the color themes or termote-settings: null with nothing changed,
// 'partial' when the themes written could not be put back.
// The color mode, the font size and the shortcuts come last and do not say
// when they are refused. Never writes a device-only setting.
export function applySettings(
  rows: SettingChange[],
): number | 'partial' | null {
  const patch: Record<string, unknown> = {}
  const shortcuts: Partial<Record<CommandId, SavedShortcut | null>> = {}
  const themes: Record<string, CustomTheme> = {}
  let theme: Theme | undefined
  let fontSize: number | undefined
  let applied = 0
  for (const row of rows) {
    if (row.skip || DEVICE_ONLY.includes(row.key)) continue
    const store = REGISTRY[row.key]?.store
    if (store === 'settings') patch[row.key] = row.after
    else if (store === 'theme') theme = row.after as Theme
    else if (store === 'font-size') fontSize = row.after as number
    else if (store === 'shortcuts' && row.command && isCommandId(row.command))
      shortcuts[row.command] = (row.after as SavedShortcut | undefined) ?? null
    else if (store === 'color-themes' && row.themeId)
      themes[row.themeId] = row.after as CustomTheme
    else continue
    applied++
  }
  // The themes first: a setting may choose one of them
  const ids = Object.keys(themes)
  const undo = savedEntries(ids)
  if (ids.length && writeCustomThemes(themes) !== 'ok') return null
  try {
    if (Object.keys(patch).length)
      writeSettingsPatch(patch as Partial<Settings>)
  } catch {
    return ids.length && writeCustomThemes(undo) !== 'ok' ? 'partial' : null
  }
  if (theme) setStoredTheme(theme)
  if (fontSize !== undefined) setStoredFontSize(fontSize)
  if (Object.keys(shortcuts).length) applyShortcutsPatch(shortcuts)
  return applied
}

// The rows whose meaning hangs on the themes there are: another tab may have
// added, replaced or deleted one while the table was open
const themeRows = (rows: SettingChange[]) =>
  rows.filter((r) => r.key === 'customThemes' || THEME_MODE[r.key])

// Apply the rows the user reviewed, made from values. When the color themes
// here are no longer those the rows were made against, nothing is applied and
// the rows as they would be now come back, to review again; so do those left
// after a write that went through in part.
export function applyReviewed(
  values: Record<string, unknown>,
  rows: SettingChange[],
):
  | { applied: number }
  | { changed: SettingChange[] }
  | { failed: true }
  | { partial: SettingChange[] } {
  const now = diffSettings(values)
  if (!sameValue(themeRows(now), themeRows(rows))) return { changed: now }
  const applied = applySettings(rows)
  if (applied === 'partial') return { partial: diffSettings(values) }
  return applied === null ? { failed: true } : { applied }
}

export const EXPORT_VERSION = 1

// Every setting the registry knows, as the JSON Export saves: the shortcuts
// name every command, null for those at their default, so an Import gives
// another browser exactly these
export function exportSettings(): string {
  const values: Record<string, unknown> = {}
  for (const [key, entry] of Object.entries(REGISTRY))
    values[key] = entry.read()
  // Nothing to carry: an empty list is no change, which a proposal refuses
  if (!Object.keys(readCustomThemes()).length) delete values.customThemes
  const saved = readSavedShortcuts()
  values.shortcuts = Object.fromEntries(
    (Object.keys(COMMAND_IDS) as CommandId[]).map((id) => [
      id,
      saved[id] ?? null,
    ]),
  )
  return `${JSON.stringify({ termote: 'settings', v: EXPORT_VERSION, values }, null, 2)}\n`
}

// The largest file Import reads
export const IMPORT_MAX_BYTES = 64 * 1024

export type ImportError = 'json' | 'format' | 'version' | 'tooLarge'

// The values of an exported file, or why it cannot be read. Its values are
// checked by diffSettings, which marks what cannot apply.
export function parseImport(
  text: string,
): { values: Record<string, unknown> } | { error: ImportError } {
  if (new TextEncoder().encode(text).length > IMPORT_MAX_BYTES)
    return { error: 'tooLarge' }
  let data: unknown
  try {
    data = JSON.parse(text)
  } catch {
    return { error: 'json' }
  }
  if (!isPlainObject(data) || data.termote !== 'settings')
    return { error: 'format' }
  if (typeof data.v === 'number' && data.v > EXPORT_VERSION)
    return { error: 'version' }
  if (data.v !== EXPORT_VERSION) return { error: 'format' }
  if (!isPlainObject(data.values)) return { error: 'format' }
  return { values: data.values }
}
