import { useState } from 'react'
import {
  applyReviewed,
  diffSettings,
  type SettingChange,
} from '../utils/settings-registry'

export interface SettingsReview {
  // Names what is reviewed: a proposal's id
  id: string
  values: Record<string, unknown>
  rows: SettingChange[]
  // Why the last Apply changed nothing: the color themes here changed since
  // the rows were made (they are new now), or the storage refused
  notice?: 'changed' | 'failed'
}

// The settings under review in the before/after table, an import's or a
// proposal's: the rows are those of the moment it opened, and Apply checks
// them again
export function useSettingsReview() {
  const [review, setReview] = useState<SettingsReview | null>(null)
  return {
    review,
    open: (values: Record<string, unknown>, id = '') =>
      setReview({ id, values, rows: diffSettings(values) }),
    close: () => setReview(null),
    // How many settings changed; undefined when none did, and the table stays
    apply: (): number | undefined => {
      // Apply shows only while reviewing
      /* v8 ignore next */
      if (!review) return
      const result = applyReviewed(review.values, review.rows)
      if ('applied' in result) {
        setReview(null)
        return result.applied
      }
      setReview(
        'changed' in result
          ? { ...review, rows: result.changed, notice: 'changed' }
          : { ...review, notice: 'failed' },
      )
    },
  }
}
