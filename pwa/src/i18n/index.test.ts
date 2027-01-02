import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  browserLanguages,
  detectLocale,
  LOCALES,
  resolveLanguage,
  resolveLocale,
} from '.'
import { offeredLocales } from './languages'

describe('detectLocale', () => {
  // The languages a later version may offer
  const offered = ['en', 'vi', 'zh-CN', 'ja']
  const first = (tag: string) => detectLocale([tag], offered)

  it.each(['zh', 'zh-CN', 'zh-SG', 'zh-Hans-HK', 'ZH-hans'])(
    'reads %s as Simplified Chinese',
    (tag) => expect(first(tag)).toBe('zh-CN'),
  )

  it.each(['zh-TW', 'zh-HK', 'zh-Hant', 'zh-Hant-CN'])(
    'never reads %s as Simplified Chinese',
    (tag) => expect(first(tag)).toBe('en'),
  )

  it('matches the language whatever its region', () => {
    expect(first('ja-JP')).toBe('ja')
    expect(first('vi-VN')).toBe('vi')
    expect(first('VI')).toBe('vi')
    expect(first('en-GB')).toBe('en')
  })

  it('is English for a tag that is not one, and for none', () => {
    expect(first('vi_VN')).toBe('en')
    expect(first('')).toBe('en')
    expect(detectLocale([], offered)).toBe('en')
  })

  it('takes the first language alone, among those offered', () => {
    expect(detectLocale(['en-US', 'vi'])).toBe('en')
    expect(detectLocale(['fr', 'vi'])).toBe('en')
    expect(detectLocale(['vi-VN', 'en'])).toBe('vi')
    expect(detectLocale(['ja'])).toBe('en')
  })
})

describe('offeredLocales', () => {
  it('adds the language a build previews', () => {
    expect(offeredLocales('vi', ['en'])).toEqual(['en', 'vi'])
  })

  it('is the list alone without one, and for one unknown or offered', () => {
    for (const preview of [undefined, '', 'xx', 'toString', 'vi'])
      expect(offeredLocales(preview, LOCALES)).toBe(LOCALES)
  })
})

describe('resolveLanguage', () => {
  it('keeps a known setting', () => {
    expect(resolveLanguage('vi')).toBe('vi')
    expect(resolveLanguage('en')).toBe('en')
    expect(resolveLanguage('auto')).toBe('auto')
  })

  it('reads anything else as auto', () => {
    expect(resolveLanguage('fr')).toBe('auto')
    expect(resolveLanguage(undefined)).toBe('auto')
  })
})

describe('resolveLocale', () => {
  it('auto follows the browser', () => {
    expect(resolveLocale('auto', ['vi-VN'])).toBe('vi')
    expect(resolveLocale('auto', ['en-US'])).toBe('en')
  })

  it('a picked language wins over the browser', () => {
    expect(resolveLocale('en', ['vi-VN'])).toBe('en')
    expect(resolveLocale('vi', ['en'])).toBe('vi')
  })
})

describe('browserLanguages', () => {
  afterEach(() => vi.restoreAllMocks())

  it('reads navigator.languages', () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['vi-VN', 'en'])
    expect(browserLanguages()).toEqual(['vi-VN', 'en'])
  })

  it('falls back to navigator.language', () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue([])
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('vi')
    expect(browserLanguages()).toEqual(['vi'])
  })

  it('is empty when the browser names none', () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(
      undefined as unknown as readonly string[],
    )
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('')
    expect(browserLanguages()).toEqual([])
  })
})
