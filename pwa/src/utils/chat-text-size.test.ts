import { describe, expect, it } from 'vitest'
import { resolveChatTextSize } from './chat-text-size'

describe('resolveChatTextSize', () => {
  it('keeps a size offered, else 16', () => {
    expect(resolveChatTextSize(13)).toBe(13)
    expect(resolveChatTextSize(18)).toBe(18)
    expect(resolveChatTextSize(11)).toBe(16)
    expect(resolveChatTextSize('14')).toBe(16)
  })
})
