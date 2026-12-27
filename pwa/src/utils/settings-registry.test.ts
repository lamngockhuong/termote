import { beforeEach, describe, expect, it, vi } from 'vitest'
import schemaJson from '../../../server/pwa_settings_schema.json?raw'
import casesJson from '../../../server/testdata/pwa-settings-cases.json?raw'
import { readStoredTheme, setStoredTheme } from '../contexts/theme-context'
import {
  DEFAULT_SIZE,
  FONT_SIZE_MAX,
  FONT_SIZE_MIN,
  readStoredFontSize,
  setStoredFontSize,
} from '../hooks/use-font-size'
import {
  DEFAULTS,
  DEVICE_ONLY_KEYS,
  readSettings,
  SETTING_RESOLVERS,
  type Settings,
  writeSettingsPatch,
} from '../hooks/use-settings'
import {
  readSavedShortcuts,
  resetAllShortcuts,
  setShortcut,
} from '../hooks/use-shortcuts'
import {
  CUSTOM_THEMES_KEY,
  CUSTOM_THEMES_MAX,
  readCustomThemes,
  writeCustomThemes,
} from '../themes/custom-themes'
import {
  type CustomTheme,
  SIDE_FIELDS,
  THEME_NAME_MAX,
} from '../themes/parse-theme'
import {
  applyReviewed,
  applySettings,
  checkValue,
  diffSettings,
  EXPORT_VERSION,
  exportSettings,
  IMPORT_MAX_BYTES,
  parseImport,
  REGISTRY,
  type SettingChange,
  sameValue,
} from './settings-registry'
import { COMMAND_IDS } from './shortcuts'

const platform = vi.hoisted(() => ({ apple: false }))
vi.mock('./platform', () => ({ isApplePlatform: () => platform.apple }))

interface Spec {
  key: string
  store: string
  type: string
  values?: unknown[]
  min?: number
  max?: number
  maxItems?: number
  maxBytes?: number
  maxChars?: number
  commands?: string[]
  fields?: string[]
  default: unknown
}
const schema = JSON.parse(schemaJson) as {
  deviceOnly: string[]
  keys: Spec[]
}
const cases = JSON.parse(casesJson).cases as {
  name: string
  values: Record<string, unknown>
  bad: string[]
}[]

beforeEach(() => {
  localStorage.clear()
  resetAllShortcuts()
  platform.apple = false
})

// The schema the server checks proposals with is the PWA's own list
describe('schema', () => {
  it('names exactly the registry keys, each in its store', () => {
    expect(schema.keys.map((k) => k.key).sort()).toEqual(
      Object.keys(REGISTRY).sort(),
    )
    for (const k of schema.keys) expect(REGISTRY[k.key].store).toBe(k.store)
  })

  it('puts every setting in the schema or among the device-only ones', () => {
    expect([...DEVICE_ONLY_KEYS].sort()).toEqual([...schema.deviceOnly].sort())
    for (const key of Object.keys(DEFAULTS))
      expect(
        Object.hasOwn(REGISTRY, key) !==
          (DEVICE_ONLY_KEYS as readonly string[]).includes(key),
      ).toBe(true)
  })

  it('has the defaults and ranges the resolvers keep', () => {
    for (const k of schema.keys) {
      const { resolve } = REGISTRY[k.key]
      if (k.type === 'shortcuts') {
        expect(k.commands).toEqual(Object.keys(COMMAND_IDS))
        // Kept as given: each command's entry is checked on its own
        expect(resolve({ 'tab.new': null })).toEqual({ 'tab.new': null })
        continue
      }
      if (k.type === 'themes') {
        expect(k.fields).toEqual(SIDE_FIELDS)
        expect([k.maxItems, k.maxChars]).toEqual([
          CUSTOM_THEMES_MAX,
          THEME_NAME_MAX,
        ])
        // Kept as given: each theme is checked on its own
        const themes = { mine: { name: 'Mine' } }
        expect(resolve(themes)).toBe(themes)
        expect(REGISTRY[k.key].read()).toEqual(k.default)
        continue
      }
      // The default is what nothing stored reads as
      expect(resolve(undefined), k.key).toEqual(k.default)
      if (k.key in DEFAULTS)
        expect(DEFAULTS[k.key as keyof Settings]).toEqual(k.default)
      switch (k.type) {
        case 'enum':
          for (const v of k.values ?? []) expect(resolve(v), k.key).toBe(v)
          break
        case 'boolean':
          expect(resolve(!k.default)).toBe(!k.default)
          break
        case 'integer': {
          const { min = 0, max = 0 } = k
          expect(resolve(min)).toBe(min)
          expect(resolve(max)).toBe(max)
          expect(resolve(min - 1), k.key).not.toBe(min - 1)
          expect(resolve(max + 1), k.key).not.toBe(max + 1)
          break
        }
        case 'string':
          // Any saved text is kept; a proposed one has the limit
          expect(checkValue(k.key, 'x'.repeat(k.maxBytes ?? 0))).toBeUndefined()
          expect(checkValue(k.key, 'x'.repeat((k.maxBytes ?? 0) + 1))).toBe(
            'invalid',
          )
          expect(resolve(5)).toBe('')
          break
        case 'themeChoice':
          for (const v of k.values ?? []) {
            expect(resolve(v), k.key).toBe(v)
            expect(checkValue(k.key, v), String(v)).toBeUndefined()
          }
          break
        case 'names': {
          const many = Array.from(
            { length: k.maxItems ?? 0 },
            (_, i) => `n${i}`,
          )
          expect(resolve(many)).toEqual(many)
          expect(resolve([...many, 'more'])).toEqual(many)
        }
      }
    }
    // The terminal font size's range is the hook's
    const size = schema.keys.find((k) => k.key === 'terminalFontSize')
    expect([size?.min, size?.max, size?.default]).toEqual([
      FONT_SIZE_MIN,
      FONT_SIZE_MAX,
      DEFAULT_SIZE,
    ])
  })

  // The same verdicts as the server's validateSettingsProposal
  it.each(cases)('$name', ({ values, bad }) => {
    const refused = Object.entries(values)
      .filter(([k, v]) => checkValue(k, v))
      .map(([k]) => k)
      .sort()
    expect(refused).toEqual(bad)
  })
})

describe('sameValue', () => {
  it('compares arrays in order and objects by key', () => {
    expect(sameValue(['a', 'b'], ['a', 'b'])).toBe(true)
    expect(sameValue(['a', 'b'], ['b', 'a'])).toBe(false)
    expect(sameValue(['a'], ['a', 'b'])).toBe(false)
    expect(sameValue({ a: 1, b: 2 }, { b: 2, a: 1 })).toBe(true)
    expect(sameValue({ a: 1 }, { a: 1, b: 2 })).toBe(false)
    expect(sameValue({ a: 1, c: 2 }, { a: 1, b: 2 })).toBe(false)
    expect(sameValue(1, '1')).toBe(false)
    expect(sameValue(null, {})).toBe(false)
  })
})

describe('diffSettings', () => {
  it('lists only what changes, in registry order, with the value before', () => {
    writeSettingsPatch({ editorVim: true })
    const rows = diffSettings({
      editorVim: true,
      editorFontSize: 15,
      theme: 'dark',
      terminalFontSize: 18,
    })
    expect(rows).toEqual([
      { key: 'theme', before: 'system', after: 'dark' },
      { key: 'terminalFontSize', before: 14, after: 18 },
      { key: 'editorFontSize', before: 13, after: 15 },
    ])
  })

  it('marks what cannot apply', () => {
    const rows = diffSettings({
      notifyAgents: true,
      future: 1,
      editorFontSize: 99,
    })
    expect(rows).toEqual([
      { key: 'editorFontSize', before: 13, after: 99, skip: 'invalid' },
      {
        key: 'notifyAgents',
        before: undefined,
        after: true,
        skip: 'deviceOnly',
      },
      { key: 'future', before: undefined, after: 1, skip: 'unknown' },
    ])
  })

  it('lists a row per command for the shortcuts', () => {
    setShortcut('tab.new', { key: 'Mod+Shift+K' })
    setShortcut('pane.zoom', { key: 'Mod+Shift+Z' })
    const rows = diffSettings({
      shortcuts: {
        'tab.new': null, // back to the default
        'tab.next': null, // at its default already
        'pane.zoom': { key: 'Mod+Shift+Z' }, // unchanged
        'palette.commands': { inTerminal: true, key: 'Mod+Shift+L' },
        'pane.next': { key: 'Mod+Shift+C' }, // the terminal's copy key here
        nope: { key: 'Mod+J' },
        'tab.previous': { key: 'Mod+W' },
      },
    })
    expect(rows).toEqual<SettingChange[]>([
      {
        key: 'shortcuts',
        command: 'tab.new',
        before: { key: 'Mod+Shift+K' },
        after: undefined,
      },
      {
        key: 'shortcuts',
        command: 'palette.commands',
        before: undefined,
        after: { key: 'Mod+Shift+L', inTerminal: true },
      },
      {
        key: 'shortcuts',
        command: 'pane.next',
        before: undefined,
        after: { key: 'Mod+Shift+C' },
        skip: 'device',
      },
      {
        key: 'shortcuts',
        command: 'nope',
        before: undefined,
        after: { key: 'Mod+J' },
        skip: 'unknown',
      },
      {
        key: 'shortcuts',
        command: 'tab.previous',
        before: undefined,
        after: { key: 'Mod+W' },
        skip: 'invalid',
      },
    ])
    // On Apple the terminal's copy key is free
    platform.apple = true
    expect(
      diffSettings({ shortcuts: { 'pane.next': { key: 'Mod+Shift+C' } } }),
    ).toEqual([
      {
        key: 'shortcuts',
        command: 'pane.next',
        before: undefined,
        after: { key: 'Mod+Shift+C' },
      },
    ])
  })

  it('marks shortcuts that are not an object of commands', () => {
    expect(diffSettings({ shortcuts: [] })).toEqual([
      { key: 'shortcuts', before: {}, after: [], skip: 'invalid' },
    ])
  })

  it('marks a color theme this browser does not have, keeping the rest', () => {
    writeSettingsPatch({ darkTheme: 'custom:gone' })
    expect(
      diffSettings({ lightTheme: 'custom:mine', darkTheme: 'nord' }),
    ).toEqual([
      {
        key: 'lightTheme',
        before: 'auto',
        after: 'custom:mine',
        skip: 'noTheme',
      },
      { key: 'darkTheme', before: 'custom:gone', after: 'nord' },
    ])
    expect(diffSettings({ lightTheme: 'dracula' })[0].skip).toBe('invalid')
    expect(diffSettings({ darkTheme: 'auto' })).toEqual([
      { key: 'darkTheme', before: 'custom:gone', after: 'auto' },
    ])
  })

  it('marks a hidden character in an excluded folder', () => {
    expect(diffSettings({ findExcludes: ['a​b'] })[0].skip).toBe('invalid')
  })
})

describe('applySettings', () => {
  it('writes each store, skipping what cannot apply and device-only keys', () => {
    setShortcut('tab.new', { key: 'Mod+Shift+K' })
    const rows = diffSettings({
      editorVim: true,
      findExcludes: ['out'],
      theme: 'dark',
      terminalFontSize: 18,
      editorFontSize: 99,
      shortcuts: {
        'tab.new': null,
        'palette.commands': { key: 'Mod+Shift+L' },
      },
    })
    // A row naming a device-only key is never written, whatever it says
    rows.push({ key: 'notifyAgents', before: false, after: true })
    rows.push({ key: 'future', before: undefined, after: 1 })
    expect(applySettings(rows)).toBe(6)
    expect(readSettings().editorVim).toBe(true)
    expect(readSettings().findExcludes).toEqual(['out'])
    expect(readSettings().editorFontSize).toBe(13)
    expect(readSettings().notifyAgents).toBe(false)
    expect(readStoredTheme()).toBe('dark')
    expect(readStoredFontSize()).toBe(18)
    expect(readSavedShortcuts()).toEqual({
      'palette.commands': { key: 'Mod+Shift+L' },
    })
  })

  it('writes nothing for nothing', () => {
    const before = { ...localStorage }
    expect(applySettings([])).toBe(0)
    expect({ ...localStorage }).toEqual(before)
  })
})

describe('export and import', () => {
  it('carries every setting but the device-only ones, to another browser', () => {
    writeSettingsPatch({
      editorVim: true,
      terminalFont: 'Fira Code',
      notifyAgents: true,
      welcomeSeenVersion: 3,
    })
    setStoredTheme('light')
    setStoredFontSize(20)
    setShortcut('tab.new', { key: null })
    const text = exportSettings()
    const data = JSON.parse(text)
    expect(data.termote).toBe('settings')
    expect(data.v).toBe(EXPORT_VERSION)
    for (const key of DEVICE_ONLY_KEYS)
      expect(data.values).not.toHaveProperty(key)
    expect(data.values.shortcuts['tab.new']).toEqual({ key: null })
    expect(data.values.shortcuts['tab.next']).toBeNull()

    // Another browser: its own shortcut and device-only settings
    localStorage.clear()
    resetAllShortcuts()
    setShortcut('tab.next', { key: 'Mod+Shift+N' })
    writeSettingsPatch({
      notifyAgents: false,
      appBadge: false,
      gpuRenderer: false,
    })
    const parsed = parseImport(text)
    if (!('values' in parsed)) throw new Error('not read')
    expect(applySettings(diffSettings(parsed.values))).toBeGreaterThan(0)
    expect(readSettings().editorVim).toBe(true)
    expect(readSettings().terminalFont).toBe('Fira Code')
    expect(readSettings().welcomeSeenVersion).toBe(0)
    expect(readSettings().appBadge).toBe(false)
    expect(readSettings().gpuRenderer).toBe(false)
    expect(readStoredTheme()).toBe('light')
    expect(readStoredFontSize()).toBe(20)
    expect(readSavedShortcuts()).toEqual({ 'tab.new': { key: null } })
    // Importing it again changes nothing
    expect(diffSettings(parsed.values)).toEqual([])
  })

  it('says why a file cannot be read', () => {
    expect(parseImport('{')).toEqual({ error: 'json' })
    expect(parseImport('[]')).toEqual({ error: 'format' })
    expect(parseImport('{"termote":"tasks","v":1}')).toEqual({
      error: 'format',
    })
    expect(parseImport('{"termote":"settings","v":2,"values":{}}')).toEqual({
      error: 'version',
    })
    for (const v of ['0', '"1"', 'null'])
      expect(
        parseImport(`{"termote":"settings","v":${v},"values":{}}`),
      ).toEqual({ error: 'format' })
    expect(parseImport('{"termote":"settings","v":1,"values":[]}')).toEqual({
      error: 'format',
    })
    expect(parseImport(' '.repeat(IMPORT_MAX_BYTES + 1))).toEqual({
      error: 'tooLarge',
    })
    expect(
      parseImport('{"termote":"settings","v":1,"values":{"theme":"dark"}}'),
    ).toEqual({ values: { theme: 'dark' } })
  })
})

describe('resolvers', () => {
  it('keeps every default as it is', () => {
    for (const [key, resolve] of Object.entries(SETTING_RESOLVERS))
      expect(
        (resolve as (v: unknown) => unknown)(DEFAULTS[key as keyof Settings]),
      ).toEqual(DEFAULTS[key as keyof Settings])
  })
})

describe('a saved terminal font', () => {
  it('stays whatever its length, through a reload and another change', () => {
    const font = Array.from({ length: 20 }, (_, i) => `Font Family ${i}`).join(
      ', ',
    )
    expect(new TextEncoder().encode(font).length).toBeGreaterThan(200)
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ terminalFont: font }),
    )
    expect(readSettings().terminalFont).toBe(font)
    writeSettingsPatch({ editorVim: true })
    expect(
      JSON.parse(localStorage.getItem('termote-settings') ?? '{}').terminalFont,
    ).toBe(font)
    // Proposing or importing it is refused, and the table says so
    expect(diffSettings({ terminalFont: `${font}x` })[0].skip).toBe('invalid')
    expect(checkValue('terminalFont', ' Mono')).toBe('invalid')
    expect(checkValue('terminalFont', 'Mo\u200bno')).toBe('invalid')
  })
})

const dark = { background: '#181613', foreground: '#d8d0c3' }
const light = { background: '#faf7f0', foreground: '#3a342a' }
const theme = (name: string, sides: Partial<CustomTheme> = { dark }) => ({
  name,
  ...sides,
})
const stored = () => localStorage.getItem(CUSTOM_THEMES_KEY)

describe('color themes of the user', () => {
  it('lists one row a theme, added or replaced, and none for the others', () => {
    writeCustomThemes({ a: theme('A'), b: theme('B'), kept: theme('Kept') })
    writeSettingsPatch({ darkTheme: 'custom:b' })
    const rows = diffSettings({
      customThemes: {
        a: theme('A'),
        b: theme('B2', { dark: { ...dark, red: '#FF0000' } }),
        c: theme('C', { light }),
      },
    })
    expect(rows).toEqual([
      {
        key: 'customThemes',
        themeId: 'b',
        before: theme('B'),
        after: theme('B2', { dark: { ...dark, red: '#ff0000' } }),
        inUse: true,
      },
      {
        key: 'customThemes',
        themeId: 'c',
        before: undefined,
        after: theme('C', { light }),
      },
    ])
    expect(applySettings(rows)).toBe(2)
    expect(Object.values(readCustomThemes()).map((t) => t.name)).toEqual([
      'A',
      'B2',
      'Kept',
      'C',
    ])
  })

  it('says a theme is in use only for a mode it has', () => {
    writeSettingsPatch({ lightTheme: 'custom:a' })
    const [row] = diffSettings({ customThemes: { a: theme('A') } })
    expect(row).not.toHaveProperty('inUse')
    // Named by a setting and not here yet: adding it changes the screen
    const [back] = diffSettings({ customThemes: { a: theme('A', { light }) } })
    expect(back.inUse).toBe(true)
  })

  it('adds a theme and chooses it at once', () => {
    const rows = diffSettings({
      darkTheme: 'custom:new',
      lightTheme: 'custom:new',
      customThemes: { new: theme('New') },
    })
    expect(rows.map((r) => [r.key, r.skip, r.chosenName])).toEqual([
      ['customThemes', undefined, undefined],
      // It has no light side
      ['lightTheme', 'noTheme', undefined],
      ['darkTheme', undefined, 'New'],
    ])
    expect(applySettings(rows)).toBe(2)
    expect(readSettings().darkTheme).toBe('custom:new')
    expect(readSettings().lightTheme).toBe('auto')
  })

  it('skips a theme that is not one, with the choice of it', () => {
    const bad = theme('Bad', { dark: { ...dark, red: 'red' } })
    const rows = diffSettings({
      customThemes: { bad, Bad: theme('Bad') },
      darkTheme: 'custom:bad',
    })
    expect(rows).toEqual([
      {
        key: 'customThemes',
        themeId: 'bad',
        before: undefined,
        after: bad,
        skip: 'invalid',
      },
      {
        key: 'customThemes',
        themeId: 'Bad',
        before: undefined,
        after: theme('Bad'),
        skip: 'invalid',
      },
      {
        key: 'darkTheme',
        before: 'auto',
        after: 'custom:bad',
        skip: 'noTheme',
      },
    ])
    expect(applySettings(rows)).toBe(0)
    expect(stored()).toBeNull()
  })

  it('has no room for a thirteenth, nor for a choice of it', () => {
    writeCustomThemes(
      Object.fromEntries(
        Array.from({ length: CUSTOM_THEMES_MAX - 1 }, (_, i) => [
          `t${i}`,
          theme(`T${i}`),
        ]),
      ),
    )
    const rows = diffSettings({
      customThemes: {
        t0: theme('T0 again'),
        twelfth: theme('Twelfth'),
        thirteenth: theme('Thirteenth'),
      },
      darkTheme: 'custom:thirteenth',
    })
    expect(rows.map((r) => [r.themeId ?? r.key, r.skip])).toEqual([
      ['t0', undefined],
      ['twelfth', undefined],
      ['thirteenth', 'themesFull'],
      ['darkTheme', 'noTheme'],
    ])
    expect(applySettings(rows)).toBe(2)
    expect(Object.keys(readCustomThemes())).toHaveLength(CUSTOM_THEMES_MAX)
  })

  it('names the themes there are when the value is no object of themes', () => {
    writeCustomThemes({ a: theme('A') })
    for (const value of [[], {}, 'x'])
      expect(diffSettings({ customThemes: value })).toEqual([
        { key: 'customThemes', before: ['A'], after: value, skip: 'invalid' },
      ])
  })

  it('stops when another tab added the theme while the table was open', () => {
    const values = {
      customThemes: { mine: theme('Mine') },
      editorVim: true,
    }
    const rows = diffSettings(values)
    writeCustomThemes({ mine: theme('Of the other tab') })
    const result = applyReviewed(values, rows)
    if (!('changed' in result)) throw new Error('applied')
    expect(result.changed[0]).toMatchObject({
      themeId: 'mine',
      before: theme('Of the other tab'),
    })
    // Nothing at all was applied
    expect(readSettings().editorVim).toBe(false)
    expect(readCustomThemes().mine.name).toBe('Of the other tab')
    // Reviewed again, it is
    expect(applyReviewed(values, result.changed)).toEqual({ applied: 2 })
    expect(readCustomThemes().mine.name).toBe('Mine')
  })

  it('changes nothing where the storage refuses the themes or the choice', () => {
    writeCustomThemes({ mine: theme('Before') })
    const values = {
      customThemes: { mine: theme('Mine'), other: theme('Other') },
      darkTheme: 'custom:mine',
    }
    const kept = stored()
    const setItem = Storage.prototype.setItem
    for (const refused of [CUSTOM_THEMES_KEY, 'termote-settings']) {
      const spy = vi
        .spyOn(Storage.prototype, 'setItem')
        .mockImplementation(function (this: Storage, key, value) {
          if (key === refused) throw new DOMException('', 'QuotaExceededError')
          setItem.call(this, key, value)
        })
      expect(applyReviewed(values, diffSettings(values))).toEqual({
        failed: true,
      })
      spy.mockRestore()
      expect(stored()).toBe(kept)
      expect(readSettings().darkTheme).toBe('auto')
    }
  })

  it('has nothing to undo when only the settings are refused', () => {
    const spy = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new DOMException('', 'QuotaExceededError')
      })
    expect(applySettings(diffSettings({ editorVim: true }))).toBeNull()
    spy.mockRestore()
  })

  it('travels with an export, twelve full ones too', () => {
    expect(JSON.parse(exportSettings()).values).not.toHaveProperty(
      'customThemes',
    )
    const every = (side: typeof dark) => ({
      ...Object.fromEntries(SIDE_FIELDS.map((f) => [f, '#a1b2c3'])),
      ...side,
    })
    const themes = Object.fromEntries(
      Array.from({ length: CUSTOM_THEMES_MAX }, (_, i) => [
        `${i}`.padEnd(40, 'x'),
        theme('😀'.repeat(THEME_NAME_MAX), {
          dark: every(dark),
          light: every(light),
        }),
      ]),
    )
    expect(writeCustomThemes(themes)).toBe('ok')
    writeSettingsPatch({ lightTheme: `custom:${'3'.padEnd(40, 'x')}` })
    const parsed = parseImport(exportSettings())
    if (!('values' in parsed)) throw new Error(parsed.error)
    localStorage.clear()
    const rows = diffSettings(parsed.values)
    expect(rows.every((r) => !r.skip)).toBe(true)
    applySettings(rows)
    expect(readCustomThemes()).toEqual(themes)
    expect(diffSettings(parsed.values)).toEqual([])
  })

  it('takes a mode back to the style when its theme loses that side', () => {
    writeCustomThemes({ a: theme('A', { dark, light }) })
    writeSettingsPatch({ lightTheme: 'custom:a', darkTheme: 'custom:a' })
    const rows = diffSettings({ customThemes: { a: theme('A') } })
    expect(rows.slice(1)).toEqual([
      { key: 'lightTheme', before: 'custom:a', after: 'auto' },
    ])
    expect(applySettings(rows)).toBe(2)
    expect(readSettings()).toMatchObject({
      lightTheme: 'auto',
      darkTheme: 'custom:a',
    })
    // A choice that does not apply does not keep the mode from going back
    writeCustomThemes({ a: theme('A', { dark, light }) })
    writeSettingsPatch({ lightTheme: 'custom:a' })
    expect(
      diffSettings({ customThemes: { a: theme('A') }, lightTheme: 'nope' })
        .slice(1)
        .map((r) => [r.key, r.skip]),
    ).toEqual([
      ['lightTheme', 'invalid'],
      ['lightTheme', undefined],
    ])
    const kept = diffSettings({
      customThemes: { a: theme('A') },
      lightTheme: 'custom:a',
    })
    expect(kept.slice(1).map((r) => [r.key, r.skip, r.after])).toEqual([
      ['lightTheme', 'noTheme', 'custom:a'],
      ['lightTheme', undefined, 'auto'],
    ])
    expect(applySettings(kept)).toBe(2)
    expect(readSettings().lightTheme).toBe('auto')
    // The proposal says itself what that mode takes
    writeCustomThemes({ a: theme('A', { dark, light }) })
    writeCustomThemes({ b: theme('B', { light }) })
    writeSettingsPatch({ lightTheme: 'custom:a' })
    expect(
      diffSettings({ customThemes: { a: theme('A') }, lightTheme: 'custom:b' })
        .slice(1)
        .map((r) => [r.key, r.skip, r.after]),
    ).toEqual([['lightTheme', undefined, 'custom:b']])
  })

  it('asks again when a chosen theme got other colors under its name', () => {
    writeCustomThemes({ a: theme('A') })
    const values = { darkTheme: 'custom:a' }
    const rows = diffSettings(values)
    const red = theme('A', { dark: { ...dark, red: '#ff0000' } })
    localStorage.setItem(CUSTOM_THEMES_KEY, JSON.stringify({ a: red }))
    const result = applyReviewed(values, rows)
    if (!('changed' in result)) throw new Error('applied')
    expect(readSettings().darkTheme).toBe('auto')
    expect(applyReviewed(values, result.changed)).toEqual({ applied: 1 })
  })

  it('shows an entry it cannot read before replacing it, and puts it back', () => {
    const newer = { name: 'Newer', sepia: dark }
    localStorage.setItem(CUSTOM_THEMES_KEY, JSON.stringify({ a: newer }))
    const kept = stored()
    const values = { customThemes: { a: theme('A') }, editorVim: true }
    const rows = diffSettings(values)
    expect(rows[0]).toMatchObject({ before: newer, after: theme('A') })
    const setItem = Storage.prototype.setItem
    const spy = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(function (this: Storage, key, value) {
        if (key === 'termote-settings') throw new DOMException('', 'Quota')
        setItem.call(this, key, value)
      })
    expect(applyReviewed(values, rows)).toEqual({ failed: true })
    spy.mockRestore()
    expect(stored()).toBe(kept)
  })

  it('says a part went through when the themes cannot be put back', () => {
    const values = {
      customThemes: { a: theme('A') },
      darkTheme: 'custom:a',
    }
    const rows = diffSettings(values)
    const setItem = Storage.prototype.setItem
    let writes = 0
    const spy = vi
      .spyOn(Storage.prototype, 'removeItem')
      .mockImplementation(() => {
        throw new DOMException('', 'QuotaExceededError')
      })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
      this: Storage,
      key,
      value,
    ) {
      if (writes++) throw new DOMException('', 'QuotaExceededError')
      setItem.call(this, key, value)
    })
    const result = applyReviewed(values, rows)
    spy.mockRestore()
    vi.restoreAllMocks()
    // The theme is here now; choosing it is what is left
    if (!('partial' in result)) throw new Error('not partial')
    expect(result.partial.map((r) => r.key)).toEqual(['darkTheme'])
    expect(applyReviewed(values, result.partial)).toEqual({ applied: 1 })
  })
  it('keeps the reset of a mode in the table after a change in part', () => {
    writeCustomThemes({ a: theme('A', { dark, light }) })
    writeSettingsPatch({ lightTheme: 'custom:a' })
    const values = { customThemes: { a: theme('A') } }
    const rows = diffSettings(values)
    expect(rows.map((r) => r.key)).toEqual(['customThemes', 'lightTheme'])
    const setItem = Storage.prototype.setItem
    let writes = 0
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
      this: Storage,
      key,
      value,
    ) {
      if (writes++) throw new DOMException('', 'QuotaExceededError')
      setItem.call(this, key, value)
    })
    const result = applyReviewed(values, rows)
    vi.restoreAllMocks()
    if (!('partial' in result)) throw new Error('not partial')
    expect(result.partial).toEqual([
      { key: 'lightTheme', before: 'custom:a', after: 'auto' },
    ])
    expect(applyReviewed(values, result.partial)).toEqual({ applied: 1 })
    expect(readSettings().lightTheme).toBe('auto')
  })

  it('leaves the choice of a theme the values do not name', () => {
    writeCustomThemes({ a: theme('A') })
    writeSettingsPatch({ lightTheme: 'custom:a' })
    expect(diffSettings({ customThemes: { b: theme('B') } })).toHaveLength(1)
  })
})
