import { describe, expect, it } from 'vitest'
import { MAX_FIND } from './csv-find'
import { compileTextFind, findRanges, rangeFrom } from './text-find'

const opts = (query: string, matchCase = false, regex = false) => ({
  query,
  matchCase,
  regex,
})

const find = (
  text: string,
  query: string,
  matchCase = false,
  regex = false,
) => {
  const re = compileTextFind(opts(query, matchCase, regex))
  if (!(re instanceof RegExp)) throw new Error(String(re))
  return [...findRanges(text, re)]
}

describe('compileTextFind', () => {
  it('finds nothing for no query, and tells a regex that does not compile', () => {
    expect(compileTextFind(opts(''))).toBeNull()
    expect(compileTextFind(opts('a(', false, true))).toBe('invalid')
    // Not a regex: the same characters are found as they are
    expect(compileTextFind(opts('a('))).toBeInstanceOf(RegExp)
  })
})

describe('findRanges', () => {
  it('finds a text whatever its case, unless asked', () => {
    expect(find('Beta beta BETA', 'beta')).toEqual([0, 4, 5, 9, 10, 14])
    expect(find('Beta beta BETA', 'beta', true)).toEqual([5, 9])
  })

  it('finds regex characters as they are, unless a regex', () => {
    expect(find('a.b axb', 'a.b')).toEqual([0, 3])
    expect(find('a.b axb', 'a.b', false, true)).toEqual([0, 3, 4, 7])
  })

  it("reads ^ and $ as a line's start and end", () => {
    expect(
      find('import a\n  import b\nimport c', '^import', false, true),
    ).toEqual([0, 6, 20, 26])
  })

  it('skips empty matches', () => {
    expect(find('baab', 'a*', false, true)).toEqual([1, 3])
    // Past a surrogate pair whole, never between its halves
    expect(find('😀a', 'x*', false, true)).toEqual([])
  })

  it('finds Vietnamese and emoji, in UTF-16 offsets', () => {
    expect(find('Tiếng Việt TIẾNG', 'tiếng')).toEqual([0, 5, 11, 16])
    expect(find('a😀b😀', '😀')).toEqual([1, 3, 4, 6])
  })

  it('keeps one match past the limit', () => {
    const re = compileTextFind(opts('a')) as RegExp
    expect(findRanges('aaaa', re, 2)).toHaveLength(6)
    expect(findRanges('a'.repeat(MAX_FIND + 5), re)).toHaveLength(
      2 * (MAX_FIND + 1),
    )
  })
})

describe('rangeFrom', () => {
  it('gives the first match that ends after an offset', () => {
    const r = Int32Array.from([0, 2, 5, 7, 9, 10])
    expect(rangeFrom(r, 0)).toBe(0)
    expect(rangeFrom(r, 2)).toBe(1)
    expect(rangeFrom(r, 6)).toBe(1)
    expect(rangeFrom(r, 9)).toBe(2)
    expect(rangeFrom(r, 10)).toBe(3)
  })
})
