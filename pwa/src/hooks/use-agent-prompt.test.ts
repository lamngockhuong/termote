import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { draftFor } from '../components/prompt-draft'
import type { AgentStatus } from '../types/session'
import { remapPanes } from '../utils/pane-remap'
import {
  FAST_POLL,
  GONE_AFTER,
  promptPollInterval,
  resetAgentPromptStores,
  SLOW_POLL,
  useAgentActivity,
  useAgentPrompt,
} from './use-agent-prompt'
import type { AgentPrompt } from './use-mux-api'

const mockFetchPrompt = vi.fn()
const mockActivity = vi.fn()
const mockSuggestion = vi.fn()
const mockSuggestionCut = vi.fn()
const mockQueued = vi.fn()
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  fetchAgentPrompt: async (...a: unknown[]) => ({
    prompt: await mockFetchPrompt(...a),
    activity: mockActivity() ?? null,
    suggestion: mockSuggestion() ?? '',
    suggestionCut: mockSuggestionCut() ?? false,
    queued: mockQueued() ?? [],
  }),
}))

const dialog: AgentPrompt = {
  promptId: 'id1',
  kind: 'permission',
  title: 'Bash command',
  options: [{ index: 1, label: 'Yes' }],
}

let visibility: DocumentVisibilityState = 'visible'

beforeEach(() => {
  vi.useFakeTimers()
  resetAgentPromptStores()
  mockFetchPrompt.mockReset()
  mockFetchPrompt.mockResolvedValue(null)
  mockActivity.mockReset()
  mockSuggestion.mockReset()
  mockSuggestionCut.mockReset()
  visibility = 'visible'
  Object.defineProperty(document, 'visibilityState', {
    configurable: true,
    get: () => visibility,
  })
})

afterEach(() => {
  vi.useRealTimers()
})

const tick = async (ms = 0) => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
}

describe('promptPollInterval', () => {
  it('is fast while the agent works or waits, slow otherwise', () => {
    expect(promptPollInterval('blocked')).toBe(FAST_POLL)
    expect(promptPollInterval('working')).toBe(FAST_POLL)
    expect(promptPollInterval('idle')).toBe(SLOW_POLL)
    expect(promptPollInterval('done')).toBe(SLOW_POLL)
    expect(promptPollInterval(undefined)).toBe(SLOW_POLL)
  })
})

describe('useAgentPrompt', () => {
  it('asks for the reply being written once its setting is on', async () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWritingPreview: true }),
    )
    try {
      mockFetchPrompt.mockResolvedValue(dialog)
      renderHook(() => useAgentPrompt('pw', 'working'))
      await tick()
      expect(mockFetchPrompt).toHaveBeenCalledWith('pw', true)
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  it('reads the dialog and polls at the pace of the status', async () => {
    mockFetchPrompt.mockResolvedValue(dialog)
    const { result, rerender } = renderHook(
      ({ status }: { status?: AgentStatus }) => useAgentPrompt('p1', status),
      { initialProps: { status: 'idle' as AgentStatus | undefined } },
    )
    expect(result.current.loaded).toBe(false)
    await tick()
    expect(result.current).toMatchObject({ loaded: true, prompt: dialog })
    // The reply being written is not asked for: its setting is off by default
    expect(mockFetchPrompt).toHaveBeenCalledWith('p1', false)
    await tick(FAST_POLL)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(1)
    await tick(SLOW_POLL - FAST_POLL)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(2)
    // Working: the pending slow poll is brought forward
    rerender({ status: 'working' })
    await tick(FAST_POLL)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(3)
    await tick(FAST_POLL)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(4)
    // Back to idle: no change until the next poll uses the slow pace
    rerender({ status: 'idle' })
    await tick(FAST_POLL)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(5)
    await tick(FAST_POLL)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(5)
  })

  it('says the dialog is gone after two reads without one, apart', async () => {
    mockFetchPrompt.mockResolvedValue(dialog)
    const { result } = renderHook(() => useAgentPrompt('p1', 'blocked'))
    await tick()
    mockFetchPrompt.mockResolvedValue(null)
    await tick(FAST_POLL)
    expect(result.current).toMatchObject({ prompt: null, gone: false })
    // Read again too soon (an answer returning): maybe the same drawing
    await tick(GONE_AFTER - 1)
    act(() => result.current.refresh())
    await tick()
    expect(result.current.gone).toBe(false)
    await tick(FAST_POLL)
    expect(result.current.gone).toBe(true)
    // A dialog again, also one shown from a refusal: not gone
    act(() => result.current.show(dialog))
    expect(result.current).toMatchObject({ prompt: dialog, gone: false })
    await tick(FAST_POLL)
    expect(result.current).toMatchObject({ prompt: null, gone: false })
    // A failed read says nothing of the dialog, and the count starts again
    mockFetchPrompt.mockRejectedValueOnce(new Error('network'))
    await tick(FAST_POLL)
    expect(result.current).toMatchObject({ prompt: null, gone: false })
    await tick(FAST_POLL)
    expect(result.current.gone).toBe(false)
    await tick(FAST_POLL)
    expect(result.current.gone).toBe(true)
  })

  it('the same dialog again does not re-render', async () => {
    mockFetchPrompt.mockResolvedValue(dialog)
    let renders = 0
    renderHook(() => {
      renders++
      return useAgentPrompt('p1', 'blocked')
    })
    await tick()
    const after = renders
    mockFetchPrompt.mockResolvedValue({ ...dialog })
    await tick(FAST_POLL)
    await tick(FAST_POLL)
    expect(renders).toBe(after)
  })

  it('reads the working line apart: a new count renders its readers only', async () => {
    mockActivity.mockReturnValue({ label: 'Working', elapsed: 1 })
    let promptRenders = 0
    let liveRenders = 0
    const prompt = renderHook(() => {
      promptRenders++
      return useAgentPrompt('p1', 'working')
    })
    const live = renderHook(() => {
      liveRenders++
      return useAgentActivity('p1', 'working')
    })
    await tick()
    // One read serves both
    expect(mockFetchPrompt).toHaveBeenCalledTimes(1)
    expect(live.result.current).toEqual({
      activity: { label: 'Working', elapsed: 1 },
      dialog: false,
      queued: [],
    })
    const [p0, l0] = [promptRenders, liveRenders]
    mockActivity.mockReturnValue({ label: 'Working', elapsed: 1 })
    await tick(FAST_POLL)
    expect(liveRenders).toBe(l0)
    mockActivity.mockReturnValue({ label: 'Working', elapsed: 2 })
    await tick(FAST_POLL)
    expect(live.result.current.activity).toEqual({
      label: 'Working',
      elapsed: 2,
    })
    expect(promptRenders).toBe(p0)
    // The queue comes with the working line, to its readers only
    mockQueued.mockReturnValue(['next'])
    await tick(FAST_POLL)
    expect(live.result.current.queued).toEqual(['next'])
    expect(promptRenders).toBe(p0)
    // A dialog, read or shown from a refusal, says the agent waits
    act(() => prompt.result.current.show(dialog))
    expect(live.result.current.dialog).toBe(true)
    expect(live.result.current.queued).toEqual(['next'])
    mockFetchPrompt.mockRejectedValue(new Error('x'))
    await tick(FAST_POLL)
    expect(live.result.current).toEqual({
      activity: null,
      dialog: false,
      queued: [],
    })
    // The last reader of either part leaving forgets both
    prompt.unmount()
    live.unmount()
    mockFetchPrompt.mockResolvedValue(null)
    mockActivity.mockReturnValue(undefined)
    const again = renderHook(() => useAgentActivity('p1', 'working'))
    expect(again.result.current).toEqual({
      activity: null,
      dialog: false,
      queued: [],
    })
  })

  it('a pane without a screen reader reads no working line', () => {
    const { result } = renderHook(() => useAgentActivity(undefined, 'working'))
    expect(result.current).toEqual({
      activity: null,
      dialog: false,
      queued: [],
    })
    expect(mockFetchPrompt).not.toHaveBeenCalled()
  })

  it('a failed read shows no card', async () => {
    mockFetchPrompt
      .mockResolvedValueOnce(dialog)
      .mockRejectedValue(new Error('x'))
    const { result } = renderHook(() => useAgentPrompt('p1', 'blocked'))
    await tick()
    expect(result.current.prompt).toEqual(dialog)
    await tick(FAST_POLL)
    expect(result.current.prompt).toBeNull()
  })

  it("a read without a dialog forgets the last card's draft; a failed one keeps it", async () => {
    mockFetchPrompt
      .mockResolvedValueOnce(dialog)
      .mockRejectedValueOnce(new Error('x'))
      .mockResolvedValue(null)
    const draft = draftFor('p1', 'sig')
    draft.set('text', 'typed')
    renderHook(() => useAgentPrompt('p1', 'blocked'))
    await tick()
    await tick(FAST_POLL)
    // The failed read says nothing of the dialog
    expect(draftFor('p1', 'sig').get('text')).toBe('typed')
    await tick(FAST_POLL)
    expect(draftFor('p1', 'sig').has('text')).toBe(false)
  })

  it('every reader shares one poll; hidden pages and the last reader stop it', async () => {
    const a = renderHook(() => useAgentPrompt('p1', 'blocked'))
    const b = renderHook(() => useAgentPrompt('p1', 'blocked'))
    await tick()
    expect(mockFetchPrompt).toHaveBeenCalledTimes(1)
    visibility = 'hidden'
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await tick(FAST_POLL * 5)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(1)
    visibility = 'visible'
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await tick()
    expect(mockFetchPrompt).toHaveBeenCalledTimes(2)
    a.unmount()
    b.unmount()
    await tick(SLOW_POLL * 2)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(2)
  })

  it('refresh polls now, or right after a poll in flight', async () => {
    let resolve!: (p: AgentPrompt | null) => void
    const { result } = renderHook(() => useAgentPrompt('p1', 'idle'))
    await tick()
    act(() => result.current.refresh())
    await tick()
    expect(mockFetchPrompt).toHaveBeenCalledTimes(2)
    mockFetchPrompt.mockImplementationOnce(
      () =>
        new Promise((r) => {
          resolve = r
        }),
    )
    act(() => result.current.refresh())
    await tick()
    expect(mockFetchPrompt).toHaveBeenCalledTimes(3)
    // Mid-poll: a visibility change waits, a refresh is queued
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
      result.current.refresh()
    })
    await act(async () => resolve(null))
    await tick(0)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(4)
  })

  it('a status change during a poll waits for it', async () => {
    let resolve!: (p: AgentPrompt | null) => void
    const { rerender } = renderHook(
      ({ status }: { status?: AgentStatus }) => useAgentPrompt('p1', status),
      { initialProps: { status: 'idle' as AgentStatus | undefined } },
    )
    await tick()
    mockFetchPrompt.mockImplementationOnce(
      () =>
        new Promise((r) => {
          resolve = r
        }),
    )
    await tick(SLOW_POLL)
    rerender({ status: 'blocked' })
    await act(async () => resolve(null))
    await tick(FAST_POLL)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(3)
  })

  it('show replaces the card until the next poll', async () => {
    const { result } = renderHook(() => useAgentPrompt('p1', 'idle'))
    await tick()
    act(() => result.current.show(dialog))
    expect(result.current.prompt).toEqual(dialog)
  })

  it('no pane: nothing is read', async () => {
    const { result } = renderHook(() => useAgentPrompt(undefined, 'blocked'))
    act(() => {
      result.current.refresh()
      result.current.show(dialog)
    })
    await tick(SLOW_POLL)
    expect(mockFetchPrompt).not.toHaveBeenCalled()
    expect(result.current.prompt).toBeNull()
  })

  it('the last reader leaving forgets the dialog', async () => {
    mockFetchPrompt.mockResolvedValue(dialog)
    const a = renderHook(() => useAgentPrompt('p1', 'blocked'))
    await tick()
    expect(a.result.current.prompt).toEqual(dialog)
    a.unmount()
    mockFetchPrompt.mockResolvedValue(null)
    const b = renderHook(() => useAgentPrompt('p1', 'blocked'))
    expect(b.result.current).toMatchObject({ prompt: null, loaded: false })
  })

  it('a reader that comes back during a poll does not start a second one', async () => {
    let resolve!: (p: AgentPrompt | null) => void
    mockFetchPrompt.mockImplementationOnce(
      () =>
        new Promise((r) => {
          resolve = r
        }),
    )
    const a = renderHook(() => useAgentPrompt('p1', 'idle'))
    await tick()
    a.unmount()
    renderHook(() => useAgentPrompt('p1', 'idle'))
    await tick()
    expect(mockFetchPrompt).toHaveBeenCalledTimes(1)
    await act(async () => resolve(null))
    await tick(0)
    expect(mockFetchPrompt).toHaveBeenCalledTimes(2)
  })
})

describe('useAgentPrompt and shifted ids', () => {
  it('a pane id that names another pane now starts again', async () => {
    mockFetchPrompt.mockResolvedValue(dialog)
    const a = renderHook(() => useAgentPrompt('%1', 'blocked'))
    await tick()
    expect(a.result.current.loaded).toBe(true)
    a.unmount()
    remapPanes({ moved: new Map(), stale: new Set(['%1']) })
    const b = renderHook(() => useAgentPrompt('%1', 'blocked'))
    expect(b.result.current.loaded).toBe(false)
    b.unmount()
  })
})

describe('useAgentPrompt suggestion', () => {
  it('carries the suggestion, dropped while a dialog is open or after a failed read', async () => {
    mockSuggestion.mockReturnValue('Run it')
    const { result } = renderHook(() => useAgentPrompt('%1', 'idle'))
    await tick()
    expect(result.current.suggestion).toBe('Run it')
    // A dialog shown by the client hides it; closing the dialog keeps none
    act(() => result.current.show(dialog))
    expect(result.current.suggestion).toBe('')
    act(() => result.current.show(null))
    expect(result.current.suggestion).toBe('')
    mockFetchPrompt.mockResolvedValueOnce(dialog)
    await tick(SLOW_POLL)
    expect(result.current.suggestion).toBe('')
    await tick(FAST_POLL)
    await tick(SLOW_POLL)
    expect(result.current.suggestion).toBe('Run it')
    mockFetchPrompt.mockRejectedValueOnce(new Error('gone'))
    await tick(SLOW_POLL)
    expect(result.current.suggestion).toBe('')
  })

  it('carries whether the agent cut the suggestion, never under a dialog', async () => {
    mockSuggestion.mockReturnValue('Run i…')
    mockSuggestionCut.mockReturnValue(true)
    const { result } = renderHook(() => useAgentPrompt('%1', 'idle'))
    await tick()
    expect(result.current.suggestion).toBe('Run i…')
    expect(result.current.suggestionCut).toBe(true)
    act(() => result.current.show(dialog))
    expect(result.current.suggestionCut).toBe(false)
    // The pane widened: the whole suggestion, no longer cut
    mockSuggestion.mockReturnValue('Run it')
    mockSuggestionCut.mockReturnValue(false)
    await tick(SLOW_POLL)
    expect(result.current.suggestion).toBe('Run it')
    expect(result.current.suggestionCut).toBe(false)
  })
})
