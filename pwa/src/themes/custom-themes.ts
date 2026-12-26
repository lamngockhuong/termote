// The user's own themes in this browser. They have a key of their own: every
// change of a setting writes termote-settings whole from what its tab holds,
// so a tab opened before an import would take the themes away again.
import { useSyncExternalStore } from 'react'
import { type CustomTheme, themeProblem, toTheme } from './parse-theme'

export const CUSTOM_THEMES_KEY = 'termote-color-themes'
export const CUSTOM_THEMES_MAX = 12
const THEME_ID = /^[a-z0-9-]{1,40}$/

export const validThemeId = (id: string) => THEME_ID.test(id)

export type CustomThemes = Readonly<Record<string, CustomTheme>>

// What the storage holds, with entries this version cannot read. Throws
// where the storage is blocked.
function readRaw(): Record<string, unknown> {
  const json = localStorage.getItem(CUSTOM_THEMES_KEY)
  try {
    const raw: unknown = JSON.parse(json ?? '{}')
    return raw && typeof raw === 'object' && !Array.isArray(raw)
      ? (raw as Record<string, unknown>)
      : {}
  } catch {
    return {}
  }
}

const readable = (raw: Record<string, unknown>) =>
  Object.entries(raw).filter(
    ([id, value]) => validThemeId(id) && !themeProblem(value),
  )

export const sameTheme = (a: unknown, b: unknown) =>
  JSON.stringify(a) === JSON.stringify(b)

// A side whose colors did not change stays the same object, and one that did
// is a new one: theme-choice.ts keeps the derived colors by that object.
function keepSides(next: CustomTheme, before?: CustomTheme): CustomTheme {
  if (!before) return next
  if (sameTheme(next, before)) return before
  const kept = { ...next }
  // Never a key for a side the theme lacks: themeProblem refuses it
  for (const mode of ['dark', 'light'] as const)
    if (kept[mode] && sameTheme(kept[mode], before[mode]))
      kept[mode] = before[mode]
  return kept
}

let cachedJson: string | null = null
let cached: CustomThemes = {}

// The themes now, the same object until one changes. An entry that cannot be
// read is left out here and kept in the storage.
export function readCustomThemes(): CustomThemes {
  let json: string | null = null
  let raw: Record<string, unknown> = {}
  try {
    json = localStorage.getItem(CUSTOM_THEMES_KEY)
    if (json !== cachedJson) raw = readRaw()
  } catch {}
  if (json !== cachedJson) {
    cachedJson = json
    cached = Object.fromEntries(
      readable(raw).map(([id, value]) => [
        id,
        keepSides(toTheme(value), customTheme(id, cached)),
      ]),
    )
  }
  return cached
}

// A theme by its id, which may be the name of something every object has
export function customTheme(
  id: string,
  themes: CustomThemes = readCustomThemes(),
): CustomTheme | undefined {
  return Object.hasOwn(themes, id) ? themes[id] : undefined
}

const listeners = new Set<() => void>()

function notify() {
  for (const fn of listeners) fn()
}

// Another tab of this browser changed the themes
function onStorage(e: StorageEvent) {
  if (e.key === CUSTOM_THEMES_KEY || e.key === null) notify()
}

function subscribe(listener: () => void) {
  if (!listeners.size) window.addEventListener('storage', onStorage)
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
    if (!listeners.size) window.removeEventListener('storage', onStorage)
  }
}

export function useCustomThemes(): CustomThemes {
  /* v8 ignore next */
  return useSyncExternalStore(subscribe, readCustomThemes, () => cached)
}

// failed: nothing changed. partial: what was written before the refusal could
// not be put back
export type ThemeWrite = 'ok' | 'full' | 'failed' | 'partial'

// Adds or replaces the themes named, or removes those given as null, and
// leaves every other one. What another tab wrote is read right before.
export function writeCustomThemes(
  patch: Readonly<Record<string, unknown>>,
): ThemeWrite {
  try {
    const raw = { ...readRaw() }
    const before = readable(raw).length
    for (const [id, theme] of Object.entries(patch)) {
      if (theme === null) delete raw[id]
      else raw[id] = theme
    }
    const count = readable(raw).length
    if (count > CUSTOM_THEMES_MAX && count > before) return 'full'
    if (Object.keys(raw).length)
      localStorage.setItem(CUSTOM_THEMES_KEY, JSON.stringify(raw))
    else localStorage.removeItem(CUSTOM_THEMES_KEY)
  } catch {
    // Storage full or blocked: nothing was written
    return 'failed'
  }
  notify()
  return 'ok'
}

// What the storage holds under each id, readable or not, and null for none:
// written back, it undoes a write
export function savedEntries(ids: readonly string[]): Record<string, unknown> {
  let raw: Record<string, unknown> = {}
  try {
    raw = readRaw()
  } catch {}
  return Object.fromEntries(
    ids.map((id) => [id, Object.hasOwn(raw, id) ? raw[id] : null]),
  )
}

// FNV-1a over what the theme is, never over its name alone: "Hổ phách" and
// "Hồ phách" would make the same id, and "琥珀" an empty one
export function themeId(theme: CustomTheme): string {
  let hash = 0x811c9dc5
  for (const c of new TextEncoder().encode(JSON.stringify(theme)))
    hash = Math.imul(hash ^ c, 0x01000193)
  return (hash >>> 0).toString(16).padStart(8, '0')
}

// The theme an import would take the place of: the one called the same, else
// the one with its id. An id stays when its theme is replaced, so the
// settings that name it still do.
export function replacedTheme(
  theme: CustomTheme,
  themes: CustomThemes,
): string | undefined {
  const id = themeId(theme)
  const name = theme.name.normalize('NFC')
  const named = Object.keys(themes).filter(
    (k) => themes[k].name.normalize('NFC') === name,
  )
  if (named.includes(id)) return id
  return named[0] ?? (Object.hasOwn(themes, id) ? id : undefined)
}
