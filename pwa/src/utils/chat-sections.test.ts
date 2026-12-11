import { describe, expect, it } from 'vitest'
import { splitReply } from './chat-sections'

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
