import { describe, expect, it } from 'vitest'
import { replacementInput } from './ime-replacement'

describe('replacementInput', () => {
  it('sends only the characters added after the old text', () => {
    expect(replacementInput('v', 'vi')).toBe('i')
  })

  it('erases the changed tail and types the new one', () => {
    expect(replacementInput('vie', 'viê')).toBe('\x7fê')
    expect(replacementInput('viêt', 'việt')).toBe('\x7f\x7fệt')
  })

  it('undoes a mark the same way (Telex "eee")', () => {
    expect(replacementInput('viê', 'viee')).toBe('\x7fee')
  })

  it('counts characters outside the BMP as one', () => {
    expect(replacementInput('a😀', 'ab')).toBe('\x7fb')
  })

  it('sends nothing when the text is unchanged', () => {
    expect(replacementInput('việt', 'việt')).toBe('')
  })
})
