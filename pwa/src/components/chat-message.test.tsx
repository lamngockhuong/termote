import {
  act,
  fireEvent,
  render as renderPlain,
  screen,
  waitFor,
} from '@testing-library/react'
import type { ReactElement } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { writeSettingsPatch } from '../hooks/use-settings'
import { tFor } from '../i18n/i18n-context'
import { resetThumbnails } from '../utils/image-load-queue'
import type { MermaidResult } from '../utils/mermaid-render'
import { ChatFileLinkContext } from './chat-file-link'
import { ChatImageContext } from './chat-image-viewer'
import {
  ChatBubbles,
  ChatCommandsContext,
  ChatMarkdownContext,
  ChatMessage,
  chatSide,
  imageNumbers,
  userRuns,
} from './chat-message'
import { MERMAID_REASONS } from './mermaid-block'

const mockRender = vi.fn()
vi.mock('../utils/mermaid-render', () => ({
  renderMermaid: (...a: unknown[]) => mockRender(...a),
  peekMermaid: () => undefined,
}))
const mockHighlight = vi.fn((..._a: unknown[]) => Promise.resolve(null))
vi.mock('../utils/highlight', async (orig) => ({
  ...(await orig<typeof import('../utils/highlight')>()),
  highlightLang: (...a: unknown[]) => mockHighlight(...a),
}))

const mockDownload = vi.fn()
vi.mock('../utils/mermaid-export', async (orig) => ({
  ...(await orig<typeof import('../utils/mermaid-export')>()),
  downloadSvg: (...a: unknown[]) => mockDownload(...a),
}))

// Code blocks highlight in the current theme
const render = (ui: ReactElement) => renderPlain(ui, { wrapper: ThemeProvider })

const assistant = (text: string): TranscriptEntry => ({
  id: 'a',
  role: 'assistant',
  parts: [{ kind: 'text', text }],
})

// The Clipboard API is there only in a secure context (HTTPS, localhost)
beforeEach(() => {
  vi.stubGlobal('isSecureContext', true)
})
afterEach(() => {
  vi.unstubAllGlobals()
})

describe('ChatMessage', () => {
  it("links a user message's URLs and shows its known commands as chips", () => {
    const text =
      'look at http://127.0.0.1:7317/?ws=w&pane=p%3A4\n/ak-brainstorm and /tmp'
    const { container } = render(
      <ChatCommandsContext.Provider
        value={[
          {
            name: 'ak-brainstorm',
            description: 'Compare approaches',
            source: 'user',
            kind: 'skill',
            trigger: '/',
          },
        ]}
      >
        <ChatMessage
          entry={{
            id: 'u',
            role: 'user',
            // A text part without text shows as an empty line
            parts: [{ kind: 'text', text }, { kind: 'text' }],
          }}
        />
      </ChatCommandsContext.Provider>,
    )
    const link = screen.getByRole('link', {
      name: 'http://127.0.0.1:7317/?ws=w&pane=p%3A4',
    })
    expect(link).toHaveAttribute(
      'href',
      'http://127.0.0.1:7317/?ws=w&pane=p%3A4',
    )
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    expect(link).toHaveAttribute('title', '127.0.0.1:7317')
    const chip = container.querySelector('[data-command]')
    expect(chip).toHaveTextContent('/ak-brainstorm')
    expect(chip).toHaveAttribute('title', 'Compare approaches')
    expect(container.querySelectorAll('[data-command]')).toHaveLength(1)
    // Written as typed: no markdown, line breaks kept
    expect(container.querySelector('p')?.textContent).toBe(text)
  })

  it('shows no chip outside the Chat view, and a built-in by its description', () => {
    const { container, rerender } = render(
      <ChatMessage
        entry={{
          id: 'u',
          role: 'user',
          parts: [{ kind: 'text', text: '/model **opus**' }],
        }}
      />,
    )
    expect(container.querySelector('[data-command]')).toBeNull()
    expect(screen.getByText('/model **opus**')).toBeInTheDocument()
    rerender(
      <ChatCommandsContext.Provider
        value={[
          {
            name: 'model',
            source: 'builtin',
            descriptionKey: 'chat.slash.claude.model',
          },
        ]}
      >
        <ChatMessage
          entry={{
            id: 'u',
            role: 'user',
            parts: [{ kind: 'text', text: '/model **opus**' }],
          }}
        />
      </ChatCommandsContext.Provider>,
    )
    const chip = container.querySelector('[data-command]')
    expect(chip).toHaveTextContent('/model')
    expect(chip?.getAttribute('title')).toBe(
      tFor('en')('chat.slash.claude.model'),
    )
  })

  it('renders assistant markdown, tables included', () => {
    render(
      <ChatMessage
        entry={assistant(
          '**bold** and `code`\n\n| a | b |\n|---|---|\n| 1 | 2 |',
        )}
      />,
    )
    expect(screen.getByText('bold').tagName).toBe('STRONG')
    expect(screen.getByText('code').tagName).toBe('CODE')
    expect(screen.getByRole('table')).toBeInTheDocument()
  })

  it('copies a table as CSV or Markdown from the buttons under it', async () => {
    vi.stubGlobal('isSecureContext', false)
    let copied = ''
    const execCommand = vi.fn(() => {
      copied = (document.activeElement as HTMLTextAreaElement).value
      return true
    })
    Object.assign(document, { execCommand })
    render(
      <ChatMessage
        entry={assistant(
          '| Part | MB |\n|---|---|\n| **GPU** | 95.4 |\n| Server, `termote.exe` | 6.4 |',
        )}
      />,
    )
    const button = screen.getByRole('button', { name: 'Copy table as CSV' })
    expect(button).toHaveTextContent('CSV')
    // A mouse shows the buttons on a hover or focus on the table
    expect(button.parentElement).toHaveClass(
      'opacity-0',
      'group-hover/table:opacity-100',
      'group-focus-within/table:opacity-100',
      'pointer-coarse:opacity-100',
    )
    expect(screen.getByRole('table').parentElement).toHaveClass('group/table')
    fireEvent.click(button)
    expect(execCommand).toHaveBeenCalledWith('copy')
    expect(copied).toBe('Part,MB\nGPU,95.4\n"Server, termote.exe",6.4')
    expect(
      await screen.findByRole('button', { name: 'Copied' }),
    ).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: 'Copy table as Markdown' }),
    )
    expect(copied).toBe(
      '| Part | MB |\n| --- | --- |\n| GPU | 95.4 |\n| Server, termote.exe | 6.4 |',
    )
    Reflect.deleteProperty(document, 'execCommand')
    vi.unstubAllGlobals()
  })

  it('sets a quote off with a bar at its left', () => {
    const { container } = render(
      <ChatMessage
        entry={assistant('Draft:\n\n> line one\n> line two\n\nAfter')}
      />,
    )
    const quote = container.querySelector('blockquote')
    expect(quote).toHaveTextContent('line one line two')
    const box = quote?.closest('div')
    expect(box?.className).toContain('[&_blockquote]:border-l-4')
    expect(box?.className).toContain('[&_blockquote]:pl-3')
  })

  it("marks an agent's Markdown for the chosen Markdown style", () => {
    const { container } = render(
      <ChatMessage entry={assistant('# Title\n\nSome `code`')} />,
    )
    expect(container.querySelector('h1')?.closest('.md-styled')).not.toBeNull()
  })

  it('keeps the line breaks an agent wrote, as the terminal does', () => {
    const { container } = render(
      <ChatMessage
        entry={assistant(
          '> Fixed\n> • one **bold**\n> • two\n\n- item\n  more\n\n```\na\nb\n```',
        )}
      />,
    )
    const quote = container.querySelector('blockquote p')
    expect(quote?.innerHTML).toBe(
      'Fixed<br>\n• one <strong>bold</strong><br>\n• two',
    )
    expect(container.querySelector('li')?.innerHTML).toBe('item<br>\nmore')
    expect(container.querySelector('pre br')).toBeNull()
    expect(container.querySelector('pre')).toHaveTextContent('a b')
  })

  it('shows raw HTML as text, never as elements', () => {
    const { container } = render(
      <ChatMessage
        entry={assistant(
          '<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n<p align="center"><b>x</b> <kbd>K</kbd></p>',
        )}
      />,
    )
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('b, kbd, [align]')).toBeNull()
    expect(container).toHaveTextContent('<script>alert(1)</script>')
    expect(container).toHaveTextContent(
      '<p align="center"><b>x</b> <kbd>K</kbd></p>',
    )
  })

  it('sanitizes markdown with malicious attributes and event handlers', () => {
    const { container } = render(
      <ChatMessage
        entry={assistant(
          '[link](javascript:alert(1))\n\n<a href="javascript:alert(2)" onclick="alert(3)">click</a>',
        )}
      />,
    )
    // javascript: links are removed entirely
    expect(screen.queryByRole('link', { name: 'link' })).toBeNull()
    // Raw HTML is shown as text
    expect(container).toHaveTextContent('<a href="javascript:alert(2)"')
    expect(container.querySelector('a[onclick]')).toBeNull()
  })

  it('sanitizes data: URLs and other non-http schemes', () => {
    const { container } = render(
      <ChatMessage
        entry={assistant(
          '![](data:text/html,<script>alert(1)</script>)\n\n[link](data:text/html,<h1>xss</h1>)',
        )}
      />,
    )
    // data: image links should become unavailable
    expect(container).toHaveTextContent('[image: unavailable]')
    // data: text links should not be clickable
    expect(screen.queryByRole('link', { name: 'link' })).toBeNull()
  })

  it('an image becomes a link that loads nothing', () => {
    const { container } = render(
      <ChatMessage
        entry={assistant(
          '![leak](https://evil.example/p?d=secret) ![x](javascript:alert(1)) ![](ftp://h/x)',
        )}
      />,
    )
    expect(container.querySelector('img')).toBeNull()
    const link = screen.getByRole('link', { name: 'image: evil.example' })
    expect(link).toHaveAttribute('href', 'https://evil.example/p?d=secret')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    expect(container).toHaveTextContent('[image: x]')
    expect(container).toHaveTextContent('[image: unavailable]')
  })

  it('opens only http(s) links, in a new tab', () => {
    render(
      <ChatMessage
        entry={assistant(
          '[ok](https://a.example) [bad](javascript:alert(1)) [mail](mailto:a@b.c)',
        )}
      />,
    )
    const ok = screen.getByRole('link', { name: 'ok' })
    expect(ok).toHaveAttribute('target', '_blank')
    expect(ok).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.queryByRole('link', { name: 'bad' })).toBeNull()
    expect(screen.queryByRole('link', { name: 'mail' })).toBeNull()
    expect(screen.getByText('bad')).toBeInTheDocument()
  })

  it("numbers the image chips by the text's [Image #N] tokens", () => {
    render(
      <ChatMessage
        entry={{
          id: 'u',
          role: 'user',
          parts: [
            { kind: 'text', text: '[Image #3] [Image #4]\n\ncompare them' },
            { kind: 'image' },
            { kind: 'image' },
          ],
        }}
      />,
    )
    expect(screen.getByText('[image #3]')).toBeInTheDocument()
    expect(screen.getByText('[image #4]')).toBeInTheDocument()
    expect(screen.queryByText('[image]')).toBeNull()
  })

  it("numbers images by their order when the text names none, and in the agent's turn", () => {
    render(
      <ChatMessage
        entry={{
          id: 'a',
          role: 'assistant',
          parts: [
            { kind: 'image' },
            { kind: 'text', text: 'and' },
            { kind: 'image' },
          ],
        }}
      />,
    )
    expect(screen.getByText('[image #1]')).toBeInTheDocument()
    expect(screen.getByText('[image #2]')).toBeInTheDocument()
  })

  it('imageNumbers: tokens when one per image, else order for several, else none', () => {
    const text = (t: string) => ({ kind: 'text' as const, text: t })
    const img = { kind: 'image' as const }
    expect(imageNumbers([text('[Image #2] [Image #5]'), img, img])).toEqual([
      undefined,
      2,
      5,
    ])
    // A token count that does not match the images falls back to the order
    expect(imageNumbers([text('[Image #7]'), img, img])).toEqual([
      undefined,
      1,
      2,
    ])
    expect(imageNumbers([text('look'), img])).toEqual([undefined, undefined])
    expect(imageNumbers([text('[Image #1] look'), img])).toEqual([undefined, 1])
    expect(imageNumbers([{ kind: 'text' }, img])).toEqual([
      undefined,
      undefined,
    ])
  })

  it('userRuns: an image where its token is, the token not shown', () => {
    const text = (t: string) => ({ kind: 'text' as const, text: t })
    const img = { kind: 'image' as const }
    const parts = [text('[Image #2]\nlook'), img]
    expect(userRuns(parts, imageNumbers(parts))).toEqual([
      { kind: 'images', parts: [1] },
      { kind: 'text', text: 'look' },
    ])
    const two = [text('a [Image #3] b [Image #4]'), img, img]
    expect(userRuns(two, imageNumbers(two))).toEqual([
      { kind: 'text', text: 'a' },
      { kind: 'images', parts: [1] },
      { kind: 'text', text: 'b' },
      { kind: 'images', parts: [2] },
    ])
    // Numbered by order, not by tokens: as they come, the text kept
    const odd = [text('[Image #1] x'), img, img]
    expect(userRuns(odd, imageNumbers(odd))).toEqual([
      { kind: 'text', text: '[Image #1] x' },
      { kind: 'images', parts: [1, 2] },
    ])
    const none = [img, text('hi')]
    expect(userRuns(none, imageNumbers(none))).toEqual([
      { kind: 'images', parts: [0] },
      { kind: 'text', text: 'hi' },
    ])
  })

  it('a user message shows its image where its token was, without the token', () => {
    render(
      <ChatMessage
        entry={{
          id: 'u1',
          role: 'user',
          parts: [
            { kind: 'text', text: '[Image #2]\nlook here' },
            { kind: 'image' },
          ],
        }}
      />,
    )
    expect(screen.queryByText(/\[Image #2\]/)).not.toBeInTheDocument()
    const chip = screen.getByText('[image #2]')
    const said = screen.getByText('look here')
    expect(
      chip.compareDocumentPosition(said) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
  })

  it('the files a user message ends with show as chips that open them', () => {
    const open = vi.fn(async () => {})
    const text =
      'read these /mnt/c/a/q.json "/mnt/c/Downloads/DXPL 資格 (1).xlsx"'
    render(
      <ChatFileLinkContext.Provider value={open}>
        <ChatMessage
          entry={{ id: 'u', role: 'user', parts: [{ kind: 'text', text }] }}
        />
      </ChatFileLinkContext.Provider>,
    )
    expect(screen.getByText('read these')).toBeInTheDocument()
    const list = screen.getByRole('list', { name: 'Files of this message' })
    expect(list).toHaveTextContent('q.jsonJSON')
    expect(list).toHaveTextContent('DXPL 資格 (1).xlsxXLSX')
    expect(screen.queryByText(/\/mnt\/c\/a/)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /^q\.json/ }))
    expect(open).toHaveBeenCalledWith('/mnt/c/a/q.json')
  })

  it('without an opener the chips only show their paths', () => {
    render(
      <ChatMessage
        entry={{
          id: 'u',
          role: 'user',
          parts: [{ kind: 'text', text: 'see /mnt/c/a/q.json' }],
        }}
      />,
    )
    const list = screen.getByRole('list', { name: 'Files of this message' })
    expect(list).toHaveTextContent('q.jsonJSON')
    expect(screen.queryByRole('button', { name: /^q\.json/ })).toBeNull()
    expect(screen.getByTitle('/mnt/c/a/q.json')).toBeInTheDocument()
  })

  it('a long user message is folded, with a button that opens and closes it', () => {
    const text = Array.from({ length: 20 }, (_, i) => `line ${i + 1}`).join(
      '\n',
    )
    const { container } = render(
      <ChatMessage
        entry={{ id: 'u', role: 'user', parts: [{ kind: 'text', text }] }}
      />,
    )
    const fold = container.querySelector('[data-quote-clip]')
    expect(fold).toHaveAttribute('data-user-fold')
    expect(fold).toHaveAttribute('data-quote-clip', '12')
    expect(fold).toHaveClass('max-h-[18em]', 'overflow-hidden')
    // The whole text is there, only cut by the box
    expect(container).toHaveTextContent('line 20')
    const more = screen.getByRole('button', { name: 'Show more' })
    expect(more).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(more)
    expect(container.querySelector('[data-user-fold]')).toBeNull()
    expect(container.querySelector('[data-quote-clip]')).toBeNull()
    const less = screen.getByRole('button', { name: 'Show less' })
    expect(less).toHaveAttribute('aria-expanded', 'true')
    fireEvent.click(less)
    expect(container.querySelector('[data-user-fold]')).not.toBeNull()
  })

  it('a user message whose wrapped lines overflow the cut is folded too', () => {
    const heights = [
      vi
        .spyOn(HTMLElement.prototype, 'scrollHeight', 'get')
        .mockReturnValue(600),
      vi
        .spyOn(HTMLElement.prototype, 'clientHeight', 'get')
        .mockReturnValue(300),
    ]
    try {
      const { container } = render(
        <ChatMessage
          entry={{
            id: 'u',
            role: 'user',
            parts: [{ kind: 'text', text: 'one very long line '.repeat(200) }],
          }}
        />,
      )
      expect(container.querySelector('[data-user-fold]')).not.toBeNull()
      expect(
        screen.getByRole('button', { name: 'Show more' }),
      ).toBeInTheDocument()
    } finally {
      for (const h of heights) h.mockRestore()
    }
  })

  it('a short user message has no fold and no button', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 'u',
          role: 'user',
          parts: [{ kind: 'text', text: 'short\nmessage' }],
        }}
      />,
    )
    expect(container.querySelector('[data-user-fold]')).toBeNull()
    expect(container.querySelector('[data-quote-clip]')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Show more' })).toBeNull()
  })

  it('user text is plain, in a framed box, with an image chip and its time', () => {
    const { container } = render(
      <ChatMessage
        showTime
        entry={{
          id: 'u',
          role: 'user',
          ts: '2026-10-08T09:39:00Z',
          parts: [
            { kind: 'text', text: '**not bold**\nline 2' },
            { kind: 'image' },
          ],
        }}
      />,
    )
    expect(container.querySelector('strong')).toBeNull()
    expect(container).toHaveTextContent('**not bold**')
    expect(container.firstElementChild).toHaveAttribute('data-role', 'user')
    expect(container.querySelector('time')).toHaveAttribute(
      'datetime',
      '2026-10-08T09:39:00Z',
    )
    expect(screen.getByText('[image]')).toBeInTheDocument()
    // On the right, as wide as its text up to 85%
    expect(container.firstElementChild).toHaveClass('items-end')
    expect(screen.getByText('[image]').closest('.rounded-control')).toHaveClass(
      'w-fit',
      'max-w-[85%]',
    )
  })

  it('shows the images of a message small, those next to each other side by side', async () => {
    // The reads fail: each thumbnail turns into its chip, which still opens
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('', { status: 404 })),
    )
    const open = vi.fn()
    const parts = [
      { kind: 'text' as const, text: '[Image #1] [Image #2] look' },
      { kind: 'image' as const, image: 'a.sig' },
      { kind: 'image' as const, image: 'b.sig' },
      { kind: 'text' as const, text: 'and' },
      { kind: 'image' as const },
    ]
    try {
      render(
        <ChatImageContext.Provider
          value={{ open, url: (src) => `/img?src=${src}` }}
        >
          <ChatMessage entry={{ id: 'u', role: 'user', parts }} />
        </ChatImageContext.Provider>,
      )
      const thumbs = screen.getAllByTestId('chat-image-thumb')
      expect(thumbs).toHaveLength(2)
      expect(thumbs[0].parentElement).toBe(thumbs[1].parentElement)
      expect(thumbs[0].parentElement).toHaveClass('flex', 'flex-wrap')
      // The one without a reference stays a plain chip, in a run of its own
      // (three images for two tokens: numbered by order)
      expect(screen.getByText('[image #3]').closest('button')).toBeNull()
      fireEvent.click(screen.getByRole('button', { name: 'Image #2' }))
      expect(open).toHaveBeenCalledWith(['a.sig', 'b.sig'], 1)
      const chip = await screen.findByRole('button', { name: '[image #1]' })
      expect(chip).toHaveAttribute('title', 'Show the image')
      fireEvent.click(chip)
      expect(open).toHaveBeenLastCalledWith(['a.sig', 'b.sig'], 0)
    } finally {
      resetThumbnails()
      vi.unstubAllGlobals()
    }
  })

  it('names an unnumbered image plainly on its thumbnail', () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise(() => {})),
    )
    try {
      render(
        <ChatImageContext.Provider value={{ open: vi.fn(), url: (s) => s }}>
          <ChatMessage
            entry={{
              id: 'a',
              role: 'assistant',
              parts: [{ kind: 'image', image: 'x.sig' }],
            }}
          />
        </ChatImageContext.Provider>,
      )
      expect(screen.getByRole('button', { name: 'Image' })).toBeInTheDocument()
    } finally {
      resetThumbnails()
      vi.unstubAllGlobals()
    }
  })

  it('shows the time on a touch screen only with showTime, none with a bad timestamp', () => {
    const { container, rerender } = render(
      <ChatMessage
        entry={{
          id: 'u',
          role: 'user',
          ts: '2026-10-08T09:39:00Z',
          parts: [{ kind: 'text', text: 'hi' }],
        }}
      />,
    )
    expect(container.querySelector('time')).toHaveClass('pointer-coarse:hidden')
    rerender(
      <ChatMessage
        showTime
        entry={{
          id: 'u',
          role: 'user',
          ts: '2026-10-08T09:39:00Z',
          parts: [{ kind: 'text', text: 'hi' }],
        }}
      />,
    )
    expect(container.querySelector('time')).not.toHaveClass(
      'pointer-coarse:hidden',
    )
    rerender(
      <ChatMessage
        showTime
        entry={{
          id: 'u',
          role: 'user',
          ts: 'nope',
          parts: [{ kind: 'text', text: 'hi' }],
        }}
      />,
    )
    expect(container.querySelector('time')).toBeNull()
  })

  it('a Bash call shows its description and command, its result folded', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Bash',
              toolId: '1',
              input: 'npm test',
              result: 'ok',
              clipped: true,
              detail: {
                description: 'Run the tests',
                command: 'npm test\nnpm run lint',
              },
            },
            { kind: 'tool', tool: 'Read', toolId: '2', input: 'a.ts' },
          ],
        }}
      />,
    )
    expect(screen.getByText('Bash')).toBeInTheDocument()
    expect(screen.getByText('Run the tests')).toBeInTheDocument()
    expect(screen.getByText('$')).toBeInTheDocument()
    expect(screen.getByText(/npm run lint/).tagName).toBe('PRE')
    // The result waits behind its row
    expect(screen.queryByText('ok')).toBeNull()
    const fold = screen.getByRole('button', { name: /Output · 1 line$/ })
    expect(fold).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(fold)
    expect(screen.getByText('ok').tagName).toBe('PRE')
    fireEvent.click(screen.getByRole('button', { name: /Hide output/ }))
    expect(screen.queryByText('ok')).toBeNull()
    expect(screen.getByText('(shortened)')).toBeInTheDocument()
    // The call without a result has a hollow dot, the finished one a green
    const dots = container.querySelectorAll('span.rounded-full')
    expect(dots[0]).toHaveClass('bg-success')
    expect(dots[1]).toHaveClass('bg-transparent')
    expect(screen.getByText('a.ts')).toBeInTheDocument()
  })

  it('an Artifact call links the page it published, its file from the scratchpad on', () => {
    const path =
      '/tmp/claude-1000/-home-u-p/806c/scratchpad/design/project/C-board.html'
    render(
      <ChatMessage
        entry={{
          id: 'a',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Artifact',
              toolId: '1',
              input: path,
              result: 'Updated the Artifact at https://claude.ai/artifact/Hr7',
              artifact: {
                url: 'https://claude.ai/artifact/Hr7',
                action: 'updated',
                version: 7,
              },
            },
            {
              kind: 'tool',
              tool: 'Artifact',
              toolId: '2',
              input: 'publish',
              result: 'Created a new Artifact',
              artifact: {
                url: 'https://claude.ai/artifact/N1',
                action: 'created',
              },
            },
            // Not a link to draw: another host, or another tool's record
            {
              kind: 'tool',
              tool: 'Artifact',
              toolId: '3',
              input: 'x',
              artifact: {
                url: 'https://evil.example/artifact/E',
                action: 'updated',
              },
            },
            {
              kind: 'tool',
              tool: 'WebFetch',
              toolId: '4',
              input: 'y',
              artifact: {
                url: 'https://claude.ai/artifact/W',
                action: 'updated',
              },
            },
          ],
        }}
      />,
    )
    const file = screen.getByText('design/project/C-board.html')
    expect(file).toHaveAttribute('title', path)
    expect(screen.getByText('Updated · Version 7')).toBeInTheDocument()
    const link = screen.getByRole('link', { name: 'claude.ai/artifact/Hr7' })
    expect(link).toHaveAttribute('href', 'https://claude.ai/artifact/Hr7')
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.getByText('Created')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'claude.ai/artifact/N1' }),
    ).toBeInTheDocument()
    expect(screen.getAllByRole('link')).toHaveLength(2)
    // The whole result still waits behind its row
    expect(screen.queryByText(/Updated the Artifact/)).toBeNull()
  })

  it('an opened long result shows its last lines, then all of them', () => {
    const result = Array.from({ length: 14 }, (_, i) => `line ${i}`).join('\n')
    render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            { kind: 'tool', tool: 'Grep', toolId: '1', input: 'x', result },
          ],
        }}
      />,
    )
    fireEvent.click(screen.getByText('Output · 14 lines'))
    // Long lines wrap instead of scrolling the list sideways
    const pre = screen.getByText(/line 13/)
    expect(pre).toHaveClass('whitespace-pre-wrap')
    expect(pre.textContent).not.toMatch(/line 3\n/)
    expect(pre.textContent?.startsWith('line 4')).toBe(true)
    fireEvent.click(screen.getByText('Show all 14 lines'))
    expect(pre.textContent?.startsWith('line 0')).toBe(true)
    fireEvent.click(screen.getByText('Show last 10 lines'))
    expect(pre.textContent?.startsWith('line 4')).toBe(true)
  })

  it('a failed result is open at once', () => {
    render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Bash',
              toolId: '1',
              result: 'exit 1',
              isError: true,
              detail: { command: 'false' },
            },
          ],
        }}
      />,
    )
    expect(screen.getByText('exit 1')).toHaveClass('text-danger')
    expect(screen.getByRole('button', { name: /Hide output/ })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
  })

  it('a command longer than three lines is cut until opened', () => {
    render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Bash',
              toolId: '1',
              detail: { command: 'a\nb\nc\nd' },
            },
          ],
        }}
      />,
    )
    const box = screen.getByText(/a b c d/).parentElement as HTMLElement
    expect(box).toHaveClass('max-h-[calc(4.8em+0.75rem)]')
    // Folded, a quote takes only the 3 lines it shows
    expect(box).toHaveAttribute('data-quote-clip', '3')
    fireEvent.click(screen.getByText('Show all 4 lines'))
    expect(box).not.toHaveClass('max-h-[calc(4.8em+0.75rem)]')
    expect(box).not.toHaveAttribute('data-quote-clip')
  })

  it('a command that wraps over its cut once the list narrows gets Show all', () => {
    let fire: (() => void) | undefined
    const disconnect = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          fire = cb
        }
        observe = vi.fn()
        disconnect = disconnect
      },
    )
    const { unmount } = render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Bash',
              toolId: '1',
              detail: { command: 'x'.repeat(200) },
            },
          ],
        }}
      />,
    )
    expect(screen.queryByText('Show all')).toBeNull()
    const spy = vi
      .spyOn(HTMLElement.prototype, 'scrollHeight', 'get')
      .mockReturnValue(500)
    act(() => fire?.())
    spy.mockRestore()
    expect(screen.getByText('Show all')).toBeInTheDocument()
    unmount()
    expect(disconnect).toHaveBeenCalled()
    vi.unstubAllGlobals()
  })

  it('a short command that wraps taller than its cap gets Show all', () => {
    const spy = vi
      .spyOn(HTMLElement.prototype, 'scrollHeight', 'get')
      .mockReturnValue(500)
    render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'mcp__plugin_playwright_playwright__browser_navigate',
              toolId: '1',
              detail: { command: 'x'.repeat(2000) },
            },
          ],
        }}
      />,
    )
    spy.mockRestore()
    expect(
      screen.getByText('mcp__plugin_playwright_playwright__browser_navigate'),
    ).toHaveClass('truncate')
    fireEvent.click(screen.getByText('Show all'))
    expect(screen.getByText('Show less')).toBeInTheDocument()
  })

  it('an Edit shows its file, what it did and the changed lines', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Edit',
              toolId: '1',
              input: '/repo/CLAUDE.md',
              result: 'The file has been updated',
              detail: { edits: [{ old: 'a\nb\n', new: 'a\nB\nc\n' }] },
            },
          ],
        }}
      />,
    )
    expect(screen.getByText('CLAUDE.md')).toHaveAttribute(
      'title',
      '/repo/CLAUDE.md',
    )
    expect(screen.getByText('Added 1 line')).toBeInTheDocument()
    const kinds = [...container.querySelectorAll('[data-diff]')].map((r) =>
      r.getAttribute('data-diff'),
    )
    expect(kinds).toEqual(['ctx', 'del', 'add', 'add'])
    // The result only repeats the file
    expect(screen.queryByText('The file has been updated')).toBeNull()
  })

  it('a MultiEdit parts its replacements; a Write adds every line', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'MultiEdit',
              toolId: '1',
              input: 'a.ts',
              detail: {
                edits: [
                  { old: 'x', new: 'y' },
                  { old: 'p', new: 'q' },
                ],
              },
            },
            {
              kind: 'tool',
              tool: 'Write',
              toolId: '2',
              input: 'b.md',
              detail: { edits: [{ new: '# t\nbody\n' }], clipped: true },
            },
          ],
        }}
      />,
    )
    expect(screen.getByText('Modified')).toBeInTheDocument()
    expect(screen.getByText('Added 2 lines')).toBeInTheDocument()
    expect(container.querySelectorAll('.border-dashed')).toHaveLength(1)
    expect(screen.getByText('(shortened)')).toBeInTheDocument()
  })

  it('a long diff opens with Show all', () => {
    const lines = Array.from({ length: 14 }, (_, i) => `l${i}`).join('\n')
    render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Write',
              toolId: '1',
              input: 'c.txt',
              detail: { edits: [{ new: lines }] },
            },
          ],
        }}
      />,
    )
    expect(screen.getByText('Added 14 lines')).toBeInTheDocument()
    fireEvent.click(screen.getByText('Show all 14 lines'))
    expect(screen.getByText('Show less')).toBeInTheDocument()
  })

  it('an edit of a sensitive file says so; a failed edit shows its error', () => {
    render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Edit',
              toolId: '1',
              input: '/r/.env',
              detail: { hidden: true },
            },
            {
              kind: 'tool',
              tool: 'Edit',
              toolId: '2',
              input: '/r/x.ts',
              result: 'String not found',
              isError: true,
            },
          ],
        }}
      />,
    )
    expect(
      screen.getByText('The edit of a sensitive file is not shown.'),
    ).toBeInTheDocument()
    expect(screen.getByText('String not found')).toHaveClass('text-danger')
  })

  it('a Codex file change shows its unified diff', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'assistant',
          parts: [
            {
              kind: 'tool',
              tool: 'Edit',
              toolId: '1',
              input: '/p/a.go',
              result:
                'diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n keep\n-old\n+new\n\\ No newline at end of file\n',
            },
            {
              kind: 'tool',
              tool: 'Edit',
              toolId: '2',
              input: '/p/b.go',
              result: '@@ -1 +1 @@\n',
            },
          ],
        }}
      />,
    )
    const kinds = [...container.querySelectorAll('[data-diff]')].map((r) =>
      r.getAttribute('data-diff'),
    )
    expect(kinds).toEqual(['ctx', 'del', 'add'])
    expect(screen.getByText('Modified')).toBeInTheDocument()
  })

  it('an error result is marked; an orphan says where its call is', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 't',
          role: 'user',
          parts: [
            {
              kind: 'tool',
              toolId: '9',
              result: 'boom',
              isError: true,
              orphan: true,
            },
          ],
        }}
      />,
    )
    // Only tool results: the agent's side, not a user box
    expect(container.firstElementChild).toHaveAttribute('data-role', 'user')
    expect(container.querySelector('.border.bg-surface.px-3')).toBeNull()
    expect(screen.getByText('Result')).toHaveClass('text-danger')
    expect(screen.getByText('boom')).toHaveClass('text-danger')
    expect(container.querySelector('span.rounded-full')).toHaveClass(
      'bg-danger',
    )
    expect(
      screen.getByText('The call is in an earlier part of the conversation.'),
    ).toBeInTheDocument()
  })

  it('a user row mixing text and a tool result keeps both in the box', () => {
    render(
      <ChatMessage
        entry={{
          id: 'u',
          role: 'user',
          parts: [
            { kind: 'text', text: 'here' },
            { kind: 'tool', toolId: '1', result: 'r', orphan: true },
          ],
        }}
      />,
    )
    expect(screen.getByText('here')).toBeInTheDocument()
    expect(screen.getByText('Result')).toBeInTheDocument()
  })

  it('a message has a copy button and its time; a step that goes on draws the line', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })
    const entry: TranscriptEntry = {
      id: 'a',
      role: 'assistant',
      ts: '2026-10-08T09:39:00Z',
      parts: [
        { kind: 'text', text: 'one' },
        { kind: 'tool', tool: 'Read', toolId: '1', input: 'x', result: 'y' },
        { kind: 'text', text: 'two' },
      ],
    }
    const { container, rerender } = render(<ChatMessage entry={entry} />)
    expect(container.querySelectorAll('span.w-px')).toHaveLength(2)
    // With a mouse it waits for a hover or focus on the message; a touch
    // screen always shows it
    const row = screen.getByRole('button', { name: 'Copy answer' })
      .parentElement as HTMLElement
    expect(row).toHaveClass(
      'opacity-0',
      'group-hover/msg:opacity-100',
      'group-focus-within/msg:opacity-100',
      'pointer-coarse:opacity-100',
    )
    expect(row.parentElement).toHaveClass('group/msg')
    // Its time beside the button: shown on hover, but on a touch screen only
    // where a run starts
    const time = row.querySelector('time')
    expect(time).toHaveClass('pointer-coarse:hidden')
    // Centred with the button, not dropped to the row's bottom
    expect(time).not.toHaveClass('self-end')
    expect(container.querySelectorAll('time')).toHaveLength(1)
    fireEvent.click(screen.getByRole('button', { name: 'Copy answer' }))
    expect(writeText).toHaveBeenCalledWith('one\n\ntwo')
    expect(
      await screen.findByRole('button', { name: 'Copied' }),
    ).toBeInTheDocument()
    // Back to its label after a moment
    expect(
      await screen.findByRole(
        'button',
        { name: 'Copy answer' },
        { timeout: 3000 },
      ),
    ).toBeInTheDocument()
    // A message the agent's next entry follows has one too, the line going
    // on: at its top right, taking no room, and letting clicks through while
    // unseen; a touch screen has the time over the message instead
    rerender(<ChatMessage entry={entry} joinsNext showTime />)
    expect(container.querySelectorAll('span.w-px')).toHaveLength(3)
    const over = screen.getByRole('button', { name: 'Copy answer' })
      .parentElement as HTMLElement
    expect(over).toHaveClass(
      'absolute',
      'top-0',
      'right-0',
      'bg-bg/90',
      'z-10',
      'opacity-0',
      'pointer-events-none',
      'group-hover/msg:pointer-events-auto',
      'pointer-coarse:hidden',
    )
    expect(over.parentElement).toHaveClass('group/msg', 'relative')
    const times = container.querySelectorAll('time')
    expect(times).toHaveLength(2)
    expect(times[0]).toHaveClass('hidden', 'pointer-coarse:inline')
    expect(over).toContainElement(times[1] as HTMLElement)
    writeText.mockClear()
    fireEvent.click(screen.getByRole('button', { name: 'Copy answer' }))
    expect(writeText).toHaveBeenCalledWith('one\n\ntwo')
    // Without showTime a touch screen shows no time for it
    rerender(<ChatMessage entry={entry} joinsNext />)
    expect(container.querySelectorAll('time')).toHaveLength(1)
  })

  it("the reader's own message has its time and a copy button beside it", () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })
    const { container } = render(
      <ChatMessage
        entry={{
          id: 'u',
          role: 'user',
          ts: '2026-10-08T09:39:00Z',
          parts: [
            { kind: 'text', text: 'one' },
            { kind: 'text', text: 'two' },
          ],
        }}
      />,
    )
    const copy = screen.getByRole('button', { name: 'Copy message' })
    // Not on a touch screen, and both wait for a hover with a mouse
    expect(copy).toHaveClass('pointer-coarse:hidden')
    expect(copy.parentElement).toHaveClass(
      'opacity-0',
      'pointer-coarse:opacity-100',
    )
    expect(container.querySelector('time')).toHaveClass('pointer-coarse:hidden')
    fireEvent.click(copy)
    expect(writeText).toHaveBeenCalledWith('one\n\ntwo')
  })

  it('copies a code block; a refused clipboard says so', async () => {
    const writeText = vi.fn().mockRejectedValue(new Error('denied'))
    Object.assign(navigator, { clipboard: { writeText } })
    render(<ChatMessage joinsNext entry={assistant('```\nls -la\n```')} />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy code' }))
    expect(writeText).toHaveBeenCalledWith('ls -la')
    expect(
      await screen.findByRole('button', { name: 'Could not copy' }),
    ).toBeInTheDocument()
  })

  it('copies over plain HTTP, where a phone on the LAN has no Clipboard API', async () => {
    vi.stubGlobal('isSecureContext', false)
    const writeText = vi.fn()
    Object.assign(navigator, { clipboard: { writeText } })
    let copied = ''
    const execCommand = vi.fn(() => {
      copied = (document.activeElement as HTMLTextAreaElement).value
      return true
    })
    Object.assign(document, { execCommand })
    render(<ChatMessage entry={assistant('one\n\ntwo')} />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy answer' }))
    expect(writeText).not.toHaveBeenCalled()
    expect(execCommand).toHaveBeenCalledWith('copy')
    expect(copied).toBe('one\n\ntwo')
    expect(
      await screen.findByRole('button', { name: 'Copied' }),
    ).toBeInTheDocument()
    Reflect.deleteProperty(document, 'execCommand')
  })

  it('thinking is behind a disclosure', () => {
    render(
      <ChatMessage
        entry={{
          id: 'th',
          role: 'assistant',
          parts: [{ kind: 'thinking', text: 'hmm', clipped: true }],
        }}
      />,
    )
    expect(screen.getByText('Thinking').closest('details')).not.toHaveAttribute(
      'open',
    )
    expect(screen.getByText('hmm')).toBeInTheDocument()
  })

  it('a compact summary is a divider', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 's',
          role: 'summary',
          parts: [{ kind: 'text', text: 'We fixed the build.' }],
        }}
      />,
    )
    expect(container.firstElementChild).toHaveAttribute('data-role', 'summary')
    expect(screen.getByText('Conversation compacted')).toBeInTheDocument()
    expect(screen.getByText('We fixed the build.')).toBeInTheDocument()
  })

  it('a note is small text; a clipped line says why it is missing', () => {
    render(
      <ChatMessage
        entry={{
          id: 'n',
          role: 'note',
          parts: [
            { kind: 'text', text: 'Set model to opus' },
            { kind: 'text', clipped: true },
          ],
        }}
      />,
    )
    expect(screen.getByText('Set model to opus')).toBeInTheDocument()
    expect(screen.getByText('A line too large to show')).toBeInTheDocument()
  })

  it('an assistant text part without text renders empty', () => {
    const { container } = render(
      <ChatMessage
        entry={{ id: 'e', role: 'assistant', parts: [{ kind: 'text' }] }}
      />,
    )
    expect(container).toHaveTextContent('')
  })

  it('render images without creating network requests', () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch')
    const { container } = render(
      <ChatMessage
        entry={assistant(
          '![photo](https://example.com/image.jpg)\n\nSome text here',
        )}
      />,
    )
    // Verify no fetch or image load was triggered
    expect(fetchSpy).not.toHaveBeenCalled()
    expect(container.querySelector('img')).toBeNull()
    // Verify the text link is there instead
    const link = screen.getByRole('link', { name: 'image: example.com' })
    expect(link).toHaveAttribute('href', 'https://example.com/image.jpg')
    fetchSpy.mockRestore()
  })
})

describe('ChatMessage edge parts', () => {
  it('an image of the agent, a removal, a nameless call, a path ending in a slash', () => {
    const { container } = render(
      <ChatMessage
        entry={{
          id: 'x',
          role: 'assistant',
          parts: [
            { kind: 'image' },
            {
              kind: 'tool',
              tool: 'Edit',
              toolId: '1',
              input: 'dir/',
              detail: { edits: [{ old: 'gone' }] },
            },
            { kind: 'tool', toolId: '2', input: 'q' },
          ],
        }}
      />,
    )
    expect(screen.getByText('[image]')).toBeInTheDocument()
    expect(screen.getByText('dir/')).toBeInTheDocument()
    expect(screen.getByText('Removed 1 line')).toBeInTheDocument()
    expect(container.querySelectorAll('[data-tool]')).toHaveLength(1)
    expect(screen.getByText('q')).toBeInTheDocument()
  })
})

describe('chatSide', () => {
  it('sorts entries by side', () => {
    expect(
      chatSide({ id: '1', role: 'user', parts: [{ kind: 'text', text: 'x' }] }),
    ).toBe('user')
    expect(
      chatSide({
        id: '2',
        role: 'user',
        parts: [{ kind: 'tool', orphan: true }],
      }),
    ).toBe('agent')
    expect(chatSide({ id: '3', role: 'assistant', parts: [] })).toBe('agent')
    expect(chatSide({ id: '4', role: 'note', parts: [] })).toBe('other')
  })
})

describe('ChatMessage code blocks', () => {
  const ok: MermaidResult = {
    ok: true,
    url: 'data:image/svg+xml;charset=utf-8,%3Csvg%3E',
    width: 300,
    height: 120,
    background: '#fff',
  }
  const GRAPH = 'flowchart LR\n  A --> B'

  it('names the language over the code and highlights in it', async () => {
    render(
      <ChatMessage
        entry={assistant('```ts\nconst x = 1\n```\n\n```\nls\n```')}
      />,
    )
    const [ts, plain] = screen.getAllByTestId('fenced-code')
    expect(ts).toHaveTextContent('ts')
    expect(plain).toHaveTextContent('text')
    await waitFor(() =>
      expect(mockHighlight).toHaveBeenCalledWith(
        'const x = 1',
        'typescript',
        expect.any(String),
        expect.any(AbortSignal),
      ),
    )
  })

  it('asks for the variables of a color theme, once for every theme', () => {
    localStorage.setItem('termote-theme', 'dark')
    writeSettingsPatch({ darkTheme: 'dracula' })
    const asked = (theme: string) =>
      mockHighlight.mock.calls.filter(
        ([text, , t]) => text === 'let themed' && t === theme,
      ).length
    render(<ChatMessage entry={assistant('```ts\nlet themed\n```')} />)
    expect(asked('termote')).toBe(1)
    act(() => writeSettingsPatch({ darkTheme: 'nord' }))
    expect(asked('termote')).toBe(1)
    act(() => writeSettingsPatch({ darkTheme: 'auto' }))
    expect(asked('dark')).toBe(1)
    localStorage.removeItem('termote-theme')
  })

  it('draws each Mermaid block of a message as a numbered image', async () => {
    mockRender.mockResolvedValue(ok)
    render(
      <ChatMessage
        entry={assistant(
          `\`\`\`mermaid\n${GRAPH}\n\`\`\`\n\n\`\`\`mermaid\n${GRAPH}\n\`\`\``,
        )}
      />,
    )
    expect(await screen.findByAltText('Mermaid diagram 1')).toHaveAttribute(
      'src',
      ok.url,
    )
    expect(screen.getByAltText('Mermaid diagram 2')).toBeInTheDocument()
    expect(mockRender).toHaveBeenCalledWith(
      GRAPH,
      expect.any(String),
      expect.any(AbortSignal),
    )
  })

  it('shows the source on demand and copies it', async () => {
    mockRender.mockResolvedValue(ok)
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })
    render(<ChatMessage entry={assistant(`\`\`\`mermaid\n${GRAPH}\n\`\`\``)} />)
    await screen.findByAltText('Mermaid diagram 1')
    fireEvent.click(screen.getByRole('button', { name: 'Show source' }))
    expect(screen.queryByAltText('Mermaid diagram 1')).toBeNull()
    expect(screen.getByText(/A --> B/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Copy code' }))
    expect(writeText).toHaveBeenCalledWith(GRAPH)
    expect(
      await screen.findByRole('button', { name: 'Copied' }),
    ).toBeInTheDocument()
  })

  it('a diagram that cannot be drawn stays code, with the reason', async () => {
    mockRender.mockResolvedValue({ ok: false, reason: 'syntax' })
    render(<ChatMessage entry={assistant('```mermaid\nnot a diagram\n```')} />)
    expect(
      await screen.findByText(tFor('en')(MERMAID_REASONS.syntax)),
    ).toBeInTheDocument()
    expect(screen.getByText('not a diagram')).toBeInTheDocument()
  })

  it('a message outside the view waits for the page, reports nowhere', async () => {
    let root: Element | null | undefined
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(
          private cb: (e: { isIntersecting: boolean }[]) => void,
          opts: IntersectionObserverInit,
        ) {
          root = opts.root as Element | null
        }
        observe() {
          this.cb([{ isIntersecting: true }])
        }
        disconnect() {}
      },
    )
    mockRender.mockResolvedValue(ok)
    mockDownload.mockImplementationOnce(
      (_i: unknown, _n: unknown, notify: (m: string) => void) => notify('x'),
    )
    render(<ChatMessage entry={assistant(`\`\`\`mermaid\n${GRAPH}\n\`\`\``)} />)
    await screen.findByAltText('Mermaid diagram 1')
    fireEvent.click(
      screen.getByRole('button', { name: 'Download diagram as SVG' }),
    )
    expect(mockDownload).toHaveBeenCalledWith(
      ok,
      'chat-mermaid-1',
      expect.any(Function),
      expect.any(Function),
    )
    expect(root).toBeNull()
    vi.unstubAllGlobals()
  })

  it('saves a diagram under a chat name and reports through the view', async () => {
    mockRender.mockResolvedValue(ok)
    const notify = vi.fn()
    render(
      <ChatMarkdownContext.Provider value={{ scrollRoot: () => null, notify }}>
        <ChatMessage entry={assistant(`\`\`\`mermaid\n${GRAPH}\n\`\`\``)} />
      </ChatMarkdownContext.Provider>,
    )
    await screen.findByAltText('Mermaid diagram 1')
    fireEvent.click(
      screen.getByRole('button', { name: 'Download diagram as SVG' }),
    )
    expect(mockDownload).toHaveBeenCalledWith(
      ok,
      'chat-mermaid-1',
      notify,
      expect.any(Function),
    )
  })
})

describe('a reply in the bubbles layout', () => {
  afterEach(() => localStorage.removeItem('termote-settings'))
  const bubbles = (ui: ReactElement) => (
    <ChatBubbles.Provider value>{ui}</ChatBubbles.Provider>
  )
  const entry: TranscriptEntry = {
    id: 'r',
    role: 'assistant',
    parts: [
      {
        kind: 'text',
        text: 'Corrected message: "Do we need it?"\n\nNo.\n\nWhat is left:\n\n- docs\n\nShall I start?',
      },
    ],
  }

  it('is cut where its subject changes, the correction a quiet part', () => {
    const { container } = render(bubbles(<ChatMessage entry={entry} />))
    const parts = container.querySelectorAll('[data-chat-part]')
    expect(
      [...parts].map((p) => p.textContent?.replace(/\s+/g, ' ').trim()),
    ).toEqual([
      'Corrected message: "Do we need it?"',
      'No.',
      'What is left: docs',
      'Shall I start?',
    ])
    expect(parts[0]).toHaveAttribute('data-chat-part', 'corrected')
  })

  it('keeps a reference link whose definition is in a later part', () => {
    const { container } = render(
      bubbles(
        <ChatMessage
          entry={{
            id: 'l',
            role: 'assistant',
            parts: [
              {
                kind: 'text',
                text: 'See [docs][d].\n\n## Details\n\n[d]: https://example.com',
              },
            ],
          }}
        />,
      ),
    )
    const [first] = container.querySelectorAll('[data-chat-part]')
    expect(first.querySelector('a')).toHaveAttribute(
      'href',
      'https://example.com',
    )
    expect(first.textContent).not.toContain('[d]')
  })

  it('stays whole in the other layouts', () => {
    // The list gives no bubbles: nor does a setting the message reads
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ chatLayout: 'bubbles' }),
    )
    const { container } = render(<ChatMessage entry={entry} />)
    expect(container.querySelector('[data-chat-part]')).toBeNull()
  })
})
