import { renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useHiddenScroll } from './use-hidden-scroll'

const visibility = vi.spyOn(document, 'visibilityState', 'get')
const show = (state: DocumentVisibilityState) => {
  visibility.mockReturnValue(state)
  document.dispatchEvent(new Event('visibilitychange'))
}

describe('useHiddenScroll', () => {
  afterEach(() => visibility.mockReturnValue('visible'))

  it('scrolls a shown page now', () => {
    visibility.mockReturnValue('visible')
    const el = document.createElement('div')
    const { result } = renderHook(() => useHiddenScroll({ current: el }))
    result.current(el, 40)
    expect(el.scrollTop).toBe(40)
  })

  it('keeps the last position asked while hidden, and scrolls there when shown', () => {
    const el = document.createElement('div')
    const shown = vi.fn()
    const { result } = renderHook(() => useHiddenScroll({ current: el }, shown))
    visibility.mockReturnValue('hidden')
    result.current(el, 40)
    result.current(el, 70)
    expect(el.scrollTop).toBe(0)
    show('hidden')
    expect(el.scrollTop).toBe(0)
    show('visible')
    expect(el.scrollTop).toBe(70)
    expect(shown).toHaveBeenCalledWith(el)
    // Kept once only
    el.scrollTop = 5
    show('visible')
    expect(el.scrollTop).toBe(5)
    expect(shown).toHaveBeenCalledTimes(1)
  })

  it('drops a kept position a later scroll while shown replaced', () => {
    const el = document.createElement('div')
    const { result } = renderHook(() => useHiddenScroll({ current: el }))
    visibility.mockReturnValue('hidden')
    result.current(el, 40)
    visibility.mockReturnValue('visible')
    result.current(el, 10)
    show('visible')
    expect(el.scrollTop).toBe(10)
  })

  it('does nothing once the element is gone, or after unmount', () => {
    const ref: { current: HTMLElement | null } = {
      current: document.createElement('div'),
    }
    const shown = vi.fn()
    const { result, unmount } = renderHook(() => useHiddenScroll(ref, shown))
    visibility.mockReturnValue('hidden')
    result.current(ref.current as HTMLElement, 40)
    ref.current = null
    show('visible')
    expect(shown).not.toHaveBeenCalled()
    const el = document.createElement('div')
    ref.current = el
    visibility.mockReturnValue('hidden')
    result.current(el, 40)
    unmount()
    show('visible')
    expect(el.scrollTop).toBe(0)
  })
})
