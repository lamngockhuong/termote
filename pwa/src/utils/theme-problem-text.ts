import type { Locale } from '../i18n'
import { formatNumber } from '../i18n/format'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { TEXT_CONTRAST } from '../themes/contrast-pairs'
import {
  DARK_TEXT_CONTRAST,
  THEME_FILE_MAX_BYTES,
  THEME_NAME_MAX,
  type ThemeProblem,
} from '../themes/parse-theme'
import { visibleUnsafe } from './unsafe-chars'

// Why a theme is refused, naming the field as the file writes it
export function themeProblemText(
  problem: ThemeProblem,
  t: Translate<MessageKey>,
  locale: Locale,
): string {
  // Rounded down, so that a ratio just short of the limit does not read as it
  const ratio = (n: number) => formatNumber(Math.floor(n * 100) / 100, locale)
  switch (problem.code) {
    case 'tooLarge':
      return t('settings.themes.error.tooLarge', {
        size: THEME_FILE_MAX_BYTES / 1024,
      })
    case 'name':
      return t('settings.themes.error.name', { max: THEME_NAME_MAX })
    case 'missing':
    case 'color':
    case 'unknown':
      return t(`settings.themes.error.${problem.code}`, {
        field: visibleUnsafe(problem.field),
      })
    case 'side':
      return t(
        problem.mode === 'dark'
          ? 'settings.themes.error.sideDark'
          : 'settings.themes.error.sideLight',
      )
    case 'text':
      return t('settings.themes.error.text', {
        ratio: ratio(problem.ratio),
        min: formatNumber(DARK_TEXT_CONTRAST, locale),
      })
    case 'ground':
      return t('settings.themes.error.ground', {
        ratio: ratio(problem.ratio),
        min: formatNumber(TEXT_CONTRAST, locale),
      })
    default:
      return t(`settings.themes.error.${problem.code}`)
  }
}
