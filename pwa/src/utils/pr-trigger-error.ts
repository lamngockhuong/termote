import { PRReviewersUnsupported, RequestError } from '../hooks/use-mux-api'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { serverErrorText } from './server-error'
import { UnansweredSave } from './settled-save'
import { visibleUnsafe } from './unsafe-chars'

// What a refusal about a pull request trigger tells the user.
// pr_trigger_invalid comes with the server's own sentence on what is wrong,
// safe to show.
export function prTriggerErrorText(
  err: unknown,
  t: Translate<MessageKey>,
): string {
  if (err instanceof UnansweredSave)
    return t(err.listRead ? 'jobs.save.missing' : 'jobs.save.unknown')
  if (!(err instanceof RequestError)) return t('jobs.prTriggers.failed')
  if (err.code === 'pr_trigger_invalid' && err.message)
    return t('jobs.prTriggers.form.invalid', {
      reason: visibleUnsafe(err.message),
    })
  if (err instanceof PRReviewersUnsupported)
    return t('jobs.prTriggers.form.reviewersTooOld')
  // A Termote that would not hold the save to the accounts shown
  if (err.status === 405) return t('jobs.prTriggers.form.tooOld')
  return serverErrorText(err, t)
}
