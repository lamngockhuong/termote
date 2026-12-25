import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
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
import { chatAvailable, shellChatOffered, type ViewProps } from '../app-views'
import { ThemeProvider } from '../contexts/theme-context'
import type { TranscriptState } from '../hooks/use-agent-transcript'
import { resetChatAttachments } from '../hooks/use-chat-attachments'
import { CHAT_FIND_DEBOUNCE } from '../hooks/use-chat-find'
import {
  resetChatRunningOpen,
  useChatRunningOpen,
} from '../hooks/use-chat-running'
import type {
  AgentActivity,
  AgentPrompt,
  Subagents,
  TranscriptEntry,
} from '../hooks/use-mux-api'
import type { StartRecord } from '../hooks/use-start-agent'
import type { MessageKey } from '../i18n/messages/en'
import {
  addOutgoing,
  OUTGOING_EXPIRE_MS,
  resetOutgoing,
  settleOutgoing,
  useOutgoing,
} from '../utils/chat-outgoing'
import {
  chatSelection,
  hasChatSelection,
  resetChatSelections,
  setChatSelection,
} from '../utils/chat-selection'
import { signedOut } from '../utils/files-persist'
import { paneSelection, resetPaneSelections } from '../utils/pane-selection'
import {
  addShellRun,
  clearShellRuns,
  isKnownPrompt,
  recordSentCommand,
  rememberPrompt,
  resetShellRunsForTest,
} from '../utils/shell-chat'
import { FILES_VIEW_ID } from '../view-ids'
import { chatLayout } from './chat-transcript-list'
import ChatView, { RENDER_WINDOW, resetChatPlaces } from './chat-view'
import { OpenTerminalButton } from './open-terminal-button'

// Where a test's commands were typed: at a bare $ prompt, the text's start
const AT = { prompt: '$', before: [] as string[] }

const transcript = {
  state: { entries: [], loaded: true, loadingOlder: false } as TranscriptState,
  refresh: vi.fn(),
  loadOlder: vi.fn(),
}
const promptStore = {
  prompt: null as AgentPrompt | null,
  activity: null as AgentActivity | null,
  queued: [] as string[],
  pane: undefined as unknown,
  livePane: undefined as unknown,
}
// Commands from Chat: the pane's text read before typing, and the typing
const mockPaneText = vi.fn()
const mockSendKeys = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => {
  const real = await orig<typeof import('../hooks/use-mux-api')>()
  return {
    ...real,
    fetchPaneText: (...a: Parameters<typeof real.fetchPaneText>) =>
      mockPaneText.getMockImplementation()
        ? mockPaneText(...a)
        : real.fetchPaneText(...a),
    typeKeys: (...a: unknown[]) => mockSendKeys(...a),
  }
})

vi.mock('../hooks/use-agent-prompt', () => ({
  useAgentActivity: (pane: unknown) => {
    promptStore.livePane = pane
    return {
      activity: promptStore.activity,
      dialog: !!promptStore.prompt,
      queued: promptStore.queued,
    }
  },
  useAgentPrompt: (pane: unknown) => {
    promptStore.pane = pane
    return {
      prompt: promptStore.prompt,
      loaded: true,
      refresh: vi.fn(),
      show: vi.fn(),
    }
  },
}))
// The questions themselves are ChatAsks' own test: here a stand-in that
// names the pane whose questions it shows
vi.mock('./chat-asks', () => ({
  ChatAsks: ({
    paneId,
    clockOffset,
    hiddenGroupIds,
    dialogOpen,
  }: {
    paneId: string
    clockOffset: number
    hiddenGroupIds?: ReadonlySet<string>
    dialogOpen?: boolean
  }) => (
    <p data-testid="chat-asks">
      {`${paneId} ${clockOffset} ${[...(hiddenGroupIds ?? [])].join(',')}${dialogOpen ? ' dialog' : ''}`}
    </p>
  ),
}))
vi.mock('../hooks/use-agent-transcript', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-agent-transcript')>()),
  useAgentTranscript: () => ({
    ...transcript.state,
    refresh: transcript.refresh,
    loadOlder: transcript.loadOlder,
  }),
}))

const subagents = {
  tree: undefined as Subagents | undefined,
  panes: [] as string[],
}
const orch = vi.hoisted(() => ({
  map: new Map<string, { jobs: string[]; asks: string[]; remote: number }>(),
}))
vi.mock('../hooks/use-jobs', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-jobs')>()),
  useOrchestrators: () => orch.map,
}))
vi.mock('../hooks/use-subagents', () => ({
  // The panes whose tree is read (a closed reader reads none)
  useSubagents: (pane: string, open: boolean) => {
    if (open) subagents.panes.push(pane)
    return { tree: subagents.tree, error: false }
  },
}))

// The sheet itself is SubagentTranscriptSheet's own test: here a stand-in
// that names what it shows and closes.
vi.mock('./subagent-transcript-sheet', () => ({
  SubagentTranscriptSheet: (p: {
    target?: { paneId: string; node: { id: string } }
    onClose: () => void
  }) =>
    p.target ? (
      <div role="dialog" aria-label="subagent sheet">
        {p.target.paneId}/{p.target.node.id}
        <button type="button" onClick={p.onClose}>
          close sheet
        </button>
      </div>
    ) : null,
}))

const mockFollowPath = vi.fn()
const mockOpenOutside = vi.fn()
vi.mock('../hooks/use-files', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-files')>()),
  followPathInFiles: (...a: unknown[]) => mockFollowPath(...a),
  openOutsideInFiles: (...a: unknown[]) => mockOpenOutside(...a),
}))

vi.mock('../utils/highlight', async (orig) => ({
  ...(await orig<typeof import('../utils/highlight')>()),
  highlightLang: () => Promise.resolve(null),
}))

const entry = (i: number): TranscriptEntry => ({
  id: `e${i}`,
  role: i % 2 ? 'assistant' : 'user',
  parts: [{ kind: 'text', text: `message ${i}` }],
})
const entries = (n: number) => Array.from({ length: n }, (_, i) => entry(i))

const showView = vi.fn()
const props: ViewProps = {
  mux: {
    backend: 'tmux',
    caps: { clientSideSelect: false, copyMode: true, agentChat: true },
  },
  session: {
    id: '0',
    name: 'claude',
    icon: '',
    description: '',
    paneId: '0',
    hasAgent: true,
    agentName: 'claude',
  },
  readOnly: false,
  isMobile: false,
  notify: vi.fn(),
  showView,
}

const set = (s: Partial<TranscriptState>) => {
  transcript.state = { entries: [], loaded: true, loadingOlder: false, ...s }
}

// jsdom has no layout: give the list a size and a scroll position.
function layout(
  el: HTMLElement,
  { scrollHeight = 1000, clientHeight = 200, scrollTop = 800 } = {},
) {
  Object.defineProperty(el, 'scrollHeight', {
    configurable: true,
    value: scrollHeight,
  })
  Object.defineProperty(el, 'clientHeight', {
    configurable: true,
    value: clientHeight,
  })
  el.scrollTop = scrollTop
}

beforeEach(() => {
  resetChatAttachments()
  resetOutgoing()
  resetChatPlaces()
  vi.clearAllMocks()
  set({})
  promptStore.prompt = null
  promptStore.activity = null
  promptStore.queued = []
  subagents.tree = undefined
  subagents.panes = []
  orch.map = new Map()
  resetChatRunningOpen()
  // The list's row of what still runs and the subagents' strip: the chip
  // in the composer is its own test (chat-running.test.tsx)
  localStorage.setItem(
    'termote-settings',
    JSON.stringify({ chatRunningChip: false }),
  )
})

describe('ChatView', () => {
  it("shows the questions its pane's orchestrator asked, on a full client only", () => {
    set({ entries: [entry(0)] })
    const { rerender } = render(<ChatView {...props} clockOffset={1500} />)
    expect(screen.getByTestId('chat-asks')).toHaveTextContent('0 1500')
    rerender(<ChatView {...props} hiddenGroupIds={new Set(['w2'])} />)
    expect(screen.getByTestId('chat-asks')).toHaveTextContent('0 0 w2')
    rerender(<ChatView {...props} readOnly />)
    expect(screen.queryByTestId('chat-asks')).toBeNull()
  })

  it("tells the questions when the pane's agent has a dialog open", () => {
    set({ entries: [entry(0)] })
    const { rerender } = render(<ChatView {...props} />)
    expect(promptStore.pane).toBe('0')
    expect(screen.getByTestId('chat-asks')).not.toHaveTextContent('dialog')
    promptStore.prompt = { kind: 'select', title: 'Windows' }
    rerender(<ChatView {...props} />)
    expect(screen.getByTestId('chat-asks')).toHaveTextContent('0 0 dialog')
  })

  it('fades in only a message that came after the conversation showed', () => {
    const root = (text: string) =>
      screen.getByText(text).closest('[data-role]') as HTMLElement
    const enters = 'motion-safe:starting:opacity-0'
    set({ entries: [entry(2), entry(3)] })
    const { rerender } = render(<ChatView {...props} />)
    expect(root('message 2')).not.toHaveClass(enters)
    set({ entries: [entry(2), entry(3), entry(4)] })
    rerender(<ChatView {...props} />)
    expect(root('message 4')).toHaveClass(enters)
    expect(root('message 3')).not.toHaveClass(enters)
    // Older messages loaded above are history, not news
    set({ entries: [entry(0), entry(1), entry(2), entry(3), entry(4)] })
    rerender(<ChatView {...props} />)
    expect(root('message 0')).not.toHaveClass(enters)
    expect(root('message 4')).toHaveClass(enters)
    // Another pane's conversation starts afresh
    set({ entries: [entry(5)] })
    rerender(
      <ChatView {...props} session={{ ...props.session, paneId: '1' }} />,
    )
    expect(root('message 5')).not.toHaveClass(enters)
  })

  it('says it is loading until the first read', () => {
    set({ loaded: false })
    render(<ChatView {...props} />)
    expect(screen.getByText('Loading the conversation…')).toBeInTheDocument()
  })

  it('without a session, explains and offers the terminal', () => {
    set({ error: 'no-session' })
    render(<ChatView {...props} />)
    expect(
      screen.getByText('No Claude Code session found in this pane.'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Open terminal' }))
    expect(showView).toHaveBeenCalledWith('terminal')
  })

  it('without a session yet, shows the trust dialog at start as a card, and nothing else', () => {
    set({ error: 'no-session' })
    promptStore.prompt = {
      promptId: 'p1',
      kind: 'trust',
      title: 'Accessing workspace:',
      options: [
        { index: 1, label: 'No, exit' },
        { index: 2, label: 'Yes, I trust this folder', grants: true },
      ],
    }
    // With a composer, the card is the composer's: the view says nothing
    // of a missing session
    const first = render(<ChatView {...props} />)
    expect(promptStore.pane).toBe('0')
    expect(
      screen.queryByText('No Claude Code session found in this pane.'),
    ).not.toBeInTheDocument()
    first.unmount()
    // View-only has no composer: the card, without buttons, is here
    const { unmount } = render(<ChatView {...props} readOnly />)
    expect(screen.getByText('Accessing workspace:')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Yes, I trust/ })).toBeNull()
    unmount()
    // Any other dialog of an agent without a session is not shown
    promptStore.prompt = { ...promptStore.prompt, kind: 'permission' }
    render(<ChatView {...props} />)
    expect(
      screen.getByText('No Claude Code session found in this pane.'),
    ).toBeInTheDocument()
  })

  it('a failed first read says so', () => {
    set({ error: 'unavailable' })
    render(<ChatView {...props} />)
    expect(
      screen.getByText('Could not read the conversation.'),
    ).toBeInTheDocument()
  })

  it('names the agent, lists the messages, and flags a failing poll', () => {
    set({ entries: entries(3), error: 'unavailable' })
    render(<ChatView {...props} />)
    // The session's tab names the session on a desktop
    expect(screen.getByText('Claude Code')).toBeInTheDocument()
    expect(screen.getByText('message 2')).toBeInTheDocument()
    expect(screen.getByText('Reconnecting…')).toBeInTheDocument()
    // The messages keep the browser's menu, the header does not
    expect(
      screen.getByText('message 2').closest('[data-native-menu]'),
    ).not.toBeNull()
    expect(
      screen.getByText('Claude Code').closest('[data-native-menu]'),
    ).toBeNull()
  })

  it('keeps text selected in the conversation for a template', () => {
    resetPaneSelections()
    set({ entries: entries(1) })
    render(<ChatView {...props} />)
    const range = document.createRange()
    range.selectNodeContents(screen.getByText('message 0'))
    const sel = document.getSelection() as Selection
    sel.removeAllRanges()
    sel.addRange(range)
    act(() => {
      document.dispatchEvent(new Event('selectionchange'))
    })
    expect(paneSelection('0')).toEqual({
      text: 'message 0',
      source: 'chat.fill.from.chat',
    })
    sel.removeAllRanges()
  })

  it('keeps the text selected for a quote until touched again or left', () => {
    resetChatSelections()
    set({ entries: entries(2) })
    const { rerender, unmount } = render(<ChatView {...props} />)
    const pick = (text: string) => {
      const range = document.createRange()
      range.selectNodeContents(screen.getByText(text))
      const sel = document.getSelection() as Selection
      sel.removeAllRanges()
      sel.addRange(range)
      act(() => {
        document.dispatchEvent(new Event('selectionchange'))
      })
    }
    pick('message 1')
    expect(chatSelection('0')).toBe('message 1')
    // The DOM selection gone, a message in: still kept
    document.getSelection()?.removeAllRanges()
    act(() => {
      document.dispatchEvent(new Event('selectionchange'))
    })
    set({ entries: entries(3) })
    rerender(<ChatView {...props} />)
    expect(chatSelection('0')).toBe('message 1')
    // A click that keeps the text selected (on it) keeps it; one that
    // leaves nothing selected forgets it
    const region = screen.getByRole('region', { name: 'Conversation' })
    pick('message 1')
    fireEvent.click(region)
    expect(chatSelection('0')).toBe('message 1')
    document.getSelection()?.removeAllRanges()
    fireEvent.click(region)
    expect(hasChatSelection('0')).toBe(false)
    // Another pane: the one left forgets its selection, the new one keeps its own
    pick('message 2')
    rerender(
      <ChatView {...props} session={{ ...props.session, paneId: '1' }} />,
    )
    expect(hasChatSelection('0')).toBe(false)
    pick('message 2')
    expect(chatSelection('1')).toBe('message 2')
    // The view closed
    unmount()
    expect(hasChatSelection('1')).toBe(false)
    document.getSelection()?.removeAllRanges()
  })

  it('a pane without an id keeps no quote', () => {
    resetChatSelections()
    set({ entries: entries(1) })
    render(
      <ChatView {...props} session={{ ...props.session, paneId: undefined }} />,
    )
    setChatSelection('', 'x')
    document.getSelection()?.removeAllRanges()
    fireEvent.click(screen.getByRole('region', { name: 'Conversation' }))
    expect(chatSelection('')).toBe('x')
  })

  it('names the session on a phone, with its hidden characters', () => {
    set({ entries: entries(1) })
    render(
      <ChatView
        {...props}
        isMobile
        session={{ ...props.session!, name: 'cla\u202eude' }}
      />,
    )
    expect(screen.getByText('Claude Code · cla⟨U+202E⟩ude')).toBeInTheDocument()
  })

  it('centers the messages in the chat column the settings name', () => {
    set({ entries: entries(3) })
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWidth: 'narrow' }),
    )
    try {
      render(<ChatView {...props} />)
      const column = screen.getByText('message 2').closest('[data-chat-column]')
      expect(column).toHaveClass('mx-auto', 'w-full', 'max-w-[640px]')
      // The list scrolls at the view's edge, wider than its column, its
      // scrollbar's room on both sides to keep the column centered
      const list = screen.getByRole('region', { name: 'Conversation' })
      expect(list).not.toHaveClass('max-w-[640px]')
      expect(list).toHaveClass('[scrollbar-gutter:stable_both-edges]')
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  it('keeps the whole width at full, as before the setting', () => {
    set({ entries: entries(3) })
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWidth: 'full' }),
    )
    try {
      render(<ChatView {...props} />)
      expect(
        screen.getByText('message 2').closest('[data-chat-column]'),
      ).toHaveAttribute('class', 'space-y-3 ')
      expect(
        screen.getByRole('region', { name: 'Conversation' }),
      ).not.toHaveClass('[scrollbar-gutter:stable_both-edges]')
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  describe('the rail of your messages', () => {
    // jsdom has no layout: the column 40 px in, each message's top given
    function railLayout(tops: Record<string, number> = {}) {
      vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(
        600,
      )
      vi.spyOn(
        HTMLElement.prototype,
        'getBoundingClientRect',
      ).mockImplementation(function (this: HTMLElement) {
        return {
          left: this.hasAttribute('data-chat-column') ? 40 : 0,
          top: tops[this.dataset.entryId ?? ''] ?? 0,
          height: 50,
        } as DOMRect
      })
    }
    afterEach(() => vi.restoreAllMocks())

    it('pressing a tick brings that message to the top of the list', () => {
      railLayout({ e4: 300 })
      set({ entries: entries(10) })
      render(<ChatView {...props} />)
      const list = screen.getByRole('region', { name: 'Conversation' })
      list.scrollTop = 0
      fireEvent.click(
        screen.getByRole('button', { name: 'Go to message 3: message 4' }),
      )
      expect(list.scrollTop).toBe(288)
    })

    it('draws a message not drawn yet before going to it', () => {
      railLayout({ e0: 500 })
      set({ entries: entries(RENDER_WINDOW + 10) })
      render(<ChatView {...props} />)
      const list = screen.getByRole('region', { name: 'Conversation' })
      expect(screen.queryByText('message 0')).toBeNull()
      list.scrollTop = 0
      fireEvent.click(
        screen.getByRole('button', { name: 'Go to message 1: message 0' }),
      )
      expect(screen.getByText('message 0')).toBeInTheDocument()
      expect(list.scrollTop).toBe(488)
    })

    it('a tick whose message is gone leaves the list where it is', () => {
      railLayout()
      set({ entries: entries(10) })
      render(<ChatView {...props} />)
      const list = screen.getByRole('region', { name: 'Conversation' })
      list.scrollTop = 0
      const tick = screen.getByRole('button', {
        name: 'Go to message 1: message 0',
      })
      // The message left the list in the same moment (a reset)
      list
        .querySelector('[data-entry-id="e0"]')
        ?.removeAttribute('data-entry-id')
      fireEvent.click(tick)
      expect(list.scrollTop).toBe(0)
    })

    it('at full width, leaves the rail room on the left only with enough messages', () => {
      localStorage.setItem(
        'termote-settings',
        JSON.stringify({ chatWidth: 'full' }),
      )
      try {
        set({ entries: entries(8) })
        const { unmount } = render(<ChatView {...props} />)
        expect(
          screen.getByRole('region', { name: 'Conversation' }),
        ).toHaveClass('md:pl-7')
        unmount()
        set({ entries: entries(5) })
        render(<ChatView {...props} />)
        expect(
          screen.getByRole('region', { name: 'Conversation' }),
        ).not.toHaveClass('md:pl-7')
      } finally {
        localStorage.removeItem('termote-settings')
      }
    })
  })

  it('an empty conversation says so', () => {
    render(<ChatView {...props} />)
    expect(screen.getByText('No messages yet.')).toBeInTheDocument()
  })

  it('renders the last window and shows more on request, then asks for older entries', () => {
    set({ entries: entries(RENDER_WINDOW + 10), before: 'b' })
    render(<ChatView {...props} />)
    expect(screen.queryByText('message 9')).toBeNull()
    expect(screen.getByText('message 10')).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(screen.getByText('message 0')).toBeInTheDocument()
    expect(transcript.loadOlder).not.toHaveBeenCalled()
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(transcript.loadOlder).toHaveBeenCalled()
  })

  it('reaching the top loads older entries; the button waits while loading', () => {
    set({ entries: entries(2), before: 'b', loadingOlder: true })
    render(<ChatView {...props} />)
    expect(screen.getByRole('button', { name: 'Loading…' })).toBeDisabled()
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 0 })
    fireEvent.scroll(list)
    expect(transcript.loadOlder).toHaveBeenCalled()
  })

  it('follows new messages at the bottom, and offers a jump when reading above', () => {
    set({ entries: entries(2) })
    const { rerender } = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 800 })
    // At the bottom: a new entry scrolls into view
    set({ entries: entries(3) })
    rerender(<ChatView {...props} />)
    expect(list.scrollTop).toBe(1000)
    expect(screen.queryByRole('button', { name: 'New messages' })).toBeNull()
    // Scrolled up: a new entry offers the jump instead
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    set({ entries: entries(4) })
    rerender(<ChatView {...props} />)
    expect(list.scrollTop).toBe(100)
    fireEvent.click(screen.getByRole('button', { name: 'New messages' }))
    expect(list.scrollTop).toBe(1000)
    expect(screen.queryByRole('button', { name: 'New messages' })).toBeNull()
  })

  it('offers a round jump to the end while reading above, with nothing new', () => {
    set({ entries: entries(2) })
    const { rerender } = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 800 })
    fireEvent.scroll(list)
    expect(
      screen.queryByRole('button', { name: 'Scroll to bottom' }),
    ).toBeNull()
    // Scrolled up: the round button, not the new-messages one
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    expect(screen.queryByRole('button', { name: 'New messages' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Scroll to bottom' }))
    expect(list.scrollTop).toBe(1000)
    expect(
      screen.queryByRole('button', { name: 'Scroll to bottom' }),
    ).toBeNull()
    // A new entry while above: the new-messages button takes its place
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    set({ entries: entries(3) })
    rerender(<ChatView {...props} />)
    expect(
      screen.getByRole('button', { name: 'New messages' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Scroll to bottom' }),
    ).toBeNull()
  })

  it('scrolling back to the bottom clears the jump', () => {
    set({ entries: entries(2) })
    const { rerender } = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    set({ entries: entries(3) })
    rerender(<ChatView {...props} />)
    expect(
      screen.getByRole('button', { name: 'New messages' }),
    ).toBeInTheDocument()
    layout(list, { scrollTop: 790 })
    act(() => {
      fireEvent.scroll(list)
    })
    expect(screen.queryByRole('button', { name: 'New messages' })).toBeNull()
  })

  it('another session starts again at its end', () => {
    set({ entries: entries(RENDER_WINDOW + 5), sessionId: 's1' })
    const { rerender } = render(<ChatView {...props} />)
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(screen.getByText('message 0')).toBeInTheDocument()
    set({ entries: entries(RENDER_WINDOW + 5), sessionId: 's2' })
    rerender(<ChatView {...props} />)
    expect(screen.queryByText('message 0')).toBeNull()
  })

  it('another tab and back finds the place it was read at', () => {
    const tab2 = { ...props, session: { ...props.session, paneId: '1' } }
    set({ entries: entries(RENDER_WINDOW + 5), sessionId: 's1' })
    const { rerender } = render(<ChatView {...props} />)
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 300 })
    fireEvent.scroll(list)
    // The other tab starts at its end
    set({ entries: entries(3), sessionId: 's2' })
    rerender(<ChatView {...tab2} />)
    expect(list.scrollTop).toBe(1000)
    expect(screen.queryByText('message 0')).toBeInTheDocument()
    // Back: the window shown and the scroll position, no jump offered
    set({ entries: entries(RENDER_WINDOW + 5), sessionId: 's1' })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('message 0')).toBeInTheDocument()
    expect(list.scrollTop).toBe(300)
    expect(screen.queryByRole('button', { name: 'New messages' })).toBeNull()
  })

  it('scrolls a hidden page only once it is shown', () => {
    const visibility = vi.spyOn(document, 'visibilityState', 'get')
    const showPage = (state: DocumentVisibilityState) => {
      visibility.mockReturnValue(state)
      act(() => {
        document.dispatchEvent(new Event('visibilitychange'))
      })
    }
    try {
      const tab2 = { ...props, session: { ...props.session, paneId: '1' } }
      set({ entries: entries(RENDER_WINDOW + 5), sessionId: 's1' })
      const { rerender } = render(<ChatView {...props} />)
      fireEvent.click(
        screen.getByRole('button', { name: 'Show earlier messages' }),
      )
      const list = screen.getByRole('region', { name: 'Conversation' })
      layout(list, { scrollTop: 300 })
      fireEvent.scroll(list)
      // Hidden: the other tab's end waits for the page to show
      visibility.mockReturnValue('hidden')
      set({ entries: entries(3), sessionId: 's2' })
      rerender(<ChatView {...tab2} />)
      expect(list.scrollTop).toBe(300)
      showPage('visible')
      expect(list.scrollTop).toBe(1000)
      // And the place read at, back while hidden
      visibility.mockReturnValue('hidden')
      set({ entries: entries(RENDER_WINDOW + 5), sessionId: 's1' })
      rerender(<ChatView {...props} />)
      expect(list.scrollTop).toBe(1000)
      showPage('visible')
      expect(list.scrollTop).toBe(300)
      expect(screen.queryByRole('button', { name: 'New messages' })).toBeNull()
    } finally {
      visibility.mockRestore()
    }
  })

  it('another view and back finds the place, with a jump to what came in meanwhile', () => {
    set({ entries: entries(5), sessionId: 's1' })
    const first = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    first.unmount()
    set({ entries: entries(6), sessionId: 's1' })
    render(<ChatView {...props} />)
    const again = screen.getByRole('region', { name: 'Conversation' })
    expect(again.scrollTop).toBe(100)
    expect(
      screen.getByRole('button', { name: 'New messages' }),
    ).toBeInTheDocument()
  })

  it('a conversation left at its end opens at its end', () => {
    set({ entries: entries(5), sessionId: 's1' })
    const first = render(<ChatView {...props} />)
    first.unmount()
    set({ entries: entries(6), sessionId: 's1' })
    const { rerender } = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 0 })
    set({ entries: entries(7), sessionId: 's1' })
    rerender(<ChatView {...props} />)
    expect(list.scrollTop).toBe(1000)
    expect(screen.queryByRole('button', { name: 'New messages' })).toBeNull()
  })

  it('only the latest hundred places are kept', () => {
    const leaveAt = (sessionId: string, scrollTop: number) => {
      set({ entries: entries(2), sessionId })
      const r = render(<ChatView {...props} />)
      const list = screen.getByRole('region', { name: 'Conversation' })
      layout(list, { scrollTop })
      fireEvent.scroll(list)
      r.unmount()
    }
    for (let i = 0; i <= 100; i++) leaveAt(`s${i}`, 100)
    const openAgain = (sessionId: string) => {
      set({ entries: entries(2), sessionId })
      const r = render(<ChatView {...props} />)
      const top = screen.getByRole('region', { name: 'Conversation' }).scrollTop
      r.unmount()
      return top
    }
    expect(openAgain('s100')).toBe(100)
    expect(openAgain('s0')).toBe(0)
  })

  it('a conversation still loading goes back to its place once it shows', () => {
    set({ entries: entries(5), sessionId: 's1' })
    const first = render(<ChatView {...props} />)
    layout(screen.getByRole('region', { name: 'Conversation' }), {
      scrollTop: 100,
    })
    fireEvent.scroll(screen.getByRole('region', { name: 'Conversation' }))
    first.unmount()
    set({ entries: entries(5), sessionId: 's1', loaded: false })
    const { rerender } = render(<ChatView {...props} />)
    set({ entries: entries(5), sessionId: 's1' })
    rerender(<ChatView {...props} />)
    expect(screen.getByRole('region', { name: 'Conversation' }).scrollTop).toBe(
      100,
    )
  })
})

// A call alone is a run, folded once done: its run opened, and each of
// its lines, the cards show
function showCards() {
  for (const run of screen.queryAllByRole('button', { name: /^Worked/ })) {
    fireEvent.click(run)
  }
  for (const line of document.querySelectorAll<HTMLButtonElement>(
    '[data-run-entry] button[aria-expanded="false"]',
  )) {
    fireEvent.click(line)
  }
}

describe('ChatView orchestrator chip', () => {
  it('names what its pane orchestrates after the agent, and opens the Plan on it', () => {
    set({ entries: [entry(0)] })
    orch.map = new Map([['0', { jobs: ['a', 'b'], asks: ['Q1'], remote: 1 }]])
    const open = vi.fn()
    render(<ChatView {...props} openOrchestratorPlan={open} />)
    const chip = screen.getByRole('button', {
      name: 'Orchestrator: 2 jobs · 1 question waiting · 1 job on other machines. Show its jobs in the Plan',
    })
    expect(chip).toHaveAttribute('data-testid', 'chat-orchestrator-chip')
    // In full where the header has room, else the number of its jobs
    expect(
      within(chip).getByText(
        'Orchestrator: 2 jobs · 1 question waiting · 1 job on other machines',
      ),
    ).toHaveClass('hidden', '@md:inline')
    expect(within(chip).getByText('3')).toHaveClass('@md:hidden')
    expect(chip.closest('header')).toHaveClass('@container')
    fireEvent.click(chip)
    expect(open).toHaveBeenCalledWith('0')
  })

  it('only shows it without a way to the Plan, and no count without jobs', () => {
    set({ entries: [entry(0)] })
    orch.map = new Map([['0', { jobs: [], asks: ['Q1'], remote: 0 }]])
    render(<ChatView {...props} />)
    const chip = screen.getByTestId('chat-orchestrator-chip')
    expect(chip.tagName).toBe('SPAN')
    expect(chip).toHaveAttribute('title', 'Orchestrator: 1 question waiting')
    expect(chip.textContent).not.toMatch(/\d+$/)
  })

  it('leaves the header as it was for a pane that does not orchestrate', () => {
    set({ entries: [entry(0)] })
    orch.map = new Map([['9', { jobs: ['a'], asks: [], remote: 0 }]])
    render(<ChatView {...props} openOrchestratorPlan={vi.fn()} />)
    expect(screen.queryByTestId('chat-orchestrator-chip')).toBeNull()
  })
})

describe('ChatView file paths', () => {
  const withFiles: ViewProps = {
    ...props,
    mux: { ...props.mux, caps: { ...props.mux.caps, files: true } },
  }
  const say = (text: string): TranscriptEntry => ({
    id: 'a',
    role: 'assistant',
    parts: [{ kind: 'text', text }],
  })
  const tool = (name: string, input: string): TranscriptEntry => ({
    id: 't',
    role: 'assistant',
    parts: [{ kind: 'tool', tool: name, toolId: '1', input, result: 'ok' }],
  })

  it('opens inline code that names a file in Files, at its line', async () => {
    mockFollowPath.mockResolvedValue('opened')
    set({ entries: [say('See `pwa/src/a.ts:12` and `window.location`.')] })
    render(<ChatView {...withFiles} />)
    const link = screen.getByRole('button', {
      name: 'pwa/src/a.ts:12',
    })
    expect(link).toHaveAttribute('title', 'Open pwa/src/a.ts:12 in Files')
    await act(async () => fireEvent.click(link))
    expect(mockFollowPath).toHaveBeenCalledWith(
      '0',
      'pwa/src/a.ts',
      12,
      undefined,
    )
    expect(showView).toHaveBeenCalledWith('files')
    expect(
      screen.queryByRole('button', { name: 'window.location' }),
    ).not.toBeInTheDocument()
  })

  it('opens a file named alone, in prose or in a table', async () => {
    mockFollowPath.mockResolvedValue('opened')
    set({
      entries: [
        say(
          'In `session-tabs.tsx:1106` (not `os.Root`):\n\n| File |\n| --- |\n| `menu.tsx` |',
        ),
      ],
    })
    render(<ChatView {...withFiles} />)
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'session-tabs.tsx:1106' }),
      ),
    )
    expect(mockFollowPath).toHaveBeenCalledWith(
      '0',
      'session-tabs.tsx',
      1106,
      undefined,
    )
    expect(screen.getByRole('button', { name: 'menu.tsx' })).toHaveAttribute(
      'title',
      'Open menu.tsx in Files',
    )
    expect(
      screen.queryByRole('button', { name: 'os.Root' }),
    ).not.toBeInTheDocument()
  })

  it('opens a range of lines in Files, marked from its first line', async () => {
    mockFollowPath.mockResolvedValue('opened')
    set({ entries: [say('See `pwa/src/repository.ts:391-398`.')] })
    render(<ChatView {...withFiles} />)
    const link = screen.getByRole('button', {
      name: 'pwa/src/repository.ts:391-398',
    })
    expect(link).toHaveAttribute(
      'title',
      'Open pwa/src/repository.ts:391-398 in Files',
    )
    await act(async () => fireEvent.click(link))
    expect(mockFollowPath).toHaveBeenCalledWith(
      '0',
      'pwa/src/repository.ts',
      391,
      [{ from: 391, to: 398 }],
    )
  })

  it('opens a list of lines in Files, each marked', async () => {
    mockFollowPath.mockResolvedValue('opened')
    set({ entries: [say('See `src/a.dto.ts:176,183`.')] })
    render(<ChatView {...withFiles} />)
    const link = screen.getByRole('button', { name: 'src/a.dto.ts:176,183' })
    expect(link).toHaveAttribute('title', 'Open src/a.dto.ts:176,183 in Files')
    await act(async () => fireEvent.click(link))
    expect(mockFollowPath).toHaveBeenCalledWith('0', 'src/a.dto.ts', 176, [
      { from: 176, to: 176 },
      { from: 183, to: 183 },
    ])
  })

  it('opens a relative Markdown link; an http one stays a link', async () => {
    mockFollowPath.mockResolvedValue('opened')
    set({
      entries: [
        say('[the guide](docs/guide.md#L4) and [`a/b.ts`](https://x.test/a)'),
      ],
    })
    render(<ChatView {...withFiles} />)
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'the guide' })),
    )
    expect(mockFollowPath).toHaveBeenCalledWith(
      '0',
      'docs/guide.md',
      4,
      undefined,
    )
    // Inline code inside a link is not a second link
    expect(screen.getByRole('link', { name: 'a/b.ts' })).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'a/b.ts' }),
    ).not.toBeInTheDocument()
  })

  it.each([
    ['Read', '/r/p/src/a.ts', '/r/p/src/a.ts', '/r/p/src/a.ts'],
    ['Write', '/r/p/src/b.ts', 'b.ts', '/r/p/src/b.ts'],
    ['Edit', 'src/old.ts → src/new.ts', 'new.ts', 'src/new.ts'],
    ['MultiEdit', 'src/c.ts', 'c.ts', 'src/c.ts'],
    ['ViewImage', '/r/p/shot.png', '/r/p/shot.png', '/r/p/shot.png'],
  ])('opens the file of a %s card', async (name, input, label, path) => {
    mockFollowPath.mockResolvedValue('opened')
    set({ entries: [tool(name, input)] })
    render(<ChatView {...withFiles} />)
    showCards()
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: label })),
    )
    expect(mockFollowPath).toHaveBeenCalledWith('0', path, undefined, undefined)
  })

  it('a path the server shortened is not a link', () => {
    const cut = `src/${'a'.repeat(190)}…`
    set({ entries: [tool('Edit', cut)] })
    render(<ChatView {...withFiles} />)
    showCards()
    const name = screen.getByTitle(cut)
    expect(name.tagName).toBe('SPAN')
    expect(name).toHaveClass('text-accent')
  })

  it('a code block and a tool without a file are no links', () => {
    set({ entries: [say('```\nsrc/a.ts\n```'), tool('Grep', 'src/a.ts')] })
    render(
      <ThemeProvider>
        <ChatView {...withFiles} />
      </ThemeProvider>,
    )
    expect(
      screen.queryByRole('button', { name: /src\/a\.ts/ }),
    ).not.toBeInTheDocument()
  })

  it('an image inside a file link is its label, not a link', () => {
    set({ entries: [say('[![shot](https://h.test/a.png)](docs/a.md)')] })
    render(<ChatView {...withFiles} />)
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: '[image: h.test]' }),
    ).toBeInTheDocument()
  })

  it('a link dropped for a newer one says nothing', async () => {
    mockFollowPath.mockResolvedValue('stale')
    set({ entries: [say('`src/a.ts`')] })
    render(<ChatView {...withFiles} />)
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'src/a.ts' })),
    )
    expect(props.notify).not.toHaveBeenCalled()
    expect(showView).not.toHaveBeenCalled()
  })

  it('a file outside the folder the agent named opens in Files', async () => {
    mockFollowPath.mockResolvedValue('outside')
    mockOpenOutside.mockResolvedValue(null)
    set({ entries: [say('`/tmp/s/n.md`')] })
    render(<ChatView {...withFiles} />)
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: '/tmp/s/n.md' })),
    )
    expect(mockOpenOutside).toHaveBeenCalledWith('0', '/tmp/s/n.md', {
      readOnly: false,
    })
    expect(showView).toHaveBeenCalledWith(FILES_VIEW_ID)
    expect(props.notify).not.toHaveBeenCalled()
  })

  it('outside, not opened: says why and stays', async () => {
    mockFollowPath.mockResolvedValue('outside')
    mockOpenOutside.mockResolvedValue('chat.view.outside')
    set({ entries: [say('`/tmp/s/n.md`')] })
    render(<ChatView {...withFiles} readOnly />)
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: '/tmp/s/n.md' })),
    )
    expect(mockOpenOutside).toHaveBeenCalledWith('0', '/tmp/s/n.md', {
      readOnly: true,
    })
    expect(props.notify).toHaveBeenCalledWith(
      "This file is outside the pane's folder",
    )
    expect(showView).not.toHaveBeenCalled()
  })

  it.each([
    ['missing', 'Not found'],
    ['failed', "This link can't be opened"],
  ])('%s: says so and stays', async (result, notice) => {
    mockFollowPath.mockResolvedValue(result)
    set({ entries: [say('`src/a.ts`')] })
    render(<ChatView {...withFiles} />)
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'src/a.ts' })),
    )
    expect(props.notify).toHaveBeenCalledWith(notice)
    expect(showView).not.toHaveBeenCalled()
  })

  it('without a Files view, paths are plain text', () => {
    set({ entries: [say('`src/a.ts` [g](docs/g.md)'), tool('Read', 'a/b.ts')] })
    render(<ChatView {...props} />)
    showCards()
    // No path is a link (the step's own line names its file, as its words)
    for (const name of ['src/a.ts', 'g', 'a/b.ts']) {
      expect(screen.queryByRole('button', { name })).toBeNull()
    }
    expect(screen.getByText('src/a.ts')).toBeInTheDocument()
    expect(screen.getByText('a/b.ts')).toHaveAttribute('title', 'a/b.ts')
  })
})

describe('ChatView runs of steps', () => {
  const bash = (id: string, result?: string): TranscriptEntry => ({
    id,
    role: 'assistant',
    parts: [
      {
        kind: 'tool',
        tool: 'Bash',
        toolId: id,
        result,
        detail: { command: id },
      },
    ],
  })

  it('folds three steps in a row into one line, which opens', () => {
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3', 'r3')],
      status: 'idle',
    })
    render(<ChatView {...props} />)
    expect(screen.getByText('· 3 commands')).toBeInTheDocument()
    expect(screen.queryByText('Ran c1')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /3 commands/ }))
    expect(screen.getByText('Ran c1')).toBeInTheDocument()
  })

  it('a live run keeps what the reader opened in it as it grows', () => {
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2')],
      status: 'working',
    })
    const { rerender } = render(<ChatView {...props} />)
    // A call alone is a run already, one line a step
    expect(
      screen.getByRole('button', { name: /^Working… · 2 commands/ }),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Ran c1' }))
    fireEvent.click(screen.getByText('Output · 1 line'))
    expect(screen.getByText('r1')).toBeInTheDocument()
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3')],
      status: 'working',
    })
    rerender(<ChatView {...props} />)
    const run = screen.getByRole('button', { name: /^Working… · 3 commands/ })
    expect(run).toHaveAttribute('aria-expanded', 'true')
    // The card the reader opened stays open; the others are a line each
    expect(screen.getByText('r1')).toBeInTheDocument()
    expect(screen.getByText('Ran c2')).toBeInTheDocument()
    // Done, the run the reader was in stays open until folded
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3', 'r3')],
      status: 'idle',
    })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('Ran c3')).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: /^Worked · 3 commands/ }),
    )
    expect(screen.queryByText('Ran c3')).toBeNull()
  })

  it('a live run folds once the agent is done, the reader at the bottom', () => {
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3')],
      status: 'working',
    })
    const { rerender } = render(<ChatView {...props} />)
    expect(screen.getByText('Ran c3')).toBeInTheDocument()
    set({
      entries: [
        entry(0),
        bash('c1', 'r1'),
        bash('c2', 'r2'),
        bash('c3', 'r3'),
        { id: 'a', role: 'assistant', parts: [{ kind: 'text', text: 'Done' }] },
      ],
      status: 'idle',
    })
    rerender(<ChatView {...props} />)
    expect(screen.queryByText('Ran c3')).toBeNull()
    expect(
      screen.getByRole('button', { name: /^Worked · 3 commands/ }),
    ).toHaveAttribute('aria-expanded', 'false')
  })

  it('a run of a turn waiting on the reader, or of no status, stays open', () => {
    const turn = (status?: 'working' | 'blocked') =>
      set({
        entries: [
          entry(0),
          bash('c1', 'r1'),
          bash('c2', 'r2'),
          bash('c3', 'r3'),
          {
            id: 'a',
            role: 'assistant',
            parts: [{ kind: 'text', text: 'Now editing' }],
          },
          bash('e1'),
        ],
        status,
      })
    // Seen live first
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3')],
      status: 'working',
    })
    const { rerender } = render(<ChatView {...props} />)
    turn('working')
    rerender(<ChatView {...props} />)
    expect(screen.getByText('Ran c3')).toBeInTheDocument()
    turn('blocked')
    rerender(<ChatView {...props} />)
    expect(screen.getByText('Ran c3')).toBeInTheDocument()
    turn(undefined)
    rerender(<ChatView {...props} />)
    expect(screen.getByText('Ran c3')).toBeInTheDocument()
  })

  it('a live run waiting on the reader says so', () => {
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3')],
      status: 'blocked',
    })
    render(<ChatView {...props} />)
    expect(
      screen.getByRole('button', { name: /^Needs you · 3 commands/ }),
    ).toHaveAttribute('aria-expanded', 'true')
  })

  it("a run is timed up to the agent's next entry, never the reader's", () => {
    const timed = (e: TranscriptEntry, ts: string) => ({ ...e, ts })
    set({
      entries: [
        timed(entry(0), '2026-01-01T00:00:00Z'),
        timed(bash('c1', 'r1'), '2026-01-01T00:00:00Z'),
        timed(bash('c2', 'r2'), '2026-01-01T00:00:05Z'),
        timed(bash('c3', 'r3'), '2026-01-01T00:00:09Z'),
        {
          id: 'a',
          role: 'assistant',
          ts: '2026-01-01T00:00:12Z',
          parts: [{ kind: 'text', text: 'Done' }],
        },
        timed(bash('d1', 'r'), '2026-01-01T00:01:00Z'),
        timed(bash('d2', 'r'), '2026-01-01T00:01:01Z'),
        timed(bash('d3', 'r'), '2026-01-01T00:01:02Z'),
        { ...entry(2), ts: '2026-01-01T05:00:00Z' },
      ],
      status: 'idle',
    })
    render(<ChatView {...props} />)
    expect(
      screen.getByRole('button', { name: /^Worked for 12s · 3 commands/ }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: /^Worked · 3 commands/ }),
    ).toBeInTheDocument()
  })

  it('read above when the agent is done, a run stays open until the bottom', () => {
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3')],
      status: 'working',
    })
    const { rerender } = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3', 'r3')],
      status: 'idle',
    })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('Ran c3')).toBeInTheDocument()
    layout(list, { scrollTop: 800 })
    fireEvent.scroll(list)
    expect(screen.queryByText('Ran c3')).toBeNull()
  })

  it('a run focused inside stays open once the agent is done', () => {
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3')],
      status: 'working',
    })
    const { rerender } = render(<ChatView {...props} />)
    fireEvent.focus(screen.getByRole('button', { name: 'Ran c2' }))
    // Kept once: another click changes nothing
    fireEvent.click(screen.getByText('Ran c2'))
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3', 'r3')],
      status: 'idle',
    })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('Ran c3')).toBeInTheDocument()
  })

  it('a call left without a result keeps nothing open once the agent is idle', () => {
    set({
      entries: [entry(0), bash('c1', 'r1'), bash('c2', 'r2'), bash('c3')],
      status: 'idle',
    })
    render(<ChatView {...props} />)
    expect(screen.queryByText('c3')).toBeNull()
  })

  it('read above, a live run longer than the window keeps its tail as the window moves', () => {
    const steps = (n: number) =>
      Array.from({ length: n }, (_, i) => bash(`cmd${i}`, 'r'))
    set({
      entries: [entry(0), ...steps(RENDER_WINDOW + 10)],
      status: 'working',
    })
    const { rerender } = render(<ChatView {...props} />)
    const last = RENDER_WINDOW + 9
    expect(screen.getByText(`Ran cmd${last - 5}`)).toBeInTheDocument()
    expect(screen.queryByText(`Ran cmd${last - 6}`)).toBeNull()
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    // Each new step moves the window down one entry
    set({
      entries: [entry(0), ...steps(RENDER_WINDOW + 12)],
      status: 'working',
    })
    rerender(<ChatView {...props} />)
    expect(screen.getByText(`Ran cmd${last - 5}`)).toBeInTheDocument()
    expect(screen.getByText(`Ran cmd${last + 2}`)).toBeInTheDocument()
  })

  it('a run the window hides whole is not drawn', () => {
    set({
      entries: [
        bash('c1', 'r'),
        bash('c2', 'r'),
        bash('c3', 'r'),
        ...entries(RENDER_WINDOW),
      ],
      status: 'idle',
    })
    render(<ChatView {...props} />)
    expect(screen.queryByText('· 3 commands')).toBeNull()
  })

  it('without a status, a call waiting for its result keeps the last run open', () => {
    set({ entries: [entry(0), bash('c1', 'r'), bash('c2', 'r'), bash('c3')] })
    render(<ChatView {...props} />)
    expect(screen.getByText('Ran c1')).toBeInTheDocument()
  })

  it('a run cut by the window down to its thinking shows that as it is', () => {
    const think: TranscriptEntry = {
      id: 'th',
      role: 'assistant',
      parts: [{ kind: 'thinking', text: 'hm' }],
    }
    set({
      entries: [
        bash('c1', 'r'),
        bash('c2', 'r'),
        think,
        ...entries(RENDER_WINDOW - 1),
      ],
      status: 'idle',
    })
    render(<ChatView {...props} />)
    expect(screen.getByText('Thinking')).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(screen.getByText('· 2 commands')).toBeInTheDocument()
  })

  it('a run cut by the window shows its part, and grows as more is shown', () => {
    set({
      entries: [
        bash('c1', 'r'),
        bash('c2', 'r'),
        bash('c3', 'r'),
        bash('c4', 'r'),
        ...entries(RENDER_WINDOW - 3),
      ],
      status: 'idle',
    })
    render(<ChatView {...props} />)
    expect(screen.getByText('· 3 commands')).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(screen.getByText('· 4 commands')).toBeInTheDocument()
  })
})

describe('ChatView agent state', () => {
  it('the header shows the agent status', () => {
    set({ entries: entries(1), status: 'blocked' })
    render(<ChatView {...props} />)
    expect(
      screen.getByRole('img', { name: 'Agent blocked' }),
    ).toBeInTheDocument()
  })

  it('only view-only shows the dialog here, without buttons', () => {
    const dialog: AgentPrompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    promptStore.prompt = dialog
    set({ entries: entries(1) })
    const { rerender } = render(<ChatView {...props} />)
    // The composer shows the card; the view reads the dialog (one poll
    // with the composer's) only for the questions above it
    expect(promptStore.pane).toBe('0')
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(screen.queryByRole('region', { name: 'Bash command' })).toBeNull()
    rerender(<ChatView {...props} readOnly />)
    expect(promptStore.pane).toBe('0')
    expect(
      screen.getByRole('region', { name: 'Bash command' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Yes/ })).toBeNull()
  })

  it('shows no reply being written by default', () => {
    promptStore.activity = { label: 'Pondering', writing: 'I will read it.' }
    set({ entries: entries(1), status: 'working' })
    const { container } = render(<ChatView {...props} />)
    expect(screen.queryByText('✦ Claude Code is writing…')).toBeNull()
    expect(container.querySelector('[data-chat-writing]')).toBeNull()
  })

  it('shows the reply the agent is writing until the transcript has it', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWritingPreview: true }),
    )
    onTestFinished(() => localStorage.removeItem('termote-settings'))
    promptStore.activity = {
      label: 'Pondering',
      writing: 'I will read the failing\ntest first.\n\nThen the fix.',
    }
    set({ entries: entries(1), status: 'working' })
    const { rerender } = render(<ChatView {...props} />)
    expect(screen.getByText('✦ Claude Code is writing…')).toBeInTheDocument()
    // Its paragraphs stay apart, never drawn as a newline mark
    expect(
      screen.getByText(/I will read the failing test first\./).textContent,
    ).toBe('I will read the failing test first.\n\nThen the fix.')
    // The transcript got the block: the reply shows in its place
    set({
      entries: [
        ...entries(1),
        {
          id: 'w',
          role: 'assistant',
          parts: [
            {
              kind: 'text',
              text: 'I will read the **failing** test first.\n\nThen the fix.',
            },
          ],
        },
      ],
      status: 'working',
    })
    rerender(<ChatView {...props} />)
    expect(screen.queryByText('✦ Claude Code is writing…')).toBeNull()
  })

  it('adds no layout to the conversation by default (Classic)', () => {
    set({ entries: entries(1), status: 'idle' })
    const { container } = render(<ChatView {...props} />)
    expect(container.querySelector('[data-chat-layout]')).toBeNull()
  })

  it('marks the conversation with a chosen layout', () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatLayout: 'bubbles' }),
    )
    try {
      set({ entries: entries(1), status: 'idle' })
      const { container } = render(<ChatView {...props} />)
      expect(
        container.querySelector('[data-chat-layout="bubbles"]'),
      ).not.toBeNull()
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  it('shows the working line under the conversation while the agent works', () => {
    promptStore.activity = {
      label: 'Incubating',
      elapsed: 73,
      phase: 'hooks',
      detail: 'running Stop hooks… 0/3',
      tokens: '15.8k',
    }
    set({ entries: entries(1), status: 'working' })
    const { rerender } = render(<ChatView {...props} />)
    expect(screen.getByText('Incubating…').parentElement).toHaveTextContent(
      'Incubating… · running Stop hooks… 0/3 · 1m 13s · ↓ 15.8k tokens',
    )
    // Read out by phase, not by the second
    expect(screen.getByRole('status')).toHaveTextContent(
      'Incubating… running Stop hooks… 0/3',
    )
    // Not while a dialog is open, nor once the turn is over
    promptStore.prompt = {
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    rerender(<ChatView {...props} />)
    expect(screen.queryByText('Incubating…')).toBeNull()
    promptStore.prompt = null
    set({ entries: entries(2), status: 'idle' })
    rerender(<ChatView {...props} />)
    expect(screen.queryByText('Incubating…')).toBeNull()
  })

  it('says what still runs once the turn is done', () => {
    promptStore.activity = {
      label: 'Cogitated',
      elapsed: 336,
      background: '2 shells',
    }
    set({ entries: entries(1), status: 'idle' })
    const { rerender } = render(<ChatView {...props} />)
    expect(screen.getByRole('status')).toHaveTextContent(
      'Turn done · 2 shells still running',
    )
    expect(promptStore.livePane).toBe('0')
    // Not while a dialog is open
    promptStore.prompt = {
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    rerender(<ChatView {...props} />)
    expect(screen.queryByText(/still running/)).toBeNull()
    // Working again: the end line read late is no working line
    promptStore.prompt = null
    set({ entries: entries(1), status: 'working' })
    rerender(<ChatView {...props} />)
    expect(screen.queryByText(/still running/)).toBeNull()
    expect(screen.queryByText('Cogitated…')).toBeNull()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Claude Code is working…',
    )
    // Done with nothing left running: no row
    promptStore.activity = null
    set({ entries: entries(2), status: 'idle' })
    rerender(<ChatView {...props} />)
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('with the chip on, a card above the composer lists what runs, no row', () => {
    localStorage.setItem('termote-settings', '{}')
    promptStore.activity = { label: 'Cogitated', background: '1 shell' }
    subagents.tree = {
      nodes: [
        {
          id: 'a1',
          type: 'code-reviewer',
          description: 'Review the parser',
          status: 'running',
          depth: 1,
          children: [],
        },
      ],
      commands: [
        {
          id: 'b1',
          title: 'Run the integration suite',
          kind: 'shell',
          startTs: new Date(Date.now() - 75_000).toISOString(),
        },
      ],
    }
    set({ entries: entries(1), status: 'idle' })
    const { container } = render(<ChatView {...props} />)
    const card = () => container.querySelector('[data-chat-running]')
    // No row in the conversation, no strip; the card waits for the chip
    const list = screen.getByRole('region', { name: 'Conversation' })
    expect(list).not.toHaveTextContent('still running')
    expect(screen.queryByText('1 subagent running')).toBeNull()
    expect(card()).toBeNull()
    const chip = renderHook(() => useChatRunningOpen('0'))
    act(() => chip.result.current[1](true))
    expect(card()).toHaveTextContent('1 shell running')
    expect(card()).toHaveTextContent('Run the integration suite')
    expect(card()).toHaveTextContent('shell · 1m 15s')
    expect(card()).toHaveTextContent('1 subagent running')
    // A subagent's row opens its conversation
    fireEvent.click(
      screen.getByRole('button', { name: /^Open the conversation/ }),
    )
    expect(
      screen.getByRole('dialog', { name: 'subagent sheet' }),
    ).toHaveTextContent('0/a1')
    // Esc closes it
    fireEvent.keyDown(card() as Element, { key: 'Escape' })
    expect(card()).toBeNull()
  })

  it('in the card, an OpenCode or view-only subagent has no conversation to open', () => {
    localStorage.setItem('termote-settings', '{}')
    subagents.tree = {
      nodes: [
        {
          id: 'r1',
          type: 'explore',
          status: 'running',
          depth: 1,
          children: [],
        },
      ],
    }
    set({ entries: entries(1) })
    const { rerender } = render(
      <ChatView
        {...props}
        session={{ ...props.session, agentName: 'opencode' }}
      />,
    )
    const chip = renderHook(() => useChatRunningOpen('0'))
    act(() => chip.result.current[1](true))
    expect(screen.getByText('explore')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /^Open the conversation/ }),
    ).toBeNull()
    rerender(<ChatView {...props} readOnly />)
    expect(screen.getByText('explore')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /^Open the conversation/ }),
    ).toBeNull()
  })

  it('the card names no command while the agent works or takes a message just sent', () => {
    localStorage.setItem('termote-settings', '{}')
    promptStore.activity = { label: 'Cogitated', background: '1 shell' }
    subagents.tree = {
      nodes: [],
      commands: [{ id: 'b1', title: 'pnpm test', kind: 'monitor' }],
    }
    set({ entries: entries(1), status: 'working' })
    const { container, rerender } = render(<ChatView {...props} />)
    const chip = renderHook(() => useChatRunningOpen('0'))
    act(() => chip.result.current[1](true))
    const card = () => container.querySelector('[data-chat-running]')
    // Nothing runs that the card shows: it closes by itself
    expect(card()).toBeNull()
    expect(chip.result.current[0]).toBe(false)
    set({ entries: entries(1), status: 'idle' })
    rerender(<ChatView {...props} />)
    act(() => chip.result.current[1](true))
    expect(card()).toHaveTextContent('pnpm test')
    expect(card()).toHaveTextContent('monitor')
    let key = 0
    act(() => {
      key = addOutgoing('0', 'go on', 'e0')
      settleOutgoing(key, 'sent')
    })
    expect(card()).toBeNull()
  })

  it('shows the messages waiting in the queue until the transcript has them', () => {
    const user = (id: string, text: string): TranscriptEntry => ({
      id,
      role: 'user',
      parts: [{ kind: 'text', text }],
    })
    promptStore.queued = ['first', 'second line one line two']
    set({ entries: [user('u1', 'run it')], status: 'working' })
    const { rerender } = render(<ChatView {...props} />)
    const list = screen.getByRole('list', { name: 'Queued' })
    expect(
      within(list)
        .getAllByRole('listitem')
        .map((li) => li.querySelector('p')?.textContent),
    ).toEqual(['first', 'second line one line two'])
    expect(promptStore.livePane).toBe('0')
    // Taken before the screen was read again: the transcript's copy only,
    // its lines matched to the screen's rows joined by a space
    set({
      entries: [
        user('u1', 'run it'),
        user('u2', 'first'),
        user('u3', 'second line one\nline two'),
      ],
      status: 'working',
    })
    rerender(<ChatView {...props} />)
    expect(screen.queryByRole('list', { name: 'Queued' })).toBeNull()
    // Not for an agent without a screen reader
    promptStore.queued = ['first']
    set({ entries: [], status: 'working' })
    rerender(
      <ChatView {...props} session={{ ...props.session, agentName: 'pi' }} />,
    )
    expect(screen.queryByRole('list', { name: 'Queued' })).toBeNull()
  })

  it('says the agent works when its screen gives no working line', () => {
    set({ entries: entries(1), status: 'working' })
    const { rerender } = render(<ChatView {...props} />)
    expect(screen.getByRole('status')).toHaveTextContent(
      'Claude Code is working…',
    )
    expect(promptStore.livePane).toBe('0')
    // An agent with no screen reader gets the row, without reading a screen
    rerender(
      <ChatView
        {...props}
        session={{ ...props.session, name: 'pi', agentName: 'pi' }}
      />,
    )
    expect(promptStore.livePane).toBeUndefined()
    expect(screen.getByRole('status')).toHaveTextContent('agent is working…')
  })

  it("shows a Claude session's running subagents under the conversation", () => {
    set({ entries: entries(1) })
    subagents.tree = {
      nodes: [
        {
          id: 'r1',
          type: 'seo-technical',
          status: 'running',
          tokens: 30_300,
          depth: 1,
          children: [],
        },
      ],
    }
    const { rerender } = render(<ChatView {...props} />)
    expect(subagents.panes).toContain('0')
    expect(
      screen.getByRole('button', { name: '1 subagent running' }),
    ).toBeInTheDocument()
    expect(screen.getByText('seo-technical')).toBeInTheDocument()
    // OpenCode's subagents are read as well
    subagents.panes = []
    rerender(
      <ChatView
        {...props}
        session={{ ...props.session, agentName: 'opencode' }}
      />,
    )
    expect(subagents.panes).toContain('0')
    // Another agent has no tree to read
    subagents.panes = []
    rerender(
      <ChatView
        {...props}
        session={{ ...props.session, agentName: 'codex' }}
      />,
    )
    expect(subagents.panes).toEqual([])
    expect(screen.queryByText('seo-technical')).toBeNull()
  })

  it("opens a Claude subagent's conversation, kept open when the strip goes", () => {
    set({ entries: entries(1) })
    const running = {
      id: 'r1',
      type: 'seo-technical',
      status: 'running' as const,
      depth: 1,
      children: [],
    }
    subagents.tree = { nodes: [running] }
    const { rerender } = render(<ChatView {...props} />)
    fireEvent.click(
      screen.getByRole('button', {
        name: 'Open the conversation of seo-technical',
      }),
    )
    expect(
      screen.getByRole('dialog', { name: 'subagent sheet' }),
    ).toHaveTextContent('0/r1')
    // The last running one ends: the strip goes, the sheet stays
    subagents.tree = { nodes: [{ ...running, status: 'done' }] }
    rerender(<ChatView {...props} />)
    expect(
      screen.queryByRole('button', { name: '1 subagent running' }),
    ).toBeNull()
    expect(
      screen.getByRole('dialog', { name: 'subagent sheet' }),
    ).toBeInTheDocument()
    // Another pane's Chat does not show it
    rerender(
      <ChatView {...props} session={{ ...props.session, paneId: '1' }} />,
    )
    expect(screen.queryByRole('dialog', { name: 'subagent sheet' })).toBeNull()
    rerender(<ChatView {...props} />)
    fireEvent.click(screen.getByRole('button', { name: 'close sheet' }))
    expect(screen.queryByRole('dialog', { name: 'subagent sheet' })).toBeNull()
  })

  it('has no subagent row to open for OpenCode or a view-only device', () => {
    set({ entries: entries(1) })
    subagents.tree = {
      nodes: [
        {
          id: 'r1',
          type: 'explore',
          status: 'running',
          depth: 1,
          children: [],
        },
      ],
    }
    const { rerender } = render(
      <ChatView
        {...props}
        session={{ ...props.session, agentName: 'opencode' }}
      />,
    )
    expect(screen.getByText('explore')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /^Open the conversation/ }),
    ).toBeNull()
    rerender(<ChatView {...props} readOnly />)
    expect(screen.getByText('explore')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /^Open the conversation/ }),
    ).toBeNull()
  })

  it('view-only does not read the dialog of an agent without input', () => {
    set({ entries: entries(1) })
    render(
      <ChatView
        {...props}
        readOnly
        session={{ ...props.session, name: 'pi', agentName: 'pi' }}
      />,
    )
    expect(promptStore.pane).toBeUndefined()
    expect(screen.getByText('agent')).toBeInTheDocument()
  })

  it('view-only reads the dialog of a Codex pane', () => {
    set({ entries: entries(1) })
    render(
      <ChatView
        {...props}
        readOnly
        session={{ ...props.session, name: 'codex', agentName: 'codex' }}
      />,
    )
    expect(promptStore.pane).toBe('0')
    expect(screen.getByText('Codex')).toBeInTheDocument()
  })

  it('names an agent it has no label for generically', () => {
    set({ error: 'no-session' })
    render(
      <ChatView {...props} session={{ ...props.session, agentName: 'pi' }} />,
    )
    expect(
      screen.getByText('No agent session found in this pane.'),
    ).toBeInTheDocument()
  })

  it('view-only on a pane-less session passes an empty pane id', () => {
    promptStore.prompt = { kind: 'unsupported', title: 'x' }
    set({ entries: entries(1) })
    render(
      <ChatView
        {...props}
        readOnly
        session={{ ...props.session, paneId: undefined }}
      />,
    )
    expect(screen.getByRole('region', { name: 'x' })).toBeInTheDocument()
  })
})

describe('ChatView: a message just sent', () => {
  afterEach(() => {
    vi.useRealTimers()
  })
  const said = (id: string, text: string): TranscriptEntry => ({
    id,
    role: 'user',
    parts: [{ kind: 'text', text }],
  })

  it('shows it at once, then the transcript message in its place', () => {
    set({ entries: [entry(0), entry(1)], status: 'idle' })
    const { rerender } = render(<ChatView {...props} />)
    let key = 0
    act(() => {
      key = addOutgoing('0', 'hello there', 'e0')
    })
    const bubble = () =>
      screen.queryByText('hello there')?.closest('[data-role]')
    expect(bubble()).toHaveAttribute('data-role', 'outgoing')
    expect(screen.getByText('Sending…')).toBeInTheDocument()
    // Sent: the agent's working row shows before its status says so
    act(() => settleOutgoing(key, 'sent'))
    expect(screen.queryByText('Sending…')).toBeNull()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Claude Code is working…',
    )
    // The transcript has it: drawn once, without a second fade
    set({
      entries: [entry(0), entry(1), said('u2', 'hello there')],
      status: 'working',
    })
    rerender(<ChatView {...props} />)
    expect(screen.getAllByText('hello there')).toHaveLength(1)
    expect(bubble()).toHaveAttribute('data-role', 'user')
    expect(bubble()).not.toHaveClass('motion-safe:starting:opacity-0')
    const left = renderHook(() => useOutgoing('0'))
    expect(left.result.current).toEqual([])
  })

  it('shows its images from the preview, without text when it has none', () => {
    set({ entries: [entry(0)], status: 'idle' })
    render(<ChatView {...props} />)
    act(() => {
      addOutgoing('0', '', 'e0', [
        { n: 1, thumb: 'data:image/png;base64,AA==' },
        { n: 2, thumb: null },
      ])
    })
    // No number: the agent gives it its own
    const [first, second] = screen.getAllByRole('img', { name: 'Image' })
    expect(first.querySelector('img')).toHaveAttribute(
      'src',
      'data:image/png;base64,AA==',
    )
    expect(second.querySelector('img')).toBeNull()
    expect(screen.queryByText('#1')).toBeNull()
    const bubble = first.closest('[data-role]') as HTMLElement
    expect(bubble).toHaveAttribute('data-role', 'outgoing')
    expect(bubble.querySelectorAll('p.whitespace-pre-wrap')).toHaveLength(0)
  })

  it('finds one with images in the queue by its text, its image kept there', () => {
    vi.useFakeTimers()
    set({ entries: [entry(0)], status: 'working' })
    const { rerender } = render(<ChatView {...props} />)
    act(() => {
      settleOutgoing(
        addOutgoing('0', 'see this', 'e0', [
          { n: 1, thumb: 'data:image/png;base64,AA==', at: 0 },
        ]),
        'queued',
      )
    })
    const queue = () => screen.getByRole('list', { name: 'Queued' })
    const preview = () =>
      within(queue()).getByRole('img', { name: 'Image' }).querySelector('img')
    expect(within(queue()).getByText('see this')).toBeInTheDocument()
    expect(preview()).toHaveAttribute('src', 'data:image/png;base64,AA==')
    // The screen shows it with Claude Code's own number: still the preview
    promptStore.queued = ['[Image #3] see this']
    rerender(<ChatView {...props} />)
    expect(screen.getAllByText('see this')).toHaveLength(1)
    expect(preview()).toHaveAttribute('src', 'data:image/png;base64,AA==')
    expect(screen.queryByText(/\[Image #3\]/)).toBeNull()
    const kept = renderHook(() => useOutgoing('0'))
    expect(kept.result.current).toEqual([
      expect.objectContaining({ text: 'see this', seen: true }),
    ])
    // Long in the queue: kept past the time a message is dropped after
    act(() => vi.advanceTimersByTime(OUTGOING_EXPIRE_MS * 2))
    expect(preview()).toHaveAttribute('src', 'data:image/png;base64,AA==')
    // The transcript has it: drawn there, gone from the queue
    promptStore.queued = []
    set({
      entries: [entry(0), said('u1', '[Image #3] see this')],
      status: 'working',
    })
    rerender(<ChatView {...props} />)
    expect(screen.queryByRole('list', { name: 'Queued' })).toBeNull()
    expect(renderHook(() => useOutgoing('0')).result.current).toEqual([])
  })

  it('shows a message of the queue from elsewhere with its tokens as image chips', () => {
    set({ entries: [entry(0)], status: 'working' })
    promptStore.queued = ['look [Image #2] here']
    render(<ChatView {...props} />)
    const queue = screen.getByRole('list', { name: 'Queued' })
    expect(within(queue).getByText('look')).toBeInTheDocument()
    expect(within(queue).getByText('[image #2]')).toBeInTheDocument()
    expect(within(queue).getByText('here')).toBeInTheDocument()
  })

  it('shows one the agent queued in the queue, then as the screen shows it', () => {
    vi.useFakeTimers()
    set({ entries: [entry(0)], status: 'working' })
    const { rerender } = render(<ChatView {...props} />)
    act(() => {
      settleOutgoing(addOutgoing('0', 'next step', 'e0'), 'queued')
    })
    const list = screen.getByRole('list', { name: 'Queued' })
    expect(within(list).getByText('next step')).toBeInTheDocument()
    promptStore.queued = ['next step']
    rerender(<ChatView {...props} />)
    expect(screen.getAllByText('next step')).toHaveLength(1)
    // Gone from the queue without the transcript having it (taken out):
    // not shown again, dropped after a while
    promptStore.queued = []
    rerender(<ChatView {...props} />)
    expect(screen.queryByText('next step')).toBeNull()
    const left = renderHook(() => useOutgoing('0'))
    expect(left.result.current).toHaveLength(1)
    act(() => vi.advanceTimersByTime(OUTGOING_EXPIRE_MS))
    left.rerender()
    expect(left.result.current).toEqual([])
  })
})

describe('ChatView find', () => {
  const words = async (text: string) => {
    fireEvent.click(
      screen.getByRole('button', { name: 'Find in conversation' }),
    )
    fireEvent.change(screen.getByRole('textbox', { name: 'Find' }), {
      target: { value: text },
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, CHAT_FIND_DEBOUNCE + 20))
    })
  }

  it('draws an old message it goes to, and leaves the end', async () => {
    set({ entries: entries(RENDER_WINDOW + 50) })
    render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    expect(screen.queryByText('message 3')).toBeNull()
    layout(list, { scrollTop: 100 })
    await words('message 3')
    // Newest first: 39, 38, … 30, then 3
    fireEvent.click(screen.getByRole('button', { name: 'Newer message' }))
    expect(screen.getByText('message 3')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Scroll to bottom' }),
    ).toBeInTheDocument()
  })

  it('keeps the message found as others come in', async () => {
    const list = entries(RENDER_WINDOW + 50)
    set({ entries: list })
    const { rerender } = render(<ChatView {...props} />)
    layout(screen.getByRole('region', { name: 'Conversation' }), {
      scrollTop: 100,
    })
    await words('message 40')
    expect(screen.getByText('message 40')).toBeInTheDocument()
    set({ entries: [...list, entry(RENDER_WINDOW + 50)] })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('message 40')).toBeInTheDocument()
    expect(screen.getByText('message 200')).toBeInTheDocument()
  })

  it('reads older messages without drawing them', async () => {
    set({ entries: entries(2), before: 'b' })
    const { rerender } = render(<ChatView {...props} />)
    await words('older 1')
    expect(transcript.loadOlder).toHaveBeenCalledTimes(1)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 300 })
    const older = (i: number): TranscriptEntry => ({
      id: `o${i}`,
      role: 'user',
      parts: [{ kind: 'text', text: `older ${i}` }],
    })
    set({ entries: [older(2), ...entries(2)], before: 'c' })
    rerender(<ChatView {...props} />)
    expect(screen.queryByText('older 2')).toBeNull()
    expect(list.scrollTop).toBe(300)
    expect(transcript.loadOlder).toHaveBeenCalledTimes(2)
    // One that comes in pushes out none of those shown
    set({ entries: [older(2), ...entries(3)], before: 'c' })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('message 0')).toBeInTheDocument()
    expect(screen.getByText('message 2')).toBeInTheDocument()
    expect(screen.queryByText('older 2')).toBeNull()
    // The one looked for: drawn with those after it
    set({ entries: [older(0), older(1), older(2), ...entries(3)] })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('older 1')).toBeInTheDocument()
    expect(screen.getByText('older 2')).toBeInTheDocument()
    expect(screen.queryByText('older 0')).toBeNull()
  })
})

describe('ChatView older entries', () => {
  it('keeps the entry being read in place when older ones arrive', () => {
    set({ entries: entries(2), before: 'b' })
    const { rerender } = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollHeight: 1000, scrollTop: 0 })
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(transcript.loadOlder).toHaveBeenCalledTimes(1)
    // A second request while waiting does nothing
    fireEvent.scroll(list)
    expect(transcript.loadOlder).toHaveBeenCalledTimes(1)
    set({ entries: entries(2), before: 'b', loadingOlder: true })
    rerender(<ChatView {...props} />)
    // Two older entries come in front, all of them shown
    const older: TranscriptEntry[] = [
      { id: 'o1', role: 'user', parts: [{ kind: 'text', text: 'older 1' }] },
      { id: 'o2', role: 'user', parts: [{ kind: 'text', text: 'older 2' }] },
    ]
    Object.defineProperty(list, 'scrollHeight', {
      configurable: true,
      value: 1400,
    })
    set({ entries: [...older, ...entries(2)] })
    rerender(<ChatView {...props} />)
    expect(screen.getByText('older 1')).toBeInTheDocument()
    expect(list.scrollTop).toBe(400)
  })

  it('nothing coming back lets the next request through', () => {
    set({ entries: entries(2), before: 'b' })
    const { rerender } = render(<ChatView {...props} />)
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    set({ entries: entries(2), before: 'b', loadingOlder: true })
    rerender(<ChatView {...props} />)
    set({ entries: entries(2), before: 'b' })
    rerender(<ChatView {...props} />)
    fireEvent.click(
      screen.getByRole('button', { name: 'Show earlier messages' }),
    )
    expect(transcript.loadOlder).toHaveBeenCalledTimes(2)
  })

  it('at the top with nothing older, scrolling asks for nothing', () => {
    set({ entries: entries(2) })
    render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    layout(list, { scrollTop: 0 })
    fireEvent.scroll(list)
    expect(transcript.loadOlder).not.toHaveBeenCalled()
  })

  it('shows the hidden characters of the pane label', () => {
    set({ entries: entries(1) })
    render(
      <ChatView
        {...props}
        session={{
          ...props.session,
          paneId: 'p2',
          panes: [
            { id: 'p1', label: 'claude', hasAgent: true },
            { id: 'p2', label: 'rev\u202eiewer', hasAgent: true },
          ],
        }}
      />,
    )
    expect(
      screen.getByText('Claude Code · rev⟨U+202E⟩iewer'),
    ).toBeInTheDocument()
  })

  it('a split tab names the pane in the header', () => {
    set({ entries: entries(1) })
    render(
      <ChatView
        {...props}
        session={{
          ...props.session,
          paneId: 'p2',
          panes: [
            { id: 'p1', label: 'claude', hasAgent: true },
            { id: 'p2', label: 'reviewer', hasAgent: true },
          ],
        }}
      />,
    )
    expect(screen.getByText('Claude Code · reviewer')).toBeInTheDocument()
  })

  it('a one-pane tab names its pane only when the user named it', () => {
    set({ entries: entries(1) })
    const one = (name?: string) => (
      <ChatView
        {...props}
        session={{
          ...props.session,
          paneId: 'p1',
          panes: [{ id: 'p1', label: name ?? 'claude', name, hasAgent: true }],
        }}
      />
    )
    const { rerender } = render(one('api'))
    expect(screen.getByText('Claude Code · api')).toBeInTheDocument()
    rerender(one())
    expect(screen.queryByText(/Claude Code · /)).toBeNull()
  })
})

describe('ChatView resizing', () => {
  it('a list that shrinks while at the bottom stays at the bottom', () => {
    let fire: (() => void) | undefined
    const disconnect = vi.fn()
    const observe = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          fire = cb
        }
        observe = observe
        disconnect = disconnect
      },
    )
    set({ entries: entries(3) })
    const { unmount } = render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    // The box, and its content: a diagram drawn late makes it taller
    expect(observe).toHaveBeenCalledWith(list)
    expect(observe).toHaveBeenCalledWith(list.firstElementChild)
    layout(list, { scrollTop: 800 })
    fireEvent.scroll(list)
    layout(list, { scrollHeight: 1100, scrollTop: 800 })
    act(() => fire!())
    expect(list.scrollTop).toBe(1100)
    // Reading above: a resize leaves the position alone
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    act(() => fire!())
    expect(list.scrollTop).toBe(100)
    unmount()
    expect(disconnect).toHaveBeenCalled()
    vi.unstubAllGlobals()
  })
})

describe('ChatView reading above', () => {
  it('content growing above the entry being read keeps it in place', () => {
    let fire: (() => void) | undefined
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          fire = cb
        }
        observe() {}
        disconnect() {}
      },
    )
    set({ entries: entries(3) })
    render(<ChatView {...props} />)
    const list = screen.getByRole('region', { name: 'Conversation' })
    const [first, second] = (list.firstElementChild as Element).children
    // Where each sits in the window: the list from 0, the first entry above it
    const tops = new Map<Element, number>([
      [list, 0],
      [first, -100],
      [second, 20],
    ])
    for (const el of [list, first, second]) {
      el.getBoundingClientRect = () =>
        ({ top: tops.get(el), height: 50 }) as DOMRect
    }
    layout(list, { scrollTop: 100 })
    fireEvent.scroll(list)
    // A diagram above it is drawn: the entry moves down by 40
    tops.set(second, 60)
    act(() => fire!())
    expect(list.scrollTop).toBe(140)
    // Nothing on screen to hold: the position is left alone
    tops.set(first, -300)
    tops.set(second, -200)
    fireEvent.scroll(list)
    act(() => fire!())
    expect(list.scrollTop).toBe(140)
    vi.unstubAllGlobals()
  })
})

describe('ChatView diagrams', () => {
  it('a diagram waits to come near the conversation, not the page', () => {
    let root: Element | null | undefined
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(_cb: unknown, opts: IntersectionObserverInit) {
          root = opts.root as Element | null
        }
        observe() {}
        disconnect() {}
      },
    )
    set({
      entries: [
        {
          id: 'm',
          role: 'assistant',
          parts: [
            { kind: 'text', text: '```mermaid\nflowchart LR\n  A --> B\n```' },
          ],
        },
      ],
    })
    render(
      <ThemeProvider>
        <ChatView {...props} />
      </ThemeProvider>,
    )
    expect(root).toBe(screen.getByRole('region', { name: 'Conversation' }))
    expect(screen.getByText('Rendering diagram…')).toBeInTheDocument()
    vi.unstubAllGlobals()
  })
})

describe('OpenTerminalButton', () => {
  it('switches to the terminal view', () => {
    render(<OpenTerminalButton showView={showView} />)
    fireEvent.click(screen.getByRole('button', { name: 'Open terminal' }))
    expect(showView).toHaveBeenCalledWith('terminal')
  })
})

describe('ChatView without an agent', () => {
  const start = vi.fn()
  const takeQueued = vi.fn()
  const clearFirst = vi.fn()
  const idle: ViewProps = {
    ...props,
    mux: {
      backend: 'tmux',
      caps: {
        clientSideSelect: true,
        copyMode: false,
        agentChat: true,
        agentStart: true,
        agentStartCodex: true,
      },
    },
    session: {
      id: 'w1:t1',
      name: 'tab',
      icon: '',
      description: '',
      paneId: 'w1:p1',
      hasAgent: false,
      panes: [
        { id: 'w1:p1', label: 'Pane 1', hasAgent: false, command: 'bash' },
      ],
    },
    agentStart: { starts: {}, start, takeQueued, clearFirst },
  }
  const withStart = (
    kind: 'claude' | 'codex',
    phase: 'sending' | 'starting' | 'ready' | 'failed',
    error?: MessageKey,
  ): ViewProps => ({
    ...idle,
    agentStart: {
      starts: { 'w1:p1': { kind, phase, error, since: 0 } },
      start,
      takeQueued,
      clearFirst,
    },
  })

  it('offers every agent in the composer on an idle pane', () => {
    render(<ChatView {...idle} />)
    // No button per agent: the agent is the composer's chip
    expect(screen.queryByRole('button', { name: 'Codex' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    expect(
      screen.getAllByRole('menuitemradio').map((i) => i.textContent),
    ).toEqual(['Claude Code', 'Codex', 'OpenCode'])
  })

  it('offers only Claude Code and OpenCode when the server cannot start Codex', () => {
    const mux = {
      ...idle.mux,
      caps: { ...idle.mux.caps, agentStartCodex: false },
    }
    render(<ChatView {...idle} mux={mux} />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    expect(
      screen.getAllByRole('menuitemradio').map((i) => i.textContent),
    ).toEqual(['Claude Code', 'OpenCode'])
  })

  // The dialog that asks whether a command line is empty (jsdom has no
  // modal dialog)
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.removeAttribute('open')
    })
  })
  // A tmux pane named by its own id: the only one Chat runs commands in
  const tmuxIdle: ViewProps = {
    ...idle,
    mux: { ...idle.mux, caps: { ...idle.mux.caps, paneText: true } },
    session: {
      ...idle.session,
      paneId: '%1',
      panes: [{ id: '%1', label: 'Pane 1', hasAgent: false, command: 'bash' }],
    },
  }
  // The pane's text, the cursor at the end of its last line
  const atEnd = (text: string) => async () => ({
    text,
    lines: 1,
    truncated: false,
    cursor: { col: 0, row: 0, atEnd: true },
  })
  const send = async () => {
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    })
  }
  const answerDialog = async (name: 'It is empty' | 'Cancel') => {
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name }))
    })
  }
  const cleanShell = () => {
    clearShellRuns('%1')
    sessionStorage.clear()
    resetShellRunsForTest()
    mockPaneText.mockReset()
    mockSendKeys.mockReset()
  }

  it('offers Terminal in the composer only with Run commands from Chat on', async () => {
    mockPaneText.mockImplementation(atEnd('me@box:~$'))
    mockSendKeys.mockResolvedValue('typed')
    // Off by default: the agents alone, as without the setting
    expect(shellChatOffered(tmuxIdle)).toBe(false)
    const off = render(<ChatView {...tmuxIdle} />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    expect(
      screen.getAllByRole('menuitemradio').map((i) => i.textContent),
    ).toEqual(['Claude Code', 'Codex', 'OpenCode'])
    off.unmount()
    // On: Terminal after the agents, its message typed into the pane
    render(<ChatView {...tmuxIdle} shellChat />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    expect(
      screen.getAllByRole('menuitemradio').map((i) => i.textContent),
    ).toEqual(['Claude Code', 'Codex', 'OpenCode', 'Terminal'])
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Terminal' }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Command to run' }), {
      target: { value: 'ls' },
    })
    // The first command: the line is shown, typed only once said empty
    await send()
    expect(mockSendKeys).not.toHaveBeenCalled()
    expect(screen.getByText('me@box:~$')).toBeTruthy()
    await answerDialog('It is empty')
    expect(mockSendKeys).toHaveBeenCalledWith(
      '%1',
      'ls\r',
      expect.any(AbortSignal),
    )
    expect(start).not.toHaveBeenCalled()
    expect(shellChatOffered({ ...tmuxIdle, shellChat: true })).toBe(true)
    cleanShell()
  })

  it('never types after text on the command line: ready: echo > sends no keys', async () => {
    mockSendKeys.mockResolvedValue('typed')
    // PS1='ready: ', confirmed empty before; now "echo >" is typed after it
    rememberPrompt('%1', 'ready:')
    mockPaneText.mockImplementation(atEnd('out\nready: echo >'))
    const shell = {
      ...tmuxIdle,
      mux: {
        ...tmuxIdle.mux,
        caps: { ...tmuxIdle.mux.caps, agentStart: false },
      },
      agentStart: undefined,
      shellChat: true,
    }
    // Chat is offered on the idle shell before its first command
    expect(chatAvailable(shell)).toBe(true)
    render(<ChatView {...shell} />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Terminal' }))
    expect(
      screen.getAllByRole('menuitemradio').map((i) => i.textContent),
    ).toEqual(['Terminal'])
    fireEvent.change(screen.getByRole('textbox', { name: 'Command to run' }), {
      target: { value: 'pwd' },
    })
    // Not the prompt confirmed: asked about, and refused when not confirmed
    await send()
    expect(screen.getByText('ready: echo >')).toBeTruthy()
    await answerDialog('Cancel')
    expect(screen.getByRole('alert').textContent).toMatch(
      /Type or clear the command line in the terminal first/,
    )
    expect(mockSendKeys).not.toHaveBeenCalled()
    // The cursor not at the end of the line: refused, nothing asked
    mockPaneText.mockImplementation(async () => ({
      text: 'ready: echo >',
      lines: 1,
      truncated: false,
      cursor: { col: 3, row: 0, atEnd: false },
    }))
    await send()
    expect(screen.queryByText('ready: echo >')).toBeNull()
    expect(mockSendKeys).not.toHaveBeenCalled()
    // Confirmed, but the line changed before the typing: not typed
    mockPaneText
      .mockImplementationOnce(atEnd('ready: x'))
      .mockImplementationOnce(atEnd('ready: xy'))
    await send()
    await answerDialog('It is empty')
    expect(screen.getByRole('alert').textContent).toMatch(/Type or clear/)
    expect(mockSendKeys).not.toHaveBeenCalled()
    // At the prompt confirmed: not typed by the server, said
    mockPaneText.mockImplementation(atEnd('ready:'))
    mockSendKeys.mockResolvedValueOnce('refused')
    await send()
    expect(screen.getByRole('alert').textContent).toMatch(/not typed/)
    // No answer said whether it was typed: look before sending again
    mockSendKeys.mockResolvedValueOnce('unknown')
    await send()
    expect(screen.getByRole('alert').textContent).toMatch(/could not tell/)
    // A refusal on the read after a confirmation is said as it is
    mockPaneText
      .mockImplementationOnce(atEnd('ready: z'))
      .mockImplementationOnce(async () => {
        throw new Error('offline')
      })
    await send()
    await answerDialog('It is empty')
    expect(screen.getByRole('alert').textContent).toMatch(/not typed/)
    await send()
    expect(mockSendKeys).toHaveBeenLastCalledWith(
      '%1',
      'pwd\r',
      expect.any(AbortSignal),
    )
    // The commands, then the composer again under them
    expect(
      screen.getByRole('log', { name: 'Commands in this pane' }),
    ).toBeTruthy()
    cleanShell()
  })

  // Pane %1 with Terminal picked and "ls" written, its line shown to confirm
  const askAbout = async (line: string) => {
    mockPaneText.mockImplementation(atEnd(line))
    mockSendKeys.mockResolvedValue('typed')
    const view = render(<ChatView {...tmuxIdle} shellChat />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Terminal' }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Command to run' }), {
      target: { value: 'ls' },
    })
    await send()
    expect(screen.getByText(line)).toBeTruthy()
    return view
  }

  it('ends a question about a command line when another pane shows', async () => {
    const { rerender } = await askAbout('me@box:~$')
    const paneB = {
      ...tmuxIdle.session,
      id: 'w1:t2',
      paneId: '%2',
      panes: [{ id: '%2', label: 'Pane 2', hasAgent: false, command: 'bash' }],
    }
    await act(async () => {
      rerender(<ChatView {...tmuxIdle} session={paneB} shellChat />)
    })
    // Closed unanswered: nothing typed in the pane left, its line not kept
    expect(screen.queryByText('me@box:~$')).toBeNull()
    expect(screen.queryByRole('button', { name: 'It is empty' })).toBeNull()
    expect(mockSendKeys).not.toHaveBeenCalled()
    expect(isKnownPrompt('%1', 'me@box:~$')).toBe(false)
    cleanShell()
  })

  it('keeps no answer and types nothing when the device was cleared while asking', async () => {
    // Its sign-out listeners again (the test setup drops them)
    resetShellRunsForTest()
    await askAbout('me@box:~$')
    act(() => signedOut(true))
    await answerDialog('It is empty')
    expect(screen.getByRole('alert').textContent).toMatch(/Type or clear/)
    expect(isKnownPrompt('%1', 'me@box:~$')).toBe(false)
    expect(mockSendKeys).not.toHaveBeenCalled()
    expect(mockPaneText).toHaveBeenCalledTimes(1)
    cleanShell()
  })

  it('types after a confirmation only at the very line confirmed, not another known one', async () => {
    rememberPrompt('%1', 'other$')
    await askAbout('me@box:~$')
    // The pane shows another line, one confirmed before, by the retry
    mockPaneText.mockImplementation(atEnd('other$'))
    await answerDialog('It is empty')
    expect(screen.getByRole('alert').textContent).toMatch(/Type or clear/)
    expect(mockSendKeys).not.toHaveBeenCalled()
    cleanShell()
  })

  it('gives each pane its own composer: no choice or draft carried to another', () => {
    const paneB = {
      ...tmuxIdle.session,
      id: 'w1:t2',
      paneId: '%2',
      panes: [{ id: '%2', label: 'Pane 2', hasAgent: false, command: 'bash' }],
    }
    const { rerender } = render(<ChatView {...tmuxIdle} shellChat />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Terminal' }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Command to run' }), {
      target: { value: 'rm -rf build' },
    })
    rerender(<ChatView {...tmuxIdle} session={paneB} shellChat />)
    // Pane B opens on its agent with its own (empty) draft
    expect(screen.queryByRole('textbox', { name: 'Command to run' })).toBeNull()
    expect(
      (
        screen.getByRole('textbox', {
          name: /^Message to /,
        }) as HTMLTextAreaElement
      ).value,
    ).toBe('')
    expect(screen.queryByDisplayValue('rm -rf build')).toBeNull()
    cleanShell()
  })

  it('offers no Terminal on tmux for a pane named only by its tab, nor on Zellij or psmux', () => {
    // A tmux that gave no %N: the tab id stands for its focused pane
    const shell = { ...tmuxIdle, session: idle.session, shellChat: true }
    expect(shellChatOffered(shell)).toBe(false)
    // Zellij types through a client another stream can move; psmux reads
    // no pane text, nor does an unknown backend run commands
    for (const backend of ['zellij', 'psmux', '']) {
      expect(
        shellChatOffered({
          ...shell,
          mux: { ...shell.mux, backend },
          session: tmuxIdle.session,
        }),
      ).toBe(false)
    }
    // Herdr and herdr-core run them in the simple mode
    for (const backend of ['herdr', 'hc']) {
      expect(
        shellChatOffered({
          ...shell,
          mux: { ...shell.mux, backend },
          session: tmuxIdle.session,
        }),
      ).toBe(true)
    }
    render(<ChatView {...shell} />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    expect(
      screen.getAllByRole('menuitemradio').map((i) => i.textContent),
    ).toEqual(['Claude Code', 'Codex', 'OpenCode'])
  })

  it('shows the input to a running command, with no composer while it runs', async () => {
    mockPaneText.mockImplementation(async () => ({ text: '$ sleep 30' }))
    mockSendKeys.mockResolvedValue('typed')
    const running = {
      ...tmuxIdle,
      shellChat: true,
      session: {
        ...tmuxIdle.session,
        panes: [
          { id: '%1', label: 'Pane 1', hasAgent: false, command: 'sleep' },
        ],
      },
    }
    addShellRun('%1', 'sleep 30', AT)
    render(<ChatView {...running} />)
    expect(
      screen.getByRole('textbox', { name: 'Input to the running command' }),
    ).toBeTruthy()
    expect(screen.queryByRole('textbox', { name: 'Command to run' })).toBeNull()
    // Once a read found it still running, Ctrl+C is typed into that pane
    const stop = screen.getByRole('button', {
      name: 'Ctrl+C',
    }) as HTMLButtonElement
    await vi.waitFor(() => expect(stop.disabled).toBe(false))
    await act(async () => {
      fireEvent.click(stop)
    })
    expect(mockSendKeys).toHaveBeenCalledWith(
      '%1',
      '\x03',
      expect.any(AbortSignal),
    )
    cleanShell()
  })

  // The simple mode: Herdr and herdr-core, no cursor to know a prompt by
  const herdrIdle: ViewProps = {
    ...idle,
    mux: {
      ...idle.mux,
      backend: 'herdr',
      caps: { ...idle.mux.caps, paneText: true },
    },
    shellChat: true,
  }
  const paneText = (text: string) => async () => ({
    text,
    lines: 1,
    truncated: false,
  })
  const cleanSimple = () => {
    clearShellRuns('w1:p1')
    sessionStorage.clear()
    resetShellRunsForTest()
    mockPaneText.mockReset()
    mockSendKeys.mockReset()
  }
  const sendCommand = async (command: string) => {
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Terminal' }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Command to run' }), {
      target: { value: command },
    })
    await send()
  }

  it.each(['herdr', 'hc'])(
    'runs a command on %s without asking about the prompt, then shows the pane text',
    async (backend) => {
      mockPaneText.mockImplementation(paneText('me@box:~$'))
      mockSendKeys.mockResolvedValue('typed')
      const shell = { ...herdrIdle, mux: { ...herdrIdle.mux, backend } }
      expect(shellChatOffered(shell)).toBe(true)
      render(<ChatView {...shell} />)
      fireEvent.click(
        screen.getByRole('button', { name: 'Agent: Claude Code' }),
      )
      expect(
        screen.getAllByRole('menuitemradio').map((i) => i.textContent),
      ).toEqual(['Claude Code', 'Codex', 'OpenCode', 'Terminal'])
      fireEvent.click(screen.getByRole('menuitemradio', { name: 'Terminal' }))
      // Said how it is typed
      expect(screen.getByText(/as a keyboard types/)).toBeTruthy()
      fireEvent.change(
        screen.getByRole('textbox', { name: 'Command to run' }),
        {
          target: { value: 'ls' },
        },
      )
      mockPaneText.mockImplementation(paneText('me@box:~$ ls\na b\nme@box:~$'))
      await send()
      // No dialog: typed at once, with its Enter, into that pane
      expect(screen.queryByText('Is this command line empty?')).toBeNull()
      expect(mockSendKeys).toHaveBeenCalledWith(
        'w1:p1',
        'ls\r',
        expect.any(AbortSignal),
      )
      expect(start).not.toHaveBeenCalled()
      // The pane's text, read back, with the composer under it
      await vi.waitFor(() =>
        expect(screen.getByText(/me@box:~\$ ls\s+a b/)).toBeTruthy(),
      )
      expect(
        screen.getByRole('button', { name: 'Copy the terminal text' }),
      ).toBeTruthy()
      // The composer drawn under it holds no sent command to send again
      expect(
        (
          screen.getByRole('textbox', {
            name: 'Command to run',
          }) as HTMLTextAreaElement
        ).value,
      ).toBe('')
      cleanSimple()
    },
  )

  it.each([
    ['[sudo] password for me:', 'ls', /asking for a password/],
    ['me@box:~$', 'echo a\necho b', /one line at a time/],
  ])('types nothing at %j for %j', async (text, command, said) => {
    mockPaneText.mockImplementation(paneText(text))
    mockSendKeys.mockResolvedValue('typed')
    render(<ChatView {...herdrIdle} />)
    await sendCommand(command)
    expect(mockSendKeys).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toMatch(said)
    // Still the start composer: nothing was sent from here
    expect(screen.queryByRole('button', { name: 'Clear' })).toBeNull()
    cleanSimple()
  })

  it.each([
    ['refused', /not typed into the pane/],
    ['unknown', /look at the terminal/],
  ] as const)('tells a keys outcome %s apart', async (outcome, said) => {
    mockPaneText.mockImplementation(paneText('me@box:~$'))
    mockSendKeys.mockResolvedValue(outcome)
    render(<ChatView {...herdrIdle} />)
    await sendCommand('ls')
    expect(screen.getByRole('alert').textContent).toMatch(said)
    cleanSimple()
  })

  it('types nothing when the pane text cannot be read', async () => {
    mockPaneText.mockRejectedValue(new Error('down'))
    render(<ChatView {...herdrIdle} />)
    await sendCommand('ls')
    expect(mockSendKeys).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toMatch(
      /not typed into the pane/,
    )
    cleanSimple()
  })

  it('keeps the composer while a program runs, and Clear goes back to the start', async () => {
    mockPaneText.mockImplementation(paneText('$ sleep 30'))
    mockSendKeys.mockResolvedValue('typed')
    recordSentCommand('w1:p1', 'sleep 30')
    const running = {
      ...herdrIdle,
      session: {
        ...herdrIdle.session,
        panes: [
          { id: 'w1:p1', label: 'Pane 1', hasAgent: false, command: 'sleep' },
        ],
      },
    }
    // Chat stays offered while the command runs
    expect(shellChatOffered(running)).toBe(true)
    render(<ChatView {...running} />)
    await vi.waitFor(() => expect(screen.getByText('$ sleep 30')).toBeTruthy())
    // Text goes to the program as a keyboard's would: the composer stays
    fireEvent.change(screen.getByRole('textbox', { name: 'Command to run' }), {
      target: { value: 'y' },
    })
    await send()
    expect(mockSendKeys).toHaveBeenCalledWith(
      'w1:p1',
      'y\r',
      expect.any(AbortSignal),
    )
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    })
    expect(screen.queryByRole('button', { name: 'Clear' })).toBeNull()
    cleanSimple()
  })

  it('offers no Terminal on Herdr with Run commands from Chat off', () => {
    recordSentCommand('w1:p1', 'ls')
    render(<ChatView {...herdrIdle} shellChat={false} />)
    expect(screen.queryByRole('button', { name: 'Clear' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    expect(
      screen.getAllByRole('menuitemradio').map((i) => i.textContent),
    ).toEqual(['Claude Code', 'Codex', 'OpenCode'])
    expect(mockPaneText).not.toHaveBeenCalled()
    cleanSimple()
  })

  it('follows a start while the pane runs the agent but the snapshot has none yet', () => {
    render(
      <ChatView
        {...withStart('claude', 'starting')}
        session={{
          ...idle.session,
          panes: [
            { id: 'w1:p1', label: '', hasAgent: false, command: 'claude' },
          ],
        }}
      />,
    )
    expect(screen.getByRole('status').textContent).toBe(
      'Claude Code is starting…',
    )
  })

  it('says the agent is starting for a start whose message is no longer shown apart', () => {
    for (const kind of ['claude', 'codex'] as const) {
      const { unmount } = render(<ChatView {...withStart(kind, 'ready')} />)
      expect(screen.getByRole('status').textContent).toBe(
        `${kind === 'claude' ? 'Claude Code' : 'Codex'} is starting…`,
      )
      // Neither the composer nor the old dead end for Codex
      expect(screen.queryByRole('textbox')).toBeNull()
      expect(screen.queryByText(/in the terminal/)).toBeNull()
      unmount()
    }
  })

  it('once the agent runs with no session, says so rather than "starting"', () => {
    // A ready record without a first message is one whose conversation
    // already showed (clearFirst): it is not starting any more
    const p = withStart('claude', 'ready')
    set({ error: 'no-session' })
    render(
      <ChatView
        {...p}
        session={{ ...p.session, hasAgent: true, agentName: 'claude' }}
      />,
    )
    expect(screen.queryByText('Claude Code is starting…')).toBeNull()
    expect(
      screen.getByText('No Claude Code session found in this pane.'),
    ).toBeTruthy()
  })

  it('shows its trust dialog rather than "starting" while it asks', () => {
    const p = withStart('claude', 'ready')
    set({ error: 'no-session' })
    promptStore.prompt = {
      promptId: 'p1',
      kind: 'trust',
      title: 'Accessing workspace:',
      options: [{ index: 1, label: 'No, exit' }],
    }
    render(
      <ChatView
        {...p}
        readOnly
        session={{ ...p.session, hasAgent: true, agentName: 'claude' }}
      />,
    )
    expect(screen.queryByText('Claude Code is starting…')).toBeNull()
    expect(screen.getByText('Accessing workspace:')).toBeInTheDocument()
  })

  it('never says Claude Code is starting once its session has ended', () => {
    const p = withStart('claude', 'ready')
    const running = {
      ...p,
      session: { ...p.session, hasAgent: true, agentName: 'claude' },
    }
    // The session showed (no message sent yet)
    set({ sessionId: 's1' })
    const { rerender } = render(<ChatView {...running} />)
    expect(screen.getByText('No messages yet.')).toBeTruthy()
    // /exit: the session ends while the snapshot still shows the agent
    set({ error: 'no-session' })
    rerender(<ChatView {...running} />)
    expect(screen.queryByText('Claude Code is starting…')).toBeNull()
    expect(screen.getByText('One moment…')).toBeTruthy()
  })

  it('shows why a start was refused', () => {
    render(
      <ChatView
        {...withStart('claude', 'failed', 'dialogs.startAgent.gone')}
      />,
    )
    expect(screen.getByRole('alert').textContent).toBe('This pane is gone.')
  })

  it('offers nothing on a tab with no pane yet', () => {
    render(
      <ChatView {...idle} session={{ ...idle.session, paneId: undefined }} />,
    )
    expect(screen.getByText('No agent runs in this pane.')).toBeTruthy()
  })

  it('reads a tab with no pane as one without a start', () => {
    set({ error: 'no-session' })
    render(
      <ChatView
        {...withStart('claude', 'ready')}
        session={{
          ...idle.session,
          paneId: undefined,
          hasAgent: true,
          agentName: 'claude',
        }}
      />,
    )
    expect(
      screen.getByText('No Claude Code session found in this pane.'),
    ).toBeTruthy()
  })

  it('holds the Chat with the agent starting while the pane runs it', () => {
    render(
      <ChatView
        {...idle}
        chatHeld="starting"
        session={{
          ...idle.session,
          panes: [
            { id: 'w1:p1', label: '', hasAgent: false, command: 'claude' },
          ],
        }}
      />,
    )
    expect(screen.getByRole('status').textContent).toBe(
      'Claude Code is starting…',
    )
    // Neither the start composer nor "no agent" while held
    expect(screen.queryByRole('button', { name: 'Claude Code' })).toBeNull()
    expect(screen.queryByText('No agent runs in this pane.')).toBeNull()
  })

  it('holds the Chat with the neutral line for another command', () => {
    render(
      <ChatView
        {...idle}
        chatHeld="starting"
        session={{
          ...idle.session,
          panes: [{ id: 'w1:p1', label: '', hasAgent: false, command: 'node' }],
        }}
      />,
    )
    expect(screen.getByRole('status').textContent).toBe('One moment…')
  })

  it('holds the Chat with the neutral line while an agent quits', () => {
    // The command still reads as the agent that is leaving
    render(
      <ChatView
        {...idle}
        chatHeld="leaving"
        session={{
          ...idle.session,
          panes: [
            { id: 'w1:p1', label: '', hasAgent: false, command: 'claude' },
          ],
        }}
      />,
    )
    expect(screen.getByRole('status').textContent).toBe('One moment…')
  })

  it('shows the agent, not the hold, once the snapshot has it', () => {
    set({ error: 'no-session' })
    render(
      <ChatView
        {...idle}
        chatHeld="starting"
        session={{ ...idle.session, hasAgent: true, agentName: 'claude' }}
      />,
    )
    expect(screen.queryByText('One moment…')).toBeNull()
    expect(
      screen.getByText('No Claude Code session found in this pane.'),
    ).toBeTruthy()
  })

  it('offers nothing on a pane running something else', () => {
    render(
      <ChatView
        {...idle}
        session={{
          ...idle.session,
          panes: [{ id: 'w1:p1', label: '', hasAgent: false, command: 'vim' }],
        }}
      />,
    )
    expect(screen.getByText('No agent runs in this pane.')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Codex' })).toBeNull()
  })
})

describe('ChatView: starting with the first message', () => {
  const start = vi.fn()
  const takeQueued = vi.fn()
  const clearFirst = vi.fn()
  const herdr: ViewProps = {
    ...props,
    mux: {
      backend: 'herdr',
      caps: {
        clientSideSelect: true,
        copyMode: false,
        agentChat: true,
        agentStart: true,
        agentStartCodex: true,
        uploads: true,
      },
    },
    session: {
      id: 'w1:t1',
      name: 'tab',
      icon: '',
      description: '',
      paneId: 'w1:p1',
      hasAgent: false,
      panes: [
        { id: 'w1:p1', label: 'Pane 1', hasAgent: false, command: 'zsh' },
      ],
    },
    agentStart: { starts: {}, start, takeQueued, clearFirst },
  }
  const withFirst = (over: Partial<StartRecord> = {}): ViewProps => ({
    ...herdr,
    agentStart: {
      starts: {
        'w1:p1': {
          kind: 'claude',
          phase: 'starting',
          since: 0,
          first: 'fix the bug',
          ...over,
        },
      },
      start,
      takeQueued,
      clearFirst,
    },
  })
  const running = (p: ViewProps): ViewProps => ({
    ...p,
    session: { ...p.session, hasAgent: true, agentName: 'claude' },
  })

  it.each(['herdr', 'tmux', 'zellij', 'hc'] as const)(
    'shows the composer at once on %s and starts with the message',
    async (backend) => {
      start.mockResolvedValue(true)
      render(<ChatView {...herdr} mux={{ ...herdr.mux, backend }} />)
      expect(screen.queryByRole('button', { name: 'Codex' })).toBeNull()
      fireEvent.click(
        screen.getByRole('button', { name: 'Agent: Claude Code' }),
      )
      expect(screen.getAllByRole('menuitemradio')).toHaveLength(3)
      fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
      fireEvent.change(screen.getByRole('textbox', { name: /^Message to / }), {
        target: { value: 'hi' },
      })
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Send' }))
      })
      expect(start).toHaveBeenCalledWith(
        'w1:p1',
        'claude',
        expect.objectContaining({ text: 'hi' }),
        { mode: 'default', extraFlags: 0 },
      )
    },
  )

  it('offers no start where the server cannot start an agent (psmux)', () => {
    const mux = {
      ...herdr.mux,
      backend: 'psmux',
      caps: { ...herdr.mux.caps, agentStart: false },
    }
    render(<ChatView {...herdr} mux={mux} />)
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.getByText('No agent runs in this pane.')).toBeTruthy()
  })

  it('offers only Claude Code and OpenCode where Codex has no Chat view', () => {
    const mux = {
      ...herdr.mux,
      caps: { ...herdr.mux.caps, agentStartCodex: false },
    }
    render(<ChatView {...herdr} mux={mux} />)
    fireEvent.click(screen.getByRole('button', { name: 'Agent: Claude Code' }))
    expect(screen.getAllByRole('menuitemradio')).toHaveLength(2)
  })

  it('has no composer for a view-only device', () => {
    render(<ChatView {...herdr} readOnly />)
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Claude Code' })).toBeNull()
  })

  it('says why a start was refused under the composer', () => {
    render(
      <ChatView
        {...withFirst({
          phase: 'failed',
          error: 'dialogs.startAgent.gone',
          first: undefined,
        })}
      />,
    )
    expect(screen.getByRole('alert').textContent).toBe('This pane is gone.')
    expect(screen.getByRole('textbox', { name: /^Message to / })).toBeTruthy()
  })

  it('shows the bubble and a working row at once, with no starting screen', () => {
    for (const phase of ['sending', 'starting', 'ready'] as const) {
      const { unmount } = render(<ChatView {...withFirst({ phase })} />)
      expect(screen.getByText('fix the bug')).toBeTruthy()
      expect(screen.queryByText(/is starting/)).toBeNull()
      expect(screen.queryByRole('textbox')).toBeNull()
      expect(
        screen.getAllByText(/Claude Code is working|Working/).length,
      ).toBeGreaterThan(0)
      unmount()
    }
  })

  it('keeps the bubble while the Chat is held for the start', () => {
    render(
      <ChatView
        {...withFirst()}
        chatHeld="starting"
        session={{
          ...herdr.session,
          panes: [
            { id: 'w1:p1', label: '', hasAgent: false, command: 'claude' },
          ],
        }}
      />,
    )
    expect(screen.getByText('fix the bug')).toBeTruthy()
    // The first message reads in the column the conversation will have
    expect(
      screen.getByText('fix the bug').closest('[data-chat-column]'),
    ).toHaveClass('max-w-[960px]')
  })

  it('holds with the neutral line on a tab with no pane yet', () => {
    render(
      <ChatView
        {...withFirst()}
        chatHeld="starting"
        session={{ ...herdr.session, paneId: undefined }}
      />,
    )
    expect(screen.queryByText('fix the bug')).toBeNull()
  })

  it('keeps the bubble until the conversation shows it, then forgets it', () => {
    const p = running(withFirst({ phase: 'ready' }))
    set({ loaded: false })
    const { rerender } = render(<ChatView {...p} />)
    expect(screen.getByText('fix the bug')).toBeTruthy()
    set({ error: 'no-session' })
    rerender(<ChatView {...p} />)
    expect(screen.getByText('fix the bug')).toBeTruthy()
    // The session shows, empty for a moment
    set({ sessionId: 's1' })
    rerender(<ChatView {...p} />)
    expect(screen.getByText('fix the bug')).toBeTruthy()
    expect(clearFirst).not.toHaveBeenCalled()
    set({
      sessionId: 's1',
      entries: [
        {
          id: 'u',
          role: 'user',
          parts: [{ kind: 'text', text: 'fix the bug' }],
        },
      ],
    })
    rerender(<ChatView {...p} />)
    expect(clearFirst).toHaveBeenCalledWith('w1:p1')
  })

  it('shows the trust dialog, not the working row, while the agent asks', () => {
    set({ error: 'no-session' })
    promptStore.prompt = {
      promptId: 'p1',
      kind: 'trust',
      title: 'Accessing workspace:',
      options: [{ index: 1, label: 'No, exit' }],
    }
    const p = running(withFirst({ phase: 'ready' }))
    const { unmount } = render(<ChatView {...p} />)
    expect(screen.getByText('fix the bug')).toBeTruthy()
    expect(screen.queryByText(/working/i)).toBeNull()
    unmount()
    // View-only: the card itself, as before
    render(<ChatView {...p} readOnly />)
    expect(screen.getByText('Accessing workspace:')).toBeInTheDocument()
    promptStore.prompt = null
  })

  it('leaves a message the shell could not hand over to the terminal, with Copy', async () => {
    const p = withFirst({ kind: 'codex', phase: 'ready', inTerminal: true })
    render(
      <ChatView
        {...p}
        session={{ ...p.session, hasAgent: true, agentName: 'codex' }}
      />,
    )
    expect(screen.getByText(/could not hand it your message/)).toBeTruthy()
    // Copy reads the message itself
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copy message' }))
    })
    fireEvent.click(screen.getByRole('button', { name: 'Open terminal' }))
    expect(showView).toHaveBeenCalledWith('terminal')
  })

  it('never shows the bubble of another agent', () => {
    set({ error: 'no-session' })
    const p = withFirst({ kind: 'codex', phase: 'ready' })
    render(<ChatView {...running(p)} />)
    expect(screen.queryByText('fix the bug')).toBeNull()
  })
})

describe('ChatView session history', () => {
  const history = vi.fn()
  const resumed = vi.fn()
  const sessions = [
    {
      agent: 'claude',
      id: 'aaaaaaaa-0000-4000-8000-000000000001',
      title: 'Old work',
      titleSource: 'ai',
      cwd: '',
      updatedAt: new Date().toISOString(),
    },
  ]
  const posts: unknown[] = []
  beforeEach(() => {
    history.mockReset()
    resumed.mockReset()
    posts.length = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url.includes('/resume')) {
          posts.push(JSON.parse(init?.body as string))
          return new Response(JSON.stringify({ tabId: 't', paneId: 'p' }))
        }
        return new Response(JSON.stringify({ sessions, truncated: false }))
      }),
    )
    return () => vi.unstubAllGlobals()
  })
  const caps = {
    clientSideSelect: true,
    copyMode: false,
    agentChat: true,
    files: true,
    tasks: true,
  }
  const pane = (command: string): ViewProps => ({
    ...props,
    mux: { backend: 'tmux', caps },
    session: {
      id: 't1',
      name: 'tab',
      icon: '',
      description: '',
      paneId: 'p1',
      hasAgent: false,
      panes: [{ id: 'p1', label: 'Pane 1', hasAgent: false, command }],
    },
    openHistory: history,
    onSessionResumed: resumed,
  })

  it('opens the history from the header of a conversation', () => {
    set({ entries: entries(1) })
    const { rerender } = render(
      <ChatView
        {...props}
        mux={{ ...props.mux, caps: { ...props.mux.caps, files: true } }}
        openHistory={history}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Session history' }))
    expect(history).toHaveBeenCalledWith('0')
    // Not without pane folders
    rerender(<ChatView {...props} openHistory={history} />)
    expect(screen.queryByRole('button', { name: 'Session history' })).toBeNull()
  })

  it('offers the recent sessions of an idle pane, resumed in it', async () => {
    render(<ChatView {...pane('bash')} />)
    fireEvent.click(await screen.findByText('Old work'))
    expect(history).toHaveBeenCalledWith('p1', sessions[0])
    fireEvent.click(screen.getByRole('button', { name: 'Resume' }))
    await vi.waitFor(() => expect(resumed).toHaveBeenCalled())
    expect(posts[0]).toMatchObject({ where: 'here' })
    expect(resumed.mock.calls[0][1]).toBe('here')
  })

  it('resumes in a new tab from a busy pane, and also next to a start', async () => {
    render(<ChatView {...pane('vim')} />)
    expect(screen.getByText('No agent runs in this pane.')).toBeTruthy()
    fireEvent.click(await screen.findByRole('button', { name: 'Resume' }))
    await vi.waitFor(() => expect(posts).toHaveLength(1))
    expect(posts[0]).toMatchObject({ where: 'tab' })
  })

  it('beside a start, and without a handler for the result', async () => {
    const p = pane('bash')
    render(
      <ChatView
        {...p}
        mux={{ backend: 'herdr', caps: { ...caps, agentStart: true } }}
        agentStart={{
          starts: {},
          start: vi.fn(),
          takeQueued: vi.fn(),
          clearFirst: vi.fn(),
        }}
        onSessionResumed={undefined}
      />,
    )
    // Herdr: the start composer, with the sessions to resume below it
    expect(
      screen.getByText('Your first message starts Claude Code in this pane.'),
    ).toBeTruthy()
    fireEvent.click(await screen.findByRole('button', { name: 'Resume' }))
    await vi.waitFor(() => expect(posts).toHaveLength(1))
  })

  it('keeps the composer in place when the recent sessions show up', async () => {
    const p = pane('bash')
    render(
      <ChatView
        {...p}
        mux={{ backend: 'herdr', caps: { ...caps, agentStart: true } }}
        agentStart={{
          starts: {},
          start: vi.fn(),
          takeQueued: vi.fn(),
          clearFirst: vi.fn(),
        }}
      />,
    )
    const hint = screen.getByText(
      'Your first message starts Claude Code in this pane.',
    )
    const recent = await screen.findByRole('region', {
      name: 'Resume a recent session',
    })
    // The list loads later: it hangs in a row of its own under the
    // centred one, so its arrival never re-centres the composer
    const middle = [...recent.closest('.grid')!.children][1]
    expect(middle.contains(hint)).toBe(true)
    expect(middle.contains(recent)).toBe(false)
  })

  it('only reads for view-only or without tasks, and shows nothing without a way in', async () => {
    const { unmount } = render(<ChatView {...pane('bash')} readOnly />)
    await screen.findByText('Old work')
    expect(screen.queryByRole('button', { name: 'Resume' })).toBeNull()
    unmount()
    const noTasks = render(
      <ChatView
        {...pane('bash')}
        mux={{ backend: 'tmux', caps: { ...caps, tasks: false } }}
      />,
    )
    await screen.findByText('Old work')
    expect(screen.queryByRole('button', { name: 'Resume' })).toBeNull()
    noTasks.unmount()
    render(<ChatView {...pane('bash')} openHistory={undefined} />)
    expect(screen.queryByText('Resume a recent session')).toBeNull()
  })
})

describe('chatLayout', () => {
  const e = (
    id: string,
    role: TranscriptEntry['role'],
    ts?: string,
    tool = false,
  ): TranscriptEntry => ({
    id,
    role,
    ts,
    parts: [tool ? { kind: 'tool', orphan: true } : { kind: 'text', text: id }],
  })
  it('times the start of each run and joins the agent steps', () => {
    const layout = chatLayout([
      e('u1', 'user', '2026-10-08T09:00:00Z'),
      e('a1', 'assistant', '2026-10-08T09:00:10Z'),
      e('r1', 'user', '2026-10-08T09:00:20Z', true),
      e('a2', 'assistant', '2026-10-08T09:10:00Z'),
      e('n1', 'note'),
      e('u2', 'user', '2026-10-08T09:11:00Z'),
      e('u3', 'user', '2026-10-08T09:12:00Z'),
    ])
    expect(layout.map((l) => l.showTime)).toEqual([
      true,
      true,
      false,
      true,
      false,
      true,
      false,
    ])
    expect(layout.map((l) => l.joinsNext)).toEqual([
      false,
      true,
      true,
      false,
      false,
      false,
      false,
    ])
  })
})
