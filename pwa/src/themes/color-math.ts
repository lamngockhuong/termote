// Colour arithmetic for the themes: WCAG contrast, mixing in sRGB as CSS
// does it, and OKLab (https://bottosson.github.io/posts/oklab/), where a
// colour's lightness changes without its hue. Colours are #rrggbb.

type Vector = readonly [number, number, number]

const WHITE = '#ffffff'
const BLACK = '#000000'
export type Extreme = typeof WHITE | typeof BLACK

export function parseHex(hex: string): Vector {
  const n = Number.parseInt(hex.slice(1), 16)
  return [n >> 16, (n >> 8) & 255, n & 255]
}

function toHex(rgb: Vector): string {
  return `#${rgb.map((c) => Math.round(c).toString(16).padStart(2, '0')).join('')}`
}

const toLinear = (c: number) =>
  c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
const fromLinear = (c: number) =>
  c <= 0.0031308 ? c * 12.92 : 1.055 * c ** (1 / 2.4) - 0.055

function linearRgb(hex: string): Vector {
  const [r, g, b] = parseHex(hex)
  return [toLinear(r / 255), toLinear(g / 255), toLinear(b / 255)]
}

// WCAG relative luminance
export function luminance(hex: string): number {
  const [r, g, b] = linearRgb(hex)
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

// WCAG contrast ratio, 1 to 21
export function contrast(a: string, b: string): number {
  const x = luminance(a)
  const y = luminance(b)
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

// `part` of a (0 to 1) and the rest of b: color-mix in srgb, and also what a
// at that opacity over b looks like
export function mix(a: string, b: string, part: number): string {
  const [p, q] = [parseHex(a), parseHex(b)]
  const channel = (i: 0 | 1 | 2) => p[i] * part + q[i] * (1 - part)
  return toHex([channel(0), channel(1), channel(2)])
}

// The same in OKLab: color-mix in oklab
export function mixLab(a: string, b: string, part: number): string {
  const [p, q] = [toLab(a), toLab(b)]
  const channel = (i: 0 | 1 | 2) => p[i] * part + q[i] * (1 - part)
  return fromLab([channel(0), channel(1), channel(2)])
}

// A colour at an opacity, as the tokens write it
export function translucent(hex: string, alpha: number): string {
  return `rgb(${parseHex(hex).join(' ')} / ${alpha})`
}

// A token's value (#rrggbb, or rgb(r g b / a)) as it looks on `under`
export function flatten(value: string, under: string): string {
  if (value.startsWith('#')) return value
  const m = value.match(/^rgb\((\d+) (\d+) (\d+) \/ ([\d.]+)\)$/)
  if (!m) throw new Error(`unparsed colour ${value}`)
  const top = toHex([Number(m[1]), Number(m[2]), Number(m[3])])
  return mix(top, under, Number(m[4]))
}

export function toLab(hex: string): Vector {
  const [r, g, b] = linearRgb(hex)
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ]
}

// How far apart two colours look (OKLab): about 0.02 is the least one notices
export function difference(a: string, b: string): number {
  const other = toLab(b)
  return Math.hypot(...toLab(a).map((v, i) => v - other[i]))
}

// Linear sRGB, outside 0 to 1 when the screen has no such colour
function labToLinear([L, a, b]: Vector): Vector {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ]
}

const IN_GAMUT = 0.0005
const CHROMA_STEPS = 12

// The colour of that lightness and hue, with as much of its chroma as the
// screen can show
export function fromLab([L, a, b]: Vector): string {
  const at = (chroma: number) => labToLinear([L, a * chroma, b * chroma])
  const shown = (rgb: Vector) =>
    rgb.every((c) => c >= -IN_GAMUT && c <= 1 + IN_GAMUT)
  let rgb = at(1)
  if (!shown(rgb)) {
    let low = 0
    let high = 1
    for (let i = 0; i < CHROMA_STEPS; i++) {
      const mid = (low + high) / 2
      if (shown(at(mid))) low = mid
      else high = mid
    }
    rgb = at(low)
  }
  const channel = (c: number) => fromLinear(Math.min(1, Math.max(0, c))) * 255
  return toHex([channel(rgb[0]), channel(rgb[1]), channel(rgb[2])])
}

// About one step of an 8-bit grey, so the walk passes over no colour a screen
// would tell apart
const LIGHTNESS_STEP = 1 / 256

// The colour itself where it reads, else the nearest lightness toward white
// or black that does, its hue kept. It walks instead of halving the way: when
// the ground is a tint of the colour, a lightness that reads can have one that
// does not beyond it. White or black itself when nothing between reads, so a
// caller whose `reads` accepts that end always gets a colour that reads.
export function fitLightness(
  color: string,
  toward: Extreme,
  reads: (candidate: string) => boolean,
): string {
  if (reads(color)) return color
  const [L, a, b] = toLab(color)
  const way = toward === WHITE ? LIGHTNESS_STEP : -LIGHTNESS_STEP
  for (let l = L + way; l > 0 && l < 1; l += way) {
    const candidate = fromLab([l, a, b])
    if (reads(candidate)) return candidate
  }
  return toward
}
