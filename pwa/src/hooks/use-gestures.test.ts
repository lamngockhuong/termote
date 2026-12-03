import { renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

type HammerHandler = (ev?: Partial<HammerInput>) => void

const { mockHammerInstance, mockSwipe, mockPinch, mockPress, mockPan } =
  vi.hoisted(() => {
    const mockSwipe = { set: vi.fn() }
    const mockPan = { set: vi.fn() }
    const mockPinch = { set: vi.fn(), recognizeWith: vi.fn() }
    const mockPress = { set: vi.fn() }
    const mockHammerInstance = {
      get: vi.fn((name: string) => {
        if (name === 'swipe') return mockSwipe
        if (name === 'pinch') return mockPinch
        if (name === 'press') return mockPress
        if (name === 'pan') return mockPan
        return { set: vi.fn() }
      }),
      on: vi.fn(),
      destroy: vi.fn(),
    }
    return { mockHammerInstance, mockSwipe, mockPinch, mockPress, mockPan }
  })

const mockHammerTargets = vi.hoisted(() => [] as HTMLElement[])

vi.mock('hammerjs', () => {
  function MockHammer(el: HTMLElement) {
    mockHammerTargets.push(el)
    return mockHammerInstance
  }
  MockHammer.DIRECTION_ALL = 31
  return {
    default: MockHammer,
    DIRECTION_ALL: 31,
  }
})

import { useGestures } from './use-gestures'

describe('useGestures', () => {
  let element: HTMLDivElement

  beforeEach(() => {
    vi.clearAllMocks()
    mockHammerTargets.length = 0
    // Restore get implementation after clearAllMocks
    mockHammerInstance.get.mockImplementation((name: string) => {
      if (name === 'swipe') return mockSwipe
      if (name === 'pinch') return mockPinch
      if (name === 'press') return mockPress
      if (name === 'pan') return mockPan
      return { set: vi.fn() }
    })
    element = document.createElement('div')
  })

  function getHandler(eventName: string): HammerHandler {
    const call = mockHammerInstance.on.mock.calls.find(
      ([name]) => name === eventName,
    )
    return call?.[1] as HammerHandler
  }

  it('creates Hammer instance and registers event handlers', () => {
    renderHook(() => useGestures(element, {}))
    expect(mockHammerInstance.on).toHaveBeenCalledWith(
      'tap',
      expect.any(Function),
    )
    expect(mockHammerInstance.on).toHaveBeenCalledWith(
      'swipeleft',
      expect.any(Function),
    )
  })

  it('configures swipe direction to DIRECTION_ALL', () => {
    renderHook(() => useGestures(element, {}))
    expect(mockSwipe.set).toHaveBeenCalledWith({ direction: 31 })
  })

  it('configures pinch to be enabled', () => {
    renderHook(() => useGestures(element, {}))
    expect(mockPinch.set).toHaveBeenCalledWith({ enable: true })
  })

  it('configures press time to 500ms', () => {
    renderHook(() => useGestures(element, {}))
    expect(mockPress.set).toHaveBeenCalledWith({ time: 500 })
  })

  it('calls onTap when tap fires', () => {
    const onTap = vi.fn()
    renderHook(() => useGestures(element, { onTap }))
    getHandler('tap')()
    expect(onTap).toHaveBeenCalledTimes(1)
  })

  it('calls onSwipeLeft when swipeleft fires', () => {
    const onSwipeLeft = vi.fn()
    renderHook(() => useGestures(element, { onSwipeLeft }))
    getHandler('swipeleft')()
    expect(onSwipeLeft).toHaveBeenCalledTimes(1)
  })

  it('calls onSwipeRight when swiperight fires', () => {
    const onSwipeRight = vi.fn()
    renderHook(() => useGestures(element, { onSwipeRight }))
    getHandler('swiperight')()
    expect(onSwipeRight).toHaveBeenCalledTimes(1)
  })

  it('calls onSwipeUp when swipeup fires', () => {
    const onSwipeUp = vi.fn()
    renderHook(() => useGestures(element, { onSwipeUp }))
    getHandler('swipeup')()
    expect(onSwipeUp).toHaveBeenCalledTimes(1)
  })

  it('calls onSwipeDown when swipedown fires', () => {
    const onSwipeDown = vi.fn()
    renderHook(() => useGestures(element, { onSwipeDown }))
    getHandler('swipedown')()
    expect(onSwipeDown).toHaveBeenCalledTimes(1)
  })

  it('calls onLongPress when press fires', () => {
    const onLongPress = vi.fn()
    renderHook(() => useGestures(element, { onLongPress }))
    getHandler('press')()
    expect(onLongPress).toHaveBeenCalledTimes(1)
  })

  it('calls onPinchIn when pinchin fires', () => {
    const onPinchIn = vi.fn()
    renderHook(() => useGestures(element, { onPinchIn }))
    getHandler('pinchin')()
    expect(onPinchIn).toHaveBeenCalledTimes(1)
  })

  it('calls onPinchOut when pinchout fires', () => {
    const onPinchOut = vi.fn()
    renderHook(() => useGestures(element, { onPinchOut }))
    getHandler('pinchout')()
    expect(onPinchOut).toHaveBeenCalledTimes(1)
  })

  it('does not throw when handlers are not provided', () => {
    renderHook(() => useGestures(element, {}))
    expect(() => getHandler('tap')()).not.toThrow()
    expect(() => getHandler('swipeleft')()).not.toThrow()
    expect(() => getHandler('swiperight')()).not.toThrow()
    expect(() => getHandler('swipeup')()).not.toThrow()
    expect(() => getHandler('swipedown')()).not.toThrow()
    expect(() => getHandler('press')()).not.toThrow()
    expect(() => getHandler('pinchin')()).not.toThrow()
    expect(() => getHandler('pinchout')()).not.toThrow()
  })

  it('uses latest handlers via ref — rerender does not re-register events', () => {
    const onTap1 = vi.fn()
    const onTap2 = vi.fn()
    const { rerender } = renderHook(({ h }) => useGestures(element, h), {
      initialProps: { h: { onTap: onTap1 } },
    })
    rerender({ h: { onTap: onTap2 } })
    // handlers registered once (the element didn't change), latest ref is used
    getHandler('tap')()
    expect(onTap2).toHaveBeenCalledTimes(1)
    expect(onTap1).not.toHaveBeenCalled()
  })

  describe('pan', () => {
    // Animation frames run by hand, 16ms apart.
    let frames: FrameRequestCallback[]
    let now: number
    beforeEach(() => {
      frames = []
      now = 0
      vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
        frames.push(cb)
        return frames.length
      })
      vi.stubGlobal('cancelAnimationFrame', (id: number) => {
        frames[id - 1] = () => {}
      })
      vi.spyOn(performance, 'now').mockImplementation(() => now)
    })
    const runFrame = () => {
      now += 16
      const cb = frames.shift()
      cb?.(now)
      return !!cb
    }
    const move = (deltaX: number, deltaY: number, extra = {}) => ({
      deltaX,
      deltaY,
      velocityX: 0,
      velocityY: 0,
      ...extra,
    })

    it('drags in any direction, and still pinches with a drag started', () => {
      renderHook(() => useGestures(element, {}))
      expect(mockPan.set).toHaveBeenCalledWith({ direction: 31 })
      expect(mockPinch.recognizeWith).toHaveBeenCalledWith(mockPan)
    })

    it('reports each step of a drag along its axis, from where it started', () => {
      const onPan = vi.fn()
      renderHook(() => useGestures(element, { onPan }))
      // Recognised after 12px down: that part is not a step
      getHandler('panstart')(move(2, 12))
      getHandler('panmove')(move(3, 20))
      getHandler('panmove')(move(9, 20)) // sideways only: nothing reported
      getHandler('panend')(move(9, 25))
      expect(onPan.mock.calls).toEqual([
        [0, 8],
        [0, 5],
      ])
      // A slow release does not glide
      expect(frames).toHaveLength(0)
      // A sideways drag never moves vertically
      getHandler('panstart')(move(-12, 3))
      getHandler('panmove')(move(-30, 10))
      expect(onPan).toHaveBeenLastCalledWith(-18, 0)
    })

    it('glides after a flick, slowing down until it stops', () => {
      const onPan = vi.fn()
      renderHook(() => useGestures(element, { onPan }))
      getHandler('panstart')(move(0, 10))
      getHandler('panend')(move(2, 40, { velocityX: 0.5, velocityY: 1 }))
      onPan.mockClear()
      runFrame()
      const first = onPan.mock.calls[0]
      expect(first[0]).toBe(0)
      expect(first[1]).toBeCloseTo(16 * 0.95)
      runFrame()
      expect(onPan.mock.calls[1][1]).toBeLessThan(first[1])
      let n = 2
      while (runFrame()) n++
      expect(n).toBeLessThan(200)
      expect(onPan).toHaveBeenCalledTimes(n - 1)
    })

    it('a new touch stops the glide', () => {
      const onPan = vi.fn()
      const { unmount } = renderHook(() => useGestures(element, { onPan }))
      getHandler('panstart')(move(-10, 0))
      getHandler('panend')(move(-40, 0, { velocityX: -1 }))
      runFrame()
      expect(onPan.mock.calls[1][0]).toBeLessThan(0)
      expect(onPan.mock.calls[1][1]).toBe(0)
      onPan.mockClear()
      getHandler('hammer.input')({ isFirst: false })
      getHandler('hammer.input')({ isFirst: true })
      while (runFrame()) {}
      expect(onPan).not.toHaveBeenCalled()
      // Unmounting while gliding is safe
      getHandler('panend')(move(-40, 0, { velocityX: 1 }))
      unmount()
      while (runFrame()) {}
      expect(onPan).not.toHaveBeenCalled()
    })
  })

  it('destroys Hammer on unmount', () => {
    const { unmount } = renderHook(() => useGestures(element, {}))
    unmount()
    expect(mockHammerInstance.destroy).toHaveBeenCalledTimes(1)
  })

  it('does nothing without an element', () => {
    const { unmount } = renderHook(() => useGestures(null, {}))
    unmount()
    expect(mockHammerInstance.destroy).not.toHaveBeenCalled()
  })

  it('moves to an element that replaces the first one', () => {
    const { rerender } = renderHook(({ el }) => useGestures(el, {}), {
      initialProps: { el: element as HTMLElement | null },
    })
    expect(mockHammerTargets).toEqual([element])
    // The overlay leaves the page (a wide screen), then a new one comes back
    rerender({ el: null })
    expect(mockHammerInstance.destroy).toHaveBeenCalledTimes(1)
    const next = document.createElement('div')
    rerender({ el: next })
    expect(mockHammerTargets).toEqual([element, next])
  })
})
