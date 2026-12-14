import { render as renderPlain } from '@testing-library/react'
import type { ReactElement } from 'react'
import { afterEach, describe, expect, it } from 'vitest'
import { ThemeProvider } from '../contexts/theme-context'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import type { RunState } from './chat-tool-run'
import { ChatTranscriptList } from './chat-transcript-list'

const render = (ui: ReactElement) => renderPlain(ui, { wrapper: ThemeProvider })

const runs: RunState = {
  modes: {},
  held: new Set(),
  tails: new Map(),
  follow: true,
  setMode: () => {},
  keep: () => {},
}

const correction = 'Corrected message: "Is it done?"'
const entries: TranscriptEntry[] = [
  { id: 'u', role: 'user', parts: [{ kind: 'text', text: 'is it done' }] },
  {
    id: 'a1',
    role: 'assistant',
    parts: [{ kind: 'text', text: `${correction}\n\nLet me look.` }],
  },
  {
    id: 'a2',
    role: 'assistant',
    parts: [{ kind: 'text', text: `${correction}\n\nYes.` }],
  },
]

function list() {
  return render(
    <ChatTranscriptList
      entries={entries}
      hidden={0}
      runs={runs}
      working={false}
      settled
    />,
  )
}

function setLayout(chatLayout: string) {
  localStorage.setItem('termote-settings', JSON.stringify({ chatLayout }))
}

describe('ChatTranscriptList and the Chat layout setting', () => {
  afterEach(() => localStorage.removeItem('termote-settings'))

  it('draws the entries as they are by default (classic)', () => {
    const { container } = list()
    expect(container.querySelector('[data-step]')).toBeNull()
    expect(container.querySelector('[data-chat-part]')).toBeNull()
    // The correction said again in the turn is still shown twice
    expect(container.textContent?.split('Corrected message').length).toBe(3)
  })

  it('leaves cards without step titles or trimmed corrections', () => {
    setLayout('cards')
    const { container } = list()
    expect(container.querySelector('[data-step]')).toBeNull()
    expect(container.textContent?.split('Corrected message').length).toBe(3)
  })

  it('titles each step and shows a correction once per turn (bubbles)', () => {
    setLayout('bubbles')
    const { container } = list()
    const steps = [...container.querySelectorAll('[data-step]')].map((e) =>
      e.getAttribute('data-step'),
    )
    expect(steps).toEqual(['Step 1', 'Step 2'])
    expect(container.textContent?.split('Corrected message').length).toBe(2)
    expect(
      container.querySelector('[data-chat-part="corrected"]'),
    ).not.toBeNull()
    expect(container.textContent).toContain('Yes.')
  })

  it('leaves out a reply that only said the correction again, notes untitled', () => {
    setLayout('bubbles')
    const { container } = render(
      <ChatTranscriptList
        entries={[
          ...entries,
          {
            id: 'n',
            role: 'note',
            parts: [{ kind: 'text', text: 'Compacted' }],
          },
          {
            id: 'a3',
            role: 'assistant',
            parts: [{ kind: 'text', text: correction }],
          },
        ]}
        hidden={0}
        runs={runs}
        working={false}
        settled
      />,
    )
    expect(container.textContent?.split('Corrected message').length).toBe(2)
    expect(
      [...container.querySelectorAll('[data-step]')].map((e) =>
        e.getAttribute('data-step'),
      ),
    ).toEqual(['Step 1', 'Step 2'])
  })

  it('ends the agent run at a reply whose next was left out (bubbles)', () => {
    setLayout('bubbles')
    const { container } = render(
      <ChatTranscriptList
        entries={[
          ...entries,
          {
            id: 'a3',
            role: 'assistant',
            parts: [{ kind: 'text', text: correction }],
          },
        ]}
        hidden={0}
        runs={runs}
        working={false}
        settled
      />,
    )
    const replies = container.querySelectorAll('[data-role="assistant"]')
    expect(replies).toHaveLength(2)
    // The last reply shown keeps the footer under its text (copy, time)
    expect(replies[1].textContent).toContain('Yes.')
    expect(
      replies[1].querySelector(':scope > [data-chat-actions="under"]'),
    ).not.toBeNull()
    expect(
      replies[0].querySelector(':scope > [data-chat-actions="under"]'),
    ).toBeNull()
  })

  it('keeps the copy in view when the first is in hidden history (bubbles)', () => {
    setLayout('bubbles')
    const { container } = render(
      <ChatTranscriptList
        entries={entries}
        hidden={2}
        runs={runs}
        working={false}
        settled
      />,
    )
    expect(container.textContent).toContain('Corrected message')
    expect(container.textContent).toContain('Yes.')
  })

  it('numbers the steps drawn when a reply between two is left out (bubbles)', () => {
    setLayout('bubbles')
    const call = (id: string, tool: string): TranscriptEntry => ({
      id,
      role: 'assistant',
      parts: [{ kind: 'tool', toolId: id, tool, result: 'ok' }],
    })
    const { container } = render(
      <ChatTranscriptList
        entries={[
          entries[0],
          entries[1],
          call('t1', 'Read'),
          {
            id: 'a2',
            role: 'assistant',
            parts: [{ kind: 'text', text: correction }],
          },
          call('t2', 'Read'),
          entries[2],
        ]}
        hidden={0}
        runs={runs}
        working={false}
        settled
      />,
    )
    expect(
      [...container.querySelectorAll('[data-step]')].map((e) =>
        e.getAttribute('data-step'),
      ),
    ).toEqual(['Step 1', 'Step 2 · 2 reads'])
  })
})
