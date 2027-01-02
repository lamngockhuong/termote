import { createContext, type ReactNode, useContext, useEffect } from 'react'
import { readSettings, useSettings } from '../hooks/use-settings'
import { keepNotifyLocale } from '../utils/notify-locale'
import { browserLanguages, type Locale, resolveLocale } from '.'
import { en, type MessageKey } from './messages/en'
import { vi } from './messages/vi'
import { createT, type Translate } from './translate'

// One t per locale, made once
const T: Record<Locale, Translate<MessageKey>> = {
  en: createT(en, en, 'en'),
  vi: createT(vi, en, 'vi'),
}

export function tFor(locale: Locale): Translate<MessageKey> {
  return T[locale]
}

// English everywhere until a provider says otherwise (a component rendered
// on its own, in a test)
export const I18nContext = createContext<Locale>('en')

// The language picked in Settings, or the browser's, outside React
export function wantedLocale(): Locale {
  return resolveLocale(readSettings().language, browserLanguages())
}

// The language picked in Settings (or the browser's), for everything below;
// <html lang> and the words of a push notification follow it
export function I18nProvider({ children }: { children: ReactNode }) {
  const { settings } = useSettings()
  const locale = resolveLocale(settings.language, browserLanguages())
  useEffect(() => {
    document.documentElement.lang = locale
    void keepNotifyLocale(locale)
  }, [locale])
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
