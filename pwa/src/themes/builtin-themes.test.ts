import { describe, expect, it } from 'vitest'
import licenses from '../../public/theme-licenses.txt?raw'
import { BUILTIN_THEMES } from './builtin-themes'
import { luminance } from './color-math'

const names = (mode: 'light' | 'dark') =>
  BUILTIN_THEMES.filter((t) => t.mode === mode).map((t) => t.name)

describe('built-in themes', () => {
  it('lists the dark and the light ones', () => {
    expect(names('dark')).toEqual([
      'Amber',
      'Charcoal',
      'Codex',
      'Black',
      'Catppuccin Mocha',
      'Tokyo Night',
      'Gruvbox',
      'One Dark',
      'Solarized',
      'Kanagawa',
      'Rosé Pine',
      'Dracula',
      'Nord',
      'Vesper',
    ])
    expect(names('light')).toEqual([
      'Amber',
      'Charcoal',
      'Codex',
      'Catppuccin Latte',
      'Tokyo Night Day',
      'Gruvbox Light',
      'One Light',
      'Solarized Light',
      'Kanagawa Lotus',
      'Rosé Pine Dawn',
    ])
  })

  it('gives each one an id of its own that a setting can hold', () => {
    const ids = BUILTIN_THEMES.map((t) => t.id)
    expect(new Set(ids).size).toBe(ids.length)
    for (const id of ids) expect(id).toMatch(/^[a-z0-9-]{1,40}$/)
    expect(ids).not.toContain('auto')
  })

  it.each(BUILTIN_THEMES)('$id holds #rrggbb colours of its mode', (theme) => {
    for (const [key, value] of Object.entries(theme.side)) {
      expect(value, key).toMatch(/^#[0-9a-f]{6}$/)
    }
    const { background, foreground } = theme.side
    expect(luminance(background) < luminance(foreground)).toBe(
      theme.mode === 'dark',
    )
  })

  it.each(BUILTIN_THEMES)('$id is credited in theme-licenses.txt', (theme) => {
    const line = new RegExp(`^${theme.name} \\(${theme.mode}\\)`, 'm')
    expect(licenses).toMatch(line)
  })
})
