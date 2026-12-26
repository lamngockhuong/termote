import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { ChatQueuedList, pendingQueued } from './chat-queued'

const user = (text: string): TranscriptEntry => ({
  id: text,
  role: 'user',
  parts: [{ kind: 'text', text }],
})
const agent = (text: string): TranscriptEntry => ({
  id: text,
  role: 'assistant',
  parts: [{ kind: 'text', text }],
})

describe('pendingQueued', () => {
  it('keeps what the transcript does not have', () => {
    expect(pendingQueued([], [user('a')])).toEqual([])
    expect(pendingQueued(['b'], [user('a'), agent('ok')])).toEqual(['b'])
  })

  it('leaves out the user messages at the end the screen still shows', () => {
    // A message sent with nothing under it yet sits above the queue
    expect(pendingQueued(['run it', 'next'], [user('run it')])).toEqual([
      'next',
    ])
    // Taken before the screen was read again
    expect(
      pendingQueued(
        ['a', 'b'],
        [user('go'), agent('ok'), user('a'), user('b')],
      ),
    ).toEqual([])
    // An older message said again, before the agent's last entry, is queued
    expect(
      pendingQueued(
        ['again'],
        [user('again'), agent('ok'), user('other'), agent('k')],
      ),
    ).toEqual(['again'])
    // A user row of tool results only is the agent's
    expect(
      pendingQueued(
        ['a'],
        [user('a'), { id: 't', role: 'user', parts: [{ kind: 'tool' }] }],
      ),
    ).toEqual(['a'])
  })

  it('matches a message Codex cut with "…" by its start', () => {
    expect(
      pendingQueued(['one two …'], [user('one two\nthree\nfour')]),
    ).toEqual([])
    expect(pendingQueued(['one two …'], [user('one three')])).toEqual([
      'one two …',
    ])
  })
})

describe('ChatQueuedList', () => {
  it('shows each message marked queued, its hidden characters visible', () => {
    render(<ChatQueuedList queued={['a‮b', 'a‮b']} agent="Codex" />)
    const items = screen.getAllByRole('listitem')
    expect(items).toHaveLength(2)
    expect(items[0]).toHaveTextContent('Queued')
    expect(items[0].querySelector('[title]')).toHaveAttribute(
      'title',
      'Codex reads it when it is ready',
    )
    expect(items[0].querySelector('p')?.textContent).not.toContain('‮')
  })

  it('keeps the line breaks of a sent message', () => {
    render(
      <ChatQueuedList
        queued={[
          {
            key: 1,
            text: '> quoted\n\ngo\r\non',
            after: '',
            state: 'queued',
            images: [],
          },
        ]}
        agent="Claude Code"
      />,
    )
    const text = screen.getByRole('listitem').querySelector('p')
    expect(text?.textContent).toBe('> quoted\n\ngo\non')
    expect(text).toHaveClass('whitespace-pre-wrap')
  })

  it("shows the screen's image tokens as chips, side by side, and a sent message's previews", () => {
    render(
      <ChatQueuedList
        queued={[
          '[Image #1] [Image #2] compare',
          {
            key: 1,
            text: 'see',
            after: '',
            state: 'queued',
            images: [{ n: 1, thumb: 'data:image/png;base64,AA==', at: 3 }],
          },
        ]}
        agent="Claude Code"
      />,
    )
    const [screenItem, sentItem] = screen.getAllByRole('listitem')
    const chips = screenItem.querySelector('div.flex-wrap')
    expect(chips).toHaveTextContent('[image #1][image #2]')
    expect(screenItem).toHaveTextContent('compare')
    expect(screenItem).not.toHaveTextContent('[Image #1]')
    expect(sentItem.querySelector('img')).toHaveAttribute(
      'src',
      'data:image/png;base64,AA==',
    )
    expect(sentItem.querySelector('p')).toHaveTextContent('see')
  })
})
