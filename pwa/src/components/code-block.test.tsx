import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import { FIND_CURRENT, FIND_HIGHLIGHT } from '../hooks/use-find-highlights'
import type { FileBlame } from '../hooks/use-mux-api'
import { writeSettingsPatch } from '../hooks/use-settings'
import { parseCode } from '../utils/definition-find'
import { nameAround } from '../utils/definition-langs'
import type { LineMark } from '../utils/file-position'
import { compileTextFind, findRanges } from '../utils/text-find'
import {
  CodeBlock,
  DEFINITION_HIGHLIGHT,
  lineAt,
  lineStarts,
  MAX_LINES,
  shownCodeText,
  splitLines,
  WINDOW_FROM_LINES,
} from './code-block'
import type { TextFind } from './preview-find'

const mockHighlight = vi.fn()
// Find scrolls with it: seen as a scrollIntoView of the row's text (jsdom's
// ranges have no box), like the scroll to a picked line
vi.mock('../utils/scroll-within', () => ({
  scrollWithin: (root: Element, el: Element) => {
    expect(root).toBe(screen.getByTestId('code-block'))
    el.scrollIntoView({ block: 'center' })
  },
}))
// The real parse, made to fail where a test says so
vi.mock('../utils/definition-find', async (load) => {
  const real = await load<typeof import('../utils/definition-find')>()
  return { ...real, parseCode: vi.fn(real.parseCode) }
})

vi.mock('../utils/highlight', async (orig) => ({
  ...(await orig<typeof import('../utils/highlight')>()),
  highlight: (...a: unknown[]) => mockHighlight(...a),
}))

const show = (text: string, wrap = false) =>
  render(
    <ThemeProvider>
      <CodeBlock text={text} path="a.ts" wrap={wrap} />
    </ThemeProvider>,
  )

const lines = () =>
  [...screen.getByTestId('code-block').querySelectorAll('code')].map(
    (c) => c.textContent,
  )

beforeEach(() => mockHighlight.mockReset())

describe('splitLines', () => {
  it('drops the empty line after a final newline only', () => {
    expect(splitLines('a\nb\n')).toEqual(['a', 'b'])
    expect(splitLines('a\n\n')).toEqual(['a', ''])
    expect(splitLines('')).toEqual([''])
  })
})

describe('CodeBlock', () => {
  it('asks for the variables of a color theme, once for every theme', () => {
    mockHighlight.mockResolvedValue(null)
    localStorage.setItem('termote-theme', 'dark')
    writeSettingsPatch({ darkTheme: 'dracula' })
    show('a')
    expect(mockHighlight).toHaveBeenLastCalledWith('a', 'a.ts', 'termote')
    act(() => writeSettingsPatch({ darkTheme: 'nord' }))
    expect(mockHighlight).toHaveBeenCalledTimes(1)
    act(() => writeSettingsPatch({ darkTheme: 'auto' }))
    expect(mockHighlight).toHaveBeenLastCalledWith('a', 'a.ts', 'dark')
    localStorage.removeItem('termote-theme')
  })

  it('shows the text plain with line numbers until the tokens come', async () => {
    let done!: (t: unknown) => void
    mockHighlight.mockReturnValue(new Promise((r) => (done = r)))
    show('const a\n\nb\n')
    expect(lines()).toEqual(['const a', ' ', 'b'])
    // The text keeps the browser's menu
    expect(screen.getByTestId('code-block')).toHaveAttribute('data-native-menu')
    expect(screen.getByText('3')).toHaveAttribute('aria-hidden', 'true')
    expect(mockHighlight).toHaveBeenCalledWith(
      'const a\n\nb\n',
      'a.ts',
      'light',
    )
    await act(async () =>
      done([
        [
          ['const', '#f00', 1],
          [' a', '#0f0', 6],
        ],
        [],
        [['b', undefined, 0]],
      ]),
    )
    const kw = screen.getByText('const')
    expect(kw).toHaveStyle({ color: '#f00', fontStyle: 'italic' })
    const a = screen.getByText('a')
    expect(a.style.fontWeight).toBe('bold')
    expect(a.style.textDecoration).toBe('underline')
    expect(lines()).toEqual(['const a', '', 'b'])
  })

  it('stays plain when the worker answers null', async () => {
    mockHighlight.mockResolvedValue(null)
    show('x')
    await act(async () => {})
    expect(lines()).toEqual(['x'])
  })

  it('ignores tokens of a text no longer shown', async () => {
    let first!: (t: unknown) => void
    mockHighlight
      .mockReturnValueOnce(new Promise((r) => (first = r)))
      .mockResolvedValueOnce(null)
    const { rerender } = show('old')
    rerender(
      <ThemeProvider>
        <CodeBlock text="new" path="a.ts" wrap />
      </ThemeProvider>,
    )
    await act(async () => first([[['OLD']]]))
    expect(lines()).toEqual(['new'])
    expect(screen.getByTestId('code-block').querySelector('code')).toHaveClass(
      'whitespace-pre-wrap',
    )
  })
})

describe('CodeBlock scroll', () => {
  it('starts at the offset it was left at, marked for the viewer', () => {
    mockHighlight.mockResolvedValue(null)
    render(
      <ThemeProvider>
        <CodeBlock text={'a\nb'} path="a.ts" wrap={false} scrollTop={64} />
      </ThemeProvider>,
    )
    const frame = screen.getByTestId('code-block')
    expect(frame.scrollTop).toBe(64)
    expect(frame).toHaveAttribute('data-scroll-restore')
  })
})

describe('CodeBlock at a line', () => {
  const at = (
    line: number | undefined,
    jump: number | undefined,
    scrollTop?: number,
    marks?: LineMark[],
  ) => (
    <ThemeProvider>
      <CodeBlock
        text={'a\nb\nc\n'}
        path="a.ts"
        wrap={false}
        line={line}
        marks={marks}
        jump={jump}
        scrollTop={scrollTop}
      />
    </ThemeProvider>
  )
  const row = (n: number) =>
    screen.getByTestId('code-block').querySelector(`[data-line="${n}"]`)

  it('scrolls the line to the middle and highlights it, at each pick', () => {
    mockHighlight.mockResolvedValue(null)
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    const view = render(at(2, 1, 50))
    expect(scroll).toHaveBeenCalledTimes(1)
    expect(scroll.mock.contexts[0]).toBe(row(2))
    expect(scroll).toHaveBeenCalledWith({ block: 'center' })
    expect(screen.getByTestId('code-block').scrollTop).toBe(0)
    expect(row(2)).toHaveClass('bg-accent/15')
    expect(row(1)).toHaveClass('bg-bg')
    // The same line again: once more
    view.rerender(at(2, 2))
    expect(scroll).toHaveBeenCalledTimes(2)
    // The line dropped (the user scrolled): the highlight stays until a pick
    view.rerender(at(undefined, 2))
    expect(scroll).toHaveBeenCalledTimes(2)
    expect(row(2)).toHaveClass('bg-accent/15')
    view.rerender(at(3, 3))
    expect(row(3)).toHaveClass('bg-accent/15')
    expect(row(2)).toHaveClass('bg-bg')
  })

  it('highlights a range from its line, up to the last line of the file', () => {
    mockHighlight.mockResolvedValue(null)
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    const view = render(at(1, 1, undefined, [{ from: 1, to: 2 }]))
    expect(scroll.mock.contexts[0]).toBe(row(1))
    expect(row(1)).toHaveClass('bg-accent/15')
    expect(row(2)).toHaveClass('bg-accent/15')
    expect(row(3)).toHaveClass('bg-bg')
    // Past the end: up to the last line, nothing fails
    view.rerender(at(2, 2, undefined, [{ from: 2, to: 99 }]))
    expect(row(1)).toHaveClass('bg-bg')
    expect(row(2)).toHaveClass('bg-accent/15')
    expect(row(3)).toHaveClass('bg-accent/15')
    // No marks: the line alone
    view.rerender(at(3, 3, undefined, []))
    expect(row(1)).toHaveClass('bg-bg')
    expect(row(2)).toHaveClass('bg-bg')
    expect(row(3)).toHaveClass('bg-accent/15')
  })

  it('highlights each line of a list, not the lines between', () => {
    mockHighlight.mockResolvedValue(null)
    Element.prototype.scrollIntoView = vi.fn()
    render(
      at(1, 1, undefined, [
        { from: 1, to: 1 },
        { from: 3, to: 3 },
        { from: 50, to: 50 },
      ]),
    )
    expect(row(1)).toHaveClass('bg-accent/15')
    expect(row(2)).toHaveClass('bg-bg')
    expect(row(3)).toHaveClass('bg-accent/15')
  })

  it('without a line, starts at the offset kept', () => {
    mockHighlight.mockResolvedValue(null)
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    render(at(undefined, undefined, 50))
    expect(scroll).not.toHaveBeenCalled()
  })
})

describe('CodeBlock of many lines', () => {
  const numbered = (n: number) =>
    Array.from({ length: n }, (_, i) => `line ${i + 1}`).join('\n')
  const many = (n: number, line?: number, jump?: number) => (
    <ThemeProvider>
      <CodeBlock
        text={numbered(n)}
        path="a.log"
        wrap={false}
        line={line}
        jump={jump}
      />
    </ThemeProvider>
  )
  const row = (n: number) =>
    screen.getByTestId('code-block').querySelector(`[data-line="${n}"]`)
  const rows = () =>
    screen.getByTestId('code-block').querySelectorAll('[data-line]').length

  beforeEach(() => mockHighlight.mockResolvedValue(null))

  it('shows every line up to the limit', () => {
    render(many(WINDOW_FROM_LINES))
    expect(rows()).toBe(WINDOW_FROM_LINES)
  })

  it('past it, puts only the lines near the view in the page, the rest as space', () => {
    render(many(5000))
    expect(rows()).toBeLessThan(WINDOW_FROM_LINES)
    expect(row(1)).not.toBeNull()
    expect(row(5000)).toBeNull()
    const frame = screen.getByTestId('code-block')
    expect(frame.style.overflowAnchor).toBe('none')
    const spacer = frame.firstElementChild?.lastElementChild as HTMLElement
    expect(Number.parseFloat(spacer.style.height)).toBeGreaterThan(0)
  })

  it('follows the scroll', async () => {
    render(many(5000))
    const frame = screen.getByTestId('code-block')
    Object.defineProperty(frame, 'clientHeight', { value: 400 })
    frame.scrollTop = 19.2 * 3000
    fireEvent.scroll(frame)
    await waitFor(() => expect(row(3000)).not.toBeNull())
    expect(row(1)).toBeNull()
  })

  it('shows at most MAX_LINES, saying how many more there are', () => {
    render(many(MAX_LINES + 5))
    expect(
      screen.getByText(
        '5 more lines are not shown: download the file to read them',
      ),
    ).toBeInTheDocument()
  })

  it('brings a line asked for into the page, then scrolls to it', () => {
    // jsdom lays nothing out, so the scroll moves nothing: what counts is
    // the row it was asked of, there and marked at that moment
    const asked: [string | null, boolean][] = []
    Element.prototype.scrollIntoView = vi.fn(function (this: Element) {
      asked.push([
        this.getAttribute('data-line'),
        this.classList.contains('bg-accent/15'),
      ])
    })
    const view = render(many(5000, 4000, 1))
    expect(asked).toEqual([['4000', true]])
    view.rerender(many(5000, 4999, 2))
    expect(asked.at(-1)).toEqual(['4999', true])
  })
})

describe('CodeBlock lines picked for a comment', () => {
  const pickable = (onLineComment = vi.fn(), commentedLines?: Set<number>) => {
    mockHighlight.mockResolvedValue(null)
    render(
      <ThemeProvider>
        <CodeBlock
          text={'a\nb\nc\nd\n'}
          path="a.ts"
          wrap={false}
          onLineComment={onLineComment}
          commentedLines={commentedLines}
        />
      </ThemeProvider>,
    )
    return onLineComment
  }
  const num = (n: number) => screen.getByRole('button', { name: `Line ${n}` })

  it('has no buttons unless asked', () => {
    mockHighlight.mockResolvedValue(null)
    show('a\n')
    expect(screen.queryByRole('button', { name: 'Line 1' })).toBeNull()
  })

  it('picks a line, extends with Shift, and comments on the range', () => {
    const onLineComment = pickable()
    fireEvent.click(num(3))
    expect(screen.getByText('Line 3')).toBeInTheDocument()
    fireEvent.click(num(2), { shiftKey: true })
    expect(screen.getByText('Lines 2-3')).toBeInTheDocument()
    expect(
      screen.getByTestId('code-block').querySelector('[data-line="2"]'),
    ).toHaveClass('bg-accent/15')
    fireEvent.click(screen.getByRole('button', { name: 'Comment' }))
    expect(onLineComment).toHaveBeenCalledWith({
      from: 2,
      to: 3,
      lines: ['b', 'c'],
    })
    expect(screen.queryByRole('button', { name: 'Comment' })).toBeNull()
  })

  it('clears the pick, and a press on the line picked alone', () => {
    pickable()
    fireEvent.click(num(1))
    fireEvent.click(screen.getByRole('button', { name: 'Clear the lines' }))
    expect(screen.queryByRole('button', { name: 'Comment' })).toBeNull()
    fireEvent.click(num(1))
    fireEvent.click(num(1))
    expect(screen.queryByRole('button', { name: 'Comment' })).toBeNull()
  })

  it('drops the pick when the file is read again', () => {
    mockHighlight.mockResolvedValue(null)
    const ui = (text: string) => (
      <ThemeProvider>
        <CodeBlock
          text={text}
          path="a.ts"
          wrap={false}
          onLineComment={vi.fn()}
        />
      </ThemeProvider>
    )
    const v = render(ui('a\nb'))
    fireEvent.click(num(2))
    expect(screen.getByRole('button', { name: 'Comment' })).toBeInTheDocument()
    v.rerender(ui('b'))
    expect(screen.queryByRole('button', { name: 'Comment' })).toBeNull()
  })

  it('keeps a line picked before the first effects ran', async () => {
    mockHighlight.mockResolvedValue(null)
    // Outside act, as the app runs: a line can be pressed as soon as it is
    // on screen, while the mount's effects still wait for the scheduler
    const env = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
    const acting = env.IS_REACT_ACT_ENVIRONMENT
    env.IS_REACT_ACT_ENVIRONMENT = false
    const host = document.body.appendChild(document.createElement('div'))
    const root = createRoot(host)
    let seen: MutationObserver | undefined
    try {
      const pressed = new Promise<void>((resolve) => {
        seen = new MutationObserver(() => {
          const line = within(host).queryByRole('button', { name: 'Line 2' })
          if (!line) return
          seen?.disconnect()
          line.click()
          resolve()
        })
        seen.observe(host, { childList: true, subtree: true })
      })
      root.render(
        <ThemeProvider>
          <CodeBlock
            text={'a\nb\n'}
            path="a.ts"
            wrap={false}
            onLineComment={vi.fn()}
          />
        </ThemeProvider>,
      )
      await pressed
      await waitFor(() =>
        expect(
          within(host).getByRole('button', { name: 'Comment' }),
        ).toBeInTheDocument(),
      )
    } finally {
      seen?.disconnect()
      root.unmount()
      host.remove()
      env.IS_REACT_ACT_ENVIRONMENT = acting
    }
  })

  it('marks the lines a comment is on', () => {
    pickable(vi.fn(), new Set([4]))
    expect(num(4)).toHaveAttribute('data-commented', 'true')
    expect(num(3)).not.toHaveAttribute('data-commented')
  })

  it('keeps a double click on a number from the view around it', () => {
    const onDoubleClick = vi.fn()
    mockHighlight.mockResolvedValue(null)
    render(
      <ThemeProvider>
        <div onDoubleClick={onDoubleClick}>
          <CodeBlock
            text="a"
            path="a.ts"
            wrap={false}
            onLineComment={vi.fn()}
          />
        </div>
      </ThemeProvider>,
    )
    fireEvent.doubleClick(num(1))
    expect(onDoubleClick).not.toHaveBeenCalled()
  })
})

describe('CodeBlock blame', () => {
  const H1 = '1'.repeat(40)
  const H2 = '2'.repeat(40)
  const blameOf = (lines: number, ranges: FileBlame['ranges']): FileBlame => ({
    root: '/r',
    path: 'a.ts',
    lines,
    commits: {
      [H1]: { author: 'Alice', time: 1_700_000_000, summary: 'first' },
      [H2]: { author: 'Bob', time: 1_700_000_000, summary: 'second' },
    },
    ranges,
    uncommitted: [],
  })
  const BLAME = blameOf(4, [
    { start: 1, count: 2, commit: H1 },
    { start: 4, count: 1, commit: H2 },
  ])
  const shown = (
    text: string,
    data: FileBlame,
    extra: Partial<Parameters<typeof CodeBlock>[0]> = {},
  ) => {
    mockHighlight.mockResolvedValue(null)
    const notify = vi.fn()
    const view = render(
      <ThemeProvider>
        <CodeBlock
          text={text}
          path="a.ts"
          wrap={false}
          blame={{ data, compact: false, notify }}
          {...extra}
        />
      </ThemeProvider>,
    )
    return { notify, ...view }
  }
  const cellOf = (n: number) =>
    screen.getByTestId('code-block').querySelector(`[data-line="${n}"]`)
      ?.firstElementChild?.firstElementChild as HTMLElement

  it('writes the commit once per run of lines, before the numbers', () => {
    shown('a\nb\nc\nd\n', BLAME)
    expect(cellOf(1)).toHaveTextContent('Alice')
    expect(cellOf(2)).toHaveTextContent('')
    expect(cellOf(3)).toHaveTextContent('Not committed')
    expect(cellOf(4)).toHaveTextContent('Bob')
    // The blame and the number stay put together
    expect(cellOf(1).parentElement?.className).toContain('sticky')
    expect(screen.queryByText(/git counts the lines/)).toBeNull()
  })

  it("opens a commit's details from its cell, and closes them", () => {
    shown('a\nb\nc\nd\n', BLAME)
    fireEvent.click(screen.getByRole('button', { name: /^Bob,/ }))
    expect(screen.getByRole('dialog')).toHaveTextContent('second')
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('leaves the column out, with a note, when git counted other lines', () => {
    shown('a\nb\n', BLAME)
    expect(
      screen.getByText(
        'Blame is hidden: git counts the lines of this file differently (its encoding)',
      ),
    ).toBeInTheDocument()
    expect(screen.queryByText('Alice')).toBeNull()
  })

  it('blames no line of an empty file', () => {
    shown('', blameOf(0, []))
    expect(screen.queryByText(/git counts the lines/)).toBeNull()
  })

  it('keeps the line buttons of a comment beside the column', () => {
    shown('a\nb\nc\nd\n', BLAME, { onLineComment: vi.fn() })
    expect(screen.getByRole('button', { name: 'Line 2' })).toBeInTheDocument()
    expect(cellOf(1)).toHaveTextContent('Alice')
  })

  it('counts the column in the width of a long file not wrapped', () => {
    const text = `${'x\n'.repeat(WINDOW_FROM_LINES)}${'y'.repeat(80)}\n`
    const lines = WINDOW_FROM_LINES + 1
    shown(text, blameOf(lines, [{ start: 1, count: lines, commit: H1 }]))
    const inner = screen.getByTestId('code-block')
      .firstElementChild as HTMLElement
    // The column's 11.5rem and the 2rem margin, which the calc() folds
    expect(inner.style.minWidth).toContain('13.5rem')
    expect(cellOf(1)).toHaveTextContent('Alice')
  })
})

describe('shownCodeText, lineStarts, lineAt', () => {
  it('is the text of the lines shown', () => {
    expect(shownCodeText('a\nb\n')).toBe('a\nb\n')
    const big = 'x\n'.repeat(MAX_LINES + 2)
    const shown = shownCodeText(big)
    expect(shown).toBe(splitLines(big).slice(0, MAX_LINES).join('\n'))
  })

  it('maps an offset to its line, empty lines and the last one too', () => {
    const lines = ['ab', '', 'c']
    const starts = lineStarts(lines)
    expect([...starts]).toEqual([0, 3, 4])
    expect(lineAt(starts, 0)).toBe(0)
    expect(lineAt(starts, 2)).toBe(0)
    expect(lineAt(starts, 3)).toBe(1)
    expect(lineAt(starts, 4)).toBe(2)
    expect(lineAt(starts, 9)).toBe(2)
  })
})

describe('CodeBlock find', () => {
  class FakeHighlight extends Set<Range> {}
  let registry: Map<string, FakeHighlight>
  const painted = (name = FIND_HIGHLIGHT) =>
    [...(registry.get(name) ?? [])].map((r) => r.toString())
  beforeEach(() => {
    registry = new Map()
    vi.stubGlobal('Highlight', FakeHighlight)
    vi.stubGlobal('CSS', { highlights: registry })
    Element.prototype.scrollIntoView = vi.fn()
    mockHighlight.mockResolvedValue(null)
  })
  afterEach(() => vi.unstubAllGlobals())

  const found = (text: string, query: string, current = 0, moved = 1) => {
    const re = compileTextFind({ query, matchCase: false, regex: false })
    return {
      ranges: findRanges(shownCodeText(text), re as RegExp),
      current,
      moved,
    } satisfies TextFind
  }
  const view = (text: string, find?: TextFind, numbered = false) => (
    <ThemeProvider>
      <CodeBlock
        text={text}
        path="a.ts"
        wrap={false}
        find={find}
        onLineComment={numbered ? vi.fn() : undefined}
      />
    </ThemeProvider>
  )

  it('paints the matches in the code only, never the line numbers', () => {
    const text = 'a 1\nb 1\n'
    render(view(text, found(text, '1'), true))
    expect(painted()).toEqual(['1', '1'])
    const now = registry.get(FIND_CURRENT)?.values().next().value as Range
    expect(now.startContainer.parentElement?.tagName).toBe('CODE')
    expect(
      now.startContainer.parentElement?.closest('[data-line]'),
    ).toHaveAttribute('data-line', '1')
  })

  it('makes one range of a match across two tokens', async () => {
    mockHighlight.mockResolvedValue([
      [
        ['con', '#f00'],
        ['st x', '#0f0'],
      ],
    ])
    const text = 'const x'
    render(view(text, found(text, 'nst')))
    await waitFor(() =>
      expect(
        screen.getByTestId('code-block').querySelectorAll('span[style]').length,
      ).toBeGreaterThan(0),
    )
    expect(painted()).toEqual(['nst'])
  })

  it('in a long file, brings the line of the current match into the page and scrolls to it', () => {
    const text = Array.from({ length: 5000 }, (_, i) =>
      i === 4499 ? 'the needle' : `line ${i + 1}`,
    ).join('\n')
    // jsdom lays nothing out, so the scroll moves nothing (and the window
    // then goes back to the top): what counts is the row scrolled to, there
    // and painted at that moment, and not marked as a picked line
    const asked: [string | null, string[], boolean][] = []
    Element.prototype.scrollIntoView = vi.fn(function (this: Element) {
      const row = this.closest('[data-line]')
      asked.push([
        row?.getAttribute('data-line') ?? null,
        painted(FIND_CURRENT),
        !!row?.classList.contains('bg-accent/15'),
      ])
    })
    const v = render(view(text))
    const frame = screen.getByTestId('code-block')
    expect(frame.querySelector('[data-line="4500"]')).toBeNull()
    v.rerender(view(text, found(text, 'needle')))
    expect(asked).toEqual([['4500', ['needle'], false]])
    // The same move again scrolls nothing; the next one does
    v.rerender(view(text, found(text, 'needle')))
    expect(asked).toHaveLength(1)
    v.rerender(view(text, found(text, 'needle', 0, 2)))
    expect(asked).toHaveLength(2)
  })

  it('paints the matches of the lines the window brings in as it slides', async () => {
    const text = Array.from({ length: 5000 }, (_, i) => `line ${i + 1}`).join(
      '\n',
    )
    // The current match far away is never scrolled to here: moved is 0
    render(view(text, { ...found(text, 'line 3000'), moved: 0 }))
    expect(painted()).toEqual([])
    const frame = screen.getByTestId('code-block')
    Object.defineProperty(frame, 'clientHeight', { value: 400 })
    frame.scrollTop = 19.2 * 3000
    fireEvent.scroll(frame)
    await waitFor(() => expect(painted()).toEqual(['line 3000']))
  })

  it('paints a match running to the next line on each line, and nothing once find closes', () => {
    const text = 'ab\ncd'
    const re = compileTextFind({ query: 'b\nc', matchCase: false, regex: true })
    const find = {
      ranges: findRanges(text, re as RegExp),
      current: 0,
      moved: 1,
    }
    const v = render(view(text, find))
    expect(painted()).toEqual(['b', 'c'])
    v.rerender(view(text))
    expect(registry.has(FIND_HIGHLIGHT)).toBe(false)
  })

  it('paints nothing on a line whose tokens are not its text', async () => {
    mockHighlight.mockResolvedValue([[['X', '#f00']]])
    render(view('a', found('a', 'a')))
    await waitFor(() =>
      expect(screen.getByTestId('code-block')).toHaveTextContent('X'),
    )
    expect(painted()).toEqual([])
  })

  it('scrolls to the first match again after find closed and opened', () => {
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    const text = 'a\nb'
    const v = render(view(text, found(text, 'a', 0, 2)))
    expect(scroll).toHaveBeenCalledTimes(1)
    v.rerender(view(text))
    // Its moves counted from the start again
    v.rerender(view(text, found(text, 'b', 0, 2)))
    expect(scroll).toHaveBeenCalledTimes(2)
  })

  it('scrolls to a line break matched, painting nothing for it', () => {
    const asked: (string | null | undefined)[] = []
    Element.prototype.scrollIntoView = vi.fn(function (this: Element) {
      asked.push(this.closest('[data-line]')?.getAttribute('data-line'))
    })
    const text = 'ab\ncd\n\nx'
    const re = compileTextFind({ query: '\\n', matchCase: false, regex: true })
    const ranges = findRanges(shownCodeText(text), re as RegExp)
    const v = render(view(text, { ranges, current: 0, moved: 1 }))
    expect(painted()).toEqual([])
    expect(asked).toEqual(['1'])
    // On an empty line: its row
    v.rerender(view(text, { ranges, current: 2, moved: 2 }))
    expect(asked).toEqual(['1', '3'])
  })

  it('finds nothing on an empty line', () => {
    const text = 'a\n\nb'
    render(
      view(text, { ranges: Int32Array.from([2, 3]), current: 0, moved: 1 }),
    )
    expect(painted()).toEqual([])
  })
})

describe('CodeBlock go to definition', () => {
  class FakeHighlight extends Set<Range> {}
  let registry: Map<string, FakeHighlight>
  const matchMedia = window.matchMedia
  const underlined = () =>
    [...(registry.get(DEFINITION_HIGHLIGHT) ?? [])].map((r) => r.toString())
  // The point under which is column col of line, as the browser says
  let caret: { node: Node; offset: number } | null = null
  // jsdom has neither: each test gives the one it means
  const doc = document as unknown as Record<string, unknown>
  beforeEach(() => {
    registry = new Map()
    vi.stubGlobal('Highlight', FakeHighlight)
    vi.stubGlobal('CSS', { highlights: registry })
    window.matchMedia = ((query: string) => ({
      ...matchMedia(query),
      matches: query === '(pointer: fine)',
    })) as typeof matchMedia
    doc.caretPositionFromPoint = () =>
      caret && { offsetNode: caret.node, offset: caret.offset }
    mockHighlight.mockResolvedValue(null)
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    window.matchMedia = matchMedia
    delete doc.caretPositionFromPoint
    delete doc.caretRangeFromPoint
    caret = null
  })

  const TEXT = 'const value = 1\nreturn value\n\n'
  function setup(on = true, text = TEXT, path = 'a.ts') {
    const onDefinition = vi.fn()
    render(
      <ThemeProvider>
        <CodeBlock
          text={text}
          path={path}
          wrap={false}
          onDefinition={on ? onDefinition : undefined}
        />
      </ThemeProvider>,
    )
    return { onDefinition, frame: screen.getByTestId('code-block') }
  }
  const at = (line: number, col: number) => {
    const code = screen
      .getByTestId('code-block')
      .querySelector(`[data-line="${line}"] code`) as HTMLElement
    caret = { node: code.firstChild as Node, offset: col }
  }
  // The file's tree read (once a name is first looked for): a keyword
  // stops being one
  async function parsed(frame: HTMLElement) {
    at(1, 2)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    await waitFor(() => expect(underlined()).toEqual([]))
    fireEvent.keyUp(window, { key: 'Control' })
  }
  const press = (el: Element, init: MouseEventInit = {}) =>
    fireEvent.mouseDown(el, {
      button: 0,
      ctrlKey: true,
      clientX: 3,
      clientY: 4,
      ...init,
    })

  it('Ctrl+click on a name gives its line, column and offset, and the point', () => {
    const { onDefinition, frame } = setup()
    at(2, 9)
    const e = press(frame)
    expect(e).toBe(false)
    expect(onDefinition).toHaveBeenCalledWith(
      { line: 2, col: 9, offset: 16 + 9 },
      { x: 3, y: 4 },
      false,
    )
  })

  it('Ctrl+Shift+click and a middle click open it in a new tab', () => {
    vi.useFakeTimers()
    const { onDefinition, frame } = setup()
    at(2, 9)
    expect(press(frame, { shiftKey: true })).toBe(false)
    expect(onDefinition).toHaveBeenLastCalledWith(
      { line: 2, col: 9, offset: 16 + 9 },
      { x: 3, y: 4 },
      true,
    )
    // The middle button's own (autoscroll, its click) is the page's no more
    expect(press(frame, { button: 1, ctrlKey: false })).toBe(false)
    expect(onDefinition).toHaveBeenCalledTimes(2)
    expect(onDefinition).toHaveBeenLastCalledWith(
      { line: 2, col: 9, offset: 16 + 9 },
      { x: 3, y: 4 },
      true,
    )
    expect(fireEvent.mouseUp(frame, { button: 1 })).toBe(false)
    fireEvent(frame, new MouseEvent('auxclick', { bubbles: true, button: 1 }))
    vi.runAllTimers()
    vi.useRealTimers()
  })

  it('a middle click goes to the definition while text is selected too', () => {
    vi.useFakeTimers()
    const { onDefinition, frame } = setup()
    const code = frame.querySelector('[data-line="1"] code') as HTMLElement
    getSelection()?.selectAllChildren(code)
    at(2, 9)
    press(frame, { button: 1, ctrlKey: false })
    expect(onDefinition).toHaveBeenCalledTimes(1)
    getSelection()?.removeAllRanges()
    vi.runAllTimers()
    vi.useRealTimers()
  })

  it('reads the file as the pointer moves, so a middle click on a keyword finds no name', async () => {
    const { onDefinition, frame } = setup()
    at(1, 2)
    // No key held: nothing underlined, but the tree is read
    fireEvent.mouseMove(frame)
    const read = vi.mocked(parseCode).mock.results.at(-1)
    expect(read).toBeDefined()
    await read?.value
    press(frame, { button: 1, ctrlKey: false })
    expect(onDefinition).not.toHaveBeenCalled()
  })

  it('takes the point from caretRangeFromPoint where that is what the browser has', () => {
    delete doc.caretPositionFromPoint
    doc.caretRangeFromPoint = () => {
      const r = document.createRange()
      if (caret) r.setStart(caret.node, caret.offset)
      return r
    }
    const { onDefinition, frame } = setup()
    at(1, 7)
    press(frame)
    expect(onDefinition).toHaveBeenCalledWith(
      { line: 1, col: 7, offset: 7 },
      { x: 3, y: 4 },
      false,
    )
  })

  it('leaves any other click alone', async () => {
    const { onDefinition, frame } = setup()
    await parsed(frame)
    at(2, 9)
    press(frame, { ctrlKey: false })
    press(frame, { ctrlKey: false, shiftKey: true })
    // Alt with it, the right button
    press(frame, { altKey: true })
    press(frame, { button: 2 })
    // On a keyword, between two names, on an empty line, in the gutter
    at(1, 2)
    press(frame)
    at(1, 13)
    press(frame)
    at(3, 0)
    press(frame)
    caret = {
      node: frame.querySelector('[data-line="2"] span')?.firstChild as Node,
      offset: 0,
    }
    press(frame)
    expect(onDefinition).not.toHaveBeenCalled()
  })

  it('leaves the click to the browser while text is selected', () => {
    const { onDefinition, frame } = setup()
    const code = frame.querySelector('[data-line="1"] code') as HTMLElement
    getSelection()?.selectAllChildren(code)
    at(2, 9)
    press(frame)
    expect(onDefinition).not.toHaveBeenCalled()
    getSelection()?.removeAllRanges()
  })

  it('is off without a fine pointer, and when not asked for', () => {
    window.matchMedia = matchMedia
    const coarse = setup()
    at(2, 9)
    press(coarse.frame)
    expect(coarse.onDefinition).not.toHaveBeenCalled()
  })

  it('underlines the name under the pointer while Ctrl is held', async () => {
    const { frame } = setup()
    await parsed(frame)
    at(2, 9)
    fireEvent.mouseMove(frame, { clientX: 3, clientY: 4 })
    expect(underlined()).toEqual([])
    fireEvent.keyDown(window, { key: 'Control', ctrlKey: true })
    expect(underlined()).toEqual(['value'])
    expect(frame.style.cursor).toBe('pointer')
    fireEvent.keyUp(window, { key: 'Control', ctrlKey: false })
    expect(underlined()).toEqual([])
    expect(frame.style.cursor).toBe('')
    fireEvent.mouseMove(frame, { ctrlKey: true })
    expect(underlined()).toEqual(['value'])
    // On a keyword: nothing
    at(2, 3)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    expect(underlined()).toEqual([])
    at(2, 9)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    fireEvent.mouseLeave(frame)
    expect(underlined()).toEqual([])
    fireEvent.mouseMove(frame, { ctrlKey: true })
    fireEvent.blur(window)
    expect(underlined()).toEqual([])
  })

  it('finds no place off the text, nor on an element rather than its text', () => {
    const { onDefinition, frame } = setup()
    // caretPositionFromPoint answers nothing
    press(frame)
    delete doc.caretPositionFromPoint
    doc.caretRangeFromPoint = () => null
    press(frame)
    delete doc.caretRangeFromPoint
    // Neither is there
    press(frame)
    doc.caretPositionFromPoint = () =>
      caret && { offsetNode: caret.node, offset: caret.offset }
    caret = {
      node: frame.querySelector('[data-line="2"] code') as Node,
      offset: 0,
    }
    press(frame)
    expect(onDefinition).not.toHaveBeenCalled()
  })

  it('takes a component tag, not an HTML element', async () => {
    const text = 'const a = <div><Card /></div>\n'
    const { frame } = setup(true, text, 'a.tsx')
    at(1, 2)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    await waitFor(() => expect(underlined()).toEqual([]))
    at(1, text.indexOf('div') + 1)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    expect(underlined()).toEqual([])
    at(1, text.indexOf('Card') + 1)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    expect(underlined()).toEqual(['Card'])
  })

  it('keeps any word when the file cannot be parsed', async () => {
    vi.mocked(parseCode).mockRejectedValueOnce(new Error('parse'))
    const { frame } = setup()
    at(1, 2)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    await Promise.resolve()
    expect(underlined()).toEqual(['const'])
  })

  it('leaves the other underlines of the page', async () => {
    const { frame } = setup()
    await parsed(frame)
    at(2, 9)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    const other = document.createRange()
    registry.get(DEFINITION_HIGHLIGHT)?.add(other)
    fireEvent.keyUp(window, { key: 'Control' })
    expect(registry.get(DEFINITION_HIGHLIGHT)?.has(other)).toBe(true)
    fireEvent.keyDown(window, { key: 'Control', ctrlKey: true })
    expect(underlined()).toEqual(['', 'value'])
  })

  it('shows only the pointer where the browser cannot underline', () => {
    vi.stubGlobal('CSS', {})
    const { frame } = setup()
    at(2, 9)
    fireEvent.mouseMove(frame, { ctrlKey: true })
    expect(frame.style.cursor).toBe('pointer')
    fireEvent.keyUp(window, { key: 'Control' })
    expect(frame.style.cursor).toBe('')
  })

  it('names the name around a column', () => {
    expect(nameAround('a.$bc + 1', 3)).toEqual([2, 5])
    expect(nameAround('a.$bc + 1', 5)).toEqual([2, 5])
    expect(nameAround('a + b', 2)).toBeNull()
    expect(nameAround('café', 0)).toEqual([0, 4])
  })
})
