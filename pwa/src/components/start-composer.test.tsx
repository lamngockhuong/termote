import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resetChatAttachments } from '../hooks/use-chat-attachments'
import type { StartAgentKind } from '../hooks/use-mux-api'
import { AGENT_START_FLAGS_EVENT } from '../hooks/use-mux-api'
import type { FirstMessage, StartRecord } from '../hooks/use-start-agent'
import { loadDraft, saveDraft } from '../utils/chat-draft'
import {
  addShellRun,
  clearShellDraft,
  clearShellRuns,
  loadShellDraft,
  resetShellRunsForTest,
  saveShellDraft,
  shellDraftRevision,
} from '../utils/shell-chat'
import { StartComposer } from './start-composer'

const mockUpload = vi.fn()
const mockPick = vi.fn()
vi.mock('../utils/upload-image', async (orig) => ({
  ...(await orig<typeof import('../utils/upload-image')>()),
  uploadImage: (...a: unknown[]) => mockUpload(...a),
  pickImageFile: () => mockPick(),
}))
vi.mock('../utils/image-thumbnail', () => ({
  imageThumbnail: async () => null,
}))

const PANE = 'w1:p1'
const KINDS: StartAgentKind[] = ['claude', 'codex', 'opencode']
const onStart =
  vi.fn<
    (
      kind: StartAgentKind,
      m: FirstMessage,
      choice: { mode?: string; extraFlags?: number },
    ) => Promise<boolean>
  >()

const box = () =>
  screen.getByRole('textbox', { name: /^Message to / }) as HTMLTextAreaElement
const type = (v: string) => fireEvent.change(box(), { target: { value: v } })
const sendButton = () => screen.getByRole('button', { name: 'Send' })
const chip = () => screen.getByRole('button', { name: /^Agent: / })
// The agent the chip names
const chipKind = () => chip().getAttribute('aria-label')?.replace('Agent: ', '')
// Picks an agent from the chip's menu
const pick = (name: string) => {
  fireEvent.click(chip())
  fireEvent.click(screen.getByRole('menuitemradio', { name }))
}
const attachButton = () => screen.getByRole('button', { name: 'Attach image' })
const png = () => new File(['x'], 'a.png', { type: 'image/png' })

function show(
  over: Partial<Parameters<typeof StartComposer>[0]> = {},
): ReturnType<typeof render> {
  return render(
    <StartComposer
      paneId={PANE}
      kinds={KINDS}
      uploads
      onStart={onStart}
      {...over}
    />,
  )
}

const attach = async () => {
  mockPick.mockResolvedValueOnce(png())
  await act(async () => {
    fireEvent.click(attachButton())
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  sessionStorage.clear()
  localStorage.clear()
  resetShellRunsForTest()
  resetChatAttachments()
  onStart.mockResolvedValue(true)
  mockUpload.mockResolvedValue({
    ok: true,
    upload: { id: 'u1', path: '/c/u1.png', insert: '/c/u1.png' },
  })
})

describe('StartComposer', () => {
  it('starts the agent of its chip with the first message, then clears', async () => {
    show()
    expect(
      screen.getByText('Your first message starts Claude Code in this pane.'),
    ).toBeTruthy()
    expect(chipKind()).toBe('Claude Code')
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
    type('  ')
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
    type('fix the bug')
    expect(loadDraft(PANE)).toBe('fix the bug')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(onStart).toHaveBeenCalledWith(
      'claude',
      {
        text: 'fix the bug',
        ids: [],
        at: [],
        draft: 'fix the bug',
        items: [],
      },
      { mode: 'default', extraFlags: 0 },
    )
    expect(box().value).toBe('')
    expect(loadDraft(PANE)).toBe('')
  })

  it('keeps the message when the start is refused, and says why', async () => {
    onStart.mockResolvedValue(false)
    const { rerender } = show()
    type('hello')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(box().value).toBe('hello')
    const record: StartRecord = {
      kind: 'claude',
      phase: 'failed',
      error: 'dialogs.startAgent.paneBusy',
      since: 0,
    }
    rerender(
      <StartComposer
        paneId={PANE}
        kinds={KINDS}
        uploads
        onStart={onStart}
        record={record}
      />,
    )
    expect(screen.getByRole('alert').textContent).toMatch(/running something/)
  })

  it('remembers the agent picked, and sends with the send key', async () => {
    const { unmount } = show({ isMobile: true })
    pick('Codex')
    expect(box().placeholder).toBe('Message to Codex')
    type('go')
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(onStart).not.toHaveBeenCalled()
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
    })
    expect(onStart).toHaveBeenCalledWith('codex', expect.anything(), {
      mode: 'default',
      extraFlags: 0,
    })
    unmount()
    show()
    expect(chipKind()).toBe('Codex')
  })

  it('picks the agent from a menu over the chip, the current one checked', () => {
    show({ kinds: ['claude', 'opencode'] })
    expect(chip()).toHaveAttribute('aria-haspopup', 'menu')
    expect(chip().querySelector('[data-agent-logo="claude"]')).toBeTruthy()
    fireEvent.click(chip())
    const menu = screen.getByRole('menu', { name: 'Agent' })
    // Opens above the chip, leaving what is under the composer in sight
    expect(menu).toHaveClass('bottom-full')
    const items = screen.getAllByRole('menuitemradio')
    expect(items.map((i) => i.textContent)).toEqual(['Claude Code', 'OpenCode'])
    expect(items[0]).toHaveAttribute('aria-checked', 'true')
    expect(items[1]).toHaveAttribute('aria-checked', 'false')
    fireEvent.click(items[1])
    expect(screen.queryByRole('menu')).toBeNull()
    expect(chipKind()).toBe('OpenCode')
    expect(box().placeholder).toBe('Message to OpenCode')
  })

  it('a tap inside the open menu does not take the focus to the box', () => {
    show()
    fireEvent.click(chip())
    const menu = screen.getByRole('menu')
    const down = fireEvent.pointerDown(menu)
    expect(down).toBe(true)
    expect(document.activeElement).not.toBe(box())
  })

  it('the chip cannot open its menu while the message is on its way', async () => {
    let done: (ok: boolean) => void = () => {}
    onStart.mockReturnValue(new Promise((r) => (done = r)))
    show()
    type('hi')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(chip()).toBeDisabled()
    await act(async () => done(false))
    expect(chip()).not.toBeDisabled()
  })

  it('a kind the server no longer starts falls back to the first', () => {
    localStorage.setItem('termote-start-kind', 'codex')
    show({ kinds: ['claude', 'opencode'] })
    expect(chipKind()).toBe('Claude Code')
  })

  it('loads the pane draft, and refuses a message over the limit', () => {
    saveDraft(PANE, 'x'.repeat(17 * 1024))
    show()
    expect(box().value.length).toBe(17 * 1024)
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByText(/KiB/)).toBeTruthy()
  })

  it('attaches images for Claude Code and sends them with their positions', async () => {
    show()
    type('look')
    await attach()
    expect(box().value).toContain('[Image #1]')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    const [, m] = onStart.mock.calls[0]
    expect(m.ids).toEqual(['u1'])
    expect(m.draft).toContain('[Image #1]')
    expect(m.text).not.toContain('[Image #1]')
    expect(m.items?.length).toBe(1)
  })

  it('removes an image with its token, and with the image button', async () => {
    show()
    await attach()
    type('no image')
    expect(screen.queryByRole('button', { name: /Remove image 1/ })).toBeNull()
    await attach()
    fireEvent.click(screen.getByRole('button', { name: /Remove image/ }))
    expect(box().value).not.toContain('[Image')
  })

  it('pastes an image for Claude Code only', async () => {
    show()
    const data = {
      items: [{ kind: 'file', type: 'image/png', getAsFile: () => png() }],
      files: [png()],
      types: ['Files'],
      getData: () => '',
    }
    await act(async () => {
      fireEvent.paste(box(), { clipboardData: data })
    })
    expect(mockUpload).toHaveBeenCalledTimes(1)
    pick('OpenCode')
    await act(async () => {
      fireEvent.paste(box(), { clipboardData: data })
    })
    expect(mockUpload).toHaveBeenCalledTimes(1)
    // Text pasted goes in as usual
    fireEvent.paste(box(), { clipboardData: { ...data, items: [], files: [] } })
  })

  it('offers no images to Codex and OpenCode, and holds a message that has some', async () => {
    show()
    type('look')
    await attach()
    pick('Codex')
    expect((attachButton() as HTMLButtonElement).disabled).toBe(true)
    expect(attachButton().title).toBe(
      'Codex takes images from its second message on',
    )
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
    // Said where touch and screen readers find it, not only in a title
    expect(
      screen.getByText('Codex takes images from its second message on', {
        selector: 'p',
      }),
    ).toBeTruthy()
  })

  it('has no image button without uploads', () => {
    show({ uploads: false })
    expect(screen.queryByRole('button', { name: 'Attach image' })).toBeNull()
  })

  it('a tap on the card focuses the box; a picked file of none attaches nothing', async () => {
    show()
    const card = box().parentElement as HTMLElement
    fireEvent.pointerDown(card)
    expect(document.activeElement).toBe(box())
    fireEvent.pointerDown(chip())
    mockPick.mockResolvedValueOnce(null)
    await act(async () => {
      fireEvent.click(attachButton())
    })
    expect(mockUpload).not.toHaveBeenCalled()
  })

  it('shows an upload that failed', async () => {
    mockUpload.mockResolvedValue({ ok: false, reason: 'too_large' })
    show()
    await attach()
    expect(screen.getByRole('alert')).toBeTruthy()
    type(`${box().value} x`)
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
  })

  it('ignores the send key with nothing to send, and the hint follows the setting', async () => {
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatSendKey: 'enter' }),
    )
    show()
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Enter' })
    })
    expect(onStart).not.toHaveBeenCalled()
    fireEvent.keyDown(box(), { key: 'a' })
  })

  it('removes the right one of two images, and refuses a sixth', async () => {
    show()
    await attach()
    await attach()
    fireEvent.click(screen.getByRole('button', { name: /Remove image 2/ }))
    expect(box().value).toContain('[Image #1]')
    expect(box().value).not.toContain('[Image #2]')
    const data = {
      items: [{ kind: 'file', type: 'image/png', getAsFile: () => png() }],
      files: [png()],
      types: ['Files'],
      getData: () => '',
    }
    for (let i = 0; i < 5; i++) {
      await act(async () => {
        fireEvent.paste(box(), { clipboardData: data })
      })
    }
    expect(screen.getAllByRole('button', { name: /Remove image/ }).length).toBe(
      5,
    )
    expect(screen.getByRole('alert')).toBeTruthy()
  })

  it('pastes text as usual', () => {
    show()
    fireEvent.paste(box(), {
      clipboardData: {
        items: [],
        files: [],
        types: ['text/plain'],
        getData: () => 'hi',
      },
    })
    expect(mockUpload).not.toHaveBeenCalled()
  })

  it('asks before a message that runs a shell command in the agent', async () => {
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
    const question = /Run this as a shell command/
    show()
    type('!ls')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(screen.getByText(question)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByText(question)).toBeNull()
    expect(onStart).not.toHaveBeenCalled()
    await act(async () => {
      fireEvent.click(sendButton())
    })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Run' }))
    })
    expect(onStart).toHaveBeenCalledTimes(1)
  })
})

describe('StartComposer with the shell offered', () => {
  const cmdBox = () =>
    screen.getByRole('textbox', {
      name: 'Command to run',
    }) as HTMLTextAreaElement

  it('offers Terminal after the agents only when it can run commands', () => {
    show()
    fireEvent.click(chip())
    expect(screen.queryByRole('menuitemradio', { name: 'Terminal' })).toBeNull()
  })

  it('clears the sent command once typed, before Chat shows it, unless edited meanwhile', async () => {
    let draftWhenTyped: string | null = null
    const run = vi.fn(async (_c: string, typed?: () => void) => {
      typed?.()
      draftWhenTyped = loadShellDraft(PANE)
      return null
    })
    show({ onRunCommand: run })
    pick('Terminal')
    fireEvent.change(cmdBox(), { target: { value: 'ls' } })
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(draftWhenTyped).toBe('')
    expect(cmdBox().value).toBe('')
    // Text written while the command was on its way stays
    run.mockImplementationOnce(async (_c: string, typed?: () => void) => {
      saveShellDraft(PANE, 'pwd')
      typed?.()
      return null
    })
    fireEvent.change(cmdBox(), { target: { value: 'date' } })
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(loadShellDraft(PANE)).toBe('pwd')
  })

  it('empties the composer drawn anew while the command was on its way', async () => {
    let typed: () => void = () => {}
    let done: (v: null) => void = () => {}
    const run = vi.fn(
      (_c: string, t?: () => void) =>
        new Promise<string | null>((resolve) => {
          typed = t ?? (() => {})
          done = resolve
        }),
    )
    // Terminal the only choice: a program runs in the pane
    const first = show({ onRunCommand: run, kinds: [] })
    fireEvent.change(cmdBox(), { target: { value: 'hello' } })
    fireEvent.click(sendButton())
    // Clear while it is typed: another composer, with the draft
    first.unmount()
    show({ onRunCommand: run, kinds: [] })
    expect(cmdBox().value).toBe('hello')
    await act(async () => {
      typed()
      done(null)
    })
    expect(cmdBox().value).toBe('')
    expect(loadShellDraft(PANE)).toBe('')
  })

  it('leaves an agent message alone when the Terminal draft is cleared', () => {
    show({ onRunCommand: vi.fn(async () => null) })
    fireEvent.change(box(), { target: { value: 'fix the build' } })
    saveShellDraft(PANE, 'ls')
    expect(clearShellDraft(PANE, shellDraftRevision(PANE))).toBe(true)
    expect(box().value).toBe('fix the build')
  })

  it('runs the message as a command, starting no agent, never remembered for other panes', async () => {
    const run = vi.fn(async () => null)
    const { unmount } = show({ onRunCommand: run })
    pick('Terminal')
    expect(
      screen.getByText("Your message runs as a command in this pane's shell."),
    ).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Attach image' })).toBeNull()
    fireEvent.change(cmdBox(), { target: { value: '  ls -la ' } })
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(run).toHaveBeenCalledWith('ls -la', expect.any(Function))
    expect(onStart).not.toHaveBeenCalled()
    expect(cmdBox().value).toBe('')
    expect(loadShellDraft(PANE)).toBe('')
    unmount()
    // Not saved as the kind picked last: a composer opens on its agent
    expect(localStorage.getItem('termote-start-kind')).not.toBe('shell')
    const next = show({ onRunCommand: run, compact: true })
    expect(box()).toBeTruthy()
    next.unmount()
    // A pane that ran commands from Chat opens on Terminal, compact with
    // no lead line
    addShellRun(PANE, 'ls', { prompt: '$', before: [] })
    try {
      show({ onRunCommand: run, compact: true })
      expect(cmdBox()).toBeTruthy()
      expect(screen.queryByText(/runs as a command/)).toBeNull()
    } finally {
      clearShellRuns(PANE)
    }
  })

  it('keeps its own max-width unless it fills the column it is put in', () => {
    const first = show({ compact: true })
    expect(box().closest('.text-left')).toHaveClass('max-w-2xl')
    first.unmount()
    show({ compact: true, fill: true })
    expect(box().closest('.text-left')).not.toHaveClass('max-w-2xl')
  })

  it('keeps a draft with its recipient: an agent message never comes back as a command', () => {
    const run = vi.fn(async () => null)
    addShellRun(PANE, 'ls', { prompt: '$', before: [] })
    // Written for Claude Code, in a pane that ran commands from Chat
    saveDraft(PANE, 'rm the old logs')
    const first = show({ onRunCommand: run })
    expect(chipKind()).toBe('Claude Code')
    expect(box().value).toBe('rm the old logs')
    // Terminal picked for that text: the text goes with it, the user's choice
    pick('Terminal')
    expect(cmdBox().value).toBe('rm the old logs')
    expect(loadDraft(PANE)).toBe('')
    expect(loadShellDraft(PANE)).toBe('rm the old logs')
    first.unmount()
    // A Terminal draft opens on Terminal; an empty box takes the other
    // recipient's own draft when it is picked
    saveDraft(PANE, 'explain this')
    saveShellDraft(PANE, '')
    const second = show({ onRunCommand: run })
    expect(chipKind()).toBe('Claude Code')
    pick('Terminal')
    expect(cmdBox().value).toBe('explain this')
    second.unmount()
    saveDraft(PANE, '')
    saveShellDraft(PANE, 'make test')
    show({ onRunCommand: run })
    expect(cmdBox().value).toBe('make test')
    fireEvent.change(cmdBox(), { target: { value: '' } })
    saveDraft(PANE, 'agent text')
    pick('Claude Code')
    expect(box().value).toBe('agent text')
    clearShellRuns(PANE)
  })

  it('clears after a command ran only the draft it sent, not one written since', async () => {
    let answer: (v: string | null) => void = () => {}
    const run = vi.fn(
      () =>
        new Promise<string | null>((ok) => {
          answer = ok
        }),
    )
    show({ onRunCommand: run })
    pick('Terminal')
    fireEvent.change(cmdBox(), { target: { value: 'pwd' } })
    fireEvent.click(sendButton())
    // Another composer of this pane (its runs cleared meanwhile) writes one
    saveShellDraft(PANE, 'git status')
    await act(async () => {
      answer(null)
    })
    expect(loadShellDraft(PANE)).toBe('git status')
  })

  it('takes no Terminal an older version saved as the kind picked last', () => {
    localStorage.setItem('termote-start-kind', 'shell')
    try {
      show({ onRunCommand: vi.fn(async () => null) })
      expect(box()).toBeTruthy()
    } finally {
      localStorage.removeItem('termote-start-kind')
    }
  })

  it('Terminal picked, then no longer offered: an agent takes its place, the draft kept', () => {
    const run = vi.fn(async () => null)
    const { rerender } = show({ onRunCommand: run })
    pick('Terminal')
    fireEvent.change(cmdBox(), { target: { value: 'echo hi' } })
    rerender(
      <StartComposer paneId={PANE} kinds={KINDS} uploads onStart={onStart} />,
    )
    expect(chipKind()).toBe('Claude Code')
    expect(box().value).toBe('echo hi')
    fireEvent.click(sendButton())
    expect(run).not.toHaveBeenCalled()
    expect(onStart).toHaveBeenCalled()
  })

  it('keeps the command and says why when it was not run, sending once at a time', async () => {
    let answer: (v: string | null) => void = () => {}
    const run = vi.fn(
      () =>
        new Promise<string | null>((ok) => {
          answer = ok
        }),
    )
    show({ onRunCommand: run })
    pick('Terminal')
    fireEvent.change(cmdBox(), { target: { value: 'pwd' } })
    fireEvent.click(sendButton())
    // On its way: a second send waits
    fireEvent.click(sendButton())
    expect(run).toHaveBeenCalledTimes(1)
    await act(async () => {
      answer('Clear the command line first.')
    })
    expect(screen.getByRole('alert').textContent).toBe(
      'Clear the command line first.',
    )
    expect(cmdBox().value).toBe('pwd')
  })
})

describe('StartComposer: the mode chip', () => {
  const modeChip = () => screen.getByRole('button', { name: /^Mode: / })
  const stubFlags = (kinds: Record<string, { count: number }>) =>
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(JSON.stringify({ kinds, editable: false }), {
            status: 200,
          }),
      ),
    )

  it('shows no count of extra flags it could not read', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('{}', { status: 500 })),
    )
    show({ modes: 'all' })
    await act(async () => {})
    expect(modeChip().getAttribute('aria-label')).toBe('Mode: Ask first')
    expect(screen.queryByText(/^\+\d/)).toBeNull()
    vi.unstubAllGlobals()
  })

  it('counts an agent listed without flags as none, and drops a late read', async () => {
    let answer!: (r: Response) => void
    vi.stubGlobal(
      'fetch',
      vi.fn(
        () =>
          new Promise<Response>((r) => {
            answer = r
          }),
      ),
    )
    const gone = show({ modes: 'all' })
    gone.unmount()
    await act(async () => {
      answer(new Response(JSON.stringify({ kinds: {} }), { status: 200 }))
    })
    stubFlags({ claude: null as never })
    show({ modes: 'all' })
    await act(async () => {})
    expect(screen.queryByText(/^\+\d/)).toBeNull()
    vi.unstubAllGlobals()
  })

  it('counts the extra flags again once they are saved', async () => {
    stubFlags({ claude: { count: 0 } })
    show({ modes: 'all' })
    await act(async () => {})
    expect(screen.queryByText('+1')).toBeNull()
    stubFlags({ claude: { count: 1 } })
    await act(async () => {
      window.dispatchEvent(new Event(AGENT_START_FLAGS_EVENT))
    })
    expect(screen.getByText('+1')).toBeTruthy()
    vi.unstubAllGlobals()
  })

  it('keeps the count of the newest read, not an older one answering later', async () => {
    const answers: ((r: Response) => void)[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>((r) => answers.push(r))),
    )
    const counts = (n: number) =>
      new Response(JSON.stringify({ kinds: { claude: { count: n } } }), {
        status: 200,
      })
    show({ modes: 'all' })
    act(() => {
      window.dispatchEvent(new Event(AGENT_START_FLAGS_EVENT))
    })
    expect(answers).toHaveLength(2)
    await act(async () => {
      answers[1](counts(2))
    })
    await act(async () => {
      answers[0](counts(0))
    })
    expect(screen.getByText('+2')).toBeTruthy()
    vi.unstubAllGlobals()
  })

  it('lets the chips give way on a narrow row, never the send button', async () => {
    stubFlags({ claude: { count: 0 } })
    for (const isMobile of [true, false]) {
      const { unmount } = show({ modes: 'all', isMobile })
      await act(async () => {})
      // The row holding the chips and the send button
      const row = sendButton().parentElement as HTMLElement
      expect(row.contains(chip())).toBe(true)
      // Each chip sits in an item of the row that shrinks below its label
      // (cut short with an ellipsis); the send button is an item of its own,
      // which keeps its size
      for (const c of [chip(), modeChip()]) {
        const item = [...row.children].find((e) => e.contains(c))
        expect(item?.classList.contains('min-w-0')).toBe(true)
      }
      expect(sendButton().classList.contains('shrink-0')).toBe(true)
      unmount()
    }
    vi.unstubAllGlobals()
  })

  it('is not shown when the server takes no mode', () => {
    show()
    expect(screen.queryByRole('button', { name: /^Mode: / })).toBeNull()
  })

  it("starts in the agent's mode from Settings, or the one picked", async () => {
    stubFlags({ claude: { count: 2 }, codex: { count: 0 } })
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ agentStartModeClaude: 'plan' }),
    )
    show({ modes: 'all' })
    await act(async () => {})
    expect(modeChip().getAttribute('aria-label')).toBe('Mode: Plan')
    // The desktop app's extra flags for Claude Code
    expect(screen.getByText('+2')).toBeTruthy()
    fireEvent.click(modeChip())
    // A mode that loosens says so
    expect(
      screen.getAllByText('In this mode Claude Code acts without asking you')
        .length,
    ).toBe(3)
    fireEvent.click(
      screen.getByRole('menuitemradio', { name: /^Bypass permissions/ }),
    )
    expect(modeChip().getAttribute('aria-label')).toBe(
      'Mode: Bypass permissions',
    )
    type('go')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(onStart).toHaveBeenCalledWith('claude', expect.anything(), {
      mode: 'bypass',
      extraFlags: 2,
    })
    vi.unstubAllGlobals()
  })

  it('offers only the modes that ask where this client may not loosen them', async () => {
    stubFlags({})
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ agentStartModeClaude: 'bypass' }),
    )
    show({ modes: 'safe' })
    await act(async () => {})
    // The saved default loosens: this server would refuse it
    expect(modeChip().getAttribute('aria-label')).toBe('Mode: Ask first')
    fireEvent.click(modeChip())
    expect(
      screen.getAllByRole('menuitemradio').map((e) => e.textContent),
    ).toEqual(['Ask first', 'Plan'])
    fireEvent.keyDown(document.activeElement ?? document.body, {
      key: 'Escape',
    })
    vi.unstubAllGlobals()
  })

  it('drops a mode picked that this client may no longer pick', async () => {
    stubFlags({})
    const view = show({ modes: 'all' })
    await act(async () => {})
    fireEvent.click(modeChip())
    fireEvent.click(
      screen.getByRole('menuitemradio', { name: /^Bypass permissions/ }),
    )
    view.rerender(
      <StartComposer
        paneId={PANE}
        kinds={KINDS}
        uploads
        onStart={onStart}
        modes="safe"
      />,
    )
    expect(modeChip().getAttribute('aria-label')).toBe('Mode: Ask first')
    view.rerender(
      <StartComposer
        paneId={PANE}
        kinds={KINDS}
        uploads
        onStart={onStart}
        modes="all"
      />,
    )
    // Allowed again: the pick stands
    expect(modeChip().getAttribute('aria-label')).toBe(
      'Mode: Bypass permissions',
    )
    vi.unstubAllGlobals()
  })

  it("goes back to the other agent's default when the agent changes", async () => {
    stubFlags({})
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ agentStartModeClaude: 'plan' }),
    )
    show({ modes: 'all' })
    await act(async () => {})
    fireEvent.click(modeChip())
    fireEvent.click(
      screen.getByRole('menuitemradio', { name: /^Bypass permissions/ }),
    )
    pick('Codex')
    expect(modeChip().getAttribute('aria-label')).toBe('Mode: Default')
    // Back to Claude Code: its default from Settings, not the mode picked
    pick('Claude Code')
    expect(modeChip().getAttribute('aria-label')).toBe('Mode: Plan')
    // The same agent picked again keeps the mode picked
    fireEvent.click(modeChip())
    fireEvent.click(
      screen.getByRole('menuitemradio', { name: /^Accept edits/ }),
    )
    pick('Claude Code')
    expect(modeChip().getAttribute('aria-label')).toBe('Mode: Accept edits')
    pick('Codex')
    fireEvent.click(modeChip())
    fireEvent.click(screen.getByRole('menuitemradio', { name: /^Read only/ }))
    type('go')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(onStart).toHaveBeenCalledWith('codex', expect.anything(), {
      mode: 'read-only',
      extraFlags: 0,
    })
    vi.unstubAllGlobals()
  })
})
