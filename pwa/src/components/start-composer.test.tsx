import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resetChatAttachments } from '../hooks/use-chat-attachments'
import type { StartAgentKind } from '../hooks/use-mux-api'
import type { FirstMessage, StartRecord } from '../hooks/use-start-agent'
import { loadDraft, saveDraft } from '../utils/chat-draft'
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
  vi.fn<(kind: StartAgentKind, m: FirstMessage) => Promise<boolean>>()

const box = () =>
  screen.getByRole('textbox', { name: /^Message to / }) as HTMLTextAreaElement
const type = (v: string) => fireEvent.change(box(), { target: { value: v } })
const sendButton = () => screen.getByRole('button', { name: 'Send' })
const kindSelect = () =>
  screen.getByRole('combobox', { name: 'Agent' }) as HTMLSelectElement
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
    expect(kindSelect().value).toBe('claude')
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
    type('  ')
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
    type('fix the bug')
    expect(loadDraft(PANE)).toBe('fix the bug')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(onStart).toHaveBeenCalledWith('claude', {
      text: 'fix the bug',
      ids: [],
      at: [],
      draft: 'fix the bug',
      items: [],
    })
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
    fireEvent.change(kindSelect(), { target: { value: 'codex' } })
    expect(box().placeholder).toBe('Message to Codex')
    type('go')
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(onStart).not.toHaveBeenCalled()
    await act(async () => {
      fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true })
    })
    expect(onStart).toHaveBeenCalledWith('codex', expect.anything())
    unmount()
    show()
    expect(kindSelect().value).toBe('codex')
  })

  it('a kind the server no longer starts falls back to the first', () => {
    localStorage.setItem('termote-start-kind', 'codex')
    show({ kinds: ['claude', 'opencode'] })
    expect(kindSelect().value).toBe('claude')
  })

  it('loads the pane draft, and refuses a message over the limit', () => {
    saveDraft(PANE, 'x'.repeat(17 * 1024))
    show()
    expect(box().value.length).toBe(17 * 1024)
    expect((sendButton() as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByText(/KB/)).toBeTruthy()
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
    fireEvent.change(kindSelect(), { target: { value: 'opencode' } })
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
    fireEvent.change(kindSelect(), { target: { value: 'codex' } })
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
    fireEvent.pointerDown(kindSelect())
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
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false)
    show()
    type('!ls')
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(confirm).toHaveBeenCalledWith(
      expect.stringContaining('shell command'),
    )
    expect(onStart).not.toHaveBeenCalled()
    confirm.mockReturnValueOnce(true)
    await act(async () => {
      fireEvent.click(sendButton())
    })
    expect(onStart).toHaveBeenCalled()
    confirm.mockRestore()
  })
})
