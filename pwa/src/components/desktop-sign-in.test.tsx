import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { StrictMode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/i18n-context'
import { PAIR_COMMAND, SIGNIN_PATH } from '../utils/desktop-signin'
import { DesktopSignIn } from './desktop-sign-in'

afterEach(() => {
  vi.unstubAllGlobals()
  window.history.replaceState(null, '', '/')
})

// The answer to the automatic attempt when the screen opens, after which
// the manual form shows
const AUTO_FAILED = { ok: false, error: 'auto_old', target: 'This computer' }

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

// Renders the screen and waits for its automatic attempt to fail
async function renderManual() {
  const go = renderScreen()
  await screen.findByLabelText('Pairing code')
  return go
}

const body = (fetchMock: ReturnType<typeof vi.fn>, i = 0) =>
  JSON.parse((fetchMock.mock.calls[i][1] as RequestInit).body as string)

describe('DesktopSignIn', () => {
  it('tells how to get a code, then signs in with it and opens next', async () => {
    window.history.replaceState(null, '', '/login?next=%2Fs%2Fa%23x')
    const fetchMock = answer(
      AUTO_FAILED,
      { ok: false, error: 'wrong' },
      { ok: true },
    )
    const go = await renderManual()
    expect(screen.getByText(PAIR_COMMAND)).toBeInTheDocument()
    const field = screen.getByLabelText('Pairing code')
    // Nothing to send yet
    fireEvent.submit(field.closest('form') as HTMLFormElement)
    expect(fetchMock).toHaveBeenCalledTimes(1)

    fireEvent.change(field, { target: { value: ' ABCDE-FGHIJ ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(
      await screen.findByText('That code or password is not right.'),
    ).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledWith(SIGNIN_PATH, expect.anything())
    expect(body(fetchMock)).toEqual({ auto: true })
    expect(body(fetchMock, 1)).toEqual({ code: 'ABCDE-FGHIJ' })
    expect(go).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(go).toHaveBeenCalledWith('/s/a#x'))
  })

  it('signs in with the password instead', async () => {
    const fetchMock = answer(AUTO_FAILED, { ok: true })
    const go = await renderManual()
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
    expect(body(fetchMock, 1)).toEqual({
      username: 'admin',
      password: 'secret',
    })
  })

  it('sends no password without a username, and switches back to the code', async () => {
    const fetchMock = answer(AUTO_FAILED, { ok: true })
    await renderManual()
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
    expect(fetchMock).toHaveBeenCalledTimes(1)
    fireEvent.click(
      screen.getByRole('button', { name: 'Use a pairing code instead' }),
    )
    expect(screen.getByLabelText('Pairing code')).toBeInTheDocument()
  })

  it('shows Signing in while it waits, and sends once', async () => {
    let release!: (r: Response) => void
    const fetchMock = vi.fn()
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify(AUTO_FAILED), {
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    fetchMock.mockImplementation(
      () =>
        new Promise<Response>((resolve) => {
          release = resolve
        }),
    )
    vi.stubGlobal('fetch', fetchMock)
    await renderManual()
    fireEvent.change(screen.getByLabelText('Pairing code'), {
      target: { value: 'ABCDE-FGHIJ' },
    })
    const form = screen.getByLabelText('Pairing code').closest('form')
    fireEvent.submit(form as HTMLFormElement)
    const busy = await screen.findByRole('button', { name: 'Signing in…' })
    expect(busy).toBeDisabled()
    fireEvent.submit(form as HTMLFormElement)
    expect(fetchMock).toHaveBeenCalledTimes(2)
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
    answer(AUTO_FAILED, { ok: true })
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign, search: '' })
    render(
      <I18nProvider>
        <DesktopSignIn />
      </I18nProvider>,
    )
    fireEvent.change(await screen.findByLabelText('Pairing code'), {
      target: { value: 'ABCDE-FGHIJ' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(assign).toHaveBeenCalledWith('/'))
  })

  it('asks once when it opens, however often it renders', async () => {
    const fetchMock = answer(AUTO_FAILED)
    // As main.tsx renders it: no go, so a new default each render
    render(
      <I18nProvider>
        <DesktopSignIn />
      </I18nProvider>,
    )
    const field = await screen.findByLabelText('Pairing code')
    fireEvent.change(field, { target: { value: 'A' } })
    fireEvent.change(field, { target: { value: 'AB' } })
    await new Promise((r) => setTimeout(r, 50))
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('asks once under StrictMode, and shows a reason without a target', async () => {
    const fetchMock = answer({ ok: false, error: 'auto_wait' })
    // StrictMode runs the opening effect twice
    render(
      <StrictMode>
        <I18nProvider>
          <DesktopSignIn go={vi.fn()} />
        </I18nProvider>
      </StrictMode>,
    )
    expect(
      await screen.findByText(
        'Pairing was tried a moment ago. Wait a little and try again, or sign in below.',
      ),
    ).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('pairs itself when it opens, and opens next', async () => {
    window.history.replaceState(null, '', '/login?next=%2Fs%2Fa')
    const fetchMock = answer({ ok: true })
    const go = renderScreen()
    expect(
      screen.getByText('Pairing this app with Termote…'),
    ).toBeInTheDocument()
    expect(screen.queryByLabelText('Pairing code')).toBeNull()
    await waitFor(() => expect(go).toHaveBeenCalledWith('/s/a'))
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(body(fetchMock)).toEqual({ auto: true })
  })

  it('after a sign-out, pairs again only on the button', async () => {
    const fetchMock = answer(
      { ok: false, error: 'auto_signed_out', target: 'WSL: Ubuntu' },
      { ok: false, error: 'auto_wait', target: 'WSL: Ubuntu' },
      { ok: true },
    )
    const go = renderScreen()
    expect(
      await screen.findByText(
        'This app was signed out of Termote on WSL: Ubuntu.',
      ),
    ).toBeInTheDocument()
    // Only the button, the manual form behind a link
    expect(screen.queryByLabelText('Pairing code')).toBeNull()
    expect(screen.queryByText(PAIR_COMMAND)).toBeNull()
    expect(
      screen.getByRole('button', { name: 'Sign in another way' }),
    ).toBeInTheDocument()
    expect(go).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Pair automatically' }))
    expect(
      await screen.findByText(
        'Pairing was tried a moment ago. Wait a little and try again, or sign in below.',
      ),
    ).toBeInTheDocument()
    expect(body(fetchMock, 1)).toEqual({ auto: true, user: true })
    // Pairing failed: the manual form shows, without the link
    expect(screen.getByLabelText('Pairing code')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Sign in another way' }),
    ).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Pair automatically' }))
    await waitFor(() => expect(go).toHaveBeenCalledWith('/'))
  })

  it('after a sign-out, shows the manual form on the link and keeps it', async () => {
    const fetchMock = answer(
      { ok: false, error: 'auto_signed_out', target: 'This computer' },
      { ok: false, error: 'auto_wait', target: 'This computer' },
      { ok: true },
    )
    const go = renderScreen()
    fireEvent.click(
      await screen.findByRole('button', { name: 'Sign in another way' }),
    )
    expect(screen.getByText('Or sign in yourself:')).toBeInTheDocument()
    expect(screen.getByText(PAIR_COMMAND)).toBeInTheDocument()
    expect(screen.getByLabelText('Pairing code')).toHaveFocus()
    // A press that fails says why, the form still open
    fireEvent.click(screen.getByRole('button', { name: 'Pair automatically' }))
    expect(
      await screen.findByText(
        'Pairing was tried a moment ago. Wait a little and try again, or sign in below.',
      ),
    ).toBeInTheDocument()
    expect(body(fetchMock, 1)).toEqual({ auto: true, user: true })
    fireEvent.change(await screen.findByLabelText('Pairing code'), {
      target: { value: 'ABCDE-FGHIJ' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(go).toHaveBeenCalledWith('/'))
    expect(body(fetchMock, 2)).toEqual({ code: 'ABCDE-FGHIJ' })
  })

  it('shows what the CLI said, or a sign-in reason', async () => {
    answer(
      {
        ok: false,
        error: 'auto_refused',
        message: 'Termote is not running',
        target: 'This computer',
      },
      { ok: false, error: 'unreachable' },
    )
    renderScreen()
    expect(
      await screen.findByText(
        'Termote on This computer could not make a pairing code: Termote is not running',
      ),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Pair automatically' }))
    expect(
      await screen.findByText('Termote cannot be reached right now.'),
    ).toBeInTheDocument()
  })
})
