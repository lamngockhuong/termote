import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { readSettings, writeSettingsPatch } from '../hooks/use-settings'
import {
  CUSTOM_THEMES_KEY,
  CUSTOM_THEMES_MAX,
  customTheme,
  readCustomThemes,
  replacedTheme,
  themeId,
  useCustomThemes,
  writeCustomThemes,
} from './custom-themes'
import { deleteTheme, saveAndUse } from './manage-themes'
import type { CustomTheme } from './parse-theme'
import { chosenTheme, themeName, themeOptions } from './theme-choice'

const dark = { background: '#181613', foreground: '#d8d0c3' }
const light = { background: '#faf7f0', foreground: '#3a342a' }
const theme = (name: string, sides: Partial<CustomTheme> = { dark }) => ({
  name,
  ...sides,
})
const stored = () => JSON.parse(localStorage.getItem(CUSTOM_THEMES_KEY) ?? '{}')
// Another tab writes: the storage changes and this tab is told only later
const otherTab = (themes: Record<string, unknown>) =>
  localStorage.setItem(CUSTOM_THEMES_KEY, JSON.stringify(themes))
const told = (key: string | null) =>
  window.dispatchEvent(new StorageEvent('storage', { key }))

const full = (refused?: string) => {
  const setItem = Storage.prototype.setItem
  return vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
    this: Storage,
    key,
    value,
  ) {
    if (!refused || key === refused)
      throw new DOMException('', 'QuotaExceededError')
    setItem.call(this, key, value)
  })
}

beforeEach(() => localStorage.clear())
afterEach(() => vi.restoreAllMocks())

describe('the themes kept', () => {
  it('keeps what another tab wrote before this one was told', () => {
    writeCustomThemes({ a: theme('A') })
    otherTab({ a: theme('A'), b: theme('B') })
    expect(writeCustomThemes({ c: theme('C') })).toBe('ok')
    expect(Object.keys(stored())).toEqual(['a', 'b', 'c'])
  })

  it('leaves an entry it cannot read out, and in the storage', () => {
    const newer = { name: 'Newer', sepia: dark }
    otherTab({ newer, 'Bad id': theme('X'), a: theme('A'), n: null })
    expect(readCustomThemes()).toEqual({ a: theme('A') })
    writeCustomThemes({ a: null })
    expect(stored()).toEqual({ newer, 'Bad id': theme('X'), n: null })
  })

  it.each(['[]', '5', 'null', '{'])('reads %s as no themes', (json) => {
    localStorage.setItem(CUSTOM_THEMES_KEY, json)
    expect(readCustomThemes()).toEqual({})
    expect(writeCustomThemes({ a: theme('A') })).toBe('ok')
    expect(readCustomThemes()).toEqual({ a: theme('A') })
  })

  it('looks an id up among the themes only', () => {
    expect(customTheme('constructor')).toBeUndefined()
    writeCustomThemes({ constructor: theme('C') })
    expect(customTheme('constructor')).toEqual(theme('C'))
    localStorage.setItem(
      CUSTOM_THEMES_KEY,
      `{"__proto__":${JSON.stringify(theme('P'))}}`,
    )
    expect(readCustomThemes()).toEqual({})
    expect(customTheme('__proto__')).toBeUndefined()
  })

  it('takes twelve, and replaces or deletes one when there are more', () => {
    const many = (n: number) =>
      Object.fromEntries(
        Array.from({ length: n }, (_, i) => [`t${i}`, theme(`T${i}`)]),
      )
    expect(writeCustomThemes(many(CUSTOM_THEMES_MAX))).toBe('ok')
    expect(writeCustomThemes({ more: theme('More') })).toBe('full')
    expect(stored()).toEqual(many(CUSTOM_THEMES_MAX))
    otherTab(many(CUSTOM_THEMES_MAX + 2))
    expect(writeCustomThemes({ t0: theme('New') })).toBe('ok')
    expect(writeCustomThemes({ t0: null })).toBe('ok')
  })

  it('removes the key with the last theme', () => {
    writeCustomThemes({ a: theme('A') })
    writeCustomThemes({ a: null })
    expect(localStorage.getItem(CUSTOM_THEMES_KEY)).toBeNull()
  })

  it('says when the storage refuses, and reads none where it is blocked', () => {
    full()
    expect(writeCustomThemes({ a: theme('A') })).toBe('failed')
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('', 'SecurityError')
    })
    expect(readCustomThemes()).toEqual({})
    expect(writeCustomThemes({ a: theme('A') })).toBe('failed')
  })

  it('shows a change of this tab and of another, but of no other key', () => {
    const { result, unmount } = renderHook(() => useCustomThemes())
    const second = renderHook(() => useCustomThemes())
    act(() => {
      writeCustomThemes({ a: theme('A') })
    })
    expect(result.current).toEqual({ a: theme('A') })
    otherTab({ b: theme('B') })
    act(() => {
      told('other')
    })
    expect(result.current).toEqual({ a: theme('A') })
    act(() => {
      told(CUSTOM_THEMES_KEY)
    })
    expect(result.current).toEqual({ b: theme('B') })
    localStorage.clear()
    act(() => {
      told(null)
    })
    expect(result.current).toEqual({})
    second.unmount()
    unmount()
  })
})

describe('the colors of a theme kept', () => {
  it('stay the same object until they change, then are another', () => {
    writeCustomThemes({ a: theme('A', { dark, light }) })
    const night = chosenTheme('custom:a', 'dark', 'auto')
    const day = chosenTheme('custom:a', 'light', 'auto')
    expect(night?.terminal.background).toBe(dark.background)
    writeCustomThemes({ b: theme('B') })
    expect(chosenTheme('custom:a', 'dark', 'auto')).toBe(night)
    // Only the dark side is another
    const changed = { ...dark, background: '#000000' }
    writeCustomThemes({ a: theme('A', { dark: changed, light }) })
    expect(chosenTheme('custom:a', 'dark', 'auto')).not.toBe(night)
    expect(chosenTheme('custom:a', 'dark', 'auto')?.terminal.background).toBe(
      '#000000',
    )
    expect(chosenTheme('custom:a', 'light', 'auto')).toBe(day)
  })

  it('come first among the themes of their mode, and show as auto when gone', () => {
    writeCustomThemes({ a: theme('A') })
    const options = themeOptions('dark')
    expect(options[0]).toMatchObject({ choice: 'custom:a', name: 'A' })
    expect(themeOptions('dark')).toBe(options)
    expect(themeOptions('light')[0].choice).not.toBe('custom:a')
    expect(themeName('custom:a', 'light')).toBeUndefined()
    writeCustomThemes({ a: null })
    expect(themeOptions('dark')[0].choice).not.toBe('custom:a')
    expect(chosenTheme('custom:a', 'dark', 'auto')).toBeUndefined()
  })
})

describe('the id of an import', () => {
  it('is made from the whole theme, whatever its name', () => {
    const ids = ['Hổ phách', 'Hồ phách', '琥珀'].map((n) => themeId(theme(n)))
    expect(new Set(ids).size).toBe(3)
    for (const id of ids) expect(id).toMatch(/^[0-9a-f]{8}$/)
    expect(themeId(theme('A'))).toBe(themeId(theme('A')))
  })

  it('names the theme it replaces: the same name first, then the same id', () => {
    const a = theme('Hổ')
    const id = themeId(a)
    expect(replacedTheme(a, {})).toBeUndefined()
    expect(replacedTheme(a, { x: theme('Other') })).toBeUndefined()
    expect(replacedTheme(a, { x: theme('Hổ'.normalize('NFD')) })).toBe('x')
    expect(replacedTheme(a, { [id]: theme('Other') })).toBe(id)
    expect(replacedTheme(a, { x: theme('Hổ'), [id]: a })).toBe(id)
    expect(replacedTheme(a, { x: theme('Hổ'), [id]: theme('Z') })).toBe('x')
  })
})

describe('saving and deleting', () => {
  it('uses a theme for the modes it has, under the id it had', () => {
    expect(saveAndUse(theme('A', { dark, light }))).toBe('ok')
    const choice = `custom:${themeId(theme('A', { dark, light }))}`
    expect(readSettings()).toMatchObject({
      lightTheme: choice,
      darkTheme: choice,
    })
    writeSettingsPatch({ lightTheme: 'auto' })
    const other = theme('A', { dark: { ...dark, red: '#ff0000' } })
    expect(saveAndUse(other)).toBe('ok')
    expect(readSettings()).toMatchObject({
      lightTheme: 'auto',
      darkTheme: choice,
    })
    expect(Object.values(readCustomThemes())).toEqual([other])
  })

  it('uses a light theme for the light mode only', () => {
    saveAndUse(theme('Day', { light }))
    expect(readSettings().darkTheme).toBe('auto')
    expect(readSettings().lightTheme).toMatch(/^custom:/)
  })

  it('saves nothing when it cannot also be chosen', () => {
    writeCustomThemes({ a: theme('A') })
    const spy = full('termote-settings')
    expect(saveAndUse(theme('A', { light }))).toBe('failed')
    expect(saveAndUse(theme('B'))).toBe('failed')
    expect(readCustomThemes()).toEqual({ a: theme('A') })
    spy.mockRestore()
    full()
    expect(saveAndUse(theme('B'))).toBe('failed')
  })

  it('puts the modes that used a deleted theme back to auto', () => {
    const both = theme('A', { dark, light })
    writeCustomThemes({ a: both, b: both })
    writeSettingsPatch({ lightTheme: 'custom:a', darkTheme: 'custom:b' })
    expect(deleteTheme('a')).toBe('ok')
    expect(readSettings()).toMatchObject({
      lightTheme: 'auto',
      darkTheme: 'custom:b',
    })
    expect(deleteTheme('b')).toBe('ok')
    expect(readSettings().darkTheme).toBe('auto')
  })

  it('deletes one no mode uses, and says when the storage refuses', () => {
    writeCustomThemes({ a: theme('A'), b: theme('B') })
    expect(deleteTheme('a')).toBe('ok')
    writeSettingsPatch({ darkTheme: 'custom:b' })
    writeCustomThemes({ c: theme('C') })
    // The settings alone refuse: the theme stays, to delete again
    const spy = full('termote-settings')
    expect(deleteTheme('b')).toBe('failed')
    expect(readSettings().darkTheme).toBe('custom:b')
    expect(themeName('custom:b', 'dark')).toBe('B')
    spy.mockRestore()
    writeCustomThemes({ d: theme('D') })
    full()
    expect(deleteTheme('c')).toBe('failed')
  })

  describe('a storage that refuses to undo', () => {
    // The key's writes fail once it has had this many
    const failAfter = (limits: Record<string, number>) => {
      const setItem = Storage.prototype.setItem
      return vi
        .spyOn(Storage.prototype, 'setItem')
        .mockImplementation(function (this: Storage, key, value) {
          if (limits[key] === 0)
            throw new DOMException('', 'QuotaExceededError')
          limits[key]--
          setItem.call(this, key, value)
        })
    }

    it('says a replaced theme went through in part', () => {
      writeCustomThemes({ a: theme('A') })
      failAfter({ [CUSTOM_THEMES_KEY]: 1, 'termote-settings': 0 })
      expect(saveAndUse(theme('A', { light }))).toBe('partial')
      expect(readCustomThemes()).toEqual({ a: theme('A', { light }) })
    })

    it('puts the choice back when the theme cannot be deleted, or says so', () => {
      writeCustomThemes({ a: theme('A'), b: theme('B') })
      writeSettingsPatch({ darkTheme: 'custom:a' })
      const spy = failAfter({ [CUSTOM_THEMES_KEY]: 0, 'termote-settings': 2 })
      expect(deleteTheme('a')).toBe('failed')
      expect(readSettings().darkTheme).toBe('custom:a')
      spy.mockRestore()
      failAfter({ [CUSTOM_THEMES_KEY]: 0, 'termote-settings': 1 })
      expect(deleteTheme('a')).toBe('partial')
      expect(readSettings().darkTheme).toBe('auto')
      expect(Object.keys(readCustomThemes())).toEqual(['a', 'b'])
    })

    it('gives back only the choice it took, and not over a newer one', () => {
      const both = { name: 'Both', dark, light }
      const choices = { lightTheme: 'custom:b', darkTheme: 'custom:a' }
      writeCustomThemes({ a: both, b: both })
      writeSettingsPatch(choices)
      // Another tab chooses while the write of the themes is refused
      const setItem = Storage.prototype.setItem
      let other = {}
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
        this: Storage,
        key,
        value,
      ) {
        if (key !== CUSTOM_THEMES_KEY) return setItem.call(this, key, value)
        const saved = JSON.parse(this.getItem('termote-settings') as string)
        const json = JSON.stringify({ ...saved, ...other })
        setItem.call(this, 'termote-settings', json)
        throw new DOMException('', 'QuotaExceededError')
      })
      other = { lightTheme: 'auto' }
      expect(deleteTheme('a')).toBe('failed')
      expect(readSettings()).toMatchObject({
        lightTheme: 'auto',
        darkTheme: 'custom:a',
      })
      other = { darkTheme: 'custom:b' }
      expect(deleteTheme('a')).toBe('failed')
      expect(readSettings().darkTheme).toBe('custom:b')
    })

    it('resets a choice a save in part left behind when saved again', () => {
      writeCustomThemes({ a: theme('A', { dark, light }) })
      writeSettingsPatch({ lightTheme: 'custom:a' })
      const spy = failAfter({ [CUSTOM_THEMES_KEY]: 1, 'termote-settings': 0 })
      expect(saveAndUse(theme('A'))).toBe('partial')
      expect(readSettings().lightTheme).toBe('custom:a')
      spy.mockRestore()
      expect(saveAndUse(theme('A'))).toBe('ok')
      expect(readSettings()).toMatchObject({
        lightTheme: 'auto',
        darkTheme: 'custom:a',
      })
    })
  })

  it('gives a changed theme no key for the side it lacks', () => {
    writeCustomThemes({ a: theme('A') })
    readCustomThemes()
    writeCustomThemes({ a: theme('A', { dark: { ...dark, red: '#ff0000' } }) })
    expect(Object.keys(readCustomThemes().a)).toEqual(['name', 'dark'])
  })
})
