import { describe, expect, it } from 'vitest'
import { historyKeyOf } from './history-keys'

const key = (over: Partial<Parameters<typeof historyKeyOf>[0]>) => ({
  key: '',
  code: '',
  altKey: false,
  ctrlKey: false,
  metaKey: false,
  shiftKey: false,
  ...over,
})

describe('historyKeyOf', () => {
  it('reads Alt+Left and Alt+Right off Apple platforms', () => {
    expect(historyKeyOf(key({ key: 'ArrowLeft', altKey: true }), false)).toBe(
      'back',
    )
    expect(historyKeyOf(key({ key: 'ArrowRight', altKey: true }), false)).toBe(
      'forward',
    )
    // Another modifier with it: something else (a selection by word)
    expect(
      historyKeyOf(
        key({ key: 'ArrowLeft', altKey: true, shiftKey: true }),
        false,
      ),
    ).toBeNull()
    expect(
      historyKeyOf(
        key({ key: 'ArrowLeft', altKey: true, ctrlKey: true }),
        false,
      ),
    ).toBeNull()
    expect(historyKeyOf(key({ key: 'ArrowLeft' }), false)).toBeNull()
    expect(
      historyKeyOf(key({ key: 'ArrowUp', altKey: true }), false),
    ).toBeNull()
    expect(
      historyKeyOf(key({ code: 'Minus', ctrlKey: true }), false),
    ).toBeNull()
  })

  it('reads Ctrl+- and Ctrl+Shift+- on macOS, never Option+Left', () => {
    expect(
      historyKeyOf(key({ code: 'Minus', key: '-', ctrlKey: true }), true),
    ).toBe('back')
    expect(
      historyKeyOf(
        key({ code: 'Minus', key: '_', ctrlKey: true, shiftKey: true }),
        true,
      ),
    ).toBe('forward')
    expect(historyKeyOf(key({ code: 'Minus', metaKey: true }), true)).toBeNull()
    expect(
      historyKeyOf(key({ key: 'ArrowLeft', altKey: true }), true),
    ).toBeNull()
  })
})
