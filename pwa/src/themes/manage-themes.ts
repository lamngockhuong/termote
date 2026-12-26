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
import { AUTO_THEME, customChoice, lostModes } from './theme-choice'

// Saves a theme and chooses it for each mode it has; a mode that used the
// theme it replaces and that it has no colors for goes back to the style's.
// Both or neither: where the settings cannot be written the theme goes back to
// what it was.
export function saveAndUse(theme: CustomTheme): ThemeWrite {
  const themes = readCustomThemes()
  const id = replacedTheme(theme, themes) ?? themeId(theme)
  const before = savedEntries([id])
  const lost = lostModes(themes, { ...themes, [id]: theme }, readSettings())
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
  const { lightTheme, darkTheme } = readSettings()
  const choice = customChoice(id)
  const used = lightTheme === choice || darkTheme === choice
  if (used)
    try {
      writeSettingsPatch({
        ...(lightTheme === choice && { lightTheme: AUTO_THEME }),
        ...(darkTheme === choice && { darkTheme: AUTO_THEME }),
      })
    } catch {
      return 'failed'
    }
  const written = writeCustomThemes({ [id]: null })
  if (written !== 'ok' && used)
    try {
      writeSettingsPatch({ lightTheme, darkTheme })
    } catch {
      return 'partial'
    }
  return written
}
