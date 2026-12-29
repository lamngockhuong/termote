import { describe, expect, it } from 'vitest'
import {
  markAllUnsafe,
  markHidden,
  markHiddenLine,
  splitUnsafe,
  UNSAFE_CHARS,
  visibleUnsafe,
} from './unsafe-chars'

describe('UNSAFE_CHARS', () => {
  it.each([
    '\u0000',
    '\u0009',
    '\u000a',
    '\u001f',
    '\u007f',
    '\u0085',
    '\u061c',
    '\u009f',
    '\u200b',
    '\u200e',
    '\u200f',
    '\u202a',
    '\u202e',
    '\u2060',
    '\u2066',
    '\u2069',
    '\ufeff',
    '\u00ad',
    '\u115f',
    '\u1160',
    '\u180e',
    '\u2028',
    '\u2029',
    '\u2061',
    '\u2064',
    '\u3164',
    '\uffa0',
    '\ufff9',
    '\ufffb',
    '\u{e0000}',
    '\u{e0041}',
    '\u{e007f}',
  ])('matches %j', (c) => {
    expect(c.replace(UNSAFE_CHARS, '')).toBe('')
  })

  it('leaves ordinary text, joined emoji and joiners in scripts', () => {
    for (const text of [
      'abc é 😀 ✓',
      'e\u0301 a\u0323\u0302',
      '👩\u200d💻',
      'می\u200cخواهم',
    ]) {
      expect(text.replace(UNSAFE_CHARS, '')).toBe(text)
    }
  })
})

describe('the characters that only shape a letter', () => {
  it.each([
    '\u034f',
    '\u17b5',
    '\u180b',
    '\u180f',
    '\u206a',
    '\ufff0',
    '\u{1bca0}',
    '\u{1d173}',
    '\u{e0100}',
    '\u{e01ef}',
    '\u{e0fff}',
  ])('stay in a name, and are marked where text is checked: %j', (c) => {
    const at = `⟨U+${c.codePointAt(0)?.toString(16).toUpperCase().padStart(4, '0')}⟩`
    expect(`a${c}`.replace(UNSAFE_CHARS, '')).toBe(`a${c}`)
    expect(visibleUnsafe(`a${c}`)).toBe(`a${at}`)
    expect(markAllUnsafe(`a${c}`)).toBe(`a${at}`)
    expect(splitUnsafe(`a${c}`)).toEqual([{ text: 'a' }, { text: c, mark: at }])
  })
})

describe('visibleUnsafe', () => {
  it('shows bidi, zero-width and control characters', () => {
    expect(visibleUnsafe('\u202e0001')).toBe('⟨U+202E⟩0001')
    expect(visibleUnsafe('a\u200bb\ufeff')).toBe('a⟨U+200B⟩b⟨U+FEFF⟩')
    expect(visibleUnsafe('bell\u0007\u009b')).toBe('bell⟨U+0007⟩⟨U+009B⟩')
  })

  it('shows separators, fillers and tag characters, one mark per character', () => {
    expect(visibleUnsafe('a\u2029b\u00adc\u3164')).toBe(
      'a⟨U+2029⟩b⟨U+00AD⟩c⟨U+3164⟩',
    )
    expect(visibleUnsafe('ok\u{e0068}\u{e0069}')).toBe('ok⟨U+E0068⟩⟨U+E0069⟩')
  })

  it('keeps tabs, and draws line breaks on one line', () => {
    expect(visibleUnsafe('a\tb\nc\r\nd')).toBe('a\tb↵c↵d')
    expect(visibleUnsafe('lone\rcr')).toBe('lone⟨U+000D⟩cr')
  })

  it('keeps line breaks across lines, CRLF as one', () => {
    expect(visibleUnsafe('a\nb\r\nc\rd', true)).toBe('a\nb\nc⟨U+000D⟩d')
  })
})

describe('markAllUnsafe', () => {
  it('marks tabs and line breaks too, and leaves plain text', () => {
    expect(markAllUnsafe('a\tb\r\nc\u202ed')).toBe(
      'a⟨U+0009⟩b⟨U+000D⟩⟨U+000A⟩c⟨U+202E⟩d',
    )
    expect(markAllUnsafe('plain 👩\u200d💻')).toBe('plain 👩\u200d💻')
  })
})

describe('splitUnsafe', () => {
  it('cuts the text around each unsafe character, tab and newline kept', () => {
    expect(splitUnsafe('a\u202eb\tc\n\u200b\u200b')).toEqual([
      { text: 'a' },
      { text: '\u202e', mark: '⟨U+202E⟩' },
      { text: 'b\tc\n' },
      { text: '\u200b', mark: '⟨U+200B⟩' },
      { text: '\u200b', mark: '⟨U+200B⟩' },
    ])
    expect(splitUnsafe('plain')).toEqual([{ text: 'plain' }])
    expect(splitUnsafe('')).toEqual([])
  })
})

// The same cases as the server's TestHidesText
describe('markHiddenLine', () => {
  it('marks them on one line', () => {
    expect(markHiddenLine('a\ufe00\nb\u202e')).toBe('a⟨U+FE00⟩↵b⟨U+202E⟩')
    expect(markHiddenLine('/src/ứng dụng')).toBe('/src/ứng dụng')
  })
})

describe('markHidden', () => {
  it.each([
    '\u202e',
    '\u{e0041}',
    '\u{e0158}',
    '\u200b',
    '\u2028',
    '\u3164',
    '\ufe01',
    '\u034f',
    '\u17b4',
    '\u180b',
    '\u2065',
    '\ufff0',
    '\u{e0fff}',
    '\u0600',
    '\u{13430}',
  ])('marks and counts %j', (c) => {
    const at = `⟨U+${c.codePointAt(0)?.toString(16).toUpperCase().padStart(4, '0')}⟩`
    expect(markHidden(`a${c}b`)).toEqual({ text: `a${at}b`, count: 1 })
  })

  it('marks a joiner or a variation selector after another one', () => {
    expect(markHidden('a\u200d\u200cb').text).toBe('a\u200d⟨U+200C⟩b')
    expect(markHidden('a\ufe0f\ufe0fb').text).toBe('a\ufe0f⟨U+FE0F⟩b')
    expect(markHidden('a\u200d\ufe0f\u200cb')).toEqual({
      text: 'a\u200d⟨U+FE0F⟩\u200cb',
      count: 1,
    })
  })

  it('leaves ordinary text, emoji and joiners in scripts', () => {
    for (const text of [
      '',
      'Review {pr}\n\tđọc kỹ',
      'a\u0301b',
      '\u2764\ufe0f\u200d\u{1f525}',
      '👩\u200d💻',
      'می\u200cخواهم',
    ])
      expect(markHidden(text)).toEqual({ text, count: 0 })
  })
})
