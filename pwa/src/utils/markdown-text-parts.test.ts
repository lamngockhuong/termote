import { describe, expect, it } from 'vitest'
import { splitMarkdown } from './markdown-chunks'
import {
  comparePage,
  frontMatterText,
  joinParts,
  movePlace,
  partAt,
  partEnd,
  placeInPage,
} from './markdown-text-parts'

const docOf = (...parts: string[]) => splitMarkdown(parts.join('\n\n'), 1, 1)

describe('the parts of a file', () => {
  it('joins the front matter and the chunks read, a line each', () => {
    const doc = docOf('one', 'two')
    const file = joinParts(doc, 'a: 1', ['one', 'two'])
    expect(file.text).toBe('a: 1\none\ntwo')
    expect(file.starts).toEqual([0, 5, 9])
    expect([0, 4, 5, 8, 9, 99].map((at) => partAt(file, at))).toEqual([
      0, 0, 1, 1, 2, 2,
    ])
    expect(partEnd(file, 1)).toBe(8)
    expect(partEnd(file, 2)).toBe(12)
    expect(joinParts(doc, undefined, ['one'])).toEqual({
      doc,
      front: 0,
      text: 'one',
      starts: [0],
    })
  })

  it('reads the front matter as its block shows it', () => {
    expect(frontMatterText('---\na: 1\n\n---\nx')).toBe('a: 1')
    expect(frontMatterText('---\n---\nx')).toBe('')
    expect(frontMatterText('x')).toBeUndefined()
  })

  it('keeps a place in the file read again', () => {
    const file = (front: string | undefined, ...parts: string[]) =>
      joinParts(docOf(...parts), front, parts)
    const old = file(undefined, 'one', 'two', 'three')
    const at = old.text.indexOf('ree')
    const same = file(undefined, 'ONE', 'two', 'three')
    expect(movePlace(old, same, at)).toBe(at)
    const moved = file('a: 1', 'new', 'one', 'two', 'three')
    expect(movePlace(old, moved, at)).toBe(moved.text.indexOf('ree'))
    // Changed: the chunk in its place, no further than its end
    const changed = file(undefined, 'one', 'two', 't')
    expect(movePlace(old, changed, at)).toBe(changed.text.length)
    // Fewer chunks than that
    expect(movePlace(old, file(undefined, 'one'), at)).toBe(3)
    // In the front matter, which may be gone
    expect(movePlace(moved, file('b: 22', 'x'), 3)).toBe(3)
    expect(movePlace(moved, old, 2)).toBe(2)
  })
})

describe('placeInPage', () => {
  const place = (part: string, page: string, words: string, nth = 0) => {
    let start = -1
    for (let i = 0; i <= nth; i++) start = part.indexOf(words, start + 1)
    const at = placeInPage(comparePage(part, page), start, start + words.length)
    return at && [at[0], page.slice(...at)]
  }
  it('is the same place in the same text, and around what differs', () => {
    expect(place('a b c', 'a b c', 'c')).toEqual([4, 'c'])
    expect(place('ab image: x cd', 'ab  cd', 'ab')).toEqual([0, 'ab'])
    expect(place('ab image: x cd', 'ab  cd', 'cd')).toEqual([4, 'cd'])
  })
  it('is the same words between two that differ, or nowhere', () => {
    const part = 'one [1] w x w [2] two'
    const page = 'one w x w two'
    expect(place(part, page, 'w', 0)).toEqual([4, 'w'])
    expect(place(part, page, 'w', 1)).toEqual([8, 'w'])
    expect(place(part, page, '[1]')).toBeNull()
  })
})
