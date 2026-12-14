import { describe, expect, it } from 'vitest'
import { inTranscript, turnTexts, unwrapRows } from './chat-writing'

describe('unwrapRows', () => {
  it('joins the rows of a paragraph, keeps lists and blank rows', () => {
    expect(
      unwrapRows(
        'I will read the failing test\nfirst, then the helper.\n\nTwo things:\n- the mock\n- the clock\n1. one',
      ),
    ).toBe(
      'I will read the failing test first, then the helper.\n\nTwo things:\n- the mock\n- the clock\n1. one',
    )
  })
})

describe('inTranscript', () => {
  it('finds the block in a text with its Markdown', () => {
    expect(
      inTranscript('Two things stand out: the mock', [
        'Older',
        '**Two things** stand out: the `mock`, and more',
      ]),
    ).toBe(true)
  })

  it('does not find a block still being written', () => {
    expect(inTranscript('Something new', ['Older reply'])).toBe(false)
  })

  it('takes a block with no letters as already there', () => {
    expect(inTranscript('…', [])).toBe(true)
  })

  it('needs the whole block, not only its start', () => {
    const start = 'I will inspect the failing tests and the helpers first.'
    expect(inTranscript(`${start} Then docs.`, [`${start} Then API.`])).toBe(
      false,
    )
    expect(inTranscript(`${start} Then docs.`, [`${start} Then docs.`])).toBe(
      true,
    )
  })

  it('reads a link as the screen shows it, its label', () => {
    expect(
      inTranscript('See the docs for more.', [
        'See [the docs](https://example.com/a) for more.',
      ]),
    ).toBe(true)
  })

  it('reads a clipped start without its ellipsis', () => {
    expect(inTranscript('…end of it', ['the end of it'])).toBe(true)
  })
})

describe('turnTexts', () => {
  it('takes the agent’s texts since the reader’s last message', () => {
    expect(
      turnTexts([
        { id: 'a0', role: 'assistant', parts: [{ kind: 'text', text: 'old' }] },
        { id: 'u', role: 'user', parts: [{ kind: 'text', text: 'go' }] },
        {
          id: 'a1',
          role: 'assistant',
          parts: [
            { kind: 'text', text: 'one' },
            { kind: 'tool', toolId: 't', tool: 'Bash' },
            { kind: 'text', text: 'two' },
          ],
        },
        {
          id: 'r',
          role: 'user',
          parts: [{ kind: 'tool', toolId: 't', tool: 'Bash' }],
        },
        { id: 'n', role: 'note', parts: [{ kind: 'text', text: 'note' }] },
        {
          id: 'a2',
          role: 'assistant',
          parts: [{ kind: 'text', text: 'three' }],
        },
      ]),
    ).toEqual(['one\ntwo', 'three'])
    expect(turnTexts([])).toEqual([])
  })
})
