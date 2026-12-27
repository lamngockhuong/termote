// The website's theme library: every file must be one this app imports, and
// credited. scripts/import-library-themes.mjs writes them.
import { describe, expect, it } from 'vitest'
import licenses from '../../../website/public/themes/licenses.txt?raw'
import library from '../../../website/src/theme-library.json'
import { BUILTIN_THEMES } from './builtin-themes'
import { deriveTheme, type ThemeMode, type ThemeSide } from './derive-theme'
import {
  type CustomTheme,
  parseThemeFile,
  SIDE_FIELDS,
  themeFile,
  themeProblem,
} from './parse-theme'
import { faintColors, fittedColors } from './theme-notes'

interface Credit {
  author: string
  license: string
  copyright: string
  source: string
  licenseUrl: string
}

interface Listed extends Credit {
  id: string
  from?: string
  basedOn?: Credit
}

const ALLOWED = [
  'MIT',
  'ISC',
  '0BSD',
  'Zlib',
  'Apache-2.0',
  'CC0-1.0',
  'Unlicense',
]
// Terminal colors hard to read that a dark theme may have
const FAINT_MAX = 2

const LISTED: Listed[] = library.themes
// Termote's own, which come from no collection
const OWN = LISTED.filter((t) => t.from === undefined)
const FILES = Object.fromEntries(
  Object.entries(
    import.meta.glob<string>('../../../website/public/themes/*.json', {
      query: '?raw',
      import: 'default',
      eager: true,
    }),
  ).map(([path, text]) => [path.replace(/^.*\/|\.json$/g, ''), text]),
)

function parsed(id: string): CustomTheme {
  const result = parseThemeFile(FILES[id])
  if ('problem' in result)
    throw new Error(`${id}: ${JSON.stringify(result.problem)}`)
  return result.theme
}

const sides = (theme: CustomTheme) =>
  (['dark', 'light'] as const).flatMap((mode): [ThemeMode, ThemeSide][] => {
    const side = theme[mode]
    return side ? [[mode, side]] : []
  })

// Equal for equal colors, whatever the order of the fields
const colorsOf = (side: ThemeSide) =>
  JSON.stringify(Object.entries(side).sort(([a], [b]) => (a < b ? -1 : 1)))

function repeated(values: string[]): string[] {
  return values.filter((value, at) => values.indexOf(value) !== at)
}

describe('theme library', () => {
  it('lists the files of the folder, each once', () => {
    expect(LISTED.length).toBeGreaterThan(0)
    expect(LISTED.map((t) => t.id).sort()).toEqual(Object.keys(FILES).sort())
  })

  it.each(LISTED)('$id is a file Termote imports as it is', ({ id }) => {
    expect(id).toMatch(/^[a-z0-9]+(-[a-z0-9]+)*$/)
    const theme = parsed(id)
    expect(themeProblem(theme)).toBeUndefined()
    // Nothing Termote leaves out, and written as Termote exports it
    expect(FILES[id]).toBe(themeFile(theme))
  })

  it.each(LISTED)('$id reads well in the dark terminal', ({ id }) => {
    const { dark } = parsed(id)
    if (dark) expect(faintColors(dark).length).toBeLessThanOrEqual(FAINT_MAX)
  })

  it('has themes of its own, credited to Termote', () => {
    expect(OWN.length).toBeGreaterThanOrEqual(8)
    for (const { author, license, source } of OWN)
      expect({ author, license, source }).toEqual({
        author: 'Termote',
        license: 'MIT',
        source: 'https://github.com/lamngockhuong/termote',
      })
  })

  // Stricter than for the others: Termote draws these exactly as they are
  it.each(OWN)('$id has both sides, whole and with no color to fit', (t) => {
    const theme = parsed(t.id)
    expect(sides(theme).map(([mode]) => mode)).toEqual(['dark', 'light'])
    for (const [mode, side] of sides(theme)) {
      expect(Object.keys(side)).toEqual([...SIDE_FIELDS])
      expect(fittedColors(side, mode, deriveTheme(side, mode))).toEqual([])
      if (mode === 'dark') expect(faintColors(side)).toEqual([])
    }
  })

  it('has no name twice, nor one of a built-in theme', () => {
    const names = [
      ...new Set(BUILTIN_THEMES.map((t) => t.name)),
      ...LISTED.map((t) => parsed(t.id).name),
    ].map((name) => name.toLowerCase())
    expect(repeated(names)).toEqual([])
  })

  it('has no colors twice, nor those of a built-in theme', () => {
    const colors = [
      ...BUILTIN_THEMES.map((t) => colorsOf(t.side)),
      ...LISTED.flatMap((t) =>
        sides(parsed(t.id)).map(([, side]) => colorsOf(side)),
      ),
    ]
    expect(repeated(colors)).toEqual([])
  })

  it.each(LISTED)('$id has a license, credited in licenses.txt', (theme) => {
    const { id, from, basedOn } = theme
    const at = licenses.indexOf(`\n${parsed(id).name}\n  File:    ${id}.json\n`)
    expect(at).toBeGreaterThanOrEqual(0)
    const entry = licenses.slice(at, licenses.indexOf('\n\n', at))
    for (const credit of basedOn ? [theme, basedOn] : [theme]) {
      expect(ALLOWED).toContain(credit.license)
      for (const link of [credit.source, credit.licenseUrl]) {
        expect(link).toMatch(/^https:\/\//)
        expect(entry).toContain(link)
      }
      expect(entry).toContain(`Author:  ${credit.author}`)
      expect(entry).toContain(`License: ${credit.license}, ${credit.copyright}`)
      expect(licenses).toContain(`\nThe ${credit.license} license, under`)
      // The license as it was read, not what a branch holds later
      if (from) expect(credit.licenseUrl).toMatch(/\/blob\/[0-9a-f]{40}\//)
    }
  })
})
