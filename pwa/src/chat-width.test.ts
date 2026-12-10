import { describe, expect, it } from 'vitest'
import {
  CHAT_WIDTH_PX,
  CHAT_WIDTHS,
  type ChatWidth,
  chatColumnClass,
  DEFAULT_CHAT_WIDTH,
  resolveChatWidth,
} from './chat-width'

describe('chat-width', () => {
  it('lists four widths with wide as the default', () => {
    expect(CHAT_WIDTHS).toEqual(['narrow', 'default', 'wide', 'full'])
    expect(DEFAULT_CHAT_WIDTH).toBe('wide')
  })

  it('keeps a known width and replaces anything else with wide', () => {
    expect(resolveChatWidth('narrow')).toBe('narrow')
    expect(resolveChatWidth('full')).toBe('full')
    for (const v of ['huge', '', null, undefined, 3, {}])
      expect(resolveChatWidth(v)).toBe('wide')
  })

  it('centers a column as wide as its px, and full keeps the whole view', () => {
    for (const w of ['narrow', 'default', 'wide'] as const) {
      expect(chatColumnClass(w)).toBe(
        `mx-auto w-full max-w-[${CHAT_WIDTH_PX[w]}px]`,
      )
    }
    expect(CHAT_WIDTH_PX).toEqual({ narrow: 640, default: 768, wide: 960 })
    expect(chatColumnClass('full')).toBe('')
  })

  it('reads an unknown stored width as the default one', () => {
    expect(chatColumnClass('huge' as ChatWidth)).toBe(chatColumnClass('wide'))
  })
})
