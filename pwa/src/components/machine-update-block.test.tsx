import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Health } from '../hooks/use-mux-api'
import type { LatestRelease } from '../hooks/use-update-check'
import { MachineUpdateBlock } from './machine-update-block'

const mockHealth = vi.fn<() => Promise<Health>>()
const mockWrite = vi.fn<(text: string) => Promise<void>>()
vi.mock('../utils/copy-text', () => ({
  writeClipboard: (text: string) => mockWrite(text),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchMachineHealth: () => mockHealth(),
}))

const LATEST: LatestRelease = {
  version: '2.41.0',
  url: 'https://github.com/lamngockhuong/termote/releases/tag/v2.41.0',
  checkedAt: Date.now(),
}

async function renderBlock(
  health: Health,
  props: Partial<Parameters<typeof MachineUpdateBlock>[0]> = {},
) {
  mockHealth.mockResolvedValue(health)
  render(
    <MachineUpdateBlock label="pi" latest={LATEST} here="2.41.0" {...props} />,
  )
  await act(async () => {})
}

describe('MachineUpdateBlock', () => {
  beforeEach(() => {
    mockHealth.mockReset()
    mockWrite.mockReset()
    mockWrite.mockResolvedValue()
  })

  it("shows the machine's version and the newer release", async () => {
    await renderBlock({ version: '2.40.0', install: 'release' })
    expect(screen.getByText('pi runs v2.40.0')).toBeInTheDocument()
    expect(screen.getByText('Version 2.41.0 is available.')).toBeInTheDocument()
    expect(screen.getByText('termote update')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'Release notes for v2.41.0' }),
    ).toBeInTheDocument()
    // The latest is this server's: no warning about it
    expect(screen.queryByText(/newer than this Termote/)).toBeNull()
  })

  it('says when the machine is on the newest release', async () => {
    await renderBlock({ version: '2.41.0', install: 'release' })
    expect(screen.getByText('pi is on the newest version.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Update pi/ })).toBeNull()
  })

  it('warns when the update would pass this server', async () => {
    await renderBlock(
      { version: '2.40.0', install: 'release' },
      { here: '2.40.0' },
    )
    expect(
      screen.getByText(/v2\.41\.0 is newer than this Termote \(v2\.40\.0\)/),
    ).toBeInTheDocument()
  })

  it('offers no button without onRun', async () => {
    await renderBlock({ version: '2.40.0', install: 'release' })
    expect(screen.queryByRole('button', { name: /Update pi/ })).toBeNull()
  })

  it.each([
    ['checkout', /from a git checkout/],
    ['unknown', /cannot update itself/],
  ] as const)(
    'a %s install gets how to update by hand',
    async (install, text) => {
      const onRun = vi.fn()
      await renderBlock({ version: '2.40.0', install }, { onRun })
      expect(screen.getByText(text)).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: /Update pi/ })).toBeNull()
    },
  )

  it('says when the machine cannot be read', async () => {
    const onRun = vi.fn()
    mockHealth.mockRejectedValueOnce(new Error('offline'))
    render(<MachineUpdateBlock label="pi" latest={LATEST} onRun={onRun} />)
    await waitFor(() =>
      expect(screen.getByRole('status')).toHaveTextContent(
        'Could not read the Termote on pi.',
      ),
    )
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('runs the update, and says why it was refused', async () => {
    let settle: (why: string | undefined) => void = () => {}
    const onRun = vi.fn(
      () => new Promise<string | undefined>((r) => (settle = r)),
    )
    await renderBlock({ version: '2.40.0', install: 'homebrew' }, { onRun })
    expect(
      screen.getByText('brew upgrade termote && termote restart'),
    ).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: 'Update pi in a new tab' }),
    )
    expect(onRun).toHaveBeenCalledOnce()
    expect(
      screen.getByRole('button', { name: 'Opening a tab…' }),
    ).toBeDisabled()
    await act(async () => settle('Could not start the update: busy'))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not start the update: busy',
    )
  })

  it('copies the command, and keeps it selectable without a clipboard', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      await renderBlock({ version: '2.40.0', install: 'release' })
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
      await act(async () => {})
      expect(mockWrite).toHaveBeenCalledWith('termote update')
      expect(screen.getByRole('button', { name: 'Copied' })).toBeInTheDocument()
      // A second copy restarts the mark's timer
      fireEvent.click(screen.getByRole('button', { name: 'Copied' }))
      await act(async () => {})
      await act(async () => vi.advanceTimersByTime(2000))
      expect(screen.getByRole('button', { name: 'Copy' })).toBeInTheDocument()
      mockWrite.mockRejectedValueOnce(new Error('denied'))
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
      await act(async () => {})
      expect(screen.getByRole('button', { name: 'Copy' })).toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })

  it('reads a health without a version as a failed read', async () => {
    await renderBlock({ install: 'release' })
    expect(screen.getByRole('status')).toHaveTextContent(
      'Could not read the Termote on pi.',
    )
  })

  it('drops an answer that comes after it closed', async () => {
    let answer: (h: Health) => void = () => {}
    let refuse: (e: Error) => void = () => {}
    mockHealth
      .mockReturnValueOnce(new Promise((r) => (answer = r)))
      .mockReturnValueOnce(new Promise((_, r) => (refuse = r)))
    const first = render(<MachineUpdateBlock label="pi" latest={LATEST} />)
    first.unmount()
    await act(async () => answer({ version: '2.40.0', install: 'release' }))
    const second = render(<MachineUpdateBlock label="pi" latest={LATEST} />)
    second.unmount()
    await act(async () => refuse(new Error('offline')))
    expect(screen.queryByText(/pi runs/)).toBeNull()
  })

  it.each([
    ['no', undefined],
    ['a container', 'container'],
    ['a newer server', 'something-new'],
  ] as const)('%s install kind reads as unknown', async (_, install) => {
    await renderBlock({
      version: '2.40.0',
      install: install as Health['install'],
    })
    expect(screen.getByText(/cannot update itself/)).toBeInTheDocument()
  })

  it('says nothing about the newest release before it is known', async () => {
    await renderBlock(
      { version: '2.40.0', install: 'release' },
      { latest: null },
    )
    expect(screen.getByText('pi runs v2.40.0')).toBeInTheDocument()
    expect(screen.queryByText(/newest version|is available/)).toBeNull()
    expect(screen.queryByText('termote update')).toBeNull()
  })

  it('shows no error once the run started', async () => {
    const onRun = vi.fn(async () => undefined)
    await renderBlock({ version: '2.40.0', install: 'release' }, { onRun })
    fireEvent.click(
      screen.getByRole('button', { name: 'Update pi in a new tab' }),
    )
    await act(async () => {})
    expect(onRun).toHaveBeenCalledOnce()
    expect(screen.queryByRole('alert')).toBeNull()
    expect(
      screen.getByRole('button', { name: 'Update pi in a new tab' }),
    ).toBeEnabled()
  })
})
