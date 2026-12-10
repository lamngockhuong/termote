import { afterEach, describe, expect, it } from 'vitest'
import css from './index.css?raw'
import {
  applyMarkdownStyle,
  DEFAULT_MARKDOWN_STYLE,
  MARKDOWN_STYLES,
  type MarkdownStyle,
  resolveMarkdownStyle,
} from './markdown-style'

const root = document.documentElement

describe('markdown-style', () => {
  afterEach(() => {
    delete root.dataset.markdownStyle
  })

  it('lists four styles with plain, the look before the setting, as the default', () => {
    expect(MARKDOWN_STYLES).toEqual([
      'plain',
      'editorial',
      'tinted',
      'colorful',
    ])
    expect(DEFAULT_MARKDOWN_STYLE).toBe('plain')
  })

  it('keeps a known style and replaces anything else with plain', () => {
    expect(resolveMarkdownStyle('tinted')).toBe('tinted')
    for (const v of ['fancy', '', null, undefined, 3, {}])
      expect(resolveMarkdownStyle(v)).toBe('plain')
  })

  it('sets data-markdown-style on <html>, an unknown value as plain', () => {
    applyMarkdownStyle('colorful')
    expect(root.dataset.markdownStyle).toBe('colorful')
    applyMarkdownStyle('gold' as MarkdownStyle)
    expect(root.dataset.markdownStyle).toBe('plain')
  })

  it('has rules for every style but plain, which keeps the body as it is', () => {
    for (const s of MARKDOWN_STYLES) {
      const rule = `[data-markdown-style="${s}"] .md-styled`
      if (s === 'plain') expect(css).not.toContain(rule)
      else expect(css).toContain(rule)
    }
  })

  it('never recolors inline code inside a link or a file chip', () => {
    const code = [...css.matchAll(/\.md-styled ([^{]*>\s*code)\s*\{/g)].map(
      (m) => m[1],
    )
    expect(code.length).toBe(3)
    for (const sel of code) expect(sel).toBe(':not(pre, a, button) > code')
  })
})
