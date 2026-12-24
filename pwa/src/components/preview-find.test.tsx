import { act, fireEvent, render, screen } from '@testing-library/react'
import { createRef, useRef } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { FIND_CURRENT, FIND_HIGHLIGHT } from '../hooks/use-find-highlights'
import { TEXT_FIND_DEBOUNCE } from '../hooks/use-text-find'
import {
  PreviewFind,
  type PreviewFindHandle,
  REINDEX_DEBOUNCE,
  scrollToRange,
  TextPreviewFind,
} from './preview-find'

const mockScroll = vi.fn()
vi.mock('../utils/scroll-within', () => ({
  scrollWithin: (...a: unknown[]) => mockScroll(...a),
}))

class FakeHighlight extends Set<Range> {}
let registry: Map<string, FakeHighlight>

const painted = (name = FIND_HIGHLIGHT) =>
  [...(registry.get(name) ?? [])].map((r) => r.toString())

function Viewer({
  html,
  onClose,
  handle,
}: {
  html: string
  onClose: () => void
  handle?: React.Ref<PreviewFindHandle>
}) {
  const scope = useRef<HTMLDivElement>(null)
  return (
    <div ref={scope}>
      <PreviewFind scope={scope} onClose={onClose} ref={handle} />
      <div
        data-preview-find-root=""
        data-testid="root"
        // biome-ignore lint/security/noDangerouslySetInnerHtml: test markup
        dangerouslySetInnerHTML={{ __html: html }}
      />
    </div>
  )
}

const box = () => screen.getByRole('textbox', { name: 'Find' })
const type = (q: string) => {
  fireEvent.change(box(), { target: { value: q } })
  act(() => vi.advanceTimersByTime(TEXT_FIND_DEBOUNCE))
}
const status = () =>
  (document.querySelector('[aria-live]') as HTMLElement).textContent

describe('PreviewFind', () => {
  beforeEach(() => {
    registry = new Map()
    vi.stubGlobal('Highlight', FakeHighlight)
    vi.stubGlobal('CSS', { highlights: registry })
    vi.useFakeTimers()
    mockScroll.mockReset()
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('finds in the text, paints every match and the current one, and steps through them', () => {
    const html =
      '<p>One <strong>beta</strong> here</p><p>beta again</p><pre><code>x = beta</code></pre>'
    render(<Viewer html={html} onClose={vi.fn()} />)
    expect(box()).toHaveFocus()
    type('beta')
    expect(status()).toBe('1 of 3')
    expect(painted()).toEqual(['beta', 'beta', 'beta'])
    const first = registry.get(FIND_CURRENT)?.values().next().value as Range
    expect(first.startContainer.parentElement?.tagName).toBe('STRONG')
    expect(mockScroll).toHaveBeenCalledTimes(1)
    expect(mockScroll.mock.calls[0][0]).toBe(screen.getByTestId('root'))
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(status()).toBe('2 of 3')
    fireEvent.keyDown(box(), { key: 'Enter', shiftKey: true })
    fireEvent.keyDown(box(), { key: 'Enter', shiftKey: true })
    expect(status()).toBe('3 of 3')
    const now = registry.get(FIND_CURRENT)?.values().next().value as Range
    expect(now.startContainer.parentElement?.tagName).toBe('CODE')
    expect(mockScroll).toHaveBeenCalledTimes(4)
  })

  it('matches case and a regex when asked, and tells an invalid one', () => {
    render(<Viewer html="<p>Beta beta</p>" onClose={vi.fn()} />)
    type('Beta')
    expect(status()).toBe('1 of 2')
    fireEvent.click(screen.getByRole('button', { name: 'Match case' }))
    act(() => vi.advanceTimersByTime(TEXT_FIND_DEBOUNCE))
    expect(status()).toBe('1 of 1')
    expect(
      screen.queryByRole('button', { name: 'Whole cell' }),
    ).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Regular expression' }))
    type('(')
    expect(status()).toBe('Invalid pattern')
  })

  it('opens the closed disclosures a match is in, marked as opened by find', () => {
    const html =
      '<details open id="a"><details id="b"><p>beta</p></details></details>'
    render(<Viewer html={html} onClose={vi.fn()} />)
    type('beta')
    const [a, b] = ['a', 'b'].map(
      (id) => document.getElementById(id) as HTMLDetailsElement,
    )
    expect(a.open && b.open).toBe(true)
    expect(a).not.toHaveAttribute('data-find-opened')
    expect(b).toHaveAttribute('data-find-opened')
  })

  it('finds again when the page changes, keeping the current match', async () => {
    render(<Viewer html="<p>a beta</p><p>b beta</p>" onClose={vi.fn()} />)
    type('beta')
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(status()).toBe('2 of 2')
    const calls = mockScroll.mock.calls.length
    const root = screen.getByTestId('root')
    const p = document.createElement('p')
    p.textContent = 'beta first'
    // The observer is told in a microtask
    await act(async () => {
      root.prepend(p)
    })
    act(() => vi.advanceTimersByTime(REINDEX_DEBOUNCE))
    // The same match, now the third; not scrolled to again
    expect(status()).toBe('3 of 3')
    expect(mockScroll.mock.calls.length).toBe(calls)
    // A change that leaves the text as it was keeps the same reading
    await act(async () => {
      root.append(document.createElement('span'))
    })
    act(() => vi.advanceTimersByTime(REINDEX_DEBOUNCE))
    expect(status()).toBe('3 of 3')
    // Its own text changing (the status) reads nothing again
    type('bet')
    expect(status()).toBe('1 of 3')
  })

  it('keeps the current match when the page changes while a regex runs in its worker', async () => {
    const workers: {
      pending: unknown[]
      onmessage?: (e: MessageEvent) => void
    }[] = []
    class FakeWorker {
      pending: unknown[] = []
      onmessage?: (e: MessageEvent) => void
      constructor() {
        workers.push(this)
      }
      postMessage(req: unknown) {
        this.pending.push(req)
      }
      terminate() {}
    }
    vi.stubGlobal('Worker', FakeWorker)
    const { handleTextFind } = await import('../utils/text-find-worker')
    const flush = () =>
      act(async () => {
        for (const w of workers)
          for (const req of w.pending.splice(0)) {
            const [data] = handleTextFind(req as never)
            w.onmessage?.(new MessageEvent('message', { data }))
          }
      })
    render(<Viewer html="<p>a beta</p><p>b beta</p>" onClose={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Regular expression' }))
    type('beta')
    await flush()
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(status()).toBe('2 of 2')
    const p = document.createElement('p')
    p.textContent = 'beta first'
    await act(async () => {
      screen.getByTestId('root').prepend(p)
    })
    act(() => vi.advanceTimersByTime(REINDEX_DEBOUNCE))
    await flush()
    expect(status()).toBe('3 of 3')
  })

  it('Escape closes, clears the paint and gives the focus back', () => {
    const opener = document.createElement('button')
    document.body.append(opener)
    opener.focus()
    const onClose = vi.fn()
    render(<Viewer html="<p>beta</p>" onClose={onClose} />)
    type('beta')
    expect(painted()).toEqual(['beta'])
    fireEvent.keyDown(box(), { key: 'Escape' })
    expect(onClose).toHaveBeenCalled()
    expect(registry.has(FIND_HIGHLIGHT)).toBe(false)
    expect(opener).toHaveFocus()
    opener.remove()
  })

  it('with nothing focused before, leaves the box as it closes', () => {
    render(<Viewer html="<p>beta</p>" onClose={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Close find' }))
    expect(box()).not.toHaveFocus()
  })

  it('is driven by the viewer: focus, and F3 steps', () => {
    const handle = createRef<PreviewFindHandle>()
    render(<Viewer html="<p>beta beta</p>" onClose={vi.fn()} handle={handle} />)
    type('beta')
    act(() => handle.current?.step(1))
    expect(status()).toBe('2 of 2')
    ;(document.activeElement as HTMLElement).blur()
    act(() => handle.current?.focus())
    expect(box()).toHaveFocus()
  })

  it('finds nothing where the preview is not there yet', () => {
    const empty = document.createElement('div')
    const view = render(
      <PreviewFind scope={{ current: empty }} onClose={vi.fn()} />,
    )
    type('beta')
    expect(status()).toBe('No matches')
    view.unmount()
    // Nor with no viewer at all
    render(<PreviewFind scope={{ current: null }} onClose={vi.fn()} />)
    type('beta')
    expect(status()).toBe('No matches')
    // No matches: a step goes nowhere
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(status()).toBe('No matches')
  })
})

describe('TextPreviewFind', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('gives the view the matches and the current one, and nothing once closed', () => {
    const onFind = vi.fn()
    const onClose = vi.fn()
    const view = render(
      <TextPreviewFind
        text={'a beta\nbeta'}
        onFind={onFind}
        onClose={onClose}
      />,
    )
    expect(box()).toHaveFocus()
    type('beta')
    expect(onFind).toHaveBeenLastCalledWith({
      ranges: Int32Array.from([2, 6, 7, 11]),
      current: 0,
      moved: expect.any(Number),
    })
    const { moved } = onFind.mock.lastCall?.[0] ?? {}
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(onFind).toHaveBeenLastCalledWith(
      expect.objectContaining({ current: 1, moved: moved + 1 }),
    )
    fireEvent.keyDown(box(), { key: 'Escape' })
    expect(onClose).toHaveBeenCalled()
    view.unmount()
    expect(onFind).toHaveBeenLastCalledWith(undefined)
  })
})

describe('scrollToRange', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })
  // The match "beta" in the paragraph of html
  function match(html: string) {
    document.body.innerHTML = html
    const p = document.querySelector('p') as HTMLElement
    const range = document.createRange()
    range.selectNodeContents(p.firstChild as Text)
    mockScroll.mockReset()
    return { p, range, root: document.getElementById('root') as HTMLElement }
  }

  it('opens the disclosures the match is in, and centres the match in its scroll box', () => {
    const { range, root } = match(
      '<div id="root"><details><summary>s</summary><p>beta</p></details></div>',
    )
    range.getClientRects = () => [{}] as unknown as DOMRectList
    scrollToRange(range, root)
    expect(document.querySelector('details')?.open).toBe(true)
    expect(mockScroll.mock.calls).toEqual([[root, range, 'center']])
  })

  it('centres the element of a match that does not show', () => {
    const { p, range, root } = match('<div id="root"><p> </p></div>')
    range.getClientRects = () => [] as unknown as DOMRectList
    scrollToRange(range, root)
    expect(mockScroll.mock.calls).toEqual([[root, p, 'center']])
  })

  it('does nothing for a range in no element', () => {
    mockScroll.mockReset()
    const none = document.createRange()
    none.setStart(document, 0)
    scrollToRange(none, document.body)
    expect(mockScroll).not.toHaveBeenCalled()
  })
})
