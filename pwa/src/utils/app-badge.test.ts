import { afterEach, describe, expect, it, vi } from 'vitest'
import badgeFixture from '../../../server/testdata/badge-snapshot.json'
import { buildSessions } from '../hooks/use-local-sessions'
import type { MuxSnapshot } from '../hooks/use-mux-api'
import type { Session } from '../types/session'
import {
  applyBadge,
  BADGE_URL,
  badgeCount,
  badgeSupported,
  clearBadge,
  DESKTOP_BADGE_MAX,
  DESKTOP_BADGE_PATH,
  resetDesktopBadgeForTest,
  writeBadgePref,
} from './app-badge'

// navigator with the Badging API, recording each call
function stubBadge(fail = false) {
  const set = vi.fn(async (_n?: number) => {
    if (fail) throw new Error('refused')
  })
  const clear = vi.fn(async () => {
    if (fail) throw new Error('refused')
  })
  Object.defineProperty(navigator, 'setAppBadge', {
    configurable: true,
    value: set,
  })
  Object.defineProperty(navigator, 'clearAppBadge', {
    configurable: true,
    value: clear,
  })
  return { set, clear }
}

function unstubBadge() {
  Reflect.deleteProperty(navigator, 'setAppBadge')
  Reflect.deleteProperty(navigator, 'clearAppBadge')
}

const tab = (s: Partial<Session>): Session => ({
  id: 'x',
  name: 'x',
  icon: '',
  description: '',
  ...s,
})

describe('badgeCount', () => {
  it('counts each blocked or done pane once', () => {
    const sessions = [
      // A tab's own status is its heaviest pane's: its panes count instead
      tab({
        agentStatus: 'blocked',
        panes: [
          { id: 'a', label: 'a', hasAgent: true, agentStatus: 'blocked' },
          { id: 'b', label: 'b', hasAgent: true, agentStatus: 'done' },
          { id: 'c', label: 'c', hasAgent: true, agentStatus: 'working' },
          { id: 'd', label: 'd', hasAgent: true, agentStatus: 'idle' },
          { id: 'e', label: 'e', hasAgent: false },
        ],
      }),
      // No panes listed: the tab's own status
      tab({ agentStatus: 'done' }),
      tab({ agentStatus: 'idle', panes: [] }),
      tab({}),
    ]
    expect(badgeCount(sessions)).toBe(3)
    expect(badgeCount([])).toBe(0)
  })

  // The worker counts the same snapshot (src/sw/notify-sw.test.ts)
  it('counts the shared snapshot fixture as the server does', () => {
    const built = buildSessions(
      badgeFixture.snapshot as unknown as MuxSnapshot,
      {},
      (k) => k,
    )
    expect(badgeCount(built.sessions)).toBe(badgeFixture.expected)
  })
})

describe('applyBadge', () => {
  afterEach(unstubBadge)

  it('does nothing without the Badging API', () => {
    unstubBadge()
    expect(badgeSupported()).toBe(false)
    expect(() => applyBadge(3)).not.toThrow()
    expect(() => clearBadge()).not.toThrow()
  })

  it('sets the count, and clears it at 0', () => {
    const { set, clear } = stubBadge()
    expect(badgeSupported()).toBe(true)
    applyBadge(2)
    expect(set).toHaveBeenCalledWith(2)
    applyBadge(0)
    clearBadge()
    expect(clear).toHaveBeenCalledTimes(2)
  })

  it('ignores a refusal', async () => {
    const { set, clear } = stubBadge(true)
    applyBadge(1)
    applyBadge(0)
    await Promise.resolve()
    expect(set).toHaveBeenCalled()
    expect(clear).toHaveBeenCalled()
  })
})

describe('applyBadge in the desktop app', () => {
  afterEach(() => {
    unstubBadge()
    resetDesktopBadgeForTest()
    vi.unstubAllEnvs()
    vi.unstubAllGlobals()
  })

  function setup(answer: () => Promise<Response>) {
    vi.stubEnv('MODE', 'desktop')
    const fetchMock = vi.fn(answer)
    vi.stubGlobal('fetch', fetchMock)
    return fetchMock
  }

  const sent = (fetchMock: ReturnType<typeof vi.fn>) =>
    fetchMock.mock.calls.map(
      ([, init]) => JSON.parse((init as RequestInit).body as string).count,
    )

  // Lets the fetch's then/catch run
  const settle = () => new Promise((r) => setTimeout(r, 0))

  it('posts the count to the app instead of the Badging API', async () => {
    const { set, clear } = stubBadge()
    const fetchMock = setup(async () => new Response(null, { status: 204 }))
    expect(badgeSupported()).toBe(true)
    applyBadge(3)
    expect(fetchMock).toHaveBeenCalledWith(DESKTOP_BADGE_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"count":3}',
    })
    clearBadge()
    await settle()
    expect(sent(fetchMock)).toEqual([3, 0])
    expect(set).not.toHaveBeenCalled()
    expect(clear).not.toHaveBeenCalled()
  })

  it('shows the setting without the Badging API', () => {
    unstubBadge()
    vi.stubEnv('MODE', 'desktop')
    expect(badgeSupported()).toBe(true)
  })

  it('sends only a change', async () => {
    const fetchMock = setup(async () => new Response(null, { status: 204 }))
    applyBadge(2)
    await settle()
    applyBadge(2)
    applyBadge(2)
    applyBadge(0)
    await settle()
    applyBadge(0)
    expect(sent(fetchMock)).toEqual([2, 0])
  })

  it('sends a whole count within the range the app takes', () => {
    const fetchMock = setup(async () => new Response(null, { status: 204 }))
    applyBadge(-4)
    applyBadge(2.7)
    applyBadge(DESKTOP_BADGE_MAX + 50)
    applyBadge(Number.NaN)
    expect(sent(fetchMock)).toEqual([0, 2, DESKTOP_BADGE_MAX, 0])
  })

  it('sends the count again after a failure or a refusal', async () => {
    const fetchMock = setup(async () => new Response(null, { status: 204 }))
    fetchMock.mockRejectedValueOnce(new TypeError('gone'))
    applyBadge(5)
    await settle()
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 403 }))
    applyBadge(5)
    await settle()
    applyBadge(5)
    await settle()
    applyBadge(5)
    expect(sent(fetchMock)).toEqual([5, 5, 5])
  })

  it('keeps a newer count when an older post fails late', async () => {
    let failOld: (e: Error) => void = () => {}
    const fetchMock = setup(async () => new Response(null, { status: 204 }))
    fetchMock.mockImplementationOnce(
      () => new Promise<Response>((_, reject) => (failOld = reject)),
    )
    applyBadge(5)
    applyBadge(6)
    await settle()
    failOld(new TypeError('gone'))
    await settle()
    // 6 is still the count the app was sent: not sent again
    applyBadge(6)
    expect(sent(fetchMock)).toEqual([5, 6])
  })
})

describe('writeBadgePref', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('keeps the setting where the worker reads it', async () => {
    const stored = new Map<string, Response>()
    const open = vi.fn(async () => ({
      put: async (url: string, res: Response) => {
        stored.set(url, res)
      },
    }))
    vi.stubGlobal('caches', { open })
    await writeBadgePref(false)
    expect(open).toHaveBeenCalledWith('termote-prefs')
    expect(await stored.get(BADGE_URL)?.text()).toBe('0')
    await writeBadgePref(true)
    expect(await stored.get('/__badge')?.text()).toBe('1')
  })

  it('without Cache Storage, or refused, does nothing', async () => {
    vi.stubGlobal('caches', undefined)
    await expect(writeBadgePref(true)).resolves.toBeUndefined()
    vi.stubGlobal('caches', {
      open: async () => {
        throw new Error('denied')
      },
    })
    await expect(writeBadgePref(true)).resolves.toBeUndefined()
  })
})
