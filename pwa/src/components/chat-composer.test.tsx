import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ViewProps } from '../app-views'
import { resetChatAttachments } from '../hooks/use-chat-attachments'
import { MAX_CHAT_FILES, resetChatFiles } from '../hooks/use-chat-files'
import {
  type AgentCommand,
  type AgentPrompt,
  AgentRequestError,
  type TranscriptEntry,
} from '../hooks/use-mux-api'
import type { FirstMessage } from '../hooks/use-start-agent'
import { setCurrentMachineForTest } from '../utils/api-base'
import { requestDraftInsert } from '../utils/chat-draft'
import { resetOutgoing, useOutgoing } from '../utils/chat-outgoing'
import {
  chatSelection,
  hasChatSelection,
  resetChatSelections,
  setChatSelection,
} from '../utils/chat-selection'
import {
  onTemplateFill,
  type TemplateFill,
  takeTemplateFill,
} from '../utils/template-fill-request'
import { byteLength, ChatComposer, MAX_MESSAGE_BYTES } from './chat-composer'

const transcript = {
  cursor: 'cur1' as string | undefined,
  status: 'idle' as string | undefined,
  entries: [] as TranscriptEntry[],
  refresh: vi.fn(),
}
const mockAnswerPrompt = vi.fn(() => Promise.resolve())
const promptStore = {
  loaded: true,
  prompt: null as AgentPrompt | null,
  refresh: vi.fn(),
  show: vi.fn(),
  status: undefined as unknown,
  background: undefined as string | undefined,
  suggestion: '',
  suggestionCut: false,
}
const subagentTree = vi.hoisted(() => ({ nodes: [] as unknown[] }))
vi.mock('../hooks/use-subagents', () => ({
  useSubagents: () => ({ tree: subagentTree, error: false }),
}))
vi.mock('../hooks/use-agent-prompt', () => ({
  useAgentActivity: () => ({
    activity: promptStore.background
      ? { label: 'Waiting', background: promptStore.background }
      : null,
    dialog: false,
    queued: [],
  }),
  useAgentPrompt: (_pane: string, status: unknown) => {
    promptStore.status = status
    return {
      prompt: promptStore.prompt,
      loaded: promptStore.loaded,
      suggestion: promptStore.suggestion,
      suggestionCut: promptStore.suggestionCut,
      refresh: promptStore.refresh,
      show: promptStore.show,
    }
  },
}))
vi.mock('../hooks/use-agent-transcript', () => ({
  useAgentTranscript: () => ({
    entries: transcript.entries,
    loaded: true,
    loadingOlder: false,
    cursor: transcript.cursor,
    status: transcript.status,
    refresh: transcript.refresh,
    loadOlder: vi.fn(),
  }),
}))

const commandsStore = {
  enabled: false,
  list: [] as AgentCommand[],
}
vi.mock('../hooks/use-agent-commands', () => ({
  useAgentCommands: (_pane: string, enabled: boolean) => {
    commandsStore.enabled = enabled
    return commandsStore.list
  },
}))

const promptTemplates = vi.hoisted(() => ({
  templates: [] as {
    id: string
    name: string
    text: string
    updated: string
  }[],
  refresh: vi.fn(async () => {}),
}))
vi.mock('../hooks/use-prompt-templates', () => ({
  usePromptTemplates: () => ({
    templates: promptTemplates.templates,
    readOnly: false,
    loaded: true,
    loading: false,
    error: false,
    refresh: promptTemplates.refresh,
  }),
}))
const mockSend = vi.fn()
const mockInterrupt = vi.fn()
const mockSubmitDraft = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  sendAgentMessage: (...a: unknown[]) => mockSend(...a),
  interruptAgent: (...a: unknown[]) => mockInterrupt(...a),
  submitAgentDraft: (...a: unknown[]) => mockSubmitDraft(...a),
  answerAgentPrompt: (...a: unknown[]) => mockAnswerPrompt(...(a as [])),
}))

const mockUpload = vi.fn()
const mockPick = vi.fn()
vi.mock('../utils/upload-image', async (orig) => ({
  ...(await orig<typeof import('../utils/upload-image')>()),
  uploadImage: (...a: unknown[]) => mockUpload(...a),
  pickImageFile: () => mockPick(),
}))
const files = vi.hoisted(() => ({
  follow: vi.fn(),
  places: vi.fn(),
  outside: vi.fn(),
}))
vi.mock('../hooks/use-files', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-files')>()),
  followPathInFiles: (...a: unknown[]) => files.follow(...a),
  followPathInPlaces: (...a: unknown[]) => files.places(...a),
  openOutsideInFiles: (...a: unknown[]) => files.outside(...a),
}))
const mockThumb = vi.fn()
vi.mock('../utils/image-thumbnail', () => ({
  imageThumbnail: (...a: unknown[]) => mockThumb(...a),
}))

const showView = vi.fn()
const props = (over: Partial<ViewProps> = {}): ViewProps => ({
  mux: {
    backend: 'tmux',
    caps: { clientSideSelect: false, copyMode: true, agentChat: true },
  },
  session: {
    id: '0',
    name: 'claude',
    icon: '',
    description: '',
    paneId: '%3',
    hasAgent: true,
    agentName: 'claude',
  },
  readOnly: false,
  isMobile: false,
  notify: vi.fn(),
  showView,
  ...over,
})

// The composer of whichever agent the test renders
const box = () => screen.getByRole('textbox', { name: /^Message to / })
const sendButton = () => screen.getByRole('button', { name: 'Send' })
const type = (v: string) => fireEvent.change(box(), { target: { value: v } })
const send = async () => {
  await act(async () => {
    fireEvent.click(sendButton())
  })
}

beforeEach(() => {
  resetChatAttachments()
  resetOutgoing()
  vi.clearAllMocks()
  sessionStorage.clear()
  transcript.cursor = 'cur1'
  transcript.status = 'idle'
  transcript.entries = []
  promptStore.prompt = null
  promptStore.loaded = true
  promptStore.background = undefined
  promptStore.suggestion = ''
  promptStore.suggestionCut = false
  mockAnswerPrompt.mockResolvedValue(undefined)
  mockSend.mockResolvedValue({ queued: false })
  mockInterrupt.mockResolvedValue(undefined)
  commandsStore.enabled = false
  commandsStore.list = []
  mockThumb.mockResolvedValue(null)
  mockPick.mockResolvedValue(null)
  let n = 0
  mockUpload.mockImplementation(async () => {
    n++
    return {
      ok: true,
      upload: { id: `id${n}`, path: `/c/id${n}.png`, insert: `/c/id${n}.png` },
    }
  })
})

const uploadsProps = (over: Partial<ViewProps> = {}) =>
  props({
    mux: {
      backend: 'tmux',
      caps: {
        clientSideSelect: false,
        copyMode: true,
        agentChat: true,
        uploads: true,
      },
    },
    ...over,
  })
const png = (name = 'a.png') => new File(['x'], name, { type: 'image/png' })
const attachButton = () => screen.getByRole('button', { name: 'Attach image' })
const attach = async (file = png()) => {
  mockPick.mockResolvedValueOnce(file)
  await act(async () => {
    fireEvent.click(attachButton())
  })
}
const pasteImage = async (types = ['Files']) => {
  const file = png()
  await act(async () => {
    fireEvent.paste(box(), {
      clipboardData: {
        types,
        items: [{ kind: 'file', type: 'image/png', getAsFile: () => file }],
      },
    })
  })
}

const SHELL_QUESTION = 'Run this as a shell command in Claude Code?'

// jsdom has no modal dialogs
const stubDialog = () => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
}

const runShell = () =>
  act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Run' }))
  })

describe('ChatComposer images', () => {
  it('no attach button without uploads on the server, or view only', () => {
    const { unmount } = render(<ChatComposer {...props()} />)
    expect(screen.queryByRole('button', { name: 'Attach image' })).toBeNull()
    unmount()
    render(<ChatComposer {...uploadsProps({ readOnly: true })} />)
    expect(screen.queryByRole('button', { name: 'Attach image' })).toBeNull()
  })

  it('attaches, shows a thumbnail and sends the ids with the text', async () => {
    mockThumb.mockResolvedValue('data:image/png;base64,AA==')
    render(<ChatComposer {...uploadsProps()} />)
    type('what are these?')
    await attach()
    await attach()
    expect(mockUpload).toHaveBeenCalledTimes(2)
    expect(
      screen.getByRole('img', { name: 'Attachment 1, ready' }),
    ).toHaveAttribute('src', 'data:image/png;base64,AA==')
    // Never focused: each token goes at the end
    expect(box()).toHaveValue('what are these? [Image #1] [Image #2]')
    await send()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      'what are these?  ',
      'cur1',
      ['id1', 'id2'],
      [16, 17],
      false,
    )
    expect(screen.queryByRole('list', { name: 'Attached images' })).toBeNull()
  })

  it('shows the message with its images at once, the box and its images empty', async () => {
    mockThumb.mockResolvedValue('data:image/png;base64,AA==')
    let fail: (e: unknown) => void = () => {}
    mockSend.mockImplementationOnce(() => new Promise((_, r) => (fail = r)))
    const shown = renderHook(() => useOutgoing('%3'))
    render(<ChatComposer {...uploadsProps()} />)
    type('look')
    await attach()
    await send()
    expect(box()).toHaveValue('')
    expect(screen.queryByRole('list', { name: 'Attached images' })).toBeNull()
    expect(shown.result.current).toEqual([
      expect.objectContaining({
        text: 'look ',
        images: [{ n: 1, thumb: 'data:image/png;base64,AA==', at: 5 }],
      }),
    ])
    // Refused: the box as it was, its image attached again
    await act(async () => fail(new AgentRequestError(409, 'busy', 'busy')))
    expect(shown.result.current).toEqual([])
    expect(box()).toHaveValue('look [Image #1]')
    expect(
      screen.getByRole('img', { name: 'Attachment 1, ready' }),
    ).toHaveAttribute('src', 'data:image/png;base64,AA==')
    expect(sendButton()).toBeEnabled()
  })

  it('sends images without text', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    expect(sendButton()).toBeDisabled()
    await attach()
    expect(sendButton()).toBeEnabled()
    await send()
    expect(mockSend).toHaveBeenCalledWith('%3', '', 'cur1', ['id1'], [0], false)
  })

  it('a cancelled picker attaches nothing', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    await act(async () => {
      fireEvent.click(attachButton())
    })
    expect(mockUpload).not.toHaveBeenCalled()
  })

  it('send waits while an image uploads', async () => {
    let finish: (v: unknown) => void = () => {}
    mockUpload.mockImplementationOnce(
      () =>
        new Promise((r) => {
          finish = r
        }),
    )
    render(<ChatComposer {...uploadsProps()} />)
    type('hi')
    await attach()
    expect(
      screen.getByRole('img', { name: 'Attachment 1, uploading' }),
    ).toBeTruthy()
    expect(sendButton()).toBeDisabled()
    await act(async () => {
      finish({ ok: true, upload: { id: 'late', path: '/p', insert: '/p' } })
    })
    expect(sendButton()).toBeEnabled()
  })

  it('a failed upload is announced, marked and blocks send until removed', async () => {
    mockUpload.mockResolvedValueOnce({ ok: false, reason: 'too_large' })
    render(<ChatComposer {...uploadsProps()} />)
    type('hi')
    await attach()
    expect(screen.getAllByText('Image is larger than 10 MiB.').length).toBe(2)
    expect(
      screen.getByRole('img', {
        name: 'Attachment 1, Image is larger than 10 MiB',
      }),
    ).toBeTruthy()
    expect(sendButton()).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Remove image 1' }))
    expect(sendButton()).toBeEnabled()
  })

  it('at most five images', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    for (let i = 0; i < 5; i++) await attach()
    expect(attachButton()).toBeDisabled()
    await pasteImage()
    expect(mockUpload).toHaveBeenCalledTimes(5)
    expect(
      screen.getAllByText('At most 5 images per message.').length,
    ).toBeGreaterThan(0)
  })

  it('a pasted image is attached; an image with text pastes the text', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    await pasteImage(['Files', 'text/plain'])
    expect(mockUpload).not.toHaveBeenCalled()
    await pasteImage()
    expect(mockUpload).toHaveBeenCalledTimes(1)
  })

  it('without uploads a pasted image is left to the browser', async () => {
    render(<ChatComposer {...props()} />)
    await pasteImage()
    expect(mockUpload).not.toHaveBeenCalled()
  })

  it('a refusal keeps the images; ids the host lost are marked', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    type('hi')
    await attach()
    await attach()
    mockSend.mockRejectedValueOnce(
      new AgentRequestError(
        400,
        'invalid_request',
        'an image is no longer on the server',
        { images: ['id2'] },
      ),
    )
    await send()
    expect(
      screen.getAllByText(/an image is no longer on the host/).length,
    ).toBeGreaterThan(0)
    expect(
      screen.getByRole('img', { name: 'Attachment 1, ready' }),
    ).toBeTruthy()
    expect(
      screen.getByRole('img', { name: 'Attachment 2, No longer on the host' }),
    ).toBeTruthy()
    expect(sendButton()).toBeDisabled()
    expect(box()).toHaveValue('hi [Image #1] [Image #2]')
  })

  it.each([
    ['partial_paste', 409, /holds part of this message/],
    ['uploads_unavailable', 503, /cannot take images/],
    [
      'invalid_request',
      400,
      /Not sent: The server could not use this request\./,
    ],
  ])('%s is explained', async (code, status, text) => {
    render(<ChatComposer {...uploadsProps()} />)
    await attach()
    mockSend.mockRejectedValueOnce(
      new AgentRequestError(status, code, 'too many images'),
    )
    await send()
    expect(screen.getAllByText(text).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('listitem').length).toBe(1)
  })

  it('another pane starts without the images', async () => {
    const { rerender } = render(<ChatComposer {...uploadsProps()} />)
    await attach()
    expect(screen.getAllByRole('listitem').length).toBe(1)
    rerender(
      <ChatComposer
        {...uploadsProps({
          session: { ...uploadsProps().session, paneId: '%4' },
        })}
      />,
    )
    expect(screen.queryAllByRole('listitem').length).toBe(0)
  })

  it('with images, "!" and "/" are text: no shell question, no terminal', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    type('!ls')
    await attach()
    await send()
    expect(screen.queryByText(SHELL_QUESTION)).toBeNull()
    expect(mockSend).toHaveBeenLastCalledWith(
      '%3',
      '!ls ',
      'cur1',
      ['id1'],
      [4],
      false,
    )
    type('/model')
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Escape' })
    })
    await attach()
    await send()
    expect(mockSend).toHaveBeenLastCalledWith(
      '%3',
      '/model ',
      'cur1',
      ['id2'],
      [7],
      false,
    )
    expect(showView).not.toHaveBeenCalled()
  })

  it('a token left in the draft keeps its number: a new image gets the next', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    type('xem [Image #1] nhé')
    await attach()
    expect(box()).toHaveValue('xem [Image #1] nhé [Image #2]')
    await send()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      'xem [Image #1] nhé ',
      'cur1',
      ['id1'],
      [new TextEncoder().encode('xem [Image #1] nhé ').length],
      false,
    )
  })

  it('an image picked as the pane changes goes to the pane shown', async () => {
    let pick: (f: File) => void = () => {}
    mockPick.mockImplementationOnce(
      () =>
        new Promise((r) => {
          pick = r
        }),
    )
    const { rerender } = render(<ChatComposer {...uploadsProps()} />)
    type('first pane')
    fireEvent.click(attachButton())
    rerender(
      <ChatComposer
        {...uploadsProps({
          session: { ...uploadsProps().session, paneId: '%4' },
        })}
      />,
    )
    await act(async () => {
      pick(png())
    })
    expect(box()).toHaveValue('[Image #1]')
    expect(screen.getAllByRole('listitem').length).toBe(1)
    expect(sessionStorage.getItem('termote-chat-draft:%3')).toBe('first pane')
    expect(sessionStorage.getItem('termote-chat-draft:%4')).toBe('[Image #1]')
  })

  it('a pasted image goes where the caret is, its token in the text', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    type('ảnh số 1 ảnh số 2')
    fireEvent.focus(box())
    ;(box() as HTMLTextAreaElement).setSelectionRange(9, 9)
    await pasteImage()
    expect(box()).toHaveValue('ảnh số 1 [Image #1] ảnh số 2')
    const end = (box() as HTMLTextAreaElement).value.length
    ;(box() as HTMLTextAreaElement).setSelectionRange(end, end)
    await pasteImage()
    expect(box()).toHaveValue('ảnh số 1 [Image #1] ảnh số 2 [Image #2]')
    await send()
    const enc = new TextEncoder()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      'ảnh số 1  ảnh số 2 ',
      'cur1',
      ['id1', 'id2'],
      [
        enc.encode('ảnh số 1 ').length,
        enc.encode('ảnh số 1  ảnh số 2 ').length,
      ],
      false,
    )
  })

  it('deleting a token removes its image; removing an image, its token', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    type('a b')
    await attach()
    await attach()
    expect(screen.getAllByRole('listitem').length).toBe(2)
    fireEvent.click(screen.getByRole('button', { name: 'Remove image 1' }))
    expect(box()).toHaveValue('a b [Image #2]')
    expect(screen.getAllByRole('listitem').length).toBe(1)
    type('a b ')
    expect(screen.queryAllByRole('listitem').length).toBe(0)
  })

  it('a slash command picked from the list goes without the images', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    await attach()
    type('/model')
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Enter' })
    })
    expect(mockSend).toHaveBeenCalledWith('%3', '/model', 'cur1', [], [], false)
  })
})

describe('ChatComposer', () => {
  it('sends the text with the cursor, clears the draft and refreshes', async () => {
    render(<ChatComposer {...props()} />)
    expect(sendButton()).toBeDisabled()
    type('line 1\nline 2')
    expect(sessionStorage.getItem('termote-chat-draft:%3')).toBe(
      'line 1\nline 2',
    )
    expect(box()).toHaveAttribute('rows', '2')
    await send()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      'line 1\nline 2',
      'cur1',
      [],
      [],
      false,
    )
    expect(box()).toHaveValue('')
    expect(sessionStorage.getItem('termote-chat-draft:%3')).toBeNull()
    expect(transcript.refresh).toHaveBeenCalled()
  })

  it('a send that lands after the pane id shifted clears the draft where it is now', async () => {
    let finish: () => void = () => {}
    mockSend.mockImplementationOnce(
      () =>
        new Promise((r) => {
          finish = () => r({ queued: false })
        }),
    )
    const { rerender } = render(<ChatComposer {...props()} />)
    type('hello')
    fireEvent.click(sendButton())
    // A move: this pane is %5 now, and %3 names another pane with its own draft
    sessionStorage.setItem('termote-chat-draft:%5', 'hello')
    sessionStorage.setItem('termote-chat-draft:%3', 'other pane')
    rerender(
      <ChatComposer
        {...props({ session: { ...props().session, paneId: '%5' } })}
      />,
    )
    await act(async () => {
      finish()
    })
    expect(sessionStorage.getItem('termote-chat-draft:%5')).toBeNull()
    expect(sessionStorage.getItem('termote-chat-draft:%3')).toBe('other pane')
  })

  it('grows to six rows at most', () => {
    render(<ChatComposer {...props()} />)
    type('1\n2\n3\n4\n5\n6\n7\n8')
    expect(box()).toHaveAttribute('rows', '6')
  })

  describe('a command from the command palette', () => {
    const compact = { name: 'compact', source: 'builtin' as const }

    it('goes in front of the draft, caret after it, nothing sent', () => {
      sessionStorage.setItem('termote-chat-draft:%3', 'keep this')
      render(<ChatComposer {...props()} />)
      act(() => requestDraftInsert('%3', compact))
      expect(box()).toHaveValue('/compact keep this')
      expect(box()).toHaveFocus()
      expect((box() as HTMLTextAreaElement).selectionStart).toBe(9)
      expect(sessionStorage.getItem('termote-chat-draft:%3')).toBe(
        '/compact keep this',
      )
      expect(mockSend).not.toHaveBeenCalled()
    })

    it('only focuses the box when asked with no command', () => {
      sessionStorage.setItem('termote-chat-draft:%3', 'keep')
      render(<ChatComposer {...props()} />)
      act(() => requestDraftInsert('%3'))
      expect(box()).toHaveValue('keep')
      expect(box()).toHaveFocus()
    })

    it('reaches a composer mounted later, or on another pane once shown', () => {
      requestDraftInsert('%3', compact)
      requestDraftInsert('%4', { ...compact, name: 'review' })
      const { rerender } = render(<ChatComposer {...props()} />)
      expect(box()).toHaveValue('/compact ')
      rerender(
        <ChatComposer
          {...props({ session: { ...props().session, paneId: '%4' } })}
        />,
      )
      expect(box()).toHaveValue('/review ')
    })

    it('uses the agent trigger ($ for a Codex skill), storage failing', () => {
      vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
        throw new Error('blocked')
      })
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new Error('blocked')
      })
      const codex = {
        ...props().session,
        name: 'codex',
        agentName: 'codex',
      }
      render(<ChatComposer {...props({ session: codex })} />)
      type('hi')
      act(() =>
        requestDraftInsert('%3', {
          name: 'review',
          source: 'user',
          trigger: '$',
        }),
      )
      expect(box()).toHaveValue('$review hi')
      vi.restoreAllMocks()
    })
  })

  it('keeps a draft per pane across remounts', () => {
    sessionStorage.setItem('termote-chat-draft:%3', 'saved')
    const { rerender } = render(<ChatComposer {...props()} />)
    expect(box()).toHaveValue('saved')
    rerender(
      <ChatComposer
        {...props({ session: { ...props().session, paneId: '%4' } })}
      />,
    )
    expect(box()).toHaveValue('')
  })

  it('works without storage', () => {
    const get = vi
      .spyOn(Storage.prototype, 'getItem')
      .mockImplementation(() => {
        throw new Error('denied')
      })
    const setItem = vi
      .spyOn(Storage.prototype, 'setItem')
      .mockImplementation(() => {
        throw new Error('denied')
      })
    render(<ChatComposer {...props()} />)
    type('hi')
    expect(box()).toHaveValue('hi')
    get.mockRestore()
    setItem.mockRestore()
  })

  it('Ctrl/Cmd+Enter sends on desktop; Enter alone does not', async () => {
    render(<ChatComposer {...props()} />)
    type('hi')
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(mockSend).not.toHaveBeenCalled()
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Enter', metaKey: true })
    })
    expect(mockSend).toHaveBeenCalledTimes(1)
    type('again')
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
    })
    expect(mockSend).toHaveBeenCalledTimes(2)
  })

  it('the buttons sit on a row under the box, the hint only with a keyboard', () => {
    const actions = () => screen.getByTestId('composer-actions')
    const after = (a: Node, b: Node) =>
      !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING)
    const { unmount } = render(
      <ChatComposer {...uploadsProps({ isMobile: true })} />,
    )
    expect(actions().contains(box())).toBe(false)
    expect(after(box(), actions())).toBe(true)
    expect(actions()).toContainElement(attachButton())
    expect(actions()).toContainElement(
      screen.getByRole('button', { name: 'Send' }),
    )
    expect(box()).toHaveAttribute('placeholder', 'Message')
    expect(box()).not.toHaveAttribute('aria-describedby')
    expect(screen.queryByText('Ctrl+Enter to send')).toBeNull()
    unmount()
    render(<ChatComposer {...uploadsProps()} />)
    expect(box()).toHaveAccessibleDescription('Ctrl+Enter to send')
  })

  it('a tap on the empty part of the card focuses the box', () => {
    render(<ChatComposer {...uploadsProps({ isMobile: true })} />)
    fireEvent.pointerDown(screen.getByTestId('composer-actions'))
    expect(box()).toHaveFocus()
    box().blur()
    fireEvent.pointerDown(attachButton())
    expect(box()).not.toHaveFocus()
  })

  it('on a phone Enter is a new line, even with Ctrl', () => {
    render(<ChatComposer {...props({ isMobile: true })} />)
    type('hi')
    fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
    expect(mockSend).not.toHaveBeenCalled()
    expect(box()).toHaveAttribute('placeholder', 'Message')
  })

  it('shows the chip of what still runs among its buttons, unless turned off', () => {
    promptStore.background = '1 shell'
    try {
      const { unmount } = render(<ChatComposer {...props()} />)
      expect(
        within(screen.getByTestId('composer-actions')).getByTestId(
          'chat-running-chip',
        ),
      ).toHaveTextContent('1 shell')
      unmount()
      localStorage.setItem(
        'termote-settings',
        JSON.stringify({ chatRunningChip: false }),
      )
      render(<ChatComposer {...props()} />)
      expect(screen.queryByTestId('chat-running-chip')).toBeNull()
    } finally {
      promptStore.background = undefined
      localStorage.removeItem('termote-settings')
    }
  })

  it('keeps its box in the chat column: wide by default, none at full', () => {
    const { container, unmount } = render(<ChatComposer {...props()} />)
    const column = container.querySelector('[data-chat-column]')
    expect(column).toHaveClass('mx-auto', 'w-full', 'max-w-[960px]')
    expect(column).toContainElement(box())
    unmount()
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatWidth: 'full' }),
    )
    try {
      const again = render(<ChatComposer {...props()} />)
      expect(
        again.container.querySelector('[data-chat-column]'),
      ).toHaveAttribute('class', '')
    } finally {
      localStorage.removeItem('termote-settings')
    }
  })

  // A window with a mouse or a trackpad: (pointer: fine) matches
  const withFinePointer = (run: () => void) => {
    const matchMedia = window.matchMedia
    window.matchMedia = ((q: string) => ({
      ...matchMedia(q),
      matches: q === '(pointer: fine)',
    })) as typeof window.matchMedia
    try {
      run()
    } finally {
      window.matchMedia = matchMedia
    }
  }

  it('in a narrow window with a mouse Ctrl+Enter sends, Enter is a new line, and the hint says so', () => {
    withFinePointer(() => {
      render(<ChatComposer {...props({ isMobile: true })} />)
      expect(box()).toHaveAccessibleDescription('Ctrl+Enter to send')
      type('hi')
      fireEvent.keyDown(box(), { key: 'Enter' })
      expect(mockSend).not.toHaveBeenCalled()
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
      expect(mockSend).toHaveBeenCalled()
    })
  })

  describe('with Enter set to send', () => {
    beforeEach(() => {
      localStorage.setItem(
        'termote-settings',
        JSON.stringify({ chatSendKey: 'enter' }),
      )
    })
    afterEach(() => localStorage.removeItem('termote-settings'))

    it('in a narrow window with a mouse Enter stays a new line, Ctrl+Enter sends', () => {
      withFinePointer(() => {
        render(<ChatComposer {...props({ isMobile: true })} />)
        expect(box()).toHaveAccessibleDescription('Ctrl+Enter to send')
        type('hi')
        fireEvent.keyDown(box(), { key: 'Enter' })
        expect(mockSend).not.toHaveBeenCalled()
        fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
        expect(mockSend).toHaveBeenCalled()
      })
    })

    it('Enter sends, Shift+Enter is a new line, and the hint says so', async () => {
      render(<ChatComposer {...props()} />)
      expect(box()).toHaveAccessibleDescription(
        'Enter to send, Shift+Enter for a new line',
      )
      type('hi')
      fireEvent.keyDown(box(), { key: 'Enter', shiftKey: true })
      fireEvent.keyDown(box(), { key: 'Enter', altKey: true })
      expect(mockSend).not.toHaveBeenCalled()
      await act(async () => {
        fireEvent.keyDown(box(), { key: 'Enter' })
      })
      expect(mockSend).toHaveBeenCalledWith('%3', 'hi', 'cur1', [], [], false)
      type('again')
      await act(async () => {
        fireEvent.keyDown(box(), { key: 'Enter', metaKey: true })
      })
      expect(mockSend).toHaveBeenCalledTimes(2)
    })

    it('an Enter that ends an IME composition does not send', () => {
      render(<ChatComposer {...props()} />)
      type('xin chào')
      fireEvent.keyDown(box(), { key: 'Enter', isComposing: true })
      // Safari's comes after the composition ended
      fireEvent.keyDown(box(), { key: 'Enter', keyCode: 229 })
      expect(mockSend).not.toHaveBeenCalled()
    })

    it('a phone still sends only with its button', () => {
      render(<ChatComposer {...props({ isMobile: true })} />)
      type('hi')
      fireEvent.keyDown(box(), { key: 'Enter' })
      expect(mockSend).not.toHaveBeenCalled()
    })
  })

  it('by default Enter alone is a new line', () => {
    render(<ChatComposer {...props()} />)
    type('hi')
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(mockSend).not.toHaveBeenCalled()
  })

  it('counts bytes, not characters, and blocks past 16 KiB', () => {
    expect(byteLength('tiếng')).toBe(7)
    render(<ChatComposer {...props()} />)
    type('ệ'.repeat(Math.floor(MAX_MESSAGE_BYTES / 3) + 1))
    expect(sendButton()).toBeDisabled()
    expect(
      screen.getByText(/of 16 KiB: shorten the message/),
    ).toBeInTheDocument()
  })

  it('cannot send blank text or before the conversation is read', () => {
    render(<ChatComposer {...props()} />)
    type('   ')
    expect(sendButton()).toBeDisabled()
    transcript.cursor = undefined
    type('hi')
    expect(sendButton()).toBeDisabled()
  })

  it('a leading space does not hide a shell command', async () => {
    stubDialog()
    render(<ChatComposer {...props()} />)
    type('  !ls')
    await send()
    expect(screen.getByText(SHELL_QUESTION)).toBeTruthy()
    expect(mockSend).not.toHaveBeenCalled()
  })

  it('a refusal is announced through a live region; the limit is described', async () => {
    mockSend.mockRejectedValue(
      new AgentRequestError(409, 'input_not_ready', 'a dialog is open'),
    )
    const { container } = render(<ChatComposer {...props()} />)
    const live = container.querySelector('[aria-live="polite"]')!
    expect(live).toHaveTextContent('')
    type('hello')
    await send()
    expect(live).toHaveTextContent(
      'Not sent: The agent cannot take input right now.',
    )
    type('ệ'.repeat(Math.floor(MAX_MESSAGE_BYTES / 3) + 1))
    expect(box()).toHaveAccessibleDescription(/shorten the message/)
  })

  it('input_busy asks to send again later, without the terminal', async () => {
    mockSend.mockRejectedValueOnce(
      new AgentRequestError(409, 'input_busy', 'still sending'),
    )
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(
      screen.getAllByText(
        /Not sent: An earlier message to this pane is still being sent\. Try again/,
      ).length,
    ).toBeGreaterThan(0)
    expect(screen.queryByRole('button', { name: /terminal/i })).toBeNull()
    expect(box()).toHaveValue('hello')
  })

  it('asks before sending a shell command', async () => {
    stubDialog()
    // The desktop app's web view on macOS answers it "no" without a dialog
    const native = vi.spyOn(window, 'confirm').mockReturnValue(false)
    render(<ChatComposer {...props()} />)
    type('!rm -rf build')
    await send()
    expect(screen.getByText(SHELL_QUESTION)).toBeTruthy()
    expect(screen.getByText('!rm -rf build', { selector: 'pre' })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByText(SHELL_QUESTION)).toBeNull()
    expect(mockSend).not.toHaveBeenCalled()
    expect(box()).toHaveValue('!rm -rf build')
    await send()
    await runShell()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      '!rm -rf build',
      'cur1',
      [],
      [],
      false,
    )
    expect(native).not.toHaveBeenCalled()
    native.mockRestore()
  })

  it.each([
    [
      'input_not_ready',
      409,
      'a dialog is open',
      'Not sent: The agent cannot take input right now.',
      true,
    ],
    [
      'agent_blocked',
      409,
      'the agent waits for an answer to a dialog',
      'Not sent: The agent waits for an answer to a dialog.',
      true,
    ],
    [
      'input_has_draft',
      409,
      'the input box already holds a draft',
      "Not sent: The terminal's input box already holds text; send or clear it there.",
      true,
    ],
    [
      'paste_not_confirmed',
      409,
      'x',
      'Not sent: the text did not show in the input box. It may be there now; check in the terminal.',
      true,
    ],
    [
      'delivered_not_submitted',
      502,
      'x',
      'The text was pasted but not submitted. Check the terminal before sending again.',
      true,
    ],
    ['text_too_long', 413, 'x', 'Too long: the limit is 16 KiB.', false],
    [
      'target_changed',
      409,
      'the agent is no longer in this pane',
      'Not sent: The agent is no longer in this pane.',
      true,
    ],
    // No code: the server's words, as it wrote them
    ['', 500, 'mux command failed', 'Not sent: mux command failed.', false],
  ])(
    'a %s refusal keeps the draft and says why',
    async (code, status, msg, shown, terminal) => {
      mockSend.mockRejectedValue(
        new AgentRequestError(status, code, msg, {
          limit: code === 'text_too_long' ? 16384 : undefined,
        }),
      )
      render(<ChatComposer {...props()} />)
      type('hello')
      await send()
      expect(screen.getByRole('status')).toHaveTextContent(shown)
      expect(box()).toHaveValue('hello')
      expect(sessionStorage.getItem('termote-chat-draft:%3')).toBe('hello')
      // Never sent again on its own
      expect(mockSend).toHaveBeenCalledTimes(1)
      const open = screen.queryByRole('button', { name: 'Open terminal' })
      expect(!!open).toBe(terminal)
      if (open) {
        fireEvent.click(open)
        expect(showView).toHaveBeenCalledWith('terminal')
      }
    },
  )

  it('a too-long refusal without a limit uses the default', async () => {
    mockSend.mockRejectedValue(new AgentRequestError(413, 'text_too_long', 'x'))
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Too long: the limit is 16 KiB.',
    )
  })

  it('a changed session reloads the conversation', async () => {
    mockSend.mockRejectedValue(
      new AgentRequestError(409, 'session_changed', 'x'),
    )
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(transcript.refresh).toHaveBeenCalled()
    expect(screen.getByRole('status')).toHaveTextContent(
      'The conversation changed',
    )
  })

  it('a network failure says the message was not sent', async () => {
    mockSend.mockRejectedValue(new TypeError('Failed to fetch'))
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Could not reach the server; the message was not sent.',
    )
  })

  it('locks while sending', async () => {
    let resolve!: () => void
    mockSend.mockImplementation(
      () =>
        new Promise((r) => {
          resolve = () => r({ queued: false })
        }),
    )
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    // Read-only, not disabled: the box keeps focus and the keyboard
    expect(box()).toHaveAttribute('readonly')
    expect(box()).toHaveAttribute('aria-busy', 'true')
    expect(sendButton()).toBeDisabled()
    // A second send while one is in flight does nothing
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
    })
    expect(mockSend).toHaveBeenCalledTimes(1)
    await act(async () => resolve())
    expect(box()).not.toHaveAttribute('readonly')
  })

  it('a pane-less session has an empty pane id', async () => {
    render(
      <ChatComposer
        {...props({ session: { ...props().session, paneId: undefined } })}
      />,
    )
    type('x')
    await send()
    expect(mockSend).toHaveBeenCalledWith('', 'x', 'cur1', [], [], false)
  })

  it('502 delivered_not_submitted never retries, even after time passes', async () => {
    vi.useFakeTimers()
    mockSend.mockRejectedValueOnce(
      new AgentRequestError(502, 'delivered_not_submitted', 'x'),
    )
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(screen.getByRole('status')).toHaveTextContent(
      'The text was pasted but not submitted',
    )
    // Advance time and ensure no automatic retry is attempted
    await act(async () => {
      vi.advanceTimersByTime(10000)
    })
    expect(mockSend).toHaveBeenCalledTimes(1)
    vi.useRealTimers()
  })

  it("an open dialog takes the composer's place", async () => {
    transcript.status = 'blocked'
    promptStore.prompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    render(<ChatComposer {...props()} />)
    expect(promptStore.status).toBe('blocked')
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(
      screen.getByRole('alertdialog', { name: 'Bash command' }),
    ).toBeInTheDocument()
    // Answered: the dialog and the conversation are read again
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /1\.\s*Yes/ }))
    })
    expect(promptStore.refresh).toHaveBeenCalled()
    expect(transcript.refresh).toHaveBeenCalled()
  })

  it('keeps the chip of what still runs above a dialog or the waiting card', () => {
    subagentTree.nodes = [
      { id: 'a1', type: 'explore', status: 'running', depth: 1, children: [] },
    ]
    try {
      transcript.status = 'blocked'
      const { unmount } = render(<ChatComposer {...props()} />)
      expect(
        screen.getByText('Claude Code is waiting for you in the terminal.', {
          selector: ':not(.sr-only, .sr-only *)',
        }),
      ).toBeInTheDocument()
      expect(screen.getByTestId('chat-running-chip')).toHaveTextContent(
        '1 subagent',
      )
      unmount()
      promptStore.prompt = {
        promptId: 'id1',
        kind: 'permission',
        title: 'Bash command',
        options: [{ index: 1, label: 'Yes' }],
      }
      render(<ChatComposer {...props()} />)
      expect(
        screen.getByRole('alertdialog', { name: 'Bash command' }),
      ).toBeInTheDocument()
      expect(screen.getByTestId('chat-running-chip')).toHaveTextContent(
        '1 subagent',
      )
    } finally {
      subagentTree.nodes = []
    }
  })

  it('above a dialog, nothing running leaves no row', () => {
    promptStore.prompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    const { container } = render(<ChatComposer {...props()} />)
    expect(screen.queryByTestId('chat-running-chip')).toBeNull()
    expect(container.querySelector('.empty\\:hidden')).toBeEmptyDOMElement()
  })

  it('waiting with no dialog read points to the terminal', () => {
    transcript.status = 'blocked'
    render(<ChatComposer {...props()} />)
    expect(screen.queryByRole('textbox')).toBeNull()
    // The card, and the live region that announces it
    expect(
      screen.getAllByText('Claude Code is waiting for you in the terminal.'),
    ).toHaveLength(2)
  })

  it('no waiting card before the first dialog read', () => {
    transcript.status = 'blocked'
    promptStore.loaded = false
    render(<ChatComposer {...props()} />)
    expect(
      screen.getByRole('textbox', { name: 'Message to Claude Code' }),
    ).toBeInTheDocument()
  })

  it('a dialog is announced; a dialog gone before the answer says so', async () => {
    promptStore.prompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    mockAnswerPrompt.mockRejectedValueOnce(
      new AgentRequestError(409, 'prompt_changed', 'x'),
    )
    const { container, rerender } = render(<ChatComposer {...props()} />)
    expect(
      container.querySelector('[aria-live="polite"].sr-only'),
    ).toHaveTextContent('Claude Code asks: Bash command')
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /1\.\s*Yes/ }))
    })
    expect(promptStore.show).toHaveBeenCalledWith(null)
    promptStore.prompt = null
    rerender(<ChatComposer {...props()} />)
    expect(screen.getByRole('status')).toHaveTextContent(
      'The dialog closed before the answer was sent.',
    )
  })

  it('a changed dialog replaces the card without a notice', async () => {
    const next: AgentPrompt = {
      promptId: 'id2',
      kind: 'permission',
      title: 'Edit file',
      options: [{ index: 1, label: 'Yes' }],
    }
    promptStore.prompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    mockAnswerPrompt.mockRejectedValueOnce(
      new AgentRequestError(409, 'prompt_changed', 'x', { prompt: next }),
    )
    render(<ChatComposer {...props()} />)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /1\.\s*Yes/ }))
    })
    expect(promptStore.show).toHaveBeenCalledWith(next)
  })

  it('another tab of a wizard starts without the last notice, even with the same question', async () => {
    const tab = (current: number): AgentPrompt => ({
      promptId: `id${current}`,
      kind: 'select',
      title: 'Pick one?',
      options: [{ index: 1, label: 'A' }],
      steps: [
        { label: 'Q', current: current === 0 },
        { label: 'Q', current: current === 1 },
        { label: 'Submit' },
      ],
    })
    promptStore.prompt = tab(0)
    mockAnswerPrompt.mockRejectedValueOnce(
      new AgentRequestError(409, 'prompt_changed', 'x'),
    )
    const { rerender } = render(<ChatComposer {...props()} />)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /1\.\s*A/ }))
    })
    expect(
      screen.getByText('The screen changed; check the dialog again.'),
    ).toBeInTheDocument()
    promptStore.prompt = tab(1)
    rerender(<ChatComposer {...props()} />)
    expect(
      screen.queryByText('The screen changed; check the dialog again.'),
    ).toBeNull()
  })

  it('a dialog the card may not hold whole is announced as such', () => {
    promptStore.prompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
      cut: true,
    }
    const { container, rerender } = render(<ChatComposer {...props()} />)
    const live = container.querySelector('[aria-live="polite"].sr-only')
    expect(live).toHaveTextContent(
      'Claude Code asks: Bash command This card may not show everything. Check the terminal before you accept.',
    )
    // A held message has its own words for it
    promptStore.prompt = { ...promptStore.prompt, kind: 'held' }
    rerender(<ChatComposer {...props()} />)
    expect(live).toHaveTextContent(/^Claude Code asks: Bash command$/)
  })

  describe('what the live region reads out', () => {
    const bash: AgentPrompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    const partial =
      'This card may not show everything. Check the terminal before you accept.'
    const refused = 'Not sent: The agent cannot take input right now.'
    // A screen reader reads what changes in a region already in the page:
    // the texts that changed since the last call, never one drawn with it
    const listen = (container: HTMLElement) => {
      const region = container.querySelector('[aria-live="polite"].sr-only')!
      const records: MutationRecord[] = []
      const seen = new MutationObserver((r) => records.push(...r))
      seen.observe(region, {
        subtree: true,
        childList: true,
        characterData: true,
      })
      return () => {
        expect(region).toBeInTheDocument()
        return [...records.splice(0), ...seen.takeRecords()]
          .flatMap((r) =>
            r.type === 'characterData' ? [r.target] : [...r.addedNodes],
          )
          .map((n) => n.textContent?.trim())
          .filter(Boolean)
      }
    }
    // What is read on the way to a refused message, its notice left on screen
    const refuse = async () => {
      mockSend.mockRejectedValueOnce(
        new AgentRequestError(409, 'input_not_ready', 'a dialog is open'),
      )
      type('hello')
      await send()
    }

    it('a new dialog and its warning, whatever notice is left', async () => {
      const { container, rerender } = render(<ChatComposer {...props()} />)
      const heard = listen(container)
      await refuse()
      expect(heard()).toEqual([refused])
      promptStore.prompt = { ...bash, cut: true }
      rerender(<ChatComposer {...props()} />)
      expect(heard()).toEqual([`Claude Code asks: Bash command ${partial}`])
      // Closed: the notice shows again, and is not read again
      promptStore.prompt = null
      rerender(<ChatComposer {...props()} />)
      expect(screen.getAllByText(refused)).toHaveLength(2)
      expect(heard()).toEqual([])
    })

    it('a notice that comes while the dialog is open', async () => {
      let reject = (_: unknown) => {}
      mockSend.mockReturnValueOnce(
        new Promise((_, r) => {
          reject = r
        }),
      )
      const { container, rerender } = render(<ChatComposer {...props()} />)
      type('hello')
      await send()
      const heard = listen(container)
      promptStore.prompt = bash
      rerender(<ChatComposer {...props()} />)
      expect(heard()).toEqual(['Claude Code asks: Bash command'])
      await act(async () => {
        reject(new AgentRequestError(409, 'input_not_ready', 'x'))
      })
      expect(heard()).toEqual([refused])
    })

    it('another dialog in place of one, with its warning again', () => {
      const cut = { ...bash, cut: true, body: 'touch a.txt' }
      promptStore.prompt = cut
      const { container, rerender } = render(<ChatComposer {...props()} />)
      const heard = listen(container)
      const show = (prompt: AgentPrompt | null) => {
        promptStore.prompt = prompt
        rerender(<ChatComposer {...props()} />)
        return heard()
      }
      expect(show({ ...cut, title: 'Edit file' })).toEqual([
        `Claude Code asks: Edit file ${partial}`,
      ])
      // Named alike, it asks about another command
      expect(show(cut)).toEqual([`Claude Code asks: Bash command ${partial}`])
      expect(show({ ...cut, promptId: 'id2', body: 'touch b.txt' })).toEqual([
        `Claude Code asks: Bash command ${partial}`,
      ])
      // One shown whole has no warning
      expect(show({ ...bash, body: 'touch c.txt' })).toEqual([
        'Claude Code asks: Bash command',
      ])
    })

    it('a wait for the terminal, then the dialog once it is read', () => {
      const { container, rerender } = render(<ChatComposer {...props()} />)
      const heard = listen(container)
      transcript.status = 'blocked'
      rerender(<ChatComposer {...props()} />)
      const waits = 'Claude Code is waiting for you in the terminal.'
      expect(heard()).toEqual([waits])
      promptStore.prompt = { ...bash, cut: true }
      rerender(<ChatComposer {...props()} />)
      expect(heard()).toEqual([`Claude Code asks: Bash command ${partial}`])
      promptStore.prompt = null
      rerender(<ChatComposer {...props()} />)
      expect(heard()).toEqual([waits])
    })

    it('a notice that says the same as the last one', async () => {
      const { container, rerender } = render(<ChatComposer {...props()} />)
      const heard = listen(container)
      const closed = 'The dialog closed before the answer was sent.'
      for (const promptId of ['id1', 'id2']) {
        promptStore.prompt = { ...bash, promptId }
        rerender(<ChatComposer {...props()} />)
        heard()
        mockAnswerPrompt.mockRejectedValueOnce(
          new AgentRequestError(409, 'prompt_changed', 'x'),
        )
        await act(async () => {
          fireEvent.click(screen.getByRole('button', { name: /1\.\s*Yes/ }))
        })
        expect(heard()).toEqual([closed])
        promptStore.prompt = null
        rerender(<ChatComposer {...props()} />)
        expect(heard()).toEqual([])
      }
    })

    it('nothing again when the card only updates', () => {
      promptStore.prompt = bash
      const { container, rerender } = render(<ChatComposer {...props()} />)
      const heard = listen(container)
      promptStore.prompt = { ...bash, promptId: 'id2', autoBlock: true }
      rerender(<ChatComposer {...props()} />)
      expect(heard()).toEqual([])
      // Only the warning when the same dialog gets one
      promptStore.prompt = { ...bash, cut: true }
      rerender(<ChatComposer {...props()} />)
      expect(heard()).toEqual([partial])
      // Nor when the warning goes
      promptStore.prompt = bash
      rerender(<ChatComposer {...props()} />)
      expect(heard()).toEqual([])
    })
  })

  it('an untitled dialog is still announced', () => {
    promptStore.prompt = { kind: 'unsupported', title: '' }
    const { container } = render(<ChatComposer {...props()} />)
    expect(
      container.querySelector('[aria-live="polite"].sr-only'),
    ).toHaveTextContent('Claude Code asks: a question')
  })

  describe('slash commands', () => {
    const options = () => screen.queryAllByRole('option')
    const names = () =>
      options().map((o) => o.querySelector('span span')?.textContent)
    const key = (k: string, init: Partial<KeyboardEventInit> = {}) =>
      fireEvent.keyDown(box(), { key: k, ...init })

    it('opens on "/" at the start, filters and picks without sending', async () => {
      render(<ChatComposer {...props()} />)
      expect(screen.queryByRole('listbox')).toBeNull()
      expect(commandsStore.enabled).toBe(false)
      type('/')
      expect(commandsStore.enabled).toBe(true)
      expect(names()[0]).toBe('/exit')
      expect(box()).toHaveAttribute(
        'aria-controls',
        screen.getByRole('listbox').id,
      )
      expect(box()).toHaveAttribute('aria-activedescendant', options()[0].id)
      type('/comp')
      expect(names()).toEqual(['/compact'])
      key('Enter')
      expect(box()).toHaveValue('/compact ')
      expect((box() as HTMLTextAreaElement).selectionStart).toBe(9)
      expect(screen.queryByRole('listbox')).toBeNull()
      expect(mockSend).not.toHaveBeenCalled()
      // Enter is a new line again once arguments are being typed
      key('Enter')
      expect(mockSend).not.toHaveBeenCalled()
    })

    it('an Enter that confirms an IME word picks no command', () => {
      render(<ChatComposer {...props()} />)
      type('/comp')
      key('Enter', { isComposing: true })
      // Safari's, after the composition ended
      key('Enter', { keyCode: 229 })
      expect(box()).toHaveValue('/comp')
      key('Enter')
      expect(box()).toHaveValue('/compact ')
    })

    it('no built-in in the middle of a message; a space or a new line closes it', () => {
      render(<ChatComposer {...props()} />)
      type('hello /comp')
      expect(screen.queryByRole('listbox')).toBeNull()
      expect(box()).not.toHaveAttribute('aria-controls')
      type('/compact ')
      expect(screen.queryByRole('listbox')).toBeNull()
      type('/compact\n')
      expect(screen.queryByRole('listbox')).toBeNull()
    })

    it('arrow keys move and wrap; Tab picks the highlighted row', () => {
      render(<ChatComposer {...props()} />)
      type('/co')
      const n = options().length
      expect(n).toBeGreaterThan(3)
      key('ArrowUp')
      expect(options()[n - 1]).toHaveAttribute('aria-selected', 'true')
      key('ArrowDown')
      expect(options()[0]).toHaveAttribute('aria-selected', 'true')
      key('ArrowDown')
      key('ArrowDown')
      expect(options()[2]).toHaveAttribute('aria-selected', 'true')
      expect(names()[2]).toBe('/context')
      key('Tab')
      expect(box()).toHaveValue('/context ')
    })

    it('Shift+Enter is a new line, Ctrl+Enter sends, with the list open', async () => {
      render(<ChatComposer {...props()} />)
      type('/comp')
      key('Enter', { shiftKey: true })
      expect(box()).toHaveValue('/comp')
      await act(async () => {
        key('Enter', { ctrlKey: true })
      })
      expect(mockSend).toHaveBeenCalledWith(
        '%3',
        '/comp',
        'cur1',
        [],
        [],
        false,
      )
    })

    it('Escape closes it until the word changes', () => {
      render(<ChatComposer {...props()} />)
      type('/co')
      key('Escape')
      expect(screen.queryByRole('listbox')).toBeNull()
      expect(box()).not.toHaveAttribute('aria-activedescendant')
      type('/com')
      expect(names()[0]).toBe('/compact')
      key('Escape')
      type('/co')
      expect(screen.getByRole('listbox')).toBeTruthy()
      type('')
      type('/')
      expect(screen.getByRole('listbox')).toBeTruthy()
      // Escape with the list closed does nothing special
      type('x')
      key('Escape')
    })

    it('offers the custom commands and skills after "/" anywhere in a message', () => {
      commandsStore.list = [
        {
          name: 'deploy',
          description: 'Ship it',
          source: 'project',
          kind: 'command',
        },
        { name: 'review-pr', source: 'user', kind: 'skill' },
      ]
      render(<ChatComposer {...props()} />)
      type('ship it /')
      expect(commandsStore.enabled).toBe(true)
      expect(names()).toEqual(['/deploy', '/review-pr'])
      type('ship it /rev')
      expect(names()).toEqual(['/review-pr'])
      key('Enter')
      expect(box()).toHaveValue('ship it /review-pr ')
      expect(screen.queryByRole('listbox')).toBeNull()
      // A path is no command; a built-in is offered at the start only
      type('see /usr/bin')
      expect(screen.queryByRole('listbox')).toBeNull()
      type('see /comp')
      expect(screen.queryByRole('listbox')).toBeNull()
      commandsStore.list = []
    })

    it('shows the arguments of the skill a message starts with until one is typed', () => {
      commandsStore.list = [
        {
          name: 'atk:qa',
          source: 'plugin',
          kind: 'skill',
          argumentHint: '[path|issue] [--plan]\u202e',
        },
        { name: 'plain', source: 'user', kind: 'skill' },
      ]
      render(<ChatComposer {...props()} />)
      const hint = () => screen.queryByText(/\[path\|issue\]/)
      type('/atk:qa')
      expect(hint()).toBeNull()
      key('Enter')
      expect(box()).toHaveValue('/atk:qa ')
      // Still read with the list closed, as for a draft kept from before
      expect(commandsStore.enabled).toBe(true)
      expect(hint()).toHaveTextContent('[path|issue] [--plan]⟨U+202E⟩')
      expect(box()).toHaveAccessibleDescription(/\[path\|issue\]/)
      type('/atk:qa x')
      expect(hint()).toBeNull()
      type('/atk:qa\n')
      expect(hint()).toBeNull()
      type('run /atk:qa ')
      expect(hint()).toBeNull()
      type('/plain ')
      expect(hint()).toBeNull()
      type('/unknown ')
      expect(hint()).toBeNull()
      commandsStore.list = []
    })

    it('editing the first word of "/name args" offers the built-ins again', () => {
      render(<ChatComposer {...props()} />)
      type('/co now')
      expect(screen.queryByRole('listbox')).toBeNull()
      const el = box() as HTMLTextAreaElement
      el.setSelectionRange(3, 3)
      fireEvent.select(el)
      expect(names()).toContain('/compact')
      // A command that opens a screen is typed in, not sent with the rest
      // dropped
      fireEvent.click(options()[names().indexOf('/config')])
      expect(mockSend).not.toHaveBeenCalled()
      expect(box()).toHaveValue('/config now')
    })

    it('says when nothing matches, and the keys do nothing then', () => {
      render(<ChatComposer {...props()} />)
      type('/zzzz')
      expect(screen.getByText('No matching command')).toBeTruthy()
      expect(box()).not.toHaveAttribute('aria-controls')
      key('Enter')
      expect(box()).toHaveValue('/zzzz')
    })

    it('lists the project and user commands after the built-ins, tapped to pick', () => {
      commandsStore.list = [
        {
          name: 'deploy',
          description: 'Ship it',
          source: 'project',
          kind: 'command',
        },
        { name: 'compact', description: 'mine', source: 'user', kind: 'skill' },
      ]
      render(<ChatComposer {...props({ isMobile: true })} />)
      type('/dep')
      expect(names()).toEqual(['/deploy'])
      type('/compact')
      // The built-in wins over a custom command of the same name
      expect(options()).toHaveLength(1)
      expect(options()[0].textContent).toContain('built-in')
      type('/dep')
      fireEvent.click(options()[0])
      expect(box()).toHaveValue('/deploy ')
    })

    it('on a phone Enter picks while the list is open', () => {
      render(<ChatComposer {...props({ isMobile: true })} />)
      type('/comp')
      key('Enter')
      expect(box()).toHaveValue('/compact ')
    })

    it('an agent without built-ins lists only its "/" commands', () => {
      commandsStore.list = [{ name: 'mine', source: 'user', kind: 'command' }]
      const p = props()
      render(
        <ChatComposer {...p} session={{ ...p.session, agentName: 'other' }} />,
      )
      type('/')
      expect(names()).toEqual(['/mine'])
      type('$')
      expect(screen.queryByRole('listbox')).toBeNull()
    })

    it('a session without an agent name gets no built-ins either', () => {
      commandsStore.list = [{ name: 'mine', source: 'user', kind: 'command' }]
      const p = props()
      render(
        <ChatComposer
          {...p}
          session={{ ...p.session, agentName: undefined }}
        />,
      )
      type('/')
      expect(names()).toEqual(['/mine'])
    })

    it('a terminal-only command is sent and shows the terminal', async () => {
      render(<ChatComposer {...props()} />)
      type('/mod')
      expect(options()[0].textContent).toContain('opens in Terminal')
      await act(async () => {
        key('Enter')
      })
      expect(mockSend).toHaveBeenCalledWith(
        '%3',
        '/model',
        'cur1',
        [],
        [],
        false,
      )
      expect(showView).toHaveBeenCalledWith('terminal')
      expect(box()).toHaveValue('')
    })

    it('typed with arguments, it stays in the chat; a refusal stays too', async () => {
      render(<ChatComposer {...props()} />)
      type('/model sonnet')
      await send()
      expect(mockSend).toHaveBeenCalledWith(
        '%3',
        '/model sonnet',
        'cur1',
        [],
        [],
        false,
      )
      expect(showView).not.toHaveBeenCalled()
      mockSend.mockRejectedValueOnce(
        new AgentRequestError(409, 'input_not_ready', 'busy'),
      )
      type('/model')
      await send()
      expect(showView).not.toHaveBeenCalled()
    })

    it('/exit asks first, picked or typed; Cancel sends nothing', async () => {
      HTMLDialogElement.prototype.showModal = vi.fn(function (
        this: HTMLDialogElement,
      ) {
        this.setAttribute('open', '')
      })
      HTMLDialogElement.prototype.close = vi.fn()
      render(<ChatComposer {...props()} />)
      type('/ex')
      key('Enter')
      expect(screen.getByText('Exit Claude Code?')).toBeTruthy()
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
      expect(mockSend).not.toHaveBeenCalled()
      type('/quit')
      await send()
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Exit' }))
      })
      expect(mockSend).toHaveBeenCalledWith(
        '%3',
        '/quit',
        'cur1',
        [],
        [],
        false,
      )
      expect(box()).toHaveValue('')
    })

    describe('OpenCode', () => {
      const opencode = () => {
        const p = props()
        return render(
          <ChatComposer
            {...p}
            session={{ ...p.session, agentName: 'opencode' }}
          />,
        )
      }

      beforeEach(() => {
        commandsStore.list = [
          { name: 'review', source: 'custom', kind: 'command' },
          {
            name: 'spike-cmd',
            description: 'A spike command',
            source: 'custom',
            kind: 'command',
          },
          { name: 'proj-skill', source: 'project', kind: 'skill' },
          { name: 'opencode', source: 'system', kind: 'skill' },
        ]
      })

      it('"/" lists its own and the service\'s commands', () => {
        opencode()
        type('/')
        expect(commandsStore.enabled).toBe(true)
        expect(names()).toEqual(['/goal', '/init', '/review', '/spike-cmd'])
        expect(options()[2].textContent).toContain('built-in')
        expect(options()[3].textContent).toContain('custom')
        type('/spi')
        key('Tab')
        expect(box()).toHaveValue('/spike-cmd ')
      })

      it('"@" lists the skills anywhere, and none when none matches', () => {
        opencode()
        type('use @pr')
        expect(commandsStore.enabled).toBe(true)
        expect(screen.getByRole('listbox')).toHaveAttribute(
          'aria-label',
          'Skills',
        )
        expect(names()).toEqual(['@proj-skill'])
        key('Enter')
        expect(box()).toHaveValue('use @proj-skill ')
        // A file or an address: no list, and Escape is not taken
        type('see @src/main.go')
        expect(screen.queryByRole('listbox')).toBeNull()
        const esc = new KeyboardEvent('keydown', {
          key: 'Escape',
          bubbles: true,
          cancelable: true,
        })
        box().dispatchEvent(esc)
        expect(esc.defaultPrevented).toBe(false)
        type('$pr')
        expect(screen.queryByRole('listbox')).toBeNull()
      })

      it('sends "/" and "@" as typed: the server runs them', async () => {
        opencode()
        type('/spike-cmd use @proj-skill')
        await send()
        expect(mockSend).toHaveBeenCalledWith(
          '%3',
          '/spike-cmd use @proj-skill',
          'cur1',
          [],
          [],
          false,
        )
      })
    })

    describe('Codex', () => {
      const codex = (over: Partial<ViewProps> = {}) => {
        const p = props(over)
        return render(
          <ChatComposer
            {...p}
            session={{ ...p.session, agentName: 'codex' }}
          />,
        )
      }
      // Moves the caret (or selects) as a tap or the arrow keys would
      const select = (start: number, end = start) => {
        ;(box() as HTMLTextAreaElement).setSelectionRange(start, end)
        fireEvent.select(box())
      }

      beforeEach(() => {
        commandsStore.list = [
          {
            name: 'skill-a',
            description: 'First',
            source: 'user',
            kind: 'skill',
          },
          { name: 'imagegen', source: 'system', kind: 'skill' },
          { name: 'review', source: 'project', kind: 'skill' },
        ]
      })

      it('"/" lists the Codex built-ins only', () => {
        codex()
        expect(
          screen.getByRole('textbox', { name: 'Message to Codex' }),
        ).toBeInTheDocument()
        type('/')
        expect(names()[0]).toBe('/exit')
        expect(commandsStore.enabled).toBe(false)
        // The skill named review is not a "/" command
        type('/rev')
        expect(names()).toEqual(['/review', '/approve'])
        expect(options()[0].textContent).toContain('built-in')
        type('/mod')
        expect(options()[0].textContent).toContain('opens in Terminal')
      })

      it('"$" at the start lists the skills and picks one', () => {
        codex()
        type('$')
        expect(commandsStore.enabled).toBe(true)
        expect(screen.getByRole('listbox')).toHaveAttribute(
          'aria-label',
          'Skills',
        )
        expect(names()).toEqual(['$skill-a', '$imagegen', '$review'])
        expect(options()[1].textContent).toContain('system')
        type('$zz')
        expect(screen.getByText('No matching skill')).toBeTruthy()
        type('$ima')
        key('Tab')
        expect(box()).toHaveValue('$imagegen ')
        expect((box() as HTMLTextAreaElement).selectionStart).toBe(10)
        expect(screen.queryByRole('listbox')).toBeNull()
        expect(mockSend).not.toHaveBeenCalled()
      })

      it('"$" in the middle of a message replaces only that word', () => {
        codex()
        type('xem $sk')
        expect(names()).toEqual(['$skill-a'])
        key('Enter')
        expect(box()).toHaveValue('xem $skill-a ')
        expect((box() as HTMLTextAreaElement).selectionStart).toBe(13)
        expect(sessionStorage.length).toBeGreaterThan(0)
      })

      it('a pick that changes nothing leaves later typing alone', () => {
        codex()
        type('$skill-a\nfoo')
        select(8)
        key('Enter')
        const el = box() as HTMLTextAreaElement
        expect(el).toHaveValue('$skill-a\nfoo')
        type('$skill-a\nfoox')
        expect(el.selectionStart).toBe(13)
      })

      it('a select-all right after a pick is not undone a frame later', async () => {
        codex()
        type('$sk')
        key('Enter')
        const el = box() as HTMLTextAreaElement
        expect(el).toHaveValue('$skill-a ')
        // What replacing the whole text starts with, before its typing
        el.setSelectionRange(0, el.value.length)
        await act(() => new Promise((ok) => setTimeout(ok, 50)))
        expect([el.selectionStart, el.selectionEnd]).toEqual([0, 9])
      })

      it('follows the caret: inside a word, out of it, a selection', () => {
        codex()
        type('xem $sk ngay')
        expect(screen.queryByRole('listbox')).toBeNull()
        select(7)
        expect(names()).toEqual(['$skill-a'])
        select(4, 7)
        expect(screen.queryByRole('listbox')).toBeNull()
        select(6)
        fireEvent.click(options()[0])
        expect(box()).toHaveValue('xem $skill-a ngay')
      })

      it('Escape closes it for that word only', () => {
        codex()
        type('$sk')
        key('Escape')
        expect(screen.queryByRole('listbox')).toBeNull()
        type('$ski')
        expect(names()).toEqual(['$skill-a'])
        key('Escape')
        type('$ski $')
        expect(screen.getByRole('listbox')).toBeTruthy()
      })

      it('a message with a skill is sent without asking', async () => {
        codex()
        type('dùng $skill-a đi')
        await send()
        expect(mockSend).toHaveBeenCalledWith(
          '%3',
          'dùng $skill-a đi',
          'cur1',
          [],
          [],
          false,
        )
        expect(box()).toHaveValue('')
        expect(screen.queryByRole('listbox')).toBeNull()
        // Ending with a skill name: a space keeps Codex's list from taking Enter
        type('dùng $skill-a')
        await send()
        expect(mockSend).toHaveBeenLastCalledWith(
          '%3',
          'dùng $skill-a ',
          'cur1',
          [],
          [],
          false,
        )
      })

      it('/quit and /logout ask first; /cwd goes as it is', async () => {
        HTMLDialogElement.prototype.showModal = vi.fn(function (
          this: HTMLDialogElement,
        ) {
          this.setAttribute('open', '')
        })
        HTMLDialogElement.prototype.close = vi.fn()
        codex()
        type('/quit')
        await send()
        expect(screen.getByText('Exit Codex?')).toBeTruthy()
        fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
        type('/logout')
        await send()
        expect(mockSend).not.toHaveBeenCalled()
        fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
        type('/cwd')
        await send()
        expect(mockSend).toHaveBeenCalledWith(
          '%3',
          '/cwd',
          'cur1',
          [],
          [],
          false,
        )
      })

      it('Claude Code opens nothing on "$", and sends it as typed', async () => {
        render(<ChatComposer {...props()} />)
        type('$sk')
        expect(screen.queryByRole('listbox')).toBeNull()
        await send()
        expect(mockSend).toHaveBeenCalledWith(
          '%3',
          '$sk',
          'cur1',
          [],
          [],
          false,
        )
      })

      it('follows the caret before the agent turns to Codex', () => {
        const p = props()
        const { rerender } = render(<ChatComposer {...p} />)
        type('$sk and more')
        ;(box() as HTMLTextAreaElement).setSelectionRange(3, 3)
        fireEvent.select(box())
        rerender(
          <ChatComposer
            {...p}
            session={{ ...p.session, agentName: 'codex' }}
          />,
        )
        expect(names()).toEqual(['$skill-a'])
      })
    })

    it('nothing is sent before the conversation is read or while too long', async () => {
      transcript.cursor = undefined
      const { rerender } = render(<ChatComposer {...props()} />)
      type('/mod')
      await act(async () => {
        key('Enter')
      })
      expect(mockSend).not.toHaveBeenCalled()
      transcript.cursor = 'cur1'
      rerender(<ChatComposer {...props()} />)
      type(`/${'a'.repeat(MAX_MESSAGE_BYTES + 1)}`)
      await act(async () => {
        key('Enter', { ctrlKey: true })
      })
      expect(mockSend).not.toHaveBeenCalled()
    })
  })
})

describe('ChatComposer: a message shown before it is sent', () => {
  it('empties the box and shows the message at once, until the send comes back', async () => {
    let finish: (v: { queued: boolean }) => void = () => {}
    mockSend.mockImplementationOnce(() => new Promise((r) => (finish = r)))
    transcript.entries = [
      { id: 'u1', role: 'user', parts: [{ kind: 'text', text: 'before' }] },
    ] as TranscriptEntry[]
    const shown = renderHook(() => useOutgoing('%3'))
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(box()).toHaveValue('')
    expect(sessionStorage.getItem('termote-chat-draft:%3')).toBeNull()
    expect(shown.result.current).toEqual([
      expect.objectContaining({ text: 'hello', after: 'u1', state: 'sending' }),
    ])
    await act(async () => finish({ queued: false }))
    expect(shown.result.current[0].state).toBe('sent')
  })

  it('takes it back to the box when the send fails', async () => {
    let fail: (e: unknown) => void = () => {}
    mockSend.mockImplementationOnce(() => new Promise((_, r) => (fail = r)))
    const shown = renderHook(() => useOutgoing('%3'))
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(shown.result.current).toHaveLength(1)
    await act(async () => fail(new AgentRequestError(409, 'busy', 'busy')))
    expect(shown.result.current).toEqual([])
    expect(box()).toHaveValue('hello')
    expect(sessionStorage.getItem('termote-chat-draft:%3')).toBe('hello')
  })

  it('puts it back before what went into the box meanwhile', async () => {
    let fail: (e: unknown) => void = () => {}
    mockSend.mockImplementationOnce(() => new Promise((_, r) => (fail = r)))
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    act(() => requestDraftInsert('%3', { name: 'compact', source: 'builtin' }))
    await act(async () => fail(new AgentRequestError(409, 'busy', 'busy')))
    expect(box()).toHaveValue('hello\n\n/compact ')
  })

  it('keeps a command or a shell line in the box until it is sent', async () => {
    mockSend.mockImplementation(() => new Promise(() => {}))
    const shown = renderHook(() => useOutgoing('%3'))
    render(<ChatComposer {...props()} />)
    type('/compact')
    await send()
    expect(box()).toHaveValue('/compact')
    cleanup()
    render(<ChatComposer {...props()} />)
    type('!ls')
    stubDialog()
    await send()
    await runShell()
    expect(box()).toHaveValue('!ls')
    cleanup()
    render(<ChatComposer {...props()} />)
    type('/unknown-one now')
    await send()
    expect(box()).toHaveValue('/unknown-one now')
    expect(shown.result.current).toEqual([])
  })

  it("shows one running the agent's own command or skill at once", async () => {
    mockSend.mockImplementation(() => new Promise(() => {}))
    commandsStore.list = [
      { name: 'review-pr', source: 'user', kind: 'skill' },
    ] as AgentCommand[]
    const shown = renderHook(() => useOutgoing('%3'))
    render(<ChatComposer {...props()} />)
    type('/review-pr 12')
    await send()
    expect(box()).toHaveValue('')
    expect(shown.result.current).toEqual([
      expect.objectContaining({ text: '/review-pr 12', state: 'sending' }),
    ])
  })

  it('drops a message queued by an agent whose queue the Chat view does not show', async () => {
    transcript.status = 'working'
    mockSend.mockResolvedValueOnce({ queued: true })
    const shown = renderHook(() => useOutgoing('%3'))
    const p = props()
    render(
      <ChatComposer {...p} session={{ ...p.session, agentName: 'opencode' }} />,
    )
    type('next')
    await send()
    expect(shown.result.current).toEqual([])
  })

  it('keeps one queued by Claude Code, for the queue under the conversation', async () => {
    transcript.status = 'working'
    mockSend.mockResolvedValueOnce({ queued: true })
    const shown = renderHook(() => useOutgoing('%3'))
    render(<ChatComposer {...props()} />)
    type('next')
    await send()
    expect(shown.result.current).toEqual([
      expect.objectContaining({ text: 'next', state: 'queued' }),
    ])
  })
})

describe('ChatComposer prompt templates', () => {
  const withTemplates = (over: Partial<ViewProps> = {}) =>
    props({
      mux: {
        backend: 'tmux',
        caps: {
          clientSideSelect: false,
          copyMode: true,
          agentChat: true,
          templates: true,
        },
      },
      ...over,
    })
  const review = {
    id: 't1',
    name: 'Code review',
    text: 'Review {{input}}',
    updated: 'u',
  }
  const deploy = {
    id: 't2',
    name: 'Zebra deploy',
    text: 'ship it',
    updated: 'u',
  }
  const options = () => screen.queryAllByRole('option')
  const key = (k: string, init: Partial<KeyboardEventInit> = {}) =>
    fireEvent.keyDown(box(), { key: k, ...init })
  // Picks made, as the fill dialog takes them
  let fills: TemplateFill[] = []
  let off = () => {}

  beforeEach(() => {
    promptTemplates.templates = [review, deploy]
    fills = []
    off = onTemplateFill(() => {
      const f = takeTemplateFill()
      if (f) fills.push(f)
    })
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
  })
  afterEach(() => off())

  it('has no Templates button or group without them on the server', () => {
    render(<ChatComposer {...props()} />)
    expect(screen.queryByRole('button', { name: 'Templates' })).toBeNull()
    type('/zeb')
    expect(screen.queryByText('Templates')).toBeNull()
    expect(promptTemplates.refresh).not.toHaveBeenCalled()
  })

  it('the Templates button picks one for the fill dialog; Manage opens Settings', () => {
    const openSettings = vi.fn()
    const { rerender } = render(
      <ChatComposer {...withTemplates({ openSettings })} />,
    )
    const button = screen.getByRole('button', { name: 'Templates' })
    expect(button).toHaveAttribute('aria-haspopup', 'dialog')
    fireEvent.click(button)
    expect(promptTemplates.refresh).toHaveBeenCalled()
    fireEvent.click(screen.getByRole('option', { name: /Zebra deploy/ }))
    expect(fills).toEqual([{ paneId: '%3', templateId: 't2', agent: 'claude' }])
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(mockSend).not.toHaveBeenCalled()

    fireEvent.click(button)
    fireEvent.click(screen.getByRole('button', { name: 'Manage templates…' }))
    expect(openSettings).toHaveBeenCalledWith('templates')
    expect(screen.queryByRole('dialog')).toBeNull()
    fireEvent.click(button)
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()

    // No Settings to open: no Manage
    rerender(<ChatComposer {...withTemplates()} />)
    fireEvent.click(button)
    expect(
      screen.queryByRole('button', { name: 'Manage templates…' }),
    ).toBeNull()
  })

  it('lists them after the commands in the / list, never highlighted first', () => {
    render(<ChatComposer {...withTemplates()} />)
    type('/zeb')
    expect(promptTemplates.refresh).toHaveBeenCalled()
    const group = screen.getByRole('group', { name: 'Templates' })
    expect(group).toHaveTextContent('Zebra deploy')
    // No command matches: nothing highlighted, Enter does what it did
    expect(box()).not.toHaveAttribute('aria-activedescendant')
    key('Enter', { ctrlKey: true })
    expect(fills).toEqual([])
    key('Enter')
    expect(fills).toEqual([])
    expect(box()).toHaveValue('/zeb')
    // An arrow goes there; Enter picks it, the draft kept until Insert
    key('ArrowDown')
    expect(box()).toHaveAttribute('aria-activedescendant', options()[0].id)
    key('Enter')
    expect(fills).toEqual([
      {
        paneId: '%3',
        templateId: 't2',
        agent: 'claude',
        at: { start: 0, end: 4, was: '/zeb' },
      },
    ])
    expect(box()).toHaveValue('/zeb')
    expect(screen.queryByRole('listbox')).toBeNull()
  })

  it('a command found is highlighted first; arrows reach a template', () => {
    render(<ChatComposer {...withTemplates()} />)
    promptTemplates.templates = [review, { ...deploy, name: 'compact notes' }]
    type('/comp')
    const all = options()
    expect(all.map((o) => o.textContent?.slice(0, 8))).toEqual([
      '/compact',
      'compact ',
    ])
    expect(box()).toHaveAttribute('aria-activedescendant', all[0].id)
    key('ArrowUp')
    expect(box()).toHaveAttribute('aria-activedescendant', all[1].id)
    key('Tab')
    expect(fills[0]).toMatchObject({ templateId: 't2' })
    // The other way round: ArrowUp from nothing highlighted ends on the last
    // A pick holds the list shut while the draft is a "/" word
    fills = []
    type('')
    promptTemplates.templates = [review, deploy]
    type('/zeb')
    expect(box()).not.toHaveAttribute('aria-activedescendant')
    key('ArrowUp')
    expect(box()).toHaveAttribute('aria-activedescendant', options()[0].id)
    fireEvent.click(options()[0])
    expect(fills[0]).toMatchObject({ templateId: 't2' })
  })

  it('a filled template replaces the /name, or goes where the caret was', () => {
    render(<ChatComposer {...withTemplates()} />)
    type('/de')
    act(() =>
      requestDraftInsert(
        '%3',
        { text: 'ship it', at: { start: 0, end: 3, was: '/de' } },
        'claude',
      ),
    )
    expect(box()).toHaveValue('ship it')
    expect(box()).toHaveFocus()
    expect((box() as HTMLTextAreaElement).selectionStart).toBe(7)
    // The /name changed meanwhile: at the caret instead
    ;(box() as HTMLTextAreaElement).setSelectionRange(4, 4)
    act(() =>
      requestDraftInsert(
        '%3',
        { text: 'X', at: { start: 0, end: 3, was: '/de' } },
        'claude',
      ),
    )
    expect(box()).toHaveValue('shipX it')
    expect(mockSend).not.toHaveBeenCalled()
    // Asked for another agent: dropped
    act(() => requestDraftInsert('%3', { text: 'nope' }, 'codex'))
    expect(box()).toHaveValue('shipX it')
  })

  it('a reply the desktop app kept goes after the draft, a blank line between, taken once', () => {
    const taken = vi.fn()
    sessionStorage.setItem('termote-chat-draft:%3', 'mine')
    requestDraftInsert('%3', { text: 'kept', append: true, onTaken: taken })
    render(<ChatComposer {...props()} />)
    expect(box()).toHaveValue('mine\n\nkept')
    expect(box()).toHaveFocus()
    expect((box() as HTMLTextAreaElement).selectionStart).toBe(10)
    expect(taken).toHaveBeenCalledTimes(1)
    expect(mockSend).not.toHaveBeenCalled()
    // An empty draft takes it as it is; one ending in a line or a blank
    // line gets what is missing
    type('')
    act(() => requestDraftInsert('%3', { text: 'a', append: true }))
    expect(box()).toHaveValue('a')
    type('x\n')
    act(() => requestDraftInsert('%3', { text: 'b', append: true }))
    expect(box()).toHaveValue('x\n\nb')
    type('y\n\n')
    act(() => requestDraftInsert('%3', { text: 'c', append: true }))
    expect(box()).toHaveValue('y\n\nc')
  })

  it('a template for a composer never focused goes at the end of the draft', () => {
    sessionStorage.setItem('termote-chat-draft:%3', 'draft ')
    requestDraftInsert('%3', { text: 'more' }, 'claude')
    render(<ChatComposer {...withTemplates()} />)
    expect(box()).toHaveValue('draft more')
  })
})

describe('ChatComposer quotes', () => {
  beforeEach(() => resetChatSelections())
  const quoteButton = () =>
    screen.queryByRole('button', { name: 'Quote selected text' })
  const quote = (text: string) => {
    act(() => setChatSelection('%3', text))
    fireEvent.click(quoteButton() as HTMLElement)
  }
  const area = () => box() as HTMLTextAreaElement

  it('shows the button only while the pane keeps a selection', () => {
    render(<ChatComposer {...props()} />)
    expect(quoteButton()).toBeNull()
    act(() => setChatSelection('%4', 'other pane'))
    expect(quoteButton()).toBeNull()
    act(() => setChatSelection('%3', 'a'))
    expect(quoteButton()).toHaveAttribute('title', 'Quote selected text')
    act(() => setChatSelection('%3', null))
    expect(quoteButton()).toBeNull()
  })

  it('quotes into an empty draft, then again in order, the caret under each', () => {
    const clear = vi.spyOn(
      document.getSelection() as Selection,
      'removeAllRanges',
    )
    render(<ChatComposer {...props()} />)
    quote('1. Which port?')
    expect(box()).toHaveValue('> 1. Which port?\n\n')
    expect(box()).toHaveFocus()
    expect(area().selectionStart).toBe(area().value.length)
    // Quoted: forgotten, the button gone, the page's selection cleared
    expect(hasChatSelection('%3')).toBe(false)
    expect(quoteButton()).toBeNull()
    expect(clear).toHaveBeenCalled()
    type(`${area().value}7680`)
    quote('2. Which user?')
    quote('3. Which [Image #1]?')
    expect(box()).toHaveValue(
      '> 1. Which port?\n\n7680\n\n> 2. Which user?\n\n> 3. Which [Image 1]?\n\n',
    )
    expect(area().selectionStart).toBe(area().value.length)
    expect(mockSend).not.toHaveBeenCalled()
  })

  it('goes after the caret as a paragraph of its own, replacing nothing', () => {
    render(<ChatComposer {...uploadsProps()} />)
    type('see [Image #1] here\nnext')
    fireEvent.focus(box())
    // What is selected in the box stays
    area().setSelectionRange(4, 14)
    quote('q')
    expect(box()).toHaveValue('see [Image #1]\n\n> q\n\n\n\n here\nnext')
    expect(area().selectionStart).toBe('see [Image #1]\n\n> q\n\n'.length)
    // At the start of a line: one more line feed makes the blank line
    type('one\n\n\ntwo')
    area().setSelectionRange(4, 4)
    quote('q')
    expect(box()).toHaveValue('one\n\n> q\n\n\n\ntwo')
  })

  it('a draft ending on a blank line gets no more', () => {
    sessionStorage.setItem('termote-chat-draft:%3', 'a\n\n')
    render(<ChatComposer {...props()} />)
    quote('q')
    expect(box()).toHaveValue('a\n\n> q\n\n')
  })

  it('a selection of only whitespace offers no quote', () => {
    render(<ChatComposer {...props()} />)
    act(() => setChatSelection('%3', ' \u00a0\n'))
    expect(quoteButton()).toBeNull()
    expect(chatSelection('%3')).toBe('')
  })

  it('keeps the focus where it is on a press, and is off while sending', async () => {
    let finish: (v: unknown) => void = () => {}
    mockSend.mockImplementationOnce(
      () =>
        new Promise((r) => {
          finish = r
        }),
    )
    render(<ChatComposer {...props()} />)
    act(() => setChatSelection('%3', 'a'))
    const down = new MouseEvent('mousedown', {
      bubbles: true,
      cancelable: true,
    })
    ;(quoteButton() as HTMLElement).dispatchEvent(down)
    expect(down.defaultPrevented).toBe(true)
    expect(fireEvent.pointerDown(quoteButton() as HTMLElement)).toBe(false)
    type('hi')
    await send()
    expect(quoteButton()).toBeDisabled()
    await act(async () => {
      finish({ queued: false })
    })
    expect(quoteButton()).not.toBeDisabled()
  })

  it('has no button while the agent asks', () => {
    promptStore.prompt = {
      promptId: 'id1',
      kind: 'permission',
      title: 'Bash command',
      options: [{ index: 1, label: 'Yes' }],
    }
    act(() => setChatSelection('%3', 'a'))
    render(<ChatComposer {...props()} />)
    expect(quoteButton()).toBeNull()
  })
})

describe('ChatComposer while the agent works', () => {
  // OpenCode's queue is not read off a screen: the composer says a message
  // went into it
  const opencodeProps = () => {
    const p = props()
    return { ...p, session: { ...p.session, agentName: 'opencode' } }
  }

  it('sends to the agent, which queues it, and says so for OpenCode', async () => {
    transcript.status = 'working'
    mockSend.mockResolvedValueOnce({ queued: true })
    render(<ChatComposer {...opencodeProps()} />)
    type('next step')
    await send()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      'next step',
      'cur1',
      [],
      [],
      false,
    )
    expect(box()).toHaveValue('')
    expect(screen.getByRole('status')).toHaveTextContent(
      'Queued: OpenCode reads it when it is ready.',
    )
  })

  it('says nothing for an agent whose queue the Chat view shows', async () => {
    transcript.status = 'working'
    for (const agentName of ['claude', 'codex']) {
      mockSend.mockResolvedValueOnce({ queued: true })
      const p = props()
      const { unmount } = render(
        <ChatComposer {...p} session={{ ...p.session, agentName }} />,
      )
      type('next step')
      await send()
      expect(mockSend).toHaveBeenCalled()
      expect(box()).toHaveValue('')
      expect(screen.queryByText(/Queued/)).toBeNull()
      unmount()
    }
  })

  it('says queued only until the agent takes the message', async () => {
    const said = (id: string, text: string): TranscriptEntry => ({
      id,
      role: 'user',
      parts: [{ kind: 'text', text }],
    })
    transcript.status = 'working'
    transcript.entries = [said('u1', 'first')]
    mockSend.mockResolvedValueOnce({ queued: true })
    const { rerender } = render(<ChatComposer {...opencodeProps()} />)
    type('next step')
    await send()
    expect(screen.getByRole('status')).toHaveTextContent('Queued')
    // A tool result on the user's side is not the message taken
    transcript.entries = [
      ...transcript.entries,
      { id: 'r', role: 'user', parts: [{ kind: 'tool', result: 'ok' }] },
    ]
    rerender(<ChatComposer {...opencodeProps()} />)
    expect(screen.getByRole('status')).toHaveTextContent('Queued')
    transcript.entries = [...transcript.entries, said('u2', 'next step')]
    rerender(<ChatComposer {...opencodeProps()} />)
    expect(screen.queryByText(/Queued/)).toBeNull()
  })

  it('says nothing queued once the agent took it before the send came back', async () => {
    transcript.status = 'working'
    let finish = () => {}
    mockSend.mockImplementationOnce(
      () =>
        new Promise((r) => {
          finish = () => r({ queued: true })
        }),
    )
    const { rerender } = render(<ChatComposer {...opencodeProps()} />)
    type('next step')
    await send()
    transcript.entries = [
      { id: 'u2', role: 'user', parts: [{ kind: 'text', text: 'next step' }] },
    ]
    rerender(<ChatComposer {...opencodeProps()} />)
    await act(async () => finish())
    expect(screen.queryByText(/Queued/)).toBeNull()
  })

  it('a queued command that opens a screen keeps the Chat view', async () => {
    transcript.status = 'working'
    mockSend.mockResolvedValueOnce({ queued: true })
    render(<ChatComposer {...props()} />)
    type('/model')
    await send()
    expect(mockSend).toHaveBeenCalledWith('%3', '/model', 'cur1', [], [], false)
    expect(showView).not.toHaveBeenCalled()
  })

  it('a message read right away shows no notice', async () => {
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(screen.queryByRole('status')).toBeNull()
  })
})

describe('ChatComposer over a draft in the terminal', () => {
  const refuse = () =>
    mockSend.mockRejectedValueOnce(
      new AgentRequestError(409, 'input_has_draft', 'a draft'),
    )

  it('offers to clear it and send the message in its place', async () => {
    refuse()
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(box()).toHaveValue('hello')
    mockSend.mockResolvedValueOnce({ queued: false })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Clear it and send' }))
    })
    expect(mockSend).toHaveBeenLastCalledWith(
      '%3',
      'hello',
      'cur1',
      [],
      [],
      true,
    )
    expect(box()).toHaveValue('')
    expect(
      screen.queryByRole('button', { name: 'Clear it and send' }),
    ).toBeNull()
  })

  it('shows the draft the box holds when the server read it', async () => {
    mockSend.mockRejectedValueOnce(
      new AgentRequestError(409, 'input_has_draft', 'a draft', {
        draft: 'half typed',
      }),
    )
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(
      screen.getAllByText(
        'Not sent: the input box in the terminal already holds “half typed”. Send or clear it there.',
      ).length,
    ).toBeGreaterThan(0)
    expect(
      screen.getByRole('button', { name: 'Clear it and send' }),
    ).toBeTruthy()
  })

  const refuseWithDraft = () =>
    mockSend.mockRejectedValueOnce(
      new AgentRequestError(409, 'input_has_draft', 'a draft', {
        draft: 'half typed',
      }),
    )
  const sendIt = async () => {
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send it' }))
    })
  }

  it('sends the terminal draft as it is, keeping this message', async () => {
    refuseWithDraft()
    mockSubmitDraft.mockResolvedValueOnce(undefined)
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    await sendIt()
    expect(mockSubmitDraft).toHaveBeenLastCalledWith('%3', 'cur1', 'half typed')
    expect(box()).toHaveValue('hello')
    expect(
      screen.getAllByText(
        'Sent what the terminal held. Your message is still here; send it when you want.',
      ).length,
    ).toBeGreaterThan(0)
    expect(screen.queryByRole('button', { name: 'Send it' })).toBeNull()
  })

  it('tells why the terminal draft was not sent', async () => {
    refuseWithDraft()
    mockSubmitDraft.mockRejectedValueOnce(
      new AgentRequestError(409, 'draft_changed', 'changed'),
    )
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    await sendIt()
    expect(
      screen.getAllByText(
        'Not sent: The input box in the terminal changed since; nothing was sent.',
      ).length,
    ).toBeGreaterThan(0)
    expect(box()).toHaveValue('hello')
  })

  it('reloads the conversation when the session changed meanwhile', async () => {
    refuseWithDraft()
    mockSubmitDraft.mockRejectedValueOnce(
      new AgentRequestError(409, 'session_changed', 'changed'),
    )
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    await sendIt()
    expect(
      screen.getAllByText(
        'The conversation changed; it has been reloaded. Send again if you still want to.',
      ).length,
    ).toBeGreaterThan(0)
  })

  it('offers no Send it without the draft', async () => {
    refuse()
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(screen.queryByRole('button', { name: 'Send it' })).toBeNull()
  })

  it('does not offer it while the agent works', async () => {
    transcript.status = 'working'
    refuseWithDraft()
    render(<ChatComposer {...props()} />)
    type('hello')
    await send()
    expect(
      screen.getAllByText(
        'Not sent: the input box in the terminal already holds “half typed”. Send or clear it there.',
      ).length,
    ).toBeGreaterThan(0)
    expect(
      screen.queryByRole('button', { name: 'Clear it and send' }),
    ).toBeNull()
    expect(screen.queryByRole('button', { name: 'Send it' })).toBeNull()
  })
})

describe('ChatComposer Stop', () => {
  const stopButton = () =>
    screen.queryByRole('button', { name: 'Stop Claude Code' })
  const working = (over: Partial<ViewProps> = {}) => {
    transcript.status = 'working'
    const p = props(over)
    p.session.panes = [
      { id: '%3', label: 'claude', hasAgent: true, agentSince: 'a' },
    ]
    return p
  }

  it('shows only while the agent works, never view-only', () => {
    const { rerender } = render(<ChatComposer {...props()} />)
    expect(stopButton()).toBeNull()
    rerender(<ChatComposer {...working({ readOnly: true })} />)
    expect(stopButton()).toBeNull()
    transcript.cursor = undefined
    rerender(<ChatComposer {...working()} />)
    expect(stopButton()).toBeNull()
  })

  it('stands out filled red before Send, which stays to queue a message', () => {
    render(<ChatComposer {...working()} />)
    const stop = stopButton() as HTMLElement
    expect(stop).toHaveClass('bg-danger')
    const send = screen.getByRole('button', { name: 'Send' })
    expect(
      stop.compareDocumentPosition(send) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
  })

  it('none while only background work is left, kept while stopping', async () => {
    promptStore.background = '1 background agent'
    const p = working()
    const { rerender } = render(<ChatComposer {...p} />)
    expect(stopButton()).toBeNull()
    promptStore.background = undefined
    rerender(<ChatComposer {...p} />)
    await act(async () => {
      fireEvent.click(stopButton() as HTMLElement)
    })
    promptStore.background = '1 shell'
    rerender(<ChatComposer {...p} />)
    expect(
      screen.getByRole('button', { name: 'Stopping Claude Code…' }),
    ).toBeDisabled()
  })

  it('stops the conversation shown, then waits for the status to change', async () => {
    const p = working()
    const { rerender } = render(<ChatComposer {...p} />)
    await act(async () => {
      fireEvent.click(stopButton() as HTMLElement)
    })
    expect(mockInterrupt).toHaveBeenCalledTimes(1)
    expect(mockInterrupt).toHaveBeenCalledWith('%3', 'cur1')
    const busy = screen.getByRole('button', { name: 'Stopping Claude Code…' })
    expect(busy).toBeDisabled()
    // Pressed again while stopping: nothing more is sent.
    fireEvent.click(busy)
    expect(mockInterrupt).toHaveBeenCalledTimes(1)
    transcript.status = 'idle'
    rerender(<ChatComposer {...p} />)
    expect(stopButton()).toBeNull()
    expect(screen.queryByRole('button', { name: /^Stopping/ })).toBeNull()
  })

  it('says why it was not stopped', async () => {
    const cases: [unknown, RegExp, boolean][] = [
      [
        new AgentRequestError(409, 'agent_not_working', 'no'),
        /^Not stopped: The agent is not working/,
        false,
      ],
      [
        new AgentRequestError(409, 'agent_blocked', 'no'),
        /^Not stopped: The agent waits for an answer to a dialog/,
        true,
      ],
      [
        new AgentRequestError(409, 'interrupt_pending', 'no'),
        /^Not stopped: The agent was just stopped/,
        false,
      ],
      [
        new TypeError('offline'),
        /^Could not reach the server; the agent/,
        false,
      ],
    ]
    for (const [err, text, terminal] of cases) {
      mockInterrupt.mockRejectedValueOnce(err)
      const { unmount } = render(<ChatComposer {...working()} />)
      await act(async () => {
        fireEvent.click(stopButton() as HTMLElement)
      })
      expect(screen.getByRole('status')).toHaveTextContent(text)
      expect(!!screen.queryByRole('button', { name: /Open terminal/ })).toBe(
        terminal,
      )
      // Refused: it can be pressed again.
      expect(stopButton()).not.toBeDisabled()
      unmount()
    }
    expect(transcript.refresh).not.toHaveBeenCalled()
  })

  it('a changed conversation is reloaded, never stopped by itself', async () => {
    mockInterrupt.mockRejectedValueOnce(
      new AgentRequestError(409, 'session_changed', 'no'),
    )
    render(<ChatComposer {...working()} />)
    await act(async () => {
      fireEvent.click(stopButton() as HTMLElement)
    })
    expect(screen.getByRole('status')).toHaveTextContent(
      'The conversation changed; it has been reloaded. Stop again',
    )
    expect(transcript.refresh).toHaveBeenCalled()
    expect(mockInterrupt).toHaveBeenCalledTimes(1)
  })
})

describe('ChatComposer suggestion', () => {
  it('shows the suggestion and Tab takes it into an empty box', () => {
    promptStore.suggestion = 'Run the tests again'
    render(<ChatComposer {...props()} />)
    expect(box()).toHaveAttribute('placeholder', 'Run the tests again')
    expect(screen.getByText('Tab to use the suggestion')).toBeInTheDocument()
    fireEvent.keyDown(box(), { key: 'Tab' })
    expect(box()).toHaveValue('Run the tests again')
    expect(screen.getByText('Ctrl+Enter to send')).toBeInTheDocument()
  })

  it('leaves a typed draft and Shift+Tab alone', () => {
    promptStore.suggestion = 'Run the tests again'
    render(<ChatComposer {...props()} />)
    const shift = fireEvent.keyDown(box(), { key: 'Tab', shiftKey: true })
    expect(shift).toBe(true)
    expect(box()).toHaveValue('')
    type('mine')
    expect(fireEvent.keyDown(box(), { key: 'Tab' })).toBe(true)
    expect(box()).toHaveValue('mine')
  })

  it('the Use the suggestion button takes it, shown only while the box is empty', () => {
    promptStore.suggestion = 'Run the tests again'
    render(<ChatComposer {...props({ isMobile: true })} />)
    const use = screen.getByRole('button', { name: 'Use the suggestion' })
    // Pressing it keeps the box focused (the phone keyboard stays open)
    expect(fireEvent.pointerDown(use)).toBe(false)
    expect(fireEvent.mouseDown(use)).toBe(false)
    fireEvent.click(use)
    expect(box()).toHaveValue('Run the tests again')
    expect(box()).toHaveFocus()
    expect(
      screen.queryByRole('button', { name: 'Use the suggestion' }),
    ).not.toBeInTheDocument()
  })

  it('shows a suggestion the agent cut but never takes it', () => {
    promptStore.suggestion = 'Check the server l…'
    promptStore.suggestionCut = true
    render(<ChatComposer {...props()} />)
    expect(box()).toHaveAttribute('placeholder', 'Check the server l…')
    expect(screen.queryByText('Tab to use the suggestion')).toBeNull()
    expect(screen.getByText('Ctrl+Enter to send')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Use the suggestion' }),
    ).not.toBeInTheDocument()
    expect(fireEvent.keyDown(box(), { key: 'Tab' })).toBe(true)
    expect(box()).toHaveValue('')
  })

  it('keeps the usual placeholder without one or for a view-only device', () => {
    const { unmount } = render(<ChatComposer {...props()} />)
    expect(box()).toHaveAttribute('placeholder', 'Message')
    unmount()
    promptStore.suggestion = 'Run the tests again'
    render(<ChatComposer {...props({ readOnly: true })} />)
    expect(box()).toHaveAttribute('placeholder', 'Message')
    expect(
      screen.queryByRole('button', { name: 'Use the suggestion' }),
    ).not.toBeInTheDocument()
    expect(fireEvent.keyDown(box(), { key: 'Tab' })).toBe(true)
    expect(box()).toHaveValue('')
  })
})

describe('ChatComposer: a queued first message', () => {
  const first: FirstMessage = {
    text: 'look',
    ids: ['u1'],
    at: [0],
    draft: '[Image #1] look',
    items: [{ key: 99, n: 1, thumb: null, status: 'ready' as const, id: 'u1' }],
  }
  const started = (over: Record<string, unknown> = {}) => {
    // Taken once, as the real one: the record then has nothing queued
    const takeQueued = vi.fn<() => typeof first | undefined>()
    takeQueued.mockReturnValueOnce(first)
    return {
      takeQueued,
      agentStart: {
        starts: {
          '%3': {
            kind: 'claude' as const,
            phase: 'ready' as const,
            since: 0,
            first: first.draft,
            pending: first,
            queued: true,
            ...over,
          },
        },
        start: vi.fn(),
        takeQueued,
        clearFirst: vi.fn(),
      },
    }
  }

  it('sends it once the agent takes messages, taken first so it goes once', async () => {
    const s = started()
    await act(async () => {
      render(<ChatComposer {...props({ agentStart: s.agentStart })} />)
    })
    expect(s.takeQueued).toHaveBeenCalledWith('%3')
    expect(mockSend).toHaveBeenCalledWith('%3', 'look', 'cur1', ['u1'], [0])
    expect(transcript.refresh).toHaveBeenCalled()
  })

  it('waits for the conversation, a dialog to close, and the same agent', async () => {
    for (const over of [
      () => {
        transcript.cursor = undefined
      },
      () => {
        promptStore.prompt = {
          promptId: 'p',
          kind: 'trust',
          title: 'Trust?',
          options: [],
        }
      },
      () => {
        promptStore.loaded = false
      },
      () => {
        transcript.status = 'blocked'
      },
    ]) {
      over()
      const s = started()
      const { unmount } = render(
        <ChatComposer {...props({ agentStart: s.agentStart })} />,
      )
      expect(s.takeQueued).not.toHaveBeenCalled()
      unmount()
      transcript.cursor = 'cur1'
      transcript.status = 'idle'
      promptStore.prompt = null
      promptStore.loaded = true
    }
    transcript.entries = [
      { id: 'u', role: 'user', parts: [{ kind: 'text', text: 'hi' }] },
    ]
    const talking = started()
    const t1 = render(
      <ChatComposer {...props({ agentStart: talking.agentStart })} />,
    )
    expect(talking.takeQueued).not.toHaveBeenCalled()
    t1.unmount()
    transcript.entries = []
    const codex = started({ kind: 'codex' })
    const { unmount } = render(
      <ChatComposer {...props({ agentStart: codex.agentStart })} />,
    )
    expect(codex.takeQueued).not.toHaveBeenCalled()
    unmount()
    const ro = started()
    render(
      <ChatComposer
        {...props({ agentStart: ro.agentStart, readOnly: true })}
      />,
    )
    expect(ro.takeQueued).not.toHaveBeenCalled()
  })

  it('puts it back in the box, with its images, when it fails', async () => {
    mockSend.mockRejectedValue(
      new AgentRequestError(409, 'session_changed', 'x', { images: ['u1'] }),
    )
    sessionStorage.setItem('termote-chat-draft:%3', 'typed')
    const s = started()
    await act(async () => {
      render(<ChatComposer {...uploadsProps({ agentStart: s.agentStart })} />)
    })
    expect((box() as HTMLTextAreaElement).value).toBe(
      '[Image #1] look\n\ntyped',
    )
    // No bubble nor working row above the box any more
    expect(s.agentStart.clearFirst).toHaveBeenCalledWith('%3')
    expect(transcript.refresh).toHaveBeenCalled()
    expect(screen.getByRole('button', { name: /Remove image 1/ })).toBeTruthy()
  })

  it('puts it back alone in an empty box, with the reason', async () => {
    mockSend.mockRejectedValue(
      new AgentRequestError(409, 'input_not_ready', 'a dialog is open'),
    )
    const s = started({ pending: { ...first, items: undefined } })
    s.takeQueued.mockReset()
    s.takeQueued.mockReturnValueOnce({ ...first, items: undefined })
    await act(async () => {
      render(<ChatComposer {...props({ agentStart: s.agentStart })} />)
    })
    expect((box() as HTMLTextAreaElement).value).toBe('[Image #1] look')
    expect(transcript.refresh).not.toHaveBeenCalled()
  })

  it('sends nothing when the queue was taken meanwhile', async () => {
    const s = started()
    s.takeQueued.mockReset()
    await act(async () => {
      render(<ChatComposer {...props({ agentStart: s.agentStart })} />)
    })
    expect(s.takeQueued).toHaveBeenCalled()
    expect(mockSend).not.toHaveBeenCalled()
  })
})

describe('ChatComposer dropped files', () => {
  beforeEach(() => {
    resetChatFiles()
  })
  afterEach(() => {
    vi.unstubAllEnvs()
  })

  const desktopDrop = async (paths: string[], target = 'chat') => {
    await act(async () => {
      window.dispatchEvent(
        new CustomEvent('termote-file-drop', { detail: { paths, target } }),
      )
    })
  }
  const browserDrop = async (dropped: File[]) => {
    await act(async () => {
      fireEvent.drop(box(), {
        dataTransfer: { types: ['Files'], files: dropped },
      })
    })
  }
  const chips = () =>
    screen
      .queryAllByRole('button', { name: /^Remove / })
      .map((b) => b.getAttribute('aria-label'))
      .filter((name) => !name?.startsWith('Remove image'))

  it('the desktop app drops paths as chips; the message ends with them', async () => {
    vi.stubEnv('MODE', 'desktop')
    render(<ChatComposer {...props()} />)
    await desktopDrop(['/home/u/a.pdf', '/home/u/my notes/b.html'])
    // Another element's drop is not the composer's
    await desktopDrop(['/x.txt'], 'terminal')
    expect(chips()).toEqual(['Remove a.pdf', 'Remove b.html'])
    expect(screen.getByText('PDF')).toBeInTheDocument()
    // Files alone can be sent
    expect(sendButton()).toBeEnabled()
    type('summarize')
    await send()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      'summarize /home/u/a.pdf "/home/u/my notes/b.html"',
      'cur1',
      [],
      [],
      false,
    )
    expect(chips()).toEqual([])
  })

  it('takes a file dragged from Files as a chip, on another machine too', async () => {
    render(<ChatComposer {...props()} />)
    const type = 'application/x-termote-paths'
    setCurrentMachineForTest('0123456789abcdef')
    try {
      await act(async () => {
        fireEvent.drop(box(), {
          dataTransfer: {
            types: [type, 'text/plain'],
            files: [],
            getData: (t: string) =>
              t === type ? JSON.stringify(['/srv/app/notes.md']) : '',
          },
        })
      })
    } finally {
      setCurrentMachineForTest('')
    }
    expect(chips()).toEqual(['Remove notes.md'])
  })

  it('a refused message puts its files back', async () => {
    vi.stubEnv('MODE', 'desktop')
    mockSend.mockRejectedValueOnce(new AgentRequestError(409, 'busy', 'busy'))
    render(<ChatComposer {...props()} />)
    await desktopDrop(['/a.pdf'])
    type('read')
    await send()
    expect(box()).toHaveValue('read')
    expect(chips()).toEqual(['Remove a.pdf'])
  })

  it("turns a Windows path into the WSL server's, and refuses another share", async () => {
    vi.stubEnv('MODE', 'desktop')
    const caps = {
      clientSideSelect: false,
      copyMode: true,
      agentChat: true,
      wslMounts: '/mnt/',
      wslShare: '\\\\wsl.localhost\\Ubuntu',
    }
    render(<ChatComposer {...props({ mux: { backend: 'tmux', caps } })} />)
    await desktopDrop(['C:\\Users\\a b\\x.pdf'])
    await desktopDrop(['\\\\nas\\share\\y.pdf'])
    expect(
      screen.getAllByText("Termote's panes cannot reach this file", {
        exact: false,
      }).length,
    ).toBeGreaterThan(0)
    await send()
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      '"/mnt/c/Users/a b/x.pdf"',
      'cur1',
      [],
      [],
      false,
    )
  })

  it('a command confirmed first still takes its files out of the box', async () => {
    vi.stubEnv('MODE', 'desktop')
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
    render(<ChatComposer {...props()} />)
    await desktopDrop(['/a.pdf'])
    type('/quit')
    await send()
    expect(mockSend).not.toHaveBeenCalled()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Exit' }))
    })
    expect(mockSend).toHaveBeenCalledWith(
      '%3',
      '/quit /a.pdf',
      'cur1',
      [],
      [],
      false,
    )
    expect(chips()).toEqual([])
  })

  it('view only takes no drop', async () => {
    vi.stubEnv('MODE', 'desktop')
    render(<ChatComposer {...props({ readOnly: true })} />)
    await desktopDrop(['/a.pdf'])
    expect(chips()).toEqual([])
  })

  it('a browser attaches dropped images and refuses other files', async () => {
    render(<ChatComposer {...uploadsProps()} />)
    await browserDrop([
      png(),
      new File(['x'], 'a.pdf', { type: 'application/pdf' }),
    ])
    expect(mockUpload).toHaveBeenCalledTimes(1)
    expect(box()).toHaveValue('[Image #1]')
    expect(
      screen.getAllByText(/A browser can only drop images/).length,
    ).toBeGreaterThan(0)
    expect(chips()).toEqual([])
  })

  it('refuses a drop for another machine, a path with a control character, and past the limit', async () => {
    vi.stubEnv('MODE', 'desktop')
    render(<ChatComposer {...props()} />)
    setCurrentMachineForTest('0123456789abcdef')
    try {
      await desktopDrop(['/a.pdf'])
    } finally {
      setCurrentMachineForTest('')
    }
    expect(
      screen.getAllByText(/The machine open here cannot see files/).length,
    ).toBeGreaterThan(0)
    await desktopDrop(['/ok.pdf', '/bad\u0007.pdf'])
    expect(chips()).toEqual([])
    expect(
      screen.getAllByText("Termote's panes cannot reach this file", {
        exact: false,
      }).length,
    ).toBeGreaterThan(0)
    await desktopDrop(
      Array.from({ length: MAX_CHAT_FILES + 1 }, (_, i) => `/f${i}.txt`),
    )
    expect(chips()).toHaveLength(MAX_CHAT_FILES)
    expect(
      screen.getAllByText(`At most ${MAX_CHAT_FILES} files per message.`)
        .length,
    ).toBeGreaterThan(0)
    // A chip's ✕ takes its file off
    fireEvent.click(screen.getByRole('button', { name: 'Remove f0.txt' }))
    expect(chips()).toHaveLength(MAX_CHAT_FILES - 1)
  })

  it('a browser without uploads refuses dropped images; dragged files light the box', async () => {
    render(<ChatComposer {...props()} />)
    const card = document.querySelector('[data-file-drop-target="chat"]')
    expect(card).not.toBeNull()
    fireEvent.dragEnter(card as Element, {
      dataTransfer: { types: ['Files'], files: [] },
    })
    expect(card).toHaveClass('file-drop-target-active')
    await browserDrop([png()])
    expect(mockUpload).not.toHaveBeenCalled()
    expect(
      screen.getAllByText('This server cannot take image uploads').length,
    ).toBeGreaterThan(0)
    expect(screen.queryByText(/A browser can only drop images/)).toBeNull()
  })

  it('a chip opens its file in a Place, or says why it cannot', async () => {
    vi.stubEnv('MODE', 'desktop')
    const caps = {
      clientSideSelect: false,
      copyMode: true,
      agentChat: true,
      files: true,
    }
    render(<ChatComposer {...props({ mux: { backend: 'tmux', caps } })} />)
    await desktopDrop(['/notes/a.md'])
    const open = async () => {
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: /^a\.md/ }))
      })
    }
    files.follow.mockResolvedValueOnce('outside')
    files.places.mockResolvedValueOnce('opened')
    await open()
    expect(files.places).toHaveBeenCalledWith('%3', '/notes/a.md')
    expect(showView).toHaveBeenCalledWith('files')
    showView.mockClear()
    files.follow.mockResolvedValueOnce('missing')
    await open()
    expect(screen.getAllByText('Not found').length).toBeGreaterThan(0)
    // A result with nothing to say says nothing
    files.follow.mockResolvedValueOnce('stale')
    await open()
    // Opened read only once the transcript names it
    files.follow.mockResolvedValueOnce('outside')
    files.places.mockResolvedValueOnce('outside')
    files.outside.mockResolvedValueOnce(null)
    await open()
    expect(showView).toHaveBeenCalledWith('files')
    showView.mockClear()
    files.follow.mockResolvedValueOnce('outside')
    files.places.mockResolvedValueOnce('outside')
    files.outside.mockResolvedValueOnce('files.follow.failed')
    await open()
    expect(showView).not.toHaveBeenCalled()
    expect(
      screen.getAllByText("This link can't be opened").length,
    ).toBeGreaterThan(0)
  })

  it('a chip opens its file in Files, or names the folder to add', async () => {
    vi.stubEnv('MODE', 'desktop')
    const caps = {
      clientSideSelect: false,
      copyMode: true,
      agentChat: true,
      files: true,
    }
    render(<ChatComposer {...props({ mux: { backend: 'tmux', caps } })} />)
    await desktopDrop(['/repo/a.md', '/mnt/c/Users/u/Downloads/b.pdf'])
    files.follow.mockResolvedValueOnce('opened')
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^a\.md/ }))
    })
    expect(files.follow).toHaveBeenCalledWith('%3', '/repo/a.md')
    expect(showView).toHaveBeenCalledWith('files')
    showView.mockClear()
    files.follow.mockResolvedValueOnce('outside')
    files.places.mockResolvedValueOnce('outside')
    files.outside.mockResolvedValueOnce('chat.view.outside')
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^b\.pdf/ }))
    })
    expect(showView).not.toHaveBeenCalled()
    expect(
      screen.getAllByText(
        'termote restart --allow-path "/mnt/c/Users/u/Downloads"',
        { exact: false },
      ).length,
    ).toBeGreaterThan(0)
  })
})
