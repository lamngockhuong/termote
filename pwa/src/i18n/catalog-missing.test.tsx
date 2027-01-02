import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSettings } from '../hooks/use-settings'
import {
  onPreloadError,
  resetAppUpdate,
  useAppUpdate,
} from '../utils/app-update'
import type { Locale } from '.'
import { LOADERS, resetCatalogsForTest } from './catalogs'
import { I18nProvider, useT } from './i18n-context'

// A third language, in these tests alone: its catalog comes from the loader
// each test gives
vi.mock('./languages', async (original) => {
  const real = await original<typeof import('./languages')>()
  return {
    ...real,
    LANGUAGES: { ...real.LANGUAGES, ja: { ...real.LANGUAGES.en, name: 'J' } },
    LOCALES: [...real.LOCALES, 'ja'],
  }
})

const mockFetchHealth = vi.fn()
vi.mock('../hooks/use-mux-api', async (original) => ({
  ...(await original<typeof import('../hooks/use-mux-api')>()),
  fetchHealth: () => mockFetchHealth(),
}))

const JA = './messages/ja/index.ts'
const ja = 'ja' as Locale
const reload = vi.fn()
const put = vi.fn()

// What Vite's import() does when a chunk cannot be fetched: the event first,
// with the error, then the rejection with the same one
async function failingImport(): Promise<never> {
  // Safari's words, which name no file
  const err = new TypeError('Importing a module script failed.')
  window.dispatchEvent(
    Object.assign(new Event('vite:preloadError', { cancelable: true }), {
      payload: err,
    }),
  )
  throw err
}

let pick: (language: Locale) => void

function Show() {
  const { t, locale } = useT()
  const { settings, updateSetting } = useSettings()
  const { stale } = useAppUpdate()
  pick = (l) => updateSetting('language', l)
  return (
    <p>
      {`${locale}:${t('common.next')} saved:${settings.language} stale:${stale}`}
    </p>
  )
}

const show = () =>
  render(
    <I18nProvider>
      <Show />
    </I18nProvider>,
  )
// Past the macrotask the failure is looked at in, and what a reload awaits
const settle = () => act(() => new Promise((r) => setTimeout(r, 20)))
const saved = () =>
  JSON.parse(localStorage.getItem('termote-settings')!).language
const kept = () =>
  Promise.all(put.mock.calls.map(([, res]) => (res as Response).clone().text()))

describe('a catalog that cannot be loaded', () => {
  beforeEach(() => {
    localStorage.setItem('termote-settings', JSON.stringify({ language: 'ja' }))
    vi.stubGlobal('caches', { open: async () => ({ put }) })
    vi.spyOn(window, 'location', 'get').mockReturnValue({
      reload,
    } as unknown as Location)
    window.addEventListener('vite:preloadError', onPreloadError)
    // The server cannot be reached either
    mockFetchHealth.mockRejectedValue(new TypeError('Failed to fetch'))
    LOADERS[JA] = vi.fn(failingImport)
  })

  afterEach(() => {
    window.removeEventListener('vite:preloadError', onPreloadError)
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    reload.mockReset()
    put.mockReset()
    delete LOADERS[JA]
    resetCatalogsForTest()
    resetAppUpdate()
    document.documentElement.lang = 'en'
  })

  it.each([
    ['offline', () => {}],
    ['online', () => mockFetchHealth.mockResolvedValue({ status: 'ok' })],
  ])(
    'never reloads the page, %s: English, the choices kept',
    async (_, set) => {
      set()
      show()
      await settle()
      expect(
        screen.getByText('en:Next saved:ja stale:true'),
      ).toBeInTheDocument()
      expect(document.documentElement.lang).toBe('en')
      expect(saved()).toBe('ja')
      expect(reload).not.toHaveBeenCalled()
      expect(mockFetchHealth).not.toHaveBeenCalled()
      // The push worker keeps the language it had
      expect(put).not.toHaveBeenCalled()
    },
  )

  it('tries again back online and shown again, until it loads', async () => {
    show()
    await settle()
    expect(LOADERS[JA]).toHaveBeenCalledTimes(1)
    act(() => void window.dispatchEvent(new Event('online')))
    await settle()
    expect(LOADERS[JA]).toHaveBeenCalledTimes(2)
    expect(reload).not.toHaveBeenCalled()

    const visible = vi.spyOn(document, 'visibilityState', 'get')
    visible.mockReturnValue('hidden')
    act(() => void document.dispatchEvent(new Event('visibilitychange')))
    await settle()
    expect(LOADERS[JA]).toHaveBeenCalledTimes(2)

    const load = vi.fn(async () => ({ 'common.next': '次へ' }))
    LOADERS[JA] = load
    visible.mockReturnValue('visible')
    act(() => void document.dispatchEvent(new Event('visibilitychange')))
    await settle()
    expect(screen.getByText('ja:次へ saved:ja stale:false')).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('ja')
    expect(await kept()).toEqual(['ja'])

    act(() => void window.dispatchEvent(new Event('online')))
    await settle()
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('goes from Vietnamese to English, and back when it is picked', async () => {
    localStorage.setItem('termote-settings', JSON.stringify({ language: 'vi' }))
    show()
    act(() => pick(ja))
    await settle()
    expect(screen.getByText('en:Next saved:ja stale:true')).toBeInTheDocument()
    expect(await kept()).toEqual(['vi'])
    act(() => pick('vi'))
    expect(screen.getByText('vi:Tiếp saved:vi stale:false')).toBeInTheDocument()
    expect(reload).not.toHaveBeenCalled()
  })

  it('still reloads for the chunk of a view', async () => {
    show()
    await settle()
    await expect(failingImport()).rejects.toThrow()
    await settle()
    expect(reload).toHaveBeenCalledTimes(1)
  })
})
