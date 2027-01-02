import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
  useSyncExternalStore,
} from 'react'
import { readSettings, useSettings } from '../hooks/use-settings'
import { keepNotifyLocale } from '../utils/notify-locale'
import { browserLanguages, type Locale, resolveLocale } from '.'
import {
  type CatalogStatus,
  catalogStatus,
  loadLocale,
  subscribeCatalogs,
  tFor,
} from './catalogs'
import type { MessageKey } from './messages/en'
import type { Translate } from './translate'

export { tFor }

// English everywhere until a provider says otherwise (a component rendered
// on its own, in a test)
export const I18nContext = createContext<Locale>('en')

// The language picked in Settings, or the browser's, outside React
export function wantedLocale(): Locale {
  return resolveLocale(readSettings().language, browserLanguages())
}

// The same inside it, and whether its catalog is there
export function useWantedLocale(): { wanted: Locale; status: CatalogStatus } {
  const { settings } = useSettings()
  const wanted = resolveLocale(settings.language, browserLanguages())
  const status = useSyncExternalStore(subscribeCatalogs, () =>
    catalogStatus(wanted),
  )
  return { wanted, status }
}

// The language picked in Settings (or the browser's), for everything below;
// <html lang> and the words of a push notification follow it. One whose
// catalog is being fetched leaves the app in the language it shows until the
// catalog is there, and one that cannot be had leaves it in English, the
// push notifications in theirs.
export function I18nProvider({ children }: { children: ReactNode }) {
  const { wanted, status } = useWantedLocale()
  const [shown, setShown] = useState<Locale>(status === 'ready' ? wanted : 'en')
  const locale =
    status === 'ready' ? wanted : status === 'missing' ? 'en' : shown
  if (locale !== shown) setShown(locale)

  useEffect(() => {
    void loadLocale(wanted)
  }, [wanted])
  useEffect(() => {
    document.documentElement.lang = locale
    if (locale === wanted) void keepNotifyLocale(locale)
  }, [locale, wanted])

  const missing = status === 'missing'
  useEffect(() => {
    if (!missing) return
    const retry = () => {
      if (document.visibilityState === 'visible') void loadLocale(wanted)
    }
    window.addEventListener('online', retry)
    document.addEventListener('visibilitychange', retry)
    return () => {
      window.removeEventListener('online', retry)
      document.removeEventListener('visibilitychange', retry)
    }
  }, [missing, wanted])

  return <I18nContext.Provider value={locale}>{children}</I18nContext.Provider>
}

export interface UseT {
  t: Translate<MessageKey>
  locale: Locale
}

// The app's language
export function useT(): UseT {
  const locale = useContext(I18nContext)
  return { t: tFor(locale), locale }
}
