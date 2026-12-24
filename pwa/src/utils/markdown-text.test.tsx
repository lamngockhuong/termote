import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import MarkdownPreview from '../components/markdown-preview'
import { ThemeProvider } from '../contexts/theme-context'
import { indexText } from './dom-text-index'
import { splitMarkdown } from './markdown-chunks'
import { chunkText, hastText, type MarkdownTextOptions } from './markdown-text'

// The text read of a chunk is the text its page shows, as Find in file
// indexes both.

vi.mock('./highlight', async (orig) => ({
  ...(await orig<typeof import('./highlight')>()),
  highlightLang: () => Promise.resolve(null),
}))

const OPTS: MarkdownTextOptions = {
  path: 'docs/a.md',
  images: false,
  image: 'image: {name}',
  imageMissing: '[image: {name}]',
  unavailable: 'unavailable',
}

// Every chunk of text as drawn, and as read without drawing it
function both(text: string, images = false) {
  // Without IntersectionObserver every chunk is drawn
  vi.stubGlobal('IntersectionObserver', undefined)
  const doc = splitMarkdown(text, 1, 1)
  const view = render(
    <ThemeProvider>
      <MarkdownPreview
        text={text}
        path={OPTS.path}
        wrap={false}
        onFollow={vi.fn()}
        notify={vi.fn()}
        doc={doc}
        images={images ? { paneId: '1', root: undefined } : undefined}
      />
    </ThemeProvider>,
  )
  const drawn = Array.from(
    screen.getByTestId('markdown-preview').querySelectorAll('[data-chunk]'),
    (el) => indexText(el, '[data-find-part="none"], dialog').text,
  )
  view.unmount()
  const read = doc.chunks.map((_, i) => chunkText(doc, i, { ...OPTS, images }))
  return { drawn, read }
}

afterEach(() => vi.unstubAllGlobals())

describe('the text of a chunk', () => {
  it.each([
    ['inline marks', 'A **bold** and *it* `code` ~~gone~~ word &copy; &amp;'],
    ['links', '[a **b**](x.md) <https://e.example/x> [ref][r]\n\n[r]: /u'],
    ['line breaks', 'one  \ntwo\\\nthree\nfour<br>five<br/>\n\nsix'],
    ['headings', '# One `x`\n\nTwo\n===\n\n### [Three](#one)'],
    ['lists', '- a\n  - b\n\n    c\n- [x] done\n- [ ] not\n\n1. x\n2. y'],
    ['code', '```js\nconst a = 1\n\nb()\n\n```\n\n    indented\n\n```\n```'],
    [
      'HTML <pre>',
      '<pre>a <b>b</b>\nc</pre>\n\n<pre></pre>\n\n<pre><code>d</code> e</pre>\n\nf',
    ],
    ['a diagram', '```mermaid\ngraph TD; A-->B\n```\n\nafter'],
    ['a table', 'x\n\n| A | **B** |\n|---|--:|\n| 1<br>2 | `3` |\n| | x |'],
    ['a quote', '> one\n>\n> two\n> - three'],
    [
      'footnotes',
      'x[^b] y[^a] z[^b]\n\n## More\n\nw[^a]\n\n[^a]: Note *a*\n[^b]: Note b\n\n    more',
    ],
    [
      'raw HTML',
      '<details><summary>Why <b>so</b></summary>\n\nIn *it*\n\n</details>\n\n<div align="center">mid<p>par</p>end</div>\n\nx <kbd>K</kbd><sub>2</sub> <a name="n">there</a>',
    ],
    [
      'an HTML table',
      '<table>\n<caption>Cap</caption>\n<tr>\n<td>1</td> <td>2</td>\n</tr>\n<tfoot><tr><td>f</td></tr></tfoot>\n</table>',
    ],
    [
      'what is dropped',
      '<script>no()</script><style>a{}</style>\n\n<!-- c -->\n\n<u>kept</u>',
    ],
    [
      'images',
      '![Alt](p/a.png) ![](p/b.png) ![Out](https://h.example/c.png) [![In](d.png)](x.md) ![Bad](//h/e.png) ![](../../../f.png)\n\n<picture><source srcset="g.png"><img src="g.png" alt="G"></picture>',
    ],
  ])('is what its page shows: %s', (_, text) => {
    for (const images of [false, true]) {
      const { drawn, read } = both(text, images)
      expect(read).toEqual(drawn)
    }
    expect(both(text).read.join('')).not.toBe('')
  })

  it('names an image only where no picture will show', () => {
    const text = 'a ![Alt](a.png) ![](https://h.example/b.png) c'
    expect(both(text).read).toEqual(['a image: Alt image: h.example c'])
    expect(both(text, true).read).toEqual(['a  image: h.example c'])
  })

  it('reads a tree with parts left out', () => {
    expect(hastText({ type: 'root', children: [{ type: 'text' }] }, OPTS)).toBe(
      '',
    )
    const td = { type: 'element', tagName: 'td' }
    const pre = { type: 'element', tagName: 'pre' }
    const tr = {
      type: 'element',
      tagName: 'tr',
      children: [{ type: 'text' }, td, pre],
    }
    expect(hastText(tr, OPTS)).toBe('')
  })
})
