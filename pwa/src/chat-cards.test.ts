import { describe, expect, it } from 'vitest'
import css from './chat-cards.css?raw'

// The selectors of the rule inside `@media (pointer: fine)`
function fineSelectors(): string[] {
  const media = css.slice(css.indexOf('@media (pointer: fine)'))
  const head = media.slice(
    media.indexOf('{') + 1,
    media.indexOf('{', media.indexOf('{') + 1),
  )
  return head.split(/,\s*\n/).map((s) => s.trim())
}

describe('chat-cards.css', () => {
  it('moves a last reply’s copy row to the top only on a card with a title', () => {
    const moved = fineSelectors().filter((s) => s.endsWith('> .-mt-2'))
    expect(moved.length).toBeGreaterThan(0)
    for (const s of moved) {
      // Bubbles titles each step; cards the first after the reader's message
      expect(
        s.includes('[data-step]') ||
          s.includes('[data-role="user"].justify-end + ') ||
          s.includes(':first-child'),
      ).toBe(true)
    }
    // No rule for every card: one without a title keeps the row under its text
    expect(moved.some((s) => s.startsWith('[data-chat-layout]:not('))).toBe(
      false,
    )
  })
})
