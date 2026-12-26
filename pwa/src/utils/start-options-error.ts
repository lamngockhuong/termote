import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { StartOptionsError } from './desktop-start-options'

// What a change of the start options that did not go through tells the user:
// the CLI's own line when it refused
export function startOptionsErrorText(
  e: StartOptionsError,
  t: Translate<MessageKey>,
): string {
  switch (e.kind) {
    case 'busy':
      return t('settings.server.busy')
    case 'old':
      return t('settings.options.old')
    case 'refused':
    case 'bad':
      return e.message
    case 'failed':
      return e.message
        ? t('settings.server.failed', { message: e.message })
        : t('settings.server.failedPlain')
  }
}
