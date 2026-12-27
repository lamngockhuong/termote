// Every colour of the app and the terminal, from the short palette of one
// side (light or dark) of a theme. A colour of the palette is kept where it
// reads; where it does not, only its lightness moves, by as little as makes
// it read on every ground of contrast-pairs.ts. The terminal's background is
// always the palette's, and so are the text and the sixteen ANSI colours of a
// dark side; a light side's are fitted, because most light palettes have ANSI
// colours no one can read on their own background.
import { accentColor, type UiAccent } from '../ui-style'
import {
  contrast,
  difference,
  type Extreme,
  fitLightness,
  luminance,
  mix,
  mixLab,
  translucent,
} from './color-math'
import {
  BUBBLE_TINT,
  MARKDOWN_CODE_GROUND,
  MARKDOWN_QUOTE_GROUND,
  MARKDOWN_TINT,
  STATUS_TINT,
  SURFACES,
  TEXT_CONTRAST,
} from './contrast-pairs'
import { THEMES } from './terminal-palettes'

export type ThemeMode = 'light' | 'dark'

export const ANSI_NAMES = [
  'black',
  'red',
  'green',
  'yellow',
  'blue',
  'purple',
  'cyan',
  'white',
  'brightBlack',
  'brightRed',
  'brightGreen',
  'brightYellow',
  'brightBlue',
  'brightPurple',
  'brightCyan',
  'brightWhite',
] as const
export type AnsiName = (typeof ANSI_NAMES)[number]

// One side of a theme: Windows Terminal's names, and four of the app's own.
// Colours are #rrggbb.
export interface ThemeSide extends Partial<Record<AnsiName, string>> {
  background: string
  foreground: string
  cursorColor?: string
  selectionBackground?: string
  accent?: string
  surface?: string
  surfaceRaised?: string
  border?: string
}

export type TerminalPalette = Record<keyof (typeof THEMES)['dark'], string>

// The same roles as the editor's colours (cm-theme.ts)
export type CodePalette = Record<
  | 'keyword'
  | 'string'
  | 'comment'
  | 'constant'
  | 'fn'
  | 'type'
  | 'tag'
  | 'deleted'
  | 'inserted'
  | 'invalid',
  string
>

// Pele's --pele-* variables (mermaid-render.ts)
export type MermaidPalette = Record<
  | 'bg'
  | 'fg'
  | 'muted'
  | 'line'
  | 'surface'
  | 'surfaceAlt'
  | 'border'
  | 'accent',
  string
>

export interface DerivedTheme {
  // By CSS variable, --tm-bg and the rest
  tokens: Record<string, string>
  terminal: TerminalPalette
  code: CodePalette
  mermaid: MermaidPalette
}

// How far from the background toward the text what a palette leaves out lies
const STEP = { surface: 0.04, raised: 0.05, border: 0.14, borderStrong: 0.12 }
const MUTED = { fg: 0.78, subtle: 0.64 }
// Percent of a colour in a tint, before it gives way
const SOFT = { light: 10, dark: 14 }
const DIFF = { light: 14, dark: 18 }
const SELECTION = { light: 0.28, dark: 0.32 }
// White on an avatar: a dark side's are deeper, so they do not glare
const AVATAR_CONTRAST = { light: TEXT_CONTRAST, dark: 6.5 }
// What the text must still reach on a panel, so that the colours on it keep
// some hue instead of ending up white or black
const SURFACE_ROOM = 5.5
// A cursor is no text: WCAG asks 3:1 of it
const CURSOR_CONTRAST = 3
// A selection nearer to the background than this does not show. Some palettes
// give the background itself, for terminals that then swap the text's colour.
const SELECTION_DIFFERENCE = 0.03

// xterm.js says magenta where Windows Terminal says purple
export const xtermName = (name: AnsiName) =>
  name
    .replace('purple', 'magenta')
    .replace('Purple', 'Magenta') as keyof TerminalPalette

const reads = (text: string, ground: string) =>
  contrast(text, ground) >= TEXT_CONTRAST

// Text goes to the side of the background the palette's own text is on, unless
// not even white or black reads there. One of the two always reads.
function textSide(side: ThemeSide, mode: ThemeMode): Extreme {
  const text = luminance(side.foreground)
  const ground = luminance(side.background)
  const lighter = text === ground ? mode === 'dark' : text > ground
  const [own, other]: Extreme[] = lighter
    ? ['#ffffff', '#000000']
    : ['#000000', '#ffffff']
  return reads(own, side.background) ? own : other
}

// The first of the preferred colours that reads on ground, else white or black
function textOn(ground: string, preferred: readonly string[]): string {
  return [...preferred, '#ffffff', '#000000'].find((c) =>
    reads(c, ground),
  ) as string
}

// What everything else is fitted to: the panels, and the accent on them
function grounds(side: ThemeSide, mode: ThemeMode, chosen?: string) {
  const bg = side.background
  const end = textSide(side, mode)
  const ansi = (name: AnsiName) => side[name] ?? THEMES[mode][xtermName(name)]
  const fitOn = (
    color: string,
    grounds: readonly string[],
    tints: (candidate: string) => readonly string[] = () => [],
  ) =>
    fitLightness(
      color,
      end,
      (c) =>
        grounds.every((g) => reads(c, g)) && tints(c).every((g) => reads(c, g)),
    )

  // A panel the text could not be read on gives way toward the background,
  // which always passes, rather than the text losing its colour.
  const room = (ground: string) => Math.min(SURFACE_ROOM, contrast(end, ground))
  const tintRoom = (ground: string) => room(mix(end, ground, STATUS_TINT))
  const settle = (surface: string) => {
    let part = 0
    let settled = surface
    while (room(settled) < room(bg) || tintRoom(settled) < tintRoom(bg)) {
      part += 1 / 16
      settled = mix(bg, surface, part)
    }
    return settled
  }
  const step = (from: string, part: number) => mix(side.foreground, from, part)
  const surface = settle(side.surface ?? step(bg, STEP.surface))
  const raised = settle(side.surfaceRaised ?? step(surface, STEP.raised))
  const surfaces = [bg, surface, raised]
  const accent = fitOn(chosen ?? side.accent ?? ansi('blue'), surfaces)
  return { bg, end, ansi, fitOn, step, surface, raised, surfaces, accent }
}

// The few colours a small drawing of the theme needs, the same as
// deriveTheme's but for the text, which it also fits to the tints. Settings
// draws every theme at once, and deriving them all would hold its opening up.
export interface ThemePreview {
  background: string
  surface: string
  foreground: string
  accent: string
}

export function previewTheme(side: ThemeSide, mode: ThemeMode): ThemePreview {
  const { bg, fitOn, surface, surfaces, accent } = grounds(side, mode)
  return {
    background: bg,
    surface,
    foreground: fitOn(side.foreground, surfaces),
    accent,
  }
}

export function deriveTheme(
  side: ThemeSide,
  mode: ThemeMode,
  accentChoice: UiAccent = 'auto',
): DerivedTheme {
  const chosen = accentColor(accentChoice)?.[mode][0]
  const { bg, end, ansi, fitOn, step, surface, raised, surfaces, accent } =
    grounds(side, mode, chosen)
  const border = side.border ?? step(bg, STEP.border)

  // A tint gives way, down to nothing, until white or black reads on it
  const tint = (color: string, percent: number, unders: readonly string[]) => {
    let left = percent
    while (
      left > 0 &&
      !unders.every((under) => reads(end, mix(color, under, left / 100)))
    ) {
      left -= 1
    }
    return left / 100
  }
  const diff = (color: string) => mix(color, bg, tint(color, DIFF[mode], [bg]))
  const diffAdd = diff(ansi('green'))
  const diffDel = diff(ansi('red'))

  const soft = tint(accent, SOFT[mode], surfaces)
  const softs = surfaces.map((under) => mix(accent, under, soft))
  const accentText = fitOn(accent, [...surfaces, ...softs])

  const textGrounds = [...surfaces, diffAdd, diffDel]
  const fg = fitOn(side.foreground, [...textGrounds, ...softs])

  // Tinted Markdown is the colour and the text together, so it is the mix that
  // must read, on the grounds `under` gives
  const markdown = (
    color: string,
    under: (candidate: string) => readonly string[] = () => surfaces,
  ) =>
    fitLightness(
      color,
      end,
      (c) =>
        surfaces.every((g) => reads(c, g)) &&
        under(c).every((g) => reads(mix(c, fg, MARKDOWN_TINT), g)),
    )
  const subheading = markdown(ansi('cyan'))
  const quotes = surfaces.map((g) => mix(subheading, g, MARKDOWN_QUOTE_GROUND))
  const fgMuted = fitOn(mix(fg, bg, MUTED.fg), [...textGrounds, ...quotes])
  const fgSubtle = fitOn(mix(fg, bg, MUTED.subtle), surfaces)

  // The reader's own bubble takes less of the accent until the text reads on
  // it: at none it is the panel, where it does.
  let bubblePercent = BUBBLE_TINT * 100
  let bubble = mixLab(accent, surface, BUBBLE_TINT)
  while (!reads(fg, bubble)) {
    bubblePercent -= 1
    bubble = mixLab(accent, surface, bubblePercent / 100)
  }

  // On a middle grey not even white or black reads on its own tint, and the
  // colour ends there: the most it can have.
  const status = (color: string) =>
    fitOn(color, surfaces, (c) =>
      surfaces.map((under) => mix(c, under, STATUS_TINT)),
    )
  const danger = status(ansi('red'))
  const avatar = (color: string) =>
    fitLightness(
      color,
      '#000000',
      (c) => contrast('#ffffff', c) >= AVATAR_CONTRAST[mode],
    )
  const between = (a: AnsiName, b: AnsiName) => mix(ansi(a), ansi(b), 0.5)

  const tokens: Record<string, string> = {
    [SURFACES[0]]: bg,
    [SURFACES[1]]: surface,
    [SURFACES[2]]: raised,
    '--tm-overlay': mode === 'dark' ? 'rgb(0 0 0 / 0.6)' : 'rgb(9 9 11 / 0.35)',
    '--tm-term-bg': bg,
    '--tm-fg': fg,
    '--tm-fg-muted': fgMuted,
    '--tm-fg-subtle': fgSubtle,
    '--tm-border': border,
    '--tm-border-strong': step(border, STEP.borderStrong),
    '--tm-accent': accent,
    '--tm-accent-fg': textOn(accent, mode === 'dark' ? [bg] : ['#ffffff', bg]),
    '--tm-accent-text': accentText,
    '--tm-accent-soft': translucent(accent, soft),
    '--tm-chat-bubble': bubble,
    '--tm-chat-bubble-muted': fitOn(fgMuted, [bubble]),
    '--tm-tint-link': fitOn(accent, [...softs, ...quotes, bubble]),
    '--tm-success': status(ansi('green')),
    '--tm-warning': status(ansi('yellow')),
    '--tm-danger': danger,
    '--tm-info': status(ansi('blue')),
    '--tm-diff-add': diffAdd,
    '--tm-diff-del': diffDel,
    '--tm-md-heading': markdown(ansi('blue')),
    '--tm-md-subheading': subheading,
    '--tm-md-strong': markdown(ansi('yellow')),
    '--tm-md-emphasis': markdown(ansi('purple')),
    '--tm-md-code': markdown(between('red', 'purple'), (c) => [
      ...surfaces,
      ...[...surfaces, ...quotes].map((g) => mix(c, g, MARKDOWN_CODE_GROUND)),
    ]),
    '--tm-avatar-1': avatar(ansi('red')),
    '--tm-avatar-2': avatar(between('red', 'yellow')),
    '--tm-avatar-3': avatar(ansi('yellow')),
    '--tm-avatar-4': avatar(ansi('green')),
    '--tm-avatar-5': avatar(ansi('cyan')),
    '--tm-avatar-6': avatar(ansi('blue')),
    '--tm-avatar-7': avatar(between('blue', 'purple')),
    '--tm-avatar-8': avatar(ansi('purple')),
  }

  // Code lies on the panels and on the editor's active line, over bg alone
  const codeGrounds = [...surfaces, mix(accent, bg, soft)]
  const codeIn = (name: AnsiName) => fitOn(ansi(name), codeGrounds)
  const code: CodePalette = {
    keyword: codeIn('purple'),
    string: codeIn('green'),
    comment: fitOn(fgSubtle, codeGrounds),
    constant: fitOn(between('red', 'yellow'), codeGrounds),
    fn: codeIn('blue'),
    type: codeIn('yellow'),
    tag: codeIn('red'),
    deleted: codeIn('red'),
    inserted: codeIn('green'),
    invalid: fitOn(danger, codeGrounds),
  }

  const cursor = fitLightness(
    chosen ? accent : (side.cursorColor ?? side.foreground),
    end,
    (c) => contrast(c, bg) >= CURSOR_CONTRAST,
  )
  const named = chosen ? undefined : side.selectionBackground
  const selection =
    named && difference(named, bg) >= SELECTION_DIFFERENCE
      ? named
      : mix(accent, bg, SELECTION[mode])
  const term = (color: string) => (mode === 'dark' ? color : fitOn(color, [bg]))
  const terminalFg = term(side.foreground)
  const terminal: TerminalPalette = {
    background: bg,
    foreground: terminalFg,
    cursor,
    cursorAccent: textOn(cursor, [bg, terminalFg]),
    selectionBackground: selection,
    selectionForeground: textOn(selection, [terminalFg, bg]),
    black: term(ansi('black')),
    red: term(ansi('red')),
    green: term(ansi('green')),
    yellow: term(ansi('yellow')),
    blue: term(ansi('blue')),
    magenta: term(ansi('purple')),
    cyan: term(ansi('cyan')),
    white: term(ansi('white')),
    brightBlack: term(ansi('brightBlack')),
    brightRed: term(ansi('brightRed')),
    brightGreen: term(ansi('brightGreen')),
    brightYellow: term(ansi('brightYellow')),
    brightBlue: term(ansi('brightBlue')),
    brightMagenta: term(ansi('brightPurple')),
    brightCyan: term(ansi('brightCyan')),
    brightWhite: term(ansi('brightWhite')),
  }

  const mermaid: MermaidPalette = {
    bg,
    fg,
    muted: fgMuted,
    line: fg,
    surface,
    surfaceAlt: raised,
    border: fgSubtle,
    accent,
  }

  return { tokens, terminal, code, mermaid }
}
