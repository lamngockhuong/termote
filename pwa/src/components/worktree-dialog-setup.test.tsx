import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  RequestError,
  type WorktreeList,
  type WorktreeSetupInfo,
} from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { MAX_TEARDOWN_MS } from '../utils/worktree-setup'
import { WorktreeDialog, WorktreeRemoveDialog } from './worktree-dialog'

const api = vi.hoisted(() => ({ setup: vi.fn(), log: vi.fn() }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  getWorktreeSetup: (id: string) => api.setup(id),
  getSetupLog: (id: string) => api.log(id),
}))

const t = tFor('en')

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  api.setup.mockReset()
  api.log.mockReset()
})

const INFO: WorktreeSetupInfo = {
  repoName: 'repo',
  entry: {
    copy: ['.env.local'],
    symlink: [],
    setup: ['pnpm install'],
    teardown: ['docker compose down'],
    setupTimeout: 10,
    teardownTimeout: 3,
    updated: 'u1',
  },
  readOnly: false,
  serverPath: '/usr/bin',
  herdrPlugin: null,
  canGrant: true,
  defaults: { setupTimeout: 10, teardownTimeout: 5 },
}

const LIST: WorktreeList = {
  repoName: 'repo',
  branches: ['main', 'feat/x'],
  worktrees: [
    {
      path: '/repo',
      branch: 'main',
      linked: false,
      openable: false,
      groupId: 'w1',
    },
    {
      path: '/wt/repo/feat-x',
      branch: 'feat/x',
      linked: true,
      openable: true,
      groupId: 'w2',
      setup: { runId: 'r1', state: 'failed', exit: 1 },
    },
    { path: '/wt/repo/old', branch: 'old', linked: true, openable: true },
  ],
}

const dialog = (mode: 'new' | 'open', setup: boolean) =>
  render(
    <WorktreeDialog
      mode={mode}
      groupId="w1"
      onClose={vi.fn()}
      onCreate={vi.fn(async () => {})}
      onOpen={vi.fn(async () => {})}
      onShow={vi.fn()}
      load={vi.fn(async () => LIST)}
      setup={setup}
    />,
  )

describe('WorktreeDialog worktree setup', () => {
  it('offers no Setup button nor run state without caps.worktreeSetup', async () => {
    dialog('open', false)
    await act(async () => {})
    expect(screen.queryByText(t('worktree.open'))).toBeNull()
    expect(screen.queryByTestId('setup-chip-setup')).toBeNull()
    expect(api.setup).not.toHaveBeenCalled()
  })

  it('opens the setup form from the New worktree dialog', async () => {
    api.setup.mockResolvedValue(INFO)
    dialog('new', true)
    await act(async () => {})
    // The new dialog reads no setup until the form opens
    expect(api.setup).not.toHaveBeenCalled()
    await act(async () => fireEvent.click(screen.getByText(t('worktree.open'))))
    expect(api.setup).toHaveBeenCalledWith('w1')
    expect(
      screen.getByRole('heading', { name: t('worktree.field.copy') }),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByText(t('common.close')))
    expect(
      screen.queryByRole('heading', { name: t('worktree.field.copy') }),
    ).toBeNull()
  })

  it('shows each linked worktree setup, its log, and Rerun where it may', async () => {
    api.setup.mockResolvedValue(INFO)
    api.log.mockResolvedValue('npm ERR! x')
    dialog('open', true)
    await act(async () => {})
    expect(screen.getByTestId('setup-chip-setup')).toHaveTextContent(
      'Setup: failed (exit 1)',
    )
    // One Rerun per linked worktree on a branch, run or not
    expect(screen.getAllByText(t('worktree.run.rerun'))).toHaveLength(2)
    // What a rerun does is said once, under the list
    expect(screen.getAllByText(t('worktree.run.rerunNote'))).toHaveLength(1)
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', {
          name: t('worktree.run.setupLogFor', { name: 'feat/x' }),
        }),
      ),
    )
    expect(api.log).toHaveBeenCalledWith('r1')
    expect(screen.getByTestId('setup-log')).toHaveTextContent('npm ERR! x')
    const log = screen.getByTestId('setup-log').closest('dialog') as HTMLElement
    fireEvent.click(
      within(log).getByRole('button', { name: t('common.close') }),
    )
    expect(screen.queryByTestId('setup-log')).toBeNull()
  })

  it('offers no Rerun without the right or without a setup to run', async () => {
    api.setup.mockResolvedValueOnce({ ...INFO, canGrant: false })
    const { unmount } = dialog('open', true)
    await act(async () => {})
    expect(screen.queryByText(t('worktree.run.rerun'))).toBeNull()
    expect(screen.queryByText(t('worktree.run.rerunNote'))).toBeNull()
    expect(screen.getByTestId('setup-chip-setup')).toBeInTheDocument()
    unmount()
    api.setup.mockResolvedValueOnce({ ...INFO, entry: null })
    dialog('open', true)
    await act(async () => {})
    expect(screen.queryByText(t('worktree.run.rerun'))).toBeNull()
    expect(screen.queryByText(t('worktree.run.rerunNote'))).toBeNull()
  })
})

const noRepos = async () => ({ repos: [], total: 0, cut: false })

describe('WorktreeRemoveDialog teardown', () => {
  const remove = (setup: boolean) => {
    const onConfirm = vi.fn()
    render(
      <WorktreeRemoveDialog
        groupId="w2"
        onConfirm={onConfirm}
        onCancel={vi.fn()}
        load={vi.fn(async () => LIST)}
        loadRepos={noRepos}
        setup={setup}
      />,
    )
    return onConfirm
  }
  // The button shows at once, disabled until the worktree is read
  const confirm = async () => {
    const button = screen.getByRole('button', { name: 'Remove worktree' })
    await waitFor(() => expect(button).toBeEnabled())
    fireEvent.click(button)
  }

  it('says the teardown runs first, and gives the request its time', async () => {
    api.setup.mockResolvedValue(INFO)
    const onConfirm = remove(true)
    await act(async () => {})
    expect(
      screen.getByText(t('worktree.remove.teardown', { count: 3 })),
    ).toBeInTheDocument()
    await confirm()
    expect(onConfirm).toHaveBeenCalledWith({
      force: false,
      path: '/wt/repo/feat-x',
      branch: 'feat/x',
      teardownMs: 180_000,
    })
  })

  it('says nothing of a teardown the repository does not have', async () => {
    api.setup.mockResolvedValue({
      ...INFO,
      entry: { ...INFO.entry, teardown: [] },
    })
    const onConfirm = remove(true)
    await act(async () => {})
    expect(screen.queryByText(/teardown runs first/)).toBeNull()
    await confirm()
    expect(onConfirm.mock.calls[0][0]).not.toHaveProperty('teardownMs')
  })

  it('allows the longest teardown when confirmed before the setup is read', async () => {
    api.setup.mockReturnValue(new Promise(() => {}))
    const onConfirm = remove(true)
    await confirm()
    expect(onConfirm.mock.calls[0][0].teardownMs).toBe(MAX_TEARDOWN_MS)
  })

  it('allows none where the setup cannot be kept, or is not offered', async () => {
    api.setup.mockRejectedValue(
      new RequestError(503, 'worktree_setup_unavailable', 'x'),
    )
    const onConfirm = remove(true)
    await act(async () => {})
    await confirm()
    expect(onConfirm.mock.calls[0][0]).not.toHaveProperty('teardownMs')
  })

  it('reads no setup without caps.worktreeSetup', async () => {
    const onConfirm = remove(false)
    await confirm()
    expect(api.setup).not.toHaveBeenCalled()
    expect(onConfirm.mock.calls[0][0]).not.toHaveProperty('teardownMs')
  })

  it('carries the time into the second ask, with force', async () => {
    const onConfirm = vi.fn()
    render(
      <WorktreeRemoveDialog
        groupId="w2"
        force={{ path: '/wt/x', branch: 'feat/x', teardownMs: 60_000 }}
        onConfirm={onConfirm}
        onCancel={vi.fn()}
        loadRepos={noRepos}
      />,
    )
    await act(async () => {})
    fireEvent.click(screen.getByRole('button', { name: 'Remove anyway' }))
    expect(onConfirm).toHaveBeenCalledWith({
      force: true,
      path: '/wt/x',
      branch: 'feat/x',
      teardownMs: 60_000,
    })
  })
})
