// Paints the chosen themes: one <style> element holding their colours as CSS
// variables, a rule for .light and one for .dark, so a change of mode is still
// only a class. The colours are also kept in localStorage, where the script in
// index.html finds them and makes the same element before the first paint. It
// has its own copy of the names, the colour pattern and the checks below;
// apply-theme.test.ts runs both on the same data.
//
// localStorage can hold anything, so no CSS text is ever kept there or taken
// from it: a rule is made only of the names listed here and of values that
// are a colour and nothing else.
import type { UiAccent } from '../ui-style'
import type { CodePalette, DerivedTheme, ThemeMode } from './derive-theme'
import type { ThemeChoice } from './theme-choice'

export const PAINT_KEY = 'termote-theme-paint'
// Raise it when index.html must not use what an older version kept
export const PAINT_VERSION = 1
export const STYLE_ID = 'tm-theme'

export const codeVariable = (role: keyof CodePalette) =>
  `--tm-code-${role}` as const

// Every variable a theme sets, in the order they are written
export const THEME_VARIABLES = [
  '--tm-bg',
  '--tm-surface',
  '--tm-surface-raised',
  '--tm-overlay',
  '--tm-term-bg',
  '--tm-fg',
  '--tm-fg-muted',
  '--tm-fg-subtle',
  '--tm-border',
  '--tm-border-strong',
  '--tm-accent',
  '--tm-accent-fg',
  '--tm-accent-text',
  '--tm-accent-soft',
  '--tm-chat-bubble',
  '--tm-chat-bubble-muted',
  '--tm-tint-link',
  '--tm-success',
  '--tm-warning',
  '--tm-danger',
  '--tm-info',
  '--tm-diff-add',
  '--tm-diff-del',
  '--tm-md-heading',
  '--tm-md-subheading',
  '--tm-md-strong',
  '--tm-md-emphasis',
  '--tm-md-code',
  '--tm-avatar-1',
  '--tm-avatar-2',
  '--tm-avatar-3',
  '--tm-avatar-4',
  '--tm-avatar-5',
  '--tm-avatar-6',
  '--tm-avatar-7',
  '--tm-avatar-8',
  '--tm-code-keyword',
  '--tm-code-string',
  '--tm-code-comment',
  '--tm-code-constant',
  '--tm-code-fn',
  '--tm-code-type',
  '--tm-code-tag',
  '--tm-code-deleted',
  '--tm-code-inserted',
  '--tm-code-invalid',
] as const

export const THEME_COLOR =
  /^(#[0-9a-f]{6}|rgb\(\d{1,3} \d{1,3} \d{1,3} \/ (0|1|0\.\d{1,20})\))$/

// The settings the colours are made from
export interface PaintChoice {
  lightTheme: ThemeChoice
  darkTheme: ThemeChoice
  uiAccent: UiAccent
}

// What PAINT_KEY holds: a mode without a theme has no colours
export type ThemePaint = PaintChoice & { v: number } & Partial<
    Record<ThemeMode, Record<string, string>>
  >

function variables(theme: DerivedTheme): Record<string, string> {
  return {
    ...theme.tokens,
    ...Object.fromEntries(
      Object.entries(theme.code).map(([role, color]) => [
        codeVariable(role as keyof CodePalette),
        color,
      ]),
    ),
  }
}

// The rules of a paint. A mode with a variable missing or not a colour gets
// none: half a theme over the style's colours could be unreadable. The
// selector outweighs every :root[data-…].dark block of index.css.
export function paintCss(paint: ThemePaint): string {
  let css = ''
  for (const mode of ['light', 'dark'] as const) {
    const colors = paint[mode]
    if (!colors) continue
    const valid = (name: string) =>
      typeof colors[name] === 'string' && THEME_COLOR.test(colors[name])
    if (!THEME_VARIABLES.every(valid)) continue
    css += `:root:root:root.${mode}{${THEME_VARIABLES.map((n) => `${n}:${colors[n]}`).join(';')}}`
  }
  return css
}

function writeStyle(css: string) {
  let style = document.getElementById(STYLE_ID)
  if (!css) {
    style?.remove()
    return
  }
  if (!style) {
    style = document.createElement('style')
    style.id = STYLE_ID
    document.head.append(style)
  }
  if (style.textContent !== css) style.textContent = css
}

// Keeps the paint for the next load, or nothing. A write that fails (storage
// full) must not leave an older one behind; blocked storage has none.
function keepPaint(json: string | null) {
  try {
    if (json === null) {
      localStorage.removeItem(PAINT_KEY)
      return
    }
    // Another tab with the same settings writes the same
    if (localStorage.getItem(PAINT_KEY) === json) return
    localStorage.setItem(PAINT_KEY, json)
  } catch {
    try {
      localStorage.removeItem(PAINT_KEY)
    } catch {}
  }
}

// Shows these themes. Without any, the element and what was kept go, and the
// UI style's own colours show.
export function applyThemes(
  choice: PaintChoice,
  light: DerivedTheme | undefined,
  dark: DerivedTheme | undefined,
) {
  if (!light && !dark) {
    writeStyle('')
    keepPaint(null)
    return
  }
  const paint: ThemePaint = {
    v: PAINT_VERSION,
    lightTheme: choice.lightTheme,
    darkTheme: choice.darkTheme,
    uiAccent: choice.uiAccent,
    ...(light && { light: variables(light) }),
    ...(dark && { dark: variables(dark) }),
  }
  writeStyle(paintCss(paint))
  keepPaint(JSON.stringify(paint))
}
