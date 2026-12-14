import { describe, expect, it } from 'vitest'
import {
  inTranscript,
  newTexts,
  opensAlike,
  turnTexts,
  unwrapRows,
  writingKey,
} from './chat-writing'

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

  it('joins a row indented to the text of the item over it', () => {
    expect(
      unwrapRows(
        '- a long item that\n  wraps twice over\n  the pane\n- next\n10. ten that\n    wraps\n  - nested that\n    wraps\n      code row',
      ),
    ).toBe(
      '- a long item that wraps twice over the pane\n- next\n10. ten that wraps\n  - nested that wraps\n      code row',
    )
  })

  it('keeps an indented row under a paragraph apart', () => {
    expect(unwrapRows('A paragraph\n  indented')).toBe(
      'A paragraph\n  indented',
    )
  })
})

describe('writingKey', () => {
  it('reads the letters, a clipped start without its ellipsis', () => {
    expect(writingKey('…the **end** of it.')).toBe('theendofit')
  })
})

describe('newTexts', () => {
  it('takes the texts added, and what a grown one adds', () => {
    expect(newTexts(['a', 'b'], ['a', 'b\nc', 'd'])).toEqual(['\nc', 'd'])
    expect(newTexts(['a'], ['a'])).toEqual([])
    expect(newTexts(['old turn'], ['new'])).toEqual(['new'])
  })
})

describe('opensAlike', () => {
  const opening = 'I will inspect the failing tests and the helpers first.'

  it('takes a text that opens as the block does', () => {
    expect(
      opensAlike(`${opening}\nThen docs`, `**${opening}** Then the docs.`),
    ).toBe(true)
    expect(opensAlike('See the docs', 'See [the docs](https://x.y) now')).toBe(
      true,
    )
  })

  it('does not take a text that opens otherwise', () => {
    expect(opensAlike(opening, `Before that: ${opening}`)).toBe(false)
  })

  it('looks for a clipped block anywhere in the text', () => {
    expect(opensAlike('…the helpers first.', opening)).toBe(true)
    expect(opensAlike('…something else', opening)).toBe(false)
  })

  it('takes nothing for a block with no letters', () => {
    expect(opensAlike('…', 'anything')).toBe(false)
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
