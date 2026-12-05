import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  fetchPhoneAddresses,
  PASSWORD_PATH,
  PHONE_ADDRESSES_PATH,
  PHONE_PAIR_PATH,
  pairPhone,
  readAddresses,
  showPassword,
} from './desktop-phone'

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status })

const fetchMock = () => vi.mocked(fetch)

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
  vi.stubEnv('MODE', 'desktop')
})
afterEach(() => {
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

const req = {
  address: 1,
  role: 'full',
  name: 'Phone',
  expires: '30d',
} as const

describe('readAddresses', () => {
  it('types every field, odd values as empty', () => {
    expect(
      readAddresses({
        running: true,
        web: true,
        lan: true,
        auth: true,
        wslNat: false,
        hidden: 2,
        addresses: [
          {
            url: 'http://192.168.1.20:7680',
            kind: 'lan',
            iface: 'wlan0',
            qr: 'data:x',
          },
          { url: 'https://box.ts.net', kind: 'tailscale' },
          { url: 'https://x', kind: 'odd' },
          null,
        ],
      }),
    ).toEqual({
      running: true,
      web: true,
      lan: true,
      auth: true,
      wslNat: false,
      hidden: 2,
      addresses: [
        {
          url: 'http://192.168.1.20:7680',
          kind: 'lan',
          iface: 'wlan0',
          qr: 'data:x',
        },
        { url: 'https://box.ts.net', kind: 'tailscale', iface: '', qr: '' },
        { url: 'https://x', kind: 'lan', iface: '', qr: '' },
        { url: '', kind: 'lan', iface: '', qr: '' },
      ],
    })
    expect(readAddresses(null)).toEqual({
      running: false,
      web: false,
      lan: false,
      auth: false,
      wslNat: false,
      hidden: 0,
      addresses: [],
    })
    expect(readAddresses({ hidden: 'x', addresses: 'x' }).hidden).toBe(0)
  })
})

describe('fetchPhoneAddresses', () => {
  it('does nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    expect(await fetchPhoneAddresses()).toEqual({ kind: 'failed' })
    expect(fetch).not.toHaveBeenCalled()
  })

  it('reads the list, never cached', async () => {
    fetchMock().mockResolvedValue(json({ running: true, addresses: [] }))
    const r = await fetchPhoneAddresses()
    expect(r).toMatchObject({ kind: 'ok', addresses: { running: true } })
    expect(fetch).toHaveBeenCalledWith(PHONE_ADDRESSES_PATH, {
      cache: 'no-store',
    })
  })

  it('reads a refusal by its code, else failed', async () => {
    fetchMock().mockResolvedValueOnce(
      json({ code: 'not_full', error: 'view only' }, 403),
    )
    expect(await fetchPhoneAddresses()).toEqual({
      kind: 'refused',
      code: 'not_full',
      message: 'view only',
    })
    fetchMock().mockResolvedValueOnce(
      json({ code: 'failed', error: 'broken' }, 502),
    )
    expect(await fetchPhoneAddresses()).toEqual({
      kind: 'failed',
      message: 'broken',
    })
    fetchMock().mockResolvedValueOnce(new Response('nope', { status: 500 }))
    expect(await fetchPhoneAddresses()).toEqual({ kind: 'failed' })
    fetchMock().mockRejectedValueOnce(new Error('offline'))
    expect(await fetchPhoneAddresses()).toEqual({ kind: 'failed' })
  })
})

describe('pairPhone', () => {
  it('posts the index and typed values, and reads the code', async () => {
    fetchMock().mockResolvedValue(
      json({
        made: true,
        code: 'AAAAA-11111',
        url: 'http://192.168.1.20:7680/pair?code=AAAAA-11111',
        qr: 'data:image/png;base64,x',
        role: 'full',
        expiresIn: 300,
        validFor: 2592000,
      }),
    )
    expect(await pairPhone(req)).toEqual({
      kind: 'ok',
      code: {
        code: 'AAAAA-11111',
        url: 'http://192.168.1.20:7680/pair?code=AAAAA-11111',
        qr: 'data:image/png;base64,x',
        role: 'full',
        expiresIn: 300,
        validFor: 2592000,
      },
    })
    const [path, init] = fetchMock().mock.calls[0]
    expect(path).toBe(PHONE_PAIR_PATH)
    expect(init).toMatchObject({ method: 'POST', cache: 'no-store' })
    expect(JSON.parse(String(init?.body))).toEqual(req)
  })

  it('reads a cancel, an odd answer and a refusal', async () => {
    fetchMock().mockResolvedValueOnce(json({ made: false }))
    expect(await pairPhone(req)).toEqual({ kind: 'cancelled' })
    fetchMock().mockResolvedValueOnce(
      json({ made: true, role: 'admin', expiresIn: 'x' }),
    )
    expect(await pairPhone(req)).toMatchObject({
      kind: 'ok',
      code: { role: 'view', expiresIn: 0, code: '' },
    })
    fetchMock().mockResolvedValueOnce(
      json({ code: 'limit', error: 'wait' }, 429),
    )
    expect(await pairPhone(req)).toEqual({
      kind: 'refused',
      code: 'limit',
      message: 'wait',
    })
  })
})

describe('showPassword', () => {
  it('posts an empty object and reads the password', async () => {
    fetchMock().mockResolvedValueOnce(
      json({ shown: true, user: 'admin', password: 'secret-1' }),
    )
    expect(await showPassword()).toEqual({
      kind: 'ok',
      user: 'admin',
      password: 'secret-1',
    })
    const [path, init] = fetchMock().mock.calls[0]
    expect(path).toBe(PASSWORD_PATH)
    expect(init?.body).toBe('{}')
    fetchMock().mockResolvedValueOnce(json({ shown: false }))
    expect(await showPassword()).toEqual({ kind: 'cancelled' })
    fetchMock().mockResolvedValueOnce(
      json({ code: 'no_password', error: 'none' }, 404),
    )
    expect(await showPassword()).toMatchObject({
      kind: 'refused',
      code: 'no_password',
    })
  })
})
