// Static checks for the title bar folded into the page (Window Controls
// Overlay): the manifest asks for it, and index.css lays the top row out under
// the controls. jsdom does not load the stylesheet, so the files are imported
// as text.
import { describe, expect, it } from 'vitest'
import viteConfig from '../vite.config.ts?raw'
import css from './index.css?raw'

const WCO = '(display-mode: window-controls-overlay)'

// The body of the last `@media <query> {` block (the first one with this
// query is inside the wco: variant), up to its closing brace
function media(query: string): string {
  const start = css.lastIndexOf(`@media ${query} {`)
  if (start < 0) throw new Error(`no @media ${query}`)
  let depth = 0
  for (let i = css.indexOf('{', start); i < css.length; i++) {
    if (css[i] === '{') depth++
    else if (css[i] === '}' && --depth === 0) return css.slice(start, i)
  }
  throw new Error('unclosed block')
}

describe('Window Controls Overlay', () => {
  it('is offered by the manifest, falling back to standalone', () => {
    expect(viteConfig).toContain("display: 'standalone'")
    expect(viteConfig).toContain(
      "display_override: ['window-controls-overlay']",
    )
  })

  it('has a wco: variant on that display mode only', () => {
    expect(css).toMatch(
      /@custom-variant wco \{\s*@media \(display-mode: window-controls-overlay\) \{\s*@slot;/,
    )
  })

  it('keeps the installed app rules with the title bar folded', () => {
    expect(css).toContain(
      `@media (display-mode: standalone), ${WCO} {\n  :root {\n    --app-height: 100lvh;`,
    )
  })

  it('measures the controls from the title bar area, zero without it', () => {
    const block = media(WCO)
    expect(block).toContain('--titlebar-left: env(titlebar-area-x, 0px);')
    expect(block).toMatch(
      /--titlebar-right: calc\(\s*100vw - env\(titlebar-area-x, 0px\) - env\(titlebar-area-width, 100vw\)\s*\);/,
    )
    expect(block).toContain(
      '--titlebar-height: env(titlebar-area-height, 0px);',
    )
  })

  it('drags the window from a title bar row but not from what it holds', () => {
    const block = media(WCO)
    expect(block).toMatch(
      /\[data-titlebar\] \{\s*-webkit-app-region: drag;\s*app-region: drag;/,
    )
    const noDrag = block.slice(block.indexOf('[data-titlebar]\n'))
    for (const sel of [
      'button',
      '[role]',
      '[tabindex]',
      '[draggable="true"]',
      // The brand mark blinks on hover, which a drag region never gets
      '.owl-blink-hover',
    ])
      expect(noDrag).toContain(sel)
    for (const sel of ['[role="separator"]', 'dialog:modal', '[popover]'])
      expect(noDrag).toContain(sel)
    expect(noDrag).toMatch(
      /-webkit-app-region: no-drag;\s*app-region: no-drag;/,
    )
  })
})
