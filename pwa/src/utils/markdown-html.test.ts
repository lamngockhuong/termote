import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { describe, expect, it } from 'vitest'
import {
  filesHtmlPlugins,
  MAX_HTML_DEPTH,
  rehypeHtmlDepth,
  rehypeRawOrText,
  rehypeSafeUrls,
} from './markdown-html'
import type { HastNode } from './markdown-links'

// The file through the preview's pipeline: its HTML string, and the tree the
// plugins left (captured by a last plugin)
function run(md: string): { html: string; tree: HastNode } {
  let tree: HastNode = { type: 'root', children: [] }
  const capture = () => (t: HastNode) => {
    tree = structuredClone(t)
  }
  const html = renderToStaticMarkup(
    createElement(
      Markdown,
      {
        remarkPlugins: [remarkGfm],
        remarkRehypeOptions: { clobberPrefix: '' },
        rehypePlugins: [...filesHtmlPlugins, capture] as never,
      },
      md,
    ),
  )
  return { html, tree }
}

function elements(tree: HastNode): HastNode[] {
  const out: HastNode[] = []
  const stack = [tree]
  while (stack.length) {
    const n = stack.pop() as HastNode
    if (n.type === 'element') out.push(n)
    // In document order
    if (n.children) stack.push(...[...n.children].reverse())
  }
  return out
}

const tags = (tree: HastNode) => new Set(elements(tree).map((e) => e.tagName))
const byTag = (tree: HastNode, tag: string) =>
  elements(tree).filter((e) => e.tagName === tag)
const props = (tree: HastNode) =>
  elements(tree).flatMap((e) => Object.keys(e.properties ?? {}))

function depth(tree: HastNode): number {
  let most = 0
  const stack: [HastNode, number][] = [[tree, 0]]
  while (stack.length) {
    const [n, d] = stack.pop() as [HastNode, number]
    most = Math.max(most, d)
    for (const c of n.children ?? [])
      if (c.type === 'element') stack.push([c, d + 1])
  }
  return most
}

describe('filesHtmlPlugins: what HTML shows', () => {
  it('keeps the tags and attributes a README uses', () => {
    const { tree } = run(
      [
        '<p align="center"><img width="120" height="40" alt="logo" src="./logo.png"></p>',
        '',
        '<picture><source srcset="./dark.png 1x, https://a.example/d.png 2x"><img src="./light.png"></picture>',
        '',
        '<kbd>Ctrl</kbd> H<sub>2</sub>O x<sup>2</sup> <b>b</b> <i>i</i>',
        '',
        '<details open><summary>More</summary>',
        '',
        'Body',
        '',
        '</details>',
        '',
        '<table><tr><th colspan="2" align="right">H</th></tr><tr><td rowspan="3">1</td><td>2</td></tr></table>',
      ].join('\n'),
    )
    const p = byTag(tree, 'p')[0]
    expect(p.properties).toEqual({ align: 'center' })
    const img = byTag(tree, 'img')[0]
    expect(img.properties).toMatchObject({
      src: './logo.png',
      alt: 'logo',
      width: 120,
      height: 40,
    })
    expect(byTag(tree, 'source')[0].properties?.srcSet).toBe(
      './dark.png 1x, https://a.example/d.png 2x',
    )
    for (const t of ['picture', 'kbd', 'sub', 'sup', 'b', 'i', 'summary'])
      expect(tags(tree).has(t)).toBe(true)
    expect(byTag(tree, 'details')[0].properties).toEqual({ open: true })
    expect(byTag(tree, 'th')[0].properties).toEqual({
      colSpan: 2,
      align: 'right',
    })
    expect(byTag(tree, 'td')[0].properties).toEqual({ rowSpan: 3 })
    // The body of the disclosure is still markdown
    expect(byTag(tree, 'details')[0].children?.some((c) => c.tagName === 'p'))
  })

  it('keeps an align or a size only of the values listed', () => {
    const { tree } = run(
      '<p align="evil">x</p><img src="a.png" width="100%" height="1e9">',
    )
    expect(byTag(tree, 'p')[0].properties).toEqual({})
    expect(byTag(tree, 'img')[0].properties).toEqual({ src: 'a.png' })
  })

  it('keeps the line of the file each element starts on', () => {
    const { tree } = run(
      [
        'intro',
        '',
        '<p align="center">',
        '  <img src="./logo.png">',
        '</p>',
        '',
        '<div align="center">',
        '',
        '# Title',
        '',
        '</div>',
      ].join('\n'),
    )
    expect(byTag(tree, 'p')[1].position?.start.line).toBe(3)
    expect(byTag(tree, 'img')[0].position?.start.line).toBe(4)
    expect(byTag(tree, 'div')[0].position?.start.line).toBe(7)
    expect(byTag(tree, 'h1')[0].position?.start.line).toBe(9)
  })
})

describe('filesHtmlPlugins: attacks', () => {
  it('drops every event handler', () => {
    const { tree, html } = run(
      '<img src=x onerror=alert(1)> <p onclick="alert(1)">p</p>\n\n<details ontoggle="alert(1)" open><summary onmouseover=x>s</summary></details>',
    )
    expect(props(tree).some((k) => /^on/i.test(k))).toBe(false)
    expect(html).not.toMatch(/\son\w+=/i)
  })

  it('drops a link or an image to any scheme but http(s)', () => {
    const { tree } = run(
      [
        '<a href="javascript:alert(1)">a</a>',
        '<a href="JaVaScRiPt:alert(1)">b</a>',
        '<a href="&#106;avascript:alert(1)">c</a>',
        '<a href="java\tscript:alert(1)">d</a>',
        '<a href=" javascript:alert(1)">e</a>',
        '<a href="data:text/html,<script>alert(1)</script>">f</a>',
        '<a href="vbscript:x">g</a>',
        '<a href="file:///etc/passwd">h</a>',
        '<a href="//evil.example/x">i</a>',
        '<img src="data:image/svg+xml,<svg onload=alert(1)>">',
        '<img src="javascript:alert(1)">',
      ].join(' '),
    )
    expect(byTag(tree, 'a')).toHaveLength(9)
    for (const a of byTag(tree, 'a')) expect(a.properties?.href).toBeUndefined()
    for (const i of byTag(tree, 'img'))
      expect(i.properties?.src).toBeUndefined()
  })

  it('keeps http(s) and relative links', () => {
    const { tree } = run(
      '<a href="https://a.example/x">a</a> <a href="docs/x.md#y">b</a> <a href="#top">c</a> <a href="/README.md">d</a>',
    )
    expect(byTag(tree, 'a').map((a) => a.properties?.href)).toEqual([
      'https://a.example/x',
      'docs/x.md#y',
      '#top',
      '/README.md',
    ])
  })

  it('drops a srcset candidate to another scheme, and the srcset left empty', () => {
    const { tree } = run(
      '<picture><source srcset="./a.png 2x, javascript:alert(1) 1x"><source srcset="javascript:alert(1) 1x, ./a.png 2x"><source srcset="data:image/png;base64,AA 1x"><img src="./a.png" srcset="//evil.example/a.png"></picture>',
    )
    const [a, b, c] = byTag(tree, 'source')
    expect(a.properties?.srcSet).toBe('./a.png 2x')
    // A first candidate to another scheme: the schema drops it all
    expect(b.properties?.srcSet).toBeUndefined()
    expect(c.properties?.srcSet).toBeUndefined()
    expect(byTag(tree, 'img')[0].properties?.srcSet).toBeUndefined()
  })

  it('drops style, class and data- attributes the app reads', () => {
    const { tree, html } = run(
      '<div style="position:fixed;inset:0;z-index:9999" class="md-table" data-cell="1" data-line="1">x</div>\n\n<table class="md-table"><tr><td data-clamped="1" class="md-cell">x</td></tr></table>',
    )
    expect(props(tree)).toEqual([])
    expect(html).not.toMatch(/style=|class=|data-/)
  })

  it('keeps only the listed classes of the markdown tags', () => {
    const { tree } = run(
      '<h2 class="sr-only evil">h</h2><ul class="contains-task-list md-table"><li class="task-list-item x">i</li></ul><code class="language-js hidden">c</code><section class="footnotes fixed">s</section>',
    )
    expect(byTag(tree, 'h2')[0].properties?.className).toEqual(['sr-only'])
    expect(byTag(tree, 'ul')[0].properties?.className).toEqual([
      'contains-task-list',
    ])
    expect(byTag(tree, 'li')[0].properties?.className).toEqual([
      'task-list-item',
    ])
    expect(byTag(tree, 'code')[0].properties?.className).toEqual([
      'language-js',
    ])
    expect(byTag(tree, 'section')[0].properties?.className).toEqual([
      'footnotes',
    ])
  })

  it('prefixes every id and name, so none clobbers a global or an app id', () => {
    const { tree, html } = run(
      '<img id="location" src="a.png"> <a name="getElementById">x</a> <span id="root">r</span>\n\n<form name="forms"><input name="cookie"></form>',
    )
    const named = elements(tree).flatMap((e) =>
      ['id', 'name'].flatMap((k) =>
        e.properties?.[k] === undefined ? [] : [String(e.properties[k])],
      ),
    )
    expect(named.length).toBeGreaterThanOrEqual(3)
    for (const v of named) expect(v.startsWith('user-content-')).toBe(true)
    expect(html).not.toMatch(/(id|name)="(location|getElementById|root)"/)
  })

  it('keeps no form, button or input but a disabled checkbox', () => {
    const { tree } = run(
      '<form action="https://evil.example/"><input type="text" name="q"><input type="checkbox"><button formaction="x">Go</button><select><option>o</option></select><textarea>t</textarea></form>',
    )
    for (const t of ['form', 'button', 'select', 'option', 'textarea'])
      expect(tags(tree).has(t)).toBe(false)
    for (const i of byTag(tree, 'input'))
      expect(i.properties).toMatchObject({ type: 'checkbox', disabled: true })
  })

  it('drops base, meta, link, svg, math, frames and embeds', () => {
    const { tree, html } = run(
      [
        '<base href="https://evil.example/">',
        '<meta http-equiv="refresh" content="0;url=https://evil.example/">',
        '<link rel="stylesheet" href="https://evil.example/x.css">',
        '<svg onload="alert(1)"><script>alert(1)</script><a href="javascript:x"><text>t</text></a></svg>',
        '<math><mi>x</mi></math>',
        '<iframe src="https://evil.example/"></iframe>',
        '<object data="x.swf"></object><embed src="x.swf">',
        '<template><img src=x onerror=alert(1)></template>',
        '<noscript><p>n</p></noscript>',
      ].join('\n'),
    )
    for (const t of [
      'base',
      'meta',
      'link',
      'svg',
      'script',
      'math',
      'iframe',
      'object',
      'embed',
      'template',
      'noscript',
    ])
      expect(tags(tree).has(t)).toBe(false)
    expect(html).not.toContain('alert(1)')
  })

  it('drops a script or a style with its content', () => {
    const { html } = run(
      '<div><script>window.x = 1</script><style>body { display: none }</style>kept</div>',
    )
    expect(html).not.toMatch(/window\.x|display: none/)
    expect(html).toContain('kept')
  })

  it('takes misnested and unclosed tags as a browser does, without throwing', () => {
    const { tree } = run(
      '<table><div><td>x</td></div></table>\n\n<p><div>a</p></div>\n\n<details><summary>open to the end</summary>\n\ntail',
    )
    const allowed = new Set([
      'table',
      'tbody',
      'tr',
      'td',
      'div',
      'p',
      'details',
      'summary',
    ])
    for (const t of tags(tree)) expect(allowed.has(t as string)).toBe(true)
    // The unclosed disclosure takes what follows, as GitHub shows it
    expect(byTag(tree, 'details')).toHaveLength(1)
  })

  it('cuts elements nested past the limit to their text', () => {
    const { tree, html } = run(
      `${'<div>'.repeat(200)}deep${'</div>'.repeat(200)}`,
    )
    expect(depth(tree)).toBeLessThanOrEqual(MAX_HTML_DEPTH)
    expect(html).toContain('deep')
  })

  it('shows HTML nested thousands deep as text instead of overflowing', () => {
    const { tree, html } = run(`before\n\n${'<div>'.repeat(20_000)}x`)
    expect(depth(tree)).toBeLessThanOrEqual(MAX_HTML_DEPTH)
    expect(html).toContain('<p>before</p>')
  })
})

describe('filesHtmlPlugins: what markdown makes', () => {
  it('keeps footnotes, prefixed once, with their links', () => {
    const { tree } = run('Text[^1]\n\n[^1]: note\n')
    const ref = byTag(tree, 'a')[0]
    expect(ref.properties).toMatchObject({
      href: '#fn-1',
      id: 'user-content-fnref-1',
      dataFootnoteRef: '',
      ariaDescribedBy: ['user-content-footnote-label'],
    })
    expect(byTag(tree, 'li')[0].properties?.id).toBe('user-content-fn-1')
    expect(byTag(tree, 'h2')[0].properties).toMatchObject({
      id: 'user-content-footnote-label',
      className: ['sr-only'],
    })
    expect(byTag(tree, 'section')[0].properties).toMatchObject({
      dataFootnotes: '',
      className: ['footnotes'],
    })
  })

  it('keeps a task list as disabled checkboxes', () => {
    const { tree } = run('- [x] done\n- [ ] todo\n')
    const boxes = byTag(tree, 'input')
    expect(boxes.map((b) => b.properties)).toEqual([
      { type: 'checkbox', checked: true, disabled: true },
      { type: 'checkbox', disabled: true },
    ])
  })

  it('keeps the language of a code block', () => {
    const { tree } = run('```ts\nlet x\n```\n')
    expect(byTag(tree, 'code')[0].properties?.className).toEqual([
      'language-ts',
    ])
  })
})

describe('rehypeHtmlDepth', () => {
  it('replaces an element past the limit by the text under it', () => {
    let node: HastNode = { type: 'text', value: 'leaf' }
    for (let i = 0; i < MAX_HTML_DEPTH + 5; i++)
      node = { type: 'element', tagName: 'b', children: [node] }
    const tree: HastNode = { type: 'root', children: [node] }
    rehypeHtmlDepth()(tree)
    expect(depth(tree)).toBe(MAX_HTML_DEPTH)
    let deepest = tree
    while (deepest.children?.[0]) deepest = deepest.children[0]
    expect(deepest).toMatchObject({ type: 'text', value: 'leaf' })
  })
})

describe('rehypeHtmlDepth: odd nodes', () => {
  it('reads the text of a cut element whatever its nodes hold', () => {
    let node: HastNode = {
      type: 'element',
      tagName: 'b',
      children: [
        { type: 'text' },
        { type: 'comment' },
        { type: 'text', value: 'x' },
      ],
    }
    for (let i = 0; i < MAX_HTML_DEPTH; i++)
      node = {
        type: 'element',
        tagName: 'b',
        children: [node, { type: 'element', tagName: 'br' }],
      }
    const tree: HastNode = { type: 'root', children: [node] }
    rehypeHtmlDepth()(tree)
    let deepest = tree
    while (deepest.children?.[0]) deepest = deepest.children[0]
    expect(deepest).toMatchObject({ type: 'text', value: 'x' })
  })
})

describe('rehypeSafeUrls', () => {
  const run = (properties: Record<string, unknown>) => {
    const el = { type: 'element', tagName: 'img', properties } as HastNode
    rehypeSafeUrls()({ type: 'root', children: [el] } as HastNode)
    return el.properties
  }

  it('drops a URL that is no string', () => {
    expect(run({ href: 5, src: ['a.png'] })).toEqual({})
  })

  it('reads a colon by what stands before it', () => {
    expect(run({ href: 'docs/a:b.md' })).toEqual({ href: 'docs/a:b.md' })
    expect(run({ href: '1x:alert(1)' })).toEqual({})
    expect(run({ href: 'a?b:c' })).toEqual({ href: 'a?b:c' })
  })

  it('takes a srcset given as a list', () => {
    expect(
      run({ srcSet: ['a.png 1x', 'javascript:x 2x', 'b.png 3x'] }),
    ).toEqual({
      srcSet: 'a.png 1x, b.png 3x',
    })
    expect(run({ srcSet: ['javascript:x'] })).toEqual({})
  })
})

describe('rehypeRawOrText', () => {
  it('rethrows any error but a stack overflow', () => {
    const bad = { type: 'root', children: [{ type: 'element' }] } as HastNode
    expect(() => rehypeRawOrText()(bad, undefined)).toThrow()
  })
})
