import { afterEach, describe, expect, it, vi } from 'vitest'
import badgeFixture from '../../../server/testdata/badge-snapshot.json'
import source from '../../public/notify-sw.js?raw'
import { buildSessions } from '../hooks/use-local-sessions'
import type { MuxPane, MuxSnapshot, MuxTab } from '../hooks/use-mux-api'
import { LOCALES } from '../i18n'
import { tFor } from '../i18n/i18n-context'
import zhDialogs from '../i18n/messages/zh-CN/dialogs'
import { cleanName, notificationContent } from '../utils/agent-notify'
import { formatOverviewJobLink, OVERVIEW_PLAN_HASH } from '../utils/deep-link'
import {
  HIDDEN_URL,
  hiddenGroupIds,
  hiddenKey,
} from '../utils/hidden-workspaces'
import { LOCALE_CACHE, LOCALE_URL } from '../utils/notify-locale'
import { NOTIFY_WORKER_VERSION } from '../utils/notify-permission'
import autoNameCases from '../utils/tab-auto-name-cases.json'

type Listener = (event: unknown) => void

// Runs public/notify-sw.js (or script, a changed copy) against a fake service
// worker scope and returns its listeners.
function loadWorker(
  windows: unknown[] = [],
  navigator?: unknown,
  script = source,
) {
  const listeners = new Map<string, Listener>()
  const clients = {
    matchAll: vi.fn().mockResolvedValue(windows),
    openWindow: vi.fn().mockResolvedValue(null),
  }
  const newSub = {
    toJSON: () => ({
      endpoint: 'https://e/new',
      keys: { p256dh: 'P', auth: 'A' },
      expirationTime: null,
    }),
  }
  const registration = {
    showNotification: vi.fn().mockResolvedValue(undefined),
    pushManager: {
      subscribe: vi.fn().mockResolvedValue(newSub),
      getSubscription: vi
        .fn()
        .mockResolvedValue({ endpoint: 'https://fcm.googleapis.com/fcm/x' }),
    },
  }
  const self = {
    clients,
    registration,
    navigator,
    addEventListener: (type: string, fn: Listener) => listeners.set(type, fn),
  }
  new Function('self', script)(self)
  const dispatch = async (type: string, event: object) => {
    let done: Promise<unknown> = Promise.resolve()
    listeners.get(type)?.({
      ...event,
      waitUntil: (p: Promise<unknown>) => {
        done = p
      },
    })
    await done
  }
  return { clients, registration, dispatch }
}

// A push event's data, as PushMessageData.json() reads it.
function pushData(body: unknown) {
  return {
    data: {
      json: () => {
        if (typeof body === 'string') return JSON.parse(body)
        return body
      },
    },
  }
}

// fetch answering each URL with its JSON (or status), recording calls.
function stubFetch(
  routes: Record<string, { status?: number; body?: unknown }>,
) {
  const calls: Array<{ url: string; init?: RequestInit }> = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init })
      const r = routes[url]
      if (!r) throw new TypeError('offline')
      return new Response(JSON.stringify(r.body ?? {}), {
        status: r.status ?? 200,
      })
    }),
  )
  return calls
}

const EVENT = { groupId: '$1', tabId: '$1:2', paneId: '%3', kind: 'blocked' }
const SNAPSHOT = {
  groups: [
    {
      id: '$1',
      name: 'wo\u202erk',
      tabs: [
        {
          id: '$1:2',
          name: ' build\u0007 ',
          panes: [
            { id: '%3', agent: { name: 'claude\u2066', status: 'blocked' } },
          ],
        },
      ],
    },
  ],
}

function windowClient(focus = vi.fn().mockResolvedValue(undefined)) {
  return { postMessage: vi.fn(), focus }
}

function click(data: unknown) {
  return { notification: { close: vi.fn(), data } }
}

describe('notify-sw.js', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('answers the ping with its version', async () => {
    const { dispatch } = loadWorker()
    const port = { postMessage: vi.fn() }
    await dispatch('message', {
      data: { type: 'termote-notify-ping' },
      ports: [port],
    })
    expect(port.postMessage).toHaveBeenCalledWith({
      version: NOTIFY_WORKER_VERSION,
    })
    await dispatch('message', { data: { type: 'SKIP_WAITING' }, ports: [port] })
    await dispatch('message', { data: null, ports: [] })
    await dispatch('message', {
      data: { type: 'termote-notify-ping' },
      ports: [],
    })
    expect(port.postMessage).toHaveBeenCalledTimes(1)
  })

  it('focuses an open window and sends it the link', async () => {
    const win = windowClient()
    const { clients, dispatch } = loadWorker([win])
    const event = click({ hash: '#/s/g/t/p' })
    await dispatch('notificationclick', event)
    expect(event.notification.close).toHaveBeenCalled()
    expect(win.postMessage).toHaveBeenCalledWith({
      type: 'termote-open',
      hash: '#/s/g/t/p',
      machine: '',
    })
    expect(win.focus).toHaveBeenCalled()
    expect(clients.openWindow).not.toHaveBeenCalled()
  })

  it('still sends the link when focus is refused', async () => {
    const win = windowClient(vi.fn().mockRejectedValue(new Error('denied')))
    const { dispatch } = loadWorker([win])
    await dispatch('notificationclick', click({ hash: '#/s/g/t' }))
    expect(win.postMessage).toHaveBeenCalled()
  })

  it('keeps the link for a page its message never reaches', async () => {
    const kept = new Map<string, Response>()
    const open = vi.fn(async () => ({
      put: async (url: string, res: Response) => kept.set(url, res),
    }))
    vi.stubGlobal('caches', { open })
    vi.spyOn(Date, 'now').mockReturnValue(1000)
    const win = windowClient()
    const { dispatch } = loadWorker([win])
    await dispatch('notificationclick', click({ hash: '#/s/g/t/p' }))
    expect(open).toHaveBeenCalledWith('termote-notify')
    expect(await kept.get('/__termote/pending-link')?.json()).toEqual({
      hash: '#/s/g/t/p',
      machine: '',
      at: 1000,
    })
    expect(win.postMessage).toHaveBeenCalled()
    // Nothing kept for anything but a pane link
    open.mockClear()
    await dispatch('notificationclick', click({ hash: 'https://evil.test' }))
    expect(open).not.toHaveBeenCalled()
  })

  it('never holds focus or a new window on keeping the link', async () => {
    let release = () => {}
    const put = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('caches', {
      open: () =>
        new Promise((r) => {
          release = () => r({ put })
        }),
    })
    const win = windowClient()
    const open = loadWorker([win])
    const clicked = open.dispatch(
      'notificationclick',
      click({ hash: '#/s/g/t' }),
    )
    await vi.waitFor(() => expect(win.focus).toHaveBeenCalled())
    // The message waits: the page that takes it drops the kept copy
    expect(win.postMessage).not.toHaveBeenCalled()
    release()
    await clicked
    expect(put).toHaveBeenCalled()
    expect(win.postMessage).toHaveBeenCalled()

    const closed = loadWorker()
    const opening = closed.dispatch(
      'notificationclick',
      click({ hash: '#/s/g/t' }),
    )
    await vi.waitFor(() =>
      expect(closed.clients.openWindow).toHaveBeenCalledWith('/#/s/g/t'),
    )
    release()
    await opening
  })

  it('still sends the link when it cannot be kept', async () => {
    vi.stubGlobal('caches', {
      open: () => Promise.reject(new Error('quota')),
    })
    const win = windowClient()
    const { dispatch } = loadWorker([win])
    await dispatch('notificationclick', click({ hash: '#/s/g/t/p' }))
    expect(win.postMessage).toHaveBeenCalled()
  })

  it('opens the app on the link when no window is open', async () => {
    const { clients, dispatch } = loadWorker()
    await dispatch('notificationclick', click({ hash: '#/s/g/t/p' }))
    expect(clients.openWindow).toHaveBeenCalledWith('/#/s/g/t/p')
  })

  it("opens a machine's pane on that machine", async () => {
    const machine = '0123456789abcdef'
    const { clients, dispatch } = loadWorker()
    await dispatch('notificationclick', click({ hash: '#/s/g/t/p', machine }))
    expect(clients.openWindow).toHaveBeenCalledWith(
      `/?machine=${machine}#/s/g/t/p`,
    )
    const win = windowClient()
    const open = loadWorker([win])
    await open.dispatch(
      'notificationclick',
      click({ hash: '#/s/g/t', machine }),
    )
    expect(win.postMessage).toHaveBeenCalledWith({
      type: 'termote-open',
      hash: '#/s/g/t',
      machine,
    })
    // Anything but a machine id is this server
    const bad = loadWorker()
    await bad.dispatch(
      'notificationclick',
      click({ hash: '#/s/g/t', machine: '../x' }),
    )
    expect(bad.clients.openWindow).toHaveBeenCalledWith('/#/s/g/t')
  })

  it('never follows anything but a pane link', async () => {
    const win = windowClient()
    const { dispatch } = loadWorker([win])
    await dispatch('notificationclick', click({ hash: 'https://evil.test' }))
    await dispatch('notificationclick', click(undefined))
    expect(win.postMessage).not.toHaveBeenCalled()
    expect(win.focus).toHaveBeenCalledTimes(2)
    const empty = loadWorker()
    await empty.dispatch('notificationclick', click({ hash: 42 }))
    expect(empty.clients.openWindow).toHaveBeenCalledWith('/')
  })

  describe('push', () => {
    afterEach(() => vi.unstubAllGlobals())

    it('shows the pane with names cleaned as the page cleans them', async () => {
      const calls = stubFetch({
        '/api/mux/snapshot?peek=1': { body: SNAPSHOT },
      })
      const { registration, dispatch } = loadWorker()
      await dispatch('push', pushData(EVENT))
      // The page's notification for the same event, from the same names.
      const page = notificationContent(
        { ...EVENT, kind: 'blocked', agentName: 'claude\u2066' },
        [{ id: '$1:2', name: ' build\u0007 ', icon: '', description: '' }],
        [{ id: '$1', name: 'wo\u202erk' }],
        tFor('en'),
      )
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
      expect(registration.showNotification).toHaveBeenCalledWith(
        page.title,
        page.options,
      )
      expect(page.options.body).toBe('claude · work / build')
      expect(calls[0].init?.credentials).toBe('same-origin')
      expect(calls[0].init?.signal).toBeInstanceOf(AbortSignal)
    })

    describe('hidden workspaces', () => {
      // Cache Storage holding the page's list as text (undefined: none)
      const keepHidden = (text?: string) =>
        vi.stubGlobal('caches', {
          match: vi.fn(async (url: string, opts?: { cacheName: string }) =>
            url === HIDDEN_URL &&
            opts?.cacheName === LOCALE_CACHE &&
            text !== undefined
              ? new Response(text)
              : undefined,
          ),
        })
      const body = async (event: object = EVENT, snapshot = SNAPSHOT) => {
        const machine = (event as { machineId?: string }).machineId
        stubFetch({
          [machine
            ? `/api/machines/${machine}/mux/snapshot?peek=1`
            : '/api/mux/snapshot?peek=1']: { body: snapshot },
        })
        const { registration, dispatch } = loadWorker()
        await dispatch('push', pushData(event))
        return registration.showNotification.mock.calls[0][1].body
      }

      it('leaves a hidden workspace out as the page does', async () => {
        // Names the key is built from as is: spaces around, invisible and
        // bidi characters, longer than a name is shown
        for (const name of [' work ', 'wo​rk', 'wo‮rk⁦', `${'w'.repeat(70)} `]) {
          const snapshot = structuredClone(SNAPSHOT)
          snapshot.groups[0].name = name
          keepHidden(JSON.stringify([hiddenKey('', name)]))
          const shown = await body(EVENT, snapshot)
          const page = notificationContent(
            { ...EVENT, kind: 'blocked', agentName: 'claude⁦' },
            [{ id: '$1:2', name: ' build\u0007 ', icon: '', description: '' }],
            [{ id: '$1', name }],
            tFor('en'),
            new Set(['$1']),
          )
          expect(shown, name).toBe(page.options.body)
          expect(shown, name).toBe('claude · build')
        }
      })

      it("leaves out a hidden checkout's linked worktree", async () => {
        const snapshot = {
          groups: [
            { id: '$1', name: 'repo', tabs: [] },
            {
              id: '$5',
              name: 'repo-fix',
              worktree: { linked: true, parent: '$1' },
              tabs: [
                {
                  id: '$5:1',
                  name: 'edit',
                  panes: [{ id: '%9', agent: { name: 'claude' } }],
                },
              ],
            },
          ],
        }
        const event = {
          groupId: '$5',
          tabId: '$5:1',
          paneId: '%9',
          kind: 'done',
        }
        keepHidden(JSON.stringify([hiddenKey('', 'repo')]))
        const shown = await body(event, snapshot as typeof SNAPSHOT)
        const page = notificationContent(
          { ...event, kind: 'done', agentName: 'claude' },
          [{ id: '$5:1', name: 'edit', icon: '', description: '' }],
          [
            { id: '$1', name: 'repo' },
            {
              id: '$5',
              name: 'repo-fix',
              worktree: { linked: true, parent: '$1' },
            },
          ],
          tFor('en'),
          hiddenGroupIds(
            [
              { id: '$1', name: 'repo' },
              {
                id: '$5',
                name: 'repo-fix',
                worktree: { linked: true, parent: '$1' },
              },
            ],
            [hiddenKey('', 'repo')],
            '',
          ),
        )
        expect(shown).toBe(page.options.body)
        expect(shown).toBe('claude · edit')
        // Another checkout hidden: the worktree keeps its name
        keepHidden(JSON.stringify([hiddenKey('', 'other')]))
        expect(await body(event, snapshot as typeof SNAPSHOT)).toBe(
          'claude · repo-fix / edit',
        )
      })

      it("hides by the push's machine", async () => {
        const machine = '0123456789abcdef'
        keepHidden(JSON.stringify([hiddenKey(machine, 'wo‮rk')]))
        expect(await body({ ...EVENT, machineId: machine })).toBe(
          'claude · build',
        )
        // The same name on this server is not hidden
        expect(await body()).toBe('claude · work / build')
      })

      it('shows every name without a list, or when storage is refused', async () => {
        keepHidden(undefined)
        expect(await body()).toBe('claude · work / build')
        keepHidden(JSON.stringify([hiddenKey('', 'other')]))
        expect(await body()).toBe('claude · work / build')
        vi.stubGlobal('caches', {
          match: async () => {
            throw new Error('denied')
          },
        })
        expect(await body()).toBe('claude · work / build')
      })

      it('shows no workspace name when the list cannot be read', async () => {
        keepHidden('{oops')
        expect(await body()).toBe('claude · build')
        keepHidden('{"a":1}')
        expect(await body()).toBe('claude · build')
      })
    })

    it("reads a machine's names through this server", async () => {
      const machine = '0123456789abcdef'
      const calls = stubFetch({
        [`/api/machines/${machine}/mux/snapshot?peek=1`]: { body: SNAPSHOT },
      })
      const { registration, dispatch } = loadWorker()
      await dispatch('push', pushData({ ...EVENT, machineId: machine }))
      expect(calls[0].url).toBe(`/api/machines/${machine}/mux/snapshot?peek=1`)
      const [, options] = registration.showNotification.mock.calls[0]
      expect(options.tag).toBe(`${machine}/%3`)
      expect(options.data).toEqual({ hash: '#/s/%241/%241%3A2/%253', machine })
      expect(options.body).toBe('claude · work / build')
    })

    it('names the pane by the name the user gave it, cleaned', async () => {
      const snapshot = (name?: string) => ({
        groups: [
          {
            id: 'g',
            name: 'work',
            tabs: [
              {
                id: 't',
                name: 'build',
                panes: [{ id: 'p', name, agent: { name: 'claude' } }],
              },
            ],
          },
        ],
      })
      for (const [name, body] of [
        ['api\u202e', 'api · work / build'],
        ['tests', 'tests · work / build'],
        [undefined, 'claude · work / build'],
        ['\u200b', 'claude · work / build'],
      ] as const) {
        stubFetch({ '/api/mux/snapshot?peek=1': { body: snapshot(name) } })
        const { registration, dispatch } = loadWorker()
        await dispatch(
          'push',
          pushData({ groupId: 'g', tabId: 't', paneId: 'p', kind: 'done' }),
        )
        expect(registration.showNotification.mock.calls[0][1].body).toBe(body)
      }
    })

    describe('a tab nobody named', () => {
      const EV = { groupId: 'g', tabId: 't', paneId: 'p', kind: 'done' }
      const pane = (
        title: string | undefined,
        agent: string | undefined = 'claude',
        more: Partial<MuxPane> = {},
      ): MuxPane => ({
        id: 'p',
        active: true,
        title,
        agent: { name: agent, status: 'done' },
        ...more,
      })
      const snapshotOf = (panes: MuxPane[], autoNamed?: boolean) =>
        ({
          groups: [
            {
              id: 'g',
              name: 'work',
              tabs: [{ id: 't', name: '6', active: true, autoNamed, panes }],
            },
          ],
        }) as unknown as MuxSnapshot
      const cwd = (dir: string) => ({ process: { name: 'x', cwd: dir } })

      // What the worker shows for a push, and what the page would for the
      // same snapshot
      const bodies = async (snap: MuxSnapshot, hidden: string[] = []) => {
        stubFetch({ '/api/mux/snapshot?peek=1': { body: snap } })
        vi.stubGlobal('caches', {
          match: async (url: string) =>
            url === HIDDEN_URL
              ? new Response(
                  JSON.stringify(hidden.map((n) => hiddenKey('', n))),
                )
              : undefined,
        })
        const { registration, dispatch } = loadWorker()
        await dispatch('push', pushData(EV))
        const { sessions, groups } = buildSessions(snap, {}, (k) => k)
        const page = notificationContent(
          {
            ...EV,
            kind: 'done',
            agentName: snap.groups[0].tabs[0].panes.find((p) => p.id === 'p')
              ?.agent?.name,
          },
          sessions,
          groups,
          tFor('en'),
          hiddenGroupIds(
            groups,
            hidden.map((n) => hiddenKey('', n)),
            '',
          ),
        )
        return {
          worker: registration.showNotification.mock.calls[0][1].body,
          page: page.options.body,
        }
      }

      const long = 'Investigate why the upload retries forever on slow links'
      it.each<[string, MuxPane[], string]>([
        [
          'a Claude Code topic',
          [pane('✳ Fix  the\tlogin bug')],
          'Fix the login bug',
        ],
        [
          'a Codex thread',
          [pane('⠋ Add a retry | acme', 'codex')],
          'Add a retry',
        ],
        ['a title in another script', [pane('修复登录错误')], '修复登录错误'],
        [
          'hidden characters',
          [pane('Fix the\u202e login\u200b bug')],
          'Fix the login bug',
        ],
        ['only hidden characters', [pane('\u202e\u2066')], '6'],
        ['a long title', [pane(long)], 'Investigate why the upload…'],
        [
          'a long word',
          [pane(`ab ${'c'.repeat(40)}`)],
          `ab ${'c'.repeat(28)}…`,
        ],
        ['long CJK', [pane('修'.repeat(40))], `${'修'.repeat(31)}…`],
        [
          'a title that just fits',
          [pane(`a ${'x'.repeat(30)}`)],
          `a ${'x'.repeat(30)}`,
        ],
        ['no title', [pane(undefined)], '6'],
        ['a spinner only', [pane('✳ ')], '6'],
        ['the idle title', [pane('✳ Claude Code')], '6'],
        ["Codex's own name", [pane('Codex', 'codex')], '6'],
        ['a command line', [pane('claude --resume abc')], '6'],
        ['a hostname', [pane('devbox.local')], '6'],
        ['a path', [pane('/srv/my proj')], '6'],
        ['a home path', [pane('~/my proj')], '6'],
        ['a relative path', [pane('../my proj')], '6'],
        ['a Windows path', [pane('C:\\my proj')], '6'],
        ["a shell's title", [pane('me@box: ~/my proj')], '6'],
        ['the folder', [pane('Acme  API', 'claude', cwd('/x/acme api/'))], '6'],
        [
          'the folder on Windows',
          [pane('acme api', 'claude', cwd('C:\\x\\acme api'))],
          '6',
        ],
        [
          'more than the folder',
          [pane('acme api docs', 'claude', cwd('/x/acme api'))],
          'acme api docs',
        ],
        ['another agent', [pane('Fix the login bug', 'opencode')], '6'],
        [
          'the active pane first',
          [
            pane('Write the docs', 'claude', { active: false }),
            pane('Fix the bug', 'claude', { id: 'q' }),
          ],
          'Fix the bug',
        ],
        [
          'another pane when the active one has none',
          [
            pane('Write the docs', 'claude', { active: false }),
            { id: 'q', active: true, title: 'a shell of mine' },
          ],
          'Write the docs',
        ],
      ])('is named as on the page: %s', async (_, panes, name) => {
        const agent = panes[0].agent?.name
        const got = await bodies(snapshotOf(panes, true))
        expect(got.worker).toBe(got.page)
        expect(got.worker).toBe(`${agent} · work / ${name}`)
      })

      // The desktop app's copy is held to the same cases
      // (desktop/internal/core/tab_name_test.go).
      it.each(autoNameCases)('shared case: $name', async ({ tab, want }) => {
        const snap = snapshotOf(
          tab.panes as unknown as MuxPane[],
          (tab as Partial<MuxTab>).autoNamed,
        )
        const got = await bodies(snap)
        expect(got.worker).toBe(got.page)
        expect(got.worker.endsWith(` · work / ${cleanName(want) || '6'}`)).toBe(
          true,
        )
      })

      it('counts code points without Intl.Segmenter, as the page does', async () => {
        vi.stubGlobal('Intl', { ...Intl, Segmenter: undefined })
        const got = await bodies(
          snapshotOf([pane(`x${'😀'.repeat(40)}`)], true),
        )
        expect(got.worker).toBe(got.page)
        expect(got.worker).toBe(`claude · work / x${'😀'.repeat(30)}…`)
      })

      it('keeps the name the user gave, or an older server says nothing of', async () => {
        for (const named of [false, undefined]) {
          const got = await bodies(
            snapshotOf([pane('Fix the login bug')], named),
          )
          expect(got.worker).toBe(got.page)
          expect(got.worker).toBe('claude · work / 6')
        }
      })

      it('never shows the title of a hidden workspace', async () => {
        const snap = snapshotOf([pane('Fix the login bug')], true)
        const got = await bodies(snap, ['work'])
        expect(got.worker).toBe(got.page)
        expect(got.worker).toBe('claude · 6')
        // Nor when the list of hidden ones cannot be read
        stubFetch({ '/api/mux/snapshot?peek=1': { body: snap } })
        vi.stubGlobal('caches', {
          match: async (url: string) =>
            url === HIDDEN_URL ? new Response('{oops') : undefined,
        })
        const { registration, dispatch } = loadWorker()
        await dispatch('push', pushData(EV))
        expect(registration.showNotification.mock.calls[0][1].body).toBe(
          'claude · 6',
        )
      })

      it('never sends the title of a hidden workspace to the banner', async () => {
        const snap = snapshotOf([pane('Fix the login bug')], true)
        stubFetch({ '/api/mux/snapshot?peek=1': { body: snap } })
        vi.stubGlobal('caches', {
          match: async (url: string) =>
            url === HIDDEN_URL
              ? new Response(JSON.stringify([hiddenKey('', 'work')]))
              : undefined,
        })
        const postMessage = vi.fn((_: unknown, ports: MessagePort[]) =>
          ports[0].postMessage({ shown: true }),
        )
        const { dispatch } = loadWorker([
          { visibilityState: 'visible', focused: true, postMessage },
        ])
        await dispatch('push', pushData(EV))
        expect(postMessage).toHaveBeenCalledTimes(1)
        expect(JSON.stringify(postMessage.mock.calls[0][0])).not.toContain(
          'login',
        )
      })
    })

    it('cleans names exactly as cleanName does', async () => {
      const vector = [
        'a\u0000b\u001fc\u007fd\u0085e\u009ff',
        '\u200eleft\u200f \u202aemb\u202b\u202c\u202d\u202e',
        '\u2066iso\u2067\u2068\u2069\u061c',
        'zero\u200bwidth\u2060\ufeff 👩\u200d💻 \u200c',
        'soft\u00ad\u2028sep\u2029\u2061\u180e\u115f\u3164\uffa0\ufffa\u{e0041}\u{e007f} \u182e\u180b \u845b\u{e0100}',
        `  ${'😀'.repeat(70)}  `,
        'plain name',
      ]
      for (const name of vector) {
        stubFetch({
          '/api/mux/snapshot?peek=1': {
            body: {
              groups: [
                {
                  id: 'g',
                  name,
                  tabs: [{ id: 't', name: 'x', panes: [{ id: 'p' }] }],
                },
              ],
            },
          },
        })
        const { registration, dispatch } = loadWorker()
        await dispatch(
          'push',
          pushData({ groupId: 'g', tabId: 't', paneId: 'p', kind: 'done' }),
        )
        const [title, options] = registration.showNotification.mock.calls[0]
        expect(title).toBe('Agent finished')
        expect(options.body).toBe(
          [cleanName(name), 'x']
            .filter(Boolean)
            .join(' / ')
            .replace(/^/, 'Agent · '),
        )
      }
    })

    it('falls back to no names when the snapshot cannot be read', async () => {
      for (const [routes, body] of [
        // Offline, signed out: no names at all
        [{}, undefined],
        [{ '/api/mux/snapshot?peek=1': { status: 401 } }, undefined],
        // The pane is gone from the snapshot: the agent's generic name
        [{ '/api/mux/snapshot?peek=1': { body: {} } }, 'Agent'],
      ] as const) {
        stubFetch(routes)
        const { registration, dispatch } = loadWorker()
        await dispatch('push', pushData({ ...EVENT, kind: 'done' }))
        expect(registration.showNotification).toHaveBeenCalledTimes(1)
        const [title, options] = registration.showNotification.mock.calls[0]
        expect(title).toBe('Agent finished')
        expect(options).toMatchObject({
          tag: '%3',
          renotify: true,
          data: { hash: '#/s/%241/%241%3A2/%253' },
        })
        expect(options.body).toBe(body)
      }
    })

    it('shows a generic notification for anything malformed', async () => {
      stubFetch({ '/api/mux/snapshot?peek=1': { body: SNAPSHOT } })
      for (const data of [
        pushData('not json'),
        pushData(null),
        pushData({ ...EVENT, kind: 'other' }),
        pushData({ ...EVENT, kind: 'toString' }),
        pushData({ ...EVENT, paneId: 3 }),
        pushData({ ...EVENT, groupId: '' }),
        { data: null },
      ]) {
        const { registration, dispatch } = loadWorker()
        await dispatch('push', data)
        expect(registration.showNotification).toHaveBeenCalledTimes(1)
        expect(registration.showNotification).toHaveBeenCalledWith('Termote', {
          body: 'An agent may need you',
          icon: '/pwa-192x192.png',
          badge: '/badge-96x96.png',
        })
      }
    })

    describe("in the app's language", () => {
      // Cache Storage as the page leaves it: the locale kept, or nothing
      const keep = (locale?: string) => {
        const match = vi.fn(
          async (url: string, opts?: MultiCacheQueryOptions) =>
            locale !== undefined &&
            url === LOCALE_URL &&
            opts?.cacheName === LOCALE_CACHE
              ? new Response(locale)
              : undefined,
        )
        vi.stubGlobal('caches', { match })
        return match
      }
      // What the worker shows for an event with names, for one without, and
      // for a malformed push
      const shown = async (script = source) => {
        const words = []
        for (const [routes, data] of [
          [{ '/api/mux/snapshot?peek=1': { body: SNAPSHOT } }, EVENT],
          [
            { '/api/mux/snapshot?peek=1': { body: {} } },
            { ...EVENT, kind: 'done' },
          ],
          [{}, 'not json'],
        ] as const) {
          stubFetch(routes)
          const { registration, dispatch } = loadWorker([], undefined, script)
          await dispatch('push', pushData(data))
          const [title, options] = registration.showNotification.mock.calls[0]
          words.push([title, options.body])
        }
        return words
      }

      it.each(LOCALES)(
        'words a push in %s, as the page words its own',
        async (locale) => {
          keep(locale)
          const t = tFor(locale)
          expect(await shown()).toEqual([
            [t('dialogs.notify.blocked'), 'claude · work / build'],
            [t('dialogs.notify.done'), t('dialogs.notify.agent')],
            ['Termote', t('dialogs.notify.fallback')],
          ])
        },
      )

      it('speaks Vietnamese when the page kept vi', async () => {
        const match = keep('vi')
        expect(await shown()).toEqual([
          ['Agent cần bạn', 'claude · work / build'],
          ['Agent đã xong', 'Agent'],
          ['Termote', 'Có thể một agent đang cần bạn'],
        ])
        expect(match).toHaveBeenCalledWith('/__locale', {
          cacheName: 'termote-prefs',
        })
      })

      it('speaks Simplified Chinese, though it is not offered, as the page words it', async () => {
        keep('zh-CN')
        const words = await shown()
        expect(words).toEqual([
          [zhDialogs['dialogs.notify.blocked'], 'claude · work / build'],
          [zhDialogs['dialogs.notify.done'], zhDialogs['dialogs.notify.agent']],
          ['Termote', zhDialogs['dialogs.notify.fallback']],
        ])
      })

      it('has words for every offered language', () => {
        // It may have more: one that is not offered yet
        const table = source.match(/\n {2}const TEXT = (\{[\s\S]*?\n {2}\})\n/)
        const text = new Function(`return ${table?.[1]}`)()
        expect(Object.keys(text)).toEqual(expect.arrayContaining([...LOCALES]))
        expect(Object.keys(text.vi).sort()).toEqual(Object.keys(text.en).sort())
        for (const words of Object.values<Record<string, string>>(text))
          for (const [key, word] of Object.entries(words)) {
            expect(Object.keys(text.en)).toContain(key)
            expect(word.trim(), key).not.toBe('')
          }
      })

      it('shows English for a word its language lacks or has empty', async () => {
        const script = source.replace(
          '\n    vi: {\n',
          "\n    xx: { blocked: 'XX blocked', done: ' ' },\n    vi: {\n",
        )
        expect(script).not.toBe(source)
        keep('xx')
        expect(await shown(script)).toEqual([
          ['XX blocked', 'claude · work / build'],
          ['Agent finished', 'Agent'],
          ['Termote', 'An agent may need you'],
        ])
      })

      it('speaks English when no language was kept, or it cannot be read', async () => {
        const english = [
          ['Agent needs you', 'claude · work / build'],
          ['Agent finished', 'Agent'],
          ['Termote', 'An agent may need you'],
        ]
        keep()
        expect(await shown()).toEqual(english)
        // One this worker does not speak, or a name of the object's own
        keep('fr')
        expect(await shown()).toEqual(english)
        keep('toString')
        expect(await shown()).toEqual(english)
        vi.stubGlobal('caches', {
          match: vi.fn().mockRejectedValue(new Error('denied')),
        })
        expect(await shown()).toEqual(english)
        vi.stubGlobal('caches', undefined)
        expect(await shown()).toEqual(english)
      })
    })
  })

  describe('the banner of the window on screen', () => {
    afterEach(() => {
      vi.unstubAllGlobals()
      vi.useRealTimers()
    })

    // A window of the app that answers termote-banner with reply (none:
    // it never answers)
    function screenWindow(
      reply?: object,
      on = { visibilityState: 'visible', focused: true },
    ) {
      const asked: unknown[] = []
      return {
        asked,
        win: {
          ...on,
          focus: vi.fn(),
          postMessage: vi.fn((data: unknown, ports: MessagePort[]) => {
            asked.push(data)
            if (reply) ports[0].postMessage(reply)
          }),
        },
      }
    }
    const routes = { '/api/mux/snapshot?peek=1': { body: SNAPSHOT } }

    it('asks it with the names the notification would show', async () => {
      stubFetch(routes)
      const { asked, win } = screenWindow({ shown: true })
      const { registration, dispatch } = loadWorker([win])
      await dispatch('push', pushData(EVENT))
      expect(asked).toEqual([
        {
          type: 'termote-banner',
          kind: 'blocked',
          title: 'Agent needs you',
          body: 'claude · work / build',
          agent: 'claude',
          hash: '#/s/%241/%241%3A2/%253',
          machine: '',
        },
      ])
      // Shown there: no notification
      expect(registration.showNotification).not.toHaveBeenCalled()
    })

    it('shows no notification for a pane the window wants none for', async () => {
      stubFetch(routes)
      const { win } = screenWindow({ shown: false, quiet: true })
      const { registration, dispatch } = loadWorker([win])
      await dispatch('push', pushData(EVENT))
      expect(registration.showNotification).not.toHaveBeenCalled()
    })

    it('notifies when the window could not show it', async () => {
      stubFetch(routes)
      const { win } = screenWindow({ shown: false })
      const { registration, dispatch } = loadWorker([win])
      await dispatch('push', pushData(EVENT))
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
    })

    it('notifies when no window answers in time', async () => {
      stubFetch(routes)
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      const { win } = screenWindow()
      const { registration, dispatch } = loadWorker([win])
      const done = dispatch('push', pushData(EVENT))
      await vi.advanceTimersByTimeAsync(999)
      expect(registration.showNotification).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(1)
      await done
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
    })

    it('asks no window that is hidden or not focused', async () => {
      stubFetch(routes)
      const hidden = screenWindow(
        { shown: true },
        { visibilityState: 'hidden', focused: false },
      )
      const unfocused = screenWindow(
        { shown: true },
        { visibilityState: 'visible', focused: false },
      )
      const { registration, dispatch } = loadWorker([hidden.win, unfocused.win])
      await dispatch('push', pushData(EVENT))
      expect(hidden.asked).toEqual([])
      expect(unfocused.asked).toEqual([])
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
    })

    it("always notifies through Apple's push service", async () => {
      stubFetch(routes)
      const { win } = screenWindow({ shown: true })
      const { registration, dispatch } = loadWorker([win])
      registration.pushManager.getSubscription.mockResolvedValue({
        endpoint: 'https://web.push.apple.com/QGx',
      })
      await dispatch('push', pushData(EVENT))
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
    })

    it('asks only for a pane: other pushes notify as before', async () => {
      stubFetch(routes)
      vi.stubGlobal('caches', { match: vi.fn(async () => undefined) })
      const { asked, win } = screenWindow({ shown: true })
      const { registration, dispatch } = loadWorker([win])
      await dispatch('push', pushData({ kind: 'settings' }))
      expect(asked).toEqual([])
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
    })
  })

  describe('pushsubscriptionchange', () => {
    afterEach(() => vi.unstubAllGlobals())

    it('forgets the old subscription and posts a new one', async () => {
      const calls = stubFetch({
        '/api/mux/push/subscribe': { body: { ok: true } },
        '/api/mux/push/key': { body: { publicKey: 'AQID' } },
      })
      const { registration, dispatch } = loadWorker()
      await dispatch('pushsubscriptionchange', {
        oldSubscription: { endpoint: 'https://e/old' },
      })
      expect(registration.pushManager.subscribe).toHaveBeenCalledWith({
        userVisibleOnly: true,
        applicationServerKey: new Uint8Array([1, 2, 3]),
      })
      expect(calls.map((c) => [c.url, c.init?.method, c.init?.body])).toEqual([
        [
          '/api/mux/push/subscribe',
          'DELETE',
          JSON.stringify({ endpoint: 'https://e/old' }),
        ],
        ['/api/mux/push/key', undefined, undefined],
        [
          '/api/mux/push/subscribe',
          'POST',
          JSON.stringify({
            endpoint: 'https://e/new',
            keys: { p256dh: 'P', auth: 'A' },
          }),
        ],
      ])
      expect(calls[2].init?.headers).toEqual({
        'Content-Type': 'application/json',
      })
    })

    it("sends the device's kept choice of finished turns", async () => {
      const posted = async (kept: string | undefined) => {
        const calls = stubFetch({
          '/api/mux/push/subscribe': { body: { ok: true } },
          '/api/mux/push/key': { body: { publicKey: 'AQID' } },
        })
        const match = vi.fn(
          async (url: string, opts?: { cacheName: string }) =>
            url === '/__notify-done' &&
            opts?.cacheName === 'termote-prefs' &&
            kept !== undefined
              ? new Response(kept)
              : undefined,
        )
        vi.stubGlobal('caches', { match })
        await loadWorker().dispatch('pushsubscriptionchange', {})
        const post = calls.find((c) => c.init?.method === 'POST')
        return JSON.parse(String(post?.init?.body)).doneMode
      }
      expect(await posted('long')).toBe('long')
      expect(await posted('off')).toBe('off')
      // None kept, or one the worker does not know: the server keeps its own
      expect(await posted(undefined)).toBeUndefined()
      expect(await posted('LONG')).toBeUndefined()
      vi.stubGlobal('caches', {
        match: vi.fn().mockRejectedValue(new Error('refused')),
      })
      const calls = stubFetch({
        '/api/mux/push/subscribe': { body: { ok: true } },
        '/api/mux/push/key': { body: { publicKey: 'AQID' } },
      })
      await loadWorker().dispatch('pushsubscriptionchange', {})
      expect(calls.at(-1)?.init?.body).toBe(
        JSON.stringify({
          endpoint: 'https://e/new',
          keys: { p256dh: 'P', auth: 'A' },
        }),
      )
    })

    it('leaves a failure to the page', async () => {
      // No old subscription, the key unavailable
      let calls = stubFetch({ '/api/mux/push/key': { status: 503 } })
      let w = loadWorker()
      await w.dispatch('pushsubscriptionchange', {})
      expect(w.registration.pushManager.subscribe).not.toHaveBeenCalled()
      expect(calls).toHaveLength(1)
      // Offline: the delete and the key read both fail
      calls = stubFetch({})
      w = loadWorker()
      await w.dispatch('pushsubscriptionchange', {
        oldSubscription: { endpoint: 'https://e/old' },
      })
      expect(calls).toHaveLength(2)
      // A key with characters base64url maps
      stubFetch({ '/api/mux/push/key': { body: { publicKey: '-_8' } } })
      w = loadWorker()
      await w.dispatch('pushsubscriptionchange', { oldSubscription: null })
      expect(
        w.registration.pushManager.subscribe.mock.calls[0][0]
          .applicationServerKey,
      ).toEqual(new Uint8Array([251, 255]))
    })
  })
})

// The Badging API of a worker's navigator, recording each call
function badgeNav(fail = false) {
  return {
    setAppBadge: vi.fn(async (_n: number) => {
      if (fail) throw new Error('refused')
    }),
    clearAppBadge: vi.fn(async () => {
      if (fail) throw new Error('refused')
    }),
  }
}

const SNAP_URL = '/api/mux/snapshot?peek=1'

describe('notify-sw.js app badge', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('counts the snapshot as the page does, payload unchanged', async () => {
    stubFetch({ [SNAP_URL]: { body: badgeFixture.snapshot } })
    const nav = badgeNav()
    // A window open but hidden does not set it
    const { registration, dispatch } = loadWorker(
      [{ visibilityState: 'hidden' }],
      nav,
    )
    await dispatch('push', pushData(EVENT))
    expect(nav.setAppBadge).toHaveBeenCalledWith(badgeFixture.expected)
    expect(registration.showNotification).toHaveBeenCalledTimes(1)
  })

  it('clears it at 0 and when signed out or revoked', async () => {
    for (const route of [
      { body: { groups: [] } },
      { status: 401 },
      { status: 403 },
    ]) {
      stubFetch({ [SNAP_URL]: route })
      const nav = badgeNav()
      const { registration, dispatch } = loadWorker([], nav)
      await dispatch('push', pushData(EVENT))
      expect(nav.clearAppBadge).toHaveBeenCalledTimes(1)
      expect(nav.setAppBadge).not.toHaveBeenCalled()
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
    }
  })

  it('keeps the last count offline or on a failed read', async () => {
    const failed: Record<string, { status: number }>[] = [
      {},
      { [SNAP_URL]: { status: 500 } },
    ]
    for (const routes of failed) {
      stubFetch(routes)
      const nav = badgeNav()
      const { dispatch } = loadWorker([], nav)
      await dispatch('push', pushData(EVENT))
      expect(nav.setAppBadge).not.toHaveBeenCalled()
      expect(nav.clearAppBadge).not.toHaveBeenCalled()
    }
  })

  it('leaves it to a page on screen', async () => {
    stubFetch({ [SNAP_URL]: { body: SNAPSHOT } })
    const nav = badgeNav()
    const { dispatch } = loadWorker([{ visibilityState: 'visible' }], nav)
    await dispatch('push', pushData(EVENT))
    expect(nav.setAppBadge).not.toHaveBeenCalled()
    expect(nav.clearAppBadge).not.toHaveBeenCalled()
  })

  it('follows the setting, on when it cannot be read', async () => {
    stubFetch({ [SNAP_URL]: { body: SNAPSHOT } })
    for (const [kept, on] of [
      ['0', false],
      ['1', true],
      [null, true],
    ] as const) {
      const match = vi.fn(async (url: string, opts?: { cacheName: string }) =>
        url === '/__badge' && opts?.cacheName === 'termote-prefs' && kept
          ? new Response(kept)
          : undefined,
      )
      vi.stubGlobal('caches', { match })
      const nav = badgeNav()
      const { dispatch } = loadWorker([], nav)
      await dispatch('push', pushData(EVENT))
      if (on) expect(nav.setAppBadge).toHaveBeenCalledWith(1)
      else expect(nav.clearAppBadge).toHaveBeenCalled()
    }
    vi.stubGlobal('caches', {
      match: async () => {
        throw new Error('denied')
      },
    })
    const nav = badgeNav()
    const { dispatch } = loadWorker([], nav)
    await dispatch('push', pushData(EVENT))
    expect(nav.setAppBadge).toHaveBeenCalledWith(1)
  })

  it('still notifies without the API, or when it is refused', async () => {
    stubFetch({ [SNAP_URL]: { body: SNAPSHOT } })
    for (const nav of [undefined, {}, badgeNav(true)]) {
      const { registration, dispatch } = loadWorker([], nav)
      await dispatch('push', pushData(EVENT))
      expect(registration.showNotification).toHaveBeenCalledTimes(1)
    }
  })

  it('reads nothing for a malformed push', async () => {
    const calls = stubFetch({ [SNAP_URL]: { body: SNAPSHOT } })
    const nav = badgeNav()
    const { dispatch } = loadWorker([], nav)
    await dispatch('push', pushData('not json'))
    expect(calls).toHaveLength(0)
    expect(nav.setAppBadge).not.toHaveBeenCalled()
  })
})

describe('notify-sw.js settings proposals', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  const keep = (locale?: string) =>
    vi.stubGlobal('caches', {
      match: vi.fn(async () =>
        locale === undefined ? undefined : new Response(locale),
      ),
    })

  it.each(LOCALES)(
    'shows a settings push in %s, with no value and no snapshot read',
    async (locale) => {
      keep(locale)
      const calls = stubFetch({})
      const { registration, dispatch } = loadWorker()
      await dispatch('push', pushData({ kind: 'settings' }))
      expect(registration.showNotification).toHaveBeenCalledWith(
        tFor(locale)('dialogs.notify.settings'),
        {
          tag: 'termote-settings',
          renotify: true,
          icon: '/pwa-192x192.png',
          badge: '/badge-96x96.png',
          data: { settings: true },
        },
      )
      expect(calls).toEqual([])
    },
  )

  it("opens this server's page, never a machine's", async () => {
    const machine = {
      url: 'https://h/?machine=0123456789abcdef',
      focus: vi.fn(),
    }
    const broken = { url: 'not a url', focus: vi.fn() }
    const own = {
      url: 'https://h/#/s/g/t',
      focus: vi.fn().mockRejectedValue(new Error('not allowed')),
    }
    const w = loadWorker([machine, broken, own])
    await w.dispatch('notificationclick', click({ settings: true }))
    expect(own.focus).toHaveBeenCalled()
    expect(machine.focus).not.toHaveBeenCalled()
    expect(w.clients.openWindow).not.toHaveBeenCalled()

    const none = loadWorker([machine])
    await none.dispatch('notificationclick', click({ settings: true }))
    expect(none.clients.openWindow).toHaveBeenCalledWith('/')
  })
})

describe('notify-sw.js worktree setup proposals', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it.each(LOCALES)(
    'shows a worktree setup push in %s, with no command and no read',
    async (locale) => {
      vi.stubGlobal('caches', {
        match: vi.fn(async () => new Response(locale)),
      })
      const calls = stubFetch({})
      const { registration, dispatch } = loadWorker()
      await dispatch('push', pushData({ kind: 'worktree-setup' }))
      expect(registration.showNotification).toHaveBeenCalledWith(
        tFor(locale)('dialogs.notify.worktreeSetup'),
        {
          tag: 'termote-worktree-setup',
          renotify: true,
          icon: '/pwa-192x192.png',
          badge: '/badge-96x96.png',
          data: { worktreeSetup: true },
        },
      )
      expect(calls).toEqual([])
    },
  )

  it("opens this server's page on a click, never a machine's", async () => {
    const machine = {
      url: 'https://h/?machine=0123456789abcdef',
      focus: vi.fn(),
    }
    const own = { url: 'https://h/', focus: vi.fn().mockResolvedValue({}) }
    const w = loadWorker([machine, own])
    await w.dispatch('notificationclick', click({ worktreeSetup: true }))
    expect(own.focus).toHaveBeenCalled()
    expect(machine.focus).not.toHaveBeenCalled()
  })

  it('tells a push of another kind, or none, as before', async () => {
    vi.stubGlobal('caches', { match: vi.fn(async () => undefined) })
    stubFetch({})
    const { registration, dispatch } = loadWorker()
    await dispatch('push', pushData({ kind: 7 }))
    await dispatch('push', {
      data: {
        json: () => {
          throw new Error('x')
        },
      },
    })
    for (const call of registration.showNotification.mock.calls)
      expect(call[0]).toBe('Termote')
  })
})

describe('notify-sw.js job reviews', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  const JOBS_URL = '/api/mux/jobs?all=1'
  const SNAPSHOT_URL = '/api/mux/snapshot?peek=1'
  const ID = '0123456789abcdef'
  // Cache Storage holding the page's language and its hidden workspaces'
  // list as text (undefined: none)
  const keep = (locale?: string, hidden?: string) =>
    vi.stubGlobal('caches', {
      match: vi.fn(async (url: string) => {
        const text =
          url === LOCALE_URL ? locale : url === HIDDEN_URL ? hidden : undefined
        return text === undefined ? undefined : new Response(text)
      }),
      open: vi.fn(async () => ({ put: vi.fn() })),
    })
  const options = (body: string) => ({
    body,
    tag: `termote-job-${ID}`,
    renotify: true,
    icon: '/pwa-192x192.png',
    badge: '/badge-96x96.png',
    data: { job: ID },
  })

  it.each(LOCALES)(
    "shows the job's title in %s, read with the device's credentials",
    async (locale) => {
      keep(locale)
      const calls = stubFetch({
        [JOBS_URL]: {
          body: {
            jobs: [
              { id: 'ffffffffffffffff', title: 'other' },
              { id: ID, title: ' Fix\u202e the login\u0007 ' },
            ],
          },
        },
      })
      const { registration, dispatch } = loadWorker()
      await dispatch('push', pushData({ kind: 'job_review', jobId: ID }))
      expect(registration.showNotification).toHaveBeenCalledWith(
        tFor(locale)('dialogs.notify.jobReview'),
        options('Fix the login'),
      )
      expect(calls).toHaveLength(1)
      expect(calls[0].init?.credentials).toBe('same-origin')
    },
  )

  it.each(LOCALES)(
    'says a job waits in %s when its title cannot be read',
    async (locale) => {
      keep(locale)
      const t = tFor(locale)
      const fallback = options(t('dialogs.notify.jobFallback'))
      const routes: Record<string, { status?: number; body?: unknown }>[] = [
        {},
        { [JOBS_URL]: { status: 403 } },
        { [JOBS_URL]: { body: { jobs: 'none' } } },
        { [JOBS_URL]: { body: { jobs: [null, { id: ID }] } } },
        { [JOBS_URL]: { body: { jobs: [] } } },
      ]
      for (const r of routes) {
        stubFetch(r)
        const { registration, dispatch } = loadWorker()
        await dispatch('push', pushData({ kind: 'job_review', jobId: ID }))
        expect(registration.showNotification).toHaveBeenCalledWith(
          t('dialogs.notify.jobReview'),
          fallback,
        )
      }
    },
  )

  it.each(LOCALES)(
    "says in %s that a job's checks failed, or that it merged",
    async (locale) => {
      keep(locale)
      const t = tFor(locale)
      for (const [kind, head] of [
        ['job_ci_failed', t('dialogs.notify.jobCIFailed')],
        ['job_merged', t('dialogs.notify.jobMerged')],
        ['job_pr_review', t('dialogs.notify.jobPRReview')],
        ['job_dispatch_failed', t('dialogs.notify.jobDispatchFailed')],
        ['job_check', t('dialogs.notify.jobCheck')],
      ]) {
        stubFetch({
          [JOBS_URL]: { body: { jobs: [{ id: ID, title: 'Fix' }] } },
        })
        let w = loadWorker()
        await w.dispatch('push', pushData({ kind, jobId: ID }))
        expect(w.registration.showNotification).toHaveBeenCalledWith(
          head,
          options('Fix'),
        )
        stubFetch({})
        w = loadWorker()
        await w.dispatch('push', pushData({ kind, jobId: ID }))
        expect(w.registration.showNotification).toHaveBeenCalledWith(
          head,
          options(t('dialogs.notify.jobOther')),
        )
      }
    },
  )

  describe('of a hidden workspace', () => {
    const WORKSPACES = {
      groups: [
        { id: '$1', name: ' work ' },
        { id: '$2', name: 'other' },
        {
          id: '$5',
          name: 'work-fix',
          worktree: { linked: true, parent: '$1' },
        },
      ],
    }
    // The body shown for a job of kind in workspace (the job's fields), with
    // the hidden list and the snapshot given (null: it cannot be read)
    const body = async (
      job: Record<string, unknown>,
      hidden: string | undefined,
      snapshot: unknown = WORKSPACES,
      kind = 'job_review',
    ) => {
      keep('en', hidden)
      const routes: Record<string, { status?: number; body?: unknown }> = {
        [JOBS_URL]: { body: { jobs: [{ id: ID, title: 'Fix', ...job }] } },
      }
      if (snapshot !== null) routes[SNAPSHOT_URL] = { body: snapshot }
      const calls = stubFetch(routes)
      const { registration, dispatch } = loadWorker()
      await dispatch('push', pushData({ kind, jobId: ID }))
      const [head, options] = registration.showNotification.mock.calls[0]
      return { head, body: options.body, calls }
    }
    const t = tFor('en')
    const listed = JSON.stringify([hiddenKey('', 'work')])

    it('shows the heading with the generic text, as the page leaves it out', async () => {
      for (const job of [
        { workspace: '$1' },
        // Found again under another id
        { workspace: '$9', workspaceNow: '$1' },
        // A linked worktree of the hidden checkout
        { workspace: '$5' },
      ]) {
        const shown = await body(job, listed)
        expect(shown.head, JSON.stringify(job)).toBe(
          t('dialogs.notify.jobReview'),
        )
        expect(shown.body, JSON.stringify(job)).toBe(
          t('dialogs.notify.jobFallback'),
        )
        // The page hides the same workspace
        const ids = hiddenGroupIds(
          WORKSPACES.groups,
          [hiddenKey('', 'work')],
          '',
        )
        expect(ids.has(String(job.workspaceNow ?? job.workspace))).toBe(true)
      }
      for (const kind of [
        'job_ci_failed',
        'job_merged',
        'job_pr_review',
        'job_dispatch_failed',
      ]) {
        expect(
          (await body({ workspace: '$1' }, listed, WORKSPACES, kind)).body,
        ).toBe(t('dialogs.notify.jobOther'))
      }
    })

    it('names the job of a workspace not hidden, or of none', async () => {
      expect((await body({ workspace: '$2' }, listed)).body).toBe('Fix')
      // Not listed any more: not hidden, as on the page
      expect((await body({ workspace: '$7' }, listed)).body).toBe('Fix')
      // Hidden on a machine, not on this server
      const machine = JSON.stringify([hiddenKey('0123456789abcdef', 'work')])
      expect((await body({ workspace: '$1' }, machine)).body).toBe('Fix')
      // No workspace: named even when the list cannot be read
      expect((await body({}, '{oops')).body).toBe('Fix')
    })

    it('reads no workspace without a hidden list', async () => {
      for (const hidden of [undefined, '[]']) {
        const shown = await body({ workspace: '$1' }, hidden)
        expect(shown.body).toBe('Fix')
        expect(shown.calls.map((c) => c.url)).toEqual([JOBS_URL])
      }
    })

    it('names no job when the list or the workspaces cannot be read', async () => {
      const fallback = t('dialogs.notify.jobFallback')
      expect((await body({ workspace: '$2' }, '{oops')).body).toBe(fallback)
      expect((await body({ workspace: '$2' }, '{"a":1}')).body).toBe(fallback)
      expect((await body({ workspace: '$2' }, listed, null)).body).toBe(
        fallback,
      )
      const denied = await body({ workspace: '$2' }, listed, null)
      expect(denied.calls.map((c) => c.url)).toEqual([JOBS_URL, SNAPSHOT_URL])
      expect(denied.calls[1].init?.credentials).toBe('same-origin')
    })
  })

  it("takes no id but the server's, and reads nothing for one", async () => {
    keep('en')
    const calls = stubFetch({})
    for (const jobId of ['../x', 'ABCDEF0123456789', 7, '']) {
      const { registration, dispatch } = loadWorker()
      await dispatch('push', pushData({ kind: 'job_review', jobId }))
      expect(registration.showNotification).toHaveBeenCalledWith('Termote', {
        body: tFor('en')('dialogs.notify.fallback'),
        icon: '/pwa-192x192.png',
        badge: '/badge-96x96.png',
      })
    }
    expect(calls).toEqual([])
  })

  it("opens the overview's Plan on the job", async () => {
    keep('en')
    expect(OVERVIEW_PLAN_HASH).toBe('#/overview?plan=1')
    const hash = `#/overview?plan=1&job=${ID}`
    expect(formatOverviewJobLink(ID)).toBe(hash)
    const win = windowClient()
    const open = loadWorker([win])
    await open.dispatch('notificationclick', click({ job: ID }))
    expect(win.postMessage).toHaveBeenCalledWith({
      type: 'termote-open',
      hash,
      machine: '',
    })

    const none = loadWorker()
    await none.dispatch('notificationclick', click({ job: ID }))
    expect(none.clients.openWindow).toHaveBeenCalledWith(`/${hash}`)

    // Not an id the server makes: the Plan alone
    const bad = loadWorker()
    await bad.dispatch('notificationclick', click({ job: '../x' }))
    expect(bad.clients.openWindow).toHaveBeenCalledWith(
      `/${OVERVIEW_PLAN_HASH}`,
    )
  })
})

describe('notify-sw.js schedules', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  const KINDS = [
    ['schedule_missed', 'dialogs.notify.scheduleMissed'],
    ['schedule_skipped', 'dialogs.notify.scheduleSkipped'],
    ['schedule_proposed', 'dialogs.notify.scheduleProposed'],
    ['pr_trigger_proposed', 'dialogs.notify.prTriggerProposed'],
  ] as const

  it.each(LOCALES)(
    'shows each schedule push in %s, its kind only and no read',
    async (locale) => {
      vi.stubGlobal('caches', {
        match: vi.fn(async () => new Response(locale)),
      })
      const calls = stubFetch({})
      for (const [kind, key] of KINDS) {
        const { registration, dispatch } = loadWorker()
        // Anything else the payload holds is never shown
        await dispatch(
          'push',
          pushData({ kind, scheduleId: 'x', title: 'Secret' }),
        )
        expect(registration.showNotification).toHaveBeenCalledWith(
          tFor(locale)(key),
          {
            tag: `termote-${kind.replaceAll('_', '-')}`,
            renotify: true,
            icon: '/pwa-192x192.png',
            badge: '/badge-96x96.png',
            data: { schedule: true },
          },
        )
      }
      expect(calls).toEqual([])
    },
  )

  it('tells a kind named like an object key as before', async () => {
    vi.stubGlobal('caches', { match: vi.fn(async () => undefined) })
    stubFetch({})
    const { registration, dispatch } = loadWorker()
    await dispatch('push', pushData({ kind: 'constructor' }))
    expect(registration.showNotification.mock.calls[0][0]).toBe('Termote')
  })

  it("opens this server's Plan on a click", async () => {
    const win = windowClient()
    const open = loadWorker([win])
    await open.dispatch('notificationclick', click({ schedule: true }))
    // machine '': the page goes back to this server's own Plan
    expect(win.postMessage).toHaveBeenCalledWith({
      type: 'termote-open',
      hash: OVERVIEW_PLAN_HASH,
      machine: '',
    })

    const none = loadWorker()
    await none.dispatch('notificationclick', click({ schedule: true }))
    expect(none.clients.openWindow).toHaveBeenCalledWith(
      `/${OVERVIEW_PLAN_HASH}`,
    )
  })
})
