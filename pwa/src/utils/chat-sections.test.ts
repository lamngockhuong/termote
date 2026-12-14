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

  it('keeps an indented code block whole, its blank rows too', () => {
    const md = 'Example:\n\n    alpha\n\n    ## literal heading\n\n    beta'
    expect(splitReply(md)).toEqual([md])
    expect(splitReply(`${md}\n\n## Next\n\nMore.`)).toEqual([
      md,
      '## Next\n\nMore.',
    ])
    // A tab goes to the next multiple of 4: "  \t" and " \t" indent as far
    const tabs = 'Example:\n\n    alpha\n\n  \t## literal heading\n\n \tbeta'
    expect(splitReply(tabs)).toEqual([tabs])
    // Three spaces are not code
    expect(splitReply('See.\n\n   ## Next')).toEqual(['See.', '   ## Next'])
    // From the first row, to the end with blank rows after it
    expect(splitReply('    ## a\n\n    b\n\n## c')).toEqual([
      '    ## a\n\n    b',
      '## c',
    ])
    expect(splitReply('    ## a\n\n    b\n\n')).toEqual([
      '    ## a\n\n    b\n\n',
    ])
    // A long blank run is read once, not once per row
    const gap = '\n'.repeat(50_001)
    const started = performance.now()
    expect(splitReply(`Example:\n\n    a${gap}    b\n\n## c`)).toEqual([
      `Example:\n\n    a${gap}    b`,
      '## c',
    ])
    expect(performance.now() - started).toBeLessThan(1000)
    // and the row after it read once, however far it is indented
    const deep = `Example:\n\n    a${'\n'.repeat(30_001)}${' '.repeat(30_000)}b`
    const t0 = performance.now()
    expect(splitReply(deep)).toEqual([deep])
    expect(performance.now() - t0).toBeLessThan(1000)
    // Indented rows right under a paragraph are not code
    expect(splitReply('Intro\n    ## x\n\n## Next')).toEqual([
      'Intro\n    ## x',
      '## Next',
    ])
  })

  it('gives every part a definition whose destination is on the next row', () => {
    expect(
      splitReply(
        'See [docs][d].\n\n## Details\n\n[d]:\n  https://example.com "Docs"',
      ),
    ).toEqual([
      'See [docs][d].\n\n[d]:\n  https://example.com "Docs"',
      '## Details\n\n[d]:\n  https://example.com "Docs"',
    ])
    // A title over two rows goes whole, whichever mark opens it
    expect(
      splitReply(
        'See [docs][d].\n\n## Details\n\n[d]: https://example.com "Long\n title"',
      ),
    ).toEqual([
      'See [docs][d].\n\n[d]: https://example.com "Long\n title"',
      '## Details\n\n[d]: https://example.com "Long\n title"',
    ])
    expect(
      splitReply(
        "A [e].\n\n## B\n\n[e]: <a b> (one\ntwo)\n[f]: /f '\nT'\n[g]: /g x",
      ),
    ).toEqual([
      "A [e].\n\n[e]: <a b> (one\ntwo)\n[f]: /f '\nT'\n[g]: /g x",
      "## B\n\n[e]: <a b> (one\ntwo)\n[f]: /f '\nT'\n[g]: /g x",
    ])
    // A block of its own ends a title left open: a definition after it is one
    expect(
      splitReply('A [x].\n\n## B\n\n[d]: /safe "Long\n## Stop\n[x]: /x'),
    ).toEqual([
      'A [x].\n\n[x]: /x',
      '## B\n\n[d]: /safe "Long\n## Stop\n[x]: /x',
    ])
    // A list item, quote or paragraph goes on over the next row (a lazy
    // continuation): a definition there is its text. After a thematic
    // break, a heading or another definition a new one starts.
    const lazy =
      'A [y] [z] [p] [t] [u].\n\n## B\n\n[d]: /s "L\n- item\n[y]: /y\n\n> q\n[z]: /z\n\nText\n[p]: /p\n\n***\n[t]: /t\n[u]: /u'
    expect(splitReply(lazy)).toEqual([
      'A [y] [z] [p] [t] [u].\n\n[t]: /t\n[u]: /u',
      lazy.slice(lazy.indexOf('## B')),
    ])
    // A definition quoted in a row of prose is not the part's own
    expect(
      splitReply('Example: [d]: /docs\n\n## B\n\nSee [d].\n\n[d]: /docs'),
    ).toEqual([
      'Example: [d]: /docs\n\n[d]: /docs',
      '## B\n\nSee [d].\n\n[d]: /docs',
    ])
    // A title's rows are its text, never a definition of their own
    expect(
      splitReply(
        'A [d] [x].\n\n## B\n\n[d]: /safe "Long\n[x]: https://example.com\nend"',
      ),
    ).toEqual([
      'A [d] [x].\n\n[d]: /safe "Long\n[x]: https://example.com\nend"',
      '## B\n\n[d]: /safe "Long\n[x]: https://example.com\nend"',
    ])
    expect(
      splitReply(
        'A [x].\n\n## B\n\n[d]: /safe "Long\n[x]: https://example.com',
      ),
    ).toEqual(['A [x].', '## B\n\n[d]: /safe "Long\n[x]: https://example.com'])
    // A title never closed before a blank row is no definition
    expect(splitReply('A [h].\n\n## B\n\n[h]: /h "open\n\nMore.')).toEqual([
      'A [h].',
      '## B\n\n[h]: /h "open\n\nMore.',
    ])
    // A label with nothing after it is no definition (a lead-in here)
    expect(splitReply('See.\n\n## Next\n\n[x]:')).toEqual([
      'See.',
      '## Next',
      '[x]:',
    ])
    // Nor one whose next row is blank or code
    expect(splitReply('[z]:\n\nSee.\n\n## Next')).toEqual([
      '[z]:\n\nSee.',
      '## Next',
    ])
    expect(splitReply('See.\n\n[w]:\n```\ncode\n```\n\n## Next')).toEqual([
      'See.\n\n[w]:\n```\ncode\n```',
      '## Next',
    ])
    // Nor is one in an indented code block
    expect(splitReply('See.\n\n    [y]: z\n\n## Next')).toEqual([
      'See.\n\n    [y]: z',
      '## Next',
    ])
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
    expect(key('Corrected message: Use user_id?')).not.toBe(
      key('Corrected message: Use userid?'),
    )
    expect(key('__Corrected message:__ Use `user_id`?')).toBe(
      key('Corrected message: Use user_id?'),
    )
    // Bold around inline code goes, the code stays
    expect(key('Corrected message: Use **`user_id`**?')).toBe(
      key('Corrected message: Use `user_id`?'),
    )
    // "__" inside a word or inline code is the text's own
    expect(key('Corrected message: Use user__id?')).not.toBe(
      key('Corrected message: Use userid?'),
    )
    expect(key('Corrected message: Use `__init__`?')).not.toBe(
      key('Corrected message: Use init?'),
    )
    expect(key('Corrected message: Use `__init__`?')).toBe(
      'corrected message: use __init__?',
    )
    // A lone backtick is a mark, not text
    expect(key('Corrected message: Use ` it?')).toBe(
      key('Corrected message: Use  it?'),
    )
  })

  it('is null for a reply without one, or an empty text', () => {
    expect(leadingCorrection('Yes.\n\nCorrected message: x')).toBeNull()
    expect(leadingCorrection('')).toBeNull()
    expect(leadingCorrection('\n\n')).toBeNull()
  })
})
