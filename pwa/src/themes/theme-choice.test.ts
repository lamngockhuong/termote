import { describe, expect, it } from 'vitest'
import schemaJson from '../../../server/pwa_settings_schema.json?raw'
import { BUILTIN_THEMES } from './builtin-themes'
import {
  chosenTheme,
  resolveThemeChoice,
  themeName,
  validThemeChoice,
} from './theme-choice'

describe('theme choice', () => {
  it.each(['auto', 'dracula', 'not-known-here', 'custom:3f2a9c01'])(
    'keeps %s as saved',
    (choice) => expect(resolveThemeChoice(choice)).toBe(choice),
  )

  it.each([
    undefined,
    null,
    5,
    ['dracula'],
    '',
    'Dracula',
    'a b',
    'custom:',
    'other:x',
    'custom:custom:x',
    'a\n',
    'a'.repeat(41),
    `custom:${'a'.repeat(41)}`,
  ])('reads %j as auto', (choice) =>
    expect(resolveThemeChoice(choice)).toBe('auto'),
  )

  it('takes a built-in theme for its own mode only', () => {
    expect(validThemeChoice('dracula', 'dark')).toBe(true)
    expect(validThemeChoice('dracula', 'light')).toBe(false)
    expect(validThemeChoice('auto', 'light')).toBe(true)
    expect(validThemeChoice('custom:mine', 'light')).toBe(true)
    expect(validThemeChoice('constructor', 'dark')).toBe(false)
  })

  // The server refuses a proposal that names another one
  it.each(['light', 'dark'] as const)(
    'has the server list the %s ones',
    (m) => {
      const { keys } = JSON.parse(schemaJson) as {
        keys: { key: string; type: string; values: string[] }[]
      }
      const spec = keys.find((k) => k.key === `${m}Theme`)!
      expect(spec.type).toBe('themeChoice')
      expect(spec.values).toEqual([
        'auto',
        ...BUILTIN_THEMES.filter((t) => t.mode === m).map((t) => t.id),
      ])
    },
  )

  it('names a theme there is, and no other', () => {
    expect(themeName('rose-pine', 'dark')).toBe('Rosé Pine')
    expect(themeName('rose-pine', 'light')).toBeUndefined()
    expect(themeName('custom:mine', 'dark')).toBeUndefined()
  })
})

describe('chosenTheme', () => {
  it('shows a theme that is not here, or of the other mode, as auto', () => {
    for (const choice of ['auto', 'nope', 'custom:mine', 'solarized-light'])
      expect(chosenTheme(choice, 'dark', 'auto')).toBeUndefined()
  })

  it('gives the same object until a colour changes, not the id', () => {
    const theme = BUILTIN_THEMES.find((t) => t.id === 'dracula')!
    const own = theme.side
    const first = chosenTheme('dracula', 'dark', 'auto')!
    expect(chosenTheme('dracula', 'dark', 'auto')).toBe(first)
    expect(chosenTheme('dracula', 'dark', 'teal')).not.toBe(first)
    try {
      theme.side = { ...own, background: '#101010' }
      const changed = chosenTheme('dracula', 'dark', 'auto')!
      expect(changed).not.toBe(first)
      expect(changed.terminal.background).toBe('#101010')
    } finally {
      theme.side = own
    }
  })
})
