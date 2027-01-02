import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSettings } from '../hooks/use-settings'
import type { Locale } from '.'
import {
  catalogStatus,
  FIRST_RENDER_WAIT_MS,
  LOADERS,
  loadLocale,
  renderWhenReady,
  resetCatalogsForTest,
  tFor,
} from './catalogs'
import { I18nProvider, useT } from './i18n-context'

// A third language, in these tests alone: its small catalog comes from the
// loader each test gives
vi.mock('./languages', async (original) => {
  const real = await original<typeof import('./languages')>()
  return {
    ...real,
    LANGUAGES: { ...real.LANGUAGES, ja: { ...real.LANGUAGES.en, name: 'J' } },
    LOCALES: [...real.LOCALES, 'ja'],
  }
})

const JA = './messages/ja/index.ts'
const ja = 'ja' as Locale
const CATALOG = {
  'common.next': '次へ',
  'common.asksWaiting_other': '質問{count}件',
}

// A loader that answers when told to
function slowLoader() {
  let arrive = () => {}
  const load = vi.fn(
    () =>
      new Promise<Record<string, string>>((resolve) => {
        arrive = () => resolve(CATALOG)
      }),
  )
  LOADERS[JA] = load
  return { load, arrive: () => arrive() }
}

afterEach(() => {
  delete LOADERS[JA]
  resetCatalogsForTest()
  vi.useRealTimers()
  document.documentElement.lang = 'en'
})

describe('loadLocale', () => {
  it('fetches nothing for the languages that come with the app', async () => {
    const { load } = slowLoader()
    expect(catalogStatus('en')).toBe('ready')
    expect(catalogStatus('vi')).toBe('ready')
    await Promise.all([loadLocale('en'), loadLocale('vi')])
    expect(load).not.toHaveBeenCalled()
  })

  it('fetches another one once, in English until it is there', async () => {
    const { load, arrive } = slowLoader()
    const all = Promise.all([loadLocale(ja), loadLocale(ja)])
    expect(catalogStatus(ja)).toBe('loading')
    expect(tFor(ja)('common.next')).toBe('Next')
    arrive()
    await all
    await loadLocale(ja)
    expect(load).toHaveBeenCalledTimes(1)
    expect(catalogStatus(ja)).toBe('ready')
    expect(tFor(ja)('common.next')).toBe('次へ')
    expect(tFor(ja)('common.asksWaiting', { count: 1 })).toBe('質問1件')
    // Not translated yet
    expect(tFor(ja)('common.back')).toBe('Back')
  })

  it('is missing without a catalog', async () => {
    await loadLocale(ja)
    expect(catalogStatus(ja)).toBe('missing')
    expect(tFor(ja)('common.next')).toBe('Next')
  })
})

describe('renderWhenReady', () => {
  it('renders in this same task in a language that comes with the app', () => {
    for (const locale of ['en', 'vi'] as const) {
      const render = vi.fn()
      renderWhenReady(locale, render)
      expect(render).toHaveBeenCalledTimes(1)
    }
  })

  it('waits for the catalog, and renders once', async () => {
    vi.useFakeTimers()
    const { arrive } = slowLoader()
    const render = vi.fn()
    renderWhenReady(ja, render)
    await vi.advanceTimersByTimeAsync(FIRST_RENDER_WAIT_MS - 1)
    expect(render).not.toHaveBeenCalled()
    arrive()
    await vi.advanceTimersByTimeAsync(0)
    expect(render).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(FIRST_RENDER_WAIT_MS)
    expect(render).toHaveBeenCalledTimes(1)
  })

  it('does not wait longer than a moment, nor for one that failed', async () => {
    vi.useFakeTimers()
    const { arrive } = slowLoader()
    const late = vi.fn()
    renderWhenReady(ja, late)
    await vi.advanceTimersByTimeAsync(FIRST_RENDER_WAIT_MS)
    expect(late).toHaveBeenCalledTimes(1)
    arrive()
    await vi.advanceTimersByTimeAsync(0)
    expect(late).toHaveBeenCalledTimes(1)

    resetCatalogsForTest()
    delete LOADERS[JA]
    const failed = vi.fn()
    renderWhenReady(ja, failed)
    await vi.advanceTimersByTimeAsync(0)
    expect(failed).toHaveBeenCalledTimes(1)
  })
})

describe('the app in a language being fetched', () => {
  const put = vi.fn()
  let pick: (language: Locale) => void

  function Show() {
    const { t, locale } = useT()
    const { updateSetting } = useSettings()
    pick = (l) => updateSetting('language', l)
    return <p>{`${locale}:${t('common.next')}`}</p>
  }
  const show = () =>
    render(
      <I18nProvider>
        <Show />
      </I18nProvider>,
    )
  const kept = () =>
    Promise.all(
      put.mock.calls.map(([, res]) => (res as Response).clone().text()),
    )

  beforeEach(() => {
    put.mockReset()
    vi.stubGlobal('caches', { open: async () => ({ put }) })
  })
  afterEach(() => vi.unstubAllGlobals())

  it('keeps the old language until the new one is there, then changes all at once', async () => {
    localStorage.setItem('termote-settings', JSON.stringify({ language: 'vi' }))
    const { arrive } = slowLoader()
    show()
    act(() => pick(ja))
    await act(async () => {})
    expect(screen.getByText('vi:Tiếp')).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('vi')
    expect(await kept()).toEqual(['vi'])
    await act(async () => arrive())
    expect(screen.getByText('ja:次へ')).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('ja')
    expect(await kept()).toEqual(['vi', 'ja'])
  })

  it('starts in English when the catalog is late, and changes when it comes', async () => {
    localStorage.setItem('termote-settings', JSON.stringify({ language: 'ja' }))
    const { arrive } = slowLoader()
    show()
    await act(async () => {})
    expect(screen.getByText('en:Next')).toBeInTheDocument()
    expect(put).not.toHaveBeenCalled()
    await act(async () => arrive())
    expect(screen.getByText('ja:次へ')).toBeInTheDocument()
    expect(await kept()).toEqual(['ja'])
  })
})
