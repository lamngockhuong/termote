// Static checks on the token sources: index.css (tokens), index.html (pre-paint
// script, theme-color) and vite.config.ts (manifest). jsdom does not load the
// stylesheet, so the files are imported as text.
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import html from '../index.html?raw'
import viteConfig from '../vite.config.ts?raw'
import chatCss from './chat-cards.css?raw'
import css from './index.css?raw'
import { contrast, mixLab, parseHex, translucent } from './themes/color-math'
import {
  BUBBLE_TINT,
  type ContrastPair,
  SHARED_PAIRS,
  THEME_ONLY,
} from './themes/contrast-pairs'
import {
  type AccentColor,
  accentColor,
  DEFAULT_UI_STYLE,
  resolveUiAccent,
  resolveUiStyle,
  UI_ACCENTS,
  UI_STYLES,
} from './ui-style'

// Declarations of the rule whose selector list is exactly `selector`.
function block(selector: string): Map<string, string> {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const match = css.match(new RegExp(`(?:^|\\n)${escaped} \\{([^}]*)\\}`))
  if (!match) throw new Error(`no rule for ${selector}`)
  return new Map(
    [...match[1].matchAll(/(--tm-[\w-]+):\s*([^;]+);/g)].map((m) => [
      m[1],
      m[2].trim(),
    ]),
  )
}

const selectors = (style: string) =>
  style === DEFAULT_UI_STYLE
    ? {
        light: `:root,\n:root[data-ui-style="${style}"]`,
        dark: `:root.dark,\n:root[data-ui-style="${style}"].dark`,
      }
    : {
        light: `:root[data-ui-style="${style}"]`,
        dark: `:root[data-ui-style="${style}"].dark`,
      }

const shared = block(':root')
const styles = UI_STYLES.map(({ id }) => ({
  id,
  light: block(selectors(id).light),
  dark: block(selectors(id).dark),
}))
const themeInline = css.match(/@theme inline \{([^}]*)\}/)![1]
const referenced = [...themeInline.matchAll(/var\((--tm-[\w-]+)\)/g)].map(
  (m) => m[1],
)
const colorTokens = [
  ...themeInline.matchAll(/--color-[\w-]+:\s*var\((--tm-[\w-]+)\)/g),
].map((m) => m[1])
// A style may override a shared token (motion durations); the rest must match.
const names = (m: Map<string, string>) =>
  [...m.keys()].filter((n) => !shared.has(n)).sort()

describe('design tokens', () => {
  it.each(styles)('$id defines every token the Tailwind names use', (s) => {
    for (const name of referenced) {
      expect(s.light.has(name) || shared.has(name), name).toBe(true)
    }
  })

  it.each(styles)('$id dark overrides every colour token', (s) => {
    for (const name of colorTokens) expect(s.dark.has(name), name).toBe(true)
    for (const name of s.dark.keys()) expect(s.light.has(name), name).toBe(true)
  })

  it('gives every style the same token names', () => {
    const [first, ...rest] = styles
    for (const s of rest) {
      expect(names(s.light), s.id).toEqual(names(first.light))
      expect(names(s.dark), s.id).toEqual(names(first.dark))
    }
  })

  it('makes neutral the fallback when data-ui-style is missing', () => {
    expect(css).toContain(
      `:root,\n:root[data-ui-style="${DEFAULT_UI_STYLE}"] {`,
    )
    // Neutral comes first: the other styles override it at equal specificity.
    const neutralAt = css.indexOf(':root,\n:root[data-ui-style="neutral"]')
    for (const id of ['terminal', 'native']) {
      expect(css.indexOf(`:root[data-ui-style="${id}"] {`)).toBeGreaterThan(
        neutralAt,
      )
    }
  })

  it('declares a ui-* variant per style', () => {
    for (const { id } of UI_STYLES) {
      expect(css).toContain(
        `@custom-variant ui-${id} (&:where([data-ui-style="${id}"] *));`,
      )
    }
  })

  it('turns motion off for users who ask for less', () => {
    expect(css).toMatch(
      /@media \(prefers-reduced-motion: reduce\) \{[^@]*animation-duration: 0\.01ms !important;[^@]*transition-duration: 0\.01ms !important;/,
    )
  })
})

// Every pair of these groups (themes/contrast-pairs.ts) reads with those tokens
function expectPairs(t: Map<string, string>, groups: ContrastPair['group'][]) {
  const read = (name: string) => t.get(name)!
  const pairs = SHARED_PAIRS.filter((p) => groups.includes(p.group))
  expect(pairs.length).toBeGreaterThan(0)
  for (const p of pairs) {
    expect(
      contrast(p.text(read), p.ground(read)),
      p.name,
    ).toBeGreaterThanOrEqual(4.5)
  }
}

const EDITORIAL_RULES =
  /^(?::is\()?\[data-markdown-style="editorial"\][^{]*\{[^}]*\}/gm

// What only a colour theme sets: without one, each rule draws what it did
describe('tokens of a colour theme', () => {
  const all = css + chatCss

  it('are read with a fallback to the colours of the UI style', () => {
    for (const name of THEME_ONLY) {
      expect(all, name).toContain(`var(${name}, `)
      expect(all, name).not.toContain(`var(${name})`)
      expect(all, name).not.toContain(`${name}:`)
    }
    expect(all).not.toContain('--tm-code-')
  })

  it('mix the bubble as the theme does', () => {
    expect(chatCss).toContain(
      `background: var(--tm-chat-bubble, color-mix(in oklab, var(--color-accent) ${BUBBLE_TINT * 100}%, var(--color-surface)));`,
    )
  })

  it('leave the text in a bubble readable without a theme', () => {
    for (const s of styles) {
      for (const t of [s.light, s.dark]) {
        const bubble = mixLab(
          t.get('--tm-accent')!,
          t.get('--tm-surface')!,
          BUBBLE_TINT,
        )
        expect(
          contrast(t.get('--tm-fg')!, bubble),
          s.id,
        ).toBeGreaterThanOrEqual(4.5)
      }
    }
  })

  // The editorial rules themselves, on real elements: jsdom resolves the
  // cascade, so a rule that no longer wins is caught too
  describe('in the editorial Markdown style', () => {
    const rules = [...css.matchAll(EDITORIAL_RULES)]
      .map((m) => m[0].replaceAll('var(--color-accent-soft)', 'rgb(1, 2, 3)'))
      .join('\n')
    let sheet: HTMLStyleElement
    let body: HTMLElement

    beforeEach(() => {
      sheet = document.createElement('style')
      sheet.textContent = rules
      document.head.append(sheet)
      document.documentElement.dataset.markdownStyle = 'editorial'
      body = document.createElement('div')
      body.className = 'md-styled'
      document.body.append(body)
    })
    afterEach(() => {
      sheet.remove()
      body.remove()
      delete document.documentElement.dataset.markdownStyle
    })

    // How many tints lie under the element marked with an id
    function tints(markup: string) {
      body.innerHTML = markup
      let count = 0
      for (
        let el = body.querySelector('#at');
        el && el !== body;
        el = el.parentElement
      ) {
        if (getComputedStyle(el).backgroundColor === 'rgb(1, 2, 3)') count++
      }
      return count
    }

    it.each([
      ['a quote', '<blockquote><p id="at">a</p></blockquote>'],
      [
        'a quote in quotes',
        '<blockquote><blockquote><blockquote><p id="at">a</p></blockquote></blockquote></blockquote>',
      ],
      ['inline code', '<p><code id="at">a</code></p>'],
      [
        'inline code in a quote',
        '<blockquote><p><code id="at">a</code></p></blockquote>',
      ],
      [
        'inline code right in a quote',
        '<blockquote><code id="at">a</code></blockquote>',
      ],
      [
        'inline code in a quote in a quote',
        '<blockquote><blockquote><p><code id="at">a</code></p></blockquote></blockquote>',
      ],
      ['a header cell', '<table><tr><th id="at">a</th></tr></table>'],
      [
        'a header cell in a quote',
        '<blockquote><table><tr><th id="at">a</th></tr></table></blockquote>',
      ],
      [
        'inline code in a header cell in a quote',
        '<blockquote><table><tr><th><code id="at">a</code></th></tr></table></blockquote>',
      ],
      [
        'inline code in a header cell',
        '<table><tr><th><code id="at">a</code></th></tr></table>',
      ],
      [
        'bold inline code in a header cell',
        '<table><tr><th><b><code id="at">a</code></b></th></tr></table>',
      ],
      [
        'inline code in a body cell',
        '<table><tr><td><code id="at">a</code></td></tr></table>',
      ],
    ])('lay one tint under %s', (_, markup) => {
      expect(tints(markup)).toBe(1)
    })

    it.each([
      ['a block of code', '<pre><code id="at">a</code></pre>'],
      ['code in a link', '<p><a href="#"><code id="at">a</code></a></p>'],
    ])('lay none under %s', (_, markup) => {
      expect(tints(markup)).toBe(0)
    })
  })

  // In Cards and Bubbles a table has an opaque ground, which covers the tint of
  // the quote around it
  it.each([
    ['a header cell', '<th id="at">a</th>', 'cards', 1],
    [
      'inline code in a header cell',
      '<th><code id="at">a</code></th>',
      'cards',
      1,
    ],
    ['a body cell', '<td id="at">a</td>', 'cards', 0],
    [
      'inline code in a body cell',
      '<td><code id="at">a</code></td>',
      'cards',
      1,
    ],
    ['a header cell', '<th id="at">a</th>', 'bubbles', 1],
    ['a header cell', '<th id="at">a</th>', 'classic', 1],
    [
      'inline code in a body cell',
      '<td><code id="at">a</code></td>',
      'classic',
      1,
    ],
  ])(
    'lay the tint once at most: %s (%s) of a quoted table in Chat, %s',
    (_, cell, layout, tints) => {
      const sheet = document.createElement('style')
      sheet.textContent = [
        ...(css.match(EDITORIAL_RULES) ?? []),
        chatCss.replace(/\/\*[\s\S]*?\*\//g, ''),
      ]
        .join('\n')
        .replaceAll('var(--color-accent-soft)', 'rgb(1, 2, 3)')
        .replaceAll('var(--color-bg)', 'rgb(9, 9, 9)')
      document.head.append(sheet)
      document.documentElement.dataset.markdownStyle = 'editorial'
      const view = document.createElement('div')
      view.innerHTML = `<div data-chat-layout="${layout}"><div><div data-role="assistant"><div class="md-styled"><blockquote><table><tr>${cell}</tr></table></blockquote></div></div></div></div>`
      document.body.append(view)
      let seen = 0
      for (
        let el = view.querySelector('#at');
        el && el !== view;
        el = el.parentElement
      ) {
        const { backgroundColor } = getComputedStyle(el)
        if (backgroundColor === 'rgb(9, 9, 9)') break
        if (backgroundColor === 'rgb(1, 2, 3)') seen++
      }
      sheet.remove()
      view.remove()
      delete document.documentElement.dataset.markdownStyle
      expect(seen).toBe(tints)
    },
  )

  it('color a link in a quote or a header cell with a tint', () => {
    expect(css).toContain(
      `:is([data-markdown-style="editorial"], [data-markdown-style="tinted"]) .md-styled blockquote .text-accent,
[data-markdown-style="editorial"] .md-styled th .text-accent {
  color: var(--tm-tint-link, var(--tm-accent));
}`,
    )
  })
})

describe('text, Markdown, diff and avatar colours', () => {
  const modes = styles.flatMap((s) => [
    { name: `${s.id} light`, t: s.light },
    { name: `${s.id} dark`, t: s.dark },
  ])
  it.each(modes)('$name: every pair keeps 4.5:1', ({ t }) => {
    expectPairs(t, ['text', 'markdown', 'markdownGround', 'diff', 'avatar'])
  })
})

// APCA 0.0.98G-4g lightness contrast (Lc) of light text on a dark background,
// as a magnitude (APCA reports it negative)
function apcaDarkLc(text: string, bg: string) {
  const y = (hex: string) => {
    const [r, g, b] = [1, 3, 5].map(
      (i) => (Number.parseInt(hex.slice(i, i + 2), 16) / 255) ** 2.4,
    )
    const v = 0.2126729 * r + 0.7151522 * g + 0.072175 * b
    // biome-ignore lint/suspicious/noApproximativeNumericConstant: APCA's black clamp exponent, not √2
    return v < 0.022 ? v + (0.022 - v) ** 1.414 : v
  }
  const sapc = (y(bg) ** 0.65 - y(text) ** 0.62) * 1.14
  return sapc > -0.1 ? 0 : -(sapc + 0.027) * 100
}

describe('dark text brightness', () => {
  // Every style lands on the same perceived contrast, readable but no brighter
  it.each([
    ['--tm-fg', 68, 73],
    ['--tm-fg-muted', 50, 55],
    ['--tm-fg-subtle', 41, 46],
  ])('%s sits within Lc %i-%i on --tm-bg', (fg, min, max) => {
    for (const s of styles) {
      const lc = apcaDarkLc(s.dark.get(fg)!, s.dark.get('--tm-bg')!)
      expect(lc, s.id).toBeGreaterThanOrEqual(min)
      expect(lc, s.id).toBeLessThanOrEqual(max)
    }
  })
})

describe('pre-paint script and browser colours', () => {
  const neutral = styles.find((s) => s.id === DEFAULT_UI_STYLE)!
  const script = html.match(/<script>([\s\S]*?)<\/script>/)![1]

  // Runs the inline script as the page would, with `saved` in termote-settings.
  function runScript(saved: string | null) {
    localStorage.clear()
    if (saved !== null) localStorage.setItem('termote-settings', saved)
    document.documentElement.removeAttribute('data-ui-style')
    document.documentElement.removeAttribute('data-accent')
    document.documentElement.classList.remove('light', 'dark')
    new Function(script)()
    return document.documentElement.getAttribute('data-ui-style')
  }

  it.each<[string, string | null]>([
    ['no saved settings', null],
    ['settings without uiStyle', '{"pollInterval":5}'],
    ['a null style', '{"uiStyle":null}'],
    ['an unknown style', '{"uiStyle":"fancy"}'],
    ['corrupt JSON', '{not json'],
    ['a JSON null', 'null'],
    ...UI_STYLES.map((s): [string, string] => [
      s.id,
      JSON.stringify({ uiStyle: s.id }),
    ]),
  ])('picks the same style as resolveUiStyle for %s', (_, saved) => {
    let parsed: unknown
    try {
      parsed = JSON.parse(saved ?? '{}')?.uiStyle
    } catch {
      parsed = undefined
    }
    expect(runScript(saved)).toBe(resolveUiStyle(parsed))
  })

  it.each<[string, string | null]>([
    ['no saved settings', null],
    ['settings without uiAccent', '{"uiStyle":"native"}'],
    ['a null accent', '{"uiAccent":null}'],
    ['an unknown accent', '{"uiAccent":"gold"}'],
    ['a non-string accent', '{"uiAccent":["teal"]}'],
    ['corrupt JSON', '{not json'],
    ['a JSON null', 'null'],
    ...UI_ACCENTS.map((a): [string, string] => [
      a.id,
      JSON.stringify({ uiAccent: a.id }),
    ]),
  ])('picks the same accent as resolveUiAccent for %s', (_, saved) => {
    let parsed: unknown
    try {
      parsed = JSON.parse(saved ?? '{}')?.uiAccent
    } catch {
      parsed = undefined
    }
    runScript(saved)
    const accent = resolveUiAccent(parsed)
    expect(document.documentElement.getAttribute('data-accent')).toBe(
      accent === 'auto' ? null : accent,
    )
  })

  it('starts theme-color at the default style background', () => {
    expect(html).toContain(
      `<meta name="theme-color" content="${neutral.dark.get('--tm-bg')}" media="(prefers-color-scheme: dark)" />`,
    )
    expect(html).toContain(
      `<meta name="theme-color" content="${neutral.light.get('--tm-bg')}" media="(prefers-color-scheme: light)" />`,
    )
  })

  it('gives the manifest the default style dark background', () => {
    const bg = neutral.dark.get('--tm-bg')
    expect(viteConfig).toContain(`theme_color: '${bg}'`)
    expect(viteConfig).toContain(`background_color: '${bg}'`)
  })
})

describe('accent colors', () => {
  const colors = UI_ACCENTS.filter((a): a is AccentColor => a.id !== 'auto')
  const accentBlocks = colors.map((a) => ({
    a,
    light: block(`:root[data-accent="${a.id}"]`),
    dark: block(`:root[data-accent="${a.id}"].dark`),
  }))
  const modes = styles.flatMap((s) => [
    { style: s.id, dark: false, t: s.light },
    { style: s.id, dark: true, t: s.dark },
  ])

  it('keeps every block in index.css equal to UI_ACCENTS', () => {
    for (const { a, light, dark } of accentBlocks) {
      for (const [m, pair] of [
        [light, a.light],
        [dark, a.dark],
      ] as const) {
        expect(m.get('--tm-accent'), a.id).toBe(pair[0])
        expect(m.get('--tm-accent-fg'), a.id).toBe(pair[1])
        expect(m.get('--tm-accent-text'), a.id).toBe(pair[2])
        expect(m.get('--tm-accent-soft'), a.id).toBe(
          `rgb(${parseHex(pair[0]).join(' ')} / var(--tm-accent-soft-alpha))`,
        )
      }
    }
    expect(accentColor('teal')).toBe(colors.find((c) => c.id === 'teal'))
  })

  it('keeps the colors of each style in UI_STYLES equal to its tokens', () => {
    for (const s of UI_STYLES) {
      const t = styles.find((x) => x.id === s.id)!
      for (const mode of ['light', 'dark'] as const) {
        const token = (name: string) => t[mode].get(name)
        expect(token('--tm-accent'), s.id).toBe(s.accent[mode])
        expect(
          ['--tm-bg', '--tm-surface', '--tm-fg'].map(token),
          `${s.id} ${mode}`,
        ).toEqual(s.ground[mode])
      }
    }
  })

  it('puts the accent blocks after every style block', () => {
    const firstAccent = css.indexOf(':root[data-accent=')
    for (const { id } of UI_STYLES) {
      expect(css.indexOf(selectors(id).dark), id).toBeLessThan(firstAccent)
      expect(css.indexOf(selectors(id).light), id).toBeLessThan(firstAccent)
    }
  })

  // Accent text also on the soft tint (the selected tab, segment or item)
  it.each(modes.map((m) => ({ ...m, mode: m.dark ? 'dark' : 'light' })))(
    '$style $mode: its own accent text keeps 4.5:1',
    ({ t }) => expectPairs(t, ['accentText', 'onAccentSoft']),
  )

  it.each(
    accentBlocks.flatMap(({ a }) =>
      modes.map((m) => ({
        name: `${a.id} on ${m.style} ${m.dark ? 'dark' : 'light'}`,
        pair: m.dark ? a.dark : a.light,
        t: m.t,
      })),
    ),
  )('$name: buttons and accent text keep 4.5:1', ({ pair, t }) => {
    const alpha = Number(t.get('--tm-accent-soft-alpha'))
    const chosen = new Map([
      ...t,
      ['--tm-accent', pair[0]],
      ['--tm-accent-fg', pair[1]],
      ['--tm-accent-text', pair[2]],
      ['--tm-accent-soft', translucent(pair[0], alpha)],
    ])
    expectPairs(chosen, ['accent', 'accentText', 'onAccentSoft'])
  })
})

// A class string that puts text on the tint must use text-accent-text: plain
// text-accent misses 4.5:1 there in several styles.
describe('accent text on the tint in components', () => {
  const sources = import.meta.glob('./components/**/*.{ts,tsx}', {
    query: '?raw',
    import: 'default',
    eager: true,
  }) as Record<string, string>

  it('never pairs bg-accent-soft with text-accent', () => {
    const offenders: string[] = []
    for (const [path, src] of Object.entries(sources)) {
      if (path.includes('.test.')) continue
      for (const [literal] of src.matchAll(/'[^'\n]*'|`[^`]*`|"[^"\n]*"/g)) {
        if (
          literal.includes('bg-accent-soft') &&
          /(?:^|[\s'"`:])text-accent(?![\w-])/.test(literal)
        ) {
          offenders.push(`${path}: ${literal}`)
        }
      }
    }
    expect(offenders).toEqual([])
  })
})
