import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import {
  addOutgoing,
  leftQueue,
  matchOutgoing,
  OUTGOING_EXPIRE_MS,
  type Outgoing,
  removeOutgoing,
  resetOutgoing,
  seeOutgoing,
  settleOutgoing,
  useOutgoing,
} from './chat-outgoing'
import { remapPanes } from './pane-remap'

const user = (id: string, text = id): TranscriptEntry =>
  ({ id, role: 'user', parts: [{ kind: 'text', text }] }) as TranscriptEntry
const agent = (id: string): TranscriptEntry =>
  ({
    id,
    role: 'assistant',
    parts: [{ kind: 'text', text: 'ok' }],
  }) as TranscriptEntry
const toolResult = (id: string): TranscriptEntry =>
  ({ id, role: 'user', parts: [{ kind: 'tool' }] }) as TranscriptEntry
const out = (key: number, after: string): Outgoing => ({
  key,
  text: `m${key}`,
  after,
  state: 'sent',
  images: [],
})

afterEach(() => {
  resetOutgoing()
  vi.useRealTimers()
})

describe('matchOutgoing', () => {
  it('waits until a user message comes after the one last when sent', () => {
    const list = [out(1, 'u1')]
    expect(matchOutgoing(list, [user('u1'), agent('a1')]).waiting).toEqual(list)
    const m = matchOutgoing(list, [user('u1'), agent('a1'), user('u2')])
    expect(m.waiting).toEqual([])
    expect(m.arrived).toEqual(list)
    expect(m.shownAs).toEqual(['u2'])
  })

  it('takes each user message for one message only, in the order sent', () => {
    const list = [out(1, 'u1'), out(2, 'u1')]
    const m = matchOutgoing(list, [user('u1'), user('u2')])
    expect(m.arrived.map((o) => o.key)).toEqual([1])
    expect(m.waiting.map((o) => o.key)).toEqual([2])
    expect(m.shownAs).toEqual(['u2'])
  })

  it('counts from the start without a message before, never a tool result', () => {
    const list = [out(1, '')]
    expect(matchOutgoing(list, [toolResult('t1')]).waiting).toEqual(list)
    expect(matchOutgoing(list, [user('u1')]).shownAs).toEqual(['u1'])
  })
})

describe('the store', () => {
  it('holds a pane messages until removed', () => {
    const { result } = renderHook(() => useOutgoing('%1'))
    let key = 0
    act(() => {
      key = addOutgoing('%1', 'hi', 'u1')
    })
    expect(result.current).toEqual([
      { key, text: 'hi', after: 'u1', state: 'sending', images: [] },
    ])
    act(() => settleOutgoing(key, 'queued'))
    expect(result.current[0].state).toBe('queued')
    act(() => removeOutgoing(key))
    expect(result.current).toEqual([])
  })

  it('changes only the pane that holds it', () => {
    let key = 0
    act(() => {
      addOutgoing('1', 'one', '')
      key = addOutgoing('2', 'two', '')
    })
    act(() => removeOutgoing(key))
    expect(renderHook(() => useOutgoing('1')).result.current).toHaveLength(1)
    expect(renderHook(() => useOutgoing('2')).result.current).toEqual([])
  })

  it('follows its pane to the id it has now', () => {
    act(() => {
      addOutgoing('1', 'hi', '')
    })
    remapPanes({ moved: new Map([['1', '2']]), stale: new Set(['1', '2']) })
    expect(renderHook(() => useOutgoing('1')).result.current).toEqual([])
    expect(renderHook(() => useOutgoing('2')).result.current).toHaveLength(1)
  })

  it('drops a sent message the transcript never shows', () => {
    vi.useFakeTimers()
    const { result } = renderHook(() => useOutgoing('%1'))
    act(() => {
      settleOutgoing(addOutgoing('%1', 'hi', ''), 'sent')
    })
    expect(result.current).toHaveLength(1)
    act(() => vi.advanceTimersByTime(OUTGOING_EXPIRE_MS))
    expect(result.current).toEqual([])
  })

  it('keeps a message seen in the queue until it leaves it', () => {
    vi.useFakeTimers()
    const { result } = renderHook(() => useOutgoing('%1'))
    let key = 0
    act(() => {
      key = addOutgoing('%1', 'hi', '')
      settleOutgoing(key, 'queued')
      seeOutgoing(key)
    })
    const seen = result.current
    expect(seen).toEqual([expect.objectContaining({ key, seen: true })])
    // Seen again: nothing changes
    act(() => seeOutgoing(key))
    expect(result.current).toBe(seen)
    act(() => vi.advanceTimersByTime(OUTGOING_EXPIRE_MS * 2))
    expect(result.current).toHaveLength(1)
    // Left the queue: dropped after a while, the time counted once
    act(() => leftQueue(key))
    act(() => vi.advanceTimersByTime(OUTGOING_EXPIRE_MS / 2))
    act(() => leftQueue(key))
    act(() => vi.advanceTimersByTime(OUTGOING_EXPIRE_MS / 2))
    expect(result.current).toEqual([])
  })
})
