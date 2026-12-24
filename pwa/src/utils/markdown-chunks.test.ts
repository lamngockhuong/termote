import { renderToStaticMarkup } from 'react-dom/server'
import Markdown, { type Options } from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { describe, expect, it } from 'vitest'
import {
  anchorChunks,
  CHUNK_AT_BLOCK,
  type ChunkHeading,
  chunkSource,
  headingsText,
  isNotesChunk,
  largeMarkdown,
  type MarkdownDoc,
  rehypeChunkHeadingIds,
  rehypeChunkNotes,
  splitMarkdown,
} from './markdown-chunks'
import { filesHtmlPlugins } from './markdown-html'
import {
  type HastNode,
  ID_PREFIX,
  rehypeHeadingIds,
  rehypeMermaidIndex,
  slugger,
  textOf,
} from './markdown-links'

// Cut at every place the splitter allows
const all = (text: string) => splitMarkdown(text, 1, 1)
const texts = (text: string) => all(text).chunks.map((c) => c.text.trim())

const html = (children: string, last: Options['rehypePlugins']) =>
  renderToStaticMarkup(
    Markdown({
      children,
      remarkPlugins: [remarkGfm],
      remarkRehypeOptions: { clobberPrefix: '' },
      rehypePlugins: [...filesHtmlPlugins, ...(last ?? [])],
    }),
  )
    .replace(/<link rel="preload"[^>]*>/g, '')
    .replace(/\s*\n\s*/g, '')

// The ids of the headings, read from each parsed on its own
function headingsOf(doc: MarkdownDoc): ChunkHeading[] {
  const slug = slugger()
  return doc.headings.map((h) => {
    let el: HastNode | undefined
    const find = (n: HastNode) => {
      if (/^h\d$/.test(n.tagName ?? '')) el ??= n
      n.children?.forEach(find)
    }
    html(headingsText(doc, [h]).text, [
      [rehypeChunkNotes, doc, h.chunk],
      () => find,
    ])
    const text = textOf(el as HastNode)
    const id = (el?.properties?.id as string) ?? ID_PREFIX + slug(text)
    return { id, text, level: 1, chunk: h.chunk }
  })
}

const whole = (text: string) =>
  html(text, [rehypeHeadingIds, rehypeMermaidIndex])
function inChunks(text: string) {
  const doc = all(text)
  const headings = headingsOf(doc)
  return doc.chunks
    .map((c, i) =>
      html(chunkSource(doc, i), [
        [rehypeChunkNotes, doc, i],
        [rehypeChunkHeadingIds, headings, i],
        [rehypeMermaidIndex, c.mermaid],
      ]),
    )
    .join('')
}

describe('splitMarkdown: where it cuts', () => {
  it('cuts before a heading and after a blank line, by size', () => {
    expect(texts('# A\ntext\n## B\n\none\ntwo\n\nthree')).toEqual([
      '# A\ntext',
      '## B',
      'one\ntwo',
      'three',
    ])
    // A paragraph ends a chunk later than a heading does
    const para = `${'x'.repeat(100)}\n\n`
    const doc = splitMarkdown(`${para.repeat(200)}# H\n\nTwo\n---\n\nend`)
    expect(doc.chunks[0].text.length).toBeGreaterThanOrEqual(CHUNK_AT_BLOCK - 1)
    expect(doc.chunks.map((c) => c.text).join('\n')).toBe(
      `${para.repeat(200)}# H\n\nTwo\n---\n\nend`,
    )
    expect(splitMarkdown('a\n\nb').chunks).toHaveLength(1)
    // A setext heading counts as one
    expect(splitMarkdown('a\n\nB\n===', 1, 99).chunks).toHaveLength(2)
  })

  it.each([
    ['a fenced block', '```md\n# a\n\nb\n```'],
    ['a fence with blanks after its end', '```\n\na\n``` \t'],
    ['a tilde fence with backticks in it', '~~~~\n```\n\n~~~\n\nb\n~~~~'],
    ['a table', '| a |\n|---|\n| b |'],
    [
      'an item and its blocks',
      '- a\n\n  b\n\n  ```\n\n# c\n  ```'.slice(0, 13),
    ],
    ['a numbered list', '1. a\n\n2. b\n\n   c\n3. d'],
    ['a disclosure', '<details>\n\n# a\n\nb\n\n</details>'],
    ['nested elements', '<div>\n\n<div>\n\na\n\n</div>\n\nb\n\n</div>'],
    ['a preformatted block', '<pre>\n\n# a\n\n</pre>'],
    ['a comment', '<!-- a\n\n# b\n\n-->'],
    ['a footnote', '[^a]: one\n\n    two\n\n    # three'],
    ['indented code', 'a\n\n    # b\n\n    c'],
    ['an HTML block with a line like a heading', '<div>\n# a\n</div>'],
    ['a paragraph', 'a\nb\n2. c'],
  ])('never inside %s', (_, text) => {
    expect(texts(`x\n\n${text}\n\ny`)).toEqual(['x', text.trim(), 'y'])
  })

  it('cuts between two bulleted items, saying the list goes on', () => {
    const doc = all('- a\n  - b\n\n  c\n- d\n\ne')
    expect(doc.chunks.map((c) => [c.text.trim(), c.joins])).toEqual([
      ['- a\n  - b\n\n  c', false],
      ['- d', true],
      ['e', false],
    ])
  })

  it('takes a list, a fence or HTML in an item as over with the item', () => {
    expect(texts('- ```\n  x\n\na\n\nb')).toEqual(['- ```\n  x', 'a', 'b'])
    expect(texts('- <!-- x\n\na\n\nb')).toEqual(['- <!-- x', 'a', 'b'])
    expect(texts('- <div>\n\n# a')).toEqual(['- <div>', '# a'])
    // A line that only goes on with the item's text does not end it
    expect(texts('- a\nb\n\n  c')).toEqual(['- a\nb\n\n  c'])
    expect(texts('- a\n***\nb')).toEqual(['- a\n***\nb'])
    expect(texts('-\n\n\ta')).toEqual(['-\n\n\ta'])
  })

  it('does not wait for an element never closed', () => {
    expect(texts('<div>\n\na\n\nb</p>\n\n<a name="x">\n\nc')).toHaveLength(5)
    // One closed holds, with those never closed in it
    expect(texts('<div>\n\n<a name="x">\n\na\n\n</div>\n\nb')).toHaveLength(2)
    // Nor for one only named in code
    expect(texts('`<div>` \\<div>\n\na\n\n</div>\n\nb')).toHaveLength(4)
  })

  it('leaves front matter out and takes every line ending', () => {
    expect(texts('---\na: b\n---\n# A\r\n\r\nb')).toEqual(['# A', 'b'])
    expect(texts('---\r\na: b\r\n---\r\n# A\r\n\r\nb')).toEqual(['# A', 'b'])
    expect(texts('```\r\n# a\r\n\r\nb\r\n```\r\n\r\nc')).toHaveLength(2)
    expect(texts('# A\r\rb\r# C')).toEqual(['# A', 'b', '# C'])
  })

  it('takes only spaces and tabs as blank', () => {
    // No-break spaces are text to Markdown
    expect(texts('a\n\u00a0\nb')).toHaveLength(1)
    expect(all('\u00a0# a\n\n# b').headings).toHaveLength(1)
    // A byte order mark is not part of the first line
    expect(all('\ufeff# a\n\n# b').headings).toHaveLength(2)
  })

  it('runs a fence never closed to the end, and one longer in another', () => {
    expect(texts('a\n\n```\n# b\n\nc\n\n# d')).toEqual([
      'a',
      '```\n# b\n\nc\n\n# d',
    ])
    expect(texts('````md\n```js\n\n# a\n```\n\n# b\n````\n\nc')).toHaveLength(2)
  })

  it('takes a time that grows with the text, whatever is in it', () => {
    const half = 400_000
    const fill = (s: string) => s.repeat(Math.floor(half / s.length))
    for (const text of [
      // Elements opened, then others closed
      fill('<div>\n') + fill('</a>\n'),
      // Headings in HTML never closed, or closed once at the end
      fill('<h1>'),
      `${fill('<h1>')}</h1>`,
      // Brackets never closed
      fill('[\\'),
      fill('[^'),
      fill('\\['),
    ]) {
      const from = performance.now()
      const doc = splitMarkdown(text)
      chunkSource(doc, 0)
      // Many times what it takes; growing with the square, tens of seconds
      expect(performance.now() - from).toBeLessThan(3000)
    }
  }, 20_000)
})

describe('splitMarkdown: what it gathers', () => {
  it('finds the headings, those of quotes, items and HTML too', () => {
    const text = [
      '# A',
      'Two',
      'lines',
      '---',
      '> ## Quoted',
      '> ```',
      '> # no',
      '> ```',
      '- # Item',
      '<h2 align="center">',
      '  Tag',
      '</h2>',
      '<h3>never closed',
      '',
      '    # code',
      '[^n]: note',
      '',
      '    # in a note',
      '',
      '- item',
      '',
      '      # code in it',
      '',
      '  - # Deeper',
      '',
      '> only text',
      '>',
      '> Set in',
      '> ---',
      '',
      '<!-- one line -->',
      'Short',
      '-',
      '- item',
      '-',
      '',
      '[no]:',
      '---',
      'Deep',
      '      # text',
      '---',
      '# Last',
    ].join('\n')
    expect(all(text).headings.map((h) => h.source)).toEqual([
      '# A',
      'Two\nlines\n---',
      '## Quoted',
      '# Item',
      '<h2 align="center">\n  Tag\n</h2>',
      '# Deeper',
      'Set in\n---',
      'Short\n-',
      '[no]:\n---',
      'Deep\n    # text\n---',
      '# Last',
    ])
  })

  it('finds several HTML headings on one line, one ending where the next starts', () => {
    expect(
      all('<h2>One</h2><h3>Two</h3> <h4>open <h5>Three</h5>').headings.map(
        (h) => h.source,
      ),
    ).toEqual([
      '<h2>One</h2>',
      '<h3>Two</h3>',
      '<h4>open </h4>',
      '<h5>Three</h5>',
    ])
  })

  it('takes a rule after an item or a lazy line of a quote as no heading', () => {
    expect(all('> - a\n> ---\n\n> b\nc\n---').headings).toEqual([])
    expect(all('> b\nc\n> ---').headings.map((h) => h.source)).toEqual([
      'b\nc\n---',
    ])
  })

  it('keeps the first definition of a label, over two lines too', () => {
    const { links } = all(
      [
        '[a]: /1 "t"',
        '[A]: /2',
        '[b  c]:',
        '  /3',
        '[after]: /6',
        '',
        '[d]: </4 4>',
        "  'title'",
        '',
        '> [e]: /5',
        '',
        '[not]: one two',
        '',
        // A block starts on the next line: no address
        '[q]:',
        '>x',
        '',
        '[g]:',
        '- x',
        '',
        '[r]:',
        '<pre>x</pre>',
        '',
        '> goes on',
        '[s]: /x',
        '',
        '[t]:',
        '[^n]: x',
        '',
        '[f]:',
      ].join('\n'),
    )
    expect(Object.fromEntries(links)).toEqual({
      A: '[a]: /1 "t"',
      'B C': '[b  c]: /3',
      AFTER: '[after]: /6',
      D: "[d]: </4 4> 'title'",
      E: '[e]: /5',
    })
  })

  it('numbers footnotes by their first reference, not one in code', () => {
    const doc = all(
      'a `[^x]` \\[^x] `` ` `` ` [^y]\n\n[^x][^none] and [^Y]\n\n[^x]: X [^y]\n[^y]:\n    Y\n[^x]: again',
    )
    expect(doc.notes).toEqual(['Y', 'X'])
    expect(doc.noteRefs).toEqual([
      { label: 'Y', chunk: 0 },
      { label: 'X', chunk: 1 },
      { label: 'Y', chunk: 1 },
    ])
    const last = doc.chunks.length - 1
    expect(isNotesChunk(doc, last)).toBe(true)
    expect(isNotesChunk(doc, 0)).toBe(false)
    expect(doc.chunks[last].text).toBe(
      '[^Y] [^X] [^Y]\n\n[^x]: X [^y]\n\n[^y]:\n    Y',
    )
  })

  it('counts the diagrams before each chunk', () => {
    const d = '```mermaid\na\n```'
    expect(
      all(`${d}\n${d}\n\n> ${d.replaceAll('\n', '\n> ')}\n\nz`).chunks.map(
        (c) => c.mermaid,
      ),
    ).toEqual([0, 2, 3])
  })
})

// What a chunk renders is what the whole file does there
describe('chunks render as the whole file', () => {
  it.each([
    [
      'reference links',
      '[a] [b][A] ![i][x\ny]\n\n[A]: /first\n\n[t][a]\n\n[a]: /second\n[x y]: /img',
    ],
    [
      'footnotes',
      'a[^b] c[^a]\n\nd[^b] [^é]\n\n[^a]: A `x`\n\n    more[^b]\n\n[^b]: B\n\n    code after\n\n[^é]: E\n\nend[^b]',
    ],
    [
      'repeated headings, one with a footnote',
      '# A\n\n## B `c` [l](/u)\n\n# A\n\n## A 1[^n]\n\n<h2 id="own">A</h2>\n\n# A\n\n[^n]: N',
    ],
    [
      'diagrams',
      '```mermaid\na\n```\n\ntext\n\n```mermaid\nb\n```\n\n<details>\n\n```mermaid\nc\n```\n\n</details>',
    ],
    [
      'Vietnamese and emoji on both sides of a cut, with CRLF',
      '# Tiêu đề 👩‍👩‍👧\r\n\r\nĐoạn văn é 😀[^chú-thích]\r\n\r\n## Tiêu đề 👩‍👩‍👧\r\n\r\n[Liên kết][đích] 🇻🇳\r\n\r\n[Đích]: /a\r\n[^chú-thích]: Ghi chú 🎉',
    ],
    [
      'nested lists, quotes and tables',
      'a\n\n1. b\n   - c\n     - d\n\n       e\n2. f\n\n> - g\n>   > h\n>\n> | a | b |\n> |---|---|\n> | `|` | \\| |\n\n| x |\n|---|\n| [l][m] |\n\n[m]: /m\n\nend',
    ],
    [
      'a comment right after a list, with items in it',
      '- a\n<!--\n- b\n\n# c\n-->\n\n- d\n\nend',
    ],
    [
      'a footnote with no text, then text',
      '[^n] a\n\n[^n]:\n  b\n\n- > c\nd\n\n  > e\nf\n\ng',
    ],
    ['code first, with a footnote after', '    code [^a]\n\n[^a]\n\n[^a]: x'],
  ])('%s', (_, text) => {
    expect(all(text).chunks.length).toBeGreaterThan(1)
    expect(inChunks(text)).toBe(whole(text))
  })

  it('gives a heading the scan missed an id of its own', () => {
    const doc = all('# A\n\n# A')
    const out = html('# A\n\n# A', [
      [rehypeChunkHeadingIds, headingsOf(doc), 1],
    ])
    expect(out).toBe(
      '<h1 id="user-content-a-1">A</h1><h1 id="user-content-a-chunk-1-3">A</h1>',
    )
  })

  it('leaves a footnote link of the file it cannot place', () => {
    const doc = all('a[^n]\n\n[^n]: N')
    const a = (href: string) => `<a data-footnote-ref href="${href}">x</a>`
    expect(
      html(`${a('#fn-other')}\n${a('#fn-%')}`, [[rehypeChunkNotes, doc, 0]]),
    ).toContain('>x</a>')
  })
})

describe('headingsText', () => {
  it('says the line each heading starts on, after the definitions they use', () => {
    const doc = all(
      '# A [x]\n\nTwo\nlines\n---\n\n## B[^n]\n\n[x]: /u\n[^n]: N',
    )
    const { text, lines } = headingsText(doc, doc.headings)
    expect(lines.map((l) => text.split('\n')[l - 1])).toEqual([
      '# A [x]',
      'Two',
      '## B[^n]',
    ])
    expect(headingsText(doc, []).lines).toEqual([])
  })
})

describe('anchorChunks', () => {
  const doc = all(
    '# A\n\none[^n] [^m]\n\ntwo[^n]\n\n<a name="Spot"></a>\n\n`id="spot"`\n\n[^n]: N\n[^m]: M',
  )
  const headings = headingsOf(doc)
  const last = doc.chunks.length - 1
  it.each([
    ['a', [0]],
    ['A', [0]],
    ['user-content-a', [0]],
    ['fn-n', [last]],
    ['fnref-n', [1]],
    ['fnref-n-2', [2]],
    ['fnref-n-9', []],
    ['fn-none', []],
    ['spot', [3, 4]],
    ['a.b(', []],
  ])('%s', (anchor, chunks) => {
    expect(anchorChunks(doc, headings, anchor)).toEqual(chunks)
  })

  it('looks in a few chunks at most', () => {
    const many = all('<a id=x>\n\n'.repeat(20))
    expect(anchorChunks(many, [], 'x')).toEqual([0, 1, 2, 3, 4])
  })
})

describe('largeMarkdown', () => {
  it('cuts past the limit only, unless a part is itself past it', () => {
    expect(largeMarkdown('# A\n\nb', 10, 10)).toBeUndefined()
    expect(largeMarkdown('# A\n\nb', 11, 10)?.chunks).toHaveLength(1)
    expect(largeMarkdown('x'.repeat(11), 11, 10)).toBeNull()
    // Front matter shows as one block of code
    expect(largeMarkdown(`---\na: ${'x'.repeat(9)}\n---\nb`, 20, 10)).toBeNull()
    expect(
      largeMarkdown('---\na: b\n---\nb\n\nc', 20, 10)?.chunks,
    ).toHaveLength(1)
  })
})
