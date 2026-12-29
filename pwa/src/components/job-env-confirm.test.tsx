import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { mockConfirm, mockDismiss } = vi.hoisted(() => ({
  mockConfirm: vi.fn(),
  mockDismiss: vi.fn(),
}))
vi.mock('../hooks/use-media-query', () => ({ useIsMobile: () => false }))
vi.mock('../hooks/use-jobs', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-jobs')>()),
  confirmJobEnv: (...a: unknown[]) => mockConfirm(...a),
  dismissJobEnv: (...a: unknown[]) => mockDismiss(...a),
}))

import { type Job, RequestError } from '../hooks/use-mux-api'
import { JobEnvConfirmNotice } from './job-env-confirm'

const job = (files: string[]): Job => ({
  id: '0123456789abcdef',
  title: 'Fix login',
  state: 'review',
  updated: 'u1',
  live: { status: 'idle' },
  envConfirm: { files, at: '2026-11-25T09:00:00Z' },
})

const button = (name: string) => screen.getByRole('button', { name })

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  })
  mockConfirm.mockReset()
  mockDismiss.mockReset()
})

describe('JobEnvConfirmNotice', () => {
  it('names the files, asks with Cancel focused, and runs the cleanup on a yes', async () => {
    const j = job(['.env.local', 'app/.env​'])
    mockConfirm.mockResolvedValue({ ...j, state: 'done' })
    render(<JobEnvConfirmNotice job={j} canConfirm />)
    expect(
      screen.getByText(
        /removing the worktree deletes 2 \.env files git ignores/,
      ),
    ).toBeInTheDocument()
    fireEvent.click(button('Review files'))
    expect(
      screen.getByText('Delete these files with the worktree?'),
    ).toBeInTheDocument()
    expect(screen.getByText('.env.local')).toBeInTheDocument()
    // A hidden character in a name shows
    expect(screen.getByText('app/.env⟨U+200B⟩')).toBeInTheDocument()
    expect(button('Cancel')).toHaveFocus()
    await act(async () => fireEvent.click(button('Delete and clean up')))
    expect(mockConfirm).toHaveBeenCalledWith(j)
    expect(screen.getByRole('status')).toHaveTextContent(
      'The job was cleaned up',
    )
  })

  it('says one file in the singular, and Cancel sends nothing', () => {
    render(<JobEnvConfirmNotice job={job(['.env'])} canConfirm />)
    expect(
      screen.getByText(/deletes 1 \.env file git ignores/),
    ).toBeInTheDocument()
    fireEvent.click(button('Review files'))
    fireEvent.click(button('Cancel'))
    expect(mockConfirm).not.toHaveBeenCalled()
  })

  it("says the server's refusal, or that the cleanup failed", async () => {
    mockConfirm.mockRejectedValueOnce(
      new RequestError(409, 'finish_env_changed', 'changed'),
    )
    render(<JobEnvConfirmNotice job={job(['.env'])} canConfirm />)
    fireEvent.click(button('Review files'))
    await act(async () => fireEvent.click(button('Delete and clean up')))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The tabs, .env files or repositories to confirm changed. Read them again',
    )
    mockConfirm.mockRejectedValueOnce(new Error('network'))
    fireEvent.click(button('Review files'))
    await act(async () => fireEvent.click(button('Delete and clean up')))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'the cleanup may still be going on',
    )
  })

  it('confirms the request the dialog showed, not one that took its place', async () => {
    const at = (id: string, files: string[], user?: boolean): Job => ({
      ...job(files),
      envConfirm: { id, files, at: 'x', user },
    })
    mockConfirm.mockResolvedValue(job([]))
    const { rerender } = render(
      <JobEnvConfirmNotice job={at('R1', ['a.local'], true)} canConfirm />,
    )
    fireEvent.click(button('Review files'))
    rerender(
      <JobEnvConfirmNotice
        job={{ ...at('R2', ['b.local']), updated: 'u2' }}
        canConfirm
      />,
    )
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveTextContent('a.local')
    expect(dialog).not.toHaveTextContent('b.local')
    await act(async () => fireEvent.click(button('Delete and clean up')))
    // The version too: the job may have gone to another agent since
    expect(mockConfirm).toHaveBeenCalledWith(at('R1', ['a.local'], true))
  })

  it("names no orchestrator for the user's own cleanup", () => {
    const mine = (files: string[], tabs: string[]): Job => ({
      ...job(files),
      envConfirm: {
        files,
        tabs: tabs.map((id) => ({ id, key: id, name: id })),
        at: 'x',
        user: true,
      },
    })
    const { rerender } = render(
      <JobEnvConfirmNotice job={mine(['.env'], [])} canConfirm />,
    )
    expect(
      screen.getByText(/^Your cleanup waits .* deletes 1 \.env file/),
    ).toBeInTheDocument()
    fireEvent.click(button('Review files'))
    expect(
      screen.getByText(/^They are deleted for good with the worktree\. Save/),
    ).toBeInTheDocument()
    rerender(<JobEnvConfirmNotice job={mine([], ['t2'])} canConfirm />)
    expect(
      screen.getByText(/^Your cleanup waits .* closes 1 other tab/),
    ).toBeInTheDocument()
    expect(screen.queryByText(/orchestrator/)).toBeNull()
  })

  it('dismisses the ask, saying a refusal', async () => {
    const j = job(['.env'])
    mockDismiss.mockResolvedValueOnce(j)
    render(<JobEnvConfirmNotice job={j} canConfirm />)
    await act(async () => fireEvent.click(button('Dismiss')))
    expect(mockDismiss).toHaveBeenCalledWith(j)
    expect(screen.queryByRole('alert')).toBeNull()
    mockDismiss.mockRejectedValueOnce(
      new RequestError(403, 'finish_env_pwa_only', 'no'),
    )
    await act(async () => fireEvent.click(button('Dismiss')))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Only you confirm this, in the app signed in with the password or a paired device',
    )
    mockDismiss.mockRejectedValueOnce(new Error('network'))
    await act(async () => fireEvent.click(button('Dismiss')))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not reach the server',
    )
  })

  it('offers no confirm where this browser may not give one', () => {
    render(<JobEnvConfirmNotice job={job(['.env'])} canConfirm={false} />)
    expect(screen.queryByRole('button')).toBeNull()
    expect(
      screen.getByText(
        'Confirm this in the app signed in with the password or a paired device',
      ),
    ).toBeInTheDocument()
  })

  it('names the idle tabs to close, and closes them on a yes', async () => {
    const j: Job = {
      ...job([]),
      envConfirm: {
        files: [],
        tabs: [
          { id: 'w9:t2', key: 'k92', name: 'build​' },
          { id: 'w9:t3', key: 'k93', name: '' },
        ],
        at: 'x',
      },
    }
    mockConfirm.mockResolvedValue({ ...j, state: 'done' })
    render(<JobEnvConfirmNotice job={j} canConfirm />)
    expect(
      screen.getByText(
        /removing the worktree closes 2 other tabs of its workspace, shells waiting at their prompt/,
      ),
    ).toBeInTheDocument()
    expect(screen.queryByText(/It also deletes/)).toBeNull()
    fireEvent.click(button('Review tabs'))
    expect(
      screen.getByText('Close these tabs with the worktree?'),
    ).toBeInTheDocument()
    // A hidden character in a name shows; a tab without a name is its id
    expect(screen.getByText('build⟨U+200B⟩')).toBeInTheDocument()
    expect(screen.getByText('w9:t3')).toBeInTheDocument()
    expect(screen.getByText(/loses only what it printed/)).toBeInTheDocument()
    expect(screen.queryByText(/deleted for good/)).toBeNull()
    expect(button('Cancel')).toHaveFocus()
    await act(async () => fireEvent.click(button('Close and clean up')))
    expect(mockConfirm).toHaveBeenCalledWith(j)
  })

  it('asks once for the tabs and the files together', () => {
    const j: Job = {
      ...job(['.env']),
      envConfirm: {
        files: ['.env'],
        tabs: [{ id: 'w9:t2', key: 'k92', name: '2' }],
        at: 'x',
      },
    }
    render(<JobEnvConfirmNotice job={j} canConfirm />)
    expect(
      screen.getByText(/closes 1 other tab of its workspace, a shell/),
    ).toBeInTheDocument()
    expect(
      screen.getByText(/It also deletes 1 \.env file git ignores/),
    ).toBeInTheDocument()
    fireEvent.click(button('Review tabs and files'))
    expect(
      screen.getByText(
        'Close these tabs and delete these files with the worktree?',
      ),
    ).toBeInTheDocument()
    expect(screen.getByText('2')).toBeInTheDocument()
    expect(screen.getByText('.env')).toBeInTheDocument()
    expect(screen.getByText(/loses only what it printed/)).toBeInTheDocument()
    expect(screen.getByText(/deleted for good/)).toBeInTheDocument()
    expect(button('Delete and clean up')).toBeInTheDocument()
  })

  it('calls a repository what it is, and says what history goes', async () => {
    const j = job(['plans/demo/'])
    mockConfirm.mockResolvedValue({ ...j, state: 'done' })
    const { rerender } = render(<JobEnvConfirmNotice job={j} canConfirm />)
    expect(
      screen.getByText(/deletes 1 git repository of its own/),
    ).toBeInTheDocument()
    expect(screen.queryByText(/\.env/)).toBeNull()
    fireEvent.click(button('Review details'))
    expect(
      screen.getByText('Delete these with the worktree?'),
    ).toBeInTheDocument()
    expect(screen.getByText('plans/demo/')).toBeInTheDocument()
    expect(
      screen.getByText(
        /any git history stored inside the deleted folder, commits never pushed included/,
      ),
    ).toBeInTheDocument()
    expect(screen.getByText(/deleted for good/)).toBeInTheDocument()
    await act(async () => fireEvent.click(button('Delete and clean up')))
    expect(mockConfirm).toHaveBeenCalledWith(j)
    // The user's own cleanup
    const mine = {
      ...j,
      envConfirm: { files: ['a/', 'b/'], at: 'x', user: true },
    }
    rerender(<JobEnvConfirmNotice job={mine} canConfirm />)
    expect(
      screen.getByText(/one more yes: .* deletes 2 git repositories/),
    ).toBeInTheDocument()
  })

  it('names files, repositories and tabs apart', () => {
    const files = ['.env', 'plans/demo/']
    const { rerender } = render(
      <JobEnvConfirmNotice job={job(files)} canConfirm />,
    )
    expect(
      screen.getByText(/deletes 1 \.env file git ignores/),
    ).toBeInTheDocument()
    expect(
      screen.getByText(/It also deletes 1 git repository/),
    ).toBeInTheDocument()
    const tabs = [{ id: 'w9:t2', key: 'k92', name: '2' }]
    rerender(
      <JobEnvConfirmNotice
        job={{ ...job(files), envConfirm: { files, tabs, at: 'x' } }}
        canConfirm
      />,
    )
    expect(screen.getByText(/closes 1 other tab/)).toBeInTheDocument()
    expect(screen.getByText(/It also deletes 1 \.env file/)).toBeInTheDocument()
    fireEvent.click(button('Review details'))
    expect(
      screen.getByText(
        'Close these tabs and delete the rest with the worktree?',
      ),
    ).toBeInTheDocument()
    expect(screen.getByText('.env')).toBeInTheDocument()
    expect(screen.getByText('plans/demo/')).toBeInTheDocument()
  })

  it('reads a job without the ask as no files', () => {
    const j = { ...job([]), envConfirm: undefined }
    render(<JobEnvConfirmNotice job={j} canConfirm={false} />)
    expect(screen.getByText(/deletes 0 \.env files/)).toBeInTheDocument()
  })
})
