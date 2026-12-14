import { describe, expect, it } from 'vitest'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { withoutRepeatedCorrections } from './chat-corrections'

const fix = '**Corrected message:** "Is that OK now?"'
const user = (id: string, text: string): TranscriptEntry => ({
  id,
  role: 'user',
  parts: [{ kind: 'text', text }],
})
const agent = (id: string, text: string): TranscriptEntry => ({
  id,
  role: 'assistant',
  parts: [{ kind: 'text', text }],
})
const result: TranscriptEntry = {
  id: 'r',
  role: 'user',
  parts: [{ kind: 'tool', toolId: 't', result: 'ok' }],
}

describe('withoutRepeatedCorrections', () => {
  it('keeps the first correction of a turn and drops it said again', () => {
    const entries = [
      user('u', 'is that ok now ?'),
      agent('a1', fix),
      result,
      agent('a2', `${fix}\n\nYes, with one thing to expect.`),
    ]
    const out = withoutRepeatedCorrections(entries)
    expect(out.has(1)).toBe(false)
    expect(out.get(3)?.parts[0].text).toBe('Yes, with one thing to expect.')
  })

  it('reads only the entries from the first shown', () => {
    const entries = [
      user('u', 'is that ok now ?'),
      agent('a1', fix),
      result,
      agent('a2', `${fix}\n\nYes.`),
    ]
    // The first copy is in hidden history: the one in view stays whole
    expect(withoutRepeatedCorrections(entries, 2).size).toBe(0)
    expect(withoutRepeatedCorrections(entries, 1).has(3)).toBe(true)
  })

  it('leaves out a reply that was only the correction again', () => {
    const out = withoutRepeatedCorrections([
      user('u', 'x'),
      agent('a1', `${fix}\n\nLooking.`),
      agent('a2', fix),
    ])
    expect(out.get(2)).toBeNull()
  })

  it('shows it again in the next turn, and another correction', () => {
    const out = withoutRepeatedCorrections([
      user('u', 'x'),
      agent('a1', fix),
      user('u2', 'again?'),
      agent('a2', fix),
      agent('a3', '**Corrected message:** "Something else?"\n\nNo.'),
    ])
    expect(out.size).toBe(0)
  })

  it('passes over notes, calls without text, texts without a correction', () => {
    const note: TranscriptEntry = {
      id: 'n',
      role: 'note',
      parts: [{ kind: 'text', text: fix }],
    }
    const call: TranscriptEntry = {
      id: 'c',
      role: 'assistant',
      parts: [{ kind: 'tool', toolId: 't', tool: 'Bash' }],
    }
    const empty: TranscriptEntry = {
      id: 'e',
      role: 'assistant',
      parts: [{ kind: 'text' }],
    }
    const out = withoutRepeatedCorrections([
      user('u', 'x'),
      note,
      call,
      empty,
      agent('a1', 'No correction here.'),
      agent('a2', fix),
    ])
    expect(out.size).toBe(0)
  })

  it('keeps the other parts of a reply whose correction goes', () => {
    const call = { kind: 'tool' as const, toolId: 't', tool: 'Bash' }
    const out = withoutRepeatedCorrections([
      user('u', 'x'),
      agent('a1', fix),
      {
        id: 'a2',
        role: 'assistant',
        parts: [{ kind: 'text', text: fix }, call],
      },
    ])
    expect(out.get(2)?.parts).toEqual([call])
  })
})
