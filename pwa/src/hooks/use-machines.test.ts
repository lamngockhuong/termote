import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'

const { mockFetch } = vi.hoisted(() => ({ mockFetch: vi.fn() }))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  // A list, or a whole answer ({machines, lanNetwork})
  fetchMachines: async () => {
    const answer = await mockFetch()
    return Array.isArray(answer) ? { machines: answer } : answer
  },
}))

import { machinesChanged } from '../utils/desktop-tools'
import { signedOut } from '../utils/files-persist'
import {
  MACHINES_IDLE_POLL,
  MACHINES_POLL,
  resetSavedMachinesForTest,
  savedMachines,
  useMachineList,
  useMachines,
} from './use-machines'
import { RequestError } from './use-mux-api'

const BOX = { id: '0123456789abcdef', label: 'Box', status: 'online' }
const PI = { id: 'fedcba9876543210', label: 'Pi', status: 'offline' }
const SAVED_KEY = 'termote-machines'

function setHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', {
    value: hidden,
    configurable: true,
  })
}

describe('useMachines', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    mockFetch.mockReset()
    setHidden(false)
    sessionStorage.clear()
  })
  afterEach(() => {
    vi.useRealTimers()
    setHidden(false)
    setCurrentMachineForTest('')
  })

  it('reads at once, then often while there is a machine', async () => {
    mockFetch.mockResolvedValue([BOX])
    const { result, unmount } = renderHook(() => useMachines())
    await act(async () => {})
    expect(result.current).toEqual([BOX])
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL)
    })
    expect(mockFetch).toHaveBeenCalledTimes(2)
    unmount()
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL * 3)
    })
    expect(mockFetch).toHaveBeenCalledTimes(2)
  })

  it('reads seldom while there is none, often with a machine open', async () => {
    mockFetch.mockResolvedValue([])
    renderHook(() => useMachines())
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL)
    })
    expect(mockFetch).toHaveBeenCalledTimes(1)
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_IDLE_POLL)
    })
    expect(mockFetch).toHaveBeenCalledTimes(2)
    setCurrentMachineForTest(BOX.id)
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_IDLE_POLL)
    })
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL)
    })
    expect(mockFetch).toHaveBeenCalledTimes(4)
  })

  it('tells what the server says beside the list, and keeps none of it', async () => {
    resetSavedMachinesForTest()
    const lanNetwork = {
      id: 'n1',
      trust: 'ok',
      noAuth: false,
      blocking: false,
    }
    mockFetch.mockResolvedValue({ machines: [BOX], lanNetwork })
    const { result, unmount } = renderHook(() => useMachineList())
    expect(result.current).toEqual({ machines: [] })
    await act(async () => {})
    expect(result.current).toEqual({ machines: [BOX], lanNetwork })
    window.dispatchEvent(new Event('pagehide'))
    unmount()
    expect(sessionStorage.getItem(SAVED_KEY)).toBe(JSON.stringify([BOX]))
  })

  it('reads seldom while every machine is disabled', async () => {
    mockFetch.mockResolvedValue([{ ...BOX, status: 'disabled' }])
    renderHook(() => useMachines())
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL)
    })
    expect(mockFetch).toHaveBeenCalledTimes(1)
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_IDLE_POLL)
    })
    expect(mockFetch).toHaveBeenCalledTimes(2)
  })

  it('keeps the last list on a failure, and stops on an old server', async () => {
    mockFetch
      .mockResolvedValueOnce([BOX])
      .mockRejectedValueOnce(new Error('offline'))
      .mockRejectedValueOnce(new RequestError(502, 'machine_offline', 'x'))
      .mockRejectedValueOnce(new RequestError(404, '', 'not found'))
    const { result } = renderHook(() => useMachines())
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL)
    })
    expect(result.current).toEqual([BOX])
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL)
    })
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL)
    })
    await act(async () => {
      vi.advanceTimersByTime(MACHINES_POLL * 10)
    })
    expect(mockFetch).toHaveBeenCalledTimes(4)
  })

  it('drops a read that ends after unmount, and never reads twice at once', async () => {
    let finish: (v: unknown) => void = () => {}
    mockFetch.mockReturnValue(new Promise((r) => (finish = r)))
    const { result, unmount } = renderHook(() => useMachines())
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mockFetch).toHaveBeenCalledTimes(1)
    unmount()
    await act(async () => finish([BOX]))
    expect(result.current).toEqual([])
  })

  it('reads nothing while hidden, and at once when shown', async () => {
    mockFetch.mockResolvedValue([BOX])
    setHidden(true)
    renderHook(() => useMachines())
    await act(async () => {})
    expect(mockFetch).not.toHaveBeenCalled()
    setHidden(false)
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mockFetch).toHaveBeenCalledTimes(1)
    setHidden(true)
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mockFetch).toHaveBeenCalledTimes(1)
  })

  it('reads at once when Settings added or removed a machine', async () => {
    mockFetch.mockResolvedValue([])
    renderHook(() => useMachines())
    await act(async () => {})
    expect(mockFetch).toHaveBeenCalledTimes(1)
    await act(async () => machinesChanged())
    expect(mockFetch).toHaveBeenCalledTimes(2)
  })

  it('reads again after a change that came during a read', async () => {
    let finish: (v: unknown) => void = () => {}
    mockFetch.mockReturnValueOnce(new Promise((r) => (finish = r)))
    mockFetch.mockResolvedValue([BOX])
    const { result } = renderHook(() => useMachines())
    await act(async () => machinesChanged())
    expect(mockFetch).toHaveBeenCalledTimes(1)
    await act(async () => finish([{ ...BOX, status: 'disabled' }]))
    expect(mockFetch).toHaveBeenCalledTimes(2)
    expect(result.current).toEqual([BOX])
  })

  describe('the list kept for this tab', () => {
    // test-setup's resetFilesPersist drops the sign-out listeners
    beforeEach(() => resetSavedMachinesForTest())

    it('lists it until the first read replaces it', async () => {
      sessionStorage.setItem(SAVED_KEY, JSON.stringify([BOX, PI]))
      let finish: (v: unknown) => void = () => {}
      mockFetch.mockReturnValue(new Promise((r) => (finish = r)))
      const { result } = renderHook(() => useMachines())
      expect(result.current).toEqual([BOX, PI])
      await act(async () => finish([PI]))
      expect(result.current).toEqual([PI])
    })

    it('keeps the list read as the page goes away', async () => {
      mockFetch.mockResolvedValue([BOX])
      renderHook(() => useMachines())
      await act(async () => {})
      expect(sessionStorage.getItem(SAVED_KEY)).toBeNull()
      window.dispatchEvent(new Event('pagehide'))
      expect(savedMachines()).toEqual([BOX])
    })

    it('removes it when the read list is empty', async () => {
      sessionStorage.setItem(SAVED_KEY, JSON.stringify([BOX]))
      mockFetch.mockResolvedValue([])
      renderHook(() => useMachines())
      await act(async () => {})
      window.dispatchEvent(new Event('pagehide'))
      expect(sessionStorage.getItem(SAVED_KEY)).toBeNull()
    })

    it('keeps the one before when nothing was read', async () => {
      sessionStorage.setItem(SAVED_KEY, JSON.stringify([BOX]))
      mockFetch.mockRejectedValue(new Error('offline'))
      const { unmount } = renderHook(() => useMachines())
      await act(async () => {})
      window.dispatchEvent(new Event('pagehide'))
      expect(savedMachines()).toEqual([BOX])
      // An unmounted list writes nothing more
      unmount()
      sessionStorage.removeItem(SAVED_KEY)
      window.dispatchEvent(new Event('pagehide'))
      expect(sessionStorage.getItem(SAVED_KEY)).toBeNull()
    })

    it('skips what is not a machine, and a list that does not parse', () => {
      sessionStorage.setItem(
        SAVED_KEY,
        JSON.stringify([
          BOX,
          { id: 'nope', label: 'x', status: 'online' },
          null,
        ]),
      )
      expect(savedMachines()).toEqual([BOX])
      sessionStorage.setItem(SAVED_KEY, JSON.stringify({ machines: [BOX] }))
      expect(savedMachines()).toEqual([])
      sessionStorage.setItem(SAVED_KEY, '{')
      expect(savedMachines()).toEqual([])
    })

    it('is forgotten on sign-out, and never written after it', async () => {
      mockFetch.mockResolvedValue([BOX])
      renderHook(() => useMachines())
      await act(async () => {})
      window.dispatchEvent(new Event('pagehide'))
      expect(savedMachines()).toEqual([BOX])
      signedOut(false)
      expect(sessionStorage.getItem(SAVED_KEY)).toBeNull()
      window.dispatchEvent(new Event('pagehide'))
      expect(sessionStorage.getItem(SAVED_KEY)).toBeNull()
    })

    it('stays when storage refuses the write', async () => {
      mockFetch.mockResolvedValue([BOX])
      renderHook(() => useMachines())
      await act(async () => {})
      const set = vi
        .spyOn(Storage.prototype, 'setItem')
        .mockImplementation(() => {
          throw new Error('full')
        })
      expect(() => window.dispatchEvent(new Event('pagehide'))).not.toThrow()
      set.mockRestore()
    })
  })
})
