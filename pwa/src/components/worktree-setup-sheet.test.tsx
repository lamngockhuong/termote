import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  RequestError,
  type WorktreeSetupInfo,
  type WorktreeSetupView,
} from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { SUGGEST_DEBOUNCE_MS } from './worktree-setup-fields'
import { WorktreeSetupSheet } from './worktree-setup-sheet'

const api = vi.hoisted(() => ({
  put: vi.fn(),
  del: vi.fn(),
  suggest: vi.fn(),
  copy: vi.fn(),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  putWorktreeSetup: (...a: unknown[]) => api.put(...a),
  deleteWorktreeSetup: (...a: unknown[]) => api.del(...a),
  suggestWorktreeSetup: (...a: unknown[]) => api.suggest(...a),
}))
vi.mock('../utils/copy-text', () => ({
  copyText: (s: string) => api.copy(s),
}))

const t = tFor('en')
const RLO = String.fromCodePoint(0x202e)

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  for (const fn of Object.values(api)) fn.mockReset()
})
afterEach(() => vi.useRealTimers())

const ENTRY: WorktreeSetupView = {
  copy: ['.env.local'],
  symlink: [],
  setup: ['pnpm install', 'pnpm build'],
  teardown: [],
  setupTimeout: 10,
  teardownTimeout: 5,
  updated: 'u1',
}

const info = (over: Partial<WorktreeSetupInfo> = {}): WorktreeSetupInfo => ({
  repoName: 'repo',
  entry: ENTRY,
  readOnly: false,
  serverPath: '/usr/local/bin:/usr/bin',
  herdrPlugin: null,
  canGrant: true,
  defaults: { setupTimeout: 10, teardownTimeout: 5 },
  ...over,
})

const open = async (i: WorktreeSetupInfo | Error = info()) => {
  const load = vi.fn(async () => {
    if (i instanceof Error) throw i
    return i
  })
  const onClose = vi.fn()
  render(<WorktreeSetupSheet groupId="w1" onClose={onClose} load={load} />)
  await act(async () => {})
  return { load, onClose }
}

const section = (name: string) =>
  screen.getByRole('heading', { name }).closest('section') as HTMLElement

const addTo = (field: string, value: string) => {
  const s = section(field)
  fireEvent.change(
    within(s).getByLabelText(t('worktree.field.addLabel', { field })),
    { target: { value } },
  )
  fireEvent.click(within(s).getByText(t('worktree.field.add')))
}

const save = () => screen.getByText(t('worktree.sheet.save'))

describe('WorktreeSetupSheet', () => {
  it('reads the setup, then words a refused read', async () => {
    const { load } = await open()
    expect(load).toHaveBeenCalledWith('w1')
    expect(screen.getByText('repo')).toBeInTheDocument()
    expect(screen.getByText('pnpm build')).toBeInTheDocument()
    expect(save()).toBeDisabled()
  })

  it('words a read that failed without a code', async () => {
    await open(new Error('offline'))
    expect(screen.getByRole('alert')).toHaveTextContent(t('errors.unknown'))
  })

  it('takes only a whole number of minutes', async () => {
    await open()
    fireEvent.change(screen.getByLabelText(t('worktree.field.setupTimeout')), {
      target: { value: 'abc' },
    })
    expect(screen.getByText(t('worktree.check.range'))).toBeInTheDocument()
  })

  it('marks nothing for a refusal without problems', async () => {
    api.put.mockRejectedValueOnce(
      new RequestError(400, 'invalid_worktree_setup', 'x'),
    )
    await open()
    addTo(t('worktree.field.copy'), '.env')
    await act(async () => fireEvent.click(save()))
    expect(screen.getByText(t('worktree.sheet.problems'))).toBeInTheDocument()
    expect(screen.queryByText(t('worktree.check.server'))).toBeNull()
  })

  it('a removal refused over a setup also removed elsewhere removes with none', async () => {
    api.del
      .mockRejectedValueOnce(
        Object.assign(new RequestError(409, 'worktree_setup_conflict', 'x'), {
          current: null,
        }),
      )
      .mockResolvedValueOnce(undefined)
    await open()
    fireEvent.click(screen.getByText(t('worktree.sheet.removeSetup')))
    const dialog = screen
      .getByText(t('worktree.sheet.removeTitle', { repo: 'repo' }))
      .closest('dialog') as HTMLElement
    await act(async () =>
      fireEvent.click(
        within(dialog).getByRole('button', {
          name: t('worktree.sheet.removeSetup'),
        }),
      ),
    )
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.sheet.keepMine'))),
    )
    expect(api.del).toHaveBeenLastCalledWith('w1', '')
  })

  it('says what keeps it from being read', async () => {
    await open(new RequestError(503, 'worktree_setup_unavailable', 'x'))
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.worktree_setup_unavailable'),
    )
  })

  it('shows the fixed warnings and the PATH the commands get', async () => {
    api.copy.mockResolvedValueOnce('ok').mockResolvedValueOnce('failed')
    await open()
    expect(
      screen.getByText(t('worktree.field.symlinkWarning')),
    ).toBeInTheDocument()
    expect(
      screen.getByText(t('worktree.field.commandsWarning')),
    ).toBeInTheDocument()
    expect(screen.getByText(t('worktree.field.setupHelp'))).toBeInTheDocument()
    expect(
      screen.getByText(t('worktree.field.teardownHelp')),
    ).toBeInTheDocument()
    expect(screen.getByText('/usr/local/bin:/usr/bin')).toBeInTheDocument()
    const copy = screen.getByRole('button', {
      name: t('worktree.field.copyPath'),
    })
    await act(async () => fireEvent.click(copy))
    expect(api.copy).toHaveBeenCalledWith('/usr/local/bin:/usr/bin')
    expect(screen.getByRole('status')).toHaveTextContent(
      t('worktree.field.pathCopied'),
    )
    await act(async () => fireEvent.click(copy))
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('worktree.field.pathCopyFailed'),
    )
  })

  it('is read only for a browser that may not change it', async () => {
    await open(info({ canGrant: false }))
    expect(screen.getByText(t('worktree.sheet.noGrant'))).toBeInTheDocument()
    expect(screen.queryByText(t('worktree.sheet.save'))).toBeNull()
    expect(screen.queryByText(t('worktree.field.add'))).toBeNull()
    expect(screen.queryByText(t('worktree.sheet.removeSetup'))).toBeNull()
    expect(
      screen.getByLabelText(t('worktree.field.setupTimeout')),
    ).toBeDisabled()
    expect(
      screen.queryByRole('button', {
        name: t('worktree.field.remove', { item: 'pnpm build' }),
      }),
    ).toBeNull()
  })

  it('is read only when a newer Termote saved it', async () => {
    await open(info({ readOnly: true }))
    expect(screen.getByText(t('worktree.sheet.readOnly'))).toBeInTheDocument()
    expect(screen.queryByText(t('worktree.sheet.save'))).toBeNull()
  })

  it("names Herdr's own setup plugin, and a repository config that runs twice", async () => {
    await open(info({ herdrPlugin: { enabled: true, repoConfig: true } }))
    expect(screen.getByText(/lamngockhuong\.worktree-setup/)).toHaveTextContent(
      t('worktree.sheet.herdrRepoConfig'),
    )
  })

  it('names no plugin that is off', async () => {
    await open(info({ herdrPlugin: { enabled: false, repoConfig: true } }))
    expect(screen.queryByText(/lamngockhuong\.worktree-setup/)).toBeNull()
  })

  it('refuses a path outside the checkout and a command with a hidden character before adding', async () => {
    await open()
    const copy = t('worktree.field.copy')
    addTo(copy, '../x')
    expect(within(section(copy)).getByRole('alert')).toHaveTextContent(
      t('worktree.check.outside'),
    )
    addTo(copy, '.env.local')
    expect(within(section(copy)).getByRole('alert')).toHaveTextContent(
      t('worktree.check.twice'),
    )
    const setup = t('worktree.field.setup')
    addTo(setup, `echo ${RLO}1000`)
    expect(within(section(setup)).getByRole('alert')).toHaveTextContent(
      t('worktree.check.hidden'),
    )
    expect(save()).toBeDisabled()
  })

  it('refuses more items than a list takes', async () => {
    const many = Array.from({ length: 20 }, (_, i) => `link${i}`)
    await open(info({ entry: { ...ENTRY, symlink: many } }))
    const links = t('worktree.field.symlink')
    addTo(links, 'one-more')
    expect(within(section(links)).getByRole('alert')).toHaveTextContent(
      t('worktree.check.tooMany'),
    )
  })

  it('adds, moves and removes items, then saves over the setup read', async () => {
    const saved = { ...ENTRY, copy: ['.env.local', '.env'], updated: 'u2' }
    api.put.mockResolvedValue(saved)
    await open()
    addTo(t('worktree.field.copy'), '.env')
    addTo(t('worktree.field.setup'), '  make  ')
    fireEvent.click(
      screen.getByRole('button', {
        name: t('worktree.field.up', { item: 'make' }),
      }),
    )
    fireEvent.click(
      screen.getByRole('button', {
        name: t('worktree.field.down', { item: 'pnpm install' }),
      }),
    )
    fireEvent.click(
      screen.getByRole('button', {
        name: t('worktree.field.remove', { item: 'pnpm build' }),
      }),
    )
    fireEvent.change(
      screen.getByLabelText(t('worktree.field.teardownTimeout')),
      {
        target: { value: '7' },
      },
    )
    await act(async () => fireEvent.click(save()))
    expect(api.put).toHaveBeenCalledWith(
      'w1',
      {
        copy: ['.env.local', '.env'],
        symlink: [],
        setup: ['make', 'pnpm install'],
        teardown: [],
        setupTimeout: 10,
        teardownTimeout: 7,
      },
      'u1',
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      t('worktree.sheet.saved'),
    )
    expect(save()).toBeDisabled()
  })

  it('edits the check of a server that keeps one', async () => {
    api.put.mockResolvedValue({ ...ENTRY, updated: 'u2' })
    await open(
      info({
        entry: { ...ENTRY, check: ['pnpm test'], checkTimeout: 20 },
        defaults: { setupTimeout: 10, teardownTimeout: 5, checkTimeout: 20 },
      }),
    )
    expect(
      screen.getByText(t('worktree.field.checkWarning')),
    ).toBeInTheDocument()
    addTo(t('worktree.field.check'), 'pnpm lint')
    fireEvent.change(screen.getByLabelText(t('worktree.field.checkTimeout')), {
      target: { value: '45' },
    })
    await act(async () => fireEvent.click(save()))
    expect(api.put).toHaveBeenCalledWith(
      'w1',
      expect.objectContaining({
        check: ['pnpm test', 'pnpm lint'],
        checkTimeout: 45,
      }),
      'u1',
    )
  })

  it('marks a check command the server refused', async () => {
    api.put.mockRejectedValue(
      Object.assign(new RequestError(400, 'invalid_worktree_setup', 'x'), {
        problems: [{ field: 'check', index: 0, reason: 'x' }],
      }),
    )
    await open(
      info({ entry: { ...ENTRY, check: ['pnpm test'], checkTimeout: 20 } }),
    )
    addTo(t('worktree.field.setup'), 'make')
    await act(async () => fireEvent.click(save()))
    expect(section(t('worktree.field.check'))).toHaveTextContent(
      t('worktree.check.server'),
    )
  })

  it('shows and sends no check to a server that keeps none', async () => {
    api.put.mockResolvedValue({ ...ENTRY, updated: 'u2' })
    await open()
    expect(screen.queryByText(t('worktree.field.check'))).toBeNull()
    expect(screen.queryByLabelText(t('worktree.field.checkTimeout'))).toBeNull()
    addTo(t('worktree.field.setup'), 'make')
    await act(async () => fireEvent.click(save()))
    expect(api.put.mock.calls[0][1]).not.toHaveProperty('check')
  })

  it('sends no updated for a repository without a setup, and says an emptied one is removed', async () => {
    api.put.mockResolvedValue(null)
    await open(info({ entry: null }))
    expect(screen.queryByText(t('worktree.sheet.removeSetup'))).toBeNull()
    addTo(t('worktree.field.teardown'), 'docker compose down')
    await act(async () => fireEvent.click(save()))
    expect(api.put).toHaveBeenCalledWith(
      'w1',
      expect.objectContaining({ teardown: ['docker compose down'] }),
      '',
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      t('worktree.sheet.removed'),
    )
  })

  it('refuses a timeout out of range before sending', async () => {
    await open()
    fireEvent.change(screen.getByLabelText(t('worktree.field.setupTimeout')), {
      target: { value: '61' },
    })
    expect(screen.getByText(t('worktree.check.range'))).toBeInTheDocument()
    await act(async () => fireEvent.click(save()))
    expect(api.put).not.toHaveBeenCalled()
    expect(screen.getByText(t('worktree.sheet.fixFirst'))).toBeInTheDocument()
  })

  it('a conflict shows the setup saved now, and keeps mine over it', async () => {
    const current = { ...ENTRY, setup: ['yarn'], updated: 'u9' }
    api.put
      .mockRejectedValueOnce(
        Object.assign(new RequestError(409, 'worktree_setup_conflict', 'x'), {
          current,
        }),
      )
      .mockResolvedValueOnce({ ...current, updated: 'u10' })
    await open()
    addTo(t('worktree.field.copy'), '.env')
    await act(async () => fireEvent.click(save()))
    const alert = screen
      .getByText(t('worktree.sheet.conflict'))
      .closest('[role="alert"]') as HTMLElement
    expect(within(alert).getByText('yarn')).toBeInTheDocument()
    expect(save()).toBeDisabled()
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.sheet.keepMine'))),
    )
    expect(api.put).toHaveBeenLastCalledWith(
      'w1',
      expect.objectContaining({ copy: ['.env.local', '.env'] }),
      'u9',
    )
    expect(screen.queryByText(t('worktree.sheet.conflict'))).toBeNull()
  })

  it('a conflict can take the setup saved now instead', async () => {
    const current = { ...ENTRY, setup: ['yarn'], updated: 'u9' }
    api.put.mockRejectedValueOnce(
      Object.assign(new RequestError(409, 'worktree_setup_conflict', 'x'), {
        current,
      }),
    )
    await open()
    addTo(t('worktree.field.copy'), '.env')
    await act(async () => fireEvent.click(save()))
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.sheet.useTheirs'))),
    )
    expect(screen.queryByText(t('worktree.sheet.conflict'))).toBeNull()
    expect(screen.queryByText('.env')).toBeNull()
    expect(screen.queryByText('pnpm build')).toBeNull()
    expect(screen.getAllByText('yarn')).toHaveLength(1)
  })

  it('a conflict with a setup removed elsewhere says so', async () => {
    api.put.mockRejectedValueOnce(
      Object.assign(new RequestError(409, 'worktree_setup_conflict', 'x'), {
        current: null,
      }),
    )
    await open()
    addTo(t('worktree.field.copy'), '.env')
    await act(async () => fireEvent.click(save()))
    expect(
      screen.getByText(t('worktree.sheet.conflictGone')),
    ).toBeInTheDocument()
  })

  it("marks the items the server refused, in this browser's words", async () => {
    api.put.mockRejectedValueOnce(
      Object.assign(new RequestError(400, 'invalid_worktree_setup', 'x'), {
        problems: [
          { field: 'copy', index: 1, reason: 'a part ends with a dot' },
          { field: 'setup', index: 9, reason: 'x' },
          { field: 'setup', index: 0, reason: 'x' },
          { field: 'setup', index: 0, reason: 'again' },
          { field: 'symlink', index: -1, reason: 'up to 20 items' },
          { field: 'teardownTimeout', index: -1, reason: 'x' },
        ],
      }),
    )
    await open()
    addTo(t('worktree.field.copy'), 'dir.')
    await act(async () => fireEvent.click(save()))
    expect(screen.getByText(t('worktree.sheet.problems'))).toBeInTheDocument()
    expect(
      within(section(t('worktree.field.copy'))).getByText(
        t('worktree.check.server'),
      ),
    ).toBeInTheDocument()
    expect(
      within(section(t('worktree.field.symlink'))).getByRole('alert'),
    ).toHaveTextContent(t('worktree.check.server'))
    expect(screen.getByText(t('worktree.check.range'))).toBeInTheDocument()
    // A change clears them
    addTo(t('worktree.field.copy'), '.env')
    expect(screen.queryByText(t('worktree.check.server'))).toBeNull()
  })

  it('words any other refusal of a save', async () => {
    api.put
      .mockRejectedValueOnce(
        new RequestError(403, 'worktree_setup_pwa_only', 'x'),
      )
      .mockRejectedValueOnce(new TypeError('fetch'))
    await open()
    addTo(t('worktree.field.copy'), '.env')
    await act(async () => fireEvent.click(save()))
    expect(
      screen.getByText(t('errors.worktree_setup_pwa_only')),
    ).toBeInTheDocument()
    await act(async () => fireEvent.click(save()))
    expect(screen.getByText(t('worktree.sheet.failed'))).toBeInTheDocument()
  })

  it('keeps the setup when the ask is cancelled', async () => {
    await open()
    fireEvent.click(screen.getByText(t('worktree.sheet.removeSetup')))
    const dialog = screen
      .getByText(t('worktree.sheet.removeTitle', { repo: 'repo' }))
      .closest('dialog') as HTMLElement
    fireEvent.click(
      within(dialog).getByRole('button', { name: t('common.cancel') }),
    )
    expect(api.del).not.toHaveBeenCalled()
  })

  it('removes the setup after asking, with the updated read', async () => {
    api.del
      .mockRejectedValueOnce(
        Object.assign(new RequestError(409, 'worktree_setup_conflict', 'x'), {
          current: { ...ENTRY, updated: 'u5' },
        }),
      )
      .mockResolvedValueOnce(undefined)
    await open()
    fireEvent.click(screen.getByText(t('worktree.sheet.removeSetup')))
    const ask = screen.getByText(
      t('worktree.sheet.removeTitle', { repo: 'repo' }),
    )
    expect(ask).toBeInTheDocument()
    const dialog = ask.closest('dialog') as HTMLElement
    await act(async () =>
      fireEvent.click(
        within(dialog).getByRole('button', {
          name: t('worktree.sheet.removeSetup'),
        }),
      ),
    )
    expect(api.del).toHaveBeenCalledWith('w1', 'u1')
    expect(screen.getByText(t('worktree.sheet.conflict'))).toBeInTheDocument()
    await act(async () =>
      fireEvent.click(screen.getByText(t('worktree.sheet.keepMine'))),
    )
    expect(api.del).toHaveBeenLastCalledWith('w1', 'u5')
    expect(screen.getByRole('status')).toHaveTextContent(
      t('worktree.sheet.removed'),
    )
    expect(screen.getByText('repo')).toBeInTheDocument()
  })

  it('suggests ignored files by name, ticked into the copies, with a filter', async () => {
    vi.useFakeTimers()
    api.suggest
      .mockResolvedValueOnce({
        files: ['.env.local', '.env.test'],
        truncated: true,
      })
      .mockResolvedValueOnce({ files: [], truncated: false })
      .mockRejectedValueOnce(new TypeError('fetch'))
    await open()
    fireEvent.click(screen.getByText(t('worktree.suggest.button')))
    expect(screen.getByText(t('worktree.suggest.reading'))).toBeInTheDocument()
    await act(() => vi.advanceTimersByTimeAsync(0))
    expect(api.suggest).toHaveBeenCalledWith('w1', '')
    expect(
      screen.getByText(t('worktree.suggest.truncated')),
    ).toBeInTheDocument()
    const box = (name: string) =>
      within(
        screen
          .getByText(name, { selector: 'label span' })
          .closest('label') as HTMLElement,
      ).getByRole('checkbox')
    expect(box('.env.local')).toBeChecked()
    fireEvent.click(box('.env.test'))
    expect(box('.env.test')).toBeChecked()
    fireEvent.click(box('.env.local'))
    expect(box('.env.local')).not.toBeChecked()
    expect(
      within(section(t('worktree.field.copy'))).getAllByText('.env.test'),
    ).toHaveLength(2)
    fireEvent.change(screen.getByLabelText(t('worktree.suggest.filter')), {
      target: { value: 'zzz' },
    })
    await act(() => vi.advanceTimersByTimeAsync(SUGGEST_DEBOUNCE_MS))
    expect(api.suggest).toHaveBeenLastCalledWith('w1', 'zzz')
    expect(screen.getByText(t('worktree.suggest.none'))).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(t('worktree.suggest.filter')), {
      target: { value: 'y' },
    })
    await act(() => vi.advanceTimersByTimeAsync(SUGGEST_DEBOUNCE_MS))
    expect(screen.getByText(t('worktree.suggest.failed'))).toBeInTheDocument()
  })

  it('suggests without ticking for a browser that may not change it, and words a refusal', async () => {
    api.suggest.mockResolvedValueOnce({
      files: ['.env.test'],
      truncated: false,
    })
    await open(info({ canGrant: false }))
    fireEvent.click(screen.getByText(t('worktree.suggest.button')))
    await act(async () => {})
    expect(screen.getByRole('checkbox')).toBeDisabled()
  })

  it('words a refused suggestion by its code', async () => {
    api.suggest.mockRejectedValueOnce(
      new RequestError(503, 'worktree_setup_unavailable', 'x'),
    )
    await open()
    fireEvent.click(screen.getByText(t('worktree.suggest.button')))
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.worktree_setup_unavailable'),
    )
  })

  it('adds a symlink, and drops a suggestion overtaken by the filter', async () => {
    vi.useFakeTimers()
    let answer: (f: unknown) => void = () => {}
    let refuse: (e: unknown) => void = () => {}
    api.suggest
      .mockImplementationOnce(() => new Promise((r) => (answer = r)))
      .mockImplementationOnce(() => new Promise((_, f) => (refuse = f)))
      .mockResolvedValue({ files: ['.env.b'], truncated: false })
    await open()
    addTo(t('worktree.field.symlink'), 'node_modules')
    expect(
      within(section(t('worktree.field.symlink'))).getByText('node_modules'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByText(t('worktree.suggest.button')))
    const filter = screen.getByLabelText(t('worktree.suggest.filter'))
    fireEvent.change(filter, { target: { value: 'a' } })
    await act(() => vi.advanceTimersByTimeAsync(SUGGEST_DEBOUNCE_MS))
    fireEvent.change(filter, { target: { value: 'b' } })
    await act(async () => {
      answer({ files: ['.env.a'], truncated: false })
      refuse(new Error('x'))
    })
    await act(() => vi.advanceTimersByTimeAsync(SUGGEST_DEBOUNCE_MS))
    expect(screen.queryByText('.env.a')).toBeNull()
    expect(screen.queryByText(t('worktree.suggest.failed'))).toBeNull()
    expect(screen.getByText('.env.b')).toBeInTheDocument()
  })

  it('closes', async () => {
    const { onClose } = await open()
    fireEvent.click(screen.getByText(t('common.close')))
    expect(onClose).toHaveBeenCalled()
  })
})
