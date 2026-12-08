import { describe, expect, it } from 'vitest'
import {
  imageSegments,
  imageToken,
  imageTokensIn,
  insertImageToken,
  messageWithImages,
  removeImageToken,
  withImageTokens,
  withoutImageTokens,
} from './chat-image-tokens'

describe('insertImageToken', () => {
  it.each([
    ['', 0, 0, '[Image #1]', 10],
    ['ab', 2, 2, 'ab [Image #1]', 13],
    ['ab ', 3, 3, 'ab [Image #1]', 13],
    ['ab', 0, 0, '[Image #1] ab', 11],
    ['a b', 2, 2, 'a [Image #1] b', 13],
    ['ab', 1, 1, 'a [Image #1] b', 13],
    ['a XX b', 2, 4, 'a [Image #1] b', 12],
  ])('%j at %i-%i', (text, start, end, want, caret) => {
    expect(insertImageToken(text, start, end, 1)).toEqual({
      text: want,
      caret,
    })
  })
})

describe('removeImageToken', () => {
  it.each([
    ['a [Image #2] b', 'a b'],
    ['[Image #2] b', 'b'],
    ['a [Image #2]', 'a'],
    ['a[Image #2]b', 'ab'],
    ['a [Image #3] b', 'a [Image #3] b'],
  ])('%j', (text, want) => {
    expect(removeImageToken(text, 2)).toBe(want)
  })
})

describe('imageTokensIn', () => {
  it('finds every token number', () => {
    expect(imageTokensIn(`x ${imageToken(1)} y [Image #12]`)).toEqual(
      new Set([1, 12]),
    )
    expect(imageTokensIn('no [Image #x] here')).toEqual(new Set())
  })
})

describe('withoutImageTokens', () => {
  it('puts a space for each token', () => {
    expect(withoutImageTokens('[Image #1] hi [Image #12]')).toBe('  hi  ')
  })
})

describe('messageWithImages', () => {
  it('cuts the tokens out and says where each image goes, in bytes', () => {
    expect(
      messageWithImages('ảnh [Image #2] và [Image #1]', [
        { n: 1, id: 'a' },
        { n: 2, id: 'b' },
      ]),
    ).toEqual({ text: 'ảnh  và ', ids: ['b', 'a'], at: [6, 11] })
  })

  it('leaves a token of no image, or a repeated one, as text', () => {
    expect(
      messageWithImages('[Image #9] x [Image #1] [Image #1]', [
        { n: 1, id: 'a' },
      ]),
    ).toEqual({ text: '[Image #9] x  [Image #1]', ids: ['a'], at: [13] })
  })

  it('puts an image without a token at the end', () => {
    expect(messageWithImages('hi', [{ n: 1, id: 'a' }])).toEqual({
      text: 'hi',
      ids: ['a'],
      at: [2],
    })
  })

  it('text without images is unchanged', () => {
    expect(messageWithImages('see [Image #1]', [])).toEqual({
      text: 'see [Image #1]',
      ids: [],
      at: [],
    })
  })
})

describe('imageSegments', () => {
  const has = (n: number) => n === 1 || n === 2
  it('puts each image where its token is, the whitespace beside it gone', () => {
    expect(imageSegments('[Image #2]\nlook at this', has)).toEqual([
      { kind: 'image', n: 2 },
      { kind: 'text', text: 'look at this' },
    ])
    expect(imageSegments('a [Image #1] b [Image #2]', has)).toEqual([
      { kind: 'text', text: 'a' },
      { kind: 'image', n: 1 },
      { kind: 'text', text: 'b' },
      { kind: 'image', n: 2 },
    ])
    expect(imageSegments('[Image #1] [Image #2]', has)).toEqual([
      { kind: 'image', n: 1 },
      { kind: 'image', n: 2 },
    ])
  })
  it('keeps a token of no image, or one said again, as text', () => {
    expect(imageSegments('[Image #3] [Image #1] x [Image #1]', has)).toEqual([
      { kind: 'text', text: '[Image #3]' },
      { kind: 'image', n: 1 },
      { kind: 'text', text: 'x [Image #1]' },
    ])
    expect(imageSegments('plain', has)).toEqual([
      { kind: 'text', text: 'plain' },
    ])
    expect(imageSegments('', has)).toEqual([])
  })
})

describe('withImageTokens', () => {
  it('undoes messageWithImages', () => {
    for (const text of [
      '[Image #1] hi [Image #2]',
      'hi [Image #2] [Image #1]',
      'à [Image #2] é [Image #1] ü',
    ]) {
      const m = messageWithImages(text, [
        { n: 1, id: 'a' },
        { n: 2, id: 'b' },
      ])
      const ns = m.ids.map((id) => (id === 'a' ? 1 : 2))
      const back = withImageTokens(
        m.text,
        ns.map((n, i) => ({ n, at: m.at[i] })),
      )
      expect(imageSegments(back, () => true)).toEqual(
        imageSegments(text, () => true),
      )
    }
  })
  it('an offset past the text goes at its end', () => {
    expect(withImageTokens('hi', [{ n: 1, at: 99 }])).toBe('hi [Image #1]')
  })
})
