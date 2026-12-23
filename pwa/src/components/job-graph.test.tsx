import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Job } from '../hooks/use-mux-api'
import { renderWithLocale } from '../i18n/test-utils'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { JobGraph } from './job-graph'

const media = vi.hoisted(() => ({ mobile: false }))
vi.mock('../hooks/use-media-query', () => ({
  useIsMobile: () => media.mobile,
}))

const job = (id: string, over: Partial<Job> = {}): Job => ({
  id,
  title: `job ${id}`,
  state: 'todo',
  updated: 'u',
  live: {},
  ...over,
})

// a, then b and c waiting on it, then d waiting on both
const CHAIN = [
  job('a', { state: 'done', created: '2026-12-01T00:00:00Z' }),
  job('b', { state: 'active', after: ['a'], live: { status: 'blocked' } }),
  job('c', { after: ['a'] }),
  job('d', {
    after: ['b', 'c', 'x'],
    waitsOn: ['b', 'c', 'x'],
    waitsOnFailed: ['x'],
  }),
  job('x', { state: 'failed', workspace: 'w2' }),
  job('lone'),
]

const NO_IDS: ReadonlySet<string> = new Set()

function show(props: Partial<Parameters<typeof JobGraph>[0]> = {}) {
  const onSelect = vi.fn()
  const onShowColumns = vi.fn()
  const view = render(
    <JobGraph
      jobs={CHAIN}
      filter="all"
      hidden={NO_IDS}
      onSelect={onSelect}
      onShowColumns={onShowColumns}
      {...props}
    />,
  )
  return { onSelect, onShowColumns, ...view }
}

const graph = () =>
  screen.getByRole('region', { name: 'Jobs that wait on other jobs' })
const layerTitles = () =>
  screen.getAllByTestId('job-graph-layer').map((l) =>
    within(l)
      .queryAllByRole('button')
      .map((b) => b.getAttribute('aria-label')),
  )

// Where each node and the part's box are, in the page
const RECTS: Record<string, [number, number, number, number]> = {
  box: [10, 20, 600, 200],
  a: [22, 30, 100, 40],
  b: [222, 60, 100, 40],
  c: [222, 120, 100, 40],
}
function placeNodes(rects = RECTS) {
  return vi
    .spyOn(Element.prototype, 'getBoundingClientRect')
    .mockImplementation(function (this: Element) {
      const el = this as HTMLElement
      const key =
        el.dataset.testid === 'job-graph-block' ? 'box' : el.dataset.node
      const [left, top, width, height] = (key && rects[key]) || [0, 0, 0, 0]
      return {
        left,
        top,
        width,
        height,
        right: left + width,
        bottom: top + height,
        x: left,
        y: top,
        toJSON: () => ({}),
      } as DOMRect
    })
}

describe('JobGraph', () => {
  beforeEach(() => {
    media.mobile = false
  })
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('lays the chains out in layers, each job a button with its relations', () => {
    const { onSelect } = show({ selectedId: 'c' })
    expect(graph()).toBeVisible()
    expect(layerTitles()).toEqual([
      ['job a', 'job x'],
      ['job b', 'job c'],
      ['job d'],
    ])
    const d = screen.getByRole('button', { name: 'job d' })
    expect(d).toHaveAccessibleDescription(
      'To do · Waits on 3 jobs1 failed or abandonedWaits on: job b, job c, job x',
    )
    expect(
      screen.getByRole('button', { name: 'job a' }),
    ).toHaveAccessibleDescription('DoneUnlocks: job b, job c')
    // Its agent waits on a dialog
    expect(
      within(screen.getByRole('button', { name: 'job b' })).getByText(
        'Waiting for an answer',
      ),
    ).toHaveClass('text-danger')
    expect(screen.getByRole('button', { name: 'job c' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    fireEvent.click(d)
    expect(onSelect).toHaveBeenCalledWith(CHAIN[3])
    // lone has no dependency: counted, not drawn
    expect(screen.queryByRole('button', { name: 'job lone' })).toBeNull()
  })

  it('tells a job ready to start from one that waits', () => {
    show({ jobs: [job('a'), job('b', { after: ['a'], waitsOn: ['a'] })] })
    expect(
      within(screen.getByRole('button', { name: 'job a' })).getByText(
        'To do · Ready to start',
      ),
    ).toBeVisible()
    expect(
      within(screen.getByRole('button', { name: 'job b' })).getByText(
        'To do · Waits on 1 job',
      ),
    ).toBeVisible()
  })

  it('tells a job that waits on an answer of the user', () => {
    show({
      jobs: [
        job('a', { blockedBy: 'open_ask', openAsks: ['Q1'] }),
        job('b', { after: ['a'], waitsOn: ['a'] }),
      ],
    })
    expect(
      within(screen.getByRole('button', { name: 'job a' })).getByText(
        'To do · Waits on you',
      ),
    ).toBeVisible()
  })

  it('names only the state of a job to do that has an agent already', () => {
    show({
      jobs: [
        job('a', { blockedBy: 'has_agent' }),
        job('b', { after: ['a'], waitsOn: ['a'] }),
      ],
    })
    const node = screen.getByRole('button', { name: 'job a' })
    expect(within(node).getByText('To do')).toBeVisible()
    expect(within(node).queryByText(/Waits on you/)).toBeNull()
  })

  it('draws the edges from the nodes measured, styled by kind', () => {
    placeNodes()
    show({
      jobs: [
        job('a', { state: 'done' }),
        job('b', { after: ['a'] }),
        job('c', { after: ['a', 'b'] }),
      ],
    })
    const svg = screen.getByTestId('job-graph-edges')
    expect(svg).toHaveAttribute('aria-hidden', 'true')
    expect(svg).toHaveAttribute('width', '600')
    expect(svg).toHaveAttribute('height', '200')
    const paths = svg.querySelectorAll('path')
    expect([...paths].map((p) => p.getAttribute('d'))).toEqual([
      // a to b: right of a (122 - 10, 50 - 20) to left of b (222 - 10, 80 - 20)
      'M112 30 C162 30 162 60 212 60',
      'M112 30 C162 30 162 120 212 120',
      // b to c: c stands left of b's right edge here, the curve keeps the
      // 16px it needs at least
      'M312 60 C328 60 196 120 212 120',
    ])
    expect([...paths].map((p) => p.dataset.kind)).toEqual([
      'done',
      'done',
      'open',
    ])
    expect(paths[0]).toHaveClass('stroke-fg-subtle')
    expect(paths[2]).toHaveClass('stroke-fg-muted')
  })

  it('colours an edge from a failed job, and reaches a hidden one', () => {
    placeNodes()
    show({ jobs: [job('a', { state: 'failed' }), job('b', { after: ['a'] })] })
    const path = screen.getByTestId('job-graph-edges').querySelector('path')
    expect(path).toHaveClass('stroke-danger')
    const { container } = render(
      <JobGraph
        jobs={[job('a', { workspace: 'h' }), job('b', { after: ['a'] })]}
        filter="all"
        hidden={new Set(['h'])}
        onShowColumns={vi.fn()}
      />,
    )
    expect(container.querySelectorAll('path')).toHaveLength(1)
  })

  it('draws again when its size changes and once the fonts are in', async () => {
    let notify = () => {}
    const disconnect = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          notify = cb
        }
        observe() {}
        disconnect = disconnect
      },
    )
    let fontsReady = () => {}
    Object.defineProperty(document, 'fonts', {
      configurable: true,
      value: { ready: new Promise<void>((r) => (fontsReady = r)) },
    })
    try {
      const rects = { ...RECTS }
      placeNodes(rects)
      const { unmount } = show({
        jobs: [job('a'), job('b', { after: ['a'] })],
      })
      const d = () =>
        screen
          .getByTestId('job-graph-edges')
          .querySelector('path')
          ?.getAttribute('d')
      expect(d()).toBe('M112 30 C162 30 162 60 212 60')
      rects.b = [322, 60, 100, 40]
      act(() => notify())
      expect(d()).toBe('M112 30 C212 30 212 60 312 60')
      rects.b = [222, 120, 100, 40]
      await act(async () => {
        fontsReady()
        await Promise.resolve()
      })
      expect(d()).toBe('M112 30 C162 30 162 120 212 120')
      // The same places draw nothing new
      act(() => notify())
      expect(d()).toBe('M112 30 C162 30 162 120 212 120')
      unmount()
      expect(disconnect).toHaveBeenCalled()
      // A measure after it went does nothing
      notify()
    } finally {
      Reflect.deleteProperty(document, 'fonts')
    }
  })

  it("shows a hidden workspace's job as Hidden, never its title, and dims one outside the filter", () => {
    show({
      jobs: [
        job('a', { workspace: 'w1' }),
        job('s', { title: 'Secret', workspace: 'h', after: ['a'] }),
        job('o', { workspace: 'w2', after: ['a'] }),
      ],
      filter: 'ws:w1',
      hidden: new Set(['h']),
    })
    expect(screen.queryByText(/Secret/)).toBeNull()
    const hidden = screen.getByText('Hidden')
    expect(hidden).toHaveAttribute('data-node', 's')
    expect(hidden.tagName).toBe('DIV')
    const o = screen.getByRole('button', { name: 'job o' })
    expect(o).toHaveClass('opacity-60')
    expect(o).toHaveAttribute('title', 'Not among the jobs shown')
    expect(o).toHaveAccessibleDescription(/Not among the jobs shown/)
    expect(
      screen.getByRole('button', { name: 'job a' }),
    ).toHaveAccessibleDescription(/Unlocks: Hidden, job o/)
  })

  it('gives a view-only device nothing to press', () => {
    render(
      <JobGraph
        jobs={[job('a'), job('b', { after: ['a'], workspace: 'w2' })]}
        filter="none"
        hidden={NO_IDS}
        onShowColumns={vi.fn()}
      />,
    )
    expect(screen.queryByRole('button')).toBeNull()
    expect(
      screen.getByRole('article', { name: 'job a' }),
    ).toHaveAccessibleDescription('To do · Ready to startUnlocks: job b')
    expect(screen.getByRole('article', { name: 'job b' })).toHaveAttribute(
      'title',
      'Not among the jobs shown',
    )
    expect(screen.getByRole('article', { name: 'job a' })).not.toHaveAttribute(
      'title',
    )
  })

  it('counts the jobs with no dependency, and sends to the columns', () => {
    const { onShowColumns } = show()
    const line = screen.getByText(/other job has no dependency/)
    expect(line).toHaveTextContent(
      '1 other job has no dependency: see it in Columns',
    )
    fireEvent.click(within(line).getByRole('button', { name: 'Columns' }))
    expect(onShowColumns).toHaveBeenCalled()
    expect(screen.queryByText(/waiting for you/)).toBeNull()
  })

  it('says when no job waits on another, and how many wait on a dialog', () => {
    show({
      jobs: [
        job('a', { state: 'active', live: { status: 'blocked' } }),
        job('b', { state: 'review', live: { status: 'blocked' } }),
      ],
    })
    expect(screen.getByText('No job waits on another yet')).toBeVisible()
    expect(screen.queryByTestId('job-graph-block')).toBeNull()
    expect(
      screen.getByText(/2 other jobs have no dependency/),
    ).toHaveTextContent(
      '2 other jobs have no dependency: see them in Columns · 2 of them are waiting for you',
    )
  })

  it('shows nothing below an empty graph with no job at all', () => {
    show({ jobs: [] })
    expect(screen.getByText('No job waits on another yet')).toBeVisible()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('shows an indented outline on a phone, a job waiting on two once', () => {
    media.mobile = true
    const { onSelect } = show()
    expect(screen.queryByTestId('job-graph-block')).toBeNull()
    const outline = screen.getByTestId('job-graph-outline')
    const rows = within(outline).getAllByRole('listitem')
    expect(
      rows.map((r) => [
        r.style.paddingInlineStart,
        r.textContent?.startsWith('→')
          ? r.textContent
          : within(r).getByRole('button').getAttribute('aria-label'),
      ]),
    ).toEqual([
      ['0rem', 'job a'],
      ['1.25rem', 'job b'],
      ['2.5rem', 'job d'],
      ['1.25rem', 'job c'],
      ['2.5rem', '→ job d, see above'],
      ['0rem', 'job x'],
      ['1.25rem', '→ job d, see above'],
    ])
    fireEvent.click(screen.getByRole('button', { name: 'job c' }))
    expect(onSelect).toHaveBeenCalledWith(CHAIN[2])
  })

  it("names a hidden job's ref row by the common label", () => {
    media.mobile = true
    show({
      jobs: [
        job('a'),
        job('b'),
        job('s', { title: 'Secret', workspace: 'h', after: ['a', 'b'] }),
        job('e', { after: ['s'] }),
      ],
      hidden: new Set(['h']),
    })
    expect(screen.queryByText(/Secret/)).toBeNull()
    expect(screen.getByText('Hidden')).toHaveAttribute('data-node', 's')
    expect(screen.getByText('→ Hidden, see above')).toBeVisible()
  })

  it('speaks Vietnamese', () => {
    media.mobile = true
    renderWithLocale(
      <JobGraph
        jobs={[
          job('a', { title: 'Sửa\u200b đăng nhập' }),
          job('b', { after: ['a'] }),
          job('c', { after: ['a', 'b'] }),
          job('z', { live: { status: 'blocked' }, state: 'active' }),
        ]}
        filter="all"
        hidden={NO_IDS}
        onShowColumns={vi.fn()}
      />,
      'vi',
    )
    expect(
      screen.getByRole('region', { name: 'Các việc đang chờ việc khác' }),
    ).toBeVisible()
    expect(screen.getByText(`→ ${'job c'}, xem ở trên`)).toBeVisible()
    expect(
      screen.getByRole('article', {
        name: visibleUnsafe('Sửa\u200b đăng nhập'),
      }),
    ).toHaveAccessibleDescription(
      'Chưa làm · Có thể bắt đầuXong việc này thì chạy được: job b, job c',
    )
    expect(
      screen.getByText(/Còn 1 việc không phụ thuộc việc nào/),
    ).toHaveTextContent(
      'Còn 1 việc không phụ thuộc việc nào, xem ở Cột · trong đó 1 việc đang chờ bạn',
    )
  })
})

describe('the approval of a chain', () => {
  const run = { kind: 'claude' }
  const jobs = [
    job('h', { run, workspace: 'secret' }),
    job('a', { run, after: ['h'] }),
    job('b', { after: ['a'] }),
    job('x', { state: 'done' }),
    job('y', { after: ['x'] }),
  ]
  const buttons = () =>
    screen.queryAllByRole('button', { name: /^Approve the chain of/ })

  afterEach(() => {
    media.mobile = false
  })

  it.each([false, true])('opens from its part (phone: %s)', (mobile) => {
    media.mobile = mobile
    const onApproveChain = vi.fn()
    show({ jobs, hidden: new Set(['secret']), onApproveChain })
    // The first job shown names it, never one of a hidden workspace
    expect(buttons().map((b) => b.getAttribute('aria-label'))).toEqual([
      'Approve the chain of job a',
    ])
    expect(buttons()[0]).toHaveTextContent('3 jobs')
    fireEvent.click(buttons()[0])
    expect(onApproveChain).toHaveBeenCalledWith('a')
  })

  it('is absent where this browser may not approve', () => {
    show({ jobs })
    expect(buttons()).toEqual([])
  })
})
