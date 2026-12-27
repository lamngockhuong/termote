// The theme file Settings offers to start from: the terminal's own palettes
// (terminal-palettes.ts) with the neutral style's colors (index.css), so it
// holds a value for every field and nothing of anyone else's
import {
  ANSI_NAMES,
  type ThemeMode,
  type ThemeSide,
  xtermName,
} from './derive-theme'
import type { CustomTheme } from './parse-theme'
import { THEMES } from './terminal-palettes'

const side = (
  mode: ThemeMode,
  colors: Required<
    Pick<
      ThemeSide,
      | 'background'
      | 'selectionBackground'
      | 'accent'
      | 'surface'
      | 'surfaceRaised'
      | 'border'
    >
  >,
): ThemeSide => ({
  ...colors,
  foreground: THEMES[mode].foreground,
  cursorColor: THEMES[mode].cursor,
  ...Object.fromEntries(
    ANSI_NAMES.map((name) => [name, THEMES[mode][xtermName(name)]]),
  ),
})

export const SAMPLE_THEME: CustomTheme = {
  name: 'My theme', // i18n-ignore: a value in the file, for the user to change
  dark: side('dark', {
    background: '#1a1a1d',
    selectionBackground: '#3b3b66',
    accent: '#818cf8',
    surface: '#202024',
    surfaceRaised: '#29292e',
    border: '#2f2f34',
  }),
  light: side('light', {
    background: '#f7f7f8',
    selectionBackground: '#c9c7f5',
    accent: '#4f46e5',
    surface: '#f0f0f2',
    surfaceRaised: '#ffffff',
    border: '#e1e1e5',
  }),
}
