import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  onTestFinished,
  vi,
} from 'vitest'
import { viewerClosing } from '../hooks/use-history-close'
import type { HistorySession } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from '../utils/api-base'
import { AgentHistorySheet, type HistoryTarget } from './agent-history-sheet'

// The transcript itself is HistoryTranscriptView's own test: here a stand-in
// that names what it reads and opens a file through the sheet.
vi.mock('./history-transcript-view', () => ({
  HistoryTranscriptView: (p: {
    sessionId: string
    at?: object
    openFile?: (path: string, line?: number) => Promise<void>
  }) => (
    <div>
      <p>transcript of {p.sessionId}</p>
      {p.at && <p data-testid="at">{JSON.stringify(p.at)}</p>}
      {p.openFile && (
        <button type="button" onClick={() => p.openFile?.('a.ts', 3)}>
          open file
        </button>
      )}
    </div>
  ),
}))

const session = (
  id: string,
  extra: Partial<HistorySession> = {},
): HistorySession => ({
  agent: 'claude',
  id,
  title: `Title ${id}`,
  titleSource: 'ai',
  cwd: '',
  updatedAt: new Date(Date.now() - 3 * 60_000).toISOString(),
  ...extra,
})

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })

let lists: Array<() => Response | Promise<Response>>
let resumes: Array<() => Response | Promise<Response>>
let searches: Array<() => Response | Promise<Response>>
let posts: unknown[]
// The usage reads, by URL: a folder's summary, a session's totals
let usages: Record<string, () => Response>

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn().mockImplementation(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  Element.prototype.scrollIntoView = vi.fn()
  lists = []
  resumes = []
  searches = []
  posts = []
  usages = {}
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url.includes('/agent/touched'))
        return json(200, {
          files: [{ path: 'src/a.ts', sensitive: false }],
          skipped: 0,
          truncated: false,
        })
      if (url.includes('/files/changes'))
        return json(200, {
          root: '/r',
          isRepo: true,
          branch: 'main',
          entries: [],
          truncated: false,
        })
      if (url.includes('/agent/usage')) {
        const key = url.includes('/usage/summary') ? 'summary' : 'session'
        return (usages[key] ?? (() => json(500, {})))()
      }
      if (url.includes('/agent/resume')) {
        posts.push(JSON.parse(init?.body as string))
        return (
          resumes.shift() ?? (() => json(200, { tabId: 't', paneId: 'p' }))
        )()
      }
      if (url.includes('/history/search'))
        return (searches.shift() ?? (() => json(500, {})))()
      return (lists.shift() ?? (() => json(500, {})))()
    }),
  )
})

afterEach(async () => {
  // A sheet left on a session takes its history entry off as it unmounts:
  // wait for that popstate, or it would land in the next test
  cleanup()
  await waitFor(() => expect(viewerClosing()).toBe(false))
  vi.unstubAllGlobals()
})

function setup(
  target: Partial<HistoryTarget> | null = {},
  props: Partial<Parameters<typeof AgentHistorySheet>[0]> = {},
) {
  const handlers = {
    onClose: vi.fn(),
    notify: vi.fn(),
    onResumed: vi.fn(),
    onOpenLive: vi.fn(),
  }
  const t = target && { paneId: 'p1', here: false, ...target }
  const view = render(
    <AgentHistorySheet
      target={t}
      readOnly={false}
      canResume
      {...handlers}
      {...props}
    />,
  )
  return { ...handlers, ...view }
}

const listOf =
  (sessions: HistorySession[], extra: object = {}) =>
  () =>
    json(200, { sessions, truncated: false, ...extra })

// The agent menu's items (opened from its trigger, named by the agent
// shown), closed again
function pickable(shown: string) {
  const trigger = screen.getByRole('button', { name: `Agent: ${shown}` })
  fireEvent.click(trigger)
  const names = screen
    .getAllByRole('menuitemradio')
    .map((i) => i.textContent ?? '')
  fireEvent.click(trigger)
  return names
}

// Picks an agent from the menu
function pick(shown: string, agent: string) {
  fireEvent.click(screen.getByRole('button', { name: `Agent: ${shown}` }))
  fireEvent.click(screen.getByRole('menuitemradio', { name: agent }))
}

describe('AgentHistorySheet', () => {
  it('shows nothing when closed', () => {
    setup(null)
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('lists, filters and searches the sessions', async () => {
    lists.push(
      listOf(
        [
          session('a', { branch: 'feat/login' }),
          session('b', { agent: 'codex', title: 'Fix tests' }),
        ],
        { agents: ['claude', 'codex'], next: 'c1' },
      ),
    )
    setup()
    expect(screen.getByRole('status').textContent).toBe('Loading sessions…')
    await screen.findByText('Title a')
    expect(screen.getByText('Fix tests')).toBeTruthy()
    const historyUrls = () =>
      vi
        .mocked(fetch)
        .mock.calls.map(([u]) => String(u))
        .filter((u) => u.includes('/agent/history'))
    // Both agents: an item for each; one is read from the server, its
    // own pages after
    expect(pickable('All')).toEqual(['All', 'Claude Code', 'Codex'])
    let answer: (r: Response) => void = () => {}
    lists.push(() => new Promise<Response>((r) => (answer = r)))
    pick('All', 'Codex')
    // The rows on screen stay, dimmed, while it loads: no empty flash
    expect(screen.queryByRole('status')).toBeNull()
    expect(screen.getByText('Title a')).toBeTruthy()
    expect(document.querySelector('[aria-busy="true"]')?.className).toContain(
      'opacity-50',
    )
    expect(screen.getByRole('button', { name: 'Agent: Codex' })).toBeTruthy()
    expect(screen.getByRole('searchbox')).toBeTruthy()
    expect(historyUrls().at(-1)).toContain('agent=codex')
    expect(historyUrls().at(-1)).not.toContain('cursor')
    await act(async () =>
      answer(
        json(200, {
          sessions: [
            session('b', { agent: 'codex', title: 'Fix tests' }),
            session('c', { agent: 'codex', title: 'Older codex' }),
          ],
          agents: ['claude', 'codex'],
          truncated: false,
          next: 'c2',
        }),
      ),
    )
    expect(screen.queryByText('Title a')).toBeNull()
    expect(screen.getByText('Older codex')).toBeTruthy()
    expect(document.querySelector('[aria-busy]')).toBeNull()
    lists.push(listOf([], { agents: ['claude', 'codex'] }))
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }))
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull(),
    )
    expect(historyUrls().at(-1)).toContain('agent=codex&cursor=c2')
    // All reads every agent's again
    lists.push(
      listOf(
        [
          session('a', { branch: 'feat/login' }),
          session('b', { agent: 'codex', title: 'Fix tests' }),
        ],
        { agents: ['claude', 'codex'] },
      ),
    )
    pick('Codex', 'All')
    await screen.findByText('Title a')
    expect(historyUrls().at(-1)).not.toContain('agent=')
    // By title or branch
    const search = screen.getByRole('searchbox')
    fireEvent.change(search, { target: { value: 'LOGIN' } })
    expect(screen.getByText('Title a')).toBeTruthy()
    expect(screen.queryByText('Fix tests')).toBeNull()
    fireEvent.change(search, { target: { value: 'nothing' } })
    expect(screen.getByText('No session matches.')).toBeTruthy()
    // Enter opens nothing without a match; Escape clears
    fireEvent.keyDown(search, { key: 'Enter' })
    expect(screen.queryByText(/transcript of/)).toBeNull()
    fireEvent.keyDown(search, { key: 'Escape' })
    expect((search as HTMLInputElement).value).toBe('')
    fireEvent.keyDown(search, { key: 'Escape' })
    // Enter opens the first one
    fireEvent.keyDown(search, { key: 'Enter' })
    expect(screen.getByText('transcript of a')).toBeTruthy()
  })

  it('offers the agents of the sessions read from a server that names none', async () => {
    lists.push(
      listOf([
        session('a'),
        session('o', { agent: 'opencode', title: 'OpenCode work' }),
      ]),
    )
    setup()
    await screen.findByText('OpenCode work')
    // No Codex session: no Codex item
    expect(pickable('All')).toEqual(['All', 'Claude Code', 'OpenCode'])
    lists.push(
      listOf([session('o', { agent: 'opencode', title: 'OpenCode work' })]),
    )
    pick('All', 'OpenCode')
    await waitFor(() => expect(screen.queryByText('Title a')).toBeNull())
    expect(screen.getByText('OpenCode work')).toBeTruthy()
    // The other agents are kept: Claude Code stays offered
    expect(pickable('OpenCode')).toEqual(['All', 'Claude Code', 'OpenCode'])
  })

  it("shows a failed agent's read under the filter", async () => {
    lists.push(listOf([session('a')], { agents: ['claude', 'codex'] }))
    setup()
    await screen.findByText('Title a')
    pick('All', 'Codex')
    // Claude Code's rows are not left as Codex's
    expect((await screen.findByRole('alert')).textContent).toBe(
      'Could not read the session history.',
    )
    expect(screen.queryByText('Title a')).toBeNull()
    expect(screen.getByRole('button', { name: 'Agent: Codex' })).toBeTruthy()
    // No row left to keep: another agent loads under the menu
    let answer: (r: Response) => void = () => {}
    lists.push(() => new Promise<Response>((r) => (answer = r)))
    pick('Codex', 'Claude Code')
    expect(screen.getByRole('status').textContent).toBe('Loading sessions…')
    expect(
      screen.getByRole('button', { name: 'Agent: Claude Code' }),
    ).toBeTruthy()
    await act(async () => answer(json(500, {})))
    expect(screen.getByRole('alert')).toBeTruthy()
    pick('Claude Code', 'Codex')
    await waitFor(() => expect(screen.getByRole('alert')).toBeTruthy())
    lists.push(
      listOf([session('x', { agent: 'codex', title: 'Codex x' })], {
        agents: ['claude', 'codex'],
      }),
    )
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    await screen.findByText('Codex x')
  })

  it("reads an OpenCode session's tokens, its changed files when asked", async () => {
    lists.push(listOf([session('o', { agent: 'opencode' })]))
    setup({}, { openTouched: vi.fn() })
    fireEvent.click(await screen.findByText('Title o'))
    expect(screen.getByText('transcript of o')).toBeTruthy()
    const urls = vi
      .mocked(fetch)
      .mock.calls.map(([u]) => String(u))
      .filter((u) => u.includes('/agent/touched') || u.includes('session=o'))
    expect(urls).toEqual([
      expect.stringContaining('/agent/usage?agent=opencode&session=o'),
    ])
  })

  it('moves between rows with the arrow keys and comes back to the row', async () => {
    lists.push(listOf([session('a'), session('b')]))
    setup()
    await screen.findByText('Title a')
    fireEvent.keyDown(screen.getByRole('searchbox'), { key: 'ArrowDown' })
    const rows = screen
      .getAllByRole('button')
      .filter((b) => b.hasAttribute('data-history-id'))
    expect(document.activeElement).toBe(rows[0])
    fireEvent.keyDown(rows[0], { key: 'ArrowDown' })
    expect(document.activeElement).toBe(rows[1])
    fireEvent.keyDown(rows[1], { key: 'ArrowDown' })
    expect(document.activeElement).toBe(rows[0])
    fireEvent.keyDown(rows[0], { key: 'ArrowUp' })
    expect(document.activeElement).toBe(rows[0])
    fireEvent.keyDown(rows[0], { key: 'x' })
    fireEvent.click(rows[1])
    expect(screen.getByText('transcript of b')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
    await waitFor(() =>
      expect(
        (document.activeElement as HTMLElement).getAttribute('data-history-id'),
      ).toBe('b'),
    )
  })

  it('says why there is nothing, and retries a failure', async () => {
    lists.push(() => json(403, { code: 'view_only' }))
    const { unmount } = setup()
    expect((await screen.findByRole('alert')).textContent).toBe(
      'A view-only device reads the history only in a git repository.',
    )
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull()
    unmount()

    lists.push(() => json(500, {}))
    setup()
    await screen.findByText('Could not read the session history.')
    lists.push(listOf([]))
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    await screen.findByText('No session ran in this folder yet.')
  })

  it('loads more and says when Codex runs were left out', async () => {
    lists.push(listOf([session('a')], { next: 'c1' }))
    setup()
    await screen.findByText('Title a')
    let release!: (r: Response) => void
    lists.push(() => new Promise((r) => (release = r)))
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }))
    expect(screen.getByRole('button', { name: 'Loading…' })).toBeTruthy()
    await act(async () =>
      release(json(200, { sessions: [session('b')], truncated: true })),
    )
    expect(screen.getByText('Title b')).toBeTruthy()
    expect(
      screen.getByText(
        'Only sessions among the latest 2000 Codex runs are shown.',
      ),
    ).toBeTruthy()
  })

  it('resumes in a new tab or here', async () => {
    lists.push(listOf([session('a')]))
    const { onClose, onResumed } = setup({ here: true })
    fireEvent.click(await screen.findByText('Title a'))
    expect(screen.queryByRole('button', { name: 'Fork' })).toBeNull()
    let release!: () => Response
    resumes.push(() => release())
    release = () => json(200, { tabId: 't2', paneId: 'p2' })
    fireEvent.click(screen.getByRole('button', { name: 'Resume here' }))
    await waitFor(() => expect(onResumed).toHaveBeenCalled())
    expect(posts[0]).toEqual({ agent: 'claude', session: 'a', where: 'here' })
    expect(onClose).toHaveBeenCalled()
    expect(onResumed.mock.calls[0][1]).toBe('here')
  })

  it('names a mode that loosens by the resume buttons', async () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ agentStartModeClaude: 'bypass' }),
    )
    lists.push(listOf([session('a'), session('x', { agent: 'codex' })]))
    setup({}, { resumeModes: 'all' })
    fireEvent.click(await screen.findByText('Title a'))
    expect(
      screen.getByText('Mode in Settings: Bypass permissions'),
    ).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
    // Codex resumes in its default mode: nothing to name
    fireEvent.click(await screen.findByText('Title x'))
    expect(screen.queryByText(/^Mode in Settings: /)).toBeNull()
    localStorage.clear()
  })

  it("offers Resume here in the pane's agent only for a session of its kind", async () => {
    lists.push(listOf([session('a'), session('x', { agent: 'codex' })]))
    setup({ here: true, hereAgent: 'claude' })
    fireEvent.click(await screen.findByText('Title x'))
    expect(screen.queryByRole('button', { name: 'Resume here' })).toBeNull()
    expect(
      screen.getByRole('button', { name: 'Resume in a new tab' }),
    ).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
    fireEvent.click(await screen.findByText('Title a'))
    resumes.push(() => json(200, { tabId: 't1', paneId: 'p1' }))
    fireEvent.click(screen.getByRole('button', { name: 'Resume here' }))
    await waitFor(() => expect(posts).toHaveLength(1))
    expect(posts[0]).toEqual({ agent: 'claude', session: 'a', where: 'here' })
  })

  it('offers Resume here in Codex for a Codex session only', async () => {
    lists.push(listOf([session('a'), session('x', { agent: 'codex' })]))
    setup({ here: true, hereAgent: 'codex' })
    fireEvent.click(await screen.findByText('Title a'))
    expect(screen.queryByRole('button', { name: 'Resume here' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
    fireEvent.click(await screen.findByText('Title x'))
    resumes.push(() => json(200, { tabId: 't1', paneId: 'p1' }))
    fireEvent.click(screen.getByRole('button', { name: 'Resume here' }))
    await waitFor(() => expect(posts).toHaveLength(1))
    expect(posts[0]).toEqual({ agent: 'codex', session: 'x', where: 'here' })
  })

  it('shows the resume in progress and a refusal marks the session running', async () => {
    lists.push(listOf([session('a')]))
    const { notify, onOpenLive, onClose } = setup()
    fireEvent.click(await screen.findByText('Title a'))
    expect(screen.queryByRole('button', { name: 'Resume here' })).toBeNull()
    resumes.push(() =>
      json(409, { code: 'session_live', tabId: 't9', paneId: 'p9' }),
    )
    fireEvent.click(screen.getByRole('button', { name: 'Resume in a new tab' }))
    expect(screen.getByRole('status').textContent).toBe('Resuming…')
    await screen.findByRole('button', { name: 'Open the running tab' })
    expect(notify).toHaveBeenCalled()
    expect(
      screen.getByText(
        'A fork is a new session with its own id; this one stays as it is.',
      ),
    ).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Fork' }))
    await waitFor(() => expect(posts).toHaveLength(2))
    expect(posts[1]).toMatchObject({ where: 'tab', fork: true })
    fireEvent.click(
      screen.getByRole('button', { name: 'Open the running tab' }),
    )
    expect(onOpenLive).toHaveBeenCalledWith({ tabId: 't9', paneId: 'p9' })
    expect(onClose).toHaveBeenCalled()
    // Back on the list, the row says it runs
    fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
    expect(await screen.findByText('Running')).toBeTruthy()
  })

  it('forks a running Codex session too, nothing read-only or where it cannot resume', async () => {
    const live = { tabId: 't', paneId: 'p' }
    lists.push(listOf([session('x', { agent: 'codex', live })]))
    const first = setup()
    fireEvent.click(await screen.findByText('Title x'))
    expect(
      screen.getByRole('button', { name: 'Open the running tab' }),
    ).toBeTruthy()
    expect(screen.getByText(/A fork is/)).toBeTruthy()
    resumes.push(() => json(200, { tabId: 't3', paneId: 'p3' }))
    fireEvent.click(screen.getByRole('button', { name: 'Fork' }))
    await waitFor(() => expect(posts).toHaveLength(1))
    expect(posts[0]).toEqual({
      agent: 'codex',
      session: 'x',
      where: 'tab',
      fork: true,
    })
    first.unmount()

    lists.push(listOf([session('a')]))
    const ro = setup({}, { readOnly: true })
    fireEvent.click(await screen.findByText('Title a'))
    expect(
      screen.getByText('View only: sessions can be read, not resumed.'),
    ).toBeTruthy()
    ro.unmount()

    lists.push(listOf([session('a')]))
    setup({}, { canResume: false })
    fireEvent.click(await screen.findByText('Title a'))
    expect(screen.queryByRole('button', { name: /Resume/ })).toBeNull()
  })

  it('opens at a session, and its links through the pane', async () => {
    const open = session('a', { title: 'Old title' })
    lists.push(listOf([session('a', { title: 'New title' })]))
    const openFile = vi.fn(async () => {})
    setup({ open }, { openFile })
    expect(screen.getByText('transcript of a')).toBeTruthy()
    await screen.findByText('New title')
    fireEvent.click(screen.getByRole('button', { name: 'open file' }))
    expect(openFile).toHaveBeenCalledWith('p1', 'a.ts', 3, {
      agent: 'claude',
      id: 'a',
    })
    // Back (the browser's) goes to the list
    await act(async () => {
      window.history.back()
      await new Promise((r) => setTimeout(r, 20))
    })
    await screen.findByRole('searchbox')
  })

  it("shows the folder's totals and an old session's, hidden when refused", async () => {
    const now = new Date().toISOString()
    usages.summary = () =>
      json(200, {
        buckets: [{ t: now, agent: 'claude', tokens: 1500, costUsd: 0.25 }],
        since: now,
        truncated: false,
        pricesUpdated: '2026-11-15',
      })
    usages.session = () =>
      json(200, {
        tokens: { total: 2_500_000 },
        costUsd: 4,
        models: [],
        sub: { tokens: 1000, costUsd: 0.01 },
        pricesUpdated: '2026-11-15',
      })
    lists.push(listOf([session('a')]))
    setup()
    await screen.findByText('Title a')
    expect(
      await screen.findByRole('region', { name: 'Agent tokens' }),
    ).toHaveTextContent('Claude CodeToday 1.5k tokens · ~$0.25')
    fireEvent.click(screen.getByText('Title a'))
    expect(await screen.findByTestId('session-usage')).toHaveTextContent(
      'Tokens used by this session: 2.5M tokens · ~$4.00incl. subagents 1.0k tokens · ~$0.01',
    )
    cleanup()

    // View-only where Files refuses the folder: no totals, no error.
    usages.summary = () => json(403, { code: 'view_only', error: 'x' })
    usages.session = () => json(500, {})
    lists.push(listOf([session('a')]))
    setup()
    await screen.findByText('Title a')
    await act(async () => {})
    expect(screen.queryByRole('region', { name: 'Agent tokens' })).toBeNull()
    fireEvent.click(screen.getByText('Title a'))
    await act(async () => {})
    expect(screen.queryByTestId('session-usage')).toBeNull()
  })

  it("shows an old OpenCode session's tokens and its changed files", async () => {
    usages.session = () =>
      json(200, {
        tokens: { total: 3000 },
        costUsd: 0.05,
        models: [],
        pricesUpdated: '2026-11-15',
      })
    const open = session('o', { agent: 'opencode' })
    lists.push(listOf([open]))
    setup({ open }, { openTouched: vi.fn() })
    const line = await screen.findByTestId('session-usage')
    expect(line).toHaveTextContent('3.0k tokens · ~$0.05')
    expect(line.title).not.toContain('forked')
    fireEvent.click(screen.getByRole('button', { name: 'Files changed' }))
    expect(await screen.findByRole('button', { name: /a\.ts/ })).toBeTruthy()
    expect(
      vi
        .mocked(fetch)
        .mock.calls.map(([u]) => String(u))
        .filter((u) => u.includes('/agent/touched')),
    ).toEqual([
      expect.stringContaining('/agent/touched?agent=opencode&session=o'),
    ])
  })

  it('opens no links without a way to the files', async () => {
    lists.push(listOf([session('a')]))
    setup({ open: session('a') })
    expect(screen.queryByRole('button', { name: 'open file' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Files changed' })).toBeNull()
  })

  it('lists the files an old session changed, opened through the pane', async () => {
    lists.push(listOf([session('a', { agent: 'codex' })]))
    const openTouched = vi.fn()
    setup({ open: session('a', { agent: 'codex' }) }, { openTouched })
    fireEvent.click(screen.getByRole('button', { name: 'Files changed' }))
    const row = await screen.findByRole('button', { name: /a\.ts/ })
    await waitFor(() => expect(row).toHaveTextContent('no longer changed'))
    fireEvent.click(row)
    expect(openTouched).toHaveBeenCalledWith(
      'p1',
      { kind: 'file', path: 'src/a.ts' },
      '/r',
    )
  })

  describe('searching what was said', () => {
    const hit = (text: string, extra: object = {}) => ({
      role: 'user',
      ts: 't1',
      text,
      ranges: [[0, 4]],
      ...extra,
    })
    const foundPage = (sessions: object[], extra: object = {}) =>
      json(200, { sessions, searched: 7, truncated: false, ...extra })
    const urls = () =>
      vi
        .mocked(fetch)
        .mock.calls.map(([u]) => String(u))
        .filter((u) => u.includes('/history/search'))
    const box = () => screen.getByRole('searchbox')
    const type = (value: string) =>
      fireEvent.change(box(), { target: { value } })

    it('finds messages, opens one at its place and comes back to it', async () => {
      lists.push(
        listOf([session('a')], { agents: ['claude', 'codex'] }),
        listOf([session('a')], { agents: ['claude', 'codex'] }),
      )
      setup()
      await screen.findByText('Title a')
      type('w')
      expect(screen.queryByText(/in what was said/)).toBeNull()
      type('word')
      expect(urls()).toEqual([])
      const old = {
        ...session('old'),
        matches: 5,
        hits: [
          hit('word one', { open: 'o1' }),
          hit('word two', { role: 'assistant', ts: 't2' }),
        ],
      }
      searches.push(() =>
        foundPage([old, { ...session('b'), matches: 0, hits: [] }]),
      )
      fireEvent.click(
        screen.getByRole('button', { name: 'Find “word” in what was said' }),
      )
      await screen.findByText('2 sessions found of 7 searched')
      expect(screen.queryByText('Title a')).toBeNull()
      expect(screen.getByText('5 matching messages')).toBeTruthy()
      const second = screen.getByRole('button', {
        name: /word two/,
      })
      expect(second.querySelector('mark')?.textContent).toBe('word')
      // Arrow keys go through the sessions and their messages
      fireEvent.keyDown(box(), { key: 'ArrowDown' })
      fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowDown' })
      expect(document.activeElement?.textContent).toBe('You: word one')
      const at = () => JSON.parse(screen.getByTestId('at').textContent ?? '')
      const scroller = second.closest('.overflow-y-auto') as HTMLElement
      scroller.scrollTop = 70
      fireEvent.click(second)
      expect(at()).toEqual({ query: 'word', role: 'assistant', ts: 't2' })
      scroller.scrollTop = 0
      fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
      await waitFor(() =>
        expect(document.activeElement?.textContent).toBe(
          'Claude Code: word two',
        ),
      )
      expect(scroller.scrollTop).toBe(70)
      expect(urls()).toHaveLength(1)
      // Enter: the first session, at its newest message
      fireEvent.keyDown(box(), { key: 'Enter' })
      expect(at()).toMatchObject({ ts: 't1', open: 'o1' })
      fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
      // One found by its title opens as from the list
      fireEvent.click(await screen.findByText('Title b'))
      expect(screen.queryByTestId('at')).toBeNull()
      fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
      await screen.findByText('2 sessions found of 7 searched')
      // Another agent searches again; blanks at the end do not
      searches.push(() => foundPage([], { titlesOnly: ['opencode'] }))
      type('word ')
      pick('All', 'Codex')
      await screen.findByText('0 sessions found of 7 searched')
      expect(urls().at(-1)).toContain('q=word&agent=codex')
      expect(
        screen.getByText('OpenCode sessions are searched by title only.'),
      ).toBeTruthy()
      // Other words: the list again
      type('Title')
      expect(screen.getByText('Title a')).toBeTruthy()
    })

    it('searches with Ctrl+Enter, or Enter when no title matches', async () => {
      lists.push(listOf([session('a')]))
      setup()
      await screen.findByText('Title a')
      type('title')
      searches.push(() => new Promise(() => {}))
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
      expect(screen.getByRole('status').textContent).toBe(
        'Searched 0 sessions…',
      )
      // Again, or held down: the same search, nothing opened
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
      fireEvent.keyDown(box(), { key: 'Enter', repeat: true })
      expect(urls()).toHaveLength(1)
      // The button pressed goes away, and focus stays by the results
      const stop = screen.getByRole('button', { name: 'Stop' })
      stop.focus()
      fireEvent.click(stop)
      expect(document.activeElement?.textContent).toContain('0 sessions found')
      searches.push(() => foundPage([], { truncated: true }))
      fireEvent.click(
        screen.getByRole('button', { name: 'Search older sessions' }),
      )
      expect(
        await screen.findByText(
          'Only sessions among the latest 2000 Codex runs are shown.',
        ),
      ).toBeTruthy()
      // Nothing found, nothing to open
      fireEvent.keyDown(box(), { key: 'Enter' })
      expect(screen.queryByText(/transcript of/)).toBeNull()
      type('nowhere')
      searches.push(() => foundPage([]))
      fireEvent.keyDown(box(), { key: 'Enter' })
      expect(urls().at(-1)).toContain('q=nowhere')
      await screen.findByText('0 sessions found of 7 searched')
    })

    it('says why it failed', async () => {
      lists.push(listOf([session('a')]))
      setup()
      await screen.findByText('Title a')
      type('word')
      fireEvent.keyDown(box(), { key: 'Enter' })
      expect((await screen.findByRole('alert')).textContent).toBe(
        'The search failed.',
      )
      const again = async (reply: () => Response, text: string) => {
        searches.push(reply)
        fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
        expect(await screen.findByText(text)).toBeTruthy()
      }
      await again(
        () => json(403, { code: 'view_only' }),
        'This device is view-only',
      )
      setCurrentMachineForTest('0123456789abcdef')
      onTestFinished(() => setCurrentMachineForTest(''))
      await again(
        () => json(404, { error: 'not found' }),
        'Termote on this machine is too old to search what was said. Update it to search here.',
      )
      const busy = () => json(429, { code: 'busy' })
      searches.push(busy, busy)
      fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
      expect(
        await screen.findByText(
          'Another search is running. Try again in a moment.',
          {},
          { timeout: 3000 },
        ),
      ).toBeTruthy()
    })

    it('is not offered to a view-only device', async () => {
      lists.push(listOf([session('a')]))
      setup({}, { readOnly: true })
      await screen.findByText('Title a')
      type('word')
      expect(screen.queryByText(/in what was said/)).toBeNull()
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
      expect(urls()).toEqual([])
    })

    it('marks a session found running when its resume is refused', async () => {
      lists.push(listOf([session('a')]))
      setup()
      await screen.findByText('Title a')
      type('word')
      searches.push(() =>
        foundPage([{ ...session('old'), matches: 1, hits: [hit('word')] }]),
      )
      fireEvent.keyDown(box(), { key: 'Enter' })
      fireEvent.click(await screen.findByText('Title old'))
      const live = (id: string) =>
        json(409, { code: 'session_live', tabId: id, paneId: id })
      resumes.push(() => live('p9'))
      fireEvent.click(
        screen.getByRole('button', { name: 'Resume in a new tab' }),
      )
      await screen.findByRole('button', { name: 'Open the running tab' })
      // Refused again, once back on the list
      let answer: (r: Response) => void = () => {}
      resumes.push(() => new Promise((r) => (answer = r)))
      fireEvent.click(screen.getByRole('button', { name: 'Fork' }))
      fireEvent.click(screen.getByRole('button', { name: 'Back to the list' }))
      await screen.findByText('1 session found of 7 searched')
      await act(async () => answer(live('p8')))
      expect(screen.queryByText(/transcript of/)).toBeNull()
      expect(await screen.findByText('Running')).toBeTruthy()
    })

    it('goes by the search for what runs now, not by the older list', async () => {
      lists.push(listOf([session('a')]))
      setup()
      await screen.findByText('Title a')
      type('word')
      const live = { tabId: 't', paneId: 'p' }
      searches.push(() =>
        foundPage([
          { ...session('a', { live }), matches: 1, hits: [hit('word')] },
        ]),
      )
      fireEvent.keyDown(box(), { key: 'Enter' })
      fireEvent.click(await screen.findByText('Title a'))
      expect(
        screen.getByRole('button', { name: 'Open the running tab' }),
      ).toBeTruthy()
    })
  })
})
