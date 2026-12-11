import { describe, expect, it } from 'vitest'
import { inTranscript, unwrapRows } from './chat-writing'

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

  it('reads a clipped start without its ellipsis', () => {
    expect(inTranscript('…end of it', ['the end of it'])).toBe(true)
  })
})
