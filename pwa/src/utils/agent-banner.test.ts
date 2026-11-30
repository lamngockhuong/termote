import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  type AgentBannerNotice,
  BANNER_DEDUPE_MS,
  onAgentBanner,
  showAgentBanner,
} from './agent-banner'

const notice: AgentBannerNotice = {
  kind: 'blocked',
  pane: 'p2',
  title: 'Agent needs you',
  detail: 'claude · main / build',
  agent: 'claude',
  link: '#/s/g/t/p2',
}

describe('showAgentBanner', () => {
  let off = () => {}
  afterEach(() => {
    off()
    vi.useRealTimers()
  })

  it('is false while nothing listens', () => {
    expect(showAgentBanner(notice)).toBe(false)
  })

  it('tells the listener, and passes on its answer', () => {
    const listener = vi.fn(() => false)
    off = onAgentBanner(listener)
    expect(showAgentBanner(notice)).toBe(false)
    expect(listener).toHaveBeenCalledWith(notice)
    // Not shown: the same alert right after is tried again
    listener.mockReturnValue(true)
    expect(showAgentBanner(notice)).toBe(true)
    expect(listener).toHaveBeenCalledTimes(2)
  })

  it('shows the same pane and kind once within the dedupe window', () => {
    vi.useFakeTimers()
    // A pane no other case showed
    const notice2 = { ...notice, pane: 'p7' }
    const listener = vi.fn(() => true)
    off = onAgentBanner(listener)
    expect(showAgentBanner(notice2)).toBe(true)
    vi.advanceTimersByTime(BANNER_DEDUPE_MS - 1)
    // Told twice (the page and a push): shown already
    expect(showAgentBanner(notice2)).toBe(true)
    expect(listener).toHaveBeenCalledTimes(1)
    // Another kind, pane or machine is another alert
    showAgentBanner({ ...notice2, kind: 'done' })
    showAgentBanner({ ...notice2, pane: 'p3' })
    showAgentBanner({ ...notice2, machine: '0123456789abcdef' })
    expect(listener).toHaveBeenCalledTimes(4)
    vi.advanceTimersByTime(1)
    showAgentBanner(notice2)
    expect(listener).toHaveBeenCalledTimes(5)
  })

  it('stops listening only for its own listener', () => {
    const first = vi.fn(() => true)
    const stopFirst = onAgentBanner(first)
    const second = vi.fn(() => true)
    off = onAgentBanner(second)
    // An older banner going away leaves the newer one listening
    stopFirst()
    expect(showAgentBanner({ ...notice, pane: 'p9' })).toBe(true)
    expect(second).toHaveBeenCalled()
    expect(first).not.toHaveBeenCalled()
    off()
    expect(showAgentBanner({ ...notice, pane: 'p8' })).toBe(false)
  })
})
