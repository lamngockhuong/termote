import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  RemoteName,
  StartChange,
  StartOptions,
  StartOptionsApplied,
  StartOptionsPreview,
  StartOptionsRead,
} from '../utils/desktop-start-options'
import {
  changeOf,
  type Draft,
  dirtyFields,
  draftOf,
  muxChoices,
  muxOptions,
  nameProblem,
  passwordProblem,
  StartOptionsSection,
} from './start-options-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<StartOptionsRead>>(),
  preview: vi.fn<(c: StartChange) => Promise<StartOptionsPreview>>(),
  apply: vi.fn<(c: StartChange) => Promise<StartOptionsApplied>>(),
}))
vi.mock('../utils/desktop-start-options', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-start-options')>()),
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

const noNames: Record<RemoteName, string> = {
  tailscale: '',
  cloudflare: '',
  proxyClientHeader: '',
}

const ok = (
  o: Partial<StartOptions> = {},
  goos = 'linux',
  busy = '',
  last: Partial<typeof noNames> = {},
) =>
  ({
    kind: 'ok',
    state: {
      options: { ...options, ...o },
      goos,
      busy,
      lastNames: { ...noNames, ...last },
    },
  }) as const

const button = (name: string) =>
  screen.getByRole('button', { name }) as HTMLButtonElement
const field = (label: string) =>
  screen.getByLabelText(label) as HTMLInputElement
const sw = (name: string) =>
  screen.getByRole('switch', { name }) as HTMLButtonElement
const isOn = (name: string) => sw(name).getAttribute('aria-checked') === 'true'

const WEB = 'Web access (a TCP port)'
const LAN = 'Reachable from your network (LAN)'
const TS = 'Open over Tailscale'
const CF = 'Use the Cloudflare Tunnel'
const PH = 'Read the client address from the header'

beforeEach(() => {
  mock.read.mockReset()
  mock.preview.mockReset()
  mock.apply.mockReset()
})

describe('changeOf', () => {
  const draft = draftOf(options, noNames)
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

describe('names beside a switch', () => {
  const draft = draftOf(options, noNames)
  const on = (k: RemoteName, v: string): Draft => ({
    ...draft,
    [k]: v,
    on: { ...draft.on, [k]: true },
  })
  it('sends a name only while its switch is on', () => {
    const typed = { ...draft, tailscale: 'box.ts.net' }
    expect(changeOf(options, typed)).toEqual({})
    expect(dirtyFields(options, typed).size).toBe(0)
    expect(changeOf(options, on('tailscale', ' box.ts.net '))).toEqual({
      tailscale: 'box.ts.net',
    })
    const used = { ...options, cloudflare: 't.example.com' }
    const off = { ...draftOf(used, noNames), on: draft.on }
    expect(off.cloudflare).toBe('t.example.com')
    expect(changeOf(used, off)).toEqual({ cloudflare: '' })
    expect([...dirtyFields(used, off)]).toEqual(['cloudflare'])
  })
  it('says what cannot be turned on', () => {
    const problem = (k: RemoteName, v: string) =>
      nameProblem(options, on(k, v), k)
    expect(nameProblem(options, draft, 'tailscale')).toBeNull()
    expect(problem('tailscale', ' ')).toBe('empty')
    for (const v of ['box.ts.net', 'box.ts.net:8443', 'a'])
      expect(problem('tailscale', v)).toBeNull()
    for (const v of [
      'https://box.ts.net',
      '--no-auth',
      'a b',
      'box:0',
      'box:65536',
      `${'a'.repeat(250)}.net`,
    ])
      expect(problem('cloudflare', v)).toBe('invalid')
    expect(problem('proxyClientHeader', 'X-Real-IP')).toBeNull()
    expect(problem('proxyClientHeader', 'X Real')).toBe('invalid')
    // The name in use is not checked again: it is not sent
    const used = { ...options, proxyClientHeader: 'x_real_ip' }
    expect(
      nameProblem(used, draftOf(used, noNames), 'proxyClientHeader'),
    ).toBeNull()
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
      'hc',
      'tmux',
    ])
    // The one in use stays, though it no longer runs
    expect(muxOptions('linux', ['tmux'], 'zellij')).toEqual(['tmux', 'zellij'])
    expect(muxOptions('linux', [], 'herdr')).toEqual(['herdr'])
    expect(muxOptions('windows', ['tmux', 'zellij'], 'tmux')).toEqual(['tmux'])
  })
})

describe('passwordProblem', () => {
  it('asks for 8 characters and the same copy', () => {
    const pw = (value: string, confirm = value, own = true) => ({
      own,
      value,
      confirm,
    })
    expect(passwordProblem(pw('', '', false))).toBeNull()
    expect(passwordProblem(pw(''))).toBe('short')
    expect(passwordProblem(pw('1234567'))).toBe('short')
    // Characters, not UTF-16 units
    expect(passwordProblem(pw('🔑🔑🔑🔑'))).toBe('short')
    expect(passwordProblem(pw('12345678', '12345679'))).toBe('mismatch')
    expect(passwordProblem(pw('12345678'))).toBeNull()
    expect(passwordProblem(pw('éééééééé'))).toBeNull()
  })
})

describe('StartOptionsSection', () => {
  it('sets a typed password only once it is long enough and typed twice', async () => {
    mock.read.mockResolvedValue(ok())
    mock.preview.mockResolvedValue({ kind: 'ok', next: options })
    mock.apply.mockResolvedValue({
      kind: 'done',
      devicesSignedOut: true,
      paired: true,
    })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(
      screen.queryByRole('radiogroup', { name: 'New password' }),
    ).toBeNull()
    fireEvent.click(screen.getByRole('switch', { name: 'Set a new password' }))
    // Generated by default: no field to type in
    expect(screen.getByRole('radio', { name: 'Generate one' })).toHaveAttribute(
      'aria-checked',
      'true',
    )
    expect(screen.queryByLabelText('Password')).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'Type my own' }))
    fireEvent.change(field('Password'), { target: { value: 'kept' } })
    // Choosing the mode already chosen keeps what was typed
    fireEvent.click(screen.getByRole('radio', { name: 'Type my own' }))
    expect(field('Password').value).toBe('kept')
    expect(field('Password').type).toBe('password')
    expect(field('Password').autocomplete).toBe('new-password')
    // One change pending: the password fields are not counted
    expect(screen.getByText('1 change not applied yet')).toBeInTheDocument()
    expect(button('Apply and restart').disabled).toBe(true)
    fireEvent.change(field('Password'), { target: { value: 'short' } })
    expect(field('Password')).toHaveAttribute('aria-invalid', 'true')
    fireEvent.change(field('Password'), { target: { value: 'long enough' } })
    expect(button('Apply and restart').disabled).toBe(true)
    fireEvent.change(field('Type it again'), {
      target: { value: 'long enougH' },
    })
    expect(screen.getByText('The two passwords differ.')).toBeInTheDocument()
    expect(button('Apply and restart').disabled).toBe(true)
    fireEvent.change(field('Type it again'), {
      target: { value: 'long enough' },
    })
    expect(screen.queryByText('The two passwords differ.')).toBeNull()
    expect(button('Apply and restart').disabled).toBe(false)
    fireEvent.click(button('Apply and restart'))
    await waitFor(() =>
      expect(mock.apply).toHaveBeenCalledWith({
        fresh: true,
        password: 'long enough',
      }),
    )
    expect(mock.preview).toHaveBeenCalledWith({
      fresh: true,
      password: 'long enough',
    })
    // Read again after Apply: the switch is off and the password forgotten
    await screen.findByText(
      'Termote runs with the new options. Paired devices have to pair again; this app paired itself again.',
    )
    expect(screen.queryByLabelText('Password')).toBeNull()
    fireEvent.click(screen.getByRole('switch', { name: 'Set a new password' }))
    expect(screen.getByRole('radio', { name: 'Generate one' })).toHaveAttribute(
      'aria-checked',
      'true',
    )
  })

  it('forgets the typed password when the switch goes off, and offers none without sign-in', async () => {
    mock.read.mockResolvedValue(ok())
    mock.preview.mockResolvedValue({ kind: 'ok', next: options })
    mock.apply.mockResolvedValue({ kind: 'cancelled' })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    const fresh = () =>
      screen.getByRole('switch', { name: 'Set a new password' })
    fireEvent.click(fresh())
    fireEvent.click(screen.getByRole('radio', { name: 'Type my own' }))
    fireEvent.change(field('Password'), { target: { value: 'long enough' } })
    fireEvent.click(fresh())
    fireEvent.click(fresh())
    expect(screen.queryByLabelText('Password')).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'Type my own' }))
    expect(field('Password').value).toBe('')
    // Sign-in off: no password to type, and none sent
    fireEvent.click(screen.getByRole('switch', { name: 'Turn sign-in off' }))
    expect(screen.queryByLabelText('Password')).toBeNull()
    expect(
      screen.queryByRole('radiogroup', { name: 'New password' }),
    ).toBeNull()
    fireEvent.click(button('Apply and restart'))
    await waitFor(() =>
      expect(mock.apply).toHaveBeenCalledWith({ noAuth: true, fresh: true }),
    )
  })

  it('offers only the backends the machine runs', async () => {
    mock.read.mockResolvedValue(ok({ mux: 'herdr', availableMuxes: ['tmux'] }))
    render(<StartOptionsSection />)
    const select = (await screen.findByLabelText(
      'Terminal backend',
    )) as HTMLSelectElement
    expect([...select.options].map((o) => o.value)).toEqual(['herdr', 'tmux'])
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

  it('reads the options again after a move, keeping what is typed', async () => {
    mock.read.mockResolvedValueOnce(ok())
    const { rerender } = render(<StartOptionsSection reread={0} />)
    await screen.findByDisplayValue('7680')
    const type = (label: string, v: string) =>
      fireEvent.change(field(label), { target: { value: v } })
    type('Port', '7700')
    type('Tailscale name', 'box.ts.net')
    fireEvent.click(sw(TS))
    fireEvent.click(sw('Set a new password'))
    // Chosen before the move: applied after it, it would undo the move
    type('Terminal backend', 'zellij')
    mock.read.mockResolvedValue(ok({ mux: 'hc', user: 'bob' }))
    rerender(<StartOptionsSection reread={1} />)
    await waitFor(() => expect(field('Terminal backend').value).toBe('hc'))
    expect(field('Port').value).toBe('7700')
    expect(field('Username').value).toBe('bob')
    expect(field('Tailscale name').value).toBe('box.ts.net')
    expect(isOn(TS)).toBe(true)
    mock.preview.mockResolvedValue({ kind: 'ok' } as StartOptionsPreview)
    mock.apply.mockResolvedValue({ kind: 'cancelled' })
    fireEvent.click(button('Apply and restart'))
    await waitFor(() =>
      expect(mock.apply).toHaveBeenCalledWith({
        port: 7700,
        tailscale: 'box.ts.net',
        fresh: true,
      }),
    )
  })

  it('does not show a read from before a move that ends after it', async () => {
    let end: (r: StartOptionsRead) => void = () => {}
    mock.read.mockReturnValueOnce(new Promise((r) => (end = r)))
    const { rerender } = render(<StartOptionsSection reread={0} />)
    mock.read.mockResolvedValue(ok({ mux: 'hc' }))
    rerender(<StartOptionsSection reread={1} />)
    await screen.findByDisplayValue('7680')
    await act(async () => end(ok()))
    expect(field('Terminal backend').value).toBe('hc')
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
    fireEvent.click(sw(TS))
    type('Client address header', 'X-Real-IP')
    fireEvent.click(sw(PH))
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
    // Web off: nothing that reaches the port from elsewhere can be turned on
    fireEvent.click(sw(WEB))
    // Why it is held shows always, not as a hint
    expect(
      screen.getByText(/only this computer reaches Termote/),
    ).not.toHaveClass('sr-only')
    for (const name of [LAN, TS, CF, PH]) expect(sw(name).disabled).toBe(true)
    expect(field('Tailscale name').disabled).toBe(true)
    fireEvent.click(sw(WEB))
    // A Cloudflare Tunnel holds sign-in on, and sign-in off holds the tunnel
    fireEvent.change(field('Cloudflare Tunnel hostname'), {
      target: { value: 'term.example.com' },
    })
    expect(sw('Turn sign-in off').disabled).toBe(false)
    fireEvent.click(sw(CF))
    expect(sw('Turn sign-in off').disabled).toBe(true)
    expect(
      screen.getByText('Turn the Cloudflare Tunnel off first.'),
    ).toBeTruthy()
    fireEvent.click(sw(CF))
    fireEvent.click(sw('Turn sign-in off'))
    expect(field('Cloudflare Tunnel hostname').disabled).toBe(true)
    expect(sw(CF).disabled).toBe(true)
    expect(screen.getByText('Not available while sign-in is off.')).toBeTruthy()
  })

  it('never sends a name whose switch is off', async () => {
    mock.read.mockResolvedValue(ok({ web: false }))
    mock.preview.mockResolvedValue({ kind: 'ok', next: options })
    mock.apply.mockResolvedValue({ kind: 'cancelled' })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.click(sw(WEB))
    fireEvent.change(field('Tailscale name'), {
      target: { value: 'box.ts.net' },
    })
    expect(screen.getByText('1 change not applied yet')).toBeTruthy()
    fireEvent.click(button('Apply and restart'))
    await waitFor(() => expect(mock.apply).toHaveBeenCalledWith({ web: true }))
    expect(mock.preview).toHaveBeenCalledWith({ web: true })
  })

  it('shows the last names with their switches off, to turn on without typing', async () => {
    mock.read.mockResolvedValue(
      ok({ web: false }, 'linux', '', {
        tailscale: 'box.ts.net',
        cloudflare: 'term.example.com',
      }),
    )
    mock.preview.mockResolvedValue({ kind: 'ok', next: options })
    mock.apply.mockResolvedValue({ kind: 'cancelled' })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(field('Tailscale name').value).toBe('box.ts.net')
    expect(field('Cloudflare Tunnel hostname').value).toBe('term.example.com')
    expect(field('Client address header').value).toBe('')
    for (const name of [TS, CF, PH]) expect(isOn(name)).toBe(false)
    expect(screen.queryByText(/not applied yet/)).toBeNull()
    fireEvent.click(sw(WEB))
    for (const name of [LAN, TS, CF, PH]) expect(isOn(name)).toBe(false)
    fireEvent.click(sw(TS))
    fireEvent.click(button('Apply and restart'))
    await waitFor(() =>
      expect(mock.apply).toHaveBeenCalledWith({
        web: true,
        tailscale: 'box.ts.net',
      }),
    )
  })

  it('turns everything off with web access, and back on in the same draft', async () => {
    mock.read.mockResolvedValue(
      ok({ lan: true, tailscale: 'box.ts.net', proxyClientHeader: 'X-A' }),
    )
    mock.preview.mockResolvedValue({ kind: 'ok', next: options })
    mock.apply.mockResolvedValue({ kind: 'cancelled' })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    expect(sw(WEB).disabled).toBe(false)
    fireEvent.click(sw(PH))
    fireEvent.click(sw(WEB))
    for (const name of [WEB, LAN, TS, PH]) expect(isOn(name)).toBe(false)
    expect(field('Tailscale name').value).toBe('box.ts.net')
    // Held, so nothing to put back but the names
    expect(
      screen.queryByRole('button', { name: `Put back: ${LAN}` }),
    ).toBeNull()
    expect(
      screen.queryByRole('button', { name: 'Put back: Tailscale name' }),
    ).toBeNull()
    fireEvent.click(button('Apply and restart'))
    await waitFor(() =>
      expect(mock.apply).toHaveBeenCalledWith({
        web: false,
        lan: false,
        tailscale: '',
        proxyClientHeader: '',
      }),
    )
    await waitFor(() => expect(sw(WEB).disabled).toBe(false))
    // By the row's own button as by the switch; as they were in the draft
    for (const back of [
      () => fireEvent.click(button(`Put back: ${WEB}`)),
      () => fireEvent.click(sw(WEB)),
    ]) {
      back()
      for (const name of [WEB, LAN, TS]) expect(isOn(name)).toBe(true)
      expect(isOn(PH)).toBe(false)
      fireEvent.click(sw(WEB))
    }
    fireEvent.click(button('Reset'))
    for (const name of [WEB, LAN, TS, PH]) expect(isOn(name)).toBe(true)
  })

  it('brings no tunnel back once sign-in went off', async () => {
    mock.read.mockResolvedValue(ok({ cloudflare: 'term.example.com' }))
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.click(sw(WEB))
    fireEvent.click(sw('Turn sign-in off'))
    fireEvent.click(sw(WEB))
    expect(isOn(CF)).toBe(false)
    expect(field('Cloudflare Tunnel hostname').value).toBe('term.example.com')
  })

  it('blocks Apply while a switch that is on has no name to use', async () => {
    mock.read.mockResolvedValue(ok())
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.click(sw(TS))
    const row = field('Tailscale name').closest('[data-changed]') as HTMLElement
    expect(row).toHaveTextContent('Type a name, or turn the switch off.')
    expect(field('Tailscale name')).toHaveAttribute('aria-invalid', 'true')
    expect(button('Apply and restart').disabled).toBe(true)
    fireEvent.change(field('Tailscale name'), {
      target: { value: 'https://box' },
    })
    expect(row).toHaveTextContent('This is not a host name.')
    fireEvent.click(button('Apply and restart'))
    expect(mock.preview).not.toHaveBeenCalled()
    fireEvent.change(field('Tailscale name'), { target: { value: 'box' } })
    expect(button('Apply and restart').disabled).toBe(false)
    fireEvent.click(sw(PH))
    fireEvent.change(field('Client address header'), {
      target: { value: 'X Real' },
    })
    expect(screen.getByText('This is not a header name.')).toBeTruthy()
    fireEvent.click(sw(PH))
    expect(screen.queryByText('This is not a header name.')).toBeNull()
    expect(button('Apply and restart').disabled).toBe(false)
  })

  it('puts a row back, its name and its switch', async () => {
    mock.read.mockResolvedValue(
      ok({ tailscale: 'box.ts.net' }, 'linux', '', { cloudflare: 'old.com' }),
    )
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.click(sw(TS))
    expect(field('Tailscale name').closest('[data-changed]')).toBeTruthy()
    fireEvent.change(field('Tailscale name'), { target: { value: 'x' } })
    fireEvent.click(button('Put back: Tailscale name'))
    expect(isOn(TS)).toBe(true)
    expect(field('Tailscale name').value).toBe('box.ts.net')
    // Typed over with the switch off: no change, but the last name comes back
    fireEvent.change(field('Cloudflare Tunnel hostname'), {
      target: { value: 'x' },
    })
    expect(screen.queryByText(/not applied yet/)).toBeNull()
    expect(
      field('Cloudflare Tunnel hostname').closest('[data-changed]'),
    ).toBeNull()
    fireEvent.click(button('Put back: Cloudflare Tunnel hostname'))
    expect(field('Cloudflare Tunnel hostname').value).toBe('old.com')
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
    const onApplied = vi.fn()
    render(<StartOptionsSection onApplied={onApplied} />)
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
    expect(onApplied).toHaveBeenCalledTimes(4)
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

describe('StartOptionsSection while applying a typed password', () => {
  it('holds the mode during Apply, and forgets the password once applied even when the reload fails', async () => {
    mock.read.mockResolvedValueOnce(ok())
    let preview: (v: StartOptionsPreview) => void = () => {}
    mock.preview.mockReturnValue(
      new Promise<StartOptionsPreview>((r) => {
        preview = r
      }),
    )
    mock.apply.mockResolvedValue({
      kind: 'done',
      devicesSignedOut: true,
      paired: true,
    })
    render(<StartOptionsSection />)
    await screen.findByDisplayValue('7680')
    fireEvent.click(screen.getByRole('switch', { name: 'Set a new password' }))
    fireEvent.click(screen.getByRole('radio', { name: 'Type my own' }))
    fireEvent.change(field('Password'), { target: { value: 'long enough' } })
    fireEvent.change(field('Type it again'), {
      target: { value: 'long enough' },
    })
    mock.read.mockResolvedValueOnce({ kind: 'failed' })
    fireEvent.click(button('Apply and restart'))
    await waitFor(() =>
      expect(
        screen.getByRole('radio', { name: 'Generate one' }),
      ).toBeDisabled(),
    )
    preview({ kind: 'ok', next: options })
    await screen.findByText(
      'Termote runs with the new options. Paired devices have to pair again; this app paired itself again.',
    )
    // The reload failed, so the switch stays on, but the password is gone
    expect(
      screen.getByRole('switch', { name: 'Set a new password' }),
    ).toHaveAttribute('aria-checked', 'true')
    expect(screen.queryByLabelText('Password')).toBeNull()
    expect(screen.getByRole('radio', { name: 'Generate one' })).toHaveAttribute(
      'aria-checked',
      'true',
    )
  })
})
