import { describe, expect, it } from 'vitest'
import { messageWithImages } from '../utils/chat-image-tokens'
import type { Outgoing } from '../utils/chat-outgoing'
import { sentRuns } from './chat-outgoing'

const sent = (text: string, images: Outgoing['images']): Outgoing => ({
  key: 1,
  text,
  after: '',
  state: 'sending',
  images,
})

describe('sentRuns', () => {
  it('puts each image where its token was in the box', () => {
    const m = messageWithImages('look [Image #1]\nand [Image #2] [Image #3]', [
      { n: 1, id: 'a' },
      { n: 2, id: 'b' },
      { n: 3, id: 'c' },
    ])
    const img = (n: number, id: string) => ({
      n,
      thumb: null,
      at: m.at[m.ids.indexOf(id)],
    })
    const runs = sentRuns(sent(m.text, [img(1, 'a'), img(2, 'b'), img(3, 'c')]))
    expect(
      runs.map((r) =>
        r.kind === 'text' ? r.text : r.images.map((i) => i.n).join(','),
      ),
    ).toEqual(['look', '1', 'and', '2,3'])
  })

  it('an image with no place goes after the text', () => {
    const runs = sentRuns(sent('hi', [{ n: 1, thumb: null }]))
    expect(runs).toEqual([
      { kind: 'text', text: 'hi' },
      { kind: 'images', images: [{ n: 1, thumb: null }] },
    ])
  })

  it('an image first and its text after', () => {
    const m = messageWithImages('[Image #1] hi', [{ n: 1, id: 'a' }])
    const runs = sentRuns(sent(m.text, [{ n: 1, thumb: null, at: m.at[0] }]))
    expect(runs.map((r) => r.kind)).toEqual(['images', 'text'])
  })
})
