import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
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
import type { TranscriptEntry } from '../hooks/use-mux-api'
import {
  HistoryTranscriptView,
  TranscriptReader,
} from './history-transcript-view'

const ID = 'aaaaaaaa-0000-4000-8000-000000000001'

const entry = (
  id: string,
  text: string,
  role: TranscriptEntry['role'] = 'user',
): TranscriptEntry => ({
  id,
  role,
  ts: '2026-11-14T10:00:00Z',
  parts: [{ kind: 'text', text }],
})

const tool = (id: string): TranscriptEntry => ({
  id,
  role: 'assistant',
  ts: '2026-11-14T10:00:01Z',
  parts: ['a', 'b', 'c', 'd'].map((k) => ({
    kind: 'tool' as const,
    tool: 'Bash',
    toolId: `${k}-${id}`,
    input: `echo ${k}`,
  })),
})

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })

let replies: Array<() => Response | Promise<Response>>

beforeEach(() => {
  replies = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => (replies.shift() ?? (() => json(500, {})))()),
  )
})

afterEach(() => vi.unstubAllGlobals())

const view = (agent: 'claude' | 'opencode' = 'claude', sessionId = ID) =>
  render(
    <HistoryTranscriptView
      paneId="p1"
      agent={agent}
      sessionId={sessionId}
      notify={vi.fn()}
      openFile={vi.fn()}
    />,
  )

const withImage = (): TranscriptEntry => ({
  id: 'img',
  role: 'user',
  ts: '2026-11-14T10:00:00Z',
  parts: [
    { kind: 'text', text: 'look' },
    { kind: 'image', image: 'ref.sig' },
  ],
})

describe('HistoryTranscriptView', () => {
  it('opens at a message found, with find on it, and goes to the end', async () => {
    replies.push(() =>
      json(200, {
        entries: [
          entry('a', 'word old'),
          { ...entry('b', 'word mine'), ts: '2026-11-14T11:00:00Z' },
          entry('c', 'word new', 'assistant'),
        ],
        reset: false,
      }),
    )
    const slot = document.body.appendChild(document.createElement('div'))
    onTestFinished(() => slot.remove())
    render(
      <HistoryTranscriptView
        paneId="p1"
        agent="claude"
        sessionId={ID}
        notify={vi.fn()}
        findSlot={slot}
        at={{
          query: 'word',
          role: 'user',
          ts: '2026-11-14T11:00:00Z',
          open: 'o1',
        }}
      />,
    )
    // The one opened, not the newest; no keyboard raised on a phone
    expect(await screen.findByText('Message 2 of 3')).toBeTruthy()
    const input = screen.getByRole('textbox')
    expect((input as HTMLInputElement).value).toBe('word')
    expect(document.activeElement).not.toBe(input)
    expect(screen.getByText('Showing part of the conversation')).toBeTruthy()
    replies.push(() => json(200, { entries: [entry('z', 'bye')], reset: true }))
    const end = screen.getByRole('button', { name: 'Go to the end' })
    end.focus()
    fireEvent.click(end)
    await screen.findByText('bye')
    expect(screen.queryByText('Showing part of the conversation')).toBeNull()
    expect(screen.queryByRole('textbox')).toBeNull()
    // The button pressed is gone: focus is on the one that opens find
    expect(document.activeElement).toBe(slot.querySelector('button'))
  })

  it("opens an OpenCode session's images, not another agent's", async () => {
    // An open dialog is what makes its content reachable by role
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
    replies.push(() => json(200, { entries: [withImage()], reset: true }))
    const { unmount } = view('opencode', 'ses_old')
    const chip = await screen.findByRole('button', { name: '[image]' })
    // The viewer reads the image with fetch and shows it as a blob: URL
    const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
    replies.push(() => new Response(png))
    URL.createObjectURL = vi.fn(() => 'blob:read')
    URL.revokeObjectURL = vi.fn()
    fireEvent.click(chip)
    expect(await screen.findByAltText('Image')).toHaveAttribute(
      'src',
      'blob:read',
    )
    expect(vi.mocked(fetch).mock.calls.at(-1)?.[0]).toContain(
      '/agent/image?src=ref.sig',
    )
    unmount()
    replies.push(() => json(200, { entries: [withImage()], reset: true }))
    view('claude')
    await screen.findByText('look')
    expect(screen.queryByRole('button', { name: '[image]' })).toBeNull()
    expect(screen.getByText('[image]')).toBeTruthy()
  })

  it('opens at the end and keeps the place as older entries come', async () => {
    replies.push(() =>
      json(200, {
        entries: [
          entry('a', 'hello'),
          tool('t'),
          entry('b', 'done', 'assistant'),
        ],
        before: 'b1',
        reset: true,
      }),
    )
    let height = 500
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(
      () => height,
    )
    view()
    expect(screen.getByText('Loading the conversation…')).toBeTruthy()
    const list = await screen.findByTestId('history-transcript')
    expect(list.scrollTop).toBe(500)
    expect(screen.getByText('hello')).toBeTruthy()
    // A run of tools folds and opens on request
    const run = screen.getByText(/4 commands/).closest('button') as HTMLElement
    const was = run.getAttribute('aria-expanded')
    fireEvent.click(run)
    expect(
      (
        screen.getByText(/4 commands/).closest('button') as HTMLElement
      ).getAttribute('aria-expanded'),
    ).not.toBe(was)
    // A press inside a run the reader opened keeps that choice
    fireEvent.click(screen.getAllByRole('button', { name: /echo/ })[0])
    fireEvent.focus(screen.getAllByRole('button', { name: /echo/ })[0])
    expect(screen.getAllByRole('button', { name: /echo/ })).toHaveLength(4)

    let release!: (r: Response) => void
    replies.push(() => new Promise((r) => (release = r)))
    list.scrollTop = 100
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(screen.getByRole('button', { name: 'Loading…' })).toBeTruthy()
    height = 800
    await act(async () =>
      release(json(200, { entries: [entry('z', 'older one')], reset: false })),
    )
    expect(screen.getByText('older one')).toBeTruthy()
    expect(list.scrollTop).toBe(400)
    expect(
      screen.queryByRole('button', { name: 'Show earlier messages' }),
    ).toBeNull()
  })

  it('finds in it, reading older messages out of the page until shown', async () => {
    const older = Array.from({ length: 160 }, (_, i) =>
      entry(`o${i}`, `old ${i}`),
    )
    replies.push(
      () =>
        json(200, {
          entries: [entry('a', 'hello')],
          before: 'b1',
          reset: true,
        }),
      () => json(200, { entries: older, before: 'b2', reset: false }),
      () => json(200, { entries: [entry('p', 'first')], reset: false }),
    )
    let height = 500
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(
      () => height,
    )
    const slot = document.createElement('span')
    document.body.append(slot)
    onTestFinished(() => slot.remove())
    render(
      <HistoryTranscriptView
        paneId="p1"
        agent="claude"
        sessionId={ID}
        notify={vi.fn()}
        findSlot={slot}
      />,
    )
    const list = await screen.findByTestId('history-transcript')
    list.scrollTop = 100
    fireEvent.click(
      within(slot).getByRole('button', { name: 'Find in conversation' }),
    )
    const box = screen.getByRole('textbox', { name: 'Find' })
    fireEvent.change(box, { target: { value: 'nowhere' } })
    expect(await screen.findByText('No matches')).toBeTruthy()
    expect(fetch).toHaveBeenCalledTimes(3)
    expect(screen.queryByText('old 159')).toBeNull()
    expect(list.scrollTop).toBe(100)

    // Shown a part at a time, the entry being read staying in place
    const showEarlier = () => {
      list.scrollTop = 100
      height += 300
      const was = height - 300
      // The height before the press, then the one after it
      let reads = 0
      vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(
        () => (reads++ ? height : was),
      )
      fireEvent.click(
        screen.getByRole('button', { name: 'Show earlier messages' }),
      )
    }
    showEarlier()
    expect(screen.getByText('old 10')).toBeTruthy()
    expect(screen.queryByText('old 9')).toBeNull()
    expect(list.scrollTop).toBe(400)
    showEarlier()
    expect(screen.getByText('first')).toBeTruthy()
    expect(list.scrollTop).toBe(400)
    expect(
      screen.queryByRole('button', { name: 'Show earlier messages' }),
    ).toBeNull()
  })

  it('draws an older message find goes to', async () => {
    replies.push(
      () =>
        json(200, {
          entries: [entry('a', 'hello')],
          before: 'b1',
          reset: true,
        }),
      () =>
        json(200, {
          entries: [entry('x', 'too old'), entry('y', 'the words')],
          reset: false,
        }),
    )
    view()
    await screen.findByTestId('history-transcript')
    fireEvent.keyDown(document.body, { key: 'f', ctrlKey: true })
    fireEvent.change(screen.getByRole('textbox', { name: 'Find' }), {
      target: { value: 'the words' },
    })
    expect(await screen.findByText('the words')).toBeTruthy()
    expect(screen.queryByText('too old')).toBeNull()
    expect(screen.getByText('Message 1 of 1')).toBeTruthy()
  })

  it('keeps those drawn as a running conversation goes on', async () => {
    const loadOlder = vi.fn()
    const reader = (entries: TranscriptEntry[], loading = false) => (
      <TranscriptReader
        entries={entries}
        hasOlder
        loadingOlder={loading}
        loadOlder={loadOlder}
        scroll="follow"
        working
        notify={vi.fn()}
        imagePane=""
        testId="reader"
      />
    )
    const { rerender } = render(reader([entry('a', 'hello')]))
    fireEvent.keyDown(document.body, { key: 'f', ctrlKey: true })
    fireEvent.change(screen.getByRole('textbox', { name: 'Find' }), {
      target: { value: 'hello' },
    })
    await waitFor(() => expect(loadOlder).toHaveBeenCalled())
    rerender(reader([entry('o', 'older'), entry('a', 'hello')]))
    expect(screen.queryByText('older')).toBeNull()
    rerender(
      reader([entry('o', 'older'), entry('a', 'hello'), entry('b', 'newer')]),
    )
    expect(screen.getByText('hello')).toBeTruthy()
    expect(screen.getByText('newer')).toBeTruthy()
    expect(screen.queryByText('older')).toBeNull()
    // Shown while find reads the page before: that one stays out
    const held = [entry('o', 'older'), entry('a', 'hello'), entry('b', 'newer')]
    rerender(reader(held, true))
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(screen.getByText('older')).toBeTruthy()
    rerender(reader([entry('p', 'oldest'), ...held]))
    expect(screen.queryByText('oldest')).toBeNull()
    // Started over: all of it
    rerender(reader([entry('x', 'new one'), entry('y', 'new two')]))
    expect(screen.getByText('new one')).toBeTruthy()
  })

  it('says an empty conversation, a gone session and a failure', async () => {
    replies.push(() => json(200, { entries: [], reset: true }))
    const first = view()
    expect(await screen.findByText('No messages yet.')).toBeTruthy()
    first.unmount()
    replies.push(() => json(404, { code: 'session_not_found' }))
    const second = view()
    expect((await screen.findByRole('alert')).textContent).toBe(
      'This session is no longer there.',
    )
    second.unmount()
    replies.push(() => json(500, {}))
    view()
    expect((await screen.findByRole('alert')).textContent).toBe(
      'Could not read the conversation.',
    )
  })
})
