import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import css from './chat-cards.css?raw'
import { ChatMessage } from './components/chat-message'
import type { RunState } from './components/chat-tool-run'
import { ChatTranscriptList } from './components/chat-transcript-list'
import { ThemeProvider } from './contexts/theme-context'
import type { TranscriptEntry } from './hooks/use-mux-api'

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
    const moved = fineSelectors().filter((s) =>
      s.endsWith('> [data-chat-actions="under"]'),
    )
    expect(moved.length).toBeGreaterThan(0)
    for (const s of moved) {
      // Bubbles titles each step; cards the first after the reader's message
      expect(
        s.includes('[data-step]') ||
          s.includes('[data-role="user"][data-chat-own] + ') ||
          s.includes(':first-child'),
      ).toBe(true)
    }
    // No rule for every card: one without a title keeps the row under its text
    expect(moved.some((s) => s.startsWith('[data-chat-layout]:not('))).toBe(
      false,
    )
  })

  it('selects by data attributes, never by a Tailwind class', () => {
    const rules = css.replace(/\/\*[\s\S]*?\*\//g, '')
    expect(rules).not.toMatch(/(^|[\s>+~,(])\.[a-z-][\w-]*/m)
  })

  it("colors the links of the reader's own message for its tint", () => {
    const selector = css.match(
      /^(.+) \{\s*color: var\(--tm-tint-link, var\(--tm-accent\)\);\s*\}/m,
    )?.[1]
    const { container } = render(
      <ThemeProvider>
        <div data-chat-layout="cards">
          <div>
            <ChatMessage
              entry={{
                id: 'u',
                role: 'user',
                parts: [{ kind: 'text', text: 'see https://example.com/a' }],
              }}
            />
          </div>
        </div>
      </ThemeProvider>,
    )
    const links = container.querySelectorAll(selector as string)
    expect([...links].map((a) => a.textContent)).toEqual([
      'https://example.com/a',
    ])
    // Without a theme it keeps the color its class gives
    expect(links[0]).toHaveClass('text-accent')
  })

  it('finds each attribute it selects on what the Chat view draws', () => {
    const runs: RunState = {
      modes: {},
      held: new Set(),
      tails: new Map(),
      follow: true,
      setMode: () => {},
      keep: () => {},
    }
    const entries: TranscriptEntry[] = [
      { id: 'u', role: 'user', parts: [{ kind: 'text', text: 'go' }] },
      { id: 'a1', role: 'assistant', parts: [{ kind: 'text', text: 'One.' }] },
      { id: 'a2', role: 'assistant', parts: [{ kind: 'text', text: 'Two.' }] },
      {
        id: 't',
        role: 'assistant',
        parts: [{ kind: 'tool', toolId: 't', tool: 'Read', result: 'ok' }],
      },
      { id: 'a3', role: 'assistant', parts: [{ kind: 'text', text: 'Done.' }] },
    ]
    const { container } = render(
      <ThemeProvider>
        <ChatTranscriptList
          entries={entries}
          hidden={0}
          runs={runs}
          working={false}
          settled
        />
      </ThemeProvider>,
    )
    // The layout's own (on the view) and the parts' (Bubbles only, tested
    // with chat-message.tsx) aside
    const own = new Set([
      'data-chat-layout',
      'data-chat-parts',
      'data-chat-part',
    ])
    const selected = [
      ...new Set(
        [...css.matchAll(/\[(data-chat-[a-z-]+)(?:="([^"]*)")?\]/g)]
          .filter((m) => !own.has(m[1]))
          .map((m) => m[0]),
      ),
    ]
    expect(selected.length).toBeGreaterThan(5)
    for (const s of selected) {
      expect(container.querySelector(s), s).not.toBeNull()
    }
  })
})
