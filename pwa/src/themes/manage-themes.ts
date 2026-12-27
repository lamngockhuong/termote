// Saving and deleting a theme together with the settings that name it
import { readSettings, writeSettingsPatch } from '../hooks/use-settings'
import {
  readCustomThemes,
  replacedTheme,
  savedEntries,
  type ThemeWrite,
  themeId,
  writeCustomThemes,
} from './custom-themes'
import type { CustomTheme } from './parse-theme'
import { AUTO_THEME, customChoice, modesWithout } from './theme-choice'

// Saves a theme and chooses it for each mode it has; a mode that chose it or
// the theme it replaces and that it has no colors for goes back to the style's.
// Both or neither: where the settings cannot be written the theme goes back to
// what it was.
export function saveAndUse(theme: CustomTheme): ThemeWrite {
  const themes = readCustomThemes()
  const id = replacedTheme(theme, themes) ?? themeId(theme)
  const before = savedEntries([id])
  const lost = modesWithout({ [id]: theme }, readSettings())
  const written = writeCustomThemes({ [id]: theme })
  if (written !== 'ok') return written
  const choice = customChoice(id)
  try {
    writeSettingsPatch({
      ...Object.fromEntries(lost.map((mode) => [`${mode}Theme`, AUTO_THEME])),
      ...(theme.light && { lightTheme: choice }),
      ...(theme.dark && { darkTheme: choice }),
    })
  } catch {
    return writeCustomThemes(before) === 'ok' ? 'failed' : 'partial'
  }
  return 'ok'
}

// Deletes a theme; a mode that used it goes back to the style's colors, first:
// a choice left behind would take up a theme saved under the same id later
export function deleteTheme(id: string): ThemeWrite {
  const choice = customChoice(id)
  const set = (keys: ('lightTheme' | 'darkTheme')[], value: string) => {
    if (keys.length)
      writeSettingsPatch(Object.fromEntries(keys.map((key) => [key, value])))
  }
  const before = readSettings()
  const used = (['lightTheme', 'darkTheme'] as const).filter(
    (key) => before[key] === choice,
  )
  try {
    set(used, AUTO_THEME)
  } catch {
    return 'failed'
  }
  const written = writeCustomThemes({ [id]: null })
  if (written !== 'ok')
    try {
      // Only what was reset above, and what no other tab has changed since
      const now = readSettings()
      set(
        used.filter((key) => now[key] === AUTO_THEME),
        choice,
      )
    } catch {
      return 'partial'
    }
  return written
}
