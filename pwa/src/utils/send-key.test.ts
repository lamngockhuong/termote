import type { KeyboardEvent } from 'react'
import { describe, expect, it } from 'vitest'
import { isSendKey } from './send-key'

const press = (init: KeyboardEventInit) => {
  const nativeEvent = new window.KeyboardEvent('keydown', {
    key: 'Enter',
    keyCode: 13,
    ...init,
  })
  const { key, ctrlKey, metaKey, shiftKey, altKey } = nativeEvent
  return {
    key,
    ctrlKey,
    metaKey,
    shiftKey,
    altKey,
    nativeEvent,
  } as unknown as KeyboardEvent
}

describe('isSendKey', () => {
  it('Enter alone sends only when Enter sends', () => {
    expect(isSendKey(press({}), true)).toBe(true)
    expect(isSendKey(press({}), false)).toBe(false)
  })

  it('Ctrl/Cmd+Enter always sends', () => {
    for (const enterSends of [true, false]) {
      expect(isSendKey(press({ ctrlKey: true }), enterSends)).toBe(true)
      expect(isSendKey(press({ metaKey: true }), enterSends)).toBe(true)
    }
  })

  it('Shift+Enter, Alt+Enter and other keys never send', () => {
    expect(isSendKey(press({ shiftKey: true }), true)).toBe(false)
    expect(isSendKey(press({ altKey: true }), true)).toBe(false)
    expect(isSendKey(press({ key: 'a', keyCode: 65 }), true)).toBe(false)
  })

  it('an Enter of a composition does not send', () => {
    expect(isSendKey(press({ isComposing: true }), true)).toBe(false)
  })

  it('an Enter Safari fires after compositionend (keyCode 229) does not send', () => {
    const e = press({ isComposing: false, keyCode: 229 })
    expect(e.nativeEvent.isComposing).toBe(false)
    expect(isSendKey(e, true)).toBe(false)
  })
})
