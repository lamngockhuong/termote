import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  StartChange,
  StartOptions,
  StartOptionsApplied,
  StartOptionsPreview,
  StartOptionsRead,
} from '../utils/desktop-start-options'
import {
  changeOf,
  muxChoices,
  muxOptions,
  StartOptionsSection,
} from './start-options-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<StartOptionsRead>>(),
  preview: vi.fn<(c: StartChange) => Promise<StartOptionsPreview>>(),
  apply: vi.fn<(c: StartChange) => Promise<StartOptionsApplied>>(),
}))
vi.mock('../utils/desktop-start-options', () => ({
  fetchStartOptions: () => mock.read(),
  previewStartOptions: (c: StartChange) => mock.preview(c),
  applyStartOptions: (c: StartChange) => mock.apply(c),
}))

const options: StartOptions = {
  user: 'admin',
  port: 7680,
  web: true,
  lan: false,
  noAuth: false,
  mux: 'tmux',
  tailscale: '',
  cloudflare: '',
  proxyClientHeader: '',
  allowHosts: ['a.lan'],
  allowPaths: [],
  allowLocalUsers: [],
  allowHerdrNoAuth: false,
  allowHcNoAuth: false,
  hasService: true,
  devicesWillSignOut: false,
  warnings: [],
}

const ok = (o: Partial<StartOptions> = {}, goos = 'linux', busy = '') =>
  ({
    kind: 'ok',
    state: { options: { ...options, ...o }, goos, busy },
  }) as const

const button = (name: string) =>
  screen.getByRole('button', { name }) as HTMLButtonElement
const field = (label: string) =>
  screen.getByLabelText(label) as HTMLInputElement

beforeEach(() => {
  mock.read.mockReset()
  mock.preview.mockReset()
  mock.apply.mockReset()
})

describe('changeOf', () => {
  const draft = {
    port: '7680',
    web: true,
    lan: false,
    noAuth: false,
    mux: 'tmux',
    tailscale: '',
    cloudflare: '',
    proxyClientHeader: '',
    allowHerdrNoAuth: false,
    allowHcNoAuth: false,
    user: 'admin',
    allowHosts: 'a.lan',
    allowPaths: '',
    allowLocalUsers: '',
    fresh: false,
  }
  it('keeps only what differs', () => {
    expect(changeOf(options, draft)).toEqual({})
    expect(
      changeOf(options, {
        ...draft,
        port: ' 7700 ',
        lan: true,
        user: ' bob ',
        allowHosts: 'a.lan\n\n b.lan ',
        allowPaths: '/n',
        fresh: true,
      }),
    ).toEqual({
      port: 7700,
      lan: true,
      user: 'bob',
      allowHosts: ['a.lan', 'b.lan'],
      allowPaths: ['/n'],
      fresh: true,
    })
    expect(changeOf(options, { ...draft, allowHosts: 'b.lan' })).toEqual({
      allowHosts: ['b.lan'],
    })
  })
  it('refuses a port that is not a number', () => {
    expect(changeOf(options, { ...draft, port: 'x' })).toBeNull()
    expect(changeOf(options, { ...draft, port: ' ' })).toBeNull()
    expect(changeOf(options, { ...draft, port: '1.5' })).toBeNull()
  })
})

describe('muxChoices', () => {
  it('has no zellij on Windows', () => {
    expect(muxChoices('windows')).not.toContain('zellij')
    expect(muxChoices('darwin')).toContain('zellij')
  })
})

describe('muxOptions', () => {
  it('keeps the backends the machine runs and the one in use', () => {
    expect(muxOptions('linux', undefined, 'tmux')).toEqual(muxChoices('linux'))
    expect(muxOptions('linux', ['hc', 'tmux', 'bogus'], 'tmux')).toEqual([
      'tmux',
      'hc',
    ])
    // The one in use stays, though it no longer runs
    expect(muxOptions('linux', ['tmux'], 'zellij')).toEqual(['tmux', 'zellij'])
    expect(muxOptions('linux', [], 'herdr')).toEqual(['herdr'])
    expect(muxOptions('windows', ['tmux', 'zellij'], 'tmux')).toEqual(['tmux'])
  })
})

describe('StartOptionsSection', () => {
  it('offers only the backends the machine runs', async () => {
    mock.read.mockResolvedValue(ok({ mux: 'herdr', availableMuxes: ['tmux'] }))
    render(<StartOptionsSection />)
    const select = (await screen.findByLabelText(
      'Terminal backend',
    )) as HTMLSelectElement
    expect([...select.options].map((o) => o.value)).toEqual(['tmux', 'herdr'])
  })
  it('offers every backend of the OS to a Termote without the list', async () => {
    mock.read.mockResolvedValue(ok({}, 'windows'))
    render(<StartOptionsSection />)
    const select = (await screen.findByLabelText(
      'Terminal backend',
    )) as HTMLSelectElement
    expect([...select.options].map((o) => o.value)).toEqual(
      muxChoices('windows'),
    )
  })
  it('shows the options; the bar waits for a change', async () => {
    mock.read.mockResolvedValue(ok({ warnings: ['LAN note'] }))
    render(<StartOptionsSection />)
    expect(await screen.findByDisplayValue('7680')).toBeTruthy()
    expect(field('Other names browsers open Termote as').value).toBe('a.lan')
    expect(screen.getByText('LAN note')).toBeTruthy()
    expect(
      screen.queryByRole('button', { name: 'Apply and restart' }),
    ).toBeNull()
    expect(screen.queryByRole('button', { name: 'Reset' })).toBeNull()
    // Linux offers zellij and the other accounts; no backend switch for tmux
    expect(screen.getByRole('option', { name: 'zellij' })).toBeTruthy()
    expect(field('Other accounts of this computer')).toBeTruthy()
    expect(
      screen.queryByRole('switch', { name: 'Allow herdr without sign-in' }),
    ).toBeNull()
  })

  it('hides what the OS cannot run', async () => {
    mock.read.mockResolvedValueOnce(ok({}, 'windows'))
    const { unmount } = render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(screen.queryByRole('option', { name: 'zellij' })).toBeNull()
    unmount()
    mock.read.mockResolvedValueOnce(ok({}, 'darwin'))
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(
      screen.queryByLabelText('Other accounts of this computer'),
    ).toBeNull()
  })

  it('edits every field, and Reset puts them back', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    const type = (label: string, v: string) =>
      fireEvent.change(field(label), { target: { value: v } })
    type('Port', '7700')
    type('Tailscale name', 'box.ts.net')
    type('Client address header', 'X-Real-IP')
    type('Folders offered in Files', '/n')
    type('Other names browsers open Termote as', 'b.lan')
    type('Username', 'bob')
    type('Other accounts of this computer', 'caddy')
    for (const name of [
      'Reachable from your network (LAN)',
      'Set a new password',
    ]) {
      fireEvent.click(screen.getByRole('switch', { name }))
    }
    fireEvent.click(screen.getByRole('switch', { name: 'Turn sign-in off' }))
    expect(
      screen.getByText(
        'Anyone who can reach this port controls your terminals without a password.',
      ),
    ).toBeTruthy()
    type('Terminal backend', 'herdr')
    expect(
      screen.getByText('Turn this on to run herdr with sign-in off.'),
    ).toBeTruthy()
    fireEvent.click(
      screen.getByRole('switch', { name: 'Allow herdr without sign-in' }),
    )
    expect(
      screen.queryByText('Turn this on to run herdr with sign-in off.'),
    ).toBeNull()
    type('Terminal backend', 'hc')
    expect(
      screen.getByText('Turn this on to run herdr-core with sign-in off.'),
    ).toBeTruthy()
    fireEvent.click(
      screen.getByRole('switch', { name: 'Allow herdr-core without sign-in' }),
    )
    // port, LAN, Tailscale, header, sign-in, backend, the two herdr switches,
    // folders, hosts, user, accounts, new password
    expect(screen.getByText('13 changes not applied yet')).toBeTruthy()
    expect(button('Apply and restart').disabled).toBe(false)
    fireEvent.click(button('Reset'))
    expect(field('Port').value).toBe('7680')
    expect(field('Username').value).toBe('admin')
    expect(
      screen.queryByRole('button', { name: 'Apply and restart' }),
    ).toBeNull()
  })

  it('marks a changed row, and puts that one back', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(screen.queryByRole('button', { name: 'Put back: Port' })).toBeNull()
    fireEvent.change(field('Port'), { target: { value: '7700' } })
    fireEvent.change(field('Username'), { target: { value: 'bob' } })
    expect(screen.getByText('2 changes not applied yet')).toBeTruthy()
    // Spaces and blank lines only are no change
    fireEvent.change(field('Other names browsers open Termote as'), {
      target: { value: ' a.lan \n\n' },
    })
    expect(screen.getByText('2 changes not applied yet')).toBeTruthy()
    const row = field('Port').closest('[data-changed]')
    expect(row).toBeTruthy()
    fireEvent.click(button('Put back: Port'))
    expect(field('Port').value).toBe('7680')
    expect(field('Port').closest('[data-changed]')).toBeNull()
    expect(field('Username').value).toBe('bob')
    expect(screen.getByText('1 change not applied yet')).toBeTruthy()
    fireEvent.click(button('Put back: Username'))
    expect(screen.queryByText(/not applied yet/)).toBeNull()
  })

  it('holds what Termote would refuse together, with the reason', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    const sw = (name: string) =>
      screen.getByRole('switch', { name }) as HTMLButtonElement
    // Web off: nothing that reaches the port from elsewhere can be turned on
    fireEvent.click(sw('Web access (a TCP port)'))
    // Why it is held shows always, not as a hint
    expect(
      screen.getByText(/only this computer reaches Termote/),
    ).not.toHaveClass('sr-only')
    expect(sw('Reachable from your network (LAN)').disabled).toBe(true)
    expect(field('Tailscale name').disabled).toBe(true)
    expect(field('Cloudflare Tunnel hostname').disabled).toBe(true)
    expect(field('Client address header').disabled).toBe(true)
    fireEvent.click(sw('Web access (a TCP port)'))
    // Something reaching the port: web cannot be turned off
    fireEvent.click(sw('Reachable from your network (LAN)'))
    expect(sw('Web access (a TCP port)').disabled).toBe(true)
    expect(
      screen.getByText(
        'Turn off the LAN, Tailscale, Cloudflare and the client address header first.',
      ),
    ).toBeTruthy()
    fireEvent.click(sw('Reachable from your network (LAN)'))
    expect(sw('Web access (a TCP port)').disabled).toBe(false)
    // A Cloudflare Tunnel holds sign-in on, and sign-in off holds the tunnel
    fireEvent.change(field('Cloudflare Tunnel hostname'), {
      target: { value: 'term.example.com' },
    })
    expect(sw('Turn sign-in off').disabled).toBe(true)
    expect(
      screen.getByText('Remove the Cloudflare Tunnel hostname first.'),
    ).toBeTruthy()
    fireEvent.change(field('Cloudflare Tunnel hostname'), {
      target: { value: '' },
    })
    fireEvent.click(sw('Turn sign-in off'))
    expect(field('Cloudflare Tunnel hostname').disabled).toBe(true)
    expect(screen.getByText('Not available while sign-in is off.')).toBeTruthy()
  })

  it('keeps a hint out of sight, describing its field', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    const ts = field('Tailscale name')
    const hint = document.getElementById(ts.getAttribute('aria-describedby')!)
    expect(hint).toHaveClass('sr-only')
    expect(ts).toHaveAccessibleDescription(hint!.textContent!)
    // A tap on the name shows it under the name
    const name = screen.getByText('Tailscale name')
    fireEvent.pointerDown(name, { pointerType: 'touch' })
    fireEvent.click(name)
    expect(
      document.getElementById(ts.getAttribute('aria-describedby')!),
    ).not.toHaveClass('sr-only')
  })

  it('checks the port before asking anything', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.change(field('Port'), { target: { value: 'x' } })
    expect(
      screen.getByText('The port must be a number from 1 to 65535.'),
    ).toBeTruthy()
    expect(field('Port').getAttribute('aria-invalid')).toBe('true')
    expect(button('Apply and restart').disabled).toBe(true)
    fireEvent.click(button('Apply and restart'))
    expect(mock.preview).not.toHaveBeenCalled()
  })

  it('shows a refusal of the check under the form, applying nothing', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.change(field('Port'), { target: { value: '7700' } })
    const cases: [StartOptionsPreview, string][] = [
      [
        { kind: 'refused', message: 'port 7700 is in use' },
        'port 7700 is in use',
      ],
      [{ kind: 'bad', message: 'port: 0' }, 'port: 0'],
      [
        { kind: 'busy' },
        'Another change of this Termote is in progress. Try again once it ends.',
      ],
      [
        { kind: 'old' },
        'This Termote is too old to change its options from the app. Update it first.',
      ],
      [{ kind: 'failed', message: 'broke' }, 'It did not work: broke'],
      [{ kind: 'failed' }, 'It did not work.'],
    ]
    for (const [res, text] of cases) {
      mock.preview.mockResolvedValueOnce(res)
      fireEvent.click(button('Apply and restart'))
      await waitFor(() =>
        expect(screen.getByRole('alert').textContent).toBe(text),
      )
    }
    expect(mock.preview).toHaveBeenCalledWith({ port: 7700 })
    expect(mock.apply).not.toHaveBeenCalled()
  })

  it('applies after the check, and says how it ended', async () => {
    mock.read.mockResolvedValue(ok())
    mock.preview.mockResolvedValue({ kind: 'ok', next: options })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    const cases: [StartOptionsApplied, string | null, 'status' | 'alert'][] = [
      [{ kind: 'cancelled' }, null, 'status'],
      [
        { kind: 'done', devicesSignedOut: false, paired: false },
        'Termote runs with the new options.',
        'status',
      ],
      [
        { kind: 'done', devicesSignedOut: true, paired: true },
        'Termote runs with the new options. Paired devices have to pair again; this app paired itself again.',
        'status',
      ],
      [
        {
          kind: 'done',
          devicesSignedOut: true,
          paired: false,
          pairError: 'auto_limit',
        },
        'Termote runs with the new options, but this app could not pair itself again (auto_limit): pair it from the sign-in screen.',
        'alert',
      ],
      [
        { kind: 'done', devicesSignedOut: true, paired: false },
        'Termote runs with the new options, but this app could not pair itself again (?): pair it from the sign-in screen.',
        'alert',
      ],
      [
        { kind: 'failed', message: 'it was started again as before' },
        'It did not work: it was started again as before',
        'alert',
      ],
    ]
    for (const [res, text, role] of cases) {
      fireEvent.change(field('Username'), { target: { value: 'bob' } })
      mock.apply.mockResolvedValueOnce(res)
      mock.read.mockResolvedValueOnce(ok())
      fireEvent.click(button('Apply and restart'))
      await waitFor(() =>
        expect(mock.apply).toHaveBeenCalledTimes(
          cases.findIndex((c) => c[0] === res) + 1,
        ),
      )
      if (text) {
        await waitFor(() =>
          expect(screen.getByRole(role).textContent).toBe(text),
        )
      } else {
        await waitFor(() =>
          expect(button('Apply and restart').textContent).toBe(
            'Apply and restart',
          ),
        )
        expect(screen.queryByRole('alert')).toBeNull()
      }
    }
    expect(mock.apply).toHaveBeenCalledWith({ user: 'bob' })
  })

  it('reads the options again after a change, keeping the form when it cannot', async () => {
    mock.read.mockResolvedValueOnce(ok())
    mock.preview.mockResolvedValue({ kind: 'ok', next: options })
    mock.apply.mockResolvedValue({
      kind: 'done',
      devicesSignedOut: false,
      paired: false,
    })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.change(field('Port'), { target: { value: '7700' } })
    mock.read.mockResolvedValueOnce({ kind: 'failed' })
    fireEvent.click(button('Apply and restart'))
    await screen.findByText('Termote runs with the new options.')
    expect(field('Port').value).toBe('7700')
    mock.read.mockResolvedValueOnce(ok({ port: 7700 }))
    fireEvent.click(button('Apply and restart'))
    await waitFor(() => expect(field('Port').value).toBe('7700'))
    await waitFor(() =>
      expect(
        screen.queryByRole('button', { name: 'Apply and restart' }),
      ).toBeNull(),
    )
    // The result stays in the bar until it is closed
    fireEvent.click(button('Close'))
    expect(screen.queryByText('Termote runs with the new options.')).toBeNull()
  })

  it('holds the form while another change runs', async () => {
    mock.read.mockResolvedValue(ok({}, 'linux', 'update'))
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(field('Port').disabled).toBe(true)
    expect(
      screen.queryByRole('button', { name: 'Apply and restart' }),
    ).toBeNull()
  })

  it('offers the update for a Termote too old', async () => {
    mock.read.mockResolvedValue({ kind: 'old' })
    const onOpen = vi.fn()
    const { unmount } = render(<StartOptionsSection onOpenUpdates={onOpen} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Open About' }))
    expect(onOpen).toHaveBeenCalled()
    unmount()
    render(<StartOptionsSection />)
    await screen.findByText(
      'This Termote is too old to change its options from the app. Update it first.',
    )
    expect(screen.queryByRole('button', { name: 'Open About' })).toBeNull()
  })

  it('says why it cannot read the options', async () => {
    mock.read.mockResolvedValue({
      kind: 'refused',
      message: 'Termote is not set up yet',
    })
    render(<StartOptionsSection />)
    expect((await screen.findByRole('alert')).textContent).toBe(
      'Termote is not set up yet',
    )
  })
})
