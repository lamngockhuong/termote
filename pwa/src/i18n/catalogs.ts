import type { Locale } from '.'
import { en, type MessageKey } from './messages/en'
import { vi } from './messages/vi'
import { createT, type Translate } from './translate'

// The message catalogs. English and Vietnamese come with the app; any other
// language is a chunk of its own (assets/i18n/, vite.config.ts), fetched the
// first time it is wanted.

type Catalog = Record<string, string>

// How each other catalog is fetched, by its file
export const LOADERS = import.meta.glob<Catalog>(
  [
    './messages/*/index.ts',
    '!./messages/en/index.ts',
    '!./messages/vi/index.ts',
  ],
  { import: 'default' },
)

declare global {
  interface Window {
    // The built file of each such catalog the page offers, by its language: a
    // script in the page sets it (catalogPreload in vite.config.ts), none in dev
    termoteCatalogs?: Record<string, string>
  }
}

// How often a catalog's import was tried again on this page
let retries = 0

// One t per language, made once
type Ts = Partial<Record<Locale, Translate<MessageKey>>>
const EN = createT<MessageKey>(en, en, 'en')
const WITH_APP: Ts = { en: EN, vi: createT(vi, en, 'vi') }
let loaded: Ts = { ...WITH_APP }

const loading = new Map<Locale, Promise<void>>()
const missing = new Set<Locale>()
// What failed imports were rejected with, until takeCatalogError asks
const errors = new Set<unknown>()
const listeners = new Set<() => void>()

// Test seam: back to the catalogs of a fresh page
export function resetCatalogsForTest() {
  loaded = { ...WITH_APP }
  loading.clear()
  missing.clear()
  errors.clear()
  retries = 0
}

// t of a language; English while its catalog is not there
export function tFor(locale: Locale): Translate<MessageKey> {
  return loaded[locale] ?? EN
}

// missing: its last fetch failed
export type CatalogStatus = 'ready' | 'loading' | 'missing'

export function catalogStatus(locale: Locale): CatalogStatus {
  if (loaded[locale]) return 'ready'
  return missing.has(locale) ? 'missing' : 'loading'
}

export function subscribeCatalogs(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

// A browser may keep a failed import for as long as the page lives, and fail
// the same import() again without asking the network (Chromium before 156,
// Safari 26): another try asks for the file under an address it has not
// failed at. The service worker keeps the file without the query.
async function importCatalog(locale: Locale): Promise<Catalog> {
  const file = missing.has(locale) && window.termoteCatalogs?.[locale]
  if (!file) return LOADERS[`./messages/${locale}/index.ts`]()
  const url = `${file}?retry=${++retries}`
  return (await import(/* @vite-ignore */ url)).default
}

async function fetchCatalog(locale: Locale) {
  try {
    const messages = await importCatalog(locale)
    loaded[locale] = createT(messages, en, locale)
    missing.delete(locale)
  } catch (err) {
    errors.add(err)
    missing.add(locale)
  }
  loading.delete(locale)
  for (const fn of listeners) fn()
}

// Fetches a language's catalog, once: again only after it failed. Never
// rejects; catalogStatus says how it went.
export function loadLocale(locale: Locale): Promise<void> {
  if (loaded[locale]) return Promise.resolve()
  let fetching = loading.get(locale)
  if (!fetching) {
    fetching = fetchCatalog(locale)
    loading.set(locale, fetching)
  }
  return fetching
}

// Whether err is what a catalog's import failed with (asked once). By the
// error itself: Safari's names no file.
export function takeCatalogError(err: unknown): boolean {
  return errors.delete(err)
}

// Longest wait of the first render for a catalog: the app then shows in
// English, and changes when the catalog comes
export const FIRST_RENDER_WAIT_MS = 1000

// Runs render once locale's catalog is there, at once (in this same task)
// for one that comes with the app; in English when it cannot be had, or not
// in time
export function renderWhenReady(locale: Locale, render: () => void) {
  if (loaded[locale]) return render()
  let waiting = true
  const go = () => {
    if (!waiting) return
    waiting = false
    clearTimeout(timer)
    render()
  }
  const timer = setTimeout(go, FIRST_RENDER_WAIT_MS)
  void loadLocale(locale).then(go)
}
