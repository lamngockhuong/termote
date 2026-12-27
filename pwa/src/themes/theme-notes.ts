// What the user is told about a theme before it is saved: the colors the app
// changes to be readable, and those it leaves hard to read
import { contrast } from './color-math'
import { TEXT_CONTRAST } from './contrast-pairs'
import {
  ANSI_NAMES,
  type AnsiName,
  type DerivedTheme,
  type ThemeMode,
  type ThemeSide,
  xtermName,
} from './derive-theme'
import { THEMES } from './terminal-palettes'

// The terminal colors hard to read on a dark side, which the terminal draws
// as they are, those the side does not name (the terminal's own) too. Black
// is a ground more than a text and never counts.
export function faintColors(side: ThemeSide): AnsiName[] {
  return ANSI_NAMES.filter(
    (name) =>
      name !== 'black' &&
      contrast(side[name] ?? THEMES.dark[xtermName(name)], side.background) <
        TEXT_CONTRAST,
  )
}

// The fields of a side the app draws in another color than the file's
export function fittedColors(
  side: ThemeSide,
  mode: ThemeMode,
  { tokens, terminal }: DerivedTheme,
): (keyof ThemeSide)[] {
  const drawn: [keyof ThemeSide, string][] = [
    ['foreground', tokens['--tm-fg']],
    ['cursorColor', terminal.cursor],
    ['selectionBackground', terminal.selectionBackground],
    ['accent', tokens['--tm-accent']],
    ['surface', tokens['--tm-surface']],
    ['surfaceRaised', tokens['--tm-surface-raised']],
  ]
  if (mode === 'light')
    for (const name of ANSI_NAMES) drawn.push([name, terminal[xtermName(name)]])
  return drawn.flatMap(([field, color]) =>
    side[field] && side[field] !== color ? [field] : [],
  )
}
