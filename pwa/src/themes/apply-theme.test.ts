import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import html from '../../index.html?raw'
import {
  applyThemes,
  PAINT_KEY,
  PAINT_VERSION,
  type PaintChoice,
  paintCss,
  STYLE_ID,
  THEME_VARIABLES,
  type ThemePaint,
} from './apply-theme'
import { BUILTIN_THEMES } from './builtin-themes'
import { chosenTheme } from './theme-choice'

const script = html.match(/<script>([\s\S]*?)<\/script>/)![1]
const choice: PaintChoice = {
  lightTheme: 'gruvbox-light',
  darkTheme: 'dracula',
  uiAccent: 'auto',
}
const light = chosenTheme('gruvbox-light', 'light', 'auto')!
const dark = chosenTheme('dracula', 'dark', 'auto')!
const css = () => document.getElementById(STYLE_ID)?.textContent ?? null
const kept = () => localStorage.getItem(PAINT_KEY)

// The page before React: what the inline script paints with this storage
function early(settings: unknown, paint: unknown): string | null {
  document.getElementById(STYLE_ID)?.remove()
  localStorage.setItem('termote-settings', JSON.stringify(settings))
  localStorage.setItem(
    PAINT_KEY,
    typeof paint === 'string' ? paint : JSON.stringify(paint),
  )
  new Function(script)()
  return css()
}

const paint = (): ThemePaint => {
  applyThemes(choice, light, dark)
  return JSON.parse(kept()!)
}

beforeEach(() => {
  localStorage.clear()
  document.documentElement.className = ''
})
afterEach(() => {
  vi.restoreAllMocks()
  document.getElementById(STYLE_ID)?.remove()
})

describe('applyThemes', () => {
  it('writes a rule per mode and keeps the colours for the next load', () => {
    applyThemes(choice, light, dark)
    expect(css()).toMatch(
      /^:root:root:root\.light\{--tm-bg:#fbf1c7;.*\}:root:root:root\.dark\{--tm-bg:#282a36;.*\}$/,
    )
    expect(css()).toContain(`--tm-code-keyword:${dark.code.keyword}`)
    expect(JSON.parse(kept()!)).toMatchObject({ v: PAINT_VERSION, ...choice })
  })

  it('leaves a mode without a theme to the UI style', () => {
    applyThemes({ ...choice, lightTheme: 'auto' }, undefined, dark)
    expect(css()).not.toContain('.light')
    expect(JSON.parse(kept()!)).not.toHaveProperty('light')
    applyThemes({ ...choice, darkTheme: 'auto' }, light, undefined)
    expect(css()).not.toContain('.dark')
    expect(JSON.parse(kept()!)).not.toHaveProperty('dark')
  })

  it('leaves nothing behind once no theme is chosen', () => {
    applyThemes(choice, light, dark)
    const auto: PaintChoice = {
      lightTheme: 'auto',
      darkTheme: 'auto',
      uiAccent: 'auto',
    }
    applyThemes(auto, undefined, undefined)
    expect(css()).toBeNull()
    expect(kept()).toBeNull()
    applyThemes(auto, undefined, undefined)
    expect(css()).toBeNull()
  })

  it('writes neither the page nor the storage again for the same colours', () => {
    applyThemes(choice, light, dark)
    const node = document.getElementById(STYLE_ID)!.firstChild
    const set = vi.spyOn(Storage.prototype, 'setItem')
    applyThemes(choice, light, dark)
    expect(document.getElementById(STYLE_ID)!.firstChild).toBe(node)
    expect(set).not.toHaveBeenCalled()
  })

  it('keeps no older colours when the storage is full', () => {
    applyThemes(choice, light, dark)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('full', 'QuotaExceededError')
    })
    applyThemes({ ...choice, lightTheme: 'auto' }, undefined, dark)
    expect(css()).not.toContain('.light')
    expect(kept()).toBeNull()
  })

  it('paints with the storage blocked', () => {
    for (const method of ['getItem', 'setItem', 'removeItem'] as const) {
      vi.spyOn(Storage.prototype, method).mockImplementation(() => {
        throw new DOMException('blocked', 'SecurityError')
      })
    }
    applyThemes(choice, light, dark)
    expect(css()).toContain('.dark')
    applyThemes(choice, undefined, undefined)
    expect(css()).toBeNull()
  })

  it.each(BUILTIN_THEMES)('gives every variable of $id a colour', (theme) => {
    const theme_ = chosenTheme(theme.id, theme.mode, 'pink')!
    applyThemes(
      { ...choice, uiAccent: 'pink' },
      theme.mode === 'light' ? theme_ : undefined,
      theme.mode === 'dark' ? theme_ : undefined,
    )
    expect(css()).toContain(`.${theme.mode}{`)
    const { [theme.mode]: colors } = JSON.parse(kept()!)
    expect(Object.keys(colors).sort()).toEqual([...THEME_VARIABLES].sort())
  })
})

describe('the script of index.html', () => {
  it('paints what the app painted', () => {
    const p = paint()
    const painted = css()
    expect(early(choice, p)).toBe(painted)
    // The app takes the element over instead of adding one
    applyThemes(choice, light, dark)
    expect(document.querySelectorAll('style#tm-theme')).toHaveLength(1)
  })

  it('knows the key, the id and the version', () => {
    expect(script).toContain(`getItem('${PAINT_KEY}')`)
    expect(script).toContain(`.id = '${STYLE_ID}'`)
    expect(script).toContain(`paint.v === ${PAINT_VERSION} `)
  })

  it('reads settings that leave a choice out as auto', () => {
    applyThemes({ ...choice, lightTheme: 'auto' }, undefined, dark)
    const p = JSON.parse(kept()!)
    expect(early({ darkTheme: 'dracula' }, p)).toContain('.dark')
    expect(early({ darkTheme: 'dracula', uiAccent: 'gold' }, p)).toContain(
      '.dark',
    )
  })

  it.each<[string, object]>([
    ['light theme', { ...choice, lightTheme: 'one-light' }],
    ['dark theme', { ...choice, darkTheme: 'nord' }],
    ['accent', { ...choice, uiAccent: 'teal' }],
    ['no theme', {}],
  ])('paints nothing for settings with another %s', (_, settings) => {
    expect(early(settings, paint())).toBeNull()
  })

  it.each<[string, unknown]>([
    ['nothing kept', 'null'],
    ['corrupt JSON', '{nope'],
    ['a number', '5'],
    ['another version', { ...choice, v: PAINT_VERSION + 1 }],
    ['no colours', { ...choice, v: PAINT_VERSION }],
  ])('paints nothing with %s', (_, p) => {
    expect(early(choice, p)).toBeNull()
  })

  it('still sets the style and the accent when what was kept is broken', () => {
    early({ ...choice, uiStyle: 'native', uiAccent: 'teal' }, '{nope')
    expect(document.documentElement.dataset.uiStyle).toBe('native')
    expect(document.documentElement.dataset.accent).toBe('teal')
  })
})

// Storage another script or a person edited: the app's rules and the script's
// copy of them give the same, and nothing but a colour gets into the CSS
describe('kept colours that were changed', () => {
  const values = [
    '#fff',
    '#FFFFFF',
    'red',
    '',
    '#112233;color:red',
    '#112233}body{display:none',
    '#112233\n',
    'url(https://example.com/x)',
    'var(--x)',
    'rgb(1 2 3 / 0.5);',
    'rgb(1 2 3 / 0.1.2)',
    'rgb(1 2 3 / url(x))',
    'rgb(1111 2 3 / 1)',
    'expression(1)',
    '</style><script>1</script>',
    5,
    null,
    ['#112233'],
    { toString: '#112233' },
  ]
  it.each(values)('drops the mode for the value %j', (value) => {
    const p = paint()
    const changed = { ...p, dark: { ...p.dark, '--tm-bg': value } } as never
    const css = paintCss(changed)
    expect(css).toMatch(/^:root:root:root\.light\{[^{}]*\}$/)
    expect(early(choice, changed)).toBe(css)
  })

  it('drops the mode for a variable left out', () => {
    const p = paint()
    delete p.light!['--tm-code-invalid']
    expect(paintCss(p)).not.toContain('.light')
    expect(early(choice, p)).toBe(paintCss(p))
  })

  it('never writes a name it does not know', () => {
    const p = paint()
    const clean = paintCss(p)
    const extra = {
      ...p,
      dark: { ...p.dark, '--tm-font-ui': '#112233', 'x}body{color': '#112233' },
      blue: p.dark,
    } as ThemePaint
    expect(paintCss(extra)).toBe(clean)
    expect(early(choice, extra)).toBe(clean)
  })

  it.each([[5], ['x'], [[]], [true]])('drops the mode for %j', (mode) => {
    const p = { ...paint(), dark: mode } as never
    expect(paintCss(p)).not.toContain('.dark')
    expect(early(choice, p)).toBe(paintCss(p))
  })
})
