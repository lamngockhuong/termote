import { describe, expect, it } from 'vitest'
import { leadingCorrection, splitReply } from './chat-sections'

const reply = `Corrected message: "Do we need the BrSE to confirm?"

The BrSE doesn't need to confirm. #2214 already is that task.

Why the BrSE doesn't need to confirm:

- Both answers are backend rules.
- #2214 already names who decides.

What's still needed:

| Work | Ticket |
| --- | --- |
| Code OQ-11 | #2214 |

The only new ticket is the OQ-13 one. Should I comment on #2214?`

describe('splitReply', () => {
  it('cuts at the correction, each lead-in and the closing question', () => {
    expect(splitReply(reply)).toEqual([
      'Corrected message: "Do we need the BrSE to confirm?"',
      "The BrSE doesn't need to confirm. #2214 already is that task.",
      "Why the BrSE doesn't need to confirm:\n\n- Both answers are backend rules.\n- #2214 already names who decides.",
      "What's still needed:\n\n| Work | Ticket |\n| --- | --- |\n| Code OQ-11 | #2214 |",
      'The only new ticket is the OQ-13 one. Should I comment on #2214?',
    ])
  })

  it('keeps paragraphs of one subject together', () => {
    expect(splitReply('One.\n\nTwo.\n\nThree.')).toEqual([
      'One.\n\nTwo.\n\nThree.',
    ])
    expect(splitReply('Alone')).toEqual(['Alone'])
  })

  it('cuts at a heading, never inside a code block', () => {
    expect(
      splitReply('Intro.\n\n```sh\na\n\nWhat:\n```\n\n## Next\n\nMore.'),
    ).toEqual(['Intro.\n\n```sh\na\n\nWhat:\n```', '## Next\n\nMore.'])
  })

  it('takes a bold lead-in', () => {
    expect(splitReply('Done.\n\n**Left to do:**\n\n- docs')).toEqual([
      'Done.',
      '**Left to do:**\n\n- docs',
    ])
  })
})

describe('splitReply with fences and links', () => {
  it('closes a fence only on one as long as its opener, of its character', () => {
    const md = 'Intro.\n\n````md\n```sh\nls\n```\n\n## Example\n````\n\nDone.'
    expect(splitReply(md)).toEqual([md])
    const tilde = 'Intro.\n\n~~~\n```\n\n## Example\n~~~ x\n\n## Real\n~~~~'
    expect(splitReply(tilde)).toEqual([tilde])
  })

  it('gives every part the reply’s reference definitions', () => {
    expect(
      splitReply('See [docs][d].\n\n## Details\n\n[d]: https://example.com'),
    ).toEqual([
      'See [docs][d].\n\n[d]: https://example.com',
      '## Details\n\n[d]: https://example.com',
    ])
    expect(splitReply('```\n[x]: not a link\n```\n\n## Next\n\nMore.')).toEqual(
      ['```\n[x]: not a link\n```', '## Next\n\nMore.'],
    )
  })
})

describe('splitReply with stray blank rows', () => {
  it('ignores blank rows at the start, between blocks and at the end', () => {
    expect(splitReply('\n\nOne.\n\n\n\n## Two\n\n')).toEqual(['One.', '## Two'])
  })
})

describe('leadingCorrection', () => {
  it('reads the correction and the text after it', () => {
    expect(
      leadingCorrection('Corrected message: "Is it OK?"\n\nYes.\n\nDone.'),
    ).toEqual({
      key: 'corrected message: "is it ok?"',
      rest: 'Yes.\n\nDone.',
    })
  })

  it('keeps the punctuation, not the emphasis or the spacing', () => {
    const key = (t: string) => leadingCorrection(`${t}\n\nOK.`)?.key
    expect(key('Corrected message: Use 1.5 seconds?')).not.toBe(
      key('Corrected message: Use 15 seconds?'),
    )
    expect(key('**Corrected message:**  Use `1.5`  seconds?')).toBe(
      key('Corrected message: Use 1.5 seconds?'),
    )
  })

  it('is null for a reply without one, or an empty text', () => {
    expect(leadingCorrection('Yes.\n\nCorrected message: x')).toBeNull()
    expect(leadingCorrection('')).toBeNull()
    expect(leadingCorrection('\n\n')).toBeNull()
  })
})
