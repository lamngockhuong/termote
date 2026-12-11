// The interface font (Settings → Appearance): a font installed on this
// device, put before the style's sans-serif fonts. The terminal keeps its
// own font (terminal-font.ts), monospace whatever this is; so do code and
// the labels a style draws in monospace.

import { quoteFamilies } from './terminal-font'

export const UI_FONT_VAR = '--tm-font-sans'

export const DEFAULT_SANS =
  '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", sans-serif'

export function uiFontFamily(custom = ''): string {
  return [...quoteFamilies(custom), DEFAULT_SANS].join(', ')
}

export function applyUiFont(
  custom = '',
  root: HTMLElement = document.documentElement,
): void {
  if (quoteFamilies(custom).length)
    root.style.setProperty(UI_FONT_VAR, uiFontFamily(custom))
  else root.style.removeProperty(UI_FONT_VAR)
}
