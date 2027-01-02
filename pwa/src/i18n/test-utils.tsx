import { render } from '@testing-library/react'
import type { ReactElement } from 'react'
import type { Locale } from '.'
import { I18nContext } from './i18n-context'

// Renders ui with the app in locale
export function renderWithLocale(ui: ReactElement, locale: Locale) {
  return render(
    <I18nContext.Provider value={locale}>{ui}</I18nContext.Provider>,
  )
}
