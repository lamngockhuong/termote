import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { en } from '../i18n/messages/en'
import { createT } from '../i18n/translate'
import type {
  PasswordResult,
  PhoneAddress,
  PhoneAddresses,
  PhoneAddressesRead,
  PhonePairRequest,
  PhonePairResult,
} from '../utils/desktop-phone'
import type {
  StartChange,
  StartOptionsApplied,
} from '../utils/desktop-start-options'
import {
  addressLabel,
  PhoneSection,
  phoneProblem,
  WSL_MIRRORED_URL,
} from './phone-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<PhoneAddressesRead>>(),
  pair: vi.fn<(r: PhonePairRequest) => Promise<PhonePairResult>>(),
  password: vi.fn<() => Promise<PasswordResult>>(),
  apply: vi.fn<(c: StartChange) => Promise<StartOptionsApplied>>(),
  copy: vi.fn<(s: string) => Promise<void>>(),
}))
vi.mock('../utils/desktop-phone', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-phone')>()),
  fetchPhoneAddresses: () => mock.read(),
  pairPhone: (r: PhonePairRequest) => mock.pair(r),
  showPassword: () => mock.password(),
}))
vi.mock('../utils/desktop-start-options', () => ({
  applyStartOptions: (c: StartChange) => mock.apply(c),
}))
vi.mock('../utils/copy-text', () => ({
  writeClipboard: (s: string) => mock.copy(s),
}))

const t = createT(en, en, 'en')

const lan: PhoneAddress = {
  url: 'http://192.168.1.20:7680',
  kind: 'lan',
  iface: 'wlan0',
  qr: 'data:image/png;base64,lan',
}
const ts: PhoneAddress = {
  url: 'https://box.ts.net',
  kind: 'tailscale',
  iface: '',
  qr: '',
}

const list = (o: Partial<PhoneAddresses> = {}): PhoneAddressesRead => ({
  kind: 'ok',
  addresses: {
    running: true,
    web: true,
    lan: true,
    auth: true,
    wslNat: false,
    hidden: 0,
    addresses: [lan, ts],
    ...o,
  },
})

const code = (o = {}): PhonePairResult => ({
  kind: 'ok',
  code: {
    code: 'AAAAA-11111',
    url: 'http://192.168.1.20:7680/pair?code=AAAAA-11111',
    qr: 'data:image/png;base64,code',
    role: 'full',
    expiresIn: 300,
    validFor: 30 * 86400,
    ...o,
  },
})

const button = (name: string | RegExp) =>
  screen.getByRole('button', { name }) as HTMLButtonElement

beforeEach(() => {
  for (const m of Object.values(mock)) m.mockReset()
  mock.copy.mockResolvedValue()
})
afterEach(() => {
  vi.useRealTimers()
})

describe('addressLabel', () => {
  it('names each kind, with its interface when known', () => {
    expect(addressLabel(lan, t)).toBe('Your network · wlan0')
    expect(addressLabel({ ...lan, iface: '' }, t)).toBe('Your network')
    expect(addressLabel({ ...lan, kind: 'tailnet' }, t)).toBe(
      'Tailscale address · wlan0',
    )
    expect(addressLabel({ ...lan, kind: 'tailnet', iface: '' }, t)).toBe(
      'Tailscale address',
    )
    expect(addressLabel(ts, t)).toBe('Tailscale')
    expect(addressLabel({ ...ts, kind: 'cloudflare' }, t)).toBe(
      'Cloudflare Tunnel',
    )
  })
})

describe('phoneProblem', () => {
  it('words the app’s codes, else its message', () => {
    for (const c of [
      'not_full',
      'signed_out',
      'signin_off',
      'busy',
      'limit',
      'container',
      'no_password',
      'old',
    ]) {
      expect(phoneProblem({ kind: 'refused', code: c, message: 'x' }, t)).toBe(
        en[`settings.phone.error.${c}` as keyof typeof en],
      )
    }
    expect(
      phoneProblem({ kind: 'refused', code: 'too_many_codes', message: '' }, t),
    ).toBe(en['settings.pair.tooManyCodes'])
    expect(
      phoneProblem(
        { kind: 'refused', code: 'cli_refused', message: 'nope' },
        t,
      ),
    ).toBe('nope')
    expect(
      phoneProblem({ kind: 'refused', code: 'toString', message: '' }, t),
    ).toBe('It did not work.')
    expect(phoneProblem({ kind: 'failed', message: 'down' }, t)).toBe(
      'It did not work: down',
    )
    expect(phoneProblem({ kind: 'failed' }, t)).toBe('It did not work.')
  })
})

describe('PhoneSection', () => {
  it('shows nothing until the list is read, then a refusal', async () => {
    let answer: (r: PhoneAddressesRead) => void = () => {}
    mock.read.mockReturnValue(new Promise((r) => (answer = r)))
    const { container } = render(<PhoneSection />)
    expect(container).toBeEmptyDOMElement()
    await act(async () =>
      answer({ kind: 'refused', code: 'not_full', message: '' }),
    )
    expect(screen.getByRole('alert')).toHaveTextContent(
      en['settings.phone.error.not_full'],
    )
  })

  it('says when Termote is not running', async () => {
    mock.read.mockResolvedValue(list({ running: false, addresses: [] }))
    render(<PhoneSection />)
    expect(
      await screen.findByText('Termote is not running: start it first.'),
    ).toBeInTheDocument()
  })

  it('offers to turn on LAN access when no address is reachable', async () => {
    mock.read.mockResolvedValueOnce(
      list({ lan: false, addresses: [], hidden: 1 }),
    )
    render(<PhoneSection />)
    expect(
      await screen.findByText(en['settings.phone.noAddress']),
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        '1 address of a virtual network (Docker, a VM, a VPN) is left out.',
      ),
    ).toBeInTheDocument()

    // Cancelled in the app's dialog: nothing more.
    mock.apply.mockResolvedValueOnce({ kind: 'cancelled' })
    fireEvent.click(button('Turn on access from your network (LAN)'))
    await waitFor(() =>
      expect(mock.apply).toHaveBeenCalledWith({ lan: true, web: true }),
    )
    expect(mock.read).toHaveBeenCalledTimes(1)

    // Refusals, each in words.
    for (const [res, text] of [
      [{ kind: 'busy' }, en['settings.server.busy']],
      [{ kind: 'old' }, en['settings.options.old']],
      [{ kind: 'refused', message: 'port taken' }, 'port taken'],
      [{ kind: 'failed' }, 'It did not work.'],
    ] as const) {
      mock.apply.mockResolvedValueOnce(res)
      fireEvent.click(button('Turn on access from your network (LAN)'))
      expect(await screen.findByRole('alert')).toHaveTextContent(text)
    }

    // Done: the list is read again.
    mock.apply.mockResolvedValueOnce({
      kind: 'done',
      devicesSignedOut: false,
      paired: false,
    })
    mock.read.mockResolvedValueOnce(list())
    fireEvent.click(button('Turn on access from your network (LAN)'))
    expect(
      await screen.findByText(en['settings.phone.lanOn']),
    ).toBeInTheDocument()
    expect(await screen.findByLabelText('Address')).toBeInTheDocument()
  })

  it('says nothing to turn on when LAN is on but nothing is reachable', async () => {
    mock.read.mockResolvedValue(list({ addresses: [], hidden: 2 }))
    render(<PhoneSection />)
    expect(
      await screen.findByText(
        '2 addresses of virtual networks (Docker, a VM, a VPN) are left out.',
      ),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('tells a WSL target in NAT mode to use mirrored mode', async () => {
    mock.read.mockResolvedValueOnce(
      list({ wslNat: true, addresses: [], hidden: 3 }),
    )
    const { unmount } = render(<PhoneSection />)
    expect(
      await screen.findByText(en['settings.phone.wslNat']),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'How to turn on mirrored mode' }),
    ).toHaveAttribute('href', WSL_MIRRORED_URL)
    expect(screen.queryByText(/left out\./)).toBeNull()
    unmount()

    // Its Tailscale address still works.
    mock.read.mockResolvedValueOnce(
      list({ wslNat: true, addresses: [ts], hidden: 3 }),
    )
    render(<PhoneSection />)
    expect(
      await screen.findByText(en['settings.phone.wslNatSome']),
    ).toBeInTheDocument()
    expect(screen.queryByText(/virtual network/)).toBeNull()
  })

  it('makes a code for the address picked, and counts it down', async () => {
    mock.read.mockResolvedValue(list({ hidden: 1 }))
    render(<PhoneSection />)
    const address = (await screen.findByLabelText(
      'Address',
    )) as HTMLSelectElement
    expect(screen.getByText(/left out\./)).toBeInTheDocument()
    expect(screen.getByText(en['settings.phone.firewall'])).toBeInTheDocument()
    expect(screen.getByText(en['settings.phone.fullWarn'])).toBeInTheDocument()
    fireEvent.change(address, { target: { value: '1' } })
    expect(screen.queryByText(en['settings.phone.firewall'])).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'View only' }))
    expect(screen.queryByText(en['settings.phone.fullWarn'])).toBeNull()
    fireEvent.change(screen.getByLabelText('Stays signed in for'), {
      target: { value: 'never' },
    })
    fireEvent.change(screen.getByLabelText(/^Name \(optional/), {
      target: { value: ' Pixel ' },
    })

    // Cancelled: no code.
    mock.pair.mockResolvedValueOnce({ kind: 'cancelled' })
    fireEvent.click(button('Make the QR code'))
    await waitFor(() =>
      expect(mock.pair).toHaveBeenCalledWith({
        address: 1,
        role: 'view',
        name: 'Pixel',
        expires: 'never',
      }),
    )
    expect(screen.queryByLabelText('Pairing code')).toBeNull()

    mock.pair.mockResolvedValueOnce(code())
    fireEvent.click(button('Make the QR code'))
    expect(await screen.findByLabelText('Pairing code')).toHaveTextContent(
      'AAAAA-11111',
    )
    expect(
      screen.getByRole('img', { name: 'QR code of the pairing link' }),
    ).toHaveAttribute('src', 'data:image/png;base64,code')
    expect(screen.getByText(/Expires in 5:00/)).toBeInTheDocument()
    await waitFor(
      () => expect(screen.getByText(/Expires in 4:5\d/)).toBeInTheDocument(),
      { timeout: 3000 },
    )

    fireEvent.click(button('Copy link'))
    await waitFor(() =>
      expect(mock.copy).toHaveBeenCalledWith(
        'http://192.168.1.20:7680/pair?code=AAAAA-11111',
      ),
    )
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeVisible()

    fireEvent.click(button('New code'))
    expect(button('Make the QR code')).toBeVisible()
  })

  it('shows an expired code, without a QR code when it has none', async () => {
    mock.read.mockResolvedValue(list())
    mock.pair.mockResolvedValue(code({ expiresIn: 0, qr: '' }))
    render(<PhoneSection />)
    fireEvent.click(
      await screen.findByRole('button', { name: 'Make the QR code' }),
    )
    expect(
      await screen.findByText('This code expired. Make a new one.'),
    ).toBeInTheDocument()
    fireEvent.click(button('New code'))
    expect(button('Make the QR code')).toBeVisible()
  })

  it('a copy that fails leaves the link to select', async () => {
    mock.read.mockResolvedValue(list())
    mock.pair.mockResolvedValue(code({ qr: '' }))
    mock.copy.mockRejectedValue(new Error('no clipboard'))
    render(<PhoneSection />)
    fireEvent.click(
      await screen.findByRole('button', { name: 'Make the QR code' }),
    )
    expect(await screen.findByLabelText('Pairing code')).toBeInTheDocument()
    expect(screen.queryByRole('img')).toBeNull()
    fireEvent.click(button('Copy link'))
    await waitFor(() => expect(mock.copy).toHaveBeenCalled())
    expect(button('Copy link')).toBeVisible()
  })

  it('refuses a name too long, and shows a refusal of the app', async () => {
    mock.read.mockResolvedValue(list())
    render(<PhoneSection />)
    fireEvent.change(await screen.findByLabelText(/^Name \(optional/), {
      target: { value: 'é'.repeat(40) },
    })
    fireEvent.click(button('Make the QR code'))
    expect(await screen.findByRole('alert')).toHaveTextContent('64')
    expect(mock.pair).not.toHaveBeenCalled()

    fireEvent.change(screen.getByLabelText(/^Name \(optional/), {
      target: { value: '' },
    })
    mock.pair.mockResolvedValueOnce({
      kind: 'refused',
      code: 'limit',
      message: '',
    })
    fireEvent.click(button('Make the QR code'))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      en['settings.phone.error.limit'],
    )
    expect(mock.pair).toHaveBeenCalledWith(
      expect.objectContaining({ role: 'full', expires: '30d', name: '' }),
    )
  })

  it('shows the address alone, with its QR code when there is one', async () => {
    mock.read.mockResolvedValue(list())
    render(<PhoneSection />)
    fireEvent.click(await screen.findByRole('radio', { name: 'Link only' }))
    expect(
      screen.getByRole('img', { name: 'QR code of the address' }),
    ).toHaveAttribute('src', lan.qr)
    expect(screen.getByText(lan.url)).toBeInTheDocument()
    expect(screen.getByText(en['settings.phone.plainHint'])).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Address'), {
      target: { value: '1' },
    })
    expect(screen.queryByRole('img')).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'Pair it' }))
    expect(button('Make the QR code')).toBeVisible()
  })

  it('with sign-in off: the link alone, no code, no password', async () => {
    mock.read.mockResolvedValue(list({ auth: false }))
    render(<PhoneSection />)
    expect(
      await screen.findByText(en['settings.phone.noAuth']),
    ).toBeInTheDocument()
    expect(screen.getByText(lan.url)).toBeInTheDocument()
    expect(screen.queryByText(en['settings.phone.plainHint'])).toBeNull()
    expect(
      screen.queryByRole('button', { name: 'Show the password' }),
    ).toBeNull()
    expect(screen.queryByRole('radio')).toBeNull()
  })

  it('shows the password after the app asked, and hides it', async () => {
    mock.read.mockResolvedValue(list())
    render(<PhoneSection />)
    mock.password.mockResolvedValueOnce({ kind: 'cancelled' })
    fireEvent.click(
      await screen.findByRole('button', { name: 'Show the password' }),
    )
    await waitFor(() => expect(mock.password).toHaveBeenCalledTimes(1))
    expect(button('Show the password')).toBeVisible()

    mock.password.mockResolvedValueOnce({
      kind: 'refused',
      code: 'no_password',
      message: '',
    })
    fireEvent.click(button('Show the password'))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      en['settings.phone.error.no_password'],
    )

    mock.password.mockResolvedValueOnce({
      kind: 'ok',
      user: 'admin',
      password: 'pw-test-1',
    })
    fireEvent.click(button('Show the password'))
    expect(await screen.findByText('pw-test-1')).toBeInTheDocument()
    expect(screen.getByText('admin')).toBeInTheDocument()
    fireEvent.click(button('Hide'))
    expect(screen.queryByText('pw-test-1')).toBeNull()
  })

  it('a reply after the section closed changes nothing', async () => {
    let read: (r: PhoneAddressesRead) => void = () => {}
    mock.read.mockReturnValueOnce(new Promise((r) => (read = r)))
    const first = render(<PhoneSection />)
    first.unmount()
    await act(async () => read(list()))

    const pending = <T,>() => {
      let done: (v: T) => void = () => {}
      const p = new Promise<T>((r) => (done = r))
      return { p, done }
    }
    // A pairing, a password and a LAN change whose answers come late.
    for (const step of ['pair', 'password', 'lan'] as const) {
      mock.read.mockResolvedValueOnce(
        step === 'lan' ? list({ lan: false, addresses: [] }) : list(),
      )
      const view = render(<PhoneSection />)
      if (step === 'pair') {
        const d = pending<PhonePairResult>()
        mock.pair.mockReturnValueOnce(d.p)
        fireEvent.click(
          await screen.findByRole('button', { name: 'Make the QR code' }),
        )
        view.unmount()
        await act(async () => d.done(code()))
      } else if (step === 'password') {
        const d = pending<PasswordResult>()
        mock.password.mockReturnValueOnce(d.p)
        fireEvent.click(
          await screen.findByRole('button', { name: 'Show the password' }),
        )
        view.unmount()
        await act(async () =>
          d.done({ kind: 'ok', user: 'admin', password: 'late' }),
        )
      } else {
        const d = pending<StartOptionsApplied>()
        mock.apply.mockReturnValueOnce(d.p)
        fireEvent.click(
          await screen.findByRole('button', {
            name: 'Turn on access from your network (LAN)',
          }),
        )
        view.unmount()
        await act(async () =>
          d.done({ kind: 'done', devicesSignedOut: false, paired: false }),
        )
      }
    }
    expect(mock.read).toHaveBeenCalledTimes(4)
  })
})
