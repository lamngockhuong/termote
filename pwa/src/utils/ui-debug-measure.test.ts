import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  blockedOf,
  clip,
  displayMode,
  fieldKind,
  measureLayout,
  messageOf,
  removeUiDebugProbe,
  sourceOf,
  UI_DEBUG_MESSAGE_SCAN,
} from './ui-debug-measure'

describe('ui-debug-measure', () => {
  afterEach(() => {
    removeUiDebugProbe()
    vi.restoreAllMocks()
    Reflect.deleteProperty(window, 'visualViewport')
    document.body.innerHTML = ''
  })

  it('measures the window, the units and the frames', () => {
    const root = document.createElement('div')
    root.id = 'root'
    const frame = document.createElement('div')
    frame.dataset.appFrame = ''
    root.appendChild(frame)
    document.body.appendChild(root)
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue({
      top: 3,
      height: 700,
    } as DOMRect)
    const m = measureLayout()
    expect(m).toMatchObject({
      innerW: window.innerWidth,
      innerH: window.innerHeight,
      dpr: window.devicePixelRatio,
      dvh: 700,
      svh: 700,
      lvh: 700,
      vh: 700,
      pct: 700,
      bodyTop: 3,
      rootH: 700,
      frameTop: 3,
      frameH: 700,
    })
    expect(m.vvH).toBeUndefined()
    // One probe, reused
    measureLayout()
    expect(document.querySelectorAll('[data-ui-debug-probe]')).toHaveLength(1)
    removeUiDebugProbe()
    expect(document.querySelector('[data-ui-debug-probe]')).toBeNull()
  })

  it('reads the visual viewport, and leaves out a frame not there', () => {
    Object.defineProperty(window, 'visualViewport', {
      configurable: true,
      value: { width: 390, height: 380, offsetTop: 12, pageTop: 40 },
    })
    const m = measureLayout()
    expect(m).toMatchObject({ vvW: 390, vvH: 380, vvTop: 12, vvPageTop: 40 })
    expect(m.rootH).toBeUndefined()
    expect(m.frameH).toBeUndefined()
  })

  it('names the display mode', () => {
    expect(displayMode()).toBe('browser')
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (q) => ({ matches: q.includes('standalone') }) as MediaQueryList,
    )
    expect(displayMode()).toBe('standalone')
  })

  it('cuts a string to what the server takes, by character', () => {
    expect(clip('mode', 'é'.repeat(35))).toBe('é'.repeat(30))
    // The longest display mode fits whole
    expect(clip('mode', 'window-controls-overlay')).toBe(
      'window-controls-overlay',
    )
    expect(clip('msg', 'short')).toBe('short')
  })

  it('keeps no query or fragment of a URL in a message', () => {
    expect(
      messageOf(
        'GET https://h.example/api?token=abc#x failed; see wss://w.example/s#k and "http://a.b/c?d"',
      ),
    ).toBe(
      'GET https://h.example/api failed; see wss://w.example/s and "http://a.b/c"',
    )
    expect(messageOf('plain ? message # here')).toBe('plain ? message # here')
    // Only the start of a long message is read: a run of slashes is quick
    const slashes = messageOf(`${'/'.repeat(40_000)}?token=abc`)
    expect(slashes).toBe('/'.repeat(UI_DEBUG_MESSAGE_SCAN))
    // A URL cut inside its query at the end loses what is left of it
    const head = 'x'.repeat(UI_DEBUG_MESSAGE_SCAN - 25)
    expect(messageOf(`${head} https://h.example/p?token=abcdef`)).toBe(
      `${head} https://h.example/p`,
    )
    // A protocol-relative URL loses them too
    expect(messageOf("load '//cdn.example/a.js?token=abc#x' failed")).toBe(
      "load '//cdn.example/a.js' failed",
    )
  })

  it('keeps no query of a source or a blocked URL', () => {
    expect(sourceOf('https://h.example/assets/a.js?token=x#f')).toBe(
      'https://h.example/assets/a.js',
    )
    expect(sourceOf('')).toBe('')
    expect(blockedOf('https://cdn.example/x.js?k=1')).toBe(
      'https://cdn.example',
    )
    expect(blockedOf('inline')).toBe('inline')
  })

  it('names the kind of a focused field, never its text', () => {
    const input = document.createElement('input')
    input.type = 'search'
    input.value = 'secret'
    expect(fieldKind(input)).toBe('input:search')
    expect(fieldKind(document.createElement('textarea'))).toBe('textarea')
    const term = document.createElement('textarea')
    term.className = 'xterm-helper-textarea'
    expect(fieldKind(term)).toBe('terminal')
    const editable = document.createElement('div')
    Object.defineProperty(editable, 'isContentEditable', { value: true })
    expect(fieldKind(editable)).toBe('editable')
    expect(fieldKind(document.createElement('button'))).toBe('')
    expect(fieldKind(window)).toBe('')
    expect(fieldKind(null)).toBe('')
  })
})
