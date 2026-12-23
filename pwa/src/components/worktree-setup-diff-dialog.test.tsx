import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  RequestError,
  type WorktreeSetupProposal,
  type WorktreeSetupView,
} from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  SetupDiffTable,
  WorktreeSetupDiffDialog,
} from './worktree-setup-diff-dialog'
import { WorktreeSetupProposalBar } from './worktree-setup-proposal-bar'

const api = vi.hoisted(() => ({ apply: vi.fn(), dismiss: vi.fn() }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  applyWorktreeSetupProposal: ({ id }: { id: string }) => api.apply(id),
  dismissWorktreeSetupProposal: (id: string) => api.dismiss(id),
}))

const t = tFor('en')

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  api.apply.mockReset()
  api.dismiss.mockReset()
})

const LONG = `pnpm install --frozen-lockfile && ${'x'.repeat(3000)} && echo done`
const RLO = String.fromCodePoint(0x202e)

const view = (over: Partial<WorktreeSetupView> = {}): WorktreeSetupView => ({
  copy: [],
  symlink: [],
  setup: [],
  teardown: [],
  setupTimeout: 10,
  teardownTimeout: 5,
  updated: 'u1',
  ...over,
})

const proposal = (
  over: Partial<WorktreeSetupProposal> = {},
): WorktreeSetupProposal => ({
  id: 'p1',
  repoName: 'repo',
  entry: view({
    copy: ['.env.local'],
    setup: ['pnpm install', LONG, `echo ${RLO}1000`],
    setupTimeout: 15,
  }),
  current: view({ setup: ['pnpm install', 'make old'] }),
  stale: false,
  expiresAt: '2026-11-29T10:15:00Z',
  canGrant: true,
  ...over,
})

const open = (
  over: Partial<WorktreeSetupProposal> = {},
  replaced?: 'newer' | 'gone',
  machine?: string,
) => {
  const props = {
    proposal: proposal(over),
    replaced,
    machine,
    onClose: vi.fn(),
    onApplied: vi.fn(),
    onDismissed: vi.fn(),
  }
  render(<WorktreeSetupDiffDialog {...props} />)
  return props
}

const apply = () => screen.getByText(t('worktree.proposal.apply'))

describe('SetupDiffTable', () => {
  it('shows the check commands and timeout, and none a server does not know', () => {
    const { rerender } = render(
      <SetupDiffTable
        before={view({ check: ['pnpm test'], checkTimeout: 20 })}
        after={view({ check: ['pnpm test', LONG], checkTimeout: 40 })}
        beforeLabel="Now"
        afterLabel="Proposed"
      />,
    )
    const lines = within(screen.getByTestId('setup-diff-check')).getAllByRole(
      'listitem',
    )
    expect(lines.map((l) => l.getAttribute('data-change'))).toEqual([
      'same',
      'added',
    ])
    expect(within(lines[1]).getByText(LONG)).toBeInTheDocument()
    expect(
      screen.getByText(t('worktree.diff.minutes', { n: 40 })),
    ).toBeInTheDocument()
    rerender(
      <SetupDiffTable
        before={null}
        after={view()}
        beforeLabel="Now"
        afterLabel="Proposed"
      />,
    )
    expect(screen.queryByText(t('worktree.field.check'))).toBeNull()
    expect(screen.queryByText(t('worktree.field.checkTimeout'))).toBeNull()
  })

  it('shows every command whole, kept, added and removed marked', () => {
    render(
      <SetupDiffTable
        before={proposal().current}
        after={proposal().entry}
        beforeLabel="Now"
        afterLabel="Proposed"
      />,
    )
    const setup = screen.getByTestId('setup-diff-setup')
    const lines = within(setup).getAllByRole('listitem')
    expect(lines.map((l) => l.getAttribute('data-change'))).toEqual([
      'same',
      'added',
      'added',
      'removed',
    ])
    // Nothing cut: the long command is all there, wrapped within the view
    expect(within(lines[1]).getByText(LONG)).toBeInTheDocument()
    // A hidden character is shown, not hidden
    expect(lines[2]).toHaveTextContent('echo ⟨U+202E⟩1000')
    expect(lines[3]).toHaveTextContent('make old')
    expect(
      within(lines[1]).getByText(t('worktree.diff.added')),
    ).toBeInTheDocument()
    expect(
      within(lines[3]).getByText(t('worktree.diff.removed')),
    ).toBeInTheDocument()
    expect(screen.getByTestId('setup-diff-copy')).toHaveTextContent(
      '.env.local',
    )
    expect(screen.queryByTestId('setup-diff-teardown')).toBeNull()
    // A timeout changed is marked; one kept is not
    expect(screen.getByText('10 min').className).toContain('text-danger')
    expect(screen.getByText('15 min').className).toContain('text-success')
    for (const kept of screen.getAllByText('5 min'))
      expect(kept.className).toContain('text-fg')
  })

  it('wraps a long command within the view, its mark beside it and a rule between two', () => {
    render(
      <SetupDiffTable
        before={null}
        after={proposal().entry}
        beforeLabel="Now"
        afterLabel="Proposed"
      />,
    )
    const setup = screen.getByTestId('setup-diff-setup')
    // Nothing to scroll sideways to
    expect(setup.className).not.toMatch(/overflow-x|overflow-auto/)
    expect(setup).toHaveClass('divide-y')
    for (const line of within(setup).getAllByRole('listitem')) {
      expect(line).not.toHaveClass('w-max')
      expect(line).not.toHaveClass('whitespace-pre')
      const text = line.lastElementChild
      // Broken anywhere, its spaces kept and wrapped too; the mark keeps a
      // column of its own, so a wrapped line never starts under it
      expect(text).toHaveClass('min-w-0', 'flex-1', 'break-all')
      expect(text).toHaveClass('whitespace-break-spaces')
      expect(line.firstElementChild).toHaveClass('shrink-0')
    }
  })

  it('shows a setup that is not there as none', () => {
    render(
      <SetupDiffTable
        before={null}
        after={null}
        beforeLabel="a"
        afterLabel="b"
      />,
    )
    expect(screen.getAllByText(t('worktree.field.none'))).toHaveLength(4)
    expect(screen.getAllByText('–')).toHaveLength(4)
  })
})

describe('WorktreeSetupDiffDialog', () => {
  it('applies the proposal by its id', async () => {
    api.apply.mockResolvedValue(view())
    const props = open()
    expect(screen.getByText('repo')).toBeInTheDocument()
    await act(async () => fireEvent.click(apply()))
    expect(api.apply).toHaveBeenCalledWith('p1')
    expect(props.onApplied).toHaveBeenCalled()
  })

  it('offers no Apply to a browser that may not give a grant', () => {
    open({ canGrant: false })
    expect(apply()).toBeDisabled()
    expect(screen.getByText(t('worktree.proposal.noGrant'))).toBeInTheDocument()
  })

  it('a setup changed since the proposal: says so, asks for another', async () => {
    api.apply.mockRejectedValue(
      new RequestError(409, 'worktree_setup_conflict', 'x'),
    )
    const props = open()
    await act(async () => fireEvent.click(apply()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('worktree.proposal.stale'),
    )
    expect(apply()).toBeDisabled()
    expect(props.onApplied).not.toHaveBeenCalled()
  })

  it('a stale proposal is off from the start', () => {
    open({ stale: true })
    expect(apply()).toBeDisabled()
    expect(screen.getByText(t('worktree.proposal.stale'))).toBeInTheDocument()
  })

  it('a proposal gone: says so and turns Apply off', async () => {
    api.apply.mockRejectedValue(new RequestError(409, 'proposal_gone', 'x'))
    open()
    await act(async () => fireEvent.click(apply()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('worktree.proposal.gone'),
    )
    expect(apply()).toBeDisabled()
  })

  it('is off once replaced by a newer one or gone elsewhere', () => {
    open({}, 'newer')
    expect(apply()).toBeDisabled()
    expect(screen.getByText(t('worktree.proposal.gone'))).toBeInTheDocument()
  })

  it('words any other refusal', async () => {
    api.apply.mockRejectedValueOnce(
      new RequestError(403, 'worktree_setup_pwa_only', 'x'),
    )
    open()
    await act(async () => fireEvent.click(apply()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.worktree_setup_pwa_only'),
    )
    api.apply.mockRejectedValueOnce(new TypeError('fetch'))
    await act(async () => fireEvent.click(apply()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('worktree.proposal.failed'),
    )
  })

  it('names the machine it is for, and says a lost answer may have gone through', async () => {
    api.apply.mockRejectedValue(new Error('timed out'))
    open({}, undefined, `pi${RLO}`)
    expect(
      screen.getByText(
        t('worktree.proposal.onMachine', { machine: 'pi⟨U+202E⟩' }),
      ),
    ).toBeInTheDocument()
    await act(async () => fireEvent.click(apply()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.machine_maybe_sent'),
    )
  })

  it('dismisses on the server where it may, then here', async () => {
    api.dismiss.mockResolvedValue(undefined)
    const props = open()
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.proposal.dismiss'))),
    )
    expect(api.dismiss).toHaveBeenCalledWith('p1')
    expect(props.onDismissed).toHaveBeenCalledWith('p1')
  })

  it('dismisses here only, without the right or once gone', async () => {
    const props = open({ canGrant: false })
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.proposal.dismiss'))),
    )
    expect(api.dismiss).not.toHaveBeenCalled()
    expect(props.onDismissed).toHaveBeenCalledWith('p1')
  })

  it('keeps a proposal whose dismissal was refused', async () => {
    api.dismiss.mockRejectedValue(
      new RequestError(403, 'worktree_setup_pwa_only', 'x'),
    )
    const props = open()
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.proposal.dismiss'))),
    )
    expect(props.onDismissed).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.worktree_setup_pwa_only'),
    )
    fireEvent.click(screen.getByText(t('common.close')))
    expect(props.onClose).toHaveBeenCalled()
  })

  it('dismisses a proposal found gone without asking the server again', async () => {
    api.apply.mockRejectedValue(new RequestError(409, 'proposal_gone', 'x'))
    const props = open()
    await act(async () => fireEvent.click(apply()))
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.proposal.dismiss'))),
    )
    expect(api.dismiss).not.toHaveBeenCalled()
    expect(props.onDismissed).toHaveBeenCalledWith('p1')
  })
})

describe('WorktreeSetupProposalBar', () => {
  it('names the repository, never a command, to review or dismiss', () => {
    const onView = vi.fn()
    const onDismiss = vi.fn()
    render(
      <WorktreeSetupProposalBar
        repoName={`repo${RLO}`}
        onView={onView}
        onDismiss={onDismiss}
      />,
    )
    expect(
      screen.getByText(t('worktree.proposal.bar', { repo: 'repo⟨U+202E⟩' })),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByText(t('worktree.proposal.review')))
    fireEvent.click(screen.getByText(t('worktree.proposal.dismiss')))
    expect(onView).toHaveBeenCalled()
    expect(onDismiss).toHaveBeenCalled()
  })

  it('names the machine whose agent proposed it', () => {
    render(
      <WorktreeSetupProposalBar
        repoName="repo"
        machine={`pi${RLO}`}
        onView={vi.fn()}
        onDismiss={vi.fn()}
      />,
    )
    expect(
      screen.getByText(
        t('worktree.proposal.barMachine', {
          repo: 'repo',
          machine: 'pi⟨U+202E⟩',
        }),
      ),
    ).toBeInTheDocument()
  })
})
