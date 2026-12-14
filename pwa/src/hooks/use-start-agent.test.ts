import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { tFor } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { loadDraft, saveDraft } from '../utils/chat-draft'
import {
  type ChatAttachment,
  resetChatAttachments,
  useChatAttachments,
} from './use-chat-attachments'
import {
  type FirstMessage,
  READY_UNSEEN_MS,
  START_GIVE_UP_MS,
  START_POLL_MS,
  type StartAgentOptions,
  useStartAgent,
} from './use-start-agent'

const PANE = 'w1:p1'

// A failed start's message, as English shows it
const english = (key: MessageKey | undefined) => key && tFor('en')(key)

// Replies of the fake server, in order: the POST's, then each GET's.
let postReply: { status: number; body: unknown }
// Replies to the POSTs before postReply, in order (a start sent again)
let postReplies: { status: number; body: unknown }[]
let getReplies: { status: number; body: unknown }[]
let requests: { method: string; url: string; body?: string }[]
// The pane's dialog, as the prompt route answers it
let promptReply: { status: number; body: unknown }

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })

beforeEach(() => {
  vi.useFakeTimers()
  postReply = { status: 200, body: { ok: true, state: 'starting' } }
  postReplies = []
  getReplies = []
  requests = []
  promptReply = { status: 200, body: { prompt: null } }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      requests.push({ method, url, body: init?.body as string | undefined })
      if (method === 'POST') {
        const r = postReplies.shift() ?? postReply
        return json(r.status, r.body)
      }
      if (url.endsWith('/agent/prompt'))
        return json(promptReply.status, promptReply.body)
      const r = getReplies.shift() ?? {
        status: 200,
        body: { kind: 'claude', state: 'starting' },
      }
      return json(r.status, r.body)
    }),
  )
})

afterEach(() => {
  saveDraft(PANE, '')
  resetChatAttachments()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function setup(activePaneId = PANE) {
  const opts = {
    activePaneId,
    showView: vi.fn<StartAgentOptions['showView']>(),
    notify: vi.fn<StartAgentOptions['notify']>(),
  }
  const hook = renderHook(
    ({ agentPanes }) => useStartAgent({ ...opts, agentPanes }),
    { initialProps: { agentPanes: new Set<string>() } },
  )
  // The snapshot shows these panes running an agent
  const snapshot = (...panes: string[]) =>
    hook.rerender({ agentPanes: new Set(panes) })
  return { ...hook, opts, snapshot }
}

// Lets pending promises (fetch, json) settle.
const settle = () => act(async () => {})
const poll = () =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(START_POLL_MS)
  })

describe('useStartAgent', () => {
  it('sends exactly the kind, then follows the start', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'codex')
    })
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'codex',
      phase: 'sending',
    })
    await settle()
    expect(requests[0]).toEqual({
      method: 'POST',
      url: '/api/mux/panes/w1%3Ap1/agent/start',
      body: '{"kind":"codex"}',
    })
    expect(result.current.starts[PANE].phase).toBe('starting')
    getReplies = [{ status: 200, body: { kind: 'codex', state: 'starting' } }]
    await poll()
    expect(requests[1].method).toBe('GET')
    expect(result.current.starts[PANE].phase).toBe('starting')
  })

  it('stays on the Chat view when Claude Code is ready', async () => {
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'claude',
      phase: 'ready',
    })
    expect(opts.showView).not.toHaveBeenCalled()
    expect(opts.notify).not.toHaveBeenCalled()
    // Ready: no more polls
    const n = requests.length
    await poll()
    expect(requests.length).toBe(n)
  })

  it('keeps a ready Codex for its first-message guidance', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'codex')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'codex', state: 'ready' } }]
    await poll()
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'codex',
      phase: 'ready',
    })
  })

  it('opens the terminal when the agent asks something first', async () => {
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'blocked' } }]
    await poll()
    expect(opts.showView).toHaveBeenCalledWith('terminal')
    expect(opts.notify).toHaveBeenCalledWith(
      'Claude Code is asking something in the terminal.',
    )
    expect(result.current.starts[PANE]).toBeUndefined()
  })

  it('stays in the Chat when the agent asks to trust, answered there', async () => {
    promptReply = {
      status: 200,
      body: {
        prompt: {
          promptId: 'p1',
          kind: 'trust',
          title: 'Accessing workspace:',
          options: [{ index: 1, label: 'No, exit' }],
        },
      },
    }
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'blocked' } }]
    await poll()
    await settle()
    expect(opts.showView).toHaveBeenCalledWith('chat')
    expect(opts.showView).not.toHaveBeenCalledWith('terminal')
    expect(opts.notify).toHaveBeenCalledWith(
      'Claude Code is asking you something.',
    )
  })

  it('opens the terminal when the dialog cannot be read', async () => {
    promptReply = { status: 500, body: { error: 'x' } }
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'blocked' } }]
    await poll()
    await settle()
    expect(opts.showView).toHaveBeenCalledWith('terminal')
  })

  it('warns, with a way to the terminal, when the agent did not start', async () => {
    for (const state of ['exited', 'timeout']) {
      const { result, opts, unmount } = setup()
      act(() => {
        void result.current.start(PANE, 'claude')
      })
      await settle()
      getReplies = [{ status: 200, body: { kind: 'claude', state } }]
      await poll()
      expect(result.current.starts[PANE]).toBeUndefined()
      const [message, options] = opts.notify.mock.calls[0]
      expect(message).toBe(
        'Claude Code did not start. Open the terminal to see why.',
      )
      expect(options?.variant).toBe('warning')
      options?.action?.onClick()
      expect(opts.showView).toHaveBeenCalledWith('terminal')
      unmount()
    }
  })

  it('sends the mode, and keeps it on the record', async () => {
    postReply = {
      status: 200,
      body: { ok: true, mode: 'plan', extraFlags: 0 },
    }
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude', undefined, { mode: 'plan' })
    })
    await settle()
    expect(requests[0].body).toBe('{"kind":"claude","mode":"plan"}')
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'starting',
      mode: 'plan',
      extraFlags: 0,
    })
    expect(opts.notify).not.toHaveBeenCalled()
  })

  it('sends no mode for the default one', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'codex', undefined, { mode: 'default' })
    })
    await settle()
    expect(requests[0].body).toBe('{"kind":"codex"}')
  })

  it('says so when the server starts the agent in its default mode', async () => {
    // An older server answers without a mode
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude', undefined, { mode: 'plan' })
    })
    await settle()
    const [message, options] = opts.notify.mock.calls[0]
    expect(message).toBe(
      'Claude Code started in its default mode: this server or machine does not apply a mode yet. Update it.',
    )
    expect(options?.variant).toBe('warning')
    expect(result.current.starts[PANE]).toMatchObject({ mode: 'default' })
  })

  it('keeps the mode when the start is sent again without its prompt', async () => {
    postReplies = [
      { status: 409, body: { code: 'prompt_unsupported_shell', error: 'x' } },
      { status: 200, body: { ok: true, mode: 'plan', extraFlags: 1 } },
    ]
    const { result } = setup()
    const message = {
      text: 'hi',
      ids: [],
      at: [],
      draft: 'hi',
      items: [],
    }
    act(() => {
      void result.current.start(PANE, 'claude', message, { mode: 'plan' })
    })
    await settle()
    expect(requests[0].body).toBe(
      '{"kind":"claude","prompt":"hi","mode":"plan"}',
    )
    expect(requests[1].body).toBe('{"kind":"claude","mode":"plan"}')
    expect(result.current.starts[PANE]).toMatchObject({
      mode: 'plan',
      extraFlags: 1,
    })
  })

  it('offers a start without the extra flags when one with them exits', async () => {
    postReply = {
      status: 200,
      body: { ok: true, mode: 'plan', extraFlags: 2 },
    }
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude', undefined, { mode: 'plan' })
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    const [message, options] = opts.notify.mock.calls[0]
    expect(message).toMatch(/did not start with its mode or extra flags/)
    expect(options?.action?.label).toBe('Retry without extra flags')
    act(() => options?.action?.onClick())
    await settle()
    expect(requests.at(-1)).toMatchObject({
      method: 'POST',
      body: '{"kind":"claude","mode":"plan","noExtraFlags":true}',
    })
  })

  it('says why a mode was refused', async () => {
    postReply = { status: 403, body: { code: 'mode_refused', error: 'x' } }
    const { result } = setup()
    await act(async () => {
      await result.current.start(PANE, 'claude', undefined, { mode: 'bypass' })
    })
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'failed',
      error: 'errors.mode_refused',
    })
  })

  it('offers the retry after a followed start that may have had extra flags', async () => {
    // The answer never came: the flags the composer last read count
    postReply = { status: 504, body: { code: 'start_unknown', error: 'x' } }
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude', undefined, { extraFlags: 1 })
    })
    await settle()
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'starting',
      extraFlags: 1,
    })
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    const [, options] = opts.notify.mock.calls[0]
    expect(options?.action?.label).toBe('Retry without extra flags')
  })

  it('sends the first message again with the retry without extra flags', async () => {
    postReplies = [
      { status: 200, body: { ok: true, mode: 'default', extraFlags: 1 } },
      { status: 200, body: { ok: true, mode: 'default', extraFlags: 0 } },
    ]
    const { result, opts } = setup()
    const message = { text: 'hi', ids: [], at: [], draft: 'hi', items: [] }
    act(() => {
      void result.current.start(PANE, 'claude', message)
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    // Put back in the draft at once, as any start that did not take it
    expect(loadDraft(PANE)).toBe('hi')
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    // One click: out of the draft, sent as the prompt again, flags left out
    expect(loadDraft(PANE)).toBe('')
    expect(requests.at(-1)).toMatchObject({
      method: 'POST',
      body: '{"kind":"claude","prompt":"hi","noExtraFlags":true}',
    })
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'starting',
      first: 'hi',
    })
  })

  it('keeps what the draft held besides the message on the retry', async () => {
    postReply = { status: 200, body: { ok: true, extraFlags: 1 } }
    const { result, opts } = setup()
    const message = { text: 'hi', ids: [], at: [], draft: 'hi', items: [] }
    act(() => {
      void result.current.start(PANE, 'claude', message)
    })
    await settle()
    saveDraft(PANE, 'later')
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    expect(loadDraft(PANE)).toBe('hi\n\nlater')
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    expect(loadDraft(PANE)).toBe('later')
  })

  it('puts the message back in the draft when the retry is refused', async () => {
    postReplies = [
      { status: 200, body: { ok: true, extraFlags: 1 } },
      { status: 409, body: { code: 'pane_busy', error: 'x' } },
    ]
    const { result, opts } = setup()
    const message = {
      text: 'hi',
      ids: ['u1'],
      at: [],
      draft: 'hi',
      items: [
        { key: 7, n: 1, thumb: null, id: 'u1', status: 'ready' as const },
      ],
    }
    const images = renderHook(() => useChatAttachments(PANE, () => {}))
    act(() => {
      void result.current.start(PANE, 'claude', message)
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    expect(images.result.current.items.map((a) => a.key)).toEqual([7])
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    expect(result.current.starts[PANE]).toMatchObject({ phase: 'failed' })
    // The image is back with it
    expect(images.result.current.items.map((a) => a.key)).toEqual([7])
    expect(loadDraft(PANE)).toBe('hi')
  })

  it('retries a start without a first message without extra flags', async () => {
    postReply = { status: 200, body: { ok: true, extraFlags: 1 } }
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    expect(requests.at(-1)).toMatchObject({
      method: 'POST',
      body: '{"kind":"claude","noExtraFlags":true}',
    })
  })

  it('does nothing on the retry once another start took the pane', async () => {
    postReplies = [
      { status: 200, body: { ok: true, extraFlags: 1 } },
      { status: 200, body: { ok: true, extraFlags: 0 } },
    ]
    const { result, opts } = setup()
    const message = { text: 'hi', ids: [], at: [], draft: 'hi', items: [] }
    act(() => {
      void result.current.start(PANE, 'claude', message)
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    const newer = { text: 'new', ids: [], at: [], draft: 'new', items: [] }
    act(() => {
      void result.current.start(PANE, 'codex', newer)
    })
    await settle()
    const posts = requests.filter((r) => r.method === 'POST').length
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    expect(requests.filter((r) => r.method === 'POST')).toHaveLength(posts)
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'codex',
      first: 'new',
    })
    expect(loadDraft(PANE)).toBe('hi')
  })

  it('keeps an image the draft kept still names on the retry', async () => {
    postReply = { status: 200, body: { ok: true, extraFlags: 1 } }
    const { result, opts } = setup()
    const message = {
      text: 'see',
      ids: ['u1'],
      at: [],
      draft: 'see [Image #1]',
      items: [
        { key: 9, n: 1, thumb: null, id: 'u1', status: 'ready' as const },
      ],
    }
    const images = renderHook(() => useChatAttachments(PANE, () => {}))
    act(() => {
      void result.current.start(PANE, 'claude', message)
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    // Written over since, the image named in it
    saveDraft(PANE, 'look at [Image #1]')
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    expect(loadDraft(PANE)).toBe('look at [Image #1]')
    expect(images.result.current.items.map((a) => a.key)).toEqual([9])
  })

  it('does nothing on the retry while a newer start still holds its message', async () => {
    postReplies = [
      { status: 200, body: { ok: true, extraFlags: 1 } },
      { status: 200, body: { ok: true, extraFlags: 0 } },
    ]
    const { result, opts, snapshot } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    // A newer start with an image: its message waits for the Chat
    const newer = { text: 'see', ids: ['u1'], at: [], draft: 'see', items: [] }
    act(() => {
      void result.current.start(PANE, 'claude', newer)
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    snapshot(PANE)
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'ready',
      seen: true,
      pending: newer,
    })
    const posts = requests.filter((r) => r.method === 'POST').length
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    expect(requests.filter((r) => r.method === 'POST')).toHaveLength(posts)
    expect(result.current.starts[PANE].pending).toEqual(newer)
  })

  it('leaves a draft written over since alone on the retry', async () => {
    postReply = { status: 200, body: { ok: true, extraFlags: 1 } }
    const { result, opts } = setup()
    const message = { text: 'hi', ids: [], at: [], draft: 'hi' }
    act(() => {
      void result.current.start(PANE, 'claude', message)
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    saveDraft(PANE, 'other')
    const [, options] = opts.notify.mock.calls[0]
    act(() => options?.action?.onClick())
    await settle()
    expect(loadDraft(PANE)).toBe('other')
  })

  it('names the mode, with the terminal, when a start in a mode exits', async () => {
    postReply = {
      status: 200,
      body: { ok: true, mode: 'bypass', extraFlags: 0 },
    }
    const { result, opts } = setup()
    act(() => {
      void result.current.start(PANE, 'claude', undefined, { mode: 'bypass' })
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    const [message, options] = opts.notify.mock.calls[0]
    expect(message).toMatch(/may run as root/)
    options?.action?.onClick()
    expect(opts.showView).toHaveBeenCalledWith('terminal')
  })

  it('never switches the view of another pane', async () => {
    const { result, opts } = setup('w1:p2')
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'blocked' } }]
    await poll()
    expect(opts.showView).not.toHaveBeenCalled()
    expect(opts.notify).toHaveBeenCalledWith(
      "Claude Code is asking something in another pane's terminal.",
    )
  })

  it("follows another device's start (409 starting) under its kind", async () => {
    postReply = { status: 409, body: { code: 'starting', error: 'x' } }
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    expect(result.current.starts[PANE].phase).toBe('starting')
    getReplies = [{ status: 200, body: { kind: 'codex', state: 'ready' } }]
    await poll()
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'codex',
      phase: 'ready',
    })
  })

  it('follows a start whose answer timed out (start_unknown)', async () => {
    postReply = { status: 504, body: { code: 'start_unknown', error: 'x' } }
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    expect(result.current.starts[PANE].phase).toBe('starting')
  })

  it('stops following when the server has no start (404)', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 404, body: { code: 'no_start', error: 'x' } }]
    await poll()
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'claude',
      phase: 'failed',
    })
    expect(english(result.current.starts[PANE].error)).toBe(
      'Could not start the agent.',
    )
    const n = requests.length
    await poll()
    expect(requests.length).toBe(n)
  })

  it.each([
    [
      'pane_busy',
      409,
      'This pane is running something. Start the agent in a pane that shows only its shell.',
    ],
    [
      'unsupported',
      501,
      'This Herdr cannot start agents. Update Herdr to 0.8.2 or later.',
    ],
    ['not_found', 404, 'This pane is gone.'],
    [
      'start_pending',
      409,
      'Herdr still holds the last start in this pane for up to 30 seconds. Try again shortly.',
    ],
    ['start_failed', 500, 'Could not start the agent.'],
  ])('says why a start was refused (%s)', async (code, status, message) => {
    postReply = { status, body: { code, error: 'server text' } }
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'claude',
      phase: 'failed',
    })
    expect(english(result.current.starts[PANE].error)).toBe(message)
    await poll()
    expect(requests.filter((r) => r.method === 'GET')).toHaveLength(0)
  })

  it('says a refused Codex start is about Codex, not the Herdr version', async () => {
    postReply = { status: 501, body: { code: 'unsupported', error: 'x' } }
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'codex')
    })
    await settle()
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'failed',
    })
    expect(english(result.current.starts[PANE].error)).toBe(
      'This server cannot start Codex.',
    )
  })

  it('says a refused OpenCode start asks for a newer Herdr', async () => {
    postReply = { status: 501, body: { code: 'unsupported', error: 'x' } }
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'opencode')
    })
    await settle()
    expect(english(result.current.starts[PANE].error)).toBe(
      'This Herdr cannot start OpenCode. Update Herdr.',
    )
  })

  it('keeps a ready start while its agent runs, forgets it once gone', async () => {
    const { result, snapshot } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    snapshot(PANE)
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'ready',
      seen: true,
    })
    // Past the unseen limit: kept, the agent was seen
    await act(async () => {
      await vi.advanceTimersByTimeAsync(READY_UNSEEN_MS + 1000)
    })
    expect(result.current.starts[PANE]?.phase).toBe('ready')
    // /exit: the pane is back at its shell, the Chat view offers a start
    snapshot()
    expect(result.current.starts[PANE]).toBeUndefined()
  })

  it('marks a start seen when its agent showed before the start was ready', async () => {
    const { result, snapshot } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    // Herdr reports the agent before the server calls the start ready
    snapshot(PANE)
    expect(result.current.starts[PANE]?.phase).toBe('starting')
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'ready',
      seen: true,
    })
    // /exit right away: no ready start is left to say it is starting
    snapshot()
    expect(result.current.starts[PANE]).toBeUndefined()
  })

  it('forgets a ready start whose agent the snapshot never showed', async () => {
    const { result, snapshot } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    // Snapshots while it starts change nothing
    snapshot('w1:p9')
    expect(result.current.starts[PANE]?.phase).toBe('starting')
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    snapshot('w1:p8')
    expect(result.current.starts[PANE]).toMatchObject({ phase: 'ready' })
    expect(result.current.starts[PANE].seen).toBeUndefined()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(READY_UNSEEN_MS)
    })
    expect(result.current.starts[PANE]).toBeUndefined()
  })

  it('stops following when the server will not answer the start', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    getReplies = [{ status: 501, body: { code: 'unsupported', error: 'x' } }]
    await poll()
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'failed',
    })
    expect(english(result.current.starts[PANE].error)).toBe(
      'Could not follow the start. Open the terminal to check.',
    )
  })

  it('gives up on a start that never ends', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    // Every read answers starting (the default reply)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(START_GIVE_UP_MS + START_POLL_MS)
    })
    expect(result.current.starts[PANE]).toMatchObject({ phase: 'failed' })
    const n = requests.length
    await poll()
    expect(requests.length).toBe(n)
  })

  it('tells how a start in another pane went, without switching view', async () => {
    for (const [state, message, action] of [
      ['ready', 'Claude Code is ready in another pane.', false],
      ['exited', 'Claude Code did not start in another pane.', false],
    ] as const) {
      const { result, opts, unmount } = setup('w1:p2')
      act(() => {
        void result.current.start(PANE, 'claude')
      })
      await settle()
      getReplies = [{ status: 200, body: { kind: 'claude', state } }]
      await poll()
      const [got, options] = opts.notify.mock.calls[0]
      expect(got).toBe(message)
      expect(!!options?.action).toBe(action)
      expect(opts.showView).not.toHaveBeenCalled()
      unmount()
    }
  })

  it('never reads one start twice at once, and retries a network failure', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    // The first read hangs past the next poll
    let release: (r: Response) => void = () => {}
    const fetchMock = vi.mocked(fetch)
    fetchMock.mockImplementationOnce(
      () => new Promise<Response>((r) => (release = r)),
    )
    await poll()
    await poll()
    expect(requests.length).toBe(1) // the POST; the hanging read is not logged
    expect(fetchMock).toHaveBeenCalledTimes(2)
    await act(async () =>
      release(json(200, { kind: 'claude', state: 'starting' })),
    )
    // A network failure keeps following
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    await poll()
    expect(result.current.starts[PANE].phase).toBe('starting')
  })

  it('reads at once when the page is shown again', async () => {
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude')
    })
    await settle()
    const fetchMock = vi.mocked(fetch)
    const calls = fetchMock.mock.calls.length
    const visibility = vi.spyOn(document, 'visibilityState', 'get')
    visibility.mockReturnValue('hidden')
    await act(async () => document.dispatchEvent(new Event('visibilitychange')))
    expect(fetchMock.mock.calls.length).toBe(calls)
    visibility.mockReturnValue('visible')
    await act(async () => document.dispatchEvent(new Event('visibilitychange')))
    expect(fetchMock.mock.calls.length).toBe(calls + 1)
    visibility.mockRestore()
  })
})

describe('useStartAgent with a first message', () => {
  const text: FirstMessage = {
    text: 'fix the bug',
    ids: [],
    at: [],
    draft: 'fix the bug',
  }
  const image: ChatAttachment = {
    key: 7,
    n: 1,
    thumb: null,
    status: 'ready',
    id: 'u1',
  }
  const withImage: FirstMessage = {
    text: 'look',
    ids: ['u1'],
    at: [0],
    draft: '[Image #1] look',
    items: [image],
  }
  const tookPrompt = {
    status: 200,
    body: { ok: true, state: 'starting', prompt: true },
  }
  const bodies = () =>
    requests
      .filter((r) => r.method === 'POST')
      .map((r) => JSON.parse(r.body ?? ''))

  // Starts with message; what start resolved to
  async function begin(
    result: { current: ReturnType<typeof useStartAgent> },
    kind: 'claude' | 'codex' | 'opencode',
    message: FirstMessage,
  ) {
    let ok: boolean | undefined
    act(() => {
      void result.current.start(PANE, kind, message).then((v) => {
        ok = v
      })
    })
    await settle()
    return ok
  }

  it('starts the agent with the message as its prompt, shown at once', async () => {
    postReply = tookPrompt
    const { result } = setup()
    act(() => {
      void result.current.start(PANE, 'claude', text)
    })
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'sending',
      first: 'fix the bug',
    })
    await settle()
    expect(bodies()).toEqual([{ kind: 'claude', prompt: 'fix the bug' }])
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'starting',
      first: 'fix the bug',
      queued: false,
      inTerminal: false,
    })
    // Ready: the agent runs with it, nothing left to put back
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    expect(result.current.starts[PANE].pending).toBeUndefined()
    expect(result.current.starts[PANE].first).toBe('fix the bug')
    expect(result.current.takeQueued(PANE)).toBeUndefined()
  })

  it('starts without it on a shell that cannot read a prompt, and queues it for Claude Code', async () => {
    postReplies = [
      { status: 409, body: { code: 'prompt_unsupported_shell', error: 'x' } },
    ]
    const { result } = setup()
    expect(await begin(result, 'claude', text)).toBe(true)
    expect(bodies()).toEqual([
      { kind: 'claude', prompt: 'fix the bug' },
      { kind: 'claude' },
    ])
    expect(result.current.starts[PANE]).toMatchObject({
      queued: true,
      inTerminal: false,
    })
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    // Still to send: taken once, never twice
    expect(result.current.starts[PANE].pending).toEqual(text)
    act(() => {
      expect(result.current.takeQueued(PANE)).toEqual(text)
    })
    expect(result.current.takeQueued(PANE)).toBeUndefined()
    expect(result.current.starts[PANE].first).toBe('fix the bug')
  })

  it('leaves the message to the terminal for Codex and OpenCode', async () => {
    for (const kind of ['codex', 'opencode'] as const) {
      postReplies = [
        { status: 409, body: { code: 'prompt_unsupported_shell', error: 'x' } },
      ]
      const { result, unmount } = setup()
      expect(await begin(result, kind, text)).toBe(true)
      expect(result.current.starts[PANE]).toMatchObject({
        queued: false,
        inTerminal: true,
      })
      // Never put back in a draft: the user sends it in the terminal
      expect(result.current.starts[PANE].pending).toBeUndefined()
      expect(result.current.takeQueued(PANE)).toBeUndefined()
      unmount()
    }
  })

  it('queues it when an older server did not take the prompt', async () => {
    postReply = { status: 200, body: { ok: true, state: 'starting' } }
    const { result } = setup()
    await begin(result, 'claude', text)
    expect(result.current.starts[PANE].queued).toBe(true)
  })

  it('sends a message with images after the start, never as its prompt', async () => {
    const { result } = setup()
    await begin(result, 'claude', withImage)
    expect(bodies()).toEqual([{ kind: 'claude' }])
    expect(result.current.starts[PANE]).toMatchObject({
      first: '[Image #1] look',
      queued: true,
    })
  })

  it('resolves false, keeping nothing to show, when the start is refused', async () => {
    for (const [code, error] of [
      ['pane_busy', 'dialogs.startAgent.paneBusy'],
      ['starting', 'dialogs.startAgent.alreadyStarting'],
    ] as const) {
      postReply = { status: 409, body: { code, error: 'x' } }
      const { result, unmount } = setup()
      expect(await begin(result, 'claude', text)).toBe(false)
      expect(result.current.starts[PANE]).toMatchObject({
        phase: 'failed',
        error,
      })
      expect(result.current.starts[PANE].first).toBeUndefined()
      // The composer keeps it: nothing put in the draft here
      expect(loadDraft(PANE)).toBe('')
      unmount()
    }
  })

  it('a refused start without a prompt after the shell refused one also resolves false', async () => {
    postReplies = [
      { status: 409, body: { code: 'prompt_unsupported_shell', error: 'x' } },
    ]
    postReply = { status: 409, body: { code: 'pane_busy', error: 'x' } }
    const { result } = setup()
    expect(await begin(result, 'claude', text)).toBe(false)
  })

  it('follows a start whose answer timed out, the message shown but not queued', async () => {
    postReply = { status: 504, body: { code: 'start_unknown', error: 'x' } }
    const { result } = setup()
    expect(await begin(result, 'claude', text)).toBe(true)
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'starting',
      first: 'fix the bug',
      queued: false,
    })
  })

  it('stays, as ready, while the agent asks at start', async () => {
    postReply = tookPrompt
    const { result } = setup()
    await begin(result, 'claude', text)
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'blocked' } }]
    await poll()
    await settle()
    expect(result.current.starts[PANE]).toMatchObject({
      phase: 'ready',
      first: 'fix the bug',
    })
    // Not read yet: declined, the agent quits and the message comes back
    expect(result.current.starts[PANE].pending).toEqual(text)
  })

  it('puts the message back when another agent than the one started shows up', async () => {
    postReply = tookPrompt
    const { result } = setup()
    await begin(result, 'claude', text)
    getReplies = [{ status: 200, body: { kind: 'codex', state: 'ready' } }]
    await poll()
    expect(result.current.starts[PANE]).toMatchObject({
      kind: 'codex',
      phase: 'ready',
    })
    expect(result.current.starts[PANE].first).toBeUndefined()
    expect(loadDraft(PANE)).toBe('fix the bug')
  })

  it('never puts back an image whose number an image attached meanwhile took', async () => {
    const { result } = setup()
    const images = renderHook(() => useChatAttachments(PANE, () => {}))
    await begin(result, 'claude', withImage)
    act(() => {
      images.result.current.add(new File(['x'], 'b.png', { type: 'image/png' }))
    })
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    expect(images.result.current.items.map((a) => a.key)).not.toContain(7)
  })

  it('puts the message and its images back when the agent does not start', async () => {
    saveDraft(PANE, 'later')
    const { result } = setup()
    const images = renderHook(() => useChatAttachments(PANE, () => {}))
    await begin(result, 'claude', withImage)
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'exited' } }]
    await poll()
    expect(result.current.starts[PANE]).toBeUndefined()
    expect(loadDraft(PANE)).toBe('[Image #1] look\n\nlater')
    expect(images.result.current.items).toEqual([image])
  })

  it('puts it back when the start can no longer be followed', async () => {
    postReply = tookPrompt
    const { result } = setup()
    await begin(result, 'claude', text)
    getReplies = [{ status: 404, body: { code: 'no_start', error: 'x' } }]
    await poll()
    expect(result.current.starts[PANE].phase).toBe('failed')
    expect(loadDraft(PANE)).toBe('fix the bug')
  })

  it('puts a queued message back when its agent quits or never shows', async () => {
    const { result, snapshot } = setup()
    await begin(result, 'claude', withImage)
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    snapshot(PANE)
    expect(result.current.starts[PANE].seen).toBe(true)
    snapshot()
    expect(result.current.starts[PANE]).toBeUndefined()
    expect(loadDraft(PANE)).toBe('[Image #1] look')
    // Never seen
    saveDraft(PANE, '')
    await begin(result, 'claude', withImage)
    getReplies = [{ status: 200, body: { kind: 'claude', state: 'ready' } }]
    await poll()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(READY_UNSEEN_MS)
    })
    expect(result.current.starts[PANE]).toBeUndefined()
    expect(loadDraft(PANE)).toBe('[Image #1] look')
  })

  it('forgets the message once the conversation shows it', async () => {
    postReply = tookPrompt
    const { result } = setup()
    await begin(result, 'claude', text)
    act(() => result.current.clearFirst(PANE))
    expect(result.current.starts[PANE]).toMatchObject({ phase: 'starting' })
    expect(result.current.starts[PANE].first).toBeUndefined()
    const before = result.current.starts
    act(() => result.current.clearFirst(PANE))
    act(() => result.current.clearFirst('w9:p9'))
    expect(result.current.starts).toBe(before)
  })
})
