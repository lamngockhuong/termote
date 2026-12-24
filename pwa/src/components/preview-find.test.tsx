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
  let scroll: ReturnType<typeof vi.fn>
  beforeEach(() => {
    registry = new Map()
    vi.stubGlobal('Highlight', FakeHighlight)
    vi.stubGlobal('CSS', { highlights: registry })
    vi.useFakeTimers()
    scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll as never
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
    expect(scroll).toHaveBeenCalledTimes(1)
    fireEvent.keyDown(box(), { key: 'Enter' })
    expect(status()).toBe('2 of 3')
    fireEvent.keyDown(box(), { key: 'Enter', shiftKey: true })
    fireEvent.keyDown(box(), { key: 'Enter', shiftKey: true })
    expect(status()).toBe('3 of 3')
    const now = registry.get(FIND_CURRENT)?.values().next().value as Range
    expect(now.startContainer.parentElement?.tagName).toBe('CODE')
    expect(scroll).toHaveBeenCalledTimes(4)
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
    const calls = scroll.mock.calls.length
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
    expect(scroll.mock.calls.length).toBe(calls)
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
  it('opens the disclosures the match is in, and centres the match in its scroller', () => {
    document.body.innerHTML =
      '<div id="s" style="overflow-y:auto"><details><summary>s</summary><p>hidden beta</p></details></div>'
    const s = document.getElementById('s') as HTMLElement
    const p = document.querySelector('p') as HTMLElement
    p.scrollIntoView = vi.fn()
    const r = document.createRange()
    r.selectNodeContents(p.firstChild as Text)
    r.getBoundingClientRect = () => ({ top: 500, height: 20 }) as DOMRect
    s.getBoundingClientRect = () => ({ top: 0, height: 200 }) as DOMRect
    scrollToRange(r)
    expect(document.querySelector('details')?.open).toBe(true)
    expect(p.scrollIntoView).toHaveBeenCalledWith({
      block: 'center',
      inline: 'nearest',
    })
    expect(s.scrollTop).toBe(410)
    document.body.innerHTML = ''
  })

  it('does nothing for a range in no element', () => {
    const r = document.createRange()
    r.setStart(document, 0)
    expect(() => scrollToRange(r)).not.toThrow()
  })
})
