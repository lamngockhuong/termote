import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import type { Token } from '../utils/highlight'
import MarkdownPreview from './markdown-preview'

const desktop = vi.hoisted(() => ({ isDesktop: vi.fn(() => false) }))
vi.mock('../utils/desktop', async (orig) => ({
  ...(await orig<typeof import('../utils/desktop')>()),
  isDesktop: desktop.isDesktop,
}))

const mockHighlight = vi.fn()
vi.mock('../utils/highlight', async (orig) => ({
  ...(await orig<typeof import('../utils/highlight')>()),
  highlightLang: (...a: unknown[]) => mockHighlight(...a),
}))

const mockScroll = vi.fn()
vi.mock('../utils/scroll-within', () => ({
  scrollWithin: (...a: unknown[]) => mockScroll(...a),
}))
// What the preview was scrolled to, in order
const scrolledTo = () => mockScroll.mock.calls.map(([, el]) => el)

function show(text: string, over: Record<string, unknown> = {}) {
  const props = {
    text,
    path: 'docs/guide/intro.md',
    wrap: false,
    onFollow: vi.fn(),
    notify: vi.fn(),
    ...over,
  }
  const view = render(
    <ThemeProvider>
      <MarkdownPreview {...props} />
    </ThemeProvider>,
  )
  return { ...props, ...view }
}

beforeEach(() => {
  mockHighlight.mockReset().mockResolvedValue(null)
  mockScroll.mockReset()
})
afterEach(() => vi.unstubAllGlobals())

describe('MarkdownPreview: rendering', () => {
  it('renders GFM: tables that scroll, read-only task lists, strikethrough, footnotes', () => {
    const { container } = show(
      [
        '| a | b |',
        '|---|---|',
        '| 1 | 2 |',
        '',
        '- [x] done',
        '- [ ] todo',
        '',
        '~~old~~ www.example.com',
        '',
        'Note[^1]',
        '',
        '[^1]: The note.',
      ].join('\n'),
    )
    const table = screen.getByRole('table')
    expect(table.parentElement).toHaveClass('overflow-x-auto')
    const boxes = screen.getAllByRole('checkbox')
    expect(boxes).toHaveLength(2)
    expect(boxes[0]).toBeChecked()
    expect(boxes[0]).toBeDisabled()
    expect(container.querySelector('del')).toHaveTextContent('old')
    expect(
      screen.getByRole('link', { name: 'www.example.com' }),
    ).toHaveAttribute('href', 'http://www.example.com/')
    expect(container.querySelector('.footnotes')).toHaveTextContent('The note.')
  })

  it('shows front matter as code, not as text and a rule', () => {
    const { container } = show('---\ntitle: Hi\n---\n# Body')
    const blocks = screen.getAllByTestId('fenced-code')
    expect(blocks[0]).toHaveTextContent('front matter')
    expect(blocks[0]).toHaveTextContent('title: Hi')
    expect(container.querySelector('hr')).toBeNull()
    expect(mockHighlight).toHaveBeenCalledWith(
      'title: Hi',
      'yaml',
      'light',
      expect.any(AbortSignal),
    )
  })

  it('renders an allow list of raw HTML; MDX JSX, scripts and handlers never become elements', () => {
    const { container } = show(
      'import Tabs from \'./tabs\'\n\n<Tabs items={[1]} />\n\n<img src=x onerror=alert(1)>\n\n<script>alert(1)</script>\n\n<p align="center">H<sub>2</sub>O <kbd>Ctrl</kbd></p>',
    )
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('tabs')).toBeNull()
    expect(container.querySelector('[onerror]')).toBeNull()
    expect(container).not.toHaveTextContent('alert(1)')
    // No image source given: a relative image stays a link
    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByRole('button', { name: 'image: x' })).toBeVisible()
    expect(container).toHaveTextContent("import Tabs from './tabs'")
    const p = container.querySelector('p[align="center"]') as HTMLElement
    expect(p.querySelector('sub')).toHaveTextContent('2')
    expect(p.querySelector('kbd')).toHaveTextContent('Ctrl')
  })

  it('folds <details> blocks into disclosures whose body is still markdown', () => {
    const { container } = show(
      [
        '1. Question?',
        '',
        '   <details><summary>Reference answer</summary>',
        '',
        '   Uses `code` and **bold**.',
        '',
        '   </details>',
        '',
        '<details open class="x" onclick="alert(1)">',
        '<summary>Outer</summary>',
        '',
        '<details>',
        '',
        'Inner',
        '',
        '</details>',
        '</details>',
        '',
        '<details><summary>One line</summary>Hidden</details>',
      ].join('\n'),
    )
    const all = container.querySelectorAll('details')
    expect(all).toHaveLength(4)
    const [answer, outer, inner, line] = Array.from(all)
    expect(answer.querySelector('summary')).toHaveTextContent(
      'Reference answer',
    )
    expect(answer.querySelector('code')).toHaveTextContent('code')
    expect(answer.querySelector('strong')).toHaveTextContent('bold')
    expect(answer.open).toBe(false)
    expect(outer.open).toBe(true)
    expect(outer.getAttribute('class')).toBeNull()
    expect(outer.getAttribute('onclick')).toBeNull()
    expect(outer.contains(inner)).toBe(true)
    expect(inner.querySelector('summary')).toBeNull()
    expect(inner).toHaveTextContent('Inner')
    expect(line).toHaveTextContent('Hidden')
    expect(container).not.toHaveTextContent('<details')
    expect(container).not.toHaveTextContent('</summary>')
  })

  it('closes an unclosed <details> at the end of the file, as GitHub does', () => {
    const { container } = show(
      '<details><summary>Open</summary>\n\nBody <b>x</b>',
    )
    const details = container.querySelector('details') as HTMLElement
    expect(details.querySelector('summary')).toHaveTextContent('Open')
    expect(details.querySelector('b')).toHaveTextContent('x')
    expect(container).not.toHaveTextContent('<details>')
  })

  it('gives headings GitHub ids', () => {
    show('# Getting Started\n\n## Getting Started')
    const [h1, h2] = screen.getAllByRole('heading')
    expect(h1.id).toBe('user-content-getting-started')
    expect(h2.id).toBe('user-content-getting-started-1')
    // The text keeps the browser's menu
    expect(screen.getByTestId('markdown-preview')).toHaveAttribute(
      'data-native-menu',
    )
  })

  it('keeps inline code in the terminal font, outside a code block', () => {
    const { container } = show('Run `make`')
    expect(container.querySelector('code')).toHaveTextContent('make')
    expect(screen.queryByTestId('fenced-code')).toBeNull()
  })
})

describe('MarkdownPreview: code blocks', () => {
  it('highlights a fenced block in its language', async () => {
    const tokens: Token[][] = [[['const', '#f00', 1]], [['x', '#0f0', 2]]]
    mockHighlight.mockResolvedValue(tokens)
    show('```ts\nconst\nx\n```')
    expect(mockHighlight).toHaveBeenCalledWith(
      'const\nx',
      'typescript',
      'light',
      expect.any(AbortSignal),
    )
    await waitFor(() =>
      expect(screen.getByText('const')).toHaveStyle({
        color: '#f00',
        fontStyle: 'italic',
      }),
    )
    expect(screen.getByTestId('fenced-code')).toHaveTextContent('ts')
  })

  it('a block without a known language is plain text', () => {
    show('```\nplain\n```\n\n```nosuchlang\ngraph TD\n```')
    const [plain, other] = screen.getAllByTestId('fenced-code')
    expect(plain).toHaveTextContent('text')
    expect(plain).toHaveTextContent('plain')
    expect(other).toHaveTextContent('nosuchlang')
    const signal = expect.any(AbortSignal)
    expect(mockHighlight).toHaveBeenCalledWith(
      'plain',
      undefined,
      'light',
      signal,
    )
    expect(mockHighlight).toHaveBeenCalledWith(
      'graph TD',
      undefined,
      'light',
      signal,
    )
  })

  it.each([
    ['text and tags', '<pre>plain <b>text</b></pre>', 'plain text'],
    ['nothing', '<pre></pre>', ''],
    ['text after its code', '<pre><code>a</code> b</pre>', 'a b'],
  ])('shows an HTML <pre> that holds %s as a block', (_, html, text) => {
    show(`# Before\n\n${html}\n\nAfter`)
    expect(
      screen.getByTestId('fenced-code').querySelector('pre'),
    ).toHaveProperty('textContent', text)
    expect(screen.getByText('After')).toBeInTheDocument()
  })

  it('wraps code blocks when Wrap is on', () => {
    const { container } = show('```\nx\n```', { wrap: true })
    expect(container.querySelector('pre code')).toHaveClass(
      'whitespace-pre-wrap',
    )
  })

  it('drops a highlight that comes after the block changed', async () => {
    let finish!: (t: Token[][]) => void
    mockHighlight
      .mockReturnValueOnce(new Promise((r) => (finish = r)))
      .mockResolvedValue(null)
    const p = show('```ts\nold\n```')
    p.rerender(
      <ThemeProvider>
        <MarkdownPreview {...p} text={'```ts\nnew\n```'} />
      </ThemeProvider>,
    )
    await act(async () => finish([[['old', '#f00']]]))
    expect(screen.getByTestId('fenced-code')).toHaveTextContent('new')
  })

  it('cancels the highlight of a block that is gone or changed', () => {
    const p = show('```ts\nold\n```')
    const first: AbortSignal = mockHighlight.mock.calls[0][3]
    expect(first.aborted).toBe(false)
    p.rerender(
      <ThemeProvider>
        <MarkdownPreview {...p} text={'```ts\nnew\n```'} />
      </ThemeProvider>,
    )
    expect(first.aborted).toBe(true)
    const second: AbortSignal = mockHighlight.mock.calls[1][3]
    p.unmount()
    expect(second.aborted).toBe(true)
  })

  it('copies a block', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    const p = show('```sh\necho hi\n```')
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Copy code' })),
    )
    expect(writeText).toHaveBeenCalledWith('echo hi')
    expect(p.notify).toHaveBeenCalledWith('Code copied')
  })

  it('says when copying fails', async () => {
    vi.stubGlobal('navigator', {
      clipboard: { writeText: vi.fn().mockRejectedValue(new Error('no')) },
    })
    const p = show('```\nx\n```')
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Copy code' })),
    )
    expect(p.notify).toHaveBeenCalledWith('Could not copy the code')
  })
})

describe('MarkdownPreview: links', () => {
  it('follows a relative link from the scroll offset it was left at', () => {
    const p = show('[readme](../../README.md#install) [src](/src/)')
    const box = screen.getByTestId('markdown-preview')
    box.scrollTop = 40
    fireEvent.click(screen.getByRole('button', { name: 'readme' }))
    expect(p.onFollow).toHaveBeenCalledWith(
      { kind: 'path', path: 'README.md', anchor: 'install' },
      40,
      { newTab: false },
    )
    fireEvent.click(screen.getByRole('button', { name: 'src' }))
    expect(p.onFollow).toHaveBeenLastCalledWith(
      { kind: 'path', path: 'src', anchor: undefined },
      40,
      { newTab: false },
    )
  })

  it('a draft being edited follows a link from where the editor is, and is not kept as the scroll', () => {
    const p = show('[readme](../../README.md)', {
      editing: true,
      followScrollTop: () => 75,
    })
    const box = screen.getByTestId('markdown-preview')
    expect(box).not.toHaveAttribute('data-scroll-restore')
    expect(box).toHaveAttribute('tabindex', '-1')
    box.scrollTop = 40
    fireEvent.click(screen.getByRole('button', { name: 'readme' }))
    expect(p.onFollow).toHaveBeenCalledWith(
      { kind: 'path', path: 'README.md', anchor: undefined },
      75,
      { newTab: false },
    )
  })

  it('a file only viewed is kept as the scroll, and takes no focus', () => {
    show('x')
    const box = screen.getByTestId('markdown-preview')
    expect(box).toHaveAttribute('data-scroll-restore')
    expect(box).not.toHaveAttribute('tabindex')
  })

  it('scrolls to a heading of the same file', () => {
    const p = show(
      '[go](#usage) [self](intro.md#Usage) [top](intro.md)\n\n## Usage',
    )
    const box = screen.getByTestId('markdown-preview')
    fireEvent.click(screen.getByRole('button', { name: 'go' }))
    fireEvent.click(screen.getByRole('button', { name: 'self' }))
    const usage = screen.getByRole('heading', { name: 'Usage' })
    expect(mockScroll.mock.calls).toEqual([
      [box, usage, 'start'],
      [box, usage, 'start'],
    ])
    // What is absolute in the file is cut by it, not by the app around it
    expect(box).toHaveClass('relative')
    box.scrollTop = 50
    fireEvent.click(screen.getByRole('button', { name: 'top' }))
    expect(box.scrollTop).toBe(0)
    expect(p.onFollow).not.toHaveBeenCalled()
  })

  it('opens the closed disclosures around a heading it scrolls to', () => {
    const { container } = show(
      '[go](#deep)\n\n<details>\n\n<details>\n\n## Deep\n\n</details>\n\n</details>',
    )
    fireEvent.click(screen.getByRole('button', { name: 'go' }))
    const all = Array.from(container.querySelectorAll('details'))
    expect(all).toHaveLength(2)
    expect(all.every((d) => d.open)).toBe(true)
    expect(mockScroll).toHaveBeenCalled()
  })

  it('goes to an <a name> or an id of the HTML of the file', () => {
    show(
      [
        '<a name="top"></a>',
        '',
        '<h2 id="intro">Intro</h2>',
        '',
        '[up](#top) [intro](#intro) [Intro](#Intro)',
      ].join('\n'),
    )
    fireEvent.click(screen.getByRole('button', { name: 'up' }))
    expect(scrolledTo().at(-1)).toHaveAttribute('data-name', 'user-content-top')
    fireEvent.click(screen.getByRole('button', { name: 'intro' }))
    fireEvent.click(screen.getByRole('button', { name: 'Intro' }))
    for (const el of scrolledTo().slice(1))
      expect(el).toHaveAttribute('id', 'user-content-intro')
    // The id written in the file is kept, not one made from the text
    expect(screen.getByRole('heading', { name: 'Intro' }).id).toBe(
      'user-content-intro',
    )
  })

  it('opens the closed HTML disclosures around a heading it scrolls to', () => {
    const { container } = show(
      '[go](#deep)\n\n<details><summary>S</summary><div><h3>Deep</h3></div></details>',
    )
    fireEvent.click(screen.getByRole('button', { name: 'go' }))
    expect(
      (container.querySelector('details') as HTMLDetailsElement).open,
    ).toBe(true)
    expect(scrolledTo().at(-1)).toHaveTextContent('Deep')
  })

  it('says when a heading is missing', () => {
    const p = show('[go](#nowhere)')
    fireEvent.click(screen.getByRole('button', { name: 'go' }))
    expect(p.notify).toHaveBeenCalledWith('Heading not found')
  })

  it('footnote links jump inside the file, keeping their ids and labels', () => {
    show('Note[^1]\n\n[^1]: The note.')
    const ref = screen.getByRole('button', { name: '1' })
    expect(ref.id).toBe('user-content-fnref-1')
    fireEvent.click(ref)
    expect(scrolledTo()[0]).toHaveAttribute('id', 'user-content-fn-1')
    const back = screen.getByRole('button', { name: /Back to reference 1/ })
    fireEvent.click(back)
    expect(mockScroll).toHaveBeenCalledTimes(2)
    expect(scrolledTo()[1]).toBe(ref)
  })

  it('opens http(s) links in a new tab, naming the host', () => {
    show('[site](https://example.com/x)')
    const a = screen.getByRole('link', { name: 'site' })
    expect(a).toHaveAttribute('href', 'https://example.com/x')
    expect(a).toHaveAttribute('target', '_blank')
    expect(a).toHaveAttribute('rel', 'noopener noreferrer')
    expect(a).toHaveAttribute('title', 'example.com')
  })

  it('never follows other schemes or paths that leave the root', () => {
    const p = show(
      '[js](javascript:alert(1)) [file](file:///etc/passwd) [up](../../../../etc/passwd)',
    )
    expect(screen.queryAllByRole('link')).toHaveLength(0)
    expect(screen.queryAllByRole('button')).toHaveLength(0)
    expect(screen.getByText('up').tagName).toBe('SPAN')
    expect(p.onFollow).not.toHaveBeenCalled()
  })

  it('Ctrl/Cmd+click, a middle click or a long press ask for a new tab', () => {
    vi.useFakeTimers()
    try {
      const p = show('[readme](../../README.md) [up](/src/)')
      const link = screen.getByRole('button', { name: 'readme' })
      const target = { kind: 'path', path: 'README.md', anchor: undefined }
      fireEvent.click(link, { ctrlKey: true })
      expect(p.onFollow).toHaveBeenLastCalledWith(target, 0, { newTab: true })
      fireEvent.click(link, { metaKey: true })
      expect(p.onFollow).toHaveBeenCalledTimes(2)
      // A middle click, without the browser's autoscroll
      const down = new MouseEvent('mousedown', {
        bubbles: true,
        cancelable: true,
        button: 1,
      })
      link.dispatchEvent(down)
      expect(down.defaultPrevented).toBe(true)
      fireEvent(link, new MouseEvent('auxclick', { bubbles: true, button: 1 }))
      expect(p.onFollow).toHaveBeenCalledTimes(3)
      // A right click does nothing
      fireEvent(link, new MouseEvent('auxclick', { bubbles: true, button: 2 }))
      fireEvent.mouseDown(link, { button: 0 })
      expect(p.onFollow).toHaveBeenCalledTimes(3)
      // A long press, then the click that ends it is swallowed
      fireEvent.pointerDown(link, { pointerType: 'touch' })
      vi.advanceTimersByTime(500)
      expect(p.onFollow).toHaveBeenLastCalledWith(target, 0, { newTab: true })
      fireEvent.click(link)
      expect(p.onFollow).toHaveBeenCalledTimes(4)
      // A tap follows in the tab
      fireEvent.click(screen.getByRole('button', { name: 'up' }))
      expect(p.onFollow).toHaveBeenLastCalledWith(
        { kind: 'path', path: 'src', anchor: undefined },
        0,
        { newTab: false },
      )
    } finally {
      vi.useRealTimers()
    }
  })

  it('starts at the heading it was opened at', () => {
    show('# A\n\n## Usage', { anchor: 'usage' })
    expect(mockScroll).toHaveBeenCalledTimes(1)
    expect(scrolledTo()[0]).toHaveTextContent('Usage')
  })

  it('starts at the offset it was left at', () => {
    show('# A', { scrollTop: 120 })
    expect(screen.getByTestId('markdown-preview').scrollTop).toBe(120)
    expect(mockScroll).not.toHaveBeenCalled()
  })
})

describe('MarkdownPreview: start kept while diagrams draw', () => {
  // Reports a size change of the observed content, on demand (the width
  // of the box around the preview, measured for its outline, is not it)
  let resize: (() => void) | null = null
  let observed: Element | null = null
  beforeEach(() => {
    resize = null
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private cb: () => void) {}
        observe(el: Element) {
          if (!el.parentElement?.matches('[data-testid="markdown-preview"]'))
            return
          observed = el
          resize = () => this.cb()
        }
        disconnect() {
          resize = null
        }
      },
    )
  })
  afterEach(() => vi.useRealTimers())

  it('scrolls back to the heading when the content above grows', () => {
    show('# A\n\n## Usage', { anchor: 'usage' })
    const box = screen.getByTestId('markdown-preview')
    expect(observed).toBe(box.firstElementChild)
    mockScroll.mockClear()
    resize?.()
    expect(mockScroll).toHaveBeenCalledTimes(1)
    expect(scrolledTo()[0]).toHaveTextContent('Usage')
  })

  it('a heading gone meanwhile is left alone, without a message', () => {
    const p = show('# A\n\n## Usage', { anchor: 'gone' })
    mockScroll.mockClear()
    resize?.()
    expect(mockScroll).not.toHaveBeenCalled()
    expect(p.notify).toHaveBeenCalledTimes(1)
  })

  it('puts the offset back when the content grows', () => {
    show('# A', { scrollTop: 120 })
    const box = screen.getByTestId('markdown-preview')
    box.scrollTop = 40
    resize?.()
    expect(box.scrollTop).toBe(120)
  })

  it.each(['wheel', 'touchStart', 'keyDown', 'pointerDown'] as const)(
    'stops once the user scrolls (%s)',
    (event) => {
      show('# A', { scrollTop: 120 })
      const box = screen.getByTestId('markdown-preview')
      fireEvent[event](box)
      expect(resize).toBeNull()
      // A second event finds nothing left to stop
      fireEvent[event](box)
    },
  )

  it('stops after 10 seconds', () => {
    vi.useFakeTimers()
    show('# A', { anchor: 'a' })
    vi.advanceTimersByTime(9999)
    expect(resize).not.toBeNull()
    vi.advanceTimersByTime(1)
    expect(resize).toBeNull()
  })

  it('stops when the preview is gone', () => {
    const p = show('# A', { scrollTop: 10 })
    p.unmount()
    expect(resize).toBeNull()
  })

  it('watches nothing for a file opened at its top', () => {
    show('# A')
    expect(resize).toBeNull()
  })
})

describe('MarkdownPreview: images', () => {
  it('loads no image without a place to read it from', () => {
    const p = show(
      '![shot](img/shot.png) ![](img/b.png) ![remote](https://cdn.example/x.png) ![bad](javascript:x)',
    )
    expect(document.querySelector('img')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'image: shot' }))
    expect(p.onFollow).toHaveBeenCalledWith(
      { kind: 'path', path: 'docs/guide/img/shot.png', anchor: undefined },
      0,
      { newTab: false },
    )
    expect(
      screen.getByRole('button', { name: 'image: b.png' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'image: cdn.example' }),
    ).toHaveAttribute('target', '_blank')
    expect(screen.getByText('[image: bad]')).toBeInTheDocument()
  })

  it('an image without a usable source or name says so', () => {
    show('![](javascript:x)')
    expect(screen.getByText('[image: unavailable]')).toBeInTheDocument()
  })
})

describe('MarkdownPreview: images read through files/raw', () => {
  const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
  const IMAGES = { paneId: '%1', root: '/repo' }
  let made = 0
  beforeEach(() => {
    made = 0
    URL.createObjectURL = vi.fn(() => `blob:u${++made}`)
    URL.revokeObjectURL = vi.fn()
  })
  const png = () =>
    new Response(PNG, { headers: { 'Content-Type': 'image/png' } })
  const refused = (code: string, status = 403) =>
    new Response(JSON.stringify({ error: 'x', code }), { status })
  const asked = (fetch: ReturnType<typeof vi.fn>) =>
    fetch.mock.calls.map(([u]) => new URL(String(u), 'http://h'))

  it('names an image without alt by its file', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => png()),
    )
    show('![](../logo.png)', { images: IMAGES })
    expect(
      await screen.findByRole('img', { name: 'logo.png' }),
    ).toHaveAttribute('src', 'blob:u1')
  })

  it('reads an image only once it nears the scroll box', async () => {
    const fetch = vi.fn(async () => png())
    vi.stubGlobal('fetch', fetch)
    let seen: ((e: { isIntersecting: boolean }[]) => void) | undefined
    let root: Element | null | undefined
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(
          cb: (e: { isIntersecting: boolean }[]) => void,
          opts: { root: Element | null },
        ) {
          seen = cb
          root = opts.root
        }
        observe() {}
        disconnect() {}
      },
    )
    show('![Logo](../logo.png)', { images: IMAGES })
    await act(async () => {})
    expect(fetch).not.toHaveBeenCalled()
    expect(root).toBeInstanceOf(HTMLElement)
    act(() => seen?.([{ isIntersecting: true }]))
    expect(await screen.findByRole('img', { name: 'Logo' })).toBeInTheDocument()
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('shows a relative image from a blob: URL, at its size, and opens it on a click', async () => {
    const fetch = vi.fn(async () => png())
    vi.stubGlobal('fetch', fetch)
    const p = show(
      '<p align="center"><img src="../logo.png" width="120" alt="Logo"></p>',
      { images: IMAGES },
    )
    const img = await screen.findByRole('img', { name: 'Logo' })
    expect(img).toHaveAttribute('src', 'blob:u1')
    expect(img).toHaveAttribute('width', '120')
    const [url] = asked(fetch)
    expect(url.pathname).toBe('/api/mux/panes/%251/files/raw')
    expect(url.searchParams.get('path')).toBe('docs/logo.png')
    expect(url.searchParams.get('root')).toBe('/repo')
    expect(url.searchParams.has('reveal')).toBe(false)
    fireEvent.click(img)
    expect(p.onFollow).toHaveBeenCalledWith(
      { kind: 'path', path: 'docs/logo.png', anchor: undefined },
      0,
      { newTab: false },
    )
    p.unmount()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:u1')
  })

  it('shows an SVG from a data: URL, never a blob:', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () => new Response('<svg xmlns="http://www.w3.org/2000/svg"/>'),
      ),
    )
    show('![icon](icon.svg)', { images: IMAGES })
    const img = await screen.findByRole('img', { name: 'icon' })
    expect(img.getAttribute('src')).toMatch(/^data:image\/svg\+xml;base64,/)
    expect(URL.createObjectURL).not.toHaveBeenCalled()
  })

  it('keeps the link of an image that cannot be read', async () => {
    const fetch = vi.fn(async (u: string) =>
      u.includes('secret')
        ? refused('sensitive')
        : u.includes('huge')
          ? refused('too_large', 413)
          : new Response('', { status: 404 }),
    )
    vi.stubGlobal('fetch', fetch)
    show('![](.env/secret.png) ![](huge.png) ![](gone.png)', {
      images: IMAGES,
    })
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(3))
    for (const name of ['secret.png', 'huge.png', 'gone.png'])
      expect(
        await screen.findByRole('button', { name: `image: ${name}` }),
      ).toBeInTheDocument()
    expect(document.querySelector('img')).toBeNull()
  })

  it('reads no image on another host: it stays a link', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    show('<img src="https://cdn.example/x.png"> ![](//evil.example/y.png)', {
      images: IMAGES,
    })
    expect(
      screen.getByRole('link', { name: 'image: cdn.example' }),
    ).toHaveAttribute('target', '_blank')
    await act(async () => {})
    expect(fetch).not.toHaveBeenCalled()
  })

  it('reads at most three images at once', async () => {
    const pending: (() => void)[] = []
    let open = 0
    let most = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(
        () =>
          new Promise<Response>((resolve) => {
            most = Math.max(most, ++open)
            pending.push(() => {
              open--
              resolve(png())
            })
          }),
      ),
    )
    const md = Array.from({ length: 30 }, (_, i) => `![i${i}](i${i}.png)`)
    show(md.join('\n\n'), { images: IMAGES })
    for (let done = 0; done < 30; ) {
      await waitFor(() => expect(pending.length).toBeGreaterThan(0))
      while (pending.length) {
        ;(pending.shift() as () => void)()
        done++
      }
    }
    await waitFor(() => expect(screen.getAllByRole('img')).toHaveLength(30))
    expect(most).toBe(3)
  })

  it('drops the reads still waiting when the preview closes', async () => {
    const pending: (() => void)[] = []
    const fetch = vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          pending.push(() => resolve(png()))
        }),
    )
    vi.stubGlobal('fetch', fetch)
    const md = Array.from({ length: 6 }, (_, i) => `![i${i}](i${i}.png)`)
    const p = show(md.join('\n\n'), { images: IMAGES })
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(3))
    p.unmount()
    for (const go of pending) go()
    await act(async () => {})
    expect(fetch).toHaveBeenCalledTimes(3)
    expect(URL.createObjectURL).not.toHaveBeenCalled()
  })

  it('tries a read refused as busy again', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      let n = 0
      vi.stubGlobal(
        'fetch',
        vi.fn(async () => (++n === 1 ? refused('busy', 429) : png())),
      )
      show('![a](a.png)', { images: IMAGES })
      await act(async () => {
        await vi.advanceTimersByTimeAsync(500)
      })
      expect(await screen.findByRole('img', { name: 'a' })).toHaveAttribute(
        'src',
        'blob:u1',
      )
      expect(n).toBe(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows an image inside a link as the link, not a button of its own', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => png()),
    )
    show(
      '<a href="https://ci.example/run"><img src="badge.png" alt="CI"></a>',
      {
        images: IMAGES,
      },
    )
    const img = await screen.findByRole('img', { name: 'CI' })
    expect(img.closest('a')).toHaveAttribute('href', 'https://ci.example/run')
    expect(img.closest('button')).toBeNull()
  })

  it('shows the source image of a <picture>, its sources choosing nothing', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => png()),
    )
    const { container } = show(
      '<picture id="p"><source media="(prefers-color-scheme: dark)" srcset="dark.png"><img id="i" src="light.png" alt="Logo"></picture>',
      { images: IMAGES },
    )
    const img = await screen.findByRole('img', { name: 'Logo' })
    expect(container.querySelector('source, picture')).toBeNull()
    // Their ids stay, prefixed, as targets of a link
    expect(img.closest('#user-content-i')).not.toBeNull()
    expect(img.closest('#user-content-p')).not.toBeNull()
  })
})

describe('MarkdownPreview: images of other hosts in the desktop app', () => {
  const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
  const FILE =
    '<a href="https://ci.example/run"><img src="https://ci.example/badge.png" alt="CI"></a> ![](http://plain.example/x.png)'
  const SHOW = 'Show images from other hosts'
  beforeEach(() => {
    URL.createObjectURL = vi.fn(() => 'blob:remote')
    URL.revokeObjectURL = vi.fn()
  })
  afterEach(() => desktop.isDesktop.mockReturnValue(false))

  it('offers nothing on the web, and reads nothing', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    show(FILE)
    await act(async () => {})
    expect(screen.queryByRole('button', { name: SHOW })).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('offers nothing for a file without one', () => {
    desktop.isDesktop.mockReturnValue(true)
    show('![](a.png) ![](http://plain.example/x.png)')
    expect(screen.queryByRole('button', { name: SHOW })).toBeNull()
  })

  it('reads them through the app only once asked, for this preview only', async () => {
    desktop.isDesktop.mockReturnValue(true)
    const fetch = vi.fn(async () => new Response(PNG))
    vi.stubGlobal('fetch', fetch)
    const a = show(FILE)
    const b = render(
      <ThemeProvider>
        <MarkdownPreview
          text={FILE}
          path="docs/guide/intro.md"
          wrap={false}
          onFollow={vi.fn()}
          notify={vi.fn()}
        />
      </ThemeProvider>,
    )
    await act(async () => {})
    expect(fetch).not.toHaveBeenCalled()
    expect(
      screen.getAllByText(
        'The hosts that serve them learn your IP address and when you open this file.',
      ),
    ).toHaveLength(2)
    fireEvent.click(within(a.container).getByRole('button', { name: SHOW }))
    const img = await within(a.container).findByRole('img', { name: 'CI' })
    expect(img).toHaveAttribute('src', 'blob:remote')
    expect(img.closest('a')).toHaveAttribute('href', 'https://ci.example/run')
    expect(within(a.container).queryByRole('button', { name: SHOW })).toBeNull()
    expect(fetch).toHaveBeenCalledTimes(1)
    const [url] = fetch.mock.calls[0] as unknown as [string]
    expect(new URL(url, 'http://h').searchParams.get('url')).toBe(
      'https://ci.example/badge.png',
    )
    // The other preview of the same file still asks
    expect(within(b.container).queryByRole('img')).toBeNull()
    expect(
      within(b.container).getByRole('button', { name: SHOW }),
    ).toBeInTheDocument()
  })

  it('names an image without alt by its host', async () => {
    desktop.isDesktop.mockReturnValue(true)
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(PNG)),
    )
    show('![](https://cdn.example/logo.png)')
    fireEvent.click(screen.getByRole('button', { name: SHOW }))
    expect(
      await screen.findByRole('img', { name: 'cdn.example' }),
    ).toHaveAttribute('src', 'blob:remote')
  })

  it('keeps the link of an image the app cannot read', async () => {
    desktop.isDesktop.mockReturnValue(true)
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(JSON.stringify({ code: 'not_image' }), { status: 415 }),
      ),
    )
    show('![logo](https://cdn.example/logo.png)')
    fireEvent.click(screen.getByRole('button', { name: SHOW }))
    await act(async () => {})
    expect(
      screen.getByRole('link', { name: 'image: cdn.example' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('img')).toBeNull()
  })
})

describe('MarkdownPreview: lines of a draft', () => {
  const FILE = [
    '---', // 1
    'title: T', // 2
    '---', // 3
    '# Head', // 4
    '', // 5
    '- a', // 6
    '- b', // 7
    '', // 8
    '| x | y |', // 9
    '|---|---|', // 10
    '| 1 | 2 |', // 11
    '', // 12
    '```ts', // 13
    'let a', // 14
    '```', // 15
    '', // 16
    '```mermaid', // 17
    'graph TD', // 18
    '```', // 19
    '', // 20
    '<details>', // 21
    '<summary>More</summary>', // 22
    '', // 23
    'Inside', // 24
    '', // 25
    '</details>', // 26
  ].join('\n')

  it('marks each block with the line of the file it starts on', () => {
    const { container } = show(FILE, { editing: true })
    const at = (sel: string) =>
      (container.querySelector(sel) as HTMLElement).dataset.line
    const blocks = screen.getAllByTestId('fenced-code')
    expect(blocks[0]).toHaveAttribute('data-line', '1')
    expect(at('h1')).toBe('4')
    expect(at('ul')).toBe('6')
    // On the block of the table, its tools and the box that scrolls it
    expect(screen.getByRole('table')).not.toHaveAttribute('data-line')
    expect(screen.getByRole('table').closest('[data-line]')).toHaveAttribute(
      'data-line',
      '9',
    )
    expect(screen.getByRole('table').closest('[data-line]')).toContainElement(
      screen.getByRole('toolbar'),
    )
    expect(blocks[1]).toHaveAttribute('data-line', '13')
    expect(screen.getByTestId('mermaid-block')).toHaveAttribute(
      'data-line',
      '17',
    )
    expect(at('details')).toBe('21')
    expect(at('details > p')).toBe('24')
  })

  it('marks HTML blocks, and the blocks of a <div> they wrap', () => {
    const { container } = show(
      [
        '---', // 1
        'a: b', // 2
        '---', // 3
        'intro', // 4
        '', // 5
        '<p align="center">', // 6
        '  <img src="logo.png">', // 7
        '</p>', // 8
        '', // 9
        '<div align="center">', // 10
        '', // 11
        '## Inside', // 12
        '', // 13
        'Text', // 14
        '', // 15
        '</div>', // 16
      ].join('\n'),
      { editing: true },
    )
    const at = (sel: string) =>
      (container.querySelector(sel) as HTMLElement).dataset.line
    expect(at('p[align]')).toBe('6')
    expect(at('div[align]')).toBe('10')
    expect(at('div[align] > h2')).toBe('12')
    expect(at('div[align] > p')).toBe('14')
  })

  it('marks nothing in a file only viewed', () => {
    const { container } = show(FILE)
    expect(container.querySelector('[data-line]')).toBeNull()
  })

  it('reads and sets the line at its top from where its blocks are laid out', () => {
    let side: import('../hooks/use-scroll-sync').SyncSide | null = null
    const onSyncSide = vi.fn((s) => {
      side = s
    })
    const view = show(
      [
        '# A',
        '',
        'one',
        '',
        '# B',
        '',
        '<details>',
        '',
        'hid',
        '',
        '</details>',
      ].join('\n'),
      { editing: true, onSyncSide },
    )
    const box = screen.getByTestId('markdown-preview')
    const tops: Record<string, number> = {
      '1': 0,
      '3': 40,
      '5': 100,
      '7': 200,
      '9': 50,
    }
    for (const n of box.querySelectorAll<HTMLElement>('[data-line]')) {
      const top = tops[n.dataset.line as string]
      n.getBoundingClientRect = () => ({ top: top - box.scrollTop }) as DOMRect
    }
    box.getBoundingClientRect = () => ({ top: 0 }) as DOMRect
    Object.defineProperty(box, 'scrollHeight', { value: 400 })
    const s = side as unknown as import('../hooks/use-scroll-sync').SyncSide
    expect(s.el).toBe(box)
    // Line 4: halfway from the paragraph (line 3) to heading B (line 5)
    s.scrollToLine(4)
    expect(box.scrollTop).toBe(70)
    expect(s.topLine()).toBe(4)
    // The block inside the closed disclosure is not laid out: from the
    // disclosure (7, at 200) to the end (line 12, at 400)
    s.scrollToLine(9.5)
    expect(box.scrollTop).toBe(300)
    view.unmount()
    expect(onSyncSide).toHaveBeenLastCalledWith(null)
  })
})

describe('MarkdownPreview: outline', () => {
  const DOC = '# Guide\n\ntext\n\n## Install\n\n### Linux\n\n## Use'
  // The width of the box around the preview, as measured
  let width = 0
  beforeEach(() => {
    localStorage.clear()
    width = 0
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private cb: (entries: unknown[]) => void) {}
        observe() {
          this.cb([{ contentRect: { width } }])
        }
        disconnect() {}
      },
    )
  })

  const lastControl = (fn: ReturnType<typeof vi.fn>) =>
    fn.mock.calls[fn.mock.calls.length - 1][0]
  const outline = () => screen.queryByRole('navigation', { name: 'Outline' })

  it('offers no outline for fewer than two headings', () => {
    const onOutline = vi.fn()
    width = 1000
    show('# Only\n\ntext', { onOutline })
    expect(onOutline).toHaveBeenCalled()
    expect(lastControl(onOutline)).toBeNull()
    expect(outline()).toBeNull()
  })

  it('shows beside a wide preview by default, indented by level; hidden by its button, the choice kept', () => {
    const onOutline = vi.fn()
    width = 1000
    show(DOC, { onOutline })
    expect(lastControl(onOutline)).toMatchObject({ count: 4, shown: true })
    const nav = outline() as HTMLElement
    const items = within(nav).getAllByRole('button')
    expect(items.map((b) => b.textContent)).toEqual([
      'Guide',
      'Install',
      'Linux',
      'Use',
    ])
    expect(items[0]).toHaveStyle({ paddingLeft: '12px' })
    expect(items[2]).toHaveStyle({ paddingLeft: '36px' })

    act(() => lastControl(onOutline).toggle())
    expect(outline()).toBeNull()
    expect(lastControl(onOutline)).toMatchObject({ shown: false })
    expect(
      JSON.parse(localStorage.getItem('termote-settings') as string),
    ).toMatchObject({ markdownOutline: false })
  })

  it('scrolls to a heading picked and marks it', () => {
    width = 1000
    show(DOC)
    const nav = outline() as HTMLElement
    fireEvent.click(within(nav).getByRole('button', { name: 'Linux' }))
    expect(scrolledTo().at(-1)).toHaveTextContent('Linux')
    expect(within(nav).getByRole('button', { name: 'Linux' })).toHaveAttribute(
      'aria-current',
      'location',
    )
  })

  it('opens a heading inside a closed disclosure', () => {
    width = 1000
    const { container } = show(
      '# A\n\n<details>\n<summary>More</summary>\n\n## Hidden\n\n</details>',
    )
    fireEvent.click(
      within(outline() as HTMLElement).getByRole('button', { name: 'Hidden' }),
    )
    expect(container.querySelector('details')).toHaveProperty('open', true)
  })

  it('over a narrow preview: opened by its button, closed by a pick, Escape or a tap on the text', () => {
    const onOutline = vi.fn()
    width = 500
    show(DOC, { onOutline })
    // The setting says shown, but there is no room beside the text
    expect(lastControl(onOutline)).toMatchObject({ count: 4, shown: false })
    expect(outline()).toBeNull()

    act(() => lastControl(onOutline).toggle())
    const nav = outline() as HTMLElement
    expect(nav).toHaveClass('absolute')
    expect(lastControl(onOutline)).toMatchObject({ shown: true })
    // The focus goes to the heading being read
    expect(within(nav).getByRole('button', { name: 'Guide' })).toHaveFocus()
    fireEvent.keyDown(nav, { key: 'Escape' })
    expect(outline()).toBeNull()

    act(() => lastControl(onOutline).toggle())
    fireEvent.click(
      within(outline() as HTMLElement).getByRole('button', { name: 'Use' }),
    )
    expect(outline()).toBeNull()
    expect(scrolledTo().at(-1)).toHaveTextContent('Use')

    act(() => lastControl(onOutline).toggle())
    fireEvent.pointerDown(screen.getByTestId('markdown-preview'))
    expect(outline()).toBeNull()
    // Closing it never turned the setting off
    expect(localStorage.getItem('termote-settings')).toBeNull()
  })

  it('follows the heading being read as the preview scrolls', async () => {
    width = 1000
    // Each heading's top: Install has scrolled to the top of the box
    const tops: Record<string, number> = {
      Guide: -300,
      Install: 0,
      Linux: 200,
      Use: 400,
    }
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(
      function (this: Element) {
        const top = /^H\d$/.test(this.tagName)
          ? (tops[this.textContent ?? ''] ?? 0)
          : 0
        return { top, width } as DOMRect
      },
    )
    show(DOC)
    // Two scrolls in one frame read the headings once
    fireEvent.scroll(screen.getByTestId('markdown-preview'))
    fireEvent.scroll(screen.getByTestId('markdown-preview'))
    const nav = outline() as HTMLElement
    await waitFor(() =>
      expect(
        within(nav).getByRole('button', { name: 'Install' }),
      ).toHaveAttribute('aria-current', 'location'),
    )
    vi.mocked(Element.prototype.getBoundingClientRect).mockRestore()
  })

  it('leaves out an empty heading; Escape leaves the outline beside the text', () => {
    width = 1000
    show('# A\n\n#\n\n## B')
    const nav = outline() as HTMLElement
    expect(
      within(nav)
        .getAllByRole('button')
        .map((b) => b.textContent),
    ).toEqual(['A', 'B'])
    fireEvent.keyDown(nav, { key: 'Escape' })
    expect(outline()).toBe(nav)
  })

  it('reports none once it is gone', () => {
    const onOutline = vi.fn()
    width = 1000
    const { unmount } = show(DOC, { onOutline })
    unmount()
    expect(lastControl(onOutline)).toBeNull()
  })

  it('lists the headings of a draft as it changes', () => {
    const onOutline = vi.fn()
    width = 1000
    const p = show('# A\n\n## B', { onOutline, editing: true })
    p.rerender(
      <ThemeProvider>
        <MarkdownPreview {...p} text={'# A\n\n## B\n\n## C'} editing />
      </ThemeProvider>,
    )
    expect(lastControl(onOutline)).toMatchObject({ count: 3 })
    // Retyped with the same headings: the list is kept as it was
    const calls = onOutline.mock.calls.length
    p.rerender(
      <ThemeProvider>
        <MarkdownPreview {...p} text={'# A\n\n## B\n\ntext\n\n## C'} editing />
      </ThemeProvider>,
    )
    expect(onOutline).toHaveBeenCalledTimes(calls)
  })
})
