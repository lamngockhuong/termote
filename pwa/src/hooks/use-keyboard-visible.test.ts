import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useKeyboardVisible } from './use-keyboard-visible'

// A phone or tablet: (pointer: coarse) matches
function touchScreen() {
  vi.spyOn(window, 'matchMedia').mockImplementation(
    (query: string) =>
      ({
        matches: query === '(pointer: coarse)',
        media: query,
      }) as MediaQueryList,
  )
}

describe('useKeyboardVisible', () => {
  let visualViewportListeners: Record<string, Array<() => void>>
  let mockViewport: {
    height: number
    offsetTop: number
    addEventListener: ReturnType<typeof vi.fn>
    removeEventListener: ReturnType<typeof vi.fn>
  }
  const originalInnerHeight = window.innerHeight

  beforeEach(() => {
    visualViewportListeners = { resize: [], scroll: [] }
    mockViewport = {
      height: 800,
      offsetTop: 0,
      addEventListener: vi.fn((event: string, cb: () => void) => {
        visualViewportListeners[event]?.push(cb)
      }),
      removeEventListener: vi.fn((event: string, cb: () => void) => {
        visualViewportListeners[event] = (
          visualViewportListeners[event] ?? []
        ).filter((l) => l !== cb)
      }),
    }
    Object.defineProperty(window, 'visualViewport', {
      configurable: true,
      value: mockViewport,
    })
    Object.defineProperty(window, 'innerHeight', {
      configurable: true,
      value: 800,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
    Object.defineProperty(window, 'innerHeight', {
      configurable: true,
      value: originalInnerHeight,
    })
    Object.defineProperty(window, 'visualViewport', {
      configurable: true,
      value: undefined,
    })
  })

  it('starts with keyboard not visible', () => {
    const { result } = renderHook(() => useKeyboardVisible())
    expect(result.current.isVisible).toBe(false)
    expect(result.current.keyboardHeight).toBe(0)
  })

  it('detects keyboard open when height diff > 150', () => {
    const { result } = renderHook(() => useKeyboardVisible())

    act(() => {
      mockViewport.height = 400
      Object.defineProperty(window, 'innerHeight', {
        configurable: true,
        value: 800,
      })
      for (const cb of visualViewportListeners.resize) cb()
    })

    expect(result.current.isVisible).toBe(true)
    expect(result.current.keyboardHeight).toBe(400)
    expect(result.current.viewportHeight).toBe(400)
  })

  it('takes a window made shorter with a mouse for no keyboard', () => {
    const { result } = renderHook(() => useKeyboardVisible())
    act(() => {
      Object.defineProperty(window, 'innerHeight', {
        configurable: true,
        value: 600,
      })
      mockViewport.height = 600
      for (const cb of visualViewportListeners.resize) cb()
    })
    expect(result.current.isVisible).toBe(false)
    expect(result.current.keyboardHeight).toBe(0)
  })

  it('detects the keyboard where innerHeight shrinks with it (Chrome on iOS)', () => {
    touchScreen()
    const { result } = renderHook(() => useKeyboardVisible())
    const resize = (inner: number, visible: number, top = 0) =>
      act(() => {
        Object.defineProperty(window, 'innerHeight', {
          configurable: true,
          value: inner,
        })
        mockViewport.height = visible
        mockViewport.offsetTop = top
        for (const cb of visualViewportListeners.resize) cb()
      })
    // The keyboard up: both are the visible part
    resize(478, 478, 128)
    expect(result.current.isVisible).toBe(true)
    expect(result.current.keyboardHeight).toBe(322)
    expect(result.current.viewportHeight).toBe(478)
    expect(result.current.viewportOffsetTop).toBe(128)
    // Down again, with the toolbars shown (a little shorter than before):
    // no keyboard
    resize(710, 710)
    expect(result.current.isVisible).toBe(false)
    expect(result.current.keyboardHeight).toBe(0)
  })

  it('measures the page again once its width changes (the phone turned)', () => {
    touchScreen()
    const width = window.innerWidth
    const { result } = renderHook(() => useKeyboardVisible())
    act(() => {
      Object.defineProperty(window, 'innerWidth', {
        configurable: true,
        value: width + 300,
      })
      Object.defineProperty(window, 'innerHeight', {
        configurable: true,
        value: 390,
      })
      mockViewport.height = 390
      for (const cb of visualViewportListeners.resize) cb()
    })
    // Landscape is not a keyboard: shorter than portrait was
    expect(result.current.isVisible).toBe(false)
    Object.defineProperty(window, 'innerWidth', {
      configurable: true,
      value: width,
    })
  })

  it('detects keyboard closed when height diff <= 150', () => {
    const { result } = renderHook(() => useKeyboardVisible())

    act(() => {
      mockViewport.height = 700
      Object.defineProperty(window, 'innerHeight', {
        configurable: true,
        value: 800,
      })
      for (const cb of visualViewportListeners.resize) cb()
    })

    expect(result.current.isVisible).toBe(false)
    expect(result.current.keyboardHeight).toBe(0)
  })

  it('responds to scroll event', () => {
    const { result } = renderHook(() => useKeyboardVisible())

    act(() => {
      mockViewport.height = 400
      for (const cb of visualViewportListeners.scroll) cb()
    })

    expect(result.current.isVisible).toBe(true)
    expect(result.current.keyboardHeight).toBe(400)
  })

  it('reports how far iOS panned the visible part while the keyboard is up', () => {
    const { result } = renderHook(() => useKeyboardVisible())
    expect(result.current.viewportOffsetTop).toBe(0)

    act(() => {
      mockViewport.height = 400
      mockViewport.offsetTop = 120
      for (const cb of visualViewportListeners.scroll) cb()
    })
    expect(result.current.viewportOffsetTop).toBe(120)

    // Keyboard closed: a pinch zoom's pan is not followed
    act(() => {
      mockViewport.height = 800
      mockViewport.offsetTop = 40
      for (const cb of visualViewportListeners.resize) cb()
    })
    expect(result.current.viewportOffsetTop).toBe(0)
  })

  it('removes event listeners on unmount', () => {
    const { unmount } = renderHook(() => useKeyboardVisible())
    unmount()
    expect(mockViewport.removeEventListener).toHaveBeenCalledWith(
      'resize',
      expect.any(Function),
    )
    expect(mockViewport.removeEventListener).toHaveBeenCalledWith(
      'scroll',
      expect.any(Function),
    )
  })

  it('does nothing when visualViewport is undefined', () => {
    Object.defineProperty(window, 'visualViewport', {
      configurable: true,
      value: undefined,
    })
    const { result } = renderHook(() => useKeyboardVisible())
    expect(result.current.isVisible).toBe(false)
    expect(result.current.keyboardHeight).toBe(0)
  })
})
