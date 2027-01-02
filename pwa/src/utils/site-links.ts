import { LANGUAGES, type Locale } from '../i18n'

// Links to the website, in the app's language where it has the page

const SITE = 'https://termote.ohnice.app'

// A page of the docs, in English where they are not translated
export function docsPageUrl(path: string, locale: Locale): string {
  return `${SITE}${LANGUAGES[locale].docsPrefix}${path}`
}

// A page of the website's own, beside the docs
export function sitePageUrl(path: string, locale: Locale): string {
  return `${SITE}${LANGUAGES[locale].sitePrefix}${path}`
}
