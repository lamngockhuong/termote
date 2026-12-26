import { act, fireEvent, render, screen } from '@testing-library/react'
import { type ReactNode, useRef } from 'react'
import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  onTestFinished,
  vi,
} from 'vitest'
import { ChatFindBar, ChatFindButton } from '../components/chat-find-bar'
import { ChatFoundContext, ChatMessage } from '../components/chat-message'
import {
  CHAT_FIND_DEBOUNCE,
  CHAT_FIND_MAX,
  type ChatFindStart,
  useChatFind,
} from './use-chat-find'
import { FIND_CURRENT_ATTR, MAX_PAINTED } from './use-find-highlights'
import type { TranscriptEntry } from './use-mux-api'

const entry = (
  id: string,
  text: string,
  role: TranscriptEntry['role'] = 'assistant',
): TranscriptEntry => ({ id, role, parts: [{ kind: 'text', text }] })

interface ViewProps {
  entries: TranscriptEntry[]
  of?: string
  hidden?: number
  draw?: (from: number) => void
  hasOlder?: boolean
  loadingOlder?: boolean
  loadOlder?: () => void
  onMoved?: () => void
  // An entry the view does not draw
  without?: string
  children?: ReactNode
  start?: ChatFindStart
}
const noop = () => {}

// A list as the Chat view draws one
function View({
  entries,
  of = 'one',
  hidden = 0,
  draw = noop,
  hasOlder = false,
  loadingOlder = false,
  loadOlder = noop,
  onMoved,
  without,
  children,
  start,
}: ViewProps) {
  const listRef = useRef<HTMLDivElement>(null)
  const find = useChatFind({
    listRef,
    of,
    entries,
    hidden,
    draw,
    hasOlder,
    loadingOlder,
    loadOlder,
    onMoved,
    start,
  })
  return (
    <div data-chat-view="">
      <ChatFindButton find={find} />
      <ChatFindBar find={find} />
      <ChatFoundContext.Provider value={find.foundId}>
        <div ref={listRef} data-testid="list">
          {entries
            .slice(hidden)
            .filter((e) => e.id !== without)
            .map((e) => (
              <ChatMessage key={e.id} entry={e} />
            ))}
        </div>
      </ChatFoundContext.Provider>
      {children}
    </div>
  )
}

const box = () => screen.getByRole('textbox', { name: 'Find' })
const settle = (ms = CHAT_FIND_DEBOUNCE) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
const type = async (words: string) => {
  fireEvent.change(box(), { target: { value: words } })
  await settle()
}
const openFind = () =>
  fireEvent.keyDown(document.body, { key: 'f', ctrlKey: true })
// The message boxed as current (jsdom paints no highlight)
const current = () =>
  document
    .querySelector(`[${FIND_CURRENT_ATTR}]`)
    ?.closest('[data-message-id]')
    ?.getAttribute('data-message-id')

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

const LIST = [
  entry('a', 'login one'),
  entry('b', 'other'),
  entry('c', 'login two', 'user'),
  entry('d', 'the **login** three'),
]

describe('useChatFind', () => {
  describe('open from the start', () => {
    const at = (id: string) => entry(id, 'login')
    const start: ChatFindStart = { query: 'login', id: 'old' }
    const older = [at('old'), at('new')]

    it('stands on it though its words are not found here', () => {
      const list = [at('a'), entry('old', 'log\u200bin'), at('b')]
      const { rerender } = render(<View entries={list} start={start} />)
      expect(current()).toBe('old')
      expect(screen.getByText('Message 2 of 3')).toBeTruthy()
      // Gone with the conversation starting over
      rerender(<View entries={[at('b')]} start={start} />)
      expect(screen.getByText('Message 1 of 1')).toBeTruthy()
    })

    it('stands on the correction shown for one said again', () => {
      localStorage.setItem(
        'termote-settings',
        JSON.stringify({ chatLayout: 'bubbles' }),
      )
      onTestFinished(() => localStorage.clear())
      const said = 'Corrected message: "please login".'
      const list = [
        entry('u', 'pls login', 'user'),
        entry('first', said),
        at('between'),
        entry('old', `${said}\n\nDone.`),
        at('b'),
      ]
      const { unmount } = render(<View entries={list} start={start} />)
      expect(current()).toBe('first')
      expect(screen.getByText('Message 3 of 4')).toBeTruthy()
      unmount()
      // Found to be said again once the first is read
      const { rerender } = render(
        <View entries={list.slice(2)} start={start} />,
      )
      expect(current()).toBe('old')
      rerender(<View entries={list} start={start} />)
      expect(current()).toBe('first')
    })

    it('goes to its message once that one is read, and only once', () => {
      const { rerender } = render(<View entries={[at('new')]} start={start} />)
      expect(current()).toBe('new')
      expect(document.activeElement).toBe(document.body)
      rerender(<View entries={older} start={start} />)
      expect(current()).toBe('old')
      fireEvent.click(screen.getByRole('button', { name: 'Newer message' }))
      expect(current()).toBe('new')
      // Closed with nothing that opened it: on to its button
      fireEvent.click(screen.getByRole('button', { name: 'Close find' }))
      expect(document.activeElement).toBe(
        screen.getByRole('button', { name: 'Find in conversation' }),
      )
      openFind()
      expect(document.activeElement).toBe(box())
    })

    it('stays with a reader who moved or typed', async () => {
      const list = [at('mid'), at('new')]
      const { rerender, unmount } = render(
        <View entries={list} start={start} />,
      )
      fireEvent.click(screen.getByRole('button', { name: 'Older message' }))
      rerender(<View entries={[older[0], ...list]} start={start} />)
      expect(current()).toBe('mid')
      unmount()
      const again = render(<View entries={list} start={start} />)
      await type('logi')
      again.rerender(<View entries={[older[0], ...list]} start={start} />)
      expect(current()).toBe('new')
    })
  })

  it('goes from the newest message up, and round', async () => {
    const onMoved = vi.fn()
    render(<View entries={LIST} onMoved={onMoved} />)
    openFind()
    expect(document.activeElement).toBe(box())
    fireEvent.change(box(), { target: { value: 'login' } })
    expect(screen.getByText('…')).toBeInTheDocument()
    await settle()
    expect(screen.getByText('Message 1 of 3')).toBeInTheDocument()
    expect(current()).toBe('d')
    expect(onMoved).toHaveBeenCalledTimes(1)
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(current()).toBe('c')
    fireEvent.click(screen.getByRole('button', { name: 'Older message' }))
    expect(current()).toBe('a')
    fireEvent.keyDown(document.body, { key: 'F3' })
    expect(current()).toBe('d')
    fireEvent.keyDown(document.body, { key: 'F3', shiftKey: true })
    expect(current()).toBe('a')
    fireEvent.click(screen.getByRole('button', { name: 'Newer message' }))
    expect(current()).toBe('c')
    expect(onMoved).toHaveBeenCalledTimes(6)
  })

  it('says when nothing matches, and matches case when asked', async () => {
    render(<View entries={LIST} />)
    openFind()
    await type('LOGIN')
    expect(screen.getByText('Message 1 of 3')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Match case' }))
    await settle()
    expect(screen.getByText('No matches')).toBeInTheDocument()
    expect(current()).toBeUndefined()
    // Nothing to go to
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(current()).toBeUndefined()
  })

  it('keeps its message as others come in, and leaves a gone one', async () => {
    const onMoved = vi.fn()
    const { rerender } = render(<View entries={LIST} onMoved={onMoved} />)
    openFind()
    await type('login')
    fireEvent.keyDown(box(), { key: 'Enter' })
    rerender(
      <View
        entries={[entry('z', 'login'), ...LIST, entry('e', 'login')]}
        onMoved={onMoved}
      />,
    )
    // Painted again once the page settled, without scrolling
    await settle()
    expect(screen.getByText('Message 3 of 5')).toBeInTheDocument()
    expect(current()).toBe('c')
    expect(onMoved).toHaveBeenCalledTimes(2)
    rerender(<View entries={[entry('n', 'login')]} onMoved={onMoved} />)
    expect(current()).toBe('n')
  })

  it('has a message not drawn drawn first', async () => {
    const draw = vi.fn()
    const onMoved = vi.fn()
    const props = { entries: LIST, draw, onMoved }
    const { rerender } = render(<View {...props} hidden={1} />)
    openFind()
    await type('login one')
    expect(draw).toHaveBeenCalledWith(0)
    expect(onMoved).not.toHaveBeenCalled()
    rerender(<View {...props} hidden={0} />)
    expect(current()).toBe('a')
    expect(onMoved).toHaveBeenCalledTimes(1)
    // Hidden again (another message pushed it out): not drawn for that
    draw.mockClear()
    rerender(<View {...props} hidden={1} />)
    expect(draw).not.toHaveBeenCalled()
  })

  it('goes to a drawn message while others are not drawn', async () => {
    const draw = vi.fn()
    render(<View entries={LIST} hidden={1} draw={draw} />)
    openFind()
    await type('login')
    expect(screen.getByText('Message 1 of 3')).toBeInTheDocument()
    expect(current()).toBe('d')
    expect(draw).not.toHaveBeenCalled()
  })

  it('stays where it is for a message the view leaves out', async () => {
    render(<View entries={LIST} without="d" />)
    openFind()
    await type('three')
    expect(screen.getByText('Message 1 of 1')).toBeInTheDocument()
    expect(current()).toBeUndefined()
  })

  it('waits for older messages the reader asked for', async () => {
    const loadOlder = vi.fn()
    const older = { hasOlder: true, loadOlder }
    const { rerender } = render(<View entries={LIST} {...older} loadingOlder />)
    openFind()
    await type('login')
    expect(loadOlder).not.toHaveBeenCalled()
    rerender(<View entries={[entry('o', 'x'), ...LIST]} {...older} />)
    expect(loadOlder).toHaveBeenCalledTimes(1)
  })

  it('goes on when there are more words than are painted', async () => {
    render(
      <View
        entries={[entry('a', 'x'), entry('b', 'x '.repeat(MAX_PAINTED))]}
      />,
    )
    openFind()
    await type('x')
    expect(current()).toBe('b')
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(current()).toBe('a')
  })

  it('boxes a message whose words do not show', async () => {
    render(<View entries={[entry('a', 'see [this](https://a.test/x)')]} />)
    openFind()
    await type('a.test/x')
    expect(document.querySelector(`[${FIND_CURRENT_ATTR}]`)).toHaveAttribute(
      'data-message-id',
      'a',
    )
    await type('this')
    expect(
      document.querySelector(`[${FIND_CURRENT_ATTR}]`),
    ).not.toHaveAttribute('data-message-id')
  })

  it("unfolds a long message of the reader's own", async () => {
    const long = Array.from({ length: 30 }, (_, i) => `line ${i}`).join('\n')
    render(<View entries={[entry('u', long, 'user')]} />)
    expect(document.querySelector('[data-user-fold]')).not.toBeNull()
    openFind()
    await type('line 29')
    expect(document.querySelector('[data-user-fold]')).toBeNull()
    // The reader may fold it again
    fireEvent.click(screen.getByRole('button', { name: 'Show less' }))
    expect(document.querySelector('[data-user-fold]')).not.toBeNull()
  })

  it('leaves out what the bubbles layout does not draw', async () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatLayout: 'bubbles' }),
    )
    onTestFinished(() => localStorage.clear())
    render(
      <View
        entries={[
          entry('a', 'Corrected message: fix login'),
          entry('b', 'Corrected message: fix login'),
        ]}
      />,
    )
    openFind()
    await type('login')
    expect(screen.getByText('Message 1 of 1')).toBeInTheDocument()
  })

  it('reads older messages while it is open, up to the limit', async () => {
    const loadOlder = vi.fn()
    const older = { hasOlder: true, loadOlder }
    const { rerender } = render(<View entries={LIST} {...older} />)
    openFind()
    expect(loadOlder).not.toHaveBeenCalled()
    await type('login')
    expect(loadOlder).toHaveBeenCalledTimes(1)
    expect(screen.getByText('Message 1 of 3, searching…')).toBeInTheDocument()
    rerender(<View entries={LIST} {...older} loadingOlder />)
    const many = [
      ...Array.from({ length: CHAT_FIND_MAX }, (_, i) => entry(`o${i}`, 'x')),
      ...LIST,
    ]
    const drawn = { hidden: CHAT_FIND_MAX }
    rerender(<View entries={many} {...older} {...drawn} />)
    expect(loadOlder).toHaveBeenCalledTimes(1)
    expect(screen.getByText('Message 1 of 3')).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: 'Search older messages' }),
    )
    expect(loadOlder).toHaveBeenCalledTimes(2)
    expect(document.activeElement).toBe(box())
    rerender(<View entries={many} {...drawn} loadOlder={loadOlder} />)
    expect(
      screen.queryByRole('button', { name: 'Search older messages' }),
    ).toBeNull()
  })

  it('stops when older messages fail to load, until asked again', async () => {
    const loadOlder = vi.fn()
    const older = { entries: LIST, hasOlder: true, loadOlder }
    const { rerender } = render(<View {...older} />)
    openFind()
    await type('nowhere')
    expect(screen.getByText('Searching…')).toBeInTheDocument()
    rerender(<View {...older} loadingOlder />)
    rerender(<View {...older} />)
    expect(loadOlder).toHaveBeenCalledTimes(1)
    fireEvent.click(
      screen.getByRole('button', { name: 'Search older messages' }),
    )
    expect(loadOlder).toHaveBeenCalledTimes(2)
  })

  it('closes and gives the focus back, and with its conversation', async () => {
    const { rerender } = render(<View entries={LIST} />)
    const button = screen.getByRole('button', { name: 'Find in conversation' })
    button.focus()
    fireEvent.click(button)
    await type('login')
    // The key again goes back to the box
    button.focus()
    openFind()
    expect(document.activeElement).toBe(box())
    fireEvent.keyDown(box(), { key: 'Escape' })
    expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull()
    expect(document.activeElement).toBe(button)
    expect(current()).toBeUndefined()
    // Opened from nowhere: nothing to go back to
    button.blur()
    openFind()
    fireEvent.keyDown(box(), { key: 'Escape' })
    expect(document.activeElement).toBe(document.body)
    // F3 is the browser's while find is closed
    expect(fireEvent.keyDown(document.body, { key: 'F3' })).toBe(true)
    // What was typed is kept
    fireEvent.click(button)
    expect(box()).toHaveValue('login')
    fireEvent.click(button)
    expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull()
    openFind()
    rerender(<View entries={LIST} of="two" />)
    expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull()
  })

  it('leaves keys that are not for the conversation', () => {
    const { container } = render(
      <>
        <View entries={LIST} />
        <input data-testid="elsewhere" />
        <div data-chat-column="">
          <textarea data-testid="composer" />
        </div>
      </>,
    )
    const closed = () =>
      expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull()
    const key = (el: Element | Document, init: object) =>
      fireEvent.keyDown(el, { key: 'f', ctrlKey: true, ...init })
    key(screen.getByTestId('elsewhere'), {})
    key(document.body, { shiftKey: true })
    key(document.body, { altKey: true })
    key(document.body, { key: 'g' })
    key(document, {})
    closed()
    const dialog = document.createElement('dialog')
    dialog.setAttribute('open', '')
    document.body.append(dialog)
    key(document.body, {})
    closed()
    dialog.remove()
    const view = container.querySelector('[data-chat-view]') as HTMLElement
    view.hidden = true
    key(document.body, {})
    closed()
    view.hidden = false
    const list = screen.getByTestId('list')
    Object.assign(list, { checkVisibility: () => false })
    key(document.body, {})
    closed()
    Object.assign(list, { checkVisibility: () => true })
    key(screen.getByTestId('composer'), {})
    expect(box()).toBeInTheDocument()
  })

  it('takes Cmd+F only on a Mac', () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
    render(<View entries={LIST} />)
    openFind()
    expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull()
    fireEvent.keyDown(document.body, { key: 'f', metaKey: true })
    expect(box()).toBeInTheDocument()
  })

  it('leaves the keys of a sheet opened from the conversation', () => {
    render(
      <View entries={LIST}>
        <dialog open>
          <button type="button">In the sheet</button>
        </dialog>
      </View>,
    )
    const event = fireEvent.keyDown(
      screen.getByRole('button', { name: 'In the sheet' }),
      { key: 'f', ctrlKey: true },
    )
    // Not even prevented: it is the sheet's
    expect(event).toBe(true)
    expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull()
  })

  it('starts each conversation with the usual limit', async () => {
    const loadOlder = vi.fn()
    const many = (id: string) =>
      Array.from({ length: CHAT_FIND_MAX }, (_, i) => entry(`${id}${i}`, 'x'))
    const props = { hidden: CHAT_FIND_MAX - 1, hasOlder: true, loadOlder }
    const { rerender } = render(<View {...props} entries={many('a')} />)
    openFind()
    await type('x')
    fireEvent.click(
      screen.getByRole('button', { name: 'Search older messages' }),
    )
    expect(loadOlder).toHaveBeenCalledTimes(1)
    rerender(<View {...props} entries={many('b')} of="two" />)
    openFind()
    await settle()
    expect(loadOlder).toHaveBeenCalledTimes(1)
  })

  it('paints again for a change in a message only', async () => {
    render(<View entries={LIST} />)
    openFind()
    await type('login')
    const list = screen.getByTestId('list')
    const read = vi.spyOn(list, 'querySelectorAll')
    const timer = document.createElement('p')
    list.append(timer)
    timer.append('3 s')
    await settle()
    expect(read).not.toHaveBeenCalled()
    const words = list.querySelector('[data-chat-text]') as Element
    words.append(' login')
    await settle()
    expect(read).toHaveBeenCalledTimes(1)
    // Messages that come in a wrapper
    const more = document.createElement('div')
    more.innerHTML = '<div data-message-id="q"></div>'
    list.append(more)
    await settle()
    expect(read).toHaveBeenCalledTimes(2)
  })

  it('takes the keys of its own sheet, not of one over it', () => {
    render(
      <dialog open>
        <View entries={LIST} />
        <button type="button">Inside</button>
      </dialog>,
    )
    const over = document.createElement('dialog')
    over.setAttribute('open', '')
    document.body.append(over)
    openFind()
    expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull()
    over.remove()
    fireEvent.keyDown(screen.getByRole('button', { name: 'Inside' }), {
      key: 'f',
      ctrlKey: true,
    })
    expect(box()).toBeInTheDocument()
  })
})
