import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { useChatColumn } from './use-chat-column'
import { useSettings } from './use-settings'

describe('useChatColumn', () => {
  afterEach(() => localStorage.clear())

  it('gives the column of the saved width, wide by default', () => {
    const { result } = renderHook(() => ({
      column: useChatColumn(),
      settings: useSettings(),
    }))
    expect(result.current.column).toBe('mx-auto w-full max-w-[960px]')
    act(() => result.current.settings.updateSetting('chatWidth', 'narrow'))
    expect(result.current.column).toBe('mx-auto w-full max-w-[640px]')
    act(() => result.current.settings.updateSetting('chatWidth', 'full'))
    expect(result.current.column).toBe('')
  })
})
