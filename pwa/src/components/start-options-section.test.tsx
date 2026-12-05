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

describe('StartOptionsSection', () => {
  it('shows the options; Apply and Reset wait for a change', async () => {
    mock.read.mockResolvedValue(ok({ warnings: ['LAN note'] }))
    render(<StartOptionsSection />)
    expect(await screen.findByDisplayValue('7680')).toBeTruthy()
    expect(field('Other names browsers open Termote as').value).toBe('a.lan')
    expect(screen.getByText('LAN note')).toBeTruthy()
    expect(button('Apply').disabled).toBe(true)
    expect(button('Reset').disabled).toBe(true)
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
    type('Cloudflare Tunnel hostname', 'term.example.com')
    type('Client address header', 'X-Real-IP')
    type('Folders offered in Files', '/n')
    type('Other names browsers open Termote as', 'b.lan')
    type('Username', 'bob')
    type('Other accounts of this computer', 'caddy')
    for (const name of [
      'Web access (a TCP port)',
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
    fireEvent.click(
      screen.getByRole('switch', { name: 'Allow herdr without sign-in' }),
    )
    type('Terminal backend', 'hc')
    fireEvent.click(
      screen.getByRole('switch', { name: 'Allow herdr-core without sign-in' }),
    )
    expect(button('Apply').disabled).toBe(false)
    fireEvent.click(button('Reset'))
    expect(field('Port').value).toBe('7680')
    expect(field('Username').value).toBe('admin')
    expect(button('Apply').disabled).toBe(true)
  })

  it('checks the port before asking anything', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.change(field('Port'), { target: { value: 'x' } })
    fireEvent.click(button('Apply'))
    expect(screen.getByRole('alert').textContent).toBe(
      'The port must be a number from 1 to 65535.',
    )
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
      fireEvent.click(button('Apply'))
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
      fireEvent.click(button('Apply'))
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
        await waitFor(() => expect(button('Apply').textContent).toBe('Apply'))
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
    fireEvent.click(button('Apply'))
    await screen.findByText('Termote runs with the new options.')
    expect(field('Port').value).toBe('7700')
    mock.read.mockResolvedValueOnce(ok({ port: 7700 }))
    fireEvent.click(button('Apply'))
    await waitFor(() => expect(field('Port').value).toBe('7700'))
    await waitFor(() => expect(button('Apply').disabled).toBe(true))
  })

  it('holds the form while another change runs', async () => {
    mock.read.mockResolvedValue(ok({}, 'linux', 'update'))
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(field('Port').disabled).toBe(true)
    expect(button('Apply').disabled).toBe(true)
  })

  it('offers the update for a Termote too old', async () => {
    mock.read.mockResolvedValue({ kind: 'old' })
    const onOpen = vi.fn()
    const { unmount } = render(<StartOptionsSection onOpenUpdates={onOpen} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Open Updates' }))
    expect(onOpen).toHaveBeenCalled()
    unmount()
    render(<StartOptionsSection />)
    await screen.findByText(
      'This Termote is too old to change its options from the app. Update it first.',
    )
    expect(screen.queryByRole('button', { name: 'Open Updates' })).toBeNull()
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
