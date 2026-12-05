import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { ToolError } from '../utils/desktop-tools'

// The app's refusals Settings > Machines, Logs and Skills word themselves;
// old is worded by each section (what is too old differs)
const PROBLEM: Record<string, MessageKey> = {
  busy: 'settings.server.busy',
  signed_out: 'settings.phone.error.signed_out',
  bad_alias: 'settings.machines.error.bad_alias',
  bad_label: 'settings.machines.error.bad_label',
  no_pending: 'settings.machines.error.no_pending',
  no_login: 'settings.machines.error.no_login',
  no_host_key: 'settings.machines.error.no_host_key',
  not_found: 'settings.machines.error.not_found',
  server_unsupported: 'settings.tools.error.unreachable',
}

// What a refusal of the app means, in the page's words: the CLI's own line
// (cli_refused) as it said it
export function toolProblem(
  e: ToolError,
  t: Translate<MessageKey>,
  old: MessageKey,
): string {
  if (e.kind === 'failed') {
    return e.message
      ? t('settings.server.failed', { message: e.message })
      : t('settings.server.failedPlain')
  }
  if (e.code === 'old') return t(old)
  const key = Object.hasOwn(PROBLEM, e.code) ? PROBLEM[e.code] : undefined
  if (key) return t(key)
  return e.message
    ? t('settings.server.failed', { message: e.message })
    : t('settings.server.failedPlain')
}
