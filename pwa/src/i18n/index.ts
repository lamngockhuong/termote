import { LANGUAGES, LOCALES, type Locale, offeredLocales } from './languages'

export { LANGUAGES, LOCALES, type Locale }

// What this build offers. VITE_I18N_PREVIEW=<locale> is for development and
// local E2E runs; CI refuses a release build made with it (the mark
// vite.config.ts leaves in the page).
export const OFFERED_LOCALES = offeredLocales(
  import.meta.env.VITE_I18N_PREVIEW,
  LOCALES,
)

// What Settings keeps: a language, or auto to follow the browser's
export type LanguageSetting = 'auto' | Locale

// A saved language, kept only when it is one this version offers
export function resolveLanguage(value: unknown): LanguageSetting {
  return OFFERED_LOCALES.includes(value as Locale) ? (value as Locale) : 'auto'
}

// The language and script of a tag, the script filled in when the tag leaves
// it out (zh-TW is zh-Hant); undefined for a tag that is not one
function written(tag: string): string | undefined {
  try {
    const { language, script } = new Intl.Locale(tag).maximize()
    return `${language}-${script}`
  } catch {
    return undefined
  }
}

// The browser's first language, when one of the offered ones is the same
// language in the same script; English otherwise
export function detectLocale<L extends string = Locale>(
  languages: readonly string[],
  offered: readonly L[] = OFFERED_LOCALES as readonly string[] as readonly L[],
): L | 'en' {
  const first = written(languages[0] ?? '')
  return (first && offered.find((l) => written(l) === first)) || 'en'
}

// The language a setting stands for
export function resolveLocale(
  setting: LanguageSetting,
  navigatorLanguages: readonly string[],
): Locale {
  return setting === 'auto' ? detectLocale(navigatorLanguages) : setting
}

// The browser's languages; none where the browser does not say
export function browserLanguages(): readonly string[] {
  return navigator.languages?.length
    ? navigator.languages
    : [navigator.language].filter(Boolean)
}
