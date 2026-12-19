import type { Locale } from '../i18n'
import { formatDateTime } from '../i18n/format'

// A schedule's time (RFC 3339) as the locale writes it, in the schedule's
// own time zone: the zone its cron expression is read in. A zone this
// browser does not know shows it in the device's own; '' for no time.
export function scheduleTime(
  iso: string | undefined,
  timezone: string,
  locale: Locale,
): string {
  const at = Date.parse(iso ?? '')
  if (!Number.isFinite(at)) return ''
  try {
    return new Intl.DateTimeFormat(locale, {
      dateStyle: 'medium',
      timeStyle: 'short',
      timeZone: timezone,
    }).format(at)
  } catch {
    return formatDateTime(at, locale)
  }
}
