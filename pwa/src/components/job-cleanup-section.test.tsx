import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { mockCleanUp, waits, unsaved } = vi.hoisted(() => ({
  mockCleanUp: vi.fn(),
  waits: vi.fn(),
  unsaved: vi.fn(),
}))
vi.mock('../hooks/use-media-query', () => ({ useIsMobile: () => false }))
vi.mock('../hooks/use-jobs', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-jobs')>()),
  cleanUpJob: (...a: unknown[]) => mockCleanUp(...a),
  cleanupWaits: (id: string) => waits(id),
  useCleanupUnsaved: (id: string) => unsaved(id),
}))

import { type Job, RequestError } from '../hooks/use-mux-api'
import type { Session } from '../types/session'
import { JobCleanupSection } from './job-cleanup-section'

const NOW = Date.parse('2026-11-23T10:00:00Z')
const NAME = 'Finish and clean up'
const HIDDEN = String.fromCharCode(0x200b)

const job = (over: Partial<Job> = {}): Job => ({
  id: 'a',
  title: 'Fix login',
  state: 'review',
  updated: 'u1',
  live: { status: 'idle', lastTs: '2026-11-23T09:55:00Z' },
  worktree: {
    branch: 'fix/login',
    dir: '/wt/login',
    groupId: 'w9',
  },
  cleanup: { tab: { name: 'claude', group: 'web' }, worktree: true },
  ...over,
})

const button = (name: string) => screen.getByRole('button', { name })
// The dialog's confirm has the button's own name, and comes after it
const confirm = async () => {
  const all = screen.getAllByRole('button', { name: NAME })
  await act(async () => fireEvent.click(all[all.length - 1]))
}

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  })
  mockCleanUp.mockReset()
  waits.mockReset().mockReturnValue(false)
  unsaved.mockReset().mockReturnValue(false)
})

describe('JobCleanupSection', () => {
  it('names what goes, with Cancel focused, and cleans up on a yes', async () => {
    const j = job()
    mockCleanUp.mockResolvedValue({ ...j, state: 'done', cleanup: undefined })
    const { rerender } = render(<JobCleanupSection job={j} now={NOW} />)
    fireEvent.click(button(NAME))
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveTextContent('Closes the tab claude in web')
    expect(dialog).toHaveTextContent(/worktree \/wt\/login .* git ignores/)
    expect(dialog).toHaveTextContent('Deletes the branch fix/login if')
    expect(dialog).toHaveTextContent('Marks the job done')
    expect(dialog).not.toHaveTextContent('has not read')
    expect(button('Cancel')).toHaveFocus()
    fireEvent.click(button('Cancel'))
    expect(mockCleanUp).not.toHaveBeenCalled()

    fireEvent.click(button(NAME))
    await confirm()
    expect(mockCleanUp).toHaveBeenCalledWith(j)
    // The snapshot may still show the tab for a moment: not offered again
    rerender(<JobCleanupSection job={job({ state: 'done' })} now={NOW} />)
    expect(screen.queryByRole('button', { name: NAME })).toBeNull()
    expect(screen.getByRole('status')).toHaveTextContent(
      'The job was cleaned up',
    )
  })

  describe('a tab nobody named', () => {
    const cleanup = { tab: { key: '@6', name: '6', group: 'web' } }
    const session = (over: Partial<Session> = {}): Session => ({
      id: '$1:6',
      key: '@6',
      name: '6',
      icon: '',
      description: '',
      autoName: 'Fix the login bug',
      ...over,
    })
    const dialogFor = (over: Partial<Job>, sessions?: Session[]) => {
      const view = render(
        <JobCleanupSection
          job={job({ cleanup, ...over })}
          now={NOW}
          sessions={sessions}
        />,
      )
      fireEvent.click(button(NAME))
      return view
    }

    it('goes by the name it shows, its hidden characters seen', () => {
      dialogFor({}, [
        session({ id: 'x', key: '@5', autoName: 'Another tab' }),
        session({ autoName: `Fix the${HIDDEN} login bug` }),
      ])
      expect(screen.getByRole('dialog')).toHaveTextContent(
        'Closes the tab Fix the⟨U+200B⟩ login bug in web',
      )
    })

    it("keeps the server's name for one named, gone or without a key", () => {
      const old = { cleanup: { tab: { name: '6', group: 'web' } } }
      for (const [over, sessions] of [
        [{}, [session({ autoName: undefined, name: 'old name' })]],
        [{}, [session({ key: '@7' })]],
        [{}, undefined],
        // An older server names no key, and neither does its tab
        [old, [session({ key: undefined })]],
      ] as const) {
        const { unmount } = dialogFor(over, sessions && [...sessions])
        expect(screen.getByRole('dialog')).toHaveTextContent(
          'Closes the tab 6 in web',
        )
        unmount()
      }
    })

    it('keeps the name it asked about, and sends the job as it was', async () => {
      mockCleanUp.mockResolvedValue(job())
      const j = job({ cleanup })
      const { rerender } = render(
        <JobCleanupSection job={j} now={NOW} sessions={[session()]} />,
      )
      fireEvent.click(button(NAME))
      rerender(
        <JobCleanupSection
          job={j}
          now={NOW}
          sessions={[session({ autoName: 'Something else' })]}
        />,
      )
      expect(screen.getByRole('dialog')).toHaveTextContent('Fix the login bug')
      await confirm()
      expect(mockCleanUp).toHaveBeenCalledWith(j)
    })
  })

  it('names only what is left', () => {
    const cleanup = { tab: { name: `a${HIDDEN}b`, group: 'web' } }
    render(
      <JobCleanupSection job={job({ state: 'failed', cleanup })} now={NOW} />,
    )
    fireEvent.click(button(NAME))
    const dialog = screen.getByRole('dialog')
    // A hidden character in a name shows
    expect(dialog).toHaveTextContent('a⟨U+200B⟩b')
    expect(dialog).not.toHaveTextContent('worktree')
    expect(dialog).not.toHaveTextContent('Marks the job done')
  })

  it('names the worktree that stays, which the job did not make', () => {
    const cleanup = {
      tab: { name: 'claude', group: 'web' },
      worktreeLeft: true,
    }
    render(<JobCleanupSection job={job({ cleanup })} now={NOW} />)
    fireEvent.click(button(NAME))
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveTextContent('Closes the tab claude in web')
    expect(dialog).toHaveTextContent(
      'Keeps the worktree /wt/login (branch fix/login)',
    )
    expect(dialog).not.toHaveTextContent('Deletes')
  })

  it('names no tab when only the worktree is left', () => {
    render(
      <JobCleanupSection
        job={job({ cleanup: { worktree: true } })}
        now={NOW}
      />,
    )
    fireEvent.click(button(NAME))
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveTextContent('Deletes the worktree /wt/login')
    expect(dialog).not.toHaveTextContent('Closes the tab')
  })

  it('warns of an answer not read, and sends the job as the dialog showed it', async () => {
    const at = (lastTs: string) => ({
      live: { status: 'idle' as const, unread: true, lastTs },
    })
    const shown = job(at('2026-11-23T09:55:00Z'))
    mockCleanUp.mockRejectedValue(
      new RequestError(409, 'finish_new_turn', 'newer'),
    )
    const { rerender } = render(<JobCleanupSection job={shown} now={NOW} />)
    fireEvent.click(button(NAME))
    expect(screen.getByRole('dialog')).toHaveTextContent(
      /has not read the agent's last answer \(5/,
    )
    // A read of the jobs meanwhile brings a newer answer
    rerender(
      <JobCleanupSection
        job={job({ updated: 'u2', ...at('2026-11-23T09:59:00Z') })}
        now={NOW}
      />,
    )
    await confirm()
    expect(mockCleanUp).toHaveBeenCalledWith(shown)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The agent answered again after this was shown',
    )
    expect(button(NAME)).toBeEnabled()
  })

  it('warns without a time when the server gives none', () => {
    const live = { status: 'idle' as const, unread: true }
    render(<JobCleanupSection job={job({ live })} now={NOW} />)
    fireEvent.click(button(NAME))
    expect(screen.getByRole('dialog')).toHaveTextContent(
      "has not read the agent's last answer. Read it",
    )
  })

  it('leaves what waits for one more yes to its own notice', async () => {
    mockCleanUp.mockRejectedValueOnce(
      new RequestError(409, 'finish_worktree_env', 'files'),
    )
    waits.mockReturnValue(true)
    const { rerender } = render(<JobCleanupSection job={job()} now={NOW} />)
    fireEvent.click(button(NAME))
    await confirm()
    expect(waits).toHaveBeenCalledWith('a')
    expect(screen.queryByRole('alert')).toBeNull()
    const envConfirm = { files: ['a.local'], at: 'x', user: true }
    rerender(<JobCleanupSection job={job({ envConfirm })} now={NOW} />)
    expect(screen.queryByRole('button', { name: NAME })).toBeNull()
  })

  it('says a refusal nothing waits on: too many files to confirm', async () => {
    mockCleanUp.mockRejectedValueOnce(
      new RequestError(409, 'finish_worktree_env', 'more than 200'),
    )
    render(<JobCleanupSection job={job()} now={NOW} />)
    fireEvent.click(button(NAME))
    await confirm()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'git repositories that git ignores, which removing it would delete',
    )
  })

  it('says a folder git cannot read, with nothing to confirm', async () => {
    mockCleanUp.mockRejectedValueOnce(
      new RequestError(409, 'finish_worktree_unreadable', 'folder'),
    )
    waits.mockReturnValue(true)
    render(<JobCleanupSection job={job()} now={NOW} />)
    fireEvent.click(button(NAME))
    await confirm()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Git could not read every folder in the worktree, so nothing was closed or deleted',
    )
  })

  it('says a cleanup that was not saved, until the job is done', async () => {
    unsaved.mockReturnValue(true)
    const left = job({ cleanup: undefined })
    const { rerender, container } = render(
      <JobCleanupSection job={left} now={NOW} />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Mark it done yourself')
    // One finished already has nothing to mark
    rerender(<JobCleanupSection job={{ ...left, state: 'done' }} now={NOW} />)
    expect(screen.getByRole('alert')).toHaveTextContent(
      "the job's record could not be updated",
    )
    unsaved.mockReturnValue(false)
    rerender(<JobCleanupSection job={{ ...left, state: 'done' }} now={NOW} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('offers the cleanup again once the job has another agent', async () => {
    const agent = (key: string) => ({ key, paneId: key, kind: 'claude' })
    const j = job({ agent: agent('w1:p1') })
    mockCleanUp.mockResolvedValue(j)
    const { rerender } = render(<JobCleanupSection job={j} now={NOW} />)
    fireEvent.click(button(NAME))
    await confirm()
    expect(screen.queryByRole('button', { name: NAME })).toBeNull()
    rerender(
      <JobCleanupSection job={{ ...j, agent: agent('w1:p2') }} now={NOW} />,
    )
    expect(button(NAME)).toBeEnabled()
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('does not claim one that went right while it was not saved', async () => {
    mockCleanUp.mockResolvedValue(job())
    unsaved.mockReturnValue(true)
    render(<JobCleanupSection job={job()} now={NOW} />)
    fireEvent.click(button(NAME))
    await confirm()
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('says it may still go on without an answer', async () => {
    mockCleanUp.mockRejectedValueOnce(new Error('network'))
    render(<JobCleanupSection job={job()} now={NOW} />)
    fireEvent.click(button(NAME))
    await confirm()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'the cleanup may still be going on',
    )
  })

  it('shows nothing for a job that left nothing', () => {
    const { container } = render(
      <JobCleanupSection job={job({ cleanup: undefined })} now={NOW} />,
    )
    expect(container).toBeEmptyDOMElement()
  })
})
