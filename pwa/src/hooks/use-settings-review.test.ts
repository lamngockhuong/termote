import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { CUSTOM_THEMES_KEY } from '../themes/custom-themes'
import { useSettingsReview } from './use-settings-review'

beforeEach(() => localStorage.clear())
afterEach(() => vi.restoreAllMocks())

it('shows what is left when a part went through and could not be undone', () => {
  const dark = { background: '#181613', foreground: '#d8d0c3' }
  const { result } = renderHook(() => useSettingsReview())
  act(() =>
    result.current.open({
      customThemes: { a: { name: 'A', dark } },
      darkTheme: 'custom:a',
    }),
  )
  expect(result.current.review?.rows).toHaveLength(2)
  const setItem = Storage.prototype.setItem
  const refuse = () => {
    throw new DOMException('', 'QuotaExceededError')
  }
  vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(refuse)
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
    this: Storage,
    key,
    value,
  ) {
    if (key !== CUSTOM_THEMES_KEY) refuse()
    setItem.call(this, key, value)
  })
  act(() => {
    expect(result.current.apply()).toBeUndefined()
  })
  expect(result.current.review?.notice).toBe('partial')
  expect(result.current.review?.rows.map((r) => r.key)).toEqual(['darkTheme'])
})
