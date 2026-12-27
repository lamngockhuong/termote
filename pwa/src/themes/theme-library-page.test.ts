// What the website's theme library page is built from: the app's own modules,
// read by website/src/theme-library.ts, which has no test runner of its own
import { describe, expect, it } from 'vitest'
import {
  libraryThemes,
  readTheme,
  scriptJson,
} from '../../../website/src/theme-library'
import library from '../../../website/src/theme-library.json'
import { deriveTheme, type ThemeSide } from './derive-theme'
import { themeFile } from './parse-theme'

const dark: ThemeSide = { background: '#101010', foreground: '#eeeeee' }
const light: ThemeSide = { background: '#fafafa', foreground: '#222222' }

describe('theme library page', () => {
  it('shows every theme of the list, by name', () => {
    const themes = libraryThemes()
    expect(themes.map((t) => t.id).sort()).toEqual(
      library.themes.map((t) => t.id).sort(),
    )
    const names = themes.map((t) => t.name)
    expect(names).toEqual([...names].sort((a, b) => a.localeCompare(b, 'en')))
  })

  it('draws a theme in the colors the app derives', () => {
    for (const { id, text, sides } of libraryThemes()) {
      const theme = readTheme(id, text)
      expect(sides.length).toBeGreaterThan(0)
      for (const { mode, derived } of sides)
        expect(derived).toEqual(deriveTheme(theme[mode] as ThemeSide, mode))
    }
  })

  it('reads a theme with both sides', () => {
    const theme = { name: 'Both', dark, light }
    expect(readTheme('both', themeFile(theme))).toEqual(theme)
  })

  it('stops the build at a file the app refuses, or none, and names it', () => {
    const text = themeFile({ name: 'Bad', dark: { ...dark, red: 'red' } })
    expect(() => readTheme('bad', text)).toThrow(/themes\/bad\.json.*dark\.red/)
    expect(() => readTheme('gone', undefined)).toThrow(/themes\/gone\.json/)
  })

  it('puts text in a script that cannot end it, and gives it back', () => {
    const value = { a: '</script><!--<script>\n\u2028"\\' }
    const json = scriptJson(value)
    expect(json).not.toContain('<')
    expect(JSON.parse(json)).toEqual(value)
  })
})
