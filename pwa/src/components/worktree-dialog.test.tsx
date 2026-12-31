import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  type NestedRepos,
  RequestError,
  type WorktreeList,
} from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  WorktreeDialog,
  WorktreeRemoveDialog,
  worktreeProblem,
} from './worktree-dialog'

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
})

const LIST: WorktreeList = {
  repoName: 'repo',
  branches: ['main', 'develop', 'feat/x'],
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
    },
    { path: '/wt/repo/old', branch: 'old', linked: true, openable: true },
    { path: '/wt/repo/gone', branch: 'gone', linked: true, openable: false },
  ],
}

type DialogProps = Parameters<typeof WorktreeDialog>[0]

const defaults = (list: WorktreeList) => ({
  mode: 'new' as DialogProps['mode'],
  groupId: 'w1',
  onClose: vi.fn(),
  onCreate: vi.fn<DialogProps['onCreate']>(async () => {}),
  onOpen: vi.fn<DialogProps['onOpen']>(async () => {}),
  onShow: vi.fn(),
  load: vi.fn(async (_groupId: string) => list),
})

const setup = (
  over: Partial<ReturnType<typeof defaults>> &
    Pick<DialogProps, 'onRemove'> = {},
  list: WorktreeList = LIST,
) => {
  const props = { ...defaults(list), ...over }
  render(<WorktreeDialog {...props} />)
  return props
}

const branchInput = () =>
  screen.getByLabelText('Branch (new, or one to check out)')
const create = () => screen.getByRole('button', { name: 'Create' })
// Lets the worktree list arrive
const loaded = () => act(async () => {})

describe('WorktreeDialog — new', () => {
  it('creates from Current HEAD with the trimmed branch and label', async () => {
    const p = setup()
    await loaded()
    fireEvent.change(branchInput(), { target: { value: ' feat/new ' } })
    fireEvent.change(screen.getByLabelText('Workspace name (optional)'), {
      target: { value: ' New ' },
    })
    await act(async () => fireEvent.click(create()))
    expect(p.onCreate).toHaveBeenCalledWith(
      { groupId: 'w1', branch: 'feat/new', base: '', label: 'New' },
      expect.any(Function),
    )
    expect(p.onClose).toHaveBeenCalled()
  })

  it('creates from a base picked in the menu', async () => {
    const p = setup()
    await vi.waitFor(() =>
      screen.getByRole('button', { name: 'Base: Current HEAD' }),
    )
    fireEvent.change(branchInput(), { target: { value: 'feat/new' } })
    fireEvent.click(screen.getByRole('button', { name: 'Base: Current HEAD' }))
    fireEvent.click(screen.getByRole('radio', { name: 'develop' }))
    await act(async () => fireEvent.click(create()))
    expect(p.onCreate.mock.calls[0][0]).toMatchObject({ base: 'develop' })
  })

  it('checks the name before sending, refusing invisible characters', async () => {
    const p = setup()
    await loaded()
    await act(async () => fireEvent.click(create()))
    expect(screen.getByRole('alert')).toHaveTextContent('Enter a branch')
    for (const bad of ['-x', 'a‮b', 'a​b', 'a b']) {
      fireEvent.change(branchInput(), { target: { value: bad } })
      await act(async () => fireEvent.click(create()))
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Not a valid branch name',
      )
    }
    expect(p.onCreate).not.toHaveBeenCalled()
  })

  it('checks the workspace name before sending', async () => {
    const p = setup()
    await loaded()
    fireEvent.change(branchInput(), { target: { value: 'feat/new' } })
    fireEvent.change(screen.getByLabelText('Workspace name (optional)'), {
      target: { value: 'a;' },
    })
    await act(async () => fireEvent.click(create()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      "This workspace name can't be used",
    )
    expect(p.onCreate).not.toHaveBeenCalled()
  })

  it('refuses a long workspace name, and sends once while sending', async () => {
    let finish = () => {}
    const onCreate = vi.fn<DialogProps['onCreate']>(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve
        }),
    )
    setup({ onCreate })
    await loaded()
    fireEvent.change(branchInput(), { target: { value: 'feat/new' } })
    const label = screen.getByLabelText('Workspace name (optional)')
    fireEvent.change(label, { target: { value: 'é'.repeat(33) } })
    await act(async () => fireEvent.click(create()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Use at most 64 bytes for the label',
    )
    fireEvent.change(label, { target: { value: 'ok' } })
    const form = branchInput().closest('form')!
    fireEvent.submit(form)
    fireEvent.submit(form)
    expect(onCreate).toHaveBeenCalledTimes(1)
    await act(async () => finish())
  })

  it('a reply lost on the way is worded generically', async () => {
    const lost = vi.fn<DialogProps['onCreate']>(async () => {
      throw new TypeError('fetch')
    })
    setup({ onCreate: lost })
    await loaded()
    fireEvent.change(branchInput(), { target: { value: 'feat/new' } })
    await act(async () => fireEvent.click(create()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not change the worktree',
    )
  })

  it('a refusal after Cancel shows nothing', async () => {
    let fail = () => {}
    const onCreate = vi.fn<DialogProps['onCreate']>(
      () =>
        new Promise<void>((_, reject) => {
          fail = () => reject(new RequestError(409, 'create_failed', 'x'))
        }),
    )
    const p = setup({ onCreate })
    await loaded()
    fireEvent.change(branchInput(), { target: { value: 'feat/new' } })
    fireEvent.click(create())
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await act(async () => fail())
    expect(p.onClose).toHaveBeenCalledTimes(1)
  })

  it('says why the list could not be read, and still offers Create', async () => {
    setup({
      load: vi.fn(async (_groupId: string): Promise<WorktreeList> => {
        throw new RequestError(409, 'not_git', 'x')
      }),
    })
    await loaded()
    expect(
      screen.getByText('This workspace is not in a git repository'),
    ).toBeInTheDocument()
    expect(create()).toBeEnabled()
  })

  it.each([
    ['worktree_failed', 'Could not read the worktrees'],
    ['worktree_folder_moved', /^The folder of this repository was renamed/],
  ])(
    'says of a list refused with %s that reading failed',
    async (code, text) => {
      setup({
        load: vi.fn(async (_groupId: string): Promise<WorktreeList> => {
          throw new RequestError(409, code, 'x')
        }),
      })
      await loaded()
      expect(screen.getByText(text)).toBeInTheDocument()
      expect(screen.queryByText('Could not change the worktree')).toBeNull()
    },
  )

  it('disables the base for an existing branch and sends none', async () => {
    const p = setup()
    await loaded()
    fireEvent.click(screen.getByRole('button', { name: 'Base: Current HEAD' }))
    fireEvent.click(screen.getByRole('radio', { name: 'develop' }))
    fireEvent.change(branchInput(), { target: { value: 'feat/x' } })
    expect(
      screen.getByText('Checks out the existing branch; base is not used'),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Base:/ })).toBeNull()
    await act(async () => fireEvent.click(create()))
    expect(p.onCreate.mock.calls[0][0]).toMatchObject({ base: '' })
  })

  it('resets the base on branch_exists and keeps what was typed', async () => {
    const onCreate = vi.fn<DialogProps['onCreate']>(async () => {
      throw new RequestError(409, 'branch_exists', 'exists')
    })
    const p = setup({ onCreate })
    await loaded()
    fireEvent.change(branchInput(), { target: { value: 'elsewhere' } })
    fireEvent.click(screen.getByRole('button', { name: 'Base: Current HEAD' }))
    fireEvent.click(screen.getByRole('radio', { name: 'main' }))
    await act(async () => fireEvent.click(create()))
    expect(screen.getByRole('alert')).toHaveTextContent(
      worktreeProblem('branch_exists', tFor('en')),
    )
    expect(branchInput()).toHaveValue('elsewhere')
    expect(
      screen.getByText('Checks out the existing branch; base is not used'),
    ).toBeInTheDocument()
    expect(p.onClose).not.toHaveBeenCalled()
    await act(async () => fireEvent.click(create()))
    expect(onCreate.mock.calls[1][0]).toMatchObject({ base: '' })
  })

  it('offers to open the worktree a failed create found', async () => {
    const onCreate = vi.fn<DialogProps['onCreate']>(async () => {
      throw new RequestError(409, 'create_failed', 'git')
    })
    const p = setup({ onCreate })
    await loaded()
    fireEvent.change(branchInput(), { target: { value: 'old' } })
    await act(async () => fireEvent.click(create()))
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Open it' })),
    )
    expect(p.onOpen).toHaveBeenCalledWith('old', expect.any(Function))
  })

  it('a reply after Cancel selects nothing', async () => {
    let finish = () => {}
    const onCreate = vi.fn<DialogProps['onCreate']>(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve
        }),
    )
    const p = setup({ onCreate })
    await loaded()
    fireEvent.change(branchInput(), { target: { value: 'feat/new' } })
    fireEvent.click(create())
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    const isOpen = onCreate.mock.calls[0][1]
    expect(isOpen()).toBe(false)
    await act(async () => finish())
    expect(p.onClose).toHaveBeenCalledTimes(1)
  })

  it('filters a long base list', async () => {
    const branches = Array.from({ length: 20 }, (_, i) => `b${i}`)
    setup({}, { ...LIST, branches })
    await loaded()
    fireEvent.click(screen.getByRole('button', { name: 'Base: Current HEAD' }))
    fireEvent.change(screen.getByLabelText('Filter branches'), {
      target: { value: 'b1' },
    })
    // b1, b10..b19, and Current HEAD
    expect(screen.getAllByRole('radio')).toHaveLength(12)
  })
})

describe('WorktreeDialog — open', () => {
  it('lists the openable worktrees and selects one already open', async () => {
    const p = setup({ mode: 'open' })
    await vi.waitFor(() => screen.getByRole('button', { name: /feat\/x/ }))
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    expect(screen.queryByText('gone')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /feat\/x/ }))
    expect(p.onShow).toHaveBeenCalledWith('w2')
    expect(p.onOpen).not.toHaveBeenCalled()
  })

  it('lists worktrees sent without their folders by branch alone', async () => {
    const noPaths: WorktreeList = {
      ...LIST,
      worktrees: LIST.worktrees.map(({ path: _, ...w }) => w),
    }
    const p = setup({ mode: 'open' }, noPaths)
    await vi.waitFor(() => screen.getByRole('button', { name: /old/ }))
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    expect(screen.queryByText(/\/wt\//)).toBeNull()
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: /old/ })),
    )
    expect(p.onOpen).toHaveBeenCalledWith('old', expect.any(Function))
  })

  it('opens a closed one', async () => {
    const p = setup({ mode: 'open' })
    await vi.waitFor(() => screen.getByRole('button', { name: /old/ }))
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: /old/ })),
    )
    expect(p.onOpen).toHaveBeenCalledWith('old', expect.any(Function))
    // Still open when the reply came
    expect(p.onOpen.mock.calls[0][1]()).toBe(true)
    expect(p.onClose).toHaveBeenCalled()
  })

  describe('removing from the list', () => {
    const REMOVABLE: WorktreeList = {
      ...LIST,
      worktrees: LIST.worktrees.map((w) =>
        w.branch === 'old' ? { ...w, removable: true } : w,
      ),
    }
    const removeOf = (name: string) =>
      screen.queryByRole('button', { name: `Remove worktree ${name}` })

    it('offers it on an open one, and on a closed one the server can remove', async () => {
      const onRemove = vi.fn()
      const p = setup({ mode: 'open', onRemove }, REMOVABLE)
      await loaded()
      fireEvent.click(removeOf('feat/x')!)
      fireEvent.click(removeOf('old')!)
      expect(onRemove.mock.calls.map(([w]) => w.branch)).toEqual([
        'feat/x',
        'old',
      ])
      // The list stays, and nothing was opened by it
      expect(p.onClose).not.toHaveBeenCalled()
      expect(p.onShow).not.toHaveBeenCalled()
      expect(p.onOpen).not.toHaveBeenCalled()
    })

    it('offers none for a closed one an older server cannot remove', async () => {
      setup({ mode: 'open', onRemove: vi.fn() })
      await loaded()
      expect(removeOf('feat/x')).toBeInTheDocument()
      expect(removeOf('old')).toBeNull()
    })

    it('offers none without folders, nor without a handler', async () => {
      setup(
        { mode: 'open', onRemove: vi.fn() },
        {
          ...REMOVABLE,
          worktrees: REMOVABLE.worktrees.map(({ path: _, ...w }) => w),
        },
      )
      await loaded()
      expect(removeOf('feat/x')).toBeNull()
      cleanup()
      setup({ mode: 'open' }, REMOVABLE)
      await loaded()
      expect(removeOf('old')).toBeNull()
    })

    it('shows one being removed, tells what went wrong, and reads the list again', async () => {
      const props = {
        ...defaults(REMOVABLE),
        mode: 'open' as const,
        onRemove: vi.fn(),
      }
      const { rerender } = render(
        <WorktreeDialog
          {...props}
          version={0}
          removing={new Set(['/wt/repo/old'])}
        />,
      )
      await loaded()
      expect(removeOf('old')).toBeDisabled()
      expect(screen.getByRole('button', { name: /^old/ })).toBeDisabled()
      expect(screen.getByText('Removing…')).toBeInTheDocument()
      expect(removeOf('feat/x')).toBeEnabled()
      props.load.mockResolvedValue({
        ...REMOVABLE,
        worktrees: REMOVABLE.worktrees.filter((w) => w.branch !== 'old'),
      })
      rerender(
        <WorktreeDialog
          {...props}
          version={1}
          removing={new Set()}
          notice="Teardown: failed"
        />,
      )
      expect(screen.getByRole('alert')).toHaveTextContent('Teardown: failed')
      await waitFor(() => expect(removeOf('old')).toBeNull())
      expect(props.load).toHaveBeenCalledTimes(2)
    })
  })

  it('tells what a removal said in New worktree too', async () => {
    render(
      <WorktreeDialog
        {...defaults(LIST)}
        mode="new"
        notice="Teardown: failed"
      />,
    )
    await loaded()
    expect(screen.getByRole('alert')).toHaveTextContent('Teardown: failed')
  })

  it('a list that comes after the box is gone is dropped', async () => {
    let arrive!: (l: WorktreeList) => void
    const load = vi.fn(
      () => new Promise<WorktreeList>((resolve) => (arrive = resolve)),
    )
    setup({ mode: 'open', load })
    cleanup()
    await act(async () => arrive(LIST))
    expect(screen.queryByRole('listitem')).toBeNull()
  })

  it('ignores an entry without a branch', async () => {
    const p = setup(
      { mode: 'open' },
      {
        ...LIST,
        worktrees: [
          { path: '/wt/repo/headless', linked: true, openable: true },
        ],
      },
    )
    await vi.waitFor(() => screen.getByRole('button', { name: /headless/ }))
    fireEvent.click(screen.getByRole('button', { name: /headless/ }))
    expect(p.onOpen).not.toHaveBeenCalled()
    expect(p.onShow).not.toHaveBeenCalled()
  })

  it('says when there is none', async () => {
    setup({ mode: 'open' }, { ...LIST, worktrees: [LIST.worktrees[0]] })
    expect(
      await screen.findByText(
        'No other worktrees. Create one with New worktree',
      ),
    ).toBeInTheDocument()
  })

  it('words a refused list', async () => {
    setup({
      mode: 'open',
      load: vi.fn(async (_groupId: string): Promise<WorktreeList> => {
        throw new RequestError(409, 'not_git', 'not git')
      }),
    })
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This workspace is not in a git repository',
    )
  })
})

const NO_REPOS: NestedRepos = { repos: [], total: 0, cut: false }

describe('WorktreeRemoveDialog', () => {
  const renderRemove = (
    over: Partial<Parameters<typeof WorktreeRemoveDialog>[0]> = {},
    list: WorktreeList = LIST,
  ) => {
    const props = {
      groupId: 'w2',
      onConfirm: vi.fn(),
      onCancel: vi.fn(),
      load: vi.fn(async () => list),
      loadRepos: vi.fn(async (): Promise<NestedRepos> => NO_REPOS),
      ...over,
    }
    render(<WorktreeRemoveDialog {...props} />)
    return props
  }

  // The button shows at once, disabled until the worktree is read
  const enabledRemove = async () => {
    const button = screen.getByRole('button', { name: 'Remove worktree' })
    await waitFor(() => expect(button).toBeEnabled())
    return button
  }

  it('names the checkout Herdr reports and sends it', async () => {
    const p = renderRemove()
    expect(
      await screen.findByText('Remove worktree "feat/x"?'),
    ).toBeInTheDocument()
    // Terminals end first on Windows, even without force (#395)
    expect(screen.getByText('/wt/repo/feat-x').parentElement).toHaveTextContent(
      'Ends its terminals, deletes /wt/repo/feat-x and closes its workspace.',
    )
    // In full, where the title may be cut short
    expect(screen.getByText('feat/x', { selector: 'span' })).toBeInTheDocument()
    fireEvent.click(await enabledRemove())
    expect(p.onConfirm).toHaveBeenCalledWith({
      force: false,
      path: '/wt/repo/feat-x',
      branch: 'feat/x',
    })
  })

  describe('a worktree no workspace shows', () => {
    const closed = { path: '/wt/repo/old', branch: 'old' }
    const CLOSED: WorktreeList = {
      ...LIST,
      worktrees: [
        LIST.worktrees[0],
        { ...closed, linked: true, openable: true, removable: true },
      ],
    }

    it('names it, not the workspace the request goes through', async () => {
      const p = renderRemove({ groupId: 'w1', closed }, CLOSED)
      expect(
        await screen.findByText('Remove worktree "old"?'),
      ).toBeInTheDocument()
      const line = screen.getByText('/wt/repo/old').parentElement
      expect(line).toHaveTextContent('Deletes /wt/repo/old.')
      expect(line).not.toHaveTextContent('terminals')
      fireEvent.click(await enabledRemove())
      expect(p.loadRepos).toHaveBeenCalledWith('w1', 'old')
      expect(p.onConfirm).toHaveBeenCalledWith({
        force: false,
        ...closed,
        closed: true,
      })
    })

    it('offers no Remove once it was opened', async () => {
      renderRemove(
        { groupId: 'w1', closed },
        {
          ...CLOSED,
          worktrees: [
            { ...closed, linked: true, openable: true, groupId: 'w9' },
          ],
        },
      )
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'This worktree changed; look again',
      )
      expect(
        screen.getByRole('button', { name: 'Remove worktree' }),
      ).toBeDisabled()
    })

    it('asks a second time without speaking of terminals', async () => {
      const p = renderRemove({
        groupId: 'w1',
        force: { ...closed, closed: true },
      })
      expect(screen.getByText(/They are lost\.$/)).toBeInTheDocument()
      const button = screen.getByRole('button', { name: 'Remove anyway' })
      await waitFor(() => expect(button).toBeEnabled())
      fireEvent.click(button)
      expect(p.loadRepos).toHaveBeenCalledWith('w1', 'old')
      expect(p.onConfirm).toHaveBeenCalledWith({
        force: true,
        ...closed,
        closed: true,
      })
    })
  })

  it('shows unsafe characters in the path', async () => {
    renderRemove(
      {},
      {
        ...LIST,
        worktrees: [{ ...LIST.worktrees[1], path: '/wt/a‮b', branch: 'feat/x' }],
      },
    )
    expect(await screen.findByText('/wt/a⟨U+202E⟩b')).toBeInTheDocument()
  })

  it('names a checkout on no branch by its folder', async () => {
    const p = renderRemove(
      {},
      {
        ...LIST,
        worktrees: [
          {
            path: '/wt/repo/detached/',
            linked: true,
            openable: false,
            groupId: 'w2',
          },
          { path: '/', linked: true, openable: false, groupId: 'w9' },
        ],
      },
    )
    expect(
      await screen.findByText('Remove worktree "detached"?'),
    ).toBeInTheDocument()
    fireEvent.click(await enabledRemove())
    expect(p.onConfirm).toHaveBeenCalledWith({
      force: false,
      path: '/wt/repo/detached/',
      branch: '',
    })
  })

  it('names a Windows checkout by its folder and sends its path as is', async () => {
    const path = 'C:\\Users\\me\\.herdr\\worktrees\\repo\\detached\\'
    const p = renderRemove(
      {},
      {
        ...LIST,
        worktrees: [{ path, linked: true, openable: false, groupId: 'w2' }],
      },
    )
    expect(
      await screen.findByText('Remove worktree "detached"?'),
    ).toBeInTheDocument()
    expect(screen.getByText(path)).toBeInTheDocument()
    fireEvent.click(await enabledRemove())
    expect(p.onConfirm).toHaveBeenCalledWith({ force: false, path, branch: '' })
  })

  it('names the root folder as it is', async () => {
    renderRemove(
      { groupId: 'w9' },
      {
        ...LIST,
        worktrees: [
          { path: '/', linked: true, openable: false, groupId: 'w9' },
        ],
      },
    )
    expect(await screen.findByText('Remove worktree "/"?')).toBeInTheDocument()
  })

  it('offers no Remove for a workspace Herdr does not manage', async () => {
    renderRemove({ groupId: 'w1' })
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Herdr does not manage this worktree',
    )
    expect(
      screen.getByRole('button', { name: 'Remove worktree' }),
    ).toBeDisabled()
  })

  it('offers no Remove for a worktree listed without its folder', async () => {
    const noPaths: WorktreeList = {
      ...LIST,
      worktrees: LIST.worktrees.map(({ path: _, ...w }) => w),
    }
    const p = renderRemove({}, noPaths)
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Remove worktree' }),
    ).toBeDisabled()
    expect(p.onConfirm).not.toHaveBeenCalled()
  })

  it('keeps one dialog open from the read to the question', async () => {
    let resolve!: (l: WorktreeList) => void
    const p = renderRemove({
      load: vi.fn(() => new Promise<WorktreeList>((r) => (resolve = r))),
    })
    const reading = screen.getByRole('dialog', { name: 'Remove worktree' })
    // Nothing to remove yet: the button shows, but cannot be pressed
    const remove = screen.getByRole('button', { name: 'Remove worktree' })
    expect(remove).toBeDisabled()
    fireEvent.click(remove)
    expect(p.onConfirm).not.toHaveBeenCalled()
    await act(async () => resolve(LIST))
    // The same dialog, not a new one that opens again
    expect(
      screen.getByRole('dialog', { name: 'Remove worktree "feat/x"?' }),
    ).toBe(reading)
    expect(remove).toBeEnabled()
    // Enter answers it, as when the list was there on open
    expect(remove).toHaveFocus()
  })

  it('says it is reading only once the read is slow', () => {
    vi.useFakeTimers()
    try {
      renderRemove({ load: vi.fn(() => new Promise<WorktreeList>(() => {})) })
      const line = screen.getByText('Reading the worktree…')
      expect(line).toHaveClass('invisible')
      act(() => vi.advanceTimersByTime(150))
      expect(line).not.toHaveClass('invisible')
    } finally {
      vi.useRealTimers()
    }
  })

  it('says why when the list cannot be read', async () => {
    renderRemove({
      load: vi.fn(async () => {
        throw new RequestError(409, 'busy', 'x')
      }),
    })
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Another worktree change is still running; try again',
    )
    expect(
      screen.getByRole('button', { name: 'Remove worktree' }),
    ).toBeDisabled()
  })

  it('asks a second time with force, for the same checkout', async () => {
    const p = renderRemove({
      force: { path: '/wt/repo/feat-x', branch: 'feat/x' },
    })
    expect(screen.getByText(/uncommitted or untracked changes/)).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus()
    const again = screen.getByRole('button', { name: 'Remove anyway' })
    expect(again).toBeDisabled()
    await waitFor(() => expect(again).toBeEnabled())
    fireEvent.click(again)
    expect(p.onConfirm).toHaveBeenCalledWith({
      force: true,
      path: '/wt/repo/feat-x',
      branch: 'feat/x',
    })
    expect(p.load).not.toHaveBeenCalled()
  })

  const UNREAD = /^Termote could not check for other git repositories/

  describe.each([
    ['the first question', undefined, 'Remove worktree'],
    [
      'the second one',
      { path: '/wt/repo/feat-x', branch: 'feat/x' },
      'Remove anyway',
    ],
  ])('git repositories in ignored folders, in %s', (_, force, label) => {
    const button = () => screen.getByRole('button', { name: label })

    it('names them before Remove can be pressed', async () => {
      let resolve!: (r: NestedRepos) => void
      const p = renderRemove({
        force,
        loadRepos: vi.fn(() => new Promise<NestedRepos>((r) => (resolve = r))),
      })
      await act(async () => {})
      expect(p.loadRepos).toHaveBeenCalledWith('w2')
      expect(
        screen.getByText(
          'Looking for git repositories in folders git ignores…',
        ),
      ).toBeInTheDocument()
      expect(button()).toBeDisabled()
      await act(async () =>
        resolve({
          repos: ['plans/a\u202eb/', 'plans/demo/'],
          total: 2,
          cut: false,
        }),
      )
      const note = screen.getByRole('alert')
      expect(note).toHaveTextContent(
        'It also deletes 2 other git repositories or linked worktrees, in folders git ignores: their files, and any git history stored inside the deleted folder, commits never pushed included.',
      )
      expect(note).toHaveTextContent('plans/a⟨U+202E⟩b/')
      expect(note).toHaveTextContent('plans/demo/')
      expect(note).not.toHaveTextContent('more')
      // Enter does not answer it; a click does
      expect(button()).toBeEnabled()
      expect(button()).not.toHaveFocus()
      fireEvent.click(button())
      expect(p.onConfirm).toHaveBeenCalledWith({
        force: !!force,
        path: '/wt/repo/feat-x',
        branch: 'feat/x',
      })
    })

    it('says it is looking only once that is slow', async () => {
      vi.useFakeTimers()
      try {
        renderRemove({
          force,
          loadRepos: vi.fn(() => new Promise<NestedRepos>(() => {})),
        })
        // The worktree itself is read by now
        await act(async () => {})
        const line = screen.getByRole('status')
        expect(line).toHaveTextContent(
          'Looking for git repositories in folders git ignores…',
        )
        expect(line).toHaveClass('invisible')
        act(() => vi.advanceTimersByTime(149))
        expect(line).toHaveClass('invisible')
        act(() => vi.advanceTimersByTime(1))
        expect(line).not.toHaveClass('invisible')
        expect(button()).toBeDisabled()
      } finally {
        vi.useRealTimers()
      }
    })

    it('names ten and counts the others', async () => {
      const repos = Array.from({ length: 20 }, (_, i) => `ig/${i}/`)
      renderRemove({
        force,
        loadRepos: vi.fn(async () => ({ repos, total: 25, cut: false })),
      })
      expect(await screen.findByText('and 15 more')).toBeInTheDocument()
      expect(screen.getAllByRole('listitem')).toHaveLength(10)
    })

    it('says when not every folder was checked', async () => {
      renderRemove({
        force,
        loadRepos: vi.fn(async () => ({
          repos: ['ig/a/'],
          total: 1,
          cut: true,
        })),
      })
      const note = await screen.findByRole('alert')
      expect(note).toHaveTextContent('It also deletes 1 other git repository')
      expect(note).toHaveTextContent('there may be more')
    })

    it.each<[string, () => Promise<NestedRepos>]>([
      [
        'the read failed',
        async () => {
          throw new RequestError(404, 'not_found', 'an older server')
        },
      ],
      [
        'the list was cut before any name',
        async () => ({ repos: [], total: 0, cut: true }),
      ],
    ])('says it does not know when %s, and still removes', async (_, load) => {
      const p = renderRemove({ force, loadRepos: vi.fn(load) })
      expect(await screen.findByText(UNREAD)).toBeInTheDocument()
      await waitFor(() => expect(button()).toBeEnabled())
      expect(button()).not.toHaveFocus()
      fireEvent.click(button())
      expect(p.onConfirm).toHaveBeenCalledTimes(1)
    })

    it('waits again when it turns to another worktree', async () => {
      const loadRepos = vi.fn(
        (id: string): Promise<NestedRepos> =>
          id === 'w2' ? Promise.resolve(NO_REPOS) : new Promise(() => {}),
      )
      const load = async (): Promise<WorktreeList> => ({
        ...LIST,
        worktrees: [LIST.worktrees[1], { ...LIST.worktrees[2], groupId: 'w3' }],
      })
      const onConfirm = vi.fn()
      const dialog = (groupId: string, path: string) => (
        <WorktreeRemoveDialog
          groupId={groupId}
          force={force && { path, branch: 'b' }}
          onConfirm={onConfirm}
          onCancel={vi.fn()}
          load={load}
          loadRepos={loadRepos}
        />
      )
      const { rerender } = render(dialog('w2', '/wt/repo/feat-x'))
      await waitFor(() => expect(button()).toBeEnabled())
      rerender(dialog('w3', '/wt/repo/old'))
      expect(button()).toBeDisabled()
      await act(async () => {})
      expect(loadRepos).toHaveBeenLastCalledWith('w3')
      expect(button()).toBeDisabled()
      fireEvent.click(button())
      expect(onConfirm).not.toHaveBeenCalled()
    })

    it('says nothing when there is none', async () => {
      renderRemove({ force })
      await waitFor(() => expect(button()).toBeEnabled())
      expect(screen.queryByRole('alert')).toBeNull()
      expect(screen.queryByRole('status')).toBeNull()
    })
  })
})

describe('worktreeProblem', () => {
  it.each([
    ['invalid_name', 'Not a valid branch name'],
    ['dirty', 'Could not change the worktree'],
    ['changed', 'This worktree changed; look again'],
    ['unknown', 'The change is still running; check the list in a moment'],
    ['unknown_group', 'It no longer exists; the list was refreshed'],
    ['busy', 'Another worktree change is still running; try again'],
    ['unsupported', 'This backend cannot manage worktrees'],
    [
      'branch_clash',
      'Another branch is named like a folder of this one, or this one of it (test and test/x cannot both exist). Pick another name',
    ],
    [
      'in_use',
      'A program still has a file open in the worktree. Its workspaces were closed and nothing was deleted; close that program and remove again',
    ],
    ['', 'Could not change the worktree'],
  ])('%s', (code, message) => {
    expect(worktreeProblem(code, tFor('en'))).toBe(message)
  })
})
