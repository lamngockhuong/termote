import { describe, expect, it } from 'vitest'
import {
  contrast,
  fitLightness,
  flatten,
  fromLab,
  luminance,
  mix,
  mixLab,
  parseHex,
  toLab,
  translucent,
} from './color-math'

const hue = (hex: string) => {
  const [, a, b] = toLab(hex)
  return (Math.atan2(b, a) * 180) / Math.PI
}

describe('contrast', () => {
  it('matches the values WCAG publishes', () => {
    expect(luminance('#ffffff')).toBeCloseTo(1, 5)
    expect(luminance('#000000')).toBe(0)
    expect(contrast('#ffffff', '#000000')).toBeCloseTo(21, 5)
    expect(contrast('#777777', '#ffffff')).toBeCloseTo(4.48, 2)
    expect(contrast('#ffffff', '#767676')).toBeCloseTo(4.54, 2)
    expect(contrast('#123456', '#123456')).toBe(1)
  })
})

describe('mixing', () => {
  it('mixes channels in sRGB', () => {
    expect(mix('#ffffff', '#000000', 0.5)).toBe('#808080')
    expect(mix('#ff0000', '#0000ff', 1)).toBe('#ff0000')
    expect(mix('#ff0000', '#0000ff', 0)).toBe('#0000ff')
  })

  it('writes a translucent colour and lays it over a ground', () => {
    expect(parseHex('#0a80ff')).toEqual([10, 128, 255])
    expect(translucent('#0a80ff', 0.14)).toBe('rgb(10 128 255 / 0.14)')
    expect(flatten('rgb(255 255 255 / 0.5)', '#000000')).toBe('#808080')
    expect(flatten('rgb(1 2 3 / 0)', '#abcdef')).toBe('#abcdef')
    expect(flatten('#123456', '#000000')).toBe('#123456')
    expect(() => flatten('red', '#000000')).toThrow('unparsed colour red')
  })
})

describe('OKLab', () => {
  it('knows the lightness of white, black and pure red', () => {
    expect(toLab('#ffffff')[0]).toBeCloseTo(1, 4)
    expect(toLab('#000000')[0]).toBe(0)
    expect(toLab('#ff0000')[0]).toBeCloseTo(0.628, 3)
  })

  it.each(['#ffffff', '#000000', '#ff0000', '#0b5cb8', '#e0af68', '#808080'])(
    'gives %s back',
    (hex) => {
      expect(fromLab(toLab(hex))).toBe(hex)
    },
  )

  it('gives up chroma, not hue, for a colour the screen does not have', () => {
    const [, a, b] = toLab('#0000ff')
    const light = fromLab([0.85, a, b])
    expect(toLab(light)[0]).toBeCloseTo(0.85, 2)
    expect(Math.abs(hue(light) - hue('#0000ff'))).toBeLessThan(2)
  })
})

describe('fitLightness', () => {
  it('keeps a colour that reads', () => {
    expect(fitLightness('#ff7b70', '#ffffff', () => true)).toBe('#ff7b70')
  })

  it('moves a colour no further than it must, and keeps its hue', () => {
    const reads = (c: string) => contrast(c, '#ffffff') >= 4.5
    const fitted = fitLightness('#40a02b', '#000000', reads)
    expect(contrast(fitted, '#ffffff')).toBeGreaterThanOrEqual(4.5)
    expect(contrast(fitted, '#ffffff')).toBeLessThan(4.6)
    expect(Math.abs(hue(fitted) - hue('#40a02b'))).toBeLessThan(2)
  })

  it('stops at the nearest lightness that reads, past which one may not', () => {
    const start = toLab('#336699')[0]
    const moved = (c: string) => toLab(c)[0] - start
    const reads = (c: string) =>
      (moved(c) > 0.1 && moved(c) < 0.13) || moved(c) > 0.3
    expect(moved(fitLightness('#336699', '#ffffff', reads))).toBeLessThan(0.11)
  })

  it('ends at white or black when nothing reads', () => {
    expect(fitLightness('#336699', '#ffffff', () => false)).toBe('#ffffff')
    expect(fitLightness('#336699', '#000000', () => false)).toBe('#000000')
  })
})

describe('mixLab', () => {
  it('mixes as color-mix in oklab does', () => {
    // What Chromium computes for color-mix(in oklab, #ff0000 50%, #0000ff)
    expect(mixLab('#ff0000', '#0000ff', 0.5)).toBe('#8c53a2')
    expect(mixLab('#112233', '#ffffff', 1)).toBe('#112233')
    expect(mixLab('#112233', '#ffffff', 0)).toBe('#ffffff')
  })
})
