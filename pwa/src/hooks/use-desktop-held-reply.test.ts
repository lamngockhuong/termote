import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'
import {
  type DraftInsert,
  isTextInsert,
  takeDraftInsert,
} from '../utils/chat-draft'
import {
  HELD_REPLY_EVENT,
  HELD_REPLY_PATH,
  resetHeldRepliesForTest,
  useDesktopHeldReply,
} from './use-desktop-held-reply'

const MACHINE = '0123456789abcdef'

type Answer = { status: number; body?: unknown } | Error

// fetch answering the GETs in turn, recording every call
function mockFetch(...answers: Answer[]) {
  const fetchMock = vi.fn(async (_url: string, init?: RequestInit) => {
    if (init?.method === 'POST') return new Response(null, { status: 204 })
    const a = answers.shift() ?? { status: 204 }
    if (a instanceof Error) throw a
    return new Response(a.body === undefined ? null : JSON.stringify(a.body), {
      status: a.status,
    })
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

const gets = (f: ReturnType<typeof mockFetch>) =>
  f.mock.calls.filter(([, init]) => init?.method !== 'POST').map(([u]) => u)
const posts = (f: ReturnType<typeof mockFetch>) =>
  f.mock.calls
    .filter(([, init]) => init?.method === 'POST')
    .map(([u, init]) => [u, init?.body])

// What waits for pane's composer, once it was asked
async function inserted(pane: string): Promise<DraftInsert | undefined> {
  let got: DraftInsert | undefined
  await waitFor(() => {
    got = takeDraftInsert(pane)
    expect(got).not.toBeUndefined()
  })
  return got
}

const flush = () => act(() => new Promise((r) => setTimeout(r, 0)))

describe('useDesktopHeldReply', () => {
  beforeEach(() => {
    resetHeldRepliesForTest()
    setCurrentMachineForTest('')
    window.location.hash = ''
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    takeDraftInsert('%1')
    takeDraftInsert('%2')
  })

  it("puts the pane's kept reply after its Chat's draft, confirmed once taken", async () => {
    const f = mockFetch({ status: 200, body: { text: 'hello', id: 'a1' } })
    renderHook(() =>
      useDesktopHeldReply({ enabled: true, paneId: '%1', chat: true }),
    )
    const got = await inserted('%1')
    expect(gets(f)).toEqual([`${HELD_REPLY_PATH}?pane=%251`])
    if (!got || !isTextInsert(got)) throw new Error('no text')
    expect(got).toMatchObject({ text: 'hello', append: true })
    expect(posts(f)).toEqual([])
    got.onTaken?.()
    expect(posts(f)).toEqual([[HELD_REPLY_PATH, JSON.stringify({ id: 'a1' })]])
  })

  it("asks for the machine's pane on a machine's page", async () => {
    setCurrentMachineForTest(MACHINE)
    const f = mockFetch()
    renderHook(() =>
      useDesktopHeldReply({ enabled: true, paneId: '%1', chat: true }),
    )
    await waitFor(() =>
      expect(gets(f)).toEqual([
        `${HELD_REPLY_PATH}?pane=%251&machine=${MACHINE}`,
      ]),
    )
    await flush()
    expect(takeDraftInsert('%1')).toBeUndefined()
  })

  it('asks again for another pane, never outside its Chat or the app', async () => {
    const f = mockFetch()
    const { rerender } = renderHook((p) => useDesktopHeldReply(p), {
      initialProps: {
        enabled: true,
        paneId: '%1' as string | undefined,
        chat: false,
      },
    })
    rerender({ enabled: false, paneId: '%1', chat: true })
    rerender({ enabled: true, paneId: undefined, chat: true })
    await flush()
    expect(gets(f)).toEqual([])
    rerender({ enabled: true, paneId: '%2', chat: true })
    await waitFor(() =>
      expect(gets(f)).toEqual([`${HELD_REPLY_PATH}?pane=%252`]),
    )
    // Not the desktop app: the event is not listened to
    rerender({ enabled: false, paneId: '%2', chat: true })
    window.location.hash = '#/s/g/t/%251?view=chat'
    act(() => {
      window.dispatchEvent(new Event(HELD_REPLY_EVENT))
    })
    await flush()
    expect(gets(f)).toHaveLength(1)
  })

  it("on the app's event, asks for the pane of the link and focuses it when nothing is kept", async () => {
    const f = mockFetch(
      { status: 204 },
      { status: 200, body: { text: 'kept', id: 'b2' } },
    )
    renderHook(() => useDesktopHeldReply({ enabled: true, chat: false }))
    window.location.hash = '#/s/g/t/%252?view=chat'
    act(() => {
      window.dispatchEvent(new Event(HELD_REPLY_EVENT))
    })
    expect(await inserted('%2')).toBeNull()
    act(() => {
      window.dispatchEvent(new Event(HELD_REPLY_EVENT))
    })
    expect(await inserted('%2')).toMatchObject({ text: 'kept', append: true })
    expect(gets(f)).toEqual([
      `${HELD_REPLY_PATH}?pane=%252`,
      `${HELD_REPLY_PATH}?pane=%252`,
    ])
    // A link without a pane: nothing asked
    window.location.hash = '#/s/g/t'
    act(() => {
      window.dispatchEvent(new Event(HELD_REPLY_EVENT))
    })
    await flush()
    expect(gets(f)).toHaveLength(2)
  })

  it('gives one reply once, however often it is asked for', async () => {
    const held = { status: 200, body: { text: 'once', id: 'c3' } }
    mockFetch(held, held)
    const { rerender } = renderHook((p) => useDesktopHeldReply(p), {
      initialProps: { enabled: true, paneId: '%1', chat: true },
    })
    expect(await inserted('%1')).toMatchObject({ text: 'once' })
    window.location.hash = '#/s/g/t/%251?view=chat'
    act(() => {
      window.dispatchEvent(new Event(HELD_REPLY_EVENT))
    })
    rerender({ enabled: true, paneId: '%1', chat: true })
    await flush()
    await flush()
    expect(takeDraftInsert('%1')).toBeUndefined()
  })

  it('leaves the reply with the app when the ask fails or says nothing usable', async () => {
    const f = mockFetch(
      new Error('down'),
      { status: 500 },
      { status: 200, body: { text: '', id: 'd4' } },
      { status: 200, body: { text: 'x', id: 4 } },
      { status: 200, body: 'nope' },
    )
    const { rerender } = renderHook((p) => useDesktopHeldReply(p), {
      initialProps: { enabled: true, paneId: '%1', chat: true },
    })
    for (const pane of ['%2', '%3', '%4', '%5']) {
      await flush()
      rerender({ enabled: true, paneId: pane, chat: true })
    }
    await waitFor(() => expect(gets(f)).toHaveLength(5))
    await flush()
    for (const pane of ['%1', '%2', '%3', '%4', '%5'])
      expect(takeDraftInsert(pane)).toBeUndefined()
    expect(posts(f)).toEqual([])
  })

  it('a confirmation that fails is dropped quietly', async () => {
    const fetchMock = vi.fn(async (_url: string, init?: RequestInit) => {
      if (init?.method === 'POST') throw new Error('down')
      return new Response(JSON.stringify({ text: 'hi', id: 'e5' }), {
        status: 200,
      })
    })
    vi.stubGlobal('fetch', fetchMock)
    renderHook(() =>
      useDesktopHeldReply({ enabled: true, paneId: '%1', chat: true }),
    )
    const got = await inserted('%1')
    if (!got || !isTextInsert(got)) throw new Error('no text')
    got.onTaken?.()
    await flush()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})
