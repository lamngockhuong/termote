// Which of a list of fonts this device has: a page cannot list the fonts
// installed (only Chromium's Local Font Access does, behind a permission
// prompt), so each name is drawn on a canvas and kept when its width differs
// from the generic fallbacks'. Nothing leaves the device.

// Common interface fonts of Windows, macOS, Linux and the web
export const UI_FONTS = [
  'Segoe UI',
  'Segoe UI Variable Text',
  'Inter',
  'Roboto',
  'Noto Sans',
  'Open Sans',
  'Lato',
  'Source Sans 3',
  'IBM Plex Sans',
  'Fira Sans',
  'Be Vietnam Pro',
  'Ubuntu',
  'Cantarell',
  'SF Pro Text',
  'Helvetica Neue',
  'Arial',
  'Calibri',
  'Tahoma',
  'Verdana',
] as const

// Monospace fonts shipped with Termote (assets/fonts/bundled): offered on
// every device, a phone too, whatever is installed. Their faces are named
// apart ("Termote JetBrains Mono"), so a stack that names the font itself
// (the styles' --tm-font-mono) keeps the device's copy or its fallback, and
// nothing changes until one is picked.
export const BUNDLED_FONT_PREFIX = 'Termote '
export const BUNDLED_MONO_FONTS = [
  'Termote JetBrains Mono',
  'Termote Fira Code',
  'Termote Space Mono',
  'Termote IBM Plex Mono',
] as const

// The name a font is listed under: a shipped one without the prefix
export function fontLabel(family: string): string {
  return (BUNDLED_MONO_FONTS as readonly string[]).includes(family)
    ? family.slice(BUNDLED_FONT_PREFIX.length)
    : family
}

// Monospace fonts: the only ones the terminal is offered
export const MONO_FONTS = [
  'Cascadia Code',
  'Cascadia Mono',
  'CaskaydiaCove Nerd Font',
  'Consolas',
  'JetBrains Mono',
  'JetBrainsMono Nerd Font',
  'Fira Code',
  'FiraCode Nerd Font',
  'Source Code Pro',
  'Hack',
  'Hack Nerd Font',
  'MesloLGS NF',
  'Iosevka',
  'Roboto Mono',
  'Inconsolata',
  'Geist Mono',
  'Victor Mono',
  'Noto Sans Mono',
  'Lucida Console',
  'IBM Plex Mono',
  'Ubuntu Mono',
  'DejaVu Sans Mono',
  'SF Mono',
  'Menlo',
  'Monaco',
  'Courier New',
] as const

const SAMPLE = 'mmmmmmmmmmlli1WQ@#'
const BASES = ['monospace', 'sans-serif', 'serif']
const found = new Map<string, boolean>()

export function installedFonts(
  names: readonly string[],
  doc: Document = document,
): string[] {
  let ctx: CanvasRenderingContext2D | null = null
  try {
    ctx = doc.createElement('canvas').getContext('2d')
  } catch {
    return []
  }
  if (!ctx) return []
  const c = ctx
  const width = (family: string) => {
    c.font = `72px ${family}`
    return c.measureText(SAMPLE).width
  }
  const base = BASES.map(width)
  return names.filter((name) => {
    let has = found.get(name)
    if (has === undefined) {
      has = BASES.some((b, i) => width(`"${name}", ${b}`) !== base[i])
      found.set(name, has)
    }
    return has
  })
}

export function resetFontsForTest() {
  found.clear()
}
