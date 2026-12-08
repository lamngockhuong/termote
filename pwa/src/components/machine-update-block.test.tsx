import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Health } from '../hooks/use-mux-api'
import type { LatestRelease } from '../hooks/use-update-check'
import { MachineUpdateBlock } from './machine-update-block'

const mockHealth = vi.fn<() => Promise<Health>>()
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
  beforeEach(() => mockHealth.mockReset())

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
})
