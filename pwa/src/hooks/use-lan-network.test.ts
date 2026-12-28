import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { LanNetworkView } from '../utils/lan-network'

const api = vi.hoisted(() => ({
  read: vi.fn(),
  block: vi.fn(),
  forget: vi.fn(),
}))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  fetchLanNetwork: () => api.read(),
  blockUnknownLan: (on: boolean) => api.block(on),
  forgetLanNetwork: (id: string) => api.forget(id),
}))

import { type LanChange, useLanNetwork } from './use-lan-network'
import { RequestError } from './use-mux-api'

const NET = { id: 'a', subnet: '192.0.2.0/24', addedAt: '', inUse: true }
const view = (o: Partial<LanNetworkView> = {}): LanNetworkView => ({
  state: 'trusted',
  block: false,
  fileUnusable: false,
  networks: [NET],
  unidentified: [],
  served: [],
  ...o,
})
const cut = () => new TypeError('Failed to fetch')

async function mount(onChanged = vi.fn()) {
  const hook = renderHook(
    ({ on, version }) => useLanNetwork(on, version, onChanged),
    { initialProps: { on: true, version: '' } },
  )
  await act(async () => {})
  return { ...hook, onChanged }
}

async function change(run: () => Promise<LanChange>) {
  let how: LanChange | undefined
  await act(async () => {
    how = await run()
  })
  return how
}

describe('useLanNetwork', () => {
  beforeEach(() => {
    for (const f of Object.values(api)) f.mockReset()
    api.read.mockResolvedValue(view())
  })

  it('reads when enabled, and again on another network', async () => {
    const { result, rerender } = await mount()
    expect(result.current.view).toEqual(view())
    api.read.mockRejectedValue(cut())
    rerender({ on: true, version: 'n1' })
    await act(async () => {})
    expect(api.read).toHaveBeenCalledTimes(2)
    // A failed read keeps what was shown
    expect(result.current.view).toEqual(view())
    rerender({ on: false, version: 'n2' })
    await act(async () => {})
    expect(api.read).toHaveBeenCalledTimes(2)
  })

  it('reads again when asked, and keeps what was shown when that fails', async () => {
    const { result } = await mount()
    const moved = view({ block: true, served: ['198.51.100.0/24'] })
    api.read.mockResolvedValue(moved)
    await act(async () => result.current.refresh())
    expect(result.current.view).toEqual(moved)
    api.read.mockRejectedValue(cut())
    await act(async () => result.current.refresh())
    expect(api.read).toHaveBeenCalledTimes(3)
    expect(result.current.view).toEqual(moved)
  })

  it('shows what the server says after a change', async () => {
    const { result, onChanged } = await mount()
    api.block.mockResolvedValue(view({ block: true }))
    expect(await change(() => result.current.setBlock(true))).toBe('done')
    expect(api.block).toHaveBeenCalledWith(true)
    expect(result.current.view?.block).toBe(true)
    api.forget.mockResolvedValue(view({ networks: [] }))
    expect(await change(() => result.current.forget('a'))).toBe('done')
    expect(result.current.view?.networks).toEqual([])
    expect(onChanged).toHaveBeenCalledTimes(2)
  })

  it('passes a refusal on, and reads again', async () => {
    const { result, onChanged } = await mount()
    const refusal = new RequestError(403, 'network_local_only', 'x')
    api.block.mockRejectedValue(refusal)
    api.read.mockRejectedValue(cut())
    await act(async () => {
      await expect(result.current.setBlock(true)).rejects.toBe(refusal)
    })
    expect(api.read).toHaveBeenCalledTimes(2)
    expect(onChanged).not.toHaveBeenCalled()
  })

  it('tells a connection cut by the change from one that failed', async () => {
    const { result, onChanged } = await mount()
    api.block.mockRejectedValue(cut())
    api.forget.mockRejectedValue(cut())
    // Not reached any more
    api.read.mockRejectedValue(cut())
    expect(await change(() => result.current.setBlock(true))).toBe('lost')
    // Reached: it took the change, or it did not
    api.read.mockResolvedValue(view({ block: true }))
    expect(await change(() => result.current.setBlock(true))).toBe('done')
    expect(await change(() => result.current.forget('a'))).toBe('undone')
    expect(await change(() => result.current.forget('b'))).toBe('done')
    // Reached, but it tells no networks any more (LAN access off): nothing
    // says whether the change was made
    api.read.mockResolvedValue(null)
    expect(await change(() => result.current.setBlock(false))).toBe('lost')
    expect(await change(() => result.current.forget('a'))).toBe('lost')
    expect(onChanged).toHaveBeenCalledTimes(2)
  })

  it('shows nothing more once blocking without effect is off', async () => {
    api.read.mockResolvedValue(view({ state: 'unsupported', block: true }))
    const { result } = await mount()
    expect(result.current.view?.block).toBe(true)
    api.block.mockResolvedValue(view({ state: 'unsupported' }))
    expect(await change(() => result.current.setBlock(false))).toBe('done')
    expect(result.current.view).toBeNull()
  })

  it('keeps a change when a read begun meanwhile tells what was before', async () => {
    const { result, rerender } = await mount()
    let answer: (v: LanNetworkView) => void = () => {}
    api.block.mockReturnValue(new Promise((r) => (answer = r)))
    let how: Promise<LanChange> | undefined
    act(() => {
      how = result.current.setBlock(true)
    })
    // Settings closed and opened again before the server made the change
    rerender({ on: false, version: '' })
    rerender({ on: true, version: '' })
    await act(async () => {})
    expect(result.current.view?.block).toBe(false)
    api.read.mockRejectedValue(cut())
    await act(async () => {
      answer(view({ block: true }))
      await how
    })
    // Read once more, and kept when that read fails
    expect(api.read).toHaveBeenCalledTimes(3)
    expect(result.current.view?.block).toBe(true)
  })

  it('drops an answer older than the latest', async () => {
    let finish: (v: LanNetworkView) => void = () => {}
    api.read.mockReturnValueOnce(new Promise((r) => (finish = r)))
    const { result } = await mount()
    let late: (v: LanNetworkView) => void = () => {}
    api.block.mockReturnValueOnce(new Promise((r) => (late = r)))
    api.block.mockResolvedValueOnce(view({ block: false }))
    let first: Promise<LanChange> | undefined
    act(() => {
      first = result.current.setBlock(true)
    })
    await change(() => result.current.setBlock(false))
    await act(async () => {
      finish(view({ block: true }))
      late(view({ block: true }))
      await first
    })
    expect(result.current.view?.block).toBe(false)
  })
})
