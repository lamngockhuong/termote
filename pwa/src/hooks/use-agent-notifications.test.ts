import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AgentStatus, Session } from '../types/session'
import { type AgentBannerNotice, onAgentBanner } from '../utils/agent-banner'
import type { NotifyDoneMode } from '../utils/agent-notify'
import { setCurrentMachineForTest } from '../utils/api-base'
import { remapPanes } from '../utils/pane-remap'
import {
  openBannerNotice,
  PENDING_LINK_MAX_AGE_MS,
  useAgentNotifications,
} from './use-agent-notifications'

// Cache Storage holding what public/notify-sw.js keeps for a click.
function fakeCaches() {
  const store = new Map<string, Map<string, string>>()
  const open = async (name: string) => {
    if (!store.has(name)) store.set(name, new Map())
    const c = store.get(name)!
    return {
      put: async (url: string, res: Response) => {
        c.set(url, await res.text())
      },
      delete: async (url: string) => c.delete(url),
    }
  }
  const match = async (url: string, opts?: { cacheName?: string }) => {
    const body = store.get(opts?.cacheName ?? '')?.get(url)
    return body === undefined ? undefined : new Response(body)
  }
  const keep = (hash: unknown, at = Date.now(), machine?: string) =>
    open('termote-notify').then((c) =>
      c.put(
        '/__termote/pending-link',
        new Response(JSON.stringify({ hash, machine, at })),
      ),
    )
  const kept = () =>
    store.get('termote-notify')?.has('/__termote/pending-link') ?? false
  return { api: { open, match }, keep, kept }
}

function sessionsWith(statuses: Record<string, AgentStatus>): Session[] {
  return Object.entries(statuses).map(([paneId, agentStatus]) => ({
    id: `t-${paneId}`,
    name: `tab-${paneId}`,
    icon: '',
    description: '',
    groupId: 'g',
    panes: [
      {
        id: paneId,
        label: '',
        hasAgent: true,
        agentName: 'claude',
        agentStatus,
      },
    ],
  }))
}

const groups = [{ id: 'g', name: 'main' }]

describe('useAgentNotifications', () => {
  let showNotification: ReturnType<typeof vi.fn>
  let swTarget: EventTarget

  beforeEach(() => {
    showNotification = vi.fn().mockResolvedValue(undefined)
    swTarget = new EventTarget()
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      value: Object.assign(swTarget, {
        ready: Promise.resolve({ showNotification }),
      }),
    })
    vi.stubGlobal('Notification', { permission: 'granted' })
    vi.spyOn(document, 'hasFocus').mockReturnValue(true)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    Reflect.deleteProperty(navigator, 'serviceWorker')
    window.location.hash = ''
  })

  function setup(
    initial: Partial<Parameters<typeof useAgentNotifications>[0]>,
  ) {
    const props = {
      sessions: sessionsWith({ p1: 'working', p2: 'working' }),
      groups,
      activePaneId: 'p1',
      enabled: true,
      pushActive: false,
      ...initial,
    }
    const hook = renderHook((p) => useAgentNotifications(p), {
      initialProps: props,
    })
    return {
      ...hook,
      next: (statuses: Record<string, AgentStatus>, more = {}) =>
        hook.rerender({ ...props, ...more, sessions: sessionsWith(statuses) }),
    }
  }

  it('notifies once per transition, never for the focused pane', async () => {
    const { next } = setup({})
    next({ p1: 'blocked', p2: 'blocked' })
    await waitFor(() => expect(showNotification).toHaveBeenCalledTimes(1))
    expect(showNotification).toHaveBeenCalledWith('Agent needs you', {
      body: 'claude · main / tab-p2',
      tag: 'p2',
      renotify: true,
      icon: '/pwa-192x192.png',
      badge: '/badge-96x96.png',
      data: { hash: '#/s/g/t-p2/p2' },
    })
    next({ p1: 'blocked', p2: 'blocked' })
    next({ p1: 'blocked', p2: 'done' })
    await Promise.resolve()
    expect(showNotification).toHaveBeenCalledTimes(1)
  })

  it("leaves a hidden workspace's name out", async () => {
    const { next } = setup({ hiddenGroupIds: new Set(['g']) })
    next({ p1: 'working', p2: 'blocked' })
    await waitFor(() => expect(showNotification).toHaveBeenCalledTimes(1))
    expect(showNotification.mock.calls[0][1].body).toBe('claude · tab-p2')
  })

  it('a status follows its pane when a move shifts the ids', async () => {
    const { next } = setup({
      sessions: sessionsWith({ p1: 'idle', p2: 'working' }),
    })
    // p2's pane is p1 now, and p1's is p2: no turn ended
    remapPanes({
      moved: new Map([
        ['p1', 'p2'],
        ['p2', 'p1'],
      ]),
      stale: new Set(['p1', 'p2']),
    })
    next({ p1: 'working', p2: 'idle' })
    await Promise.resolve()
    expect(showNotification).not.toHaveBeenCalled()
  })

  it('notifies a finished turn by the chosen mode', async () => {
    // Each pane's status with when it began, as the server reports it
    const at = (s: string) => `2026-11-30T10:${s}.000Z`
    const timed = (statuses: Record<string, [AgentStatus, string]>) =>
      sessionsWith(
        Object.fromEntries(Object.entries(statuses).map(([p, [s]]) => [p, s])),
      ).map((tab) => ({
        ...tab,
        panes: tab.panes?.map((p) => ({
          ...p,
          agentSince: statuses[p.id][1],
        })),
      }))
    const props = {
      groups,
      activePaneId: 'p0',
      enabled: true,
      pushActive: false,
      notifyDone: 'long' as NotifyDoneMode,
    }
    const { rerender } = renderHook((p) => useAgentNotifications(p), {
      initialProps: {
        ...props,
        sessions: timed({
          p1: ['working', at('00:00')],
          p2: ['working', at('00:00')],
        }),
      },
    })
    // p1 worked 10 s, p2 90 s: only p2's turn is long
    rerender({
      ...props,
      sessions: timed({ p1: ['idle', at('00:10')], p2: ['done', at('01:30')] }),
    })
    await waitFor(() => expect(showNotification).toHaveBeenCalledTimes(1))
    expect(showNotification.mock.calls[0][1].tag).toBe('p2')
    // Off: no finished turn, a dialog still
    rerender({
      ...props,
      notifyDone: 'off',
      sessions: timed({
        p1: ['working', at('02:00')],
        p2: ['working', at('02:00')],
      }),
    })
    rerender({
      ...props,
      notifyDone: 'off',
      sessions: timed({
        p1: ['done', at('05:00')],
        p2: ['blocked', at('05:00')],
      }),
    })
    await waitFor(() => expect(showNotification).toHaveBeenCalledTimes(2))
    expect(showNotification.mock.calls[1][0]).toBe('Agent needs you')
  })

  it('notifies for the active pane when the page is hidden', async () => {
    const { next } = setup({})
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    next({ p1: 'done', p2: 'working' })
    await waitFor(() =>
      expect(showNotification).toHaveBeenCalledWith(
        'Agent finished',
        expect.objectContaining({ tag: 'p1' }),
      ),
    )
  })

  it('stays quiet when off, with push, or without permission', async () => {
    const { next } = setup({ enabled: false })
    next({ p1: 'working', p2: 'blocked' })
    next({ p1: 'working', p2: 'working' }, { enabled: true, pushActive: true })
    next({ p1: 'working', p2: 'blocked' }, { enabled: true, pushActive: true })
    vi.stubGlobal('Notification', { permission: 'denied' })
    next({ p1: 'blocked', p2: 'blocked' }, { enabled: true })
    await Promise.resolve()
    expect(showNotification).not.toHaveBeenCalled()
  })

  it('ignores a notification the browser refuses', async () => {
    showNotification.mockRejectedValue(new TypeError('no permission'))
    const { next } = setup({})
    next({ p1: 'working', p2: 'blocked' })
    await waitFor(() => expect(showNotification).toHaveBeenCalledTimes(1))
  })

  it('ignores a failing service worker', async () => {
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      value: Object.assign(new EventTarget(), {
        ready: Promise.reject(new Error('no worker')),
      }),
    })
    const { next } = setup({})
    next({ p1: 'working', p2: 'blocked' })
    await Promise.resolve()
    expect(showNotification).not.toHaveBeenCalled()
  })

  describe('the in-app banner', () => {
    let banners: AgentBannerNotice[]
    let answer: boolean
    let off = () => {}
    // Each case at its own time: the banner shows a pane's alert once
    // within its dedupe window
    let now = 2_000_000_000_000
    beforeEach(() => {
      now += 60_000
      vi.spyOn(Date, 'now').mockReturnValue(now)
      banners = []
      answer = true
      off = onAgentBanner((n) => {
        banners.push(n)
        return answer
      })
    })
    afterEach(() => off())

    it('shows another pane in the banner while the page is on screen', async () => {
      const { next } = setup({ hiddenGroupIds: new Set(['g']) })
      next({ p1: 'working', p2: 'blocked' })
      await Promise.resolve()
      expect(banners).toEqual([
        {
          kind: 'blocked',
          pane: 'p2',
          title: 'Agent needs you',
          // Named as a notification is: a hidden workspace's name left out
          detail: 'claude · tab-p2',
          agent: 'claude',
          link: '#/s/g/t-p2/p2',
        },
      ])
      expect(showNotification).not.toHaveBeenCalled()
    })

    it('needs neither notifications nor their permission', async () => {
      vi.stubGlobal('Notification', undefined)
      const { next } = setup({ enabled: false })
      next({ p1: 'working', p2: 'blocked' })
      await Promise.resolve()
      expect(banners).toHaveLength(1)
    })

    it('stays quiet when turned off, and for the pane on screen', async () => {
      const { next } = setup({ inAppAlerts: false })
      next({ p1: 'blocked', p2: 'blocked' })
      await Promise.resolve()
      expect(banners).toEqual([])
      expect(showNotification).not.toHaveBeenCalled()
    })

    it('notifies instead when the banner cannot show', async () => {
      answer = false
      const { next } = setup({})
      next({ p1: 'working', p2: 'blocked' })
      await waitFor(() => expect(showNotification).toHaveBeenCalledTimes(1))
      expect(banners).toHaveLength(1)
    })

    it('notifies, not the banner, while the page is not focused', async () => {
      vi.spyOn(document, 'hasFocus').mockReturnValue(false)
      const { next } = setup({})
      next({ p1: 'working', p2: 'blocked' })
      await waitFor(() => expect(showNotification).toHaveBeenCalledTimes(1))
      expect(banners).toEqual([])
    })

    describe("the worker's question for a push", () => {
      // The page's answer to a termote-banner message
      const ask = async (data: object) => {
        const channel = new MessageChannel()
        const reply = new Promise((resolve) => {
          channel.port1.onmessage = (e) => resolve(e.data)
        })
        act(() => {
          swTarget.dispatchEvent(
            new MessageEvent('message', {
              data: { type: 'termote-banner', ...data },
              ports: [channel.port2],
            }),
          )
        })
        const got = await reply
        channel.port1.close()
        return got
      }
      const push = {
        kind: 'done',
        title: 'Agent finished',
        body: 'codex · main / api',
        agent: 'codex',
        hash: '#/s/g/t-p2/p2',
      }

      it('shows it, and says so', async () => {
        setup({ pushActive: true })
        expect(await ask(push)).toEqual({ shown: true })
        expect(banners).toEqual([
          {
            kind: 'done',
            pane: 'p2',
            title: 'Agent finished',
            detail: 'codex · main / api',
            agent: 'codex',
            link: '#/s/g/t-p2/p2',
          },
        ])
      })

      it("names another machine's pane by its machine", async () => {
        setup({
          pushActive: true,
          machines: [
            { id: '0123456789abcdef', label: 'pi\u202e' },
            { id: 'fedcba9876543210', label: 'other' },
          ],
        })
        await ask({ ...push, machine: '0123456789abcdef' })
        expect(banners[0]).toMatchObject({
          machine: '0123456789abcdef',
          machineName: 'pi',
        })
        // On another machine, the open pane's id names another pane
        expect(
          await ask({
            ...push,
            hash: '#/s/g/t-p1/p1',
            machine: '0123456789abcdef',
          }),
        ).toEqual({ shown: true })
        // A machine not in the list (yet): no name
        await ask({
          ...push,
          hash: '#/s/g/t-p3/p3',
          machine: 'aaaaaaaaaaaaaaaa',
        })
        expect(banners.at(-1)).toMatchObject({
          machine: 'aaaaaaaaaaaaaaaa',
          machineName: undefined,
        })
      })

      it('is quiet when off or for the pane on screen', async () => {
        const { rerender } = renderHook((p) => useAgentNotifications(p), {
          initialProps: {
            sessions: [],
            groups,
            activePaneId: 'p2',
            enabled: true,
            pushActive: true,
          },
        })
        expect(await ask(push)).toEqual({ shown: false, quiet: true })
        rerender({
          sessions: [],
          groups,
          activePaneId: 'p1',
          enabled: true,
          pushActive: true,
          inAppAlerts: false,
        } as never)
        expect(await ask(push)).toEqual({ shown: false, quiet: true })
        expect(banners).toEqual([])
      })

      it('takes a push without names, and a pane of the machine open', async () => {
        setCurrentMachineForTest('0123456789abcdef')
        try {
          setup({
            pushActive: true,
            machines: [{ id: '0123456789abcdef', label: 'pi' }],
          })
          expect(
            await ask({
              kind: 'blocked',
              title: 'Agent needs you',
              hash: '#/s/g/t-p5/p5',
              machine: '0123456789abcdef',
            }),
          ).toEqual({ shown: true })
          // The machine open needs no name; no body or agent reads as none
          expect(banners[0]).toEqual({
            kind: 'blocked',
            pane: 'p5',
            title: 'Agent needs you',
            detail: '',
            agent: undefined,
            link: '#/s/g/t-p5/p5',
            machine: '0123456789abcdef',
            machineName: undefined,
          })
          expect(await ask({ ...push, hash: 7 })).toEqual({ shown: false })
        } finally {
          setCurrentMachineForTest('')
        }
      })

      it("tags the page's own banner with the machine open", async () => {
        setCurrentMachineForTest('0123456789abcdef')
        try {
          const { next } = setup({})
          next({ p1: 'working', p2: 'blocked' })
          await Promise.resolve()
          expect(banners[0]).toMatchObject({
            pane: 'p2',
            machine: '0123456789abcdef',
          })
        } finally {
          setCurrentMachineForTest('')
        }
      })

      it('leaves it to the worker when it cannot show it', async () => {
        setup({ pushActive: true })
        answer = false
        expect(await ask({ ...push, hash: '#/s/g/t-p3/p3' })).toEqual({
          shown: false,
        })
        answer = true
        // Not a pane's link, another kind, no title
        expect(await ask({ ...push, hash: 'javascript:alert(1)' })).toEqual({
          shown: false,
        })
        expect(await ask({ ...push, kind: 'settings' })).toEqual({
          shown: false,
        })
        expect(await ask({ ...push, title: 1 })).toEqual({ shown: false })
        // The page lost the focus since the worker looked
        vi.spyOn(document, 'hasFocus').mockReturnValue(false)
        expect(await ask({ ...push, hash: '#/s/g/t-p4/p4' })).toEqual({
          shown: false,
        })
        expect(banners).toHaveLength(1)
      })
    })
  })

  it("opens a banner's pane, on its machine", () => {
    openBannerNotice({
      kind: 'blocked',
      pane: 'p2',
      title: 't',
      detail: '',
      link: '#/s/g/t-p2/p2',
    })
    expect(window.location.hash).toBe('#/s/g/t-p2/p2')
  })

  it('opens the pane a notification click sends back', () => {
    setup({})
    const send = (data: unknown) =>
      act(() => {
        swTarget.dispatchEvent(new MessageEvent('message', { data }))
      })
    send({ type: 'termote-open', hash: '#/s/g/t-p2/p2' })
    expect(window.location.hash).toBe('#/s/g/t-p2/p2')
    // A pane of another machine loads the app on it
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    send({
      type: 'termote-open',
      hash: '#/s/g/t-p1/p1',
      machine: '0123456789abcdef',
    })
    expect(assign).toHaveBeenCalledWith(
      '/?machine=0123456789abcdef#/s/g/t-p1/p1',
    )
    vi.unstubAllGlobals()
    send({ type: 'termote-open', hash: 'javascript:alert(1)' })
    send({ type: 'other', hash: '#/s/g/t-p1' })
    send(null)
    expect(window.location.hash).toBe('#/s/g/t-p2/p2')
    // A job's notification opens the overview's Plan
    send({ type: 'termote-open', hash: '#/overview?plan=1' })
    expect(window.location.hash).toBe('#/overview?plan=1')
  })

  describe('a link the worker kept (iOS drops its message)', () => {
    let caches: ReturnType<typeof fakeCaches>
    let visibility: DocumentVisibilityState

    beforeEach(() => {
      caches = fakeCaches()
      vi.stubGlobal('caches', caches.api)
      visibility = 'visible'
      vi.spyOn(document, 'visibilityState', 'get').mockImplementation(
        () => visibility,
      )
    })

    const show = () =>
      act(async () => {
        visibility = 'visible'
        document.dispatchEvent(new Event('visibilitychange'))
      })

    it('opens it once the page shows again, and only once', async () => {
      setup({})
      visibility = 'hidden'
      document.dispatchEvent(new Event('visibilitychange'))
      await caches.keep('#/s/g/t-p2/p2')
      await show()
      await waitFor(() => expect(window.location.hash).toBe('#/s/g/t-p2/p2'))
      expect(caches.kept()).toBe(false)
      window.location.hash = '#/s/g/t-p1/p1'
      await show()
      expect(window.location.hash).toBe('#/s/g/t-p1/p1')
    })

    it("opens a machine's kept link on that machine", async () => {
      setup({})
      const assign = vi.fn()
      const loc = window.location
      Object.defineProperty(window, 'location', {
        configurable: true,
        value: { ...loc, assign },
      })
      try {
        visibility = 'hidden'
        document.dispatchEvent(new Event('visibilitychange'))
        await caches.keep('#/s/g/t-p2/p2', Date.now(), '0123456789abcdef')
        await show()
        await waitFor(() =>
          expect(assign).toHaveBeenCalledWith(
            '/?machine=0123456789abcdef#/s/g/t-p2/p2',
          ),
        )
      } finally {
        Object.defineProperty(window, 'location', {
          configurable: true,
          value: loc,
        })
      }
    })

    it('takes one the worker keeps only after the page shows', async () => {
      setup({})
      visibility = 'hidden'
      document.dispatchEvent(new Event('visibilitychange'))
      await show()
      await new Promise((r) => setTimeout(r, 100))
      await caches.keep('#/s/g/t-p2/p2')
      await waitFor(() => expect(window.location.hash).toBe('#/s/g/t-p2/p2'), {
        timeout: 2000,
      })
    })

    it('never takes one kept before the page was last hidden', async () => {
      setup({})
      await caches.keep('#/s/g/t-p2/p2', Date.now() - 10)
      visibility = 'hidden'
      document.dispatchEvent(new Event('visibilitychange'))
      await show()
      await waitFor(() => expect(caches.kept()).toBe(false))
      expect(window.location.hash).toBe('')
    })

    it('stops looking once hidden or unmounted', async () => {
      const { unmount } = setup({})
      visibility = 'hidden'
      document.dispatchEvent(new Event('visibilitychange'))
      await caches.keep('#/s/g/t-p2/p2')
      await new Promise((r) => setTimeout(r, 400))
      expect(window.location.hash).toBe('')
      unmount()
      await show()
      expect(caches.kept()).toBe(true)
    })

    it('opens one kept before the page loaded', async () => {
      await caches.keep('#/s/g/t-p2/p2')
      setup({})
      await waitFor(() => expect(window.location.hash).toBe('#/s/g/t-p2/p2'))
    })

    it('drops one the message already delivered', async () => {
      setup({})
      await caches.keep('#/s/g/t-p2/p2')
      act(() => {
        swTarget.dispatchEvent(
          new MessageEvent('message', {
            data: { type: 'termote-open', hash: '#/s/g/t-p2/p2' },
          }),
        )
      })
      await waitFor(() => expect(caches.kept()).toBe(false))
      window.location.hash = '#/s/g/t-p1/p1'
      await show()
      expect(window.location.hash).toBe('#/s/g/t-p1/p1')
    })

    it('ignores a stale, future or malformed one', async () => {
      setup({})
      for (const [hash, at] of [
        ['#/s/g/t-p2/p2', Date.now() - PENDING_LINK_MAX_AGE_MS - 1000],
        ['#/s/g/t-p2/p2', Date.now() + 5000],
        ['javascript:alert(1)', Date.now()],
        [42, Date.now()],
      ] as const) {
        await caches.keep(hash, at)
        await show()
        await waitFor(() => expect(caches.kept()).toBe(false))
        expect(window.location.hash).toBe('')
      }
      const match = vi.fn().mockRejectedValue(new Error('denied'))
      vi.stubGlobal('caches', { match })
      await show()
      await waitFor(() => expect(match).toHaveBeenCalled())
      await act(async () => {})
      expect(window.location.hash).toBe('')
    })

    it('does nothing without Cache Storage', async () => {
      vi.stubGlobal('caches', undefined)
      setup({})
      await show()
      expect(window.location.hash).toBe('')
    })
  })

  it('does nothing without a service worker', () => {
    Reflect.deleteProperty(navigator, 'serviceWorker')
    const { unmount } = setup({})
    unmount()
  })
})
