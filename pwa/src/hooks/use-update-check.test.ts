import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  availableUpdate,
  compareVersions,
  DESKTOP_CHECK_PATH,
  newestStable,
  RETRY_GAP,
  resetUpdateCheck,
  useUpdateCheck,
} from './use-update-check'

const CACHE_KEY = 'termote-update-check'

function release(tag: string, extra: Record<string, unknown> = {}) {
  return { tag_name: tag, html_url: `https://example.com/${tag}`, ...extra }
}

function respond(data: unknown, ok = true, status = 200) {
  vi.mocked(fetch).mockResolvedValue({
    ok,
    status,
    json: () => Promise.resolve(data),
  } as Response)
}

describe('compareVersions', () => {
  it('orders by major, minor and patch', () => {
    expect(compareVersions('1.2.3', '1.2.4')).toBe(-1)
    expect(compareVersions('1.10.0', '1.9.9')).toBe(1)
    expect(compareVersions('v2.0.0', '2.0.0')).toBe(0)
    // A missing part counts as 0
    expect(compareVersions('1.2', '1.2.0')).toBe(0)
    expect(compareVersions('1.2.1', '1.2')).toBe(1)
  })

  it('puts a pre-release before its version', () => {
    expect(compareVersions('1.14.0-rc.1', '1.14.0')).toBe(-1)
    expect(compareVersions('1.14.0', '1.14.0-rc.1')).toBe(1)
    expect(compareVersions('1.14.0-rc.1', '1.13.0')).toBe(1)
    expect(compareVersions('1.14.0-rc.1', '1.14.0-rc.2')).toBe(0)
  })
})

describe('newestStable', () => {
  // The rule of server/release_tags.go: `termote update` installs the same.
  it('takes the highest stable 1.x, skipping 0.x, pre-releases and drafts', () => {
    const best = newestStable([
      release('v0.9.9'),
      release('v1.13.0'),
      release('v1.15.0-rc.1'),
      release('v1.14.0', { prerelease: true }),
      release('v1.16.0', { draft: true }),
      release('v1.12.3'),
      release('nightly'),
    ])
    expect(best?.tag_name).toBe('v1.13.0')
  })

  it('is null without a stable release', () => {
    expect(newestStable([release('v0.5.0'), release('v1.0.0-rc.1')])).toBe(null)
  })
})

describe('availableUpdate', () => {
  const latest = { version: '2.5.0', url: 'u', checkedAt: 0 }
  it('is the newest version only while the running one is older', () => {
    expect(availableUpdate('2.4.0', latest)).toBe('2.5.0')
    expect(availableUpdate('2.5.0', latest)).toBe(null)
    expect(availableUpdate('2.6.0', latest)).toBe(null)
    expect(availableUpdate('2.4.0', null)).toBe(null)
  })
})

describe('useUpdateCheck', () => {
  beforeEach(() => {
    localStorage.clear()
    resetUpdateCheck()
    vi.stubGlobal('fetch', vi.fn())
  })

  it('reads the releases list and keeps the newest stable one', async () => {
    respond([release('v1.14.0'), release('v1.15.0-rc.1'), release('v1.13.0')])
    const { result } = renderHook(() => useUpdateCheck())
    await act(() => result.current.check())
    expect(vi.mocked(fetch).mock.calls[0][0]).toContain('/releases?per_page=')
    expect(result.current.latest).toMatchObject({
      version: '1.14.0',
      url: 'https://example.com/v1.14.0',
    })
    expect(result.current.failed).toBe(false)
    expect(JSON.parse(localStorage.getItem(CACHE_KEY)!).version).toBe('1.14.0')
  })

  describe('in the desktop app', () => {
    beforeEach(() => {
      vi.stubEnv('MODE', 'desktop')
    })
    afterEach(() => {
      vi.unstubAllEnvs()
    })

    // Its page reaches only the app, which runs the target's own check
    it('asks the app, never GitHub', async () => {
      localStorage.setItem(
        CACHE_KEY,
        JSON.stringify({ version: '9.9.9', url: 'u', checkedAt: Date.now() }),
      )
      respond({ current: '1.13.0', latest: '1.14.0', checkedAt: 1234 })
      const { result } = renderHook(() => useUpdateCheck())
      expect(result.current.latest).toBeNull()
      await act(() => result.current.check())
      expect(vi.mocked(fetch).mock.calls[0][0]).toBe(DESKTOP_CHECK_PATH)
      expect(result.current.latest).toEqual({
        version: '1.14.0',
        url: 'https://github.com/lamngockhuong/termote/releases/tag/v1.14.0',
        checkedAt: 1234,
      })
      expect(localStorage.getItem(CACHE_KEY)).toContain('9.9.9')
      await act(() => result.current.check(true))
      expect(vi.mocked(fetch).mock.calls[1][0]).toBe(
        `${DESKTOP_CHECK_PATH}?force=1`,
      )
    })

    it('marks a Termote too old for the check', async () => {
      respond({ tooOld: true })
      const { result } = renderHook(() => useUpdateCheck())
      await act(() => result.current.check())
      expect(result.current.tooOld).toBe(true)
      expect(result.current.failed).toBe(false)
      expect(result.current.latest).toBeNull()
    })

    it.each([
      ['a failure', { failed: true }, true],
      ['no version', { current: '1.13.0' }, true],
      ['a bad version', { latest: '1.14.0<x>' }, true],
      ['an error status', {}, false],
    ])('fails on %s', async (_, data, ok) => {
      respond(data, ok, ok ? 200 : 403)
      const { result } = renderHook(() => useUpdateCheck())
      await act(() => result.current.check())
      expect(result.current.failed).toBe(true)
      expect(result.current.tooOld).toBe(false)
    })

    it('takes now when the app gave no time', async () => {
      respond({ latest: '1.14.0' })
      const { result } = renderHook(() => useUpdateCheck())
      await act(() => result.current.check())
      expect(result.current.latest?.checkedAt).toBeGreaterThan(0)
    })

    // The app's own part, read with every answer, kept only when valid
    it('reads the app itself', async () => {
      respond({
        latest: '1.14.0',
        app: { version: '1.13.0', canUpdate: true },
      })
      const { result } = renderHook(() => useUpdateCheck())
      await act(() => result.current.check())
      expect(result.current.app).toEqual({
        version: '1.13.0',
        canUpdate: true,
        reason: undefined,
        updateTo: undefined,
        aheadOfServer: false,
        store: false,
      })
      // The version its "Update the app" takes; '' for none or a bad one
      for (const [updateTo, want] of [
        ['1.14.0', '1.14.0'],
        ['', ''],
        ['1.0<x>', ''],
      ]) {
        respond({
          latest: '1.14.0',
          app: {
            version: '1.13.0',
            canUpdate: true,
            updateTo,
            aheadOfServer: true,
          },
        })
        await act(() => result.current.check(true))
        expect(result.current.app).toMatchObject({
          updateTo: want,
          aheadOfServer: true,
        })
      }
      respond({
        failed: true,
        app: { version: 'dev', canUpdate: true, reason: 'from source' },
      })
      await act(() => result.current.check(true))
      expect(result.current.failed).toBe(true)
      expect(result.current.app).toEqual({
        version: 'dev',
        canUpdate: false,
        reason: 'from source',
        updateTo: undefined,
        aheadOfServer: false,
        store: false,
      })
      // A copy the Microsoft Store installed says so
      respond({
        latest: '1.14.0',
        app: { version: '1.13.0', canUpdate: false, store: true },
      })
      await act(() => result.current.check(true))
      expect(result.current.app).toMatchObject({
        canUpdate: false,
        store: true,
      })
      respond({ latest: '1.14.0', app: { version: '1.13.0', store: 'yes' } })
      await act(() => result.current.check(true))
      expect(result.current.app).toMatchObject({ store: false })
      for (const app of [{ version: '1.0<x>' }, { canUpdate: true }, null]) {
        respond({ latest: '1.14.0', app })
        await act(() => result.current.check(true))
        expect(result.current.app).toBeNull()
      }
    })

    it('fails when the app cannot be reached', async () => {
      vi.mocked(fetch).mockRejectedValue(new Error('gone'))
      const { result } = renderHook(() => useUpdateCheck())
      await act(() => result.current.check())
      expect(result.current.failed).toBe(true)
    })
  })

  it('uses a result younger than an hour without asking GitHub', async () => {
    const kept = { version: '1.14.0', url: 'u', checkedAt: Date.now() }
    localStorage.setItem(CACHE_KEY, JSON.stringify(kept))
    const { result } = renderHook(() => useUpdateCheck())
    // Shown at once, before any check
    expect(result.current.latest).toEqual(kept)
    await act(() => result.current.check())
    expect(fetch).not.toHaveBeenCalled()
  })

  it('asks again past an hour, or when forced', async () => {
    respond([release('v1.15.0')])
    localStorage.setItem(
      CACHE_KEY,
      JSON.stringify({ version: '1.14.0', url: 'u', checkedAt: 0 }),
    )
    const { result } = renderHook(() => useUpdateCheck())
    expect(result.current.latest).toBe(null)
    await act(() => result.current.check())
    expect(result.current.latest?.version).toBe('1.15.0')

    await act(() => result.current.check(true))
    expect(fetch).toHaveBeenCalledTimes(2)
  })

  // What an older app kept: { latestVersion, releaseUrl, checkedAt }
  it('ignores a result kept in the old shape', async () => {
    respond([release('v1.14.0')])
    localStorage.setItem(
      CACHE_KEY,
      JSON.stringify({
        latestVersion: '1.13.0',
        releaseUrl: 'u',
        checkedAt: Date.now(),
      }),
    )
    const { result } = renderHook(() => useUpdateCheck())
    expect(result.current.latest).toBe(null)
    await act(() => result.current.check())
    expect(result.current.latest?.version).toBe('1.14.0')
  })

  it('ignores a kept result that is not JSON', () => {
    localStorage.setItem(CACHE_KEY, '{')
    const { result } = renderHook(() => useUpdateCheck())
    expect(result.current.latest).toBe(null)
  })

  it('fails on an error reply and keeps the last result', async () => {
    respond([release('v1.14.0')])
    const { result } = renderHook(() => useUpdateCheck())
    await act(() => result.current.check())
    respond({ message: 'rate limited' }, false, 403)
    await act(() => result.current.check(true))
    expect(result.current.failed).toBe(true)
    expect(result.current.latest?.version).toBe('1.14.0')
    expect(result.current.checking).toBe(false)
  })

  it('fails when the network does or no stable release exists', async () => {
    vi.mocked(fetch).mockRejectedValue(new Error('offline'))
    const { result } = renderHook(() => useUpdateCheck())
    await act(() => result.current.check())
    expect(result.current.failed).toBe(true)

    respond([release('v0.9.0')])
    await act(() => result.current.check(true))
    expect(result.current.failed).toBe(true)
    expect(result.current.latest).toBe(null)
  })

  it('shows a new result in every user of the hook', async () => {
    respond([release('v1.14.0')])
    const header = renderHook(() => useUpdateCheck())
    const settings = renderHook(() => useUpdateCheck())
    await act(() => settings.result.current.check(true))
    expect(header.result.current.latest?.version).toBe('1.14.0')
  })

  it('shares a check already running instead of asking twice', async () => {
    respond([release('v1.14.0')])
    const { result } = renderHook(() => useUpdateCheck())
    await act(() =>
      Promise.all([result.current.check(), result.current.check(true)]),
    )
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('waits before asking again after a failure, unless forced', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    try {
      vi.mocked(fetch).mockRejectedValue(new Error('offline'))
      const { result } = renderHook(() => useUpdateCheck())
      await act(() => result.current.check())
      await act(() => result.current.check())
      expect(fetch).toHaveBeenCalledTimes(1)
      await act(() => result.current.check(true))
      expect(fetch).toHaveBeenCalledTimes(2)
      vi.advanceTimersByTime(RETRY_GAP)
      await act(() => result.current.check())
      expect(fetch).toHaveBeenCalledTimes(3)
    } finally {
      vi.useRealTimers()
    }
  })

  it('takes a result another tab kept meanwhile', async () => {
    const { result } = renderHook(() => useUpdateCheck())
    expect(result.current.latest).toBe(null)
    const kept = { version: '1.14.0', url: 'u', checkedAt: Date.now() }
    localStorage.setItem(CACHE_KEY, JSON.stringify(kept))
    await act(() => result.current.check())
    expect(result.current.latest).toEqual(kept)
    expect(fetch).not.toHaveBeenCalled()
  })

  it('renders nothing again when the kept result is unchanged', async () => {
    const kept = { version: '1.14.0', url: 'u', checkedAt: Date.now() }
    localStorage.setItem(CACHE_KEY, JSON.stringify(kept))
    let renders = 0
    const { result } = renderHook(() => {
      renders++
      return useUpdateCheck()
    })
    const before = renders
    await act(() => result.current.check())
    expect(renders).toBe(before)
  })

  it('still reports the result when storage cannot keep it', async () => {
    respond([release('v1.14.0')])
    const spy = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new Error('quota')
      })
    const { result } = renderHook(() => useUpdateCheck())
    await act(() => result.current.check())
    expect(result.current.latest?.version).toBe('1.14.0')
    spy.mockRestore()
  })
})
