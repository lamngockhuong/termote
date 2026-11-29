import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { SETUP_POLL_MS } from '../hooks/use-worktree-setup'
import { tFor } from '../i18n/i18n-context'
import { WorktreeSetupLogSheet } from './worktree-setup-log-sheet'

const api = vi.hoisted(() => ({ log: vi.fn(), run: vi.fn() }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  getSetupLog: (id: string) => api.log(id),
  getSetupRun: (id: string) => api.run(id),
}))

const t = tFor('en')

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  api.log.mockReset()
  api.run.mockReset()
})
afterEach(() => vi.useRealTimers())

describe('WorktreeSetupLogSheet', () => {
  it('shows the log as text, never as HTML, with no Reload once ended', async () => {
    api.log.mockResolvedValue(
      '$ pnpm install\n<img src=x onerror=alert(1)>\n\u001b[31mred',
    )
    render(
      <WorktreeSetupLogSheet
        run={{ runId: 'r1', state: 'ok' }}
        kind="setup"
        name="feat/x"
        onClose={vi.fn()}
      />,
    )
    expect(screen.getByText(t('worktree.log.reading'))).toBeInTheDocument()
    await act(async () => {})
    const pre = screen.getByTestId('setup-log')
    expect(pre.tagName).toBe('PRE')
    expect(pre.querySelector('img')).toBeNull()
    expect(pre.textContent).toContain('<img src=x onerror=alert(1)>')
    expect(pre.textContent).toContain('⟨U+001B⟩[31mred')
    expect(api.log).toHaveBeenCalledWith('r1')
    expect(screen.getByText(t('worktree.log.setup'))).toBeInTheDocument()
    expect(screen.queryByText(t('worktree.log.reload'))).toBeNull()
  })

  it('reloads while the run goes on, and once more when it ends', async () => {
    vi.useFakeTimers()
    api.log.mockResolvedValueOnce('').mockResolvedValue('step 1\n')
    api.run.mockResolvedValue({ runId: 'r1', state: 'failed', exit: 1 })
    render(
      <WorktreeSetupLogSheet
        run={{ runId: 'r1', state: 'running' }}
        kind="teardown"
        name="feat/x"
        onClose={vi.fn()}
      />,
    )
    await act(async () => {})
    expect(screen.getByText(t('worktree.log.empty'))).toBeInTheDocument()
    expect(screen.getByText(t('worktree.log.teardown'))).toBeInTheDocument()
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.log.reload'))),
    )
    expect(screen.getByTestId('setup-log')).toHaveTextContent('step 1')
    await act(() => vi.advanceTimersByTimeAsync(SETUP_POLL_MS))
    expect(screen.getByTestId('setup-chip-teardown')).toHaveTextContent(
      'Teardown: failed (exit 1)',
    )
    expect(screen.queryByText(t('worktree.log.reload'))).toBeNull()
    expect(api.log).toHaveBeenCalledTimes(3)
  })

  it('words a refused or failed read', async () => {
    api.log.mockRejectedValueOnce(new RequestError(404, 'not_found', 'x'))
    const { unmount } = render(
      <WorktreeSetupLogSheet
        run={{ runId: 'r1', state: 'ok' }}
        kind="setup"
        name="feat/x"
        onClose={vi.fn()}
      />,
    )
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(t('errors.not_found'))
    unmount()
    api.log.mockRejectedValueOnce(new TypeError('fetch'))
    render(
      <WorktreeSetupLogSheet
        run={{ runId: 'r1', state: 'ok' }}
        kind="setup"
        name="feat/x"
        onClose={vi.fn()}
      />,
    )
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('worktree.log.failed'),
    )
  })

  it('drops a reply that arrives after it closed', async () => {
    let answer: (s: string) => void = () => {}
    api.log.mockImplementation(() => new Promise((r) => (answer = r)))
    const { unmount } = render(
      <WorktreeSetupLogSheet
        run={{ runId: 'r1', state: 'ok' }}
        kind="setup"
        name="feat/x"
        onClose={vi.fn()}
      />,
    )
    unmount()
    await act(async () => answer('late'))
    expect(screen.queryByTestId('setup-log')).toBeNull()
    let refuse: (e: unknown) => void = () => {}
    api.log.mockImplementation(() => new Promise((_, f) => (refuse = f)))
    const again = render(
      <WorktreeSetupLogSheet
        run={{ runId: 'r1', state: 'ok' }}
        kind="setup"
        name="feat/x"
        onClose={vi.fn()}
      />,
    )
    again.unmount()
    await act(async () => refuse(new Error('x')))
    expect(screen.queryByRole('alert')).toBeNull()
  })
})
