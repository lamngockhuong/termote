import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import {
  addChatFiles,
  clearChatFiles,
  MAX_CHAT_FILES,
  messageWithFiles,
  removeChatFile,
  resetChatFiles,
  restoreChatFiles,
  useChatFiles,
} from './use-chat-files'

afterEach(() => {
  resetChatFiles()
})

describe('chat files', () => {
  it('keeps each pane its own files, each path once', () => {
    const { result } = renderHook(() => useChatFiles('%1'))
    act(() => {
      addChatFiles('%1', ['/a.pdf', '/b.html', '/a.pdf'])
      addChatFiles('%2', ['/c.txt'])
    })
    expect(result.current.map((f) => f.path)).toEqual(['/a.pdf', '/b.html'])
    act(() => removeChatFile('%1', result.current[0].key))
    expect(result.current.map((f) => f.path)).toEqual(['/b.html'])
    const kept = result.current
    act(() => clearChatFiles('%1'))
    expect(result.current).toEqual([])
    act(() => restoreChatFiles('%1', kept))
    expect(result.current).toEqual(kept)
  })

  it('says how many did not fit', () => {
    const paths = Array.from({ length: MAX_CHAT_FILES + 2 }, (_, i) => `/f${i}`)
    expect(addChatFiles('%1', paths)).toBe(2)
    expect(addChatFiles('%1', ['/f0'])).toBe(0)
  })

  it('puts the paths after the text, quoted with whitespace', () => {
    const files = [
      { key: 1, path: '/mnt/c/Users/a b/x.pdf' },
      { key: 2, path: '/tmp/y.html' },
    ]
    expect(messageWithFiles('read these  ', files)).toBe(
      'read these "/mnt/c/Users/a b/x.pdf" /tmp/y.html',
    )
    expect(messageWithFiles('', files)).toBe(
      '"/mnt/c/Users/a b/x.pdf" /tmp/y.html',
    )
    expect(messageWithFiles('only text', [])).toBe('only text')
  })
})
