import { describe, expect, it } from 'vitest'
import { TEXT_CONTRAST } from './contrast-pairs'
import { deriveTheme } from './derive-theme'
import {
  type CustomTheme,
  parseThemeFile,
  SIDE_FIELDS,
  THEME_FILE_MAX_BYTES,
  type ThemeProblem,
  themeFile,
  themeProblem,
} from './parse-theme'
import { SAMPLE_THEME } from './sample-theme'
import { faintColors, fittedColors } from './theme-notes'

// As the Dracula project publishes it for Windows Terminal
const DRACULA = `{
  "name": "Dracula",
  "cursorColor": "#F8F8F2",
  "selectionBackground": "#44475A",
  "background": "#282A36",
  "foreground": "#F8F8F2",
  "black": "#21222C",
  "blue": "#BD93F9",
  "cyan": "#8BE9FD",
  "green": "#50FA7B",
  "purple": "#FF79C6",
  "red": "#FF5555",
  "white": "#F8F8F2",
  "yellow": "#F1FA8C",
  "brightBlack": "#6272A4",
  "brightBlue": "#D6ACFF",
  "brightCyan": "#A4FFFF",
  "brightGreen": "#69FF94",
  "brightPurple": "#FF92DF",
  "brightRed": "#FF6E6E",
  "brightWhite": "#FFFFFF",
  "brightYellow": "#FFFFA5"
}`

const dark = { background: '#181613', foreground: '#d8d0c3' }
const light = { background: '#faf7f0', foreground: '#3a342a' }
const file = (rest: object) =>
  JSON.stringify({ termote: 'theme', v: 1, name: 'Mine', ...rest })

function read(text: string): CustomTheme {
  const parsed = parseThemeFile(text)
  if ('problem' in parsed) throw new Error(JSON.stringify(parsed.problem))
  return parsed.theme
}
function problemOf(text: string): ThemeProblem | undefined {
  const parsed = parseThemeFile(text)
  return 'problem' in parsed ? parsed.problem : undefined
}

describe('parseThemeFile', () => {
  it('reads a Windows Terminal scheme as the side its colors are of', () => {
    const theme = read(DRACULA)
    expect(theme.name).toBe('Dracula')
    expect(theme.light).toBeUndefined()
    expect(theme.dark).toMatchObject({
      background: '#282a36',
      purple: '#ff79c6',
      brightWhite: '#ffffff',
    })
    expect(read(JSON.stringify({ name: 'Day', ...light })).light).toEqual(light)
  })

  it('reads its own file, both sides, leaving out what it does not know', () => {
    expect(
      read(
        file({
          name: '  Hổ phách ',
          author: 'x',
          dark: { ...dark, Red: '#ff0000', css: 'body{}' },
          light,
        }),
      ),
    ).toEqual({ name: 'Hổ phách', dark, light })
  })

  it('gives back what it wrote', () => {
    for (const theme of [read(DRACULA), SAMPLE_THEME])
      expect(read(themeFile(theme))).toEqual(theme)
  })

  it.each<[string, string, ThemeProblem]>([
    ['too much', ' '.repeat(THEME_FILE_MAX_BYTES + 1), { code: 'tooLarge' }],
    ['no JSON', '{', { code: 'json' }],
    ['a list', '[]', { code: 'format' }],
    ['an object of something else', '{"name":"x"}', { code: 'format' }],
    [
      'an export of the settings',
      '{"termote":"settings","v":1}',
      { code: 'format' },
    ],
    ['a newer version', file({ v: 2, dark }), { code: 'version' }],
    ['another version', file({ v: '1', dark }), { code: 'format' }],
    ['no name', file({ name: undefined, dark }), { code: 'name' }],
    ['a hidden character', file({ name: 'a\u202eb', dark }), { code: 'name' }],
    ['no side', file({}), { code: 'noSide' }],
    [
      'a side that is no object',
      file({ dark: 'x' }),
      { code: 'color', field: 'dark' },
    ],
    [
      'a bad color',
      file({ dark: { ...dark, red: 'red' } }),
      { code: 'color', field: 'dark.red' },
    ],
    [
      'a missing color',
      file({ light: { background: '#ffffff' } }),
      { code: 'missing', field: 'light.foreground' },
    ],
    [
      'a dark side under light',
      file({ light: dark }),
      { code: 'side', mode: 'light' },
    ],
    [
      'a light side under dark',
      file({ dark: light }),
      { code: 'side', mode: 'dark' },
    ],
    [
      'a scheme with a bad color',
      '{"name":"x","background":"#000","foreground":"#ffffff"}',
      { code: 'color', field: 'background' },
    ],
    [
      'a scheme without text',
      '{"name":"x","background":"#000000"}',
      { code: 'missing', field: 'foreground' },
    ],
  ])('refuses %s', (_, text, problem) =>
    expect(problemOf(text)).toEqual(problem),
  )

  it('says how far the text of a dark side and the ground of a light one are off', () => {
    const text = problemOf(
      file({ dark: { background: '#000000', foreground: '#585858' } }),
    )
    expect(text?.code).toBe('text')
    expect((text as { ratio: number }).ratio).toBeCloseTo(2.95, 1)
    const ground = problemOf(
      JSON.stringify({
        name: 'x',
        background: '#747474',
        foreground: '#000000',
      }),
    )
    expect(ground?.code).toBe('ground')
    expect((ground as { ratio: number }).ratio).toBeLessThan(TEXT_CONTRAST)
  })
})

describe('themeProblem', () => {
  // A kept, imported or proposed theme holds nothing unknown: the cases it
  // shares with the server are run by settings-registry.test.ts
  it('names an unknown field, of the theme or of a side', () => {
    expect(themeProblem({ name: 'x', dark, css: '' })).toEqual({
      code: 'unknown',
      field: 'css',
    })
    expect(themeProblem({ name: 'x', dark: { ...dark, Red: '' } })).toEqual({
      code: 'unknown',
      field: 'dark.Red',
    })
  })
})

describe('the sample', () => {
  it('names every color of both modes, all of them readable', () => {
    for (const mode of ['dark', 'light'] as const) {
      const side = SAMPLE_THEME[mode]!
      expect(Object.keys(side).sort()).toEqual([...SIDE_FIELDS].sort())
    }
    expect(themeProblem(SAMPLE_THEME)).toBeUndefined()
  })
})

describe('what to know about a theme', () => {
  it('names the terminal colors hard to read on a dark side', () => {
    expect(
      faintColors({
        ...dark,
        black: '#181613',
        red: '#402020',
        brightBlack: '#6272a4',
        blue: '#a0c0ff',
      }),
    ).toEqual(expect.arrayContaining(['red', 'brightBlack']))
    expect(faintColors({ ...dark, black: '#181613' })).not.toContain('black')
    expect(faintColors({ ...dark, blue: '#a0c0ff' })).not.toContain('blue')
    // One the side does not name is the terminal's own
    expect(
      faintColors({ background: '#555555', foreground: '#ffffff' }),
    ).toContain('red')
  })

  it('names the colors it draws otherwise, terminal ones on a light side only', () => {
    const day = { ...light, yellow: '#ffee00', accent: '#ffee00' }
    expect(fittedColors(day, 'light', deriveTheme(day, 'light'))).toEqual([
      'accent',
      'yellow',
    ])
    const night = { ...dark, red: '#402020', cursorColor: '#181613' }
    expect(fittedColors(night, 'dark', deriveTheme(night, 'dark'))).toEqual([
      'cursorColor',
    ])
  })
})
