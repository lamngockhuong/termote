import { act, fireEvent, render, screen } from '@testing-library/react'
import { createRef, useRef } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import { FIND_CURRENT, FIND_HIGHLIGHT } from '../hooks/use-find-highlights'
import { TEXT_FIND_DEBOUNCE } from '../hooks/use-text-find'
import { splitMarkdown } from '../utils/markdown-chunks'
import { chunkText } from '../utils/markdown-text'
import type { MarkdownTextRequest } from '../utils/markdown-text-worker'
import type { TextFindRequest } from '../utils/text-find-worker'
import { type ChunksHandle, MarkdownChunkFind } from './markdown-chunk-find'
import { MAX_DRAWN } from './markdown-chunks'
import MarkdownPreview from './markdown-preview'
import type { PreviewFindHandle } from './preview-find'

// Find in a Markdown file drawn in chunks: over the real preview, its
// workers answering what the real ones do when told to.

vi.mock('../utils/highlight', async (orig) => ({
  ...(await orig<typeof import('../utils/highlight')>()),
  highlightLang: () => Promise.resolve(null),
}))

class FakeWorker {
  static texts: FakeWorker[] = []
  static finds: FakeWorker[] = []
  onmessage?: (e: MessageEvent) => void
  onerror?: () => void
  pending: { id: number; req: MarkdownTextRequest }[] = []
  searches: TextFindRequest[] = []
  terminated = false
  constructor(readonly url: URL) {
    const text = String(url).includes('markdown-text')
    ;(text ? FakeWorker.texts : FakeWorker.finds).push(this)
  }
  postMessage(msg: unknown) {
    if ('req' in (msg as object)) this.pending.push(msg as never)
    else this.searches.push(msg as never)
  }
  terminate() {
    this.terminated = true
  }
  say(data: unknown) {
    return act(async () => this.onmessage?.({ data } as MessageEvent))
  }
}
// The text worker loads, and answers its next n requests (the file is one,
// then four chunks each)
const reader = () => FakeWorker.texts[FakeWorker.texts.length - 1]
let file: Extract<MarkdownTextRequest, { doc: unknown }>
const answer = (req: MarkdownTextRequest) => {
  if ('chunks' in req)
    return req.chunks.map((i) => chunkText(file.doc, i, file.opts))
  file = req
  return []
}
const readMore = async (n = 1) => {
  for (let i = 0; i < n; i++) {
    const msg = reader().pending.shift()
    if (!msg) return
    await reader().say({ id: msg.id, reply: answer(msg.req) })
    vi.advanceTimersByTime(300)
  }
}
const readAll = async () => {
  await reader().say({ ready: true })
  await readMore(1000)
}
// The search worker (a regex) answers its last request
const search = async () => {
  const { handleTextFind } = await import('../utils/text-find-worker')
  const w = FakeWorker.finds[FakeWorker.finds.length - 1]
  const req = w.searches.pop()
  if (req) await w.say(handleTextFind(req)[0])
}

class FakeHighlight extends Set<Range> {}
let registry: Map<string, FakeHighlight>
const painted = (name = FIND_HIGHLIGHT) =>
  [...(registry.get(name) ?? [])].map((r) => r.toString())
const currentIn = () =>
  [...(registry.get(FIND_CURRENT) ?? [])][0]?.startContainer.parentElement

let io: { cb: IntersectionObserverCallback } | undefined
let resized: (() => void)[] = []
const mockScroll = vi.fn()
vi.mock('../utils/scroll-within', () => ({
  scrollWithin: (...a: unknown[]) => mockScroll(...a),
}))
// What the preview was scrolled to: an element (these ranges have no box)
const scrolledTo = () => mockScroll.mock.calls.map(([, el]) => el)

let files = 0
function Viewer({
  text,
  path,
  finding = true,
  preview = true,
  handle,
  onClose = () => {},
}: {
  text: string
  path: string
  finding?: boolean
  preview?: boolean
  handle?: React.Ref<PreviewFindHandle>
  onClose?: () => void
}) {
  const scope = useRef<HTMLDivElement>(null)
  const chunks = useRef<ChunksHandle>(null)
  const doc = docOf(text)
  return (
    <ThemeProvider>
      <div ref={scope}>
        {finding && (
          <MarkdownChunkFind
            ref={handle}
            scope={scope}
            doc={doc}
            text={text}
            path={path}
            images
            chunks={chunks}
            onClose={onClose}
          />
        )}
        {preview && (
          <MarkdownPreview
            text={text}
            path={path}
            wrap={false}
            onFollow={() => {}}
            notify={() => {}}
            doc={doc}
            images={IMAGES}
            finding={finding}
            chunks={chunks}
          />
        )}
      </div>
    </ThemeProvider>
  )
}
const IMAGES = { paneId: '1', root: undefined }
const docs = new Map<string, ReturnType<typeof splitMarkdown>>()
function docOf(text: string) {
  const doc = docs.get(text) ?? splitMarkdown(text, 1, 1)
  docs.set(text, doc)
  return doc
}

function show(text: string, props: Partial<Parameters<typeof Viewer>[0]> = {}) {
  const path = `f${files++}.md`
  const ui = (more: Partial<Parameters<typeof Viewer>[0]> = {}) => (
    <Viewer text={text} path={path} {...props} {...more} />
  )
  const view = render(ui())
  return { ...view, again: (more: object) => view.rerender(ui(more)) }
}
const box = () => screen.getByRole('textbox', { name: 'Find' })
const type = async (q: string) => {
  fireEvent.change(box(), { target: { value: q } })
  await act(async () => vi.advanceTimersByTime(TEXT_FIND_DEBOUNCE))
}
const status = () =>
  (document.querySelector('[aria-live]') as HTMLElement).textContent
const chunkEls = () =>
  Array.from(document.querySelectorAll<HTMLElement>('[data-chunk]'))
const drawn = () => chunkEls().flatMap((el, i) => (el.style.height ? [] : [i]))
const near = (...at: number[]) =>
  act(async () => {
    io?.cb(
      chunkEls().map((target, i) => ({
        target,
        isIntersecting: at.includes(i),
      })) as never,
      {} as never,
    )
  })
const frame = () => act(async () => vi.advanceTimersByTime(20))
const parts = (n: number, over: Record<number, string> = {}) =>
  Array.from({ length: n }, (_, i) => over[i] ?? `part ${i}.`).join('\n\n')

beforeEach(() => {
  registry = new Map()
  FakeWorker.texts = []
  FakeWorker.finds = []
  resized = []
  vi.stubGlobal('Worker', FakeWorker)
  vi.stubGlobal('Highlight', FakeHighlight)
  vi.stubGlobal('CSS', { highlights: registry, supports: () => true })
  vi.stubGlobal('innerHeight', 20)
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(
        public cb: IntersectionObserverCallback,
        options: IntersectionObserverInit,
      ) {
        if (options.rootMargin?.startsWith('800px')) io = this
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private cb: (entries: unknown[]) => void) {}
      observe(el: Element) {
        if (el.className.includes('md-styled')) resized.push(() => this.cb([]))
      }
      disconnect() {
        resized = []
      }
    },
  )
  // A chunk drawn or not has a height, or none is emptied
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(
    function (this: Element) {
      const i = Number(this.getAttribute('data-chunk') ?? 0)
      return new DOMRect(0, i * 100, 10, 100)
    },
  )
  vi.useFakeTimers()
  mockScroll.mockReset()
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('MarkdownChunkFind', () => {
  it('finds a match of a chunk not drawn, drawing that one only', async () => {
    show(parts(60, { 50: 'the **nee**dle' }))
    await readAll()
    expect(status()).toBe('')
    await type('needle')
    expect(status()).toBe('1 of 1')
    expect(drawn()).toEqual([0, 50])
    expect(painted()).toEqual(['needle'])
    expect(currentIn()?.tagName).toBe('STRONG')
    expect(scrolledTo().at(-1)).toBe(currentIn())
    expect(chunkEls()[50].contains(currentIn() as Element)).toBe(true)
  })

  it('says it is searching until the whole file is, with what it has', async () => {
    show(parts(20, { 1: 'one hit', 9: 'two hits', 10: 'no' }))
    await type('hit')
    expect(status()).toBe('Searching…')
    await reader().say({ ready: true })
    await readMore(2)
    expect(status()).toBe('1 of 1, searching…')
    const calls = mockScroll.mock.calls.length
    await readMore(2)
    expect(status()).toBe('1 of 2, searching…')
    // The current one stays, nothing scrolls
    expect(mockScroll).toHaveBeenCalledTimes(calls)
    await readMore(9)
    expect(status()).toBe('1 of 2')
    await type('nothing')
    expect(status()).toBe('No matches')
  })

  it('goes to the first match once it is read, and never says none before', async () => {
    show(parts(20, { 18: 'late' }))
    await reader().say({ ready: true })
    await readMore(2)
    await type('late')
    expect(status()).toBe('Searching…')
    expect(mockScroll).not.toHaveBeenCalled()
    await readMore(9)
    expect(status()).toBe('1 of 1')
    expect(drawn()).toContain(18)
    expect(mockScroll).toHaveBeenCalled()
  })

  it('keeps the matches found while a longer text is searched', async () => {
    show(parts(12, { 0: 'x1', 5: 'x2', 11: 'x3' }))
    await reader().say({ ready: true })
    await readMore(2)
    fireEvent.click(screen.getByRole('button', { name: 'Regular expression' }))
    await type('x\\d')
    expect(status()).toBe('Searching…')
    await search()
    expect(status()).toBe('1 of 1, searching…')
    // More is read, and searched once that search is done
    await readMore(1)
    expect(status()).toBe('1 of 1, searching…')
    await readMore(1)
    await search()
    await search()
    expect(status()).toBe('1 of 3')
    expect(painted()).toEqual(['x1'])
  })

  it('steps through chunks near and far, back to one emptied since', async () => {
    const ref = createRef<PreviewFindHandle>()
    const n = MAX_DRAWN + 30
    show(
      parts(n, Object.fromEntries([...Array(n)].map((_, i) => [i, 'hit']))),
      {
        handle: ref,
      },
    )
    await readAll()
    await type('hit')
    expect(status()).toBe(`1 of ${n}`)
    for (let i = 1; i < n; i++) {
      await act(async () => ref.current?.step(1))
      expect(drawn().length).toBeLessThanOrEqual(MAX_DRAWN)
      expect(chunkEls()[i].contains(currentIn() as Element)).toBe(true)
    }
    expect(drawn()).not.toContain(0)
    // Round to the first, then back to the last
    fireEvent.keyDown(box(), { key: 'Enter' })
    await frame()
    expect(status()).toBe(`1 of ${n}`)
    expect(chunkEls()[0].contains(currentIn() as Element)).toBe(true)
    fireEvent.keyDown(box(), { key: 'Enter', shiftKey: true })
    await frame()
    expect(chunkEls()[n - 1].contains(currentIn() as Element)).toBe(true)
  })

  it('draws the chunk of the only match again once it is emptied', async () => {
    show(parts(MAX_DRAWN + 20, { 0: 'only' }))
    await readAll()
    await type('only')
    for (let i = 0; i < MAX_DRAWN + 10; i++) await near(i)
    expect(drawn()).not.toContain(0)
    await frame()
    expect(painted(FIND_CURRENT)).toEqual([])
    fireEvent.keyDown(box(), { key: 'Enter' })
    await frame()
    expect(drawn()).toContain(0)
    expect(painted(FIND_CURRENT)).toEqual(['only'])
  })

  it('opens a closed disclosure, which does not keep its chunk drawn', async () => {
    const closed = '<details><summary>S</summary>\n\ninside\n\n</details>'
    show(parts(MAX_DRAWN + 20, { 2: closed }))
    await readAll()
    await type('inside')
    const details = chunkEls()[2].querySelector('details')
    expect(details?.open).toBe(true)
    for (let i = 0; i < MAX_DRAWN + 10; i++) await near(i)
    expect(drawn()).not.toContain(2)
  })

  it('finds in the front matter, and paints what is drawn as it changes', async () => {
    show(`---\ntag: 1\n---\n${parts(8, { 0: 'tag', 3: 'a tag' })}`)
    await readAll()
    await type('tag')
    expect(status()).toBe('1 of 3')
    expect(currentIn()?.closest('[data-find-part="front"]')).not.toBeNull()
    expect(painted()).toEqual(['tag', 'tag'])
    await near(3)
    await frame()
    expect(painted()).toHaveLength(3)
    // The text of the page changes under it
    const text = chunkEls()[3].querySelector('p')?.firstChild as Text
    await act(async () => {
      text.data = 'now a tag'
      chunkEls()[3].append('!')
    })
    await frame()
    expect(painted()).toEqual(['tag', 'tag', 'tag'])
    // The bar's own changes paint nothing again
    const ranges = () => [...(registry.get(FIND_HIGHLIGHT) ?? [])]
    const before = ranges()
    await act(async () => box().parentElement?.append('!'))
    await frame()
    expect(ranges()[0]).toBe(before[0])
  })

  it('stays at the match while what is around it is drawn', async () => {
    show(parts(9, { 7: 'spot' }))
    await readAll()
    await type('spot')
    mockScroll.mockClear()
    act(() => {
      for (const cb of [...resized]) cb()
    })
    expect(scrolledTo()).toEqual([currentIn()])
    // Another query without a match: nowhere to stay
    await type('gone')
    act(() => {
      for (const cb of [...resized]) cb()
    })
    expect(mockScroll).toHaveBeenCalledTimes(1)
  })

  it('keeps the current match when the file changes', async () => {
    const view = show(parts(9, { 2: 'hit a', 6: 'hit b' }))
    await readAll()
    await type('hit')
    fireEvent.keyDown(box(), { key: 'Enter' })
    await frame()
    expect(status()).toBe('2 of 2')
    mockScroll.mockClear()
    const next = `hit new\n\n${parts(9, { 2: 'hit a', 6: 'hit b' })}`
    view.again({ text: next })
    // Not those of the file before
    await frame()
    expect(painted()).toEqual([])
    expect(status()).toBe('2 of 2, searching…')
    await readMore(9)
    expect(status()).toBe('3 of 3')
    expect(mockScroll).not.toHaveBeenCalled()
  })

  it('takes a changed file with nothing found yet', async () => {
    const view = show(parts(3))
    await readAll()
    view.again({ text: parts(3, { 1: 'other' }) })
    await readMore(9)
    await type('other')
    expect(status()).toBe('1 of 1')
  })

  it('takes a match that runs into the next chunk up to its end', async () => {
    show(parts(4, { 1: 'ab', 2: 'cd ab' }))
    await readAll()
    fireEvent.click(screen.getByRole('button', { name: 'Regular expression' }))
    await type('b\\s+cd|ab')
    await search()
    await near(0, 1, 2)
    await frame()
    // "ab" comes first in chunk 1
    expect(painted()).toEqual(['ab', 'ab'])
    await type('b\\s+c')
    await search()
    await frame()
    expect(status()).toBe('1 of 1')
    expect(painted()).toEqual(['b'])
  })

  it('goes to the chunk of a match its page does not show', async () => {
    show(parts(9, { 7: 'spot' }))
    await readAll()
    await near(0, 7)
    await act(async () => {
      const p = chunkEls()[7].querySelector('p') as Element
      ;(p.firstChild as Text).data = 'else'
    })
    await type('spot')
    expect(scrolledTo()).toEqual([chunkEls()[7]])
    expect(painted(FIND_CURRENT)).toEqual([])
  })

  it('waits for the preview to show', async () => {
    const view = show(parts(9, { 7: 'spot' }), { preview: false })
    await readAll()
    await type('spot')
    expect(status()).toBe('1 of 1')
    expect(mockScroll).not.toHaveBeenCalled()
    view.again({ preview: true })
    await act(async () => {})
    await frame()
    expect(painted(FIND_CURRENT)).toEqual(['spot'])
    expect(mockScroll).toHaveBeenCalled()
  })

  it('says why it could not read the rest', async () => {
    show(parts(9, { 0: 'hit' }))
    await type('hit')
    await act(async () => reader().onerror?.())
    expect(status()).toBe('Search is unavailable')
  })

  it('stops reading and clears what it painted when closed', async () => {
    const onClose = vi.fn()
    const view = show(parts(20, { 0: 'hit' }), { onClose })
    await reader().say({ ready: true })
    await readMore(2)
    await type('hit')
    expect(painted()).toEqual(['hit'])
    fireEvent.keyDown(box(), { key: 'Escape' })
    expect(onClose).toHaveBeenCalled()
    expect(painted()).toEqual([])
    view.again({ finding: false })
    expect(reader().terminated).toBe(true)
  })

  it('paints nothing once gone', async () => {
    const view = show(parts(3, { 0: 'hit' }))
    await readAll()
    await type('hit')
    fireEvent.keyDown(box(), { key: 'Enter' })
    view.unmount()
    await act(async () => {})
    expect(painted()).toEqual([])
  })

  it('leaves out what the page has no part or no text for', async () => {
    const scope = createRef<HTMLDivElement>()
    render(
      <div ref={scope}>
        <MarkdownChunkFind
          scope={scope}
          doc={docOf('hit one\n\nhit two')}
          text="hit one\n\nhit two"
          path="part.md"
          images
          chunks={createRef()}
          onClose={() => {}}
        />
        <div data-preview-find-root="">
          <div data-chunk="0">other</div>
          <div data-chunk="9">hit</div>
        </div>
      </div>,
    )
    await readAll()
    await type('hit')
    expect(status()).toBe('1 of 2')
    expect(painted()).toEqual([])
    mockScroll.mockClear()
    fireEvent.keyDown(box(), { key: 'Enter' })
    await act(async () => {})
    expect(status()).toBe('2 of 2')
    expect(mockScroll).not.toHaveBeenCalled()
  })

  it('does nothing without a viewer', () => {
    render(
      <MarkdownChunkFind
        scope={createRef()}
        doc={docOf('x')}
        text="x"
        path="x.md"
        images={false}
        chunks={createRef()}
        onClose={() => {}}
      />,
    )
    expect(box()).toHaveFocus()
  })
})
