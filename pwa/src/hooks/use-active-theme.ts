import { useLayoutEffect } from 'react'
import { useTheme } from '../contexts/theme-context'
import { applyThemes } from '../themes/apply-theme'
import { useCustomThemes } from '../themes/custom-themes'
import type { DerivedTheme } from '../themes/derive-theme'
import { chosenTheme } from '../themes/theme-choice'
import { useSettings } from './use-settings'

// The colours of the theme on screen, or undefined while the UI style's own
// show. The same object until a colour changes, whatever the theme is called:
// an effect that draws with them depends on it, not on the theme's id.
export function useActiveTheme(): DerivedTheme | undefined {
  const { settings } = useSettings()
  // Again when one of the user's own themes changes
  useCustomThemes()
  const { resolvedTheme } = useTheme()
  return chosenTheme(
    resolvedTheme === 'dark' ? settings.darkTheme : settings.lightTheme,
    resolvedTheme,
    settings.uiAccent,
  )
}

// Paints the themes chosen in Settings, here or in another tab (App only).
// Before the browser paints and before any effect reads the tokens.
export function useApplyThemes() {
  const { settings } = useSettings()
  // Again when one of the user's own themes changes
  useCustomThemes()
  const { lightTheme, darkTheme, uiAccent } = settings
  const light = chosenTheme(lightTheme, 'light', uiAccent)
  const dark = chosenTheme(darkTheme, 'dark', uiAccent)
  useLayoutEffect(
    () => applyThemes({ lightTheme, darkTheme, uiAccent }, light, dark),
    [lightTheme, darkTheme, uiAccent, light, dark],
  )
}
