import { describe, expect, it } from 'vitest'
import { PRReviewersUnsupported, RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { prTriggerErrorText } from './pr-trigger-error'
import { UnansweredSave } from './settled-save'

const t = tFor('en')

describe('prTriggerErrorText', () => {
  it.each([
    [
      new RequestError(400, 'pr_trigger_invalid', ''),
      t('errors.pr_trigger_invalid'),
    ],
    [
      new RequestError(400, 'pr_trigger_invalid', 'no base'),
      t('jobs.prTriggers.form.invalid', { reason: 'no base' }),
    ],
    [new RequestError(429, 'ci_busy', 'x'), t('errors.ci_busy')],
    [new RequestError(405, '', 'x'), t('jobs.prTriggers.form.tooOld')],
    [new PRReviewersUnsupported(), t('jobs.prTriggers.form.reviewersTooOld')],
    [new UnansweredSave(true), t('jobs.save.missing')],
    [new UnansweredSave(false), t('jobs.save.unknown')],
    ['x', t('jobs.prTriggers.failed')],
  ])('%s', (err, text) => {
    expect(prTriggerErrorText(err, t)).toBe(text)
  })
})
