import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  RequestError,
  type SetupRunRef,
  type Worktree,
} from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  SetupRunChip,
  setupRunText,
  setupRunTone,
  WorktreeSetupRow,
} from './worktree-setup-status'

const api = vi.hoisted(() => ({ rerun: vi.fn(), run: vi.fn() }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  rerunWorktreeSetup: (w: unknown) => api.rerun(w),
  getSetupRun: (id: string) => api.run(id),
}))

const t = tFor('en')

beforeEach(() => {
  api.rerun.mockReset()
  api.run.mockReset()
})

describe('SetupRunChip', () => {
  it.each([
    [{ state: 'running' }, 'Setup: running', 'running'],
    [{ state: 'ok' }, 'Setup: done', 'ok'],
    [
      { state: 'ok', warnings: 2 },
      'Setup: done with warnings (2 refused)',
      'warning',
    ],
    [{ state: 'failed', exit: 3 }, 'Setup: failed (exit 3)', 'danger'],
    [{ state: 'failed' }, 'Setup: failed', 'danger'],
    [{ state: 'timeout' }, 'Setup: timed out', 'danger'],
    [{ state: 'stopped' }, 'Setup: stopped', 'warning'],
    [{ state: 'interrupted' }, 'Setup: interrupted', 'warning'],
  ] as const)('words %j as %j', (r, text, tone) => {
    const run = { runId: 'r1', ...r } as SetupRunRef
    render(<SetupRunChip run={run} kind="setup" />)
    const chip = screen.getByTestId('setup-chip-setup')
    expect(chip).toHaveTextContent(text)
    expect(chip).toHaveAttribute('data-state', r.state)
    expect(setupRunTone(run)).toBe(tone)
    // A spinner only while it runs
    expect(chip.querySelector('svg') !== null).toBe(r.state === 'running')
    // Turned by the span around it, never the <svg> (painted every frame)
    expect(chip.querySelector('[data-motion="spin"]') !== null).toBe(
      r.state === 'running',
    )
  })

  it('names a teardown in Vietnamese too', () => {
    const run: SetupRunRef = { runId: 'r', state: 'failed', exit: 1 }
    expect(setupRunText(run, 'teardown', t)).toBe('Teardown: failed (exit 1)')
    expect(setupRunText(run, 'teardown', tFor('vi'))).toBe(
      'Dọn dẹp: lỗi (mã thoát 1)',
    )
  })
})

const WT: Worktree = {
  path: '/wt/repo/feat-x',
  branch: 'feat/x',
  linked: true,
  openable: true,
  setup: { runId: 'r1', state: 'ok' },
}

describe('WorktreeSetupRow', () => {
  it('shows nothing without a run or a rerun to offer', () => {
    const { container } = render(
      <WorktreeSetupRow
        groupId="w1"
        worktree={{ ...WT, setup: undefined }}
        canRerun={false}
      />,
    )
    expect(container).toBeEmptyDOMElement()
  })

  it('offers no Log button without onLog (a view-only device), nor Rerun without the right', () => {
    render(<WorktreeSetupRow groupId="w1" worktree={WT} canRerun={false} />)
    expect(screen.getByTestId('setup-chip-setup')).toHaveTextContent(
      'Setup: done',
    )
    expect(screen.queryByText(t('worktree.run.log'))).toBeNull()
    expect(screen.queryByText(t('worktree.run.rerun'))).toBeNull()
    expect(screen.queryByText(t('worktree.run.rerunNote'))).toBeNull()
  })

  it('offers no Rerun for a worktree listed without its folder', () => {
    render(
      <WorktreeSetupRow
        groupId="w1"
        worktree={{ ...WT, path: undefined }}
        canRerun
      />,
    )
    expect(screen.queryByText(t('worktree.run.rerun'))).toBeNull()
  })

  it('opens the log of the run', () => {
    const onLog = vi.fn()
    render(
      <WorktreeSetupRow
        groupId="w1"
        worktree={WT}
        canRerun={false}
        onLog={onLog}
      />,
    )
    fireEvent.click(
      screen.getByRole('button', {
        name: t('worktree.run.setupLogFor', { name: 'feat/x' }),
      }),
    )
    expect(onLog).toHaveBeenCalledWith(WT.setup, 'setup', 'feat/x')
  })

  it('reruns with the path and branch listed, and turns it off while it runs', async () => {
    api.rerun.mockResolvedValue({
      runId: 'r2',
      state: 'running',
      hasCommands: true,
      warnings: 0,
    })
    render(<WorktreeSetupRow groupId="w1" worktree={WT} canRerun />)
    // The list says once what a rerun does, not each row
    expect(screen.queryByText(t('worktree.run.rerunNote'))).toBeNull()
    const button = screen.getByRole('button', {
      name: t('worktree.run.rerunFor', { name: 'feat/x' }),
    })
    await act(async () => fireEvent.click(button))
    expect(api.rerun).toHaveBeenCalledWith({
      groupId: 'w1',
      path: '/wt/repo/feat-x',
      branch: 'feat/x',
    })
    expect(screen.getByTestId('setup-chip-setup')).toHaveTextContent(
      'Setup: running',
    )
    expect(button).toBeDisabled()
  })

  it('is off for a run already running', () => {
    render(
      <WorktreeSetupRow
        groupId="w1"
        worktree={{ ...WT, setup: { runId: 'r1', state: 'running' } }}
        canRerun
      />,
    )
    expect(screen.getByText(t('worktree.run.rerun'))).toBeDisabled()
  })

  it('says the setup is still running on setup_running, and words a failure without a code', async () => {
    api.rerun.mockRejectedValueOnce(new RequestError(409, 'setup_running', 'x'))
    render(<WorktreeSetupRow groupId="w1" worktree={WT} canRerun />)
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.run.rerun'))),
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.setup_running'),
    )
    api.rerun.mockRejectedValueOnce(new TypeError('fetch'))
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.run.rerun'))),
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('worktree.run.rerunFailed'),
    )
  })

  it('offers no rerun for a worktree on no branch, and names it by its folder', () => {
    const onLog = vi.fn()
    render(
      <WorktreeSetupRow
        groupId="w1"
        worktree={{ ...WT, branch: undefined }}
        canRerun
        onLog={onLog}
      />,
    )
    expect(screen.queryByText(t('worktree.run.rerun'))).toBeNull()
    fireEvent.click(screen.getByText(t('worktree.run.log')))
    expect(onLog).toHaveBeenCalledWith(WT.setup, 'setup', '/wt/repo/feat-x')
  })
})
