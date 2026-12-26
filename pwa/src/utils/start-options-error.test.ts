import { describe, expect, it } from 'vitest'
import { tFor } from '../i18n/i18n-context'
import { startOptionsErrorText } from './start-options-error'

describe('startOptionsErrorText', () => {
  const t = tFor('en')
  it("says why, in the CLI's words when it refused", () => {
    expect(startOptionsErrorText({ kind: 'busy' }, t)).toContain('in progress')
    expect(startOptionsErrorText({ kind: 'old' }, t)).toContain('too old')
    expect(
      startOptionsErrorText({ kind: 'refused', message: 'port in use' }, t),
    ).toBe('port in use')
    expect(startOptionsErrorText({ kind: 'bad', message: 'no' }, t)).toBe('no')
    expect(
      startOptionsErrorText({ kind: 'failed', message: 'gone' }, t),
    ).toContain('gone')
    expect(startOptionsErrorText({ kind: 'failed' }, t)).toBe(
      'It did not work.',
    )
  })
})
