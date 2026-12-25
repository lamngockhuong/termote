import { describe, expect, it } from 'vitest'
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { chatFindMatches, compileChatFind } from './chat-find'

const entry = (
  id: string,
  text: string,
  role: TranscriptEntry['role'] = 'assistant',
): TranscriptEntry => ({ id, role, parts: [{ kind: 'text', text }] })

const find = (
  entries: TranscriptEntry[],
  query: string,
  matchCase = false,
  replaced?: Map<number, TranscriptEntry | null>,
) => {
  const q = compileChatFind({ query, matchCase })
  return q ? chatFindMatches(entries, q, replaced).map((m) => m.id) : null
}

describe('chat find', () => {
  it('lists the messages that hold the words, newest first', () => {
    const list = [
      entry('a', 'fix the login'),
      entry('b', 'nothing'),
      entry('c', 'login, login again', 'user'),
    ]
    expect(find(list, 'login')).toEqual(['c', 'a'])
    // Asked again: the texts kept by entry
    expect(find(list, 'nothing')).toEqual(['b'])
  })

  it('finds nothing for blanks, and takes the words as typed', () => {
    expect(find([entry('a', 'x')], '  ')).toBeNull()
    expect(find([entry('a', 'a.b'), entry('b', 'axb')], 'a.b ')).toEqual(['a'])
  })

  it('ignores case unless asked, accented letters too', () => {
    const list = [entry('a', 'Đăng nhập LỖI')]
    expect(find(list, 'đăng nhập lỗi')).toEqual(['a'])
    expect(find(list, 'đăng nhập lỗi', true)).toEqual([])
    expect(find(list, 'Đăng nhập LỖI', true)).toEqual(['a'])
    // Typed as letters and marks apart
    expect(find(list, 'Đăng nhập LỖI'.normalize('NFD'))).toEqual(['a'])
  })

  it('finds words across the marks of Markdown and line ends', () => {
    const list = [
      entry('a', 'the **login** `form`\nis [broken](https://a.test/x)'),
    ]
    for (const words of ['the login form is broken', '**login**', 'a.test/x'])
      expect(find(list, words)).toEqual(['a'])
    // The reader's own words are shown as typed
    expect(find([entry('u', 'a *b* c', 'user')], 'a b c')).toEqual([])
  })

  it('keeps the characters that are no marks', () => {
    const list = [
      entry('a', 'Call `foo_bar` is **next**, snake_case _too_ and `a * b` ok'),
      entry('b', 'so 2 * 3 is ~~five~~ six, arr[0] of `odd'),
    ]
    for (const words of [
      'foo_bar is next',
      'next, snake_case too',
      'too and a * b ok',
    ])
      expect(find(list, words)).toEqual(['a'])
    for (const words of ['2 * 3 is five six', 'six, arr[0] of odd'])
      expect(find(list, words)).toEqual(['b'])
  })

  it('leaves out notes, summaries, thoughts and tool calls', () => {
    const list: TranscriptEntry[] = [
      entry('n', 'word', 'note'),
      entry('s', 'word', 'summary'),
      {
        id: 't',
        role: 'assistant',
        parts: [
          { kind: 'thinking', text: 'word' },
          { kind: 'tool', tool: 'Bash', input: 'word', result: 'word' },
        ],
      },
    ]
    expect(find(list, 'word')).toEqual([])
  })

  it('searches what the view draws in place of an entry', () => {
    const list = [entry('a', 'word'), entry('b', 'word'), entry('c', 'word')]
    const replaced = new Map([
      [1, null],
      [2, entry('c', 'other')],
    ])
    expect(find(list, 'word', false, replaced)).toEqual(['a'])
  })
})
