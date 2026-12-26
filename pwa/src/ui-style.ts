// UI styles the user picks in Settings. Each one is a token set in index.css,
// selected by data-ui-style on <html>. index.html sets the attribute before
// React runs (so the page never paints another style first) with an inline copy
// of resolveUiStyle; theme-tokens.test.ts keeps the two in step.

// Settings names each one (STYLE_LABEL in components/settings-modal.tsx).
// accent is the style's own --tm-accent (light, dark), and ground its
// [--tm-bg, --tm-surface, --tm-fg]: Settings draws them even while an accent
// color, a color theme or the other mode overrides the tokens.
export const UI_STYLES = [
  {
    id: 'neutral',
    accent: { light: '#4f46e5', dark: '#818cf8' },
    ground: {
      light: ['#f7f7f8', '#f0f0f2', '#27272a'],
      dark: ['#1a1a1d', '#202024', '#c5c5cb'],
    },
  },
  {
    id: 'terminal',
    accent: { light: '#0d7a41', dark: '#3ddc84' },
    ground: {
      light: ['#f7f8f6', '#eef1ed', '#262b28'],
      dark: ['#0f1110', '#161917', '#bdc6c0'],
    },
  },
  {
    id: 'native',
    accent: { light: '#0062cc', dark: '#4c9cf8' },
    ground: {
      light: ['#f2f2f7', '#ffffff', '#1c1c1e'],
      dark: ['#121214', '#1c1c1e', '#c4c4c8'],
    },
  },
] as const

export type UiStyle = (typeof UI_STYLES)[number]['id']

export const DEFAULT_UI_STYLE: UiStyle = 'neutral'

// A stored value from an older or edited config may be anything.
export function resolveUiStyle(value: unknown): UiStyle {
  return UI_STYLES.some((s) => s.id === value)
    ? (value as UiStyle)
    : DEFAULT_UI_STYLE
}

export function applyUiStyle(style: UiStyle) {
  document.documentElement.dataset.uiStyle = resolveUiStyle(style)
}

// Accent colors, independent of the style the way light and dark are. 'auto'
// keeps the style's own accent; any other one sets data-accent on <html>, whose
// blocks in index.css override --tm-accent, --tm-accent-fg, --tm-accent-text and
// --tm-accent-soft (theme-tokens.test.ts checks the values match and the
// contrast on every style). Each pair is [accent, accent-fg, accent-text]:
// accent-text is the accent text of a selected item on the tint, darker in
// light and lighter in dark where the accent itself misses 4.5:1 there.
// index.html applies it before React runs, like the style.
export const UI_ACCENTS = [
  { id: 'auto' },
  {
    id: 'indigo',
    light: ['#4f46e5', '#ffffff', '#4f46e5'],
    dark: ['#818cf8', '#0b0b1a', '#97a0f9'],
  },
  {
    id: 'blue',
    light: ['#0062cc', '#ffffff', '#0060c8'],
    dark: ['#4c9cf8', '#050d18', '#67abf9'],
  },
  {
    id: 'teal',
    light: ['#0f766e', '#ffffff', '#0e7069'],
    dark: ['#2dd4bf', '#04201c', '#2dd4bf'],
  },
  {
    id: 'green',
    light: ['#0d7a41', '#ffffff', '#0c733d'],
    dark: ['#3ddc84', '#04140b', '#3ddc84'],
  },
  {
    id: 'orange',
    light: ['#b83f0b', '#ffffff', '#b03c0b'],
    dark: ['#fb923c', '#1f0d02', '#fb923c'],
  },
  {
    id: 'pink',
    light: ['#be185d', '#ffffff', '#bc185c'],
    dark: ['#f472b6', '#22061a', '#f581be'],
  },
  {
    id: 'violet',
    light: ['#7c3aed', '#ffffff', '#7834ec'],
    dark: ['#a78bfa', '#120a26', '#b299fb'],
  },
] as const

export type UiAccent = (typeof UI_ACCENTS)[number]['id']
export type AccentColor = Exclude<(typeof UI_ACCENTS)[number], { id: 'auto' }>

export const DEFAULT_UI_ACCENT: UiAccent = 'auto'

export function resolveUiAccent(value: unknown): UiAccent {
  return UI_ACCENTS.some((a) => a.id === value)
    ? (value as UiAccent)
    : DEFAULT_UI_ACCENT
}

// The colors of an accent other than 'auto'
export function accentColor(accent: UiAccent): AccentColor | undefined {
  return UI_ACCENTS.find(
    (a): a is AccentColor => a.id === accent && a.id !== 'auto',
  )
}

export function applyUiAccent(accent: UiAccent) {
  const resolved = resolveUiAccent(accent)
  if (resolved === 'auto') {
    delete document.documentElement.dataset.accent
  } else {
    document.documentElement.dataset.accent = resolved
  }
}

// Reads a raw token (e.g. --tm-bg) for the current style and theme; empty when
// the stylesheet is not loaded (tests).
export function readToken(name: string): string {
  return getComputedStyle(document.documentElement)
    .getPropertyValue(name)
    .trim()
}

// The browser chrome takes the app background. Run it after both the style and
// the theme class are on <html>.
export function syncThemeColor() {
  const color = readToken('--tm-bg')
  if (!color) return
  for (const meta of document.querySelectorAll('meta[name="theme-color"]')) {
    meta.setAttribute('content', color)
  }
}
