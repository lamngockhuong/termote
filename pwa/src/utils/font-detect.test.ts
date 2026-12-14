import { afterEach, describe, expect, it } from 'vitest'
import viteConfig from '../../vite.config.ts?raw'
import bundledCss from '../assets/fonts/bundled/bundled-fonts.css?raw'
import indexCss from '../index.css?raw'
import {
  BUNDLED_MONO_FONTS,
  fontLabel,
  installedFonts,
  resetFontsForTest,
} from './font-detect'

afterEach(resetFontsForTest)

// A canvas whose text is wider only in a font the device "has"
function docWith(has: string[]): Document {
  const ctx = {
    font: '',
    measureText() {
      return {
        width: has.some((f) => this.font.includes(`"${f}"`)) ? 120 : 100,
      }
    },
  }
  return {
    createElement: () => ({ getContext: () => ctx }),
  } as unknown as Document
}

describe('installedFonts', () => {
  it('keeps the names drawn wider or narrower than the fallbacks', () => {
    expect(
      installedFonts(['Inter', 'Nope', 'Roboto'], docWith(['Inter', 'Roboto'])),
    ).toEqual(['Inter', 'Roboto'])
  })

  it('finds none without a canvas', () => {
    const doc = {
      createElement: () => ({ getContext: () => null }),
    } as unknown as Document
    expect(installedFonts(['Inter'], doc)).toEqual([])
  })

  it('finds none when the canvas cannot be made', () => {
    const doc = {
      createElement: () => {
        throw new Error('no canvas')
      },
    } as unknown as Document
    expect(installedFonts(['Inter'], doc)).toEqual([])
  })
})

describe('the fonts shipped with Termote', () => {
  it('are listed under their own names', () => {
    expect(BUNDLED_MONO_FONTS.map(fontLabel)).toEqual([
      'JetBrains Mono',
      'Fira Code',
      'Space Mono',
      'IBM Plex Mono',
    ])
    expect(fontLabel('Cascadia Code')).toBe('Cascadia Code')
  })

  it('never stand in for a font a style names, until one is picked', () => {
    const faces = [...bundledCss.matchAll(/font-family: "([^"]+)"/g)].map(
      (m) => m[1],
    )
    expect(faces.length).toBeGreaterThan(0)
    for (const face of faces)
      expect(BUNDLED_MONO_FONTS as readonly string[]).toContain(face)
    // The styles' stacks name JetBrains Mono itself: the device's copy only
    expect(indexCss).toContain('"JetBrains Mono"')
    expect(indexCss).not.toContain('"Termote ')
  })
  it('are not installed with the app: fetched once one is picked', () => {
    expect(viteConfig).toContain("'**/assets/fonts/**'")
    expect(viteConfig).toContain("return 'assets/fonts/[name]-[hash][extname]'")
  })
  it('carry their licenses into the build', () => {
    expect(viteConfig).toContain('bundledFontLicenses(),')
    expect(viteConfig).toMatch(/fileName: `assets\/fonts\/\$\{name\}`/)
  })
})
