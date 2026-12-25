import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// The two polls that read the asks, each on its real timer: the overview's
// (use-agent-overview.ts) and the one of the asks alone (use-jobs.ts).

const api = vi.hoisted(() => ({
  fetchOverview: vi.fn(),
  fetchJobs: vi.fn(),
  fetchAsks: vi.fn(),
}))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  fetchOverview: () => api.fetchOverview(),
  fetchJobs: () => api.fetchJobs(),
  fetchAsks: () => api.fetchAsks(),
}))

import { resetAgentOverview, useAgentOverview } from './use-agent-overview'
import { resetJobs, useJobs, useOpenAsks, useOrchestrators } from './use-jobs'
import { RequestError } from './use-mux-api'

// How long the server takes to answer
const ANSWER = 40

// Answers with v after ANSWER ms
const later = (v: unknown) => () =>
  new Promise((resolve) => setTimeout(() => resolve(v), ANSWER))
const refused = (err: unknown) => () =>
  new Promise((_, reject) => setTimeout(() => reject(err), ANSWER))

// When each read of the asks began
let reads: number[] = []
let hidden = false

const answerAsks = (answer: () => Promise<unknown>) =>
  api.fetchAsks.mockImplementation(() => {
    reads.push(Date.now())
    return answer()
  })
const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const openOverview = (period?: number) =>
  renderHook(() => {
    useAgentOverview(period)
    useJobs()
  })
const readsSince = (from: number) => reads.filter((at) => at >= from)
// The time between each read since from and the one before it, up to now
const gapsSince = (from: number) => {
  const at = [...reads, Date.now()]
  return at.slice(1).flatMap((t, i) => (t > from ? [t - at[i]] : []))
}
const show = (shown: boolean) => {
  hidden = !shown
  document.dispatchEvent(new Event('visibilitychange'))
}

describe('the two polls of the asks', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    resetJobs()
    resetAgentOverview()
    reads = []
    hidden = false
    vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
    api.fetchOverview.mockReset().mockImplementation(later({ panes: [] }))
    api.fetchJobs.mockReset().mockImplementation(
      later({
        jobs: [],
        readOnly: false,
        canGrant: true,
        serverNow: '2026-11-24T00:00:00Z',
      }),
    )
    api.fetchAsks.mockReset()
    answerAsks(later({ asks: [], readOnly: false, canReview: true }))
  })
  afterEach(() => {
    resetJobs()
    resetAgentOverview()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it.each([0, 100, 300, 1000, 2000, 2500, 3500, 4600, 4800, 4960, 5000])(
    'reads them once a period on the overview, opened %i ms after the other poll began',
    async (offset) => {
      renderHook(() => useOpenAsks())
      await pass(offset)
      openOverview()
      await pass(6000)
      const from = Date.now()
      await pass(30_000)
      expect(readsSince(from).length).toBeGreaterThanOrEqual(5)
      expect(readsSince(from).length).toBeLessThanOrEqual(6)
    },
  )

  it('reads them with the overview alone when its answers are slow', async () => {
    api.fetchOverview.mockImplementation(
      () => new Promise((r) => setTimeout(() => r({ panes: [] }), 2000)),
    )
    renderHook(() => useOpenAsks())
    openOverview()
    await pass(12_000)
    const from = Date.now()
    await pass(35_000)
    expect(readsSince(from)).toHaveLength(5)
  })

  it('goes on reading them while the overview fails', async () => {
    renderHook(() => useOpenAsks())
    openOverview()
    await pass(12_000)
    api.fetchOverview.mockImplementation(refused(new Error('offline')))
    const from = Date.now()
    await pass(30_000)
    expect(Math.max(...gapsSince(from))).toBeLessThan(5500)
    expect(readsSince(from).length).toBeLessThanOrEqual(6)
  })

  it('takes over from an overview that stopped reading, until it reads again', async () => {
    renderHook(() => useOpenAsks())
    openOverview()
    await pass(12_000)
    // The next read of the overview gets no answer for long
    let answer: (v: unknown) => void = () => {}
    api.fetchOverview.mockImplementation(() => new Promise((r) => (answer = r)))
    const from = Date.now()
    await pass(40_000)
    const gaps = gapsSince(from)
    expect(Math.max(...gaps)).toBeLessThanOrEqual(10_000)
    // Every period once it took over
    expect(Math.max(...gaps.slice(2))).toBeLessThan(5500)

    api.fetchOverview.mockImplementation(later({ panes: [] }))
    answer({ panes: [] })
    await pass(6000)
    const back = Date.now()
    await pass(30_000)
    expect(readsSince(back).length).toBeLessThanOrEqual(6)
  })

  it('reads them every 5 s beside an overview that reads less often', async () => {
    renderHook(() => useOpenAsks())
    openOverview(30_000)
    await pass(6000)
    const from = Date.now()
    await pass(60_000)
    expect(Math.max(...gapsSince(from))).toBeLessThan(5500)
  })

  it.each([0, 100, 1000, 2500, 4000, 4900])(
    'goes on at the same pace once the overview closes, %i ms later',
    async (offset) => {
      renderHook(() => useOpenAsks())
      await pass(1700)
      const overview = openOverview()
      await pass(20_000 + offset)
      overview.unmount()
      const from = Date.now()
      await pass(30_000)
      expect(Math.max(...gapsSince(from))).toBeLessThan(5500)
      expect(readsSince(from).length).toBeGreaterThanOrEqual(5)
      expect(readsSince(from).length).toBeLessThanOrEqual(6)
    },
  )

  it('reads them at once on the overview shown again, none while hidden', async () => {
    renderHook(() => useOpenAsks())
    openOverview()
    await pass(12_000)
    show(false)
    await pass(100)
    const from = Date.now()
    await pass(30_000)
    expect(readsSince(from)).toEqual([])
    show(true)
    const shown = Date.now()
    await pass(100)
    expect(readsSince(shown)[0]).toBe(shown)
    await pass(6000)
    const settled = Date.now()
    await pass(30_000)
    expect(readsSince(settled).length).toBeLessThanOrEqual(6)
  })

  it('waits a minute again once the overview closes on a server without them', async () => {
    answerAsks(refused(new RequestError(404, '', 'not found')))
    renderHook(() => useOpenAsks())
    const overview = openOverview()
    await pass(12_000)
    overview.unmount()
    const last = reads[reads.length - 1]
    await pass(130_000)
    const after = readsSince(last + 1)
    expect(after).toHaveLength(2)
    expect(after[0] - last).toBe(60_000)
  })

  it('returns to 5 s when the server got the asks while the overview was open', async () => {
    answerAsks(refused(new RequestError(404, '', 'not found')))
    renderHook(() => useOpenAsks())
    const overview = openOverview()
    await pass(12_000)
    answerAsks(later({ asks: [], readOnly: false, canReview: true }))
    await pass(6000)
    overview.unmount()
    const from = Date.now()
    await pass(20_000)
    expect(Math.max(...gapsSince(from))).toBeLessThan(5500)
  })

  it('takes over in time from an overview that stopped once the server got the asks', async () => {
    answerAsks(refused(new RequestError(404, '', 'not found')))
    renderHook(() => useOpenAsks())
    await pass(1000)
    // The other poll now waits a minute; the overview finds them, then stalls
    answerAsks(later({ asks: [], readOnly: false, canReview: true }))
    openOverview()
    await pass(1000)
    api.fetchOverview.mockImplementation(() => new Promise(() => {}))
    const from = Date.now()
    await pass(30_000)
    expect(Math.max(...gapsSince(from))).toBeLessThanOrEqual(10_000)
  })

  it('starts no second read when the overview closes during one', async () => {
    const slow = { asks: [], readOnly: false, canReview: true }
    let under = 0
    let most = 0
    answerAsks(async () => {
      most = Math.max(most, ++under)
      await new Promise((r) => setTimeout(r, 9000))
      under--
      return slow
    })
    // An overview that leaves the asks to the other poll between its reads
    api.fetchOverview.mockImplementation(() => new Promise(() => {}))
    renderHook(() => useOpenAsks())
    const overview = openOverview(30_000)
    await pass(1000)
    overview.unmount()
    await pass(60_000)
    expect(most).toBe(1)
    // Each a period after the answer to the one before
    expect(reads.slice(1).map((t, i) => t - reads[i])).toEqual([
      14_000, 14_000, 14_000, 14_000,
    ])
  })

  it('reads the jobs of the orchestrators every 15 s again once the overview closes', async () => {
    renderHook(() => useOrchestrators())
    const overview = openOverview()
    await pass(12_000)
    overview.unmount()
    api.fetchJobs.mockClear()
    await pass(60_000)
    expect(api.fetchJobs.mock.calls.length).toBeGreaterThanOrEqual(3)
    expect(api.fetchJobs.mock.calls.length).toBeLessThanOrEqual(4)
  })
})
