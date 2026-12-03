import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/i18n-context'
import { PAIR_COMMAND, SIGNIN_PATH } from '../utils/desktop-signin'
import { DesktopSignIn } from './desktop-sign-in'

afterEach(() => {
  vi.unstubAllGlobals()
  window.history.replaceState(null, '', '/')
})

function answer(...bodies: unknown[]) {
  const fetchMock = vi.fn(async () => {
    const body = bodies.length > 1 ? bodies.shift() : bodies[0]
    return new Response(JSON.stringify(body), {
      headers: { 'Content-Type': 'application/json' },
    })
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

function renderScreen() {
  const go = vi.fn()
  render(
    <I18nProvider>
      <DesktopSignIn go={go} />
    </I18nProvider>,
  )
  return go
}

const body = (fetchMock: ReturnType<typeof vi.fn>, i = 0) =>
  JSON.parse((fetchMock.mock.calls[i][1] as RequestInit).body as string)

describe('DesktopSignIn', () => {
  it('tells how to get a code, then signs in with it and opens next', async () => {
    window.history.replaceState(null, '', '/login?next=%2Fs%2Fa%23x')
    const fetchMock = answer({ ok: false, error: 'wrong' }, { ok: true })
    const go = renderScreen()
    expect(screen.getByText(PAIR_COMMAND)).toBeInTheDocument()
    const field = screen.getByLabelText('Pairing code')
    // Nothing to send yet
    fireEvent.submit(field.closest('form') as HTMLFormElement)
    expect(fetchMock).not.toHaveBeenCalled()

    fireEvent.change(field, { target: { value: ' ABCDE-FGHIJ ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(
      await screen.findByText('That code or password is not right.'),
    ).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledWith(SIGNIN_PATH, expect.anything())
    expect(body(fetchMock)).toEqual({ code: 'ABCDE-FGHIJ' })
    expect(go).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(go).toHaveBeenCalledWith('/s/a#x'))
  })

  it('signs in with the password instead', async () => {
    const fetchMock = answer({ ok: true })
    const go = renderScreen()
    fireEvent.click(
      screen.getByRole('button', { name: 'Use the password instead' }),
    )
    expect(screen.queryByLabelText('Pairing code')).toBeNull()
    expect(screen.getByLabelText('Username')).toHaveValue('admin')
    fireEvent.change(screen.getByLabelText('Password'), {
      target: { value: 'secret' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(go).toHaveBeenCalledWith('/'))
    expect(body(fetchMock)).toEqual({ username: 'admin', password: 'secret' })
  })

  it('sends no password without a username, and switches back to the code', () => {
    const fetchMock = answer({ ok: true })
    renderScreen()
    fireEvent.click(
      screen.getByRole('button', { name: 'Use the password instead' }),
    )
    fireEvent.change(screen.getByLabelText('Username'), {
      target: { value: ' ' },
    })
    fireEvent.change(screen.getByLabelText('Password'), {
      target: { value: 'secret' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(fetchMock).not.toHaveBeenCalled()
    fireEvent.click(
      screen.getByRole('button', { name: 'Use a pairing code instead' }),
    )
    expect(screen.getByLabelText('Pairing code')).toBeInTheDocument()
  })

  it('shows Signing in while it waits, and sends once', async () => {
    let release!: (r: Response) => void
    const fetchMock = vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          release = resolve
        }),
    )
    vi.stubGlobal('fetch', fetchMock)
    renderScreen()
    fireEvent.change(screen.getByLabelText('Pairing code'), {
      target: { value: 'ABCDE-FGHIJ' },
    })
    const form = screen.getByLabelText('Pairing code').closest('form')
    fireEvent.submit(form as HTMLFormElement)
    const busy = await screen.findByRole('button', { name: 'Signing in…' })
    expect(busy).toBeDisabled()
    fireEvent.submit(form as HTMLFormElement)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    release(
      new Response(JSON.stringify({ ok: false, error: 'busy' }), {
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    expect(
      await screen.findByText('Too many tries. Wait a minute and try again.'),
    ).toBeInTheDocument()
  })

  it('opens the app with window.location by default', async () => {
    answer({ ok: true })
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign, search: '' })
    render(
      <I18nProvider>
        <DesktopSignIn />
      </I18nProvider>,
    )
    fireEvent.change(screen.getByLabelText('Pairing code'), {
      target: { value: 'ABCDE-FGHIJ' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/'))
  })
})
