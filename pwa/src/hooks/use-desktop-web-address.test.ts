import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import {
  useDesktopWebAddress,
  WEB_ADDRESS_EVENT,
} from './use-desktop-web-address'

const put = (address: unknown) =>
  Object.assign(window, { __termoteDesktopWebAddress: address })
const give = (address: unknown) =>
  act(() => {
    put(address)
    window.dispatchEvent(new Event(WEB_ADDRESS_EVENT))
  })

afterEach(() => {
  Reflect.deleteProperty(window, '__termoteDesktopWebAddress')
})

describe('useDesktopWebAddress', () => {
  it('reads one given before it mounted, then each change', () => {
    put('http://192.0.2.5:7680')
    const { result, unmount } = renderHook(() => useDesktopWebAddress())
    expect(result.current).toBe('http://192.0.2.5:7680')
    give('https://box.example.ts.net')
    expect(result.current).toBe('https://box.example.ts.net')
    give('')
    expect(result.current).toBe('')
    unmount()
  })

  it('keeps the origin only: no user info, path, query or fragment', () => {
    const { result } = renderHook(() => useDesktopWebAddress())
    expect(result.current).toBe('')
    give('https://admin:secret@box.example:8443/login?token=abc#t=1')
    expect(result.current).toBe('https://box.example:8443')
  })

  it.each([
    [42],
    ['not an address'],
    ['wails://localhost'],
    ['javascript:alert(1)'],
  ])('takes %s for none', (address) => {
    const { result } = renderHook(() => useDesktopWebAddress())
    give(address)
    expect(result.current).toBe('')
  })
})
