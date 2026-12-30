import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetJobs } from '../hooks/use-jobs'
import type { Ask } from '../hooks/use-mux-api'
import { ChatAsks } from './chat-asks'

const api = vi.hoisted(() => ({
  fetchAsks: vi.fn(),
  fetchJobs: vi.fn(),
  answerAsk: vi.fn(),
  dismissAsk: vi.fn(),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchAsks: () => api.fetchAsks(),
  fetchJobs: () => api.fetchJobs(),
  answerAsk: (id: string, a: unknown) => api.answerAsk(id, a),
  dismissAsk: (id: string, u: string) => api.dismissAsk(id, u),
}))

const ask = (id: string, over: Partial<Ask> = {}): Ask => ({
  id,
  state: 'open',
  text: `question ${id}`,
  choices: ['Yes', 'No'],
  agent: { key: 'k', paneId: '%1', kind: 'claude', ref: 'web:claude' },
  created: '2026-11-24T09:55:00Z',
  updated: `${id}-1`,
  live: { status: 'running', paneId: '%1', ref: 'web:claude' },
  ...over,
})

const settle = () => act(async () => {})

describe('ChatAsks', () => {
  beforeEach(() => {
    resetJobs()
    api.fetchAsks.mockReset()
    api.fetchJobs.mockReset()
    api.answerAsk.mockReset()
    api.dismissAsk.mockReset()
  })
  afterEach(() => resetJobs())

  it("shows only the open questions of this pane's running orchestrator", async () => {
    api.fetchAsks.mockResolvedValue({
      asks: [
        ask('Q1'),
        ask('Q2', { live: { status: 'running', paneId: '%2' } }),
        ask('Q3', { live: { status: 'gone', paneId: '%1' } }),
        ask('Q4', { state: 'answered', live: undefined }),
      ],
      readOnly: false,
    })
    render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    expect(screen.getByRole('article', { name: 'Q1' })).toBeInTheDocument()
    expect(screen.queryByRole('article', { name: 'Q2' })).toBeNull()
    expect(screen.queryByRole('article', { name: 'Q3' })).toBeNull()
    expect(screen.queryByRole('article', { name: 'Q4' })).toBeNull()
    // Its card sits in the chat's column
    expect(
      screen.getByRole('article', { name: 'Q1' }).closest('section'),
    ).toHaveClass('mx-auto', 'max-w-[960px]')
  })

  it("lists this pane's answers still on their way, or given up on", async () => {
    api.fetchAsks.mockResolvedValue({
      asks: [
        ask('Q1', { state: 'answered', live: undefined, delivery: 'pending' }),
        ask('Q2', {
          state: 'answered',
          live: undefined,
          delivery: 'undeliverable',
        }),
        ask('Q3', {
          state: 'answered',
          live: undefined,
          delivery: 'pending',
          agent: { key: 'k2', paneId: '%2', kind: 'claude' },
        }),
      ],
      readOnly: false,
    })
    render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    expect(
      screen.getAllByTestId('ask-delivery').map((li) => li.textContent),
    ).toEqual([
      'Q1 answered; typed in once the agent is at rest',
      'Q2 answered, but it could not be typed in for the agent; tell it in its terminal',
    ])
  })

  it("waits while the pane's agent has a dialog open, and shows again once it closes", async () => {
    api.fetchAsks.mockResolvedValue({ asks: [ask('Q1')], readOnly: false })
    const { rerender } = render(
      <ChatAsks paneId="%1" clockOffset={0} dialogOpen />,
    )
    await settle()
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    rerender(<ChatAsks paneId="%1" clockOffset={0} dialogOpen={false} />)
    expect(screen.getByRole('article', { name: 'Q1' })).toBeInTheDocument()
  })

  it('names its pane by the title its tab shows', async () => {
    api.fetchAsks.mockResolvedValue({ asks: [ask('Q1')], readOnly: false })
    const session = {
      id: 't1',
      name: '3',
      autoName: 'Fix the login',
      icon: '',
      description: '',
      panes: [{ id: '%1', label: 'claude', hasAgent: true }],
    }
    render(<ChatAsks paneId="%1" session={session} clockOffset={0} />)
    await settle()
    expect(screen.getByText('Asked from Fix the login')).toBeInTheDocument()
  })

  it('names neither the tab nor the workspace of a hidden one', async () => {
    api.fetchAsks.mockResolvedValue({
      asks: [
        ask('Q1'),
        ask('Q2', { state: 'answered', live: undefined, delivery: 'pending' }),
      ],
      readOnly: false,
    })
    const session = {
      id: 't1',
      name: '3',
      autoName: 'Fix the login',
      icon: '',
      description: '',
      groupId: 'w1',
      panes: [{ id: '%1', label: 'claude', hasAgent: true }],
    }
    const { container } = render(
      <ChatAsks
        paneId="%1"
        session={session}
        clockOffset={0}
        hiddenGroupIds={new Set(['w1'])}
      />,
    )
    await settle()
    expect(screen.getByText('Asked from Hidden')).toBeInTheDocument()
    expect(screen.getByTestId('ask-delivery')).toHaveTextContent('Q2')
    expect(container).not.toHaveTextContent('Fix the login')
    expect(container).not.toHaveTextContent('web:claude')
  })

  it('hides its questions for now, and names its own pane without a link', async () => {
    api.fetchAsks.mockResolvedValue({ asks: [ask('Q1')], readOnly: false })
    render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    expect(screen.queryByRole('button', { name: /^Open pane/ })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Hide for now' }))
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Show 1 question' }))
    expect(screen.getByRole('article', { name: 'Q1' })).toBeInTheDocument()
  })

  it("leaves out the questions about a hidden workspace's jobs", async () => {
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1', { job: 'a' }), ask('Q2', { job: 'b' })],
      readOnly: false,
    })
    api.fetchJobs.mockResolvedValue({
      jobs: [
        { id: 'a', title: 'a', state: 'todo', updated: '', workspace: 'w2' },
        { id: 'b', title: 'b', state: 'todo', updated: '', workspace: 'w1' },
      ],
      readOnly: false,
      canGrant: false,
      serverNow: '',
    })
    render(
      <ChatAsks paneId="%1" clockOffset={0} hiddenGroupIds={new Set(['w2'])} />,
    )
    await settle()
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    expect(screen.queryByText('question Q1')).toBeNull()
    // The oldest one left is the one shown
    expect(screen.getByRole('article', { name: 'Q2' })).toBeInTheDocument()
  })

  it('answers one here, then keeps the note that it went out', async () => {
    api.fetchAsks.mockResolvedValue({ asks: [ask('Q1')], readOnly: false })
    api.answerAsk.mockResolvedValue({
      ask: ask('Q1', { state: 'answered', live: undefined }),
      queued: false,
    })
    render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'No' }))
    })
    expect(api.answerAsk).toHaveBeenCalledWith('Q1', {
      choice: 2,
      updated: 'Q1-1',
    })
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    expect(screen.getByRole('status')).toBeInTheDocument()
  })

  it('keeps the note that an answer went out in its own pane', async () => {
    api.fetchAsks.mockResolvedValue({ asks: [ask('Q1')], readOnly: false })
    api.answerAsk.mockResolvedValue({
      ask: ask('Q1', { state: 'answered', live: undefined }),
      queued: false,
    })
    const { container, rerender } = render(
      <ChatAsks paneId="%1" clockOffset={0} />,
    )
    await settle()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'No' }))
    })
    expect(screen.getByRole('status')).toBeInTheDocument()
    // The chat view stays mounted while another pane is opened in it
    rerender(<ChatAsks paneId="%2" clockOffset={0} />)
    expect(screen.queryByRole('status')).toBeNull()
    expect(container.firstElementChild?.firstElementChild).toBeEmptyDOMElement()
  })

  it("does not carry a pane's hidden or unfolded questions to another", async () => {
    const other = { live: { status: 'running' as const, paneId: '%2' } }
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1'), ask('Q2'), ask('Q3', other), ask('Q4', other)],
      readOnly: false,
    })
    const { rerender } = render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    fireEvent.click(
      screen.getByRole('button', { name: 'Show 1 more question' }),
    )
    expect(screen.getByRole('article', { name: 'Q2' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Hide for now' }))
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    rerender(<ChatAsks paneId="%2" clockOffset={0} />)
    expect(screen.getByRole('article', { name: 'Q3' })).toBeInTheDocument()
    expect(screen.queryByRole('article', { name: 'Q4' })).toBeNull()
  })

  it('dismisses one here, its card gone and the next one shown', async () => {
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1'), ask('Q2')],
      readOnly: false,
    })
    api.dismissAsk.mockResolvedValue({
      ask: ask('Q1', { state: 'dismissed', live: undefined }),
    })
    render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss Q1' }))
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    })
    expect(api.dismissAsk).toHaveBeenCalledWith('Q1', 'Q1-1')
    expect(screen.queryByRole('article', { name: 'Q1' })).toBeNull()
    expect(screen.getByRole('article', { name: 'Q2' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Q1 dismissed')
  })

  it('shows the oldest question only, the others behind a toggle', async () => {
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1'), ask('Q2'), ask('Q3')],
      readOnly: false,
    })
    render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    expect(screen.getByRole('article', { name: 'Q1' })).toBeInTheDocument()
    expect(screen.queryByRole('article', { name: 'Q2' })).toBeNull()
    const toggle = screen.getByRole('button', {
      name: 'Show 2 more questions',
    })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(toggle)
    expect(screen.getByRole('article', { name: 'Q2' })).toBeInTheDocument()
    expect(screen.getByRole('article', { name: 'Q3' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Show only the first' }))
    expect(screen.queryByRole('article', { name: 'Q3' })).toBeNull()
  })

  it('points at the questions hidden below, and scrolls to them', async () => {
    api.fetchAsks.mockResolvedValue({
      asks: [ask('Q1'), ask('Q2')],
      readOnly: false,
    })
    const { container } = render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    const box = container.firstElementChild?.firstElementChild as HTMLElement
    const scrollBy = vi.fn()
    box.scrollBy = scrollBy as typeof box.scrollBy
    Object.defineProperty(box, 'scrollHeight', { value: 600 })
    Object.defineProperty(box, 'clientHeight', { value: 300 })
    const label = 'Scroll to the questions below'
    expect(screen.queryByRole('button', { name: label })).toBeNull()
    fireEvent.scroll(box)
    fireEvent.click(screen.getByRole('button', { name: label }))
    expect(scrollBy).toHaveBeenCalledWith({ top: 240, behavior: 'smooth' })
    box.scrollTop = 300
    fireEvent.scroll(box)
    expect(screen.queryByRole('button', { name: label })).toBeNull()
  })

  it('measures again when the box or its content is resized', async () => {
    let fire = () => {}
    const observe = vi.fn()
    const disconnect = vi.fn()
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          fire = cb
        }
        observe = observe
        disconnect = disconnect
      },
    )
    try {
      api.fetchAsks.mockResolvedValue({
        asks: [ask('Q1'), ask('Q2')],
        readOnly: false,
      })
      const { container, unmount } = render(
        <ChatAsks paneId="%1" clockOffset={0} />,
      )
      await settle()
      const box = container.firstElementChild?.firstElementChild as HTMLElement
      // The box and its section
      expect(observe).toHaveBeenCalledWith(box)
      expect(observe).toHaveBeenCalledWith(box.firstElementChild)
      Object.defineProperty(box, 'scrollHeight', { value: 600 })
      Object.defineProperty(box, 'clientHeight', { value: 300 })
      act(() => fire())
      expect(
        screen.getByRole('button', { name: 'Scroll to the questions below' }),
      ).toBeInTheDocument()
      unmount()
      expect(disconnect).toHaveBeenCalled()
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('offers no toggle for a single question', async () => {
    api.fetchAsks.mockResolvedValue({ asks: [ask('Q1')], readOnly: false })
    render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    expect(screen.queryByRole('button', { name: /more question/ })).toBeNull()
  })

  it('shows nothing for another pane, nor on a view-only device', async () => {
    api.fetchAsks.mockResolvedValue({ asks: [ask('Q1')], readOnly: false })
    const { container, unmount } = render(
      <ChatAsks paneId="%9" clockOffset={0} />,
    )
    await settle()
    expect(container.firstElementChild?.firstElementChild).toBeEmptyDOMElement()
    unmount()
    resetJobs()
    api.fetchAsks.mockResolvedValue({
      asks: [{ id: 'Q1', state: 'open', created: '' }],
      readOnly: true,
    })
    const view = render(<ChatAsks paneId="%1" clockOffset={0} />)
    await settle()
    expect(
      view.container.firstElementChild?.firstElementChild,
    ).toBeEmptyDOMElement()
  })
})
