import { describe, expect, it } from 'vitest'
import { indexText, moveOffset, rangeOf } from './dom-text-index'

function root(html: string) {
  const el = document.createElement('div')
  el.innerHTML = html
  return el
}

describe('indexText', () => {
  it('reads a sentence with a bold word as one line', () => {
    const idx = indexText(root('<p>One <strong>bold</strong> word</p>'))
    expect(idx.text).toBe('One bold word')
    expect(idx.nodes).toHaveLength(3)
    expect(idx.starts).toEqual([0, 4, 8])
  })

  it('breaks the line between blocks and at a <br>, never inside a line', () => {
    const idx = indexText(
      root('<p>end</p><p>start</p><ul><li>a<br>b</li><li>c</li></ul>'),
    )
    expect(idx.text).toBe('end\nstart\na\nb\nc')
  })

  it('skips diagrams, hidden parts and what a view marks as not its text', () => {
    const idx = indexText(
      root(
        '<p>a</p><svg><text>label</text></svg><div hidden>h</div>' +
          '<span aria-hidden="true">x</span><style>.a{}</style>' +
          '<span data-find-skip>ts</span><p>b</p>',
      ),
    )
    expect(idx.text).toBe('a\nb')
  })

  it("keeps a code block's lines", () => {
    const idx = indexText(root('<pre><code>one\ntwo</code></pre>'))
    expect(idx.text).toBe('one\ntwo')
  })

  it('skips empty text nodes', () => {
    const el = root('<p>a</p>')
    el.append(document.createTextNode(''), 'b')
    expect(indexText(el).nodes).toHaveLength(2)
  })

  it('has nothing for an empty root', () => {
    const idx = indexText(root('<p></p>'))
    expect(idx).toEqual({ text: '', nodes: [], starts: [] })
    expect(rangeOf(idx, 0, 1)).toBeNull()
  })
})

describe('rangeOf', () => {
  it('makes a range inside one node', () => {
    const el = root('<p>One <strong>bold</strong> word</p>')
    const idx = indexText(el)
    const r = rangeOf(idx, 4, 8) as Range
    expect(r.toString()).toBe('bold')
    expect(r.startContainer).toBe(idx.nodes[1])
    // An end at a node's start is in the node before
    expect((rangeOf(idx, 0, 4) as Range).endContainer).toBe(idx.nodes[0])
  })

  it('makes a range across nodes (a phrase through a bold word)', () => {
    const el = root('<p>One <strong>bold</strong> word</p>')
    const idx = indexText(el)
    expect((rangeOf(idx, 2, 10) as Range).toString()).toBe('e bold w')
  })

  it('has none for an empty span', () => {
    expect(rangeOf(indexText(root('<p>a</p>')), 1, 1)).toBeNull()
  })
})

describe('moveOffset', () => {
  it('follows a node to where it moved, else keeps the offset', () => {
    const el = root('<p>a beta</p>')
    const old = indexText(el)
    const p = document.createElement('p')
    p.textContent = 'first'
    el.prepend(p)
    const next = indexText(el)
    expect(moveOffset(old, next, 2)).toBe(8)
    el.lastElementChild?.remove()
    expect(moveOffset(old, indexText(el), 2)).toBe(2)
    expect(moveOffset(indexText(root('')), next, 3)).toBe(3)
  })
})
