import { describe, expect, it } from 'vitest'
import { fold, searchTerms } from './text-fold'

describe('searchTerms', () => {
  it('splits on whitespace, lower case', () => {
    expect(searchTerms('  API  Claude ')).toEqual(['api', 'claude'])
  })

  it('drops diacritics, đ included', () => {
    expect(searchTerms('Tiếng Đức')).toEqual(['tieng', 'duc'])
  })

  it('folds I to i whatever the locale', () => {
    expect(searchTerms('INSTALL')).toEqual(['install'])
  })

  it('has no term for an empty or blank query', () => {
    expect(searchTerms('')).toEqual([])
    expect(searchTerms('   ')).toEqual([])
  })
})

describe('fold', () => {
  it('drops diacritics and case, đ as d', () => {
    expect(fold('Giao Diện')).toBe('giao dien')
    expect(fold('Đồng bộ')).toBe('dong bo')
  })

  it('keeps what has no diacritics', () => {
    expect(fold('node_modules 2')).toBe('node_modules 2')
  })
})
