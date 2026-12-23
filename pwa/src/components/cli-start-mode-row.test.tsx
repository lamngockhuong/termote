import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Locale } from '../i18n'
import { I18nContext } from '../i18n/i18n-context'
import { CliStartModeRow } from './cli-start-mode-row'

type Reply = { status: number; body: unknown }
const saved = (mode: string): Reply => ({
  status: 200,
  body: { modes: { claude: mode } },
})

function stub(...replies: Reply[]) {
  const calls: { url: string; method: string; body?: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({
        url,
        method: init?.method ?? 'GET',
        body: init?.body as string | undefined,
      })
      const r = replies.shift()
      if (!r) throw new TypeError('offline')
      return new Response(JSON.stringify(r.body), { status: r.status })
    }),
  )
  return calls
}

const show = async (modes: 'safe' | 'all' = 'all') => {
  render(<CliStartModeRow modes={modes} />)
  await act(async () => {})
}
const NAME = { name: 'Claude Code started from the CLI' }
const pick = async (value: string) => {
  fireEvent.change(screen.getByRole('combobox', NAME), { target: { value } })
  await act(async () => {})
}

describe('CliStartModeRow', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('shows the saved mode, never offers bypass, and saves another', async () => {
    const calls = stub(saved('auto'), { status: 200, body: { ok: true } })
    await show()
    expect(screen.getByRole('combobox', NAME)).toHaveValue('auto')
    expect(
      screen.getByRole('region', { name: 'Started from the CLI' }),
    ).toContainElement(screen.getByRole('combobox', NAME))
    expect(screen.getByRole('combobox', NAME)).toHaveAccessibleDescription(
      /^In this mode Claude Code acts without asking.*When termote agents start.*Approved jobs/,
    )
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Ask first',
      '⚠ Accept edits',
      'Auto',
    ])
    await pick('default')
    expect(calls[1]).toEqual({
      url: '/api/mux/cli-start-mode',
      method: 'PUT',
      body: JSON.stringify({ kind: 'claude', mode: 'default' }),
    })
    expect(screen.getByRole('combobox', NAME)).toHaveValue('default')
    // It asks: no shield, and ⚠ on Auto in the list instead
    expect(screen.getByRole('option', { name: '⚠ Auto' })).toBeInTheDocument()
    expect(screen.getByRole('combobox', NAME)).toHaveAccessibleDescription(
      /^When termote agents start/,
    )
  })

  it('drops a read begun before a save that answers after it', async () => {
    let late: (r: Response) => void = () => {}
    let reads = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'PUT') return new Response('{"ok":true}')
        if (reads++ === 0)
          return new Response(JSON.stringify(saved('default').body))
        return new Promise<Response>((r) => {
          late = r
        })
      }),
    )
    const withLocale = (locale: Locale) => (
      <I18nContext.Provider value={{ appLocale: locale, tourLocale: locale }}>
        <CliStartModeRow modes="all" />
      </I18nContext.Provider>
    )
    const { rerender } = render(withLocale('en'))
    await act(async () => {})
    // Another language reads again
    rerender(withLocale('vi'))
    await act(async () => {})
    expect(reads).toBe(2)
    fireEvent.change(screen.getByRole('combobox'), {
      target: { value: 'auto' },
    })
    await act(async () => {})
    await act(async () =>
      late(new Response(JSON.stringify(saved('default').body))),
    )
    expect(screen.getByRole('combobox')).toHaveValue('auto')
  })

  it('leaves only Ask first to a client that may not loosen', async () => {
    stub(saved('auto'))
    await show('safe')
    expect(screen.getByRole('combobox', NAME)).toHaveValue('auto')
    expect(screen.getByRole('option', { name: 'Ask first' })).toBeEnabled()
    expect(screen.getByRole('option', { name: 'Auto' })).toBeDisabled()
  })

  it('keeps the saved mode and says why when a save fails', async () => {
    stub(saved('default'), {
      status: 403,
      body: { error: 'x', code: 'mode_refused' },
    })
    await show()
    await pick('auto')
    expect(screen.getByRole('alert')).toHaveTextContent('Only you pick a mode')
    expect(screen.getByRole('combobox', NAME)).toHaveValue('default')
    // No answer at all
    await pick('auto')
    expect(screen.getByRole('alert')).toBeInTheDocument()
    expect(screen.getByRole('combobox', NAME)).toHaveValue('default')
  })

  it('shows nothing on an older server, an odd answer or no answer', async () => {
    for (const replies of [
      [{ status: 404, body: { error: 'not found' } }],
      [{ status: 200, body: { modes: {} } }],
      [],
    ] as Reply[][]) {
      stub(...replies)
      const { container, unmount } = render(<CliStartModeRow modes="all" />)
      await act(async () => {})
      expect(container).toBeEmptyDOMElement()
      unmount()
    }
  })

  it('says a saved file that cannot be read', async () => {
    stub({ status: 409, body: { error: 'x', code: 'start_mode_unreadable' } })
    await show()
    expect(screen.getByRole('alert')).toHaveTextContent('cannot be read')
    expect(screen.queryByRole('combobox')).toBeNull()
  })
})
