import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  autoPairOffered,
  desktopAutoSignIn,
  desktopSignIn,
  isSignInError,
  isSignInPage,
  SIGNIN_PATH,
  signInNext,
} from './desktop-signin'

afterEach(() => vi.unstubAllGlobals())

function answer(res: Response | Error) {
  const fetchMock = vi.fn(async () => {
    if (res instanceof Error) throw res
    return res
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })

describe('desktopSignIn', () => {
  it('posts the code to the app and reads its answer', async () => {
    const fetchMock = answer(json({ ok: true }))
    expect(await desktopSignIn({ code: 'ABCDE-FGHIJ' })).toBeNull()
    expect(fetchMock).toHaveBeenCalledWith(SIGNIN_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"code":"ABCDE-FGHIJ"}',
    })
  })

  it('posts the password the same way', async () => {
    const fetchMock = answer(json({ ok: true }))
    await desktopSignIn({ username: 'admin', password: 'pw' })
    expect(fetchMock.mock.calls[0]).toEqual([
      SIGNIN_PATH,
      expect.objectContaining({
        body: '{"username":"admin","password":"pw"}',
      }),
    ])
  })

  it.each([
    'wrong',
    'busy',
    'conflict',
    'unavailable',
    'unreachable',
    'failed',
  ] as const)('passes on %s', async (error) => {
    answer(json({ ok: false, error }))
    expect(await desktopSignIn({ code: 'x' })).toBe(error)
  })

  it('reads anything else as failed', async () => {
    answer(json({ ok: false, error: 'strange' }))
    expect(await desktopSignIn({ code: 'x' })).toBe('failed')
    answer(new Response('not json'))
    expect(await desktopSignIn({ code: 'x' })).toBe('failed')
    answer(json({ error: 'bad request' }, 400))
    expect(await desktopSignIn({ code: 'x' })).toBe('failed')
  })

  it('says unreachable when the request fails', async () => {
    answer(new TypeError('network'))
    expect(await desktopSignIn({ code: 'x' })).toBe('unreachable')
  })
})

describe('desktopAutoSignIn', () => {
  it("asks the app to pair itself, marking the user's press", async () => {
    const fetchMock = answer(json({ ok: true }))
    expect(await desktopAutoSignIn(false)).toBeNull()
    expect((fetchMock.mock.calls[0] as unknown[])[1]).toEqual(
      expect.objectContaining({ body: '{"auto":true}' }),
    )
    answer(json({ ok: true }))
    await desktopAutoSignIn(true)
    expect((vi.mocked(fetch).mock.calls[0][1] as RequestInit).body).toBe(
      '{"auto":true,"user":true}',
    )
  })

  it('passes on why, with what the CLI said and the target', async () => {
    answer(
      json({
        ok: false,
        error: 'auto_refused',
        message: 'no server',
        target: 'This computer',
      }),
    )
    expect(await desktopAutoSignIn(false)).toEqual({
      error: 'auto_refused',
      message: 'no server',
      target: 'This computer',
    })
    answer(json({ ok: false, error: 'wrong', message: 1 }))
    expect(await desktopAutoSignIn(false)).toEqual({ error: 'wrong' })
  })

  it('reads anything else as failed, and a failed request as unreachable', async () => {
    answer(json({ ok: false, error: 'strange' }))
    expect(await desktopAutoSignIn(false)).toEqual({ error: 'failed' })
    answer(json({ error: 'bad request' }, 400))
    expect(await desktopAutoSignIn(false)).toEqual({ error: 'failed' })
    answer(new TypeError('network'))
    expect(await desktopAutoSignIn(true)).toEqual({ error: 'unreachable' })
  })

  it('tells sign-in reasons from automatic ones', () => {
    expect(isSignInError('wrong')).toBe(true)
    expect(isSignInError('auto_limit')).toBe(false)
  })

  it('offers pairing alone only after a sign-out', () => {
    expect(autoPairOffered({ error: 'auto_signed_out' })).toBe(true)
    expect(autoPairOffered({ error: 'auto_wait' })).toBe(false)
    expect(autoPairOffered({ error: 'unreachable' })).toBe(false)
    expect(autoPairOffered(null)).toBe(false)
  })
})

describe('signInNext', () => {
  it.each([
    ['?next=%2Fs%2Fa%23%2Fs%2F1', '/s/a#/s/1'],
    ['?next=%2F%3Fmachine%3Dx', '/?machine=x'],
    ['', '/'],
    ['?next=https%3A%2F%2Fevil', '/'],
    ['?next=%2F%2Fevil', '/'],
    ['?next=%2F%5Cevil', '/'],
    ['?next=%2Flogin%3Fnext%3D%2F', '/'],
    ['?next=%2Fpair', '/'],
    ['?next=relative', '/'],
    ['?next=%2F%09%2Fevil.com', '/'],
    ['?next=%2F%0A%2Fevil.com', '/'],
    ['?next=%2F%0D%2F%2Fevil.com', '/'],
  ])('%s goes to %s', (search, want) => {
    expect(signInNext(search)).toBe(want)
  })
})

describe('isSignInPage', () => {
  it('is /login and /pair only', () => {
    expect(isSignInPage('/login')).toBe(true)
    expect(isSignInPage('/pair')).toBe(true)
    expect(isSignInPage('/')).toBe(false)
    expect(isSignInPage('/login/x')).toBe(false)
  })
})
