import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import { splitMarkdown } from '../utils/markdown-chunks'
import { MAX_DRAWN } from './markdown-chunks'
import MarkdownPreview from './markdown-preview'

// A Markdown preview drawn in chunks (doc): each when it comes near, when a
// link or the outline goes there, or all while Find in file is open.

vi.mock('../utils/highlight', async (orig) => ({
  ...(await orig<typeof import('../utils/highlight')>()),
  highlightLang: () => Promise.resolve(null),
}))

const desktop = vi.hoisted(() => ({ isDesktop: vi.fn(() => false) }))
vi.mock('../utils/desktop', async (orig) => ({
  ...(await orig<typeof import('../utils/desktop')>()),
  isDesktop: desktop.isDesktop,
}))

// One chunk for each heading or paragraph
const TEXT = [
  '# Top',
  'See [the end](#end), [spot](#spot), [note][far] and x[^n].',
  '## Second',
  '<a name="spot"></a>Middle',
  '## End',
  '[Up](#), [first](#top), [gone](#gone), [again](#end)',
  '[far]: https://example.com/far',
  '[^n]: The note',
].join('\n\n')
const doc = splitMarkdown(TEXT, 1, 1)
const END = doc.chunks.findIndex((c) => c.text.startsWith('## End'))

let io: { cb: IntersectionObserverCallback; seen: Set<Element> } | undefined
const root = { options: undefined as IntersectionObserverInit | undefined }
const scrollIntoView = vi.fn()

let files = 0
function show(over: Record<string, unknown> = {}) {
  const props = {
    text: TEXT,
    // Its own path: what is kept of another file's heights is not its
    path: `docs/${files++}.md`,
    wrap: false,
    onFollow: vi.fn(),
    notify: vi.fn(),
    doc,
    ...over,
  }
  const ui = (more: Record<string, unknown> = {}) => (
    <ThemeProvider>
      <MarkdownPreview {...props} {...more} />
    </ThemeProvider>
  )
  const view = render(ui())
  return {
    ...props,
    ...view,
    again: (more: Record<string, unknown>) => view.rerender(ui(more)),
  }
}
const box = () => screen.getByTestId('markdown-preview')
const chunks = () =>
  Array.from(box().querySelectorAll<HTMLElement>('[data-chunk]'))
const drawn = () => chunks().flatMap((el, i) => (el.style.height ? [] : [i]))
const near = (...at: number[]) =>
  act(async () => {
    const entries = chunks().map((target, i) => ({
      target,
      isIntersecting: at.includes(i),
    }))
    io?.cb(entries as never, {} as never)
  })

beforeEach(() => {
  scrollIntoView.mockReset()
  Element.prototype.scrollIntoView = scrollIntoView
  vi.stubGlobal('innerHeight', 20)
  vi.stubGlobal('CSS', { supports: () => false })
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      seen = new Set<Element>()
      constructor(
        public cb: IntersectionObserverCallback,
        options: IntersectionObserverInit,
      ) {
        root.options = options
        // The preview's own, not an image's
        if (options.rootMargin?.startsWith('800px')) io = this
      }
      observe(el: Element) {
        this.seen.add(el)
      }
      unobserve(el: Element) {
        this.seen.delete(el)
      }
      disconnect() {
        this.seen.clear()
      }
    },
  )
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('MarkdownPreview in chunks', () => {
  it('draws the first screen, then what comes near, the rest as empty boxes', async () => {
    show()
    expect(drawn()).toEqual([0])
    expect(chunks()[1].style.height).toBe(`${doc.chunks[1].height}px`)
    expect(io?.seen.size).toBe(doc.chunks.length)
    expect(root.options?.root).toBe(box())
    await near()
    expect(drawn()).toEqual([0])
    await near(1, 2)
    expect(drawn()).toEqual([0, 1, 2])
    expect(chunks()[1].style.height).toBe('')
    // With the definitions from the end of the file
    expect(screen.getByRole('link', { name: 'note' })).toHaveAttribute(
      'href',
      'https://example.com/far',
    )
    // Near again: nothing to do
    await near(1)
    expect(drawn()).toEqual([0, 1, 2])
  })

  it('draws everything without IntersectionObserver', () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    show()
    expect(drawn()).toHaveLength(doc.chunks.length)
  })

  it('follows a link to a heading, a named place and a footnote not drawn yet', async () => {
    const { notify } = show()
    await near(1)
    fireEvent.click(screen.getByRole('button', { name: 'the end' }))
    expect(drawn()).toEqual([0, 1, END])
    expect(scrollIntoView.mock.contexts.at(-1)).toHaveTextContent('End')
    fireEvent.click(screen.getByRole('button', { name: 'spot' }))
    expect(scrollIntoView.mock.contexts.at(-1)).toHaveAttribute(
      'data-name',
      'user-content-spot',
    )
    fireEvent.click(screen.getByRole('button', { name: '1' }))
    expect(scrollIntoView.mock.contexts.at(-1)).toHaveTextContent('The note')
    await near(END + 1)
    box().scrollTop = 50
    fireEvent.click(screen.getByRole('button', { name: 'gone' }))
    expect(notify).toHaveBeenCalledWith('Heading not found')
  })

  it('opens at the anchor of a link from another file', () => {
    show({ anchor: 'end' })
    expect(drawn()).toEqual([END])
    expect(scrollIntoView.mock.contexts.at(-1)).toHaveTextContent('End')
  })

  it('opens an anchor it does not have at the top, saying so', () => {
    const { notify } = show({ anchor: 'nowhere' })
    expect(drawn()).toEqual([0])
    expect(notify).toHaveBeenCalledWith('Heading not found')
  })

  it('goes back to the top for a link to the file itself', async () => {
    const { path } = show({ text: TEXT })
    const self = splitMarkdown(`[me](${path.slice(5)})`, 1, 1)
    show({ path, doc: self })
    const last = screen.getAllByTestId('markdown-preview')[1]
    last.scrollTop = 40
    fireEvent.click(within(last).getByRole('button', { name: 'me' }))
    expect(last.scrollTop).toBe(0)
  })

  it('starts where it was left, with the heights its chunks had', () => {
    const rect = vi
      .spyOn(Element.prototype, 'getBoundingClientRect')
      .mockImplementation(() => new DOMRect(0, 0, 10, 100))
    const first = show()
    first.unmount()
    const again = show({ path: first.path, scrollTop: 250 })
    expect(drawn()).toEqual([2])
    expect(box().scrollTop).toBe(250)
    expect(chunks()[0].style.height).toBe('100px')
    // Gone while hidden: the heights kept before stay
    rect.mockImplementation(() => new DOMRect())
    again.unmount()
    show({ path: first.path })
    expect(chunks()[1].style.height).toBe('100px')
  })

  it('keeps the heights of the last files only', () => {
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(
      () => new DOMRect(0, 0, 10, 100),
    )
    const first = show()
    first.unmount()
    for (let i = 0; i < 20; i++) show().unmount()
    show({ path: first.path })
    expect(chunks()[1].style.height).toBe(`${doc.chunks[1].height}px`)
  })

  // Chunk 0 is drawn 30px taller than its box and above the visible part
  const measure = () =>
    vi
      .spyOn(Element.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: Element) {
        const i = Number(this.getAttribute('data-chunk') ?? -1)
        if (i < 0) return new DOMRect(0, 500, 10, 10)
        return i === 0
          ? new DOMRect(0, 0, 10, doc.chunks[0].height + 30)
          : new DOMRect(0, 600, 10, 40)
      })

  it('keeps what is read in place when one above it is drawn', async () => {
    show({ anchor: 'end' })
    measure()
    box().scrollTop = 200
    await near(0, 1)
    expect(drawn()).toEqual([0, 1, END])
    expect(box().scrollTop).toBe(230)
  })

  it('leaves that to a browser with scroll anchoring', async () => {
    vi.stubGlobal('CSS', { supports: () => true })
    show({ anchor: 'end' })
    measure()
    box().scrollTop = 200
    await near(0)
    expect(box().scrollTop).toBe(200)
  })

  it('stays at a heading picked while chunks around it are drawn, until find opens', () => {
    let resized = () => {}
    const disconnect = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private cb: (entries: unknown[]) => void) {}
        observe(el: Element) {
          if (el.className.includes('md-styled')) resized = () => this.cb([])
          else this.cb([{ contentRect: { width: 1000 } }])
        }
        disconnect = disconnect
      },
    )
    const view = show()
    const nav = screen.getByRole('navigation', { name: 'Outline' })
    expect(
      within(nav)
        .getAllByRole('button')
        .map((b) => b.textContent),
    ).toEqual(['Top', 'Second', 'End', 'Footnotes'])
    fireEvent.click(within(nav).getByRole('button', { name: 'End' }))
    expect(drawn()).toEqual([0, END])
    scrollIntoView.mockClear()
    resized()
    expect(scrollIntoView.mock.contexts.at(-1)).toHaveTextContent('End')
    disconnect.mockClear()
    view.again({ finding: true })
    expect(disconnect).toHaveBeenCalled()
  })

  it('marks the heading read by where its empty box is', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private cb: (entries: unknown[]) => void) {}
        observe() {
          this.cb([{ contentRect: { width: 1000 } }])
        }
        disconnect() {}
      },
    )
    show()
    // The chunk of "Second" is above the top, that of "End" across it, the
    // footnotes below
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(
      function (this: Element) {
        const i = Number(this.getAttribute('data-chunk') ?? -1)
        if (i < 0) return new DOMRect(0, 0, 10, 10)
        if (i === END) return new DOMRect(0, -50, 10, 100)
        return new DOMRect(0, i < END ? -200 : 300, 10, 100)
      },
    )
    fireEvent.scroll(box())
    const nav = screen.getByRole('navigation', { name: 'Outline' })
    await vi.waitFor(() =>
      expect(
        within(nav).getByRole('button', { name: 'Second' }),
      ).toHaveAttribute('aria-current', 'location'),
    )
  })

  it('draws the rest while find is open, saying so', async () => {
    vi.useFakeTimers()
    const view = show()
    expect(screen.queryByRole('status')).toBeNull()
    view.again({ finding: true })
    expect(screen.getByRole('status')).toHaveTextContent(
      'Find is still reading the rest of this file',
    )
    // A few at a time
    await act(async () => vi.advanceTimersByTime(1))
    expect(drawn()).toEqual([0, 1, 2, 3, 4])
    // Closed: no more
    view.again({ finding: false })
    await act(async () => vi.advanceTimersByTime(50))
    expect(drawn()).toEqual([0, 1, 2, 3, 4])
    view.again({ finding: true })
    for (let i = 0; i < doc.chunks.length; i++)
      await act(async () => vi.advanceTimersByTime(1))
    expect(drawn()).toHaveLength(doc.chunks.length)
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('lists headings of every kind with the ids of the whole file', () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const text = [
      '# Same',
      '# Same ##',
      '## Code `a_b` [link](/u)',
      '## *Emphasis* & more',
      '## ![pic](x.png) Pic',
      '#',
      '<h2 id="own">Tag <b>x</b></h2>',
      '<h3><script>1</script></h3>',
      '- <h4 class="x">In item</h4>',
      'Two\n---',
      // A definition over two lines and a rule, not a heading
      '[x\ny]: /u\n---',
      '## Noted[^n]',
      `## ${'Long '.repeat(110)}end`,
      '[^n]: N',
    ].join('\n\n')
    const ids = () =>
      Array.from(box().querySelectorAll('h1, h2, h3, h4'), (h) => h.id)
    const onOutline = vi.fn()
    const chunked = show({ text, doc: splitMarkdown(text, 1, 1), onOutline })
    const got = ids()
    const listed = onOutline.mock.lastCall?.[0].count
    chunked.unmount()
    show({ text, doc: undefined, onOutline })
    expect(got).toEqual(ids())
    expect(listed).toBe(onOutline.mock.lastCall?.[0].count)
  })

  it('closes the gap between two parts of one list', () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const text = '- a\n- b\n\nend'
    show({ text, doc: splitMarkdown(text, 1, 1) })
    const [first, second, last] = chunks()
    expect(first).toHaveClass('[&>ul:last-child]:mb-0')
    expect(second).toHaveClass('[&>ul:first-child]:mt-0')
    expect(second).not.toHaveClass('[&>ul:last-child]:mb-0')
    expect(last).not.toHaveClass('[&>ul:first-child]:mt-0')
  })

  // MAX_DRAWN + 10 chunks, each 100px tall once drawn, 50px of it in boxes
  const LONG = Array.from({ length: MAX_DRAWN + 10 }, (_, i) =>
    i === 3 ? '<details>\n\nchunk 3\n\n</details>' : `chunk ${i}`,
  )
  const long = (parts = LONG) => {
    const text = parts.join('\n\n')
    return { text, doc: splitMarkdown(text, 1, 1) }
  }
  const sized = (height = 100) =>
    vi
      .spyOn(Element.prototype, 'getBoundingClientRect')
      .mockImplementation(() => new DOMRect(0, 0, 10, height))
  const readTo = async (to: number) => {
    for (let i = 0; i <= to; i++) await near(i)
  }

  it('empties the chunks furthest from what is read, as tall as they were', async () => {
    sized()
    show(long())
    await readTo(MAX_DRAWN - 1)
    expect(drawn()).toHaveLength(MAX_DRAWN)
    await near(MAX_DRAWN, MAX_DRAWN + 1)
    expect(drawn()).toHaveLength(MAX_DRAWN)
    expect(drawn()[0]).toBe(2)
    expect(chunks()[0].style.height).toBe('100px')
    // Back up: drawn again, those at the other end emptied
    await near(0)
    expect(drawn()).toContain(0)
    expect(drawn()).not.toContain(MAX_DRAWN + 1)
    expect(chunks()[0]).toHaveTextContent('chunk 0')
  })

  it('leaves a far chunk with an open disclosure, the focus or selected text', async () => {
    const { container } = render(<span>elsewhere</span>)
    sized()
    show(long(LONG.map((t, i) => (i === 1 ? '[link](#x)' : t))))
    await readTo(MAX_DRAWN - 1)
    ;(chunks()[3].querySelector('details') as HTMLDetailsElement).open = true
    screen.getByRole('button', { name: 'link' }).focus()
    const selection = window.getSelection() as Selection
    selection.selectAllChildren(chunks()[2])
    await near(MAX_DRAWN + 5, MAX_DRAWN + 4)
    expect(drawn().slice(0, 4)).toEqual([1, 2, 3, 4])
    // Only a caret, or text elsewhere, holds nothing
    selection.collapse(chunks()[2], 0)
    await near(MAX_DRAWN + 6)
    selection.selectAllChildren(container)
    await near(MAX_DRAWN + 6)
    expect(drawn().slice(0, 2)).toEqual([1, 3])
    selection.removeAllRanges()
  })

  it('empties none while not laid out, nor while find is open', async () => {
    const rect = sized(0)
    const view = show(long())
    await readTo(MAX_DRAWN + 4)
    expect(drawn()).toHaveLength(MAX_DRAWN + 5)
    // Hidden: nothing is near
    await near()
    expect(drawn()).toHaveLength(MAX_DRAWN + 5)
    rect.mockImplementation(() => new DOMRect(0, 0, 10, 100))
    view.again({ finding: true })
    await near(MAX_DRAWN + 5)
    expect(drawn().length).toBeGreaterThan(MAX_DRAWN)
    // Closed: only the last ones read stay
    await act(async () => view.again({ finding: false }))
    expect(drawn()).toHaveLength(MAX_DRAWN)
    expect(drawn()).toContain(MAX_DRAWN + 5)
  })

  it('draws again only what is near when the file changes, where it moved to', async () => {
    sized()
    const view = show(long())
    await readTo(20)
    await near(20, 21)
    // Two parts more at the top, one changed, the same part twice
    const next = ['new', 'newer', ...LONG]
    next[22] = 'changed'
    next[30] = next[31]
    view.again(long(next))
    expect(drawn()).toEqual([20, 23])
    // What did not change is as tall as it was
    expect(chunks()[5].style.height).toBe('100px')
    expect(chunks()[0].style.height).not.toBe('100px')
    await near(22, 23)
    expect(chunks()[22]).toHaveTextContent('changed')
    // Changed further down only, with a chunk of the file before on its way
    await act(async () => {
      io?.cb(
        [{ target: chunks()[40], isIntersecting: true }] as never,
        {} as never,
      )
      view.again(long([...next, 'last']))
    })
    expect(drawn()).toEqual(expect.arrayContaining([22, 23]))
    // Shorter than where it was read
    view.again(long(['one', 'two']))
    await near(1)
    expect(drawn()).toContain(1)
    expect(chunks()).toHaveLength(2)
  })

  it('still offers the images of other hosts once their chunk is empty again', async () => {
    desktop.isDesktop.mockReturnValue(true)
    sized()
    const offer = () =>
      screen.queryByRole('button', { name: 'Show images from other hosts' })
    show(
      long(LONG.map((t, i) => (i === 1 ? '![](https://h.example/a.png)' : t))),
    )
    await near(0)
    expect(offer()).toBeNull()
    await readTo(MAX_DRAWN + 5)
    expect(drawn()).not.toContain(1)
    expect(offer()).toBeVisible()
    desktop.isDesktop.mockReturnValue(false)
  })

  it('takes a file read again, cut otherwise', async () => {
    const view = show()
    const next = 'New\n\n# Other'
    view.again({ text: next, doc: splitMarkdown(next, 1, 1) })
    expect(chunks()).toHaveLength(2)
    expect(chunks()[0]).toHaveTextContent('New')
    // Small now: whole
    view.again({ text: '# Small', doc: undefined })
    expect(chunks()).toHaveLength(0)
    expect(screen.getByRole('heading', { name: 'Small' })).toBeVisible()
    // Large again: nothing it draws was near before
    view.again({ text: next, doc: splitMarkdown(next, 1, 1) })
    await near(1)
    expect(chunks()[1]).toHaveTextContent('Other')
  })
})
