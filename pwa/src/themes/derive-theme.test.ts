import { describe, expect, it } from 'vitest'
import css from '../index.css?raw'
import { UI_ACCENTS } from '../ui-style'
import { BUILTIN_THEMES } from './builtin-themes'
import { contrast, flatten, luminance, mix, toLab } from './color-math'
import {
  type ContrastPair,
  MARKDOWN_CODE_GROUND,
  MARKDOWN_QUOTE_GROUND,
  MARKDOWN_TINT,
  SHARED_PAIRS,
  STATUS_TINT,
  STATUSES,
  SURFACES,
  THEME_ONLY,
  themePairs,
} from './contrast-pairs'
import {
  ANSI_NAMES,
  type DerivedTheme,
  deriveTheme,
  type TerminalPalette,
  type ThemeMode,
  type ThemeSide,
} from './derive-theme'
import { THEMES } from './terminal-palettes'
import { fittedColors } from './theme-notes'

const HEX = /^#[0-9a-f]{6}$/
const XTERM_ANSI = ANSI_NAMES.map(
  (n) =>
    n
      .replace('purple', 'magenta')
      .replace('Purple', 'Magenta') as keyof TerminalPalette,
)
const ACCENTS = UI_ACCENTS.map((a) => a.id)

// The names of the pairs under 4.5:1, with their contrast
function missed(
  { tokens, code }: DerivedTheme,
  mode: ThemeMode,
  except: ContrastPair['group'][] = [],
): string[] {
  const read = (name: string) => tokens[name]
  const pairs = [...SHARED_PAIRS, ...themePairs(mode)]
    .filter((p) => !except.includes(p.group))
    .map((p) => ({ name: p.name, text: p.text(read), ground: p.ground(read) }))
  const codePairs = Object.entries(code).flatMap(([role, text]) => [
    ...SURFACES.map((s) => ({
      name: `${role} on ${s}`,
      text,
      ground: read(s),
    })),
    {
      name: `${role} on the editor's active line`,
      text,
      ground: flatten(read('--tm-accent-soft'), read('--tm-bg')),
    },
  ])
  return [...pairs, ...codePairs]
    .map((p) => ({ name: p.name, ratio: contrast(p.text, p.ground) }))
    .filter((p) => p.ratio < 4.5)
    .map((p) => `${p.name}: ${p.ratio.toFixed(2)}`)
}

// The terminal's text that is under its floor
function missedInTerminal({ terminal: t }: DerivedTheme, mode: ThemeMode) {
  const pairs: [string, string, string, number][] = [
    ['selected text', t.selectionForeground, t.selectionBackground, 4.5],
    ['text under the cursor', t.cursorAccent, t.cursor, 4.5],
    ['cursor', t.cursor, t.background, 3],
  ]
  if (mode === 'light') {
    for (const name of ['foreground', ...XTERM_ANSI] as const) {
      pairs.push([name, t[name], t.background, 4.5])
    }
  }
  return pairs
    .filter(([, text, ground, floor]) => contrast(text, ground) < floor)
    .map(([name]) => name)
}

describe('deriveTheme on the built-in themes', () => {
  const cases = BUILTIN_THEMES.flatMap((theme) =>
    ACCENTS.map((accent) => ({ id: theme.id, accent, theme })),
  )

  it.each(cases)('$id with accent $accent reads everywhere', (c) => {
    const derived = deriveTheme(c.theme.side, c.theme.mode, c.accent)
    expect(missed(derived, c.theme.mode)).toEqual([])
    expect(missedInTerminal(derived, c.theme.mode)).toEqual([])
  })

  it.each(BUILTIN_THEMES)('$id keeps its terminal colours', (theme) => {
    const { terminal } = deriveTheme(theme.side, theme.mode)
    expect(terminal.background).toBe(theme.side.background)
    if (theme.mode === 'light') return
    expect(terminal.foreground).toBe(theme.side.foreground)
    ANSI_NAMES.forEach((name, i) => {
      const xterm = XTERM_ANSI[i]
      expect(terminal[xterm], name).toBe(theme.side[name] ?? THEMES.dark[xterm])
    })
  })
})

describe('deriveTheme', () => {
  const side: ThemeSide = { background: '#101418', foreground: '#d0d4d8' }

  it('gives the colour tokens the Tailwind names use and its own, no more', () => {
    const inline = css.match(/@theme inline \{([^}]*)\}/)![1]
    const used = [
      ...inline.matchAll(/--color-[\w-]+:\s*var\((--tm-[\w-]+)\)/g),
    ].map((m) => m[1])
    const { tokens } = deriveTheme(side, 'dark')
    expect(Object.keys(tokens).sort()).toEqual([...used, ...THEME_ONLY].sort())
  })

  it('writes every colour as #rrggbb or rgb(r g b / a)', () => {
    for (const mode of ['light', 'dark'] as const) {
      const { tokens, terminal, code, mermaid } = deriveTheme(side, mode)
      for (const [name, value] of Object.entries(tokens)) {
        expect(value, name).toMatch(
          /^(#[0-9a-f]{6}|rgb\(\d+ \d+ \d+ \/ [\d.]+\))$/,
        )
      }
      for (const palette of [terminal, code, mermaid]) {
        for (const [name, value] of Object.entries(palette)) {
          expect(value, name).toMatch(HEX)
        }
      }
    }
  })

  it('takes the optional colours the palette names', () => {
    const { tokens, terminal } = deriveTheme(
      {
        ...side,
        cursorColor: '#ffcc00',
        selectionBackground: '#333344',
        accent: '#ff9900',
        surface: '#181c20',
        surfaceRaised: '#20242a',
        border: '#445566',
      },
      'dark',
    )
    expect(tokens).toMatchObject({
      '--tm-bg': '#101418',
      '--tm-term-bg': '#101418',
      '--tm-surface': '#181c20',
      '--tm-surface-raised': '#20242a',
      '--tm-border': '#445566',
      '--tm-accent': '#ff9900',
      '--tm-accent-fg': '#101418',
      '--tm-accent-soft': 'rgb(255 153 0 / 0.14)',
    })
    expect(terminal).toMatchObject({
      cursor: '#ffcc00',
      selectionBackground: '#333344',
    })
  })

  it.each([
    ['dark', '#101418', '#101418'],
    ['dark', '#101418', '#12161a'],
    ['light', '#efebd4', '#eaedc8'],
  ] as const)(
    '%s: makes a selection that shows on %s, not %s',
    (mode, background, selectionBackground) => {
      const palette = {
        background,
        foreground: mode === 'dark' ? '#d0d4d8' : '#5c6a72',
        accent: '#3388dd',
        selectionBackground,
      }
      const derived = deriveTheme(palette, mode)
      expect(derived.terminal.selectionBackground).toBe(
        mix(
          derived.tokens['--tm-accent'],
          background,
          mode === 'dark' ? 0.32 : 0.28,
        ),
      )
      expect(missedInTerminal(derived, mode)).toEqual([])
      // The import dialog says so
      expect(fittedColors(palette, mode, derived)).toContain(
        'selectionBackground',
      )
    },
  )

  it('makes what the palette leaves out from the rest of it', () => {
    const { tokens, terminal } = deriveTheme(
      { ...side, blue: '#66aaff' },
      'dark',
    )
    expect(tokens['--tm-accent']).toBe('#66aaff')
    expect(terminal.cursor).toBe(side.foreground)
    expect(terminal.selectionBackground).toBe(
      mix('#66aaff', side.background, 0.32),
    )
    expect(terminal.magenta).toBe(THEMES.dark.magenta)
    expect(terminal.brightMagenta).toBe(THEMES.dark.brightMagenta)
    const [bg, surface, raised] = SURFACES.map((s) => tokens[s])
    expect(contrast(surface, '#000000')).toBeGreaterThan(
      contrast(bg, '#000000'),
    )
    expect(contrast(raised, '#000000')).toBeGreaterThan(
      contrast(surface, '#000000'),
    )
  })

  it('paints a chosen accent over the one of the palette', () => {
    const own = { ...side, accent: '#ff9900', cursorColor: '#ffcc00' }
    const { tokens, terminal } = deriveTheme(
      { ...own, selectionBackground: '#333344' },
      'dark',
      'teal',
    )
    expect(tokens['--tm-accent']).toBe('#2dd4bf')
    expect(terminal.cursor).toBe('#2dd4bf')
    expect(terminal.selectionBackground).toBe(
      mix('#2dd4bf', side.background, 0.32),
    )
  })

  it('moves a status no further than its own tint asks', () => {
    const { tokens } = deriveTheme(
      {
        background: '#133206',
        foreground: '#e2d7f9',
        surface: '#1b3910',
        surfaceRaised: '#354d2d',
        green: '#0ed425',
      },
      'dark',
    )
    const way = (c: string) =>
      (toLab(c)[0] - toLab('#0ed425')[0]) / (1 - toLab('#0ed425')[0])
    expect(way(tokens['--tm-success'])).toBeGreaterThan(0.31)
    expect(way(tokens['--tm-success'])).toBeLessThan(0.345)
  })

  it('moves a panel, not the text, when the text cannot read on it', () => {
    const { tokens } = deriveTheme(
      { ...side, surface: '#ffffff', surfaceRaised: '#c0c0c0' },
      'dark',
    )
    expect(tokens['--tm-surface']).not.toBe('#ffffff')
    expect(contrast(side.foreground, tokens['--tm-surface'])).toBeGreaterThan(3)
    // The text keeps its side
    expect(contrast(tokens['--tm-fg'], '#000000')).toBeGreaterThan(10)
  })
})

describe('deriveTheme on palettes no one should publish', () => {
  const ansi = (color: string) =>
    Object.fromEntries(ANSI_NAMES.map((n) => [n, color]))
  const all = (background: string, foreground: string): ThemeSide => ({
    background,
    foreground,
    ...ansi(foreground),
  })
  const palettes: [string, ThemeMode, ThemeSide][] = [
    ['black on black', 'dark', all('#000000', '#000000')],
    ['white on white', 'light', all('#ffffff', '#ffffff')],
    ['white on white, called dark', 'dark', all('#ffffff', '#ffffff')],
    ['pure black and white', 'dark', all('#000000', '#ffffff')],
    ['pure white and black', 'light', all('#ffffff', '#000000')],
    ['one hue, dark', 'dark', all('#200000', '#500000')],
    ['one hue, light', 'light', all('#ffe0e0', '#ffb0b0')],
    [
      'an accent, panels and a border like the background',
      'dark',
      {
        ...all('#1a1a1a', '#cccccc'),
        accent: '#1a1a1a',
        surface: '#1a1a1a',
        surfaceRaised: '#1a1a1a',
        border: '#1a1a1a',
      },
    ],
    [
      'a white selection, cursor and panels on black',
      'dark',
      {
        ...all('#000000', '#eeeeee'),
        selectionBackground: '#ffffff',
        cursorColor: '#ffffff',
        surface: '#ffffff',
        surfaceRaised: '#ffffff',
      },
    ],
    [
      'black panels and a grey selection on white',
      'light',
      {
        ...all('#ffffff', '#111111'),
        selectionBackground: '#777777',
        cursorColor: '#ffffff',
        surface: '#000000',
        surfaceRaised: '#000000',
      },
    ],
  ]

  it.each(
    palettes.flatMap(([name, mode, side]) =>
      ACCENTS.map((accent) => ({ name, mode, side, accent })),
    ),
  )('$name ($mode), accent $accent: still reads', (c) => {
    const derived = deriveTheme(c.side, c.mode, c.accent)
    expect(missed(derived, c.mode)).toEqual([])
    expect(missedInTerminal(derived, c.mode)).toEqual([])
  })

  const greys = Array.from({ length: 0x88 - 0x60 + 1 }, (_, i) => {
    const c = (0x60 + i).toString(16)
    return `#${c}${c}${c}`
  })
  const hues = {
    red: '#aa4444',
    green: '#44aa44',
    yellow: '#aaaa44',
    blue: '#4444aa',
    purple: '#aa44aa',
    cyan: '#44aaaa',
    surface: '#909090',
  }

  // A status or Markdown on its own tint cannot reach 4.5:1 there: it gets the most a
  // colour can have, that of white or black. White on a danger fill cannot
  // either while the text of a light side has to be white.
  it.each(greys)('on the middle grey %s', (background) => {
    for (const accent of ACCENTS) {
      for (const [mode, foreground] of [
        ['dark', '#ffffff'],
        ['light', '#000000'],
      ] as const) {
        const where = `${mode} ${accent}`
        const derived = deriveTheme(
          { background, foreground, ...hues },
          mode,
          accent,
        )
        const { tokens } = derived
        const turned = mode === 'light' && contrast('#000000', background) < 4.5
        const except: ContrastPair['group'][] = turned
          ? ['statusTint', 'markdownGround', 'dangerFill']
          : ['statusTint', 'markdownGround']
        expect(missed(derived, mode, except), where).toEqual([])
        expect(missedInTerminal(derived, mode), where).toEqual([])
        const lighter = luminance(tokens['--tm-fg']) > luminance(background)
        const end = lighter ? '#ffffff' : '#000000'
        const read = (name: string) => tokens[name]
        // Inline code is mixed with the text, so with the text there is,
        // and it may lie in a quote
        const text = mix(end, read('--tm-fg'), MARKDOWN_TINT)
        const most = Math.min(
          4.5,
          ...SURFACES.map((s) =>
            contrast(
              text,
              mix(
                end,
                mix(read('--tm-md-subheading'), read(s), MARKDOWN_QUOTE_GROUND),
                MARKDOWN_CODE_GROUND,
              ),
            ),
          ),
        )
        for (const p of SHARED_PAIRS) {
          if (p.group !== 'markdownGround') continue
          expect(
            contrast(p.text(read), p.ground(read)),
            `${where} ${p.name}`,
          ).toBeGreaterThanOrEqual(most)
        }
        for (const status of STATUSES) {
          for (const surface of SURFACES) {
            const on = (c: string) =>
              contrast(c, mix(c, tokens[surface], STATUS_TINT))
            expect(
              on(tokens[status]),
              `${where} ${status} on ${surface}`,
            ).toBeGreaterThanOrEqual(Math.min(4.5, on(end)))
          }
        }
      }
    }
  })
})
