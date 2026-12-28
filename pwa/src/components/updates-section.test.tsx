import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { InstallKind } from '../hooks/use-mux-api'
import type { DesktopApp, LatestRelease } from '../hooks/use-update-check'
import { UpdatesSection } from './updates-section'

const mockCheck = vi.fn()
let mockState: {
  latest: LatestRelease | null
  checking: boolean
  failed: boolean
  tooOld: boolean
  app?: DesktopApp | null
}

vi.mock('../hooks/use-update-check', async (importOriginal) => {
  const real =
    await importOriginal<typeof import('../hooks/use-update-check')>()
  return {
    ...real,
    useUpdateCheck: () => ({ ...mockState, check: mockCheck }),
  }
})

vi.mock('./mux-update-block', () => ({
  MuxUpdateBlock: ({
    machine,
    onRun,
  }: {
    machine?: string
    onRun?: unknown
  }) => (
    <p
      data-testid="mux-block"
      data-machine={machine}
      data-run={String(!!onRun)}
    />
  ),
}))

vi.mock('./machine-update-block', () => ({
  MachineUpdateBlock: ({
    label,
    here,
    onRun,
  }: {
    label: string
    here?: string
    onRun?: unknown
  }) => (
    <p
      data-testid="machine-block"
      data-label={label}
      data-here={here}
      data-run={String(!!onRun)}
    />
  ),
}))

// A fixed page version, so the comparisons do not change with each release
vi.mock('../utils/app-info', () => ({ APP_INFO: { version: '1.13.0' } }))

const LATEST: LatestRelease = {
  version: '1.14.0',
  url: 'https://github.com/lamngockhuong/termote/releases/tag/v1.14.0',
  checkedAt: Date.now(),
}

function renderSection(
  props: Partial<Parameters<typeof UpdatesSection>[0]> = {},
) {
  const onReload = vi.fn()
  render(
    <UpdatesSection
      server={{ version: '1.13.0', install: 'release' }}
      stale={false}
      onReload={onReload}
      {...props}
    />,
  )
  return { onReload }
}

describe('UpdatesSection', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    mockState = { latest: null, checking: false, failed: false, tooOld: false }
  })

  it('checks when shown, and again (forced) from the button', () => {
    renderSection()
    expect(mockCheck).toHaveBeenCalledWith()
    fireEvent.click(screen.getByRole('button', { name: /Check for updates/ }))
    expect(mockCheck).toHaveBeenCalledWith(true)
    expect(screen.getByText('Not checked yet')).toBeInTheDocument()
  })

  it('disables the button while checking', () => {
    mockState.checking = true
    renderSection()
    expect(screen.getByRole('button', { name: /Checking/ })).toBeDisabled()
    expect(screen.getByRole('status')).toHaveTextContent('Checking for updates')
  })

  it('says the server is on the newest version', () => {
    mockState.latest = { ...LATEST, version: '1.13.0' }
    renderSection()
    expect(screen.getByText('Running v1.13.0')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent(
      'You are on the newest version.',
    )
    expect(screen.queryByText(/Release notes/)).not.toBeInTheDocument()
  })

  // The update is the server's: this page may already be newer or older.
  it('compares the server version, not the page one', () => {
    mockState.latest = LATEST
    renderSection({ server: { version: '1.14.0', install: 'release' } })
    expect(screen.getByRole('status')).toHaveTextContent(
      'You are on the newest version.',
    )
  })

  it('names the command and the release notes for an installed release', () => {
    mockState.latest = LATEST
    renderSection()
    expect(screen.getAllByRole('status')[0]).toHaveTextContent(
      'Version 1.14.0 is available.',
    )
    expect(screen.getByText('termote update')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'Release notes for v1.14.0' }),
    ).toHaveAttribute('href', LATEST.url)
  })

  it('names the container update, run on the host', () => {
    mockState.latest = LATEST
    renderSection({ server: { version: '1.13.0', install: 'container' } })
    expect(
      screen.getByText('termote update && termote container up'),
    ).toBeInTheDocument()
    expect(screen.getByText(/not in this container/)).toBeInTheDocument()
  })

  it('names the brew upgrade for a Homebrew install', () => {
    mockState.latest = LATEST
    renderSection({ server: { version: '1.13.0', install: 'homebrew' } })
    expect(
      screen.getByText('brew upgrade termote && termote restart'),
    ).toBeInTheDocument()
  })

  // A cached page can talk to a newer server that reports a kind it does
  // not know yet.
  it('treats an install kind it does not know as unknown', () => {
    mockState.latest = LATEST
    renderSection({
      server: { version: '1.13.0', install: 'future' as InstallKind },
    })
    expect(
      screen.getByText(/cannot tell how Termote was installed/),
    ).toBeInTheDocument()
  })

  // A checkout's commands differ by OS: a hint and the release notes only.
  it('gives a checkout a hint and the release notes', () => {
    mockState.latest = LATEST
    renderSection({ server: { version: '1.13.0', install: 'checkout' } })
    expect(screen.getByText(/from a git checkout/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Copy' })).toBe(null)
    expect(screen.getByRole('link')).toBeInTheDocument()
  })

  // A copied binary cannot update itself: the installer's lines for both
  // OS families (the page does not know the host's), copyable, never run.
  it('gives an unknown install the installer lines to copy', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })
    mockState.latest = LATEST
    renderSection({
      server: { version: '1.13.0', install: 'unknown' },
      onRunUpdate: vi.fn(),
    })
    expect(
      screen.getByText(/cannot tell how Termote was installed/),
    ).toBeInTheDocument()
    expect(screen.getByText('Linux, macOS:')).toBeInTheDocument()
    expect(screen.getByText('Windows (PowerShell):')).toBeInTheDocument()
    expect(
      screen.getByText('curl -fsSL https://termote.ohnice.app/install.sh | sh'),
    ).toBeInTheDocument()
    expect(
      screen.getByText('irm https://termote.ohnice.app/install.ps1 | iex'),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Run/ })).toBe(null)
    const copies = screen.getAllByRole('button', { name: 'Copy' })
    expect(copies).toHaveLength(2)
    await act(async () => {
      fireEvent.click(copies[1])
    })
    expect(writeText).toHaveBeenCalledWith(
      'irm https://termote.ohnice.app/install.ps1 | iex',
    )
    // Only the line copied shows it
    expect(screen.getAllByRole('button', { name: 'Copy' })).toHaveLength(1)
    expect(screen.getByRole('link')).toBeInTheDocument()
  })

  it('falls back to the page version before the server answered', () => {
    mockState.latest = LATEST
    renderSection({ server: null })
    expect(screen.getByText('Running v1.13.0')).toBeInTheDocument()
    expect(screen.queryByText('termote update')).toBe(null)
  })

  it('copies the command and says so', async () => {
    vi.useFakeTimers()
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })
    mockState.latest = LATEST
    renderSection()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
    })
    expect(writeText).toHaveBeenCalledWith('termote update')
    expect(screen.getByText('Copied')).toBeInTheDocument()
    expect(screen.getByText('Command copied')).toHaveAttribute('role', 'status')
    // A second copy keeps "Copied" for 2s from then
    act(() => vi.advanceTimersByTime(1500))
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copied' }))
    })
    act(() => vi.advanceTimersByTime(1500))
    expect(screen.getByText('Copied')).toBeInTheDocument()
    act(() => vi.advanceTimersByTime(500))
    expect(screen.queryByText('Copied')).toBe(null)
    vi.useRealTimers()
  })

  it('runs the update in a new tab, disabled until it settles', async () => {
    mockState.latest = LATEST
    let settle = (_: string | undefined) => {}
    const onRunUpdate = vi.fn(
      () =>
        new Promise<string | undefined>((resolve) => {
          settle = resolve
        }),
    )
    renderSection({ onRunUpdate })
    fireEvent.click(screen.getByRole('button', { name: /Run in a new tab/ }))
    expect(onRunUpdate).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('button', { name: /Opening a tab/ })).toBeDisabled()
    await act(async () => settle(undefined))
    expect(
      screen.getByRole('button', { name: /Run in a new tab/ }),
    ).toBeEnabled()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  // The desktop app updates its Termote itself where no tab can run it
  it('names the update the desktop app runs itself', async () => {
    mockState.tooOld = true
    let settle = (_: string | undefined) => {}
    const onRunUpdate = vi.fn(
      () =>
        new Promise<string | undefined>((resolve) => {
          settle = resolve
        }),
    )
    renderSection({ onRunUpdate, runInApp: true })
    expect(
      screen.queryByRole('button', { name: /Run in a new tab/ }),
    ).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Update Termote/ }))
    expect(
      screen.getByRole('button', { name: /Asking the app/ }),
    ).toBeDisabled()
    await act(async () => settle(undefined))
    expect(onRunUpdate).toHaveBeenCalledTimes(1)
  })

  it('says why the run was refused, until the next try', async () => {
    mockState.latest = LATEST
    const onRunUpdate = vi
      .fn<() => Promise<string | undefined>>()
      .mockResolvedValueOnce('Could not start the update: nope')
      .mockResolvedValueOnce(undefined)
    renderSection({ onRunUpdate })
    const button = screen.getByRole('button', { name: /Run in a new tab/ })
    await act(async () => fireEvent.click(button))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not start the update: nope',
    )
    await act(async () => fireEvent.click(button))
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('offers no run without a handler', () => {
    mockState.latest = LATEST
    renderSection()
    expect(
      screen.queryByRole('button', { name: /Run in a new tab/ }),
    ).not.toBeInTheDocument()
  })

  it('offers no run where there is no command', () => {
    mockState.latest = LATEST
    renderSection({
      server: { version: '1.13.0', install: 'checkout' },
      onRunUpdate: vi.fn(async () => undefined),
    })
    expect(
      screen.queryByRole('button', { name: /Run in a new tab/ }),
    ).not.toBeInTheDocument()
  })

  it('keeps the command selectable when the clipboard is refused', async () => {
    Object.assign(navigator, {
      clipboard: { writeText: vi.fn().mockRejectedValue(new Error('no')) },
    })
    mockState.latest = LATEST
    renderSection()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
    })
    expect(screen.queryByText('Copied')).toBe(null)
  })

  it('says GitHub could not be reached', () => {
    mockState.failed = true
    renderSection()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Could not reach GitHub to check for updates.',
    )
  })

  describe('in the desktop app', () => {
    beforeEach(() => vi.stubEnv('MODE', 'desktop'))
    afterEach(() => vi.unstubAllEnvs())

    it('names both versions', () => {
      mockState.app = { version: '1.13.0', canUpdate: true }
      mockState.latest = { ...LATEST, version: '1.13.0' }
      renderSection()
      expect(
        screen.getByText('App v1.13.0 · Server v1.13.0'),
      ).toBeInTheDocument()
      expect(screen.queryByText(/older than Termote/)).not.toBeInTheDocument()
    })

    // The server's button updates the app with it
    it('names the update of both', () => {
      mockState.app = { version: '1.13.0', canUpdate: true }
      mockState.latest = LATEST
      renderSection({
        onRunUpdate: vi.fn(async () => undefined),
        runInApp: true,
      })
      expect(
        screen.getByRole('button', { name: /Update Termote and the app/ }),
      ).toBeInTheDocument()
      expect(screen.queryByText(/older than Termote/)).not.toBeInTheDocument()
    })

    // The server is on the newest release: the app alone follows it
    it('offers the app alone when it is older than the server', async () => {
      mockState.app = { version: '1.12.0', canUpdate: true }
      mockState.latest = { ...LATEST, version: '1.13.0' }
      const onUpdateApp = vi
        .fn<() => Promise<string | undefined>>()
        .mockResolvedValue('Could not start the update: no')
      renderSection({ onUpdateApp })
      expect(
        screen.getByText('This app (v1.12.0) is older than Termote (v1.13.0).'),
      ).toBeInTheDocument()
      await act(async () =>
        fireEvent.click(
          screen.getByRole('button', { name: /Update the app to v1.13.0/ }),
        ),
      )
      expect(onUpdateApp).toHaveBeenCalledTimes(1)
      expect(screen.getByRole('alert')).toHaveTextContent('no')
    })

    it('links the release when the app cannot update itself', () => {
      mockState.app = {
        version: '1.12.0',
        canUpdate: false,
        reason: 'Not from its AppImage.',
      }
      mockState.latest = { ...LATEST, version: '1.13.0' }
      renderSection({ onUpdateApp: vi.fn(async () => undefined) })
      expect(
        screen.queryByRole('button', { name: /Update the app/ }),
      ).not.toBeInTheDocument()
      expect(
        screen.getByText(
          'Download the new app from its release page. Not from its AppImage.',
        ),
      ).toBeInTheDocument()
      expect(
        screen.getByRole('link', { name: 'Release notes for v1.13.0' }),
      ).toHaveAttribute(
        'href',
        'https://github.com/lamngockhuong/termote/releases/tag/v1.13.0',
      )
    })

    // A copy the Microsoft Store installed: the Store updates it, always
    // said, never the release page's download
    it('says the Microsoft Store updates a Store copy', () => {
      mockState.app = {
        version: '1.12.0',
        canUpdate: false,
        reason:
          'The app was installed from the Microsoft Store, which updates it.',
        store: true,
      }
      mockState.latest = { ...LATEST, version: '1.13.0' }
      renderSection({ onUpdateApp: vi.fn(async () => undefined) })
      expect(
        screen.getByText('The Microsoft Store updates this app.'),
      ).toBeInTheDocument()
      expect(screen.queryByText(/Download the new app/)).not.toBeInTheDocument()
      expect(
        screen.queryByRole('button', { name: /Update the app/ }),
      ).not.toBeInTheDocument()
      expect(
        screen.getByRole('link', { name: 'Release notes for v1.13.0' }),
      ).toBeInTheDocument()
      expect(
        screen.getByRole('link', { name: 'Update in the Microsoft Store' }),
      ).toHaveAttribute(
        'href',
        'ms-windows-store://pdp/?productid=9PC93GBDGRX7',
      )
    })

    it('says the Microsoft Store updates a Store copy on the newest release', () => {
      mockState.app = { version: '1.13.0', canUpdate: false, store: true }
      renderSection()
      expect(
        screen.getByText('The Microsoft Store updates this app.'),
      ).toBeInTheDocument()
      expect(
        screen.queryByRole('link', { name: 'Update in the Microsoft Store' }),
      ).not.toBeInTheDocument()
    })

    it('names no reason the app did not give', () => {
      mockState.app = { version: '1.12.0', canUpdate: false }
      mockState.latest = { ...LATEST, version: '1.13.0' }
      renderSection()
      expect(
        screen.getByText('Download the new app from its release page.'),
      ).toBeInTheDocument()
    })

    // The app moves to the newest release, past a checkout's version
    it('offers the app the version it names, past the server', async () => {
      mockState.app = {
        version: '1.12.0',
        canUpdate: true,
        updateTo: '1.14.0',
        aheadOfServer: true,
      }
      mockState.latest = LATEST
      const onUpdateApp = vi.fn(async () => undefined)
      renderSection({
        server: { version: '1.13.0', install: 'checkout' },
        onRunUpdate: vi.fn(async () => undefined),
        runInApp: true,
        onUpdateApp,
      })
      expect(
        screen.getByText('A newer app is available: v1.14.0.'),
      ).toBeInTheDocument()
      expect(
        screen.getByText(
          'Termote stays on v1.13.0; some new features may work only once it is updated.',
        ),
      ).toBeInTheDocument()
      expect(
        screen.queryByRole('button', { name: /Update Termote and the app/ }),
      ).not.toBeInTheDocument()
      await act(async () =>
        fireEvent.click(
          screen.getByRole('button', { name: /Update the app to v1.14.0/ }),
        ),
      )
      expect(onUpdateApp).toHaveBeenCalledTimes(1)
    })

    // The server's button already offers the app alone in its dialog
    it('leaves the app to the server button when that one offers it', () => {
      mockState.app = {
        version: '1.12.0',
        canUpdate: true,
        updateTo: '1.14.0',
        aheadOfServer: true,
      }
      mockState.latest = LATEST
      renderSection({
        onRunUpdate: vi.fn(async () => undefined),
        runInApp: true,
        onUpdateApp: vi.fn(async () => undefined),
      })
      expect(
        screen.getByRole('button', { name: /Update Termote and the app/ }),
      ).toBeInTheDocument()
      expect(
        screen.queryByRole('button', { name: /Update the app to/ }),
      ).not.toBeInTheDocument()
    })

    it('says when the app is newer than the server, for any install', () => {
      mockState.app = { version: '1.14.0', canUpdate: true, updateTo: '' }
      mockState.latest = LATEST
      renderSection({ server: { version: '1.13.0', install: 'checkout' } })
      expect(
        screen.getByText(
          'This app (v1.14.0) is newer than Termote (v1.13.0); some new features may work only once Termote is updated.',
        ),
      ).toBeInTheDocument()
      expect(
        screen.queryByRole('button', { name: /Update the app/ }),
      ).not.toBeInTheDocument()
    })

    // An app that names no update offers none, even behind its server
    it('follows the app when it names no update', () => {
      mockState.app = { version: '1.12.0', canUpdate: true, updateTo: '' }
      mockState.latest = { ...LATEST, version: '1.13.0' }
      renderSection({ onUpdateApp: vi.fn(async () => undefined) })
      expect(
        screen.queryByRole('button', { name: /Update the app/ }),
      ).not.toBeInTheDocument()
      expect(screen.queryByText(/older than Termote/)).not.toBeInTheDocument()
    })

    it('says nothing of a build from source', () => {
      mockState.app = { version: 'dev', canUpdate: false }
      mockState.latest = { ...LATEST, version: '1.13.0' }
      renderSection()
      expect(screen.getByText('App vdev · Server v1.13.0')).toBeInTheDocument()
      expect(screen.queryByText(/older than Termote/)).not.toBeInTheDocument()
    })
  })

  it('offers no app update in a browser', () => {
    mockState.app = { version: '1.12.0', canUpdate: true, updateTo: '1.14.0' }
    mockState.latest = { ...LATEST, version: '1.13.0' }
    renderSection({ onUpdateApp: vi.fn(async () => undefined) })
    expect(
      screen.queryByRole('button', { name: /Update the app/ }),
    ).not.toBeInTheDocument()
    expect(screen.queryByText(/newer app/)).not.toBeInTheDocument()
  })

  it('says the desktop app could not check', () => {
    vi.stubEnv('MODE', 'desktop')
    mockState.failed = true
    renderSection()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Termote could not check for updates.',
    )
    vi.unstubAllEnvs()
  })

  // A 2.38.x Termote has no update --check: it is updated all the same
  it('offers the update to a Termote too old for the check', () => {
    mockState.tooOld = true
    const onRunUpdate = vi.fn(() => Promise.resolve(undefined))
    renderSection({ onRunUpdate })
    expect(
      screen.getByText(/This Termote is too old to check for updates/),
    ).toBeInTheDocument()
    expect(screen.getByText('termote update')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Run in a new tab/ }))
    expect(onRunUpdate).toHaveBeenCalledTimes(1)
    expect(screen.queryByText(/Release notes/)).not.toBeInTheDocument()
  })

  it('offers the reload when this page is older than the server', () => {
    const { onReload } = renderSection({
      server: { version: '1.14.0', install: 'release' },
      stale: true,
    })
    expect(
      screen.getByText('This page is v1.13.0; reload to use v1.14.0.'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Reload' }))
    expect(onReload).toHaveBeenCalled()
  })

  it('disables the reload while it waits for the new version', () => {
    renderSection({
      server: { version: '1.14.0', install: 'release' },
      stale: true,
      reloading: true,
    })
    expect(screen.getByRole('button', { name: 'Reloading…' })).toBeDisabled()
  })

  it('shows no star card unless one is pending', () => {
    renderSection()
    expect(screen.queryByText(/a star on GitHub/)).not.toBeInTheDocument()
  })

  it('shows the star card while it is pending', () => {
    localStorage.setItem('termote-star-prompt', 'pending')
    renderSection()
    expect(screen.getByText(/Updated to v1\.13\.0/)).toBeInTheDocument()
  })

  it("shows the terminal backend's block under its own heading", () => {
    renderSection()
    expect(screen.queryByTestId('mux-block')).toBeNull()
    renderSection({ backend: { onRun: vi.fn() } })
    expect(
      screen.getByRole('region', { name: 'Terminal backend' }),
    ).toContainElement(screen.getByTestId('mux-block'))
    expect(screen.getByTestId('mux-block').dataset.run).toBe('true')
  })

  it("shows the open machine's block first, apart from this server's", () => {
    renderSection({ machine: { label: 'pi', onRun: vi.fn() } })
    const block = screen.getByTestId('machine-block')
    expect(block).toHaveAttribute('data-label', 'pi')
    expect(block).toHaveAttribute('data-here', '1.13.0')
    expect(block).toHaveAttribute('data-run', 'true')
    expect(screen.getByText('Termote on pi')).toBeInTheDocument()
    expect(screen.getByText('This Termote runs v1.13.0')).toBeInTheDocument()
  })

  it("puts the open machine's terminal backend with that machine, by name", () => {
    renderSection({ machine: { label: 'pi', backend: { onRun: vi.fn() } } })
    const block = screen.getByTestId('mux-block')
    expect(
      screen.getByRole('region', { name: 'Terminal backend on pi' }),
    ).toContainElement(block)
    expect(
      screen.getByRole('region', { name: 'Termote on pi' }),
    ).toContainElement(block)
    expect(block.dataset).toMatchObject({ machine: 'pi', run: 'true' })
    expect(
      screen.queryByRole('region', { name: 'Terminal backend' }),
    ).toBeNull()
  })

  it('shows no machine block on this server', () => {
    renderSection()
    expect(screen.queryByTestId('machine-block')).toBeNull()
    expect(screen.getByText('Running v1.13.0')).toBeInTheDocument()
  })
})
