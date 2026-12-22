import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  subscribeUiDebug,
  takeUiDebugParam,
  turnUiDebugOff,
  turnUiDebugOn,
  UI_DEBUG_DURATION_MS,
  UI_DEBUG_KEY,
  UI_DEBUG_PAGE_ID,
  uiDebugUntil,
} from './ui-debug'

describe('ui-debug', () => {
  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
    window.history.replaceState(null, '', '/')
  })

  it('stays on for two hours from the last turn-on', () => {
    expect(uiDebugUntil(1000)).toBe(0)
    const until = turnUiDebugOn(1000)
    expect(until).toBe(1000 + UI_DEBUG_DURATION_MS)
    expect(localStorage.getItem(UI_DEBUG_KEY)).toBe(String(until))
    expect(uiDebugUntil(until - 1)).toBe(until)
    expect(uiDebugUntil(until)).toBe(0)
    // A clock set back: more than two hours left reads as off
    expect(uiDebugUntil(0)).toBe(0)
    turnUiDebugOff()
    expect(localStorage.getItem(UI_DEBUG_KEY)).toBeNull()
  })

  it('reads a broken value as off', () => {
    localStorage.setItem(UI_DEBUG_KEY, 'x')
    expect(uiDebugUntil()).toBe(0)
  })

  it('stays on for this page when storage throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => {
      throw new Error('denied')
    })
    expect(uiDebugUntil()).toBe(0)
    const until = turnUiDebugOn(1000)
    expect(uiDebugUntil(1000)).toBe(until)
    turnUiDebugOff()
    expect(uiDebugUntil(1000)).toBe(0)
  })

  it('reads the page value once a write is refused, storage again once one succeeds', () => {
    localStorage.setItem(UI_DEBUG_KEY, String(1000 + 60_000))
    const setItem = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new Error('quota')
      })
    // The extension is not stored: the older stored end must not win
    const until = turnUiDebugOn(1000)
    expect(uiDebugUntil(1000)).toBe(until)
    setItem.mockRestore()
    const later = turnUiDebugOn(2000)
    expect(localStorage.getItem(UI_DEBUG_KEY)).toBe(String(later))
    // and reads it from storage again (another tab's change)
    localStorage.setItem(UI_DEBUG_KEY, String(later - 1))
    expect(uiDebugUntil(2000)).toBe(later - 1)
  })

  it('tells listeners of changes here and in other tabs', () => {
    const listener = vi.fn()
    const stop = subscribeUiDebug(listener)
    turnUiDebugOn()
    expect(listener).toHaveBeenCalledTimes(1)
    window.dispatchEvent(new StorageEvent('storage', { key: UI_DEBUG_KEY }))
    window.dispatchEvent(new StorageEvent('storage', { key: null }))
    window.dispatchEvent(new StorageEvent('storage', { key: 'other' }))
    expect(listener).toHaveBeenCalledTimes(3)
    stop()
    turnUiDebugOff()
    window.dispatchEvent(new StorageEvent('storage', { key: UI_DEBUG_KEY }))
    expect(listener).toHaveBeenCalledTimes(3)
  })

  it('takes ?debug-ui out of the address', () => {
    expect(takeUiDebugParam()).toBe(false)
    window.history.replaceState(null, '', '/?machine=x&debug-ui#a')
    expect(takeUiDebugParam()).toBe(true)
    expect(window.location.search).toBe('?machine=x')
    expect(window.location.hash).toBe('#a')
  })

  it('has a page id of 16 hex digits', () => {
    expect(UI_DEBUG_PAGE_ID).toMatch(/^[0-9a-f]{16}$/)
  })
})
