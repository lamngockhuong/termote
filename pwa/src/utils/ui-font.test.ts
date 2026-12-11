import { describe, expect, it } from 'vitest'
import css from '../index.css?raw'
import { applyUiFont, DEFAULT_SANS, UI_FONT_VAR, uiFontFamily } from './ui-font'

describe('uiFontFamily', () => {
  it('puts the font before the defaults, quoted', () => {
    expect(uiFontFamily('Inter, Noto Sans')).toBe(
      `"Inter", "Noto Sans", ${DEFAULT_SANS}`,
    )
    expect(uiFontFamily('')).toBe(DEFAULT_SANS)
  })

  it('keeps the defaults of index.css', () => {
    expect(css).toContain(`  ${UI_FONT_VAR}: ${DEFAULT_SANS};`)
  })
})

describe('applyUiFont', () => {
  it('sets the font on the root, and takes it away when empty', () => {
    const root = document.createElement('div')
    applyUiFont('Inter', root)
    expect(root.style.getPropertyValue(UI_FONT_VAR)).toBe(
      `"Inter", ${DEFAULT_SANS}`,
    )
    applyUiFont(' , ', root)
    expect(root.style.getPropertyValue(UI_FONT_VAR)).toBe('')
  })
})
