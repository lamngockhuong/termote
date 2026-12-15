import { afterEach, describe, expect, it, vi } from 'vitest'
import { swallowMiddleClick } from './middle-click'

const fire = (type: string, button = 1) => {
  const e =
    type === 'paste'
      ? new Event('paste', { bubbles: true, cancelable: true })
      : new MouseEvent(type, { bubbles: true, cancelable: true, button })
  document.body.dispatchEvent(e)
  return e
}

describe('swallowMiddleClick', () => {
  afterEach(() => vi.useRealTimers())

  it("prevents the middle button's mouseup, click and paste", () => {
    vi.useFakeTimers()
    const heard = vi.fn()
    document.body.addEventListener('paste', heard)
    swallowMiddleClick()
    expect(fire('mouseup').defaultPrevented).toBe(true)
    expect(fire('paste').defaultPrevented).toBe(true)
    expect(heard).not.toHaveBeenCalled()
    expect(fire('auxclick').defaultPrevented).toBe(true)
    vi.runAllTimers()
    document.body.removeEventListener('paste', heard)
  })

  it('leaves other buttons alone', () => {
    vi.useFakeTimers()
    swallowMiddleClick()
    expect(fire('mouseup', 0).defaultPrevented).toBe(false)
    expect(fire('auxclick', 2).defaultPrevented).toBe(false)
    vi.runAllTimers()
  })

  it('stops once the click is over', () => {
    vi.useFakeTimers()
    swallowMiddleClick()
    fire('auxclick')
    vi.advanceTimersByTime(0)
    expect(fire('paste').defaultPrevented).toBe(false)
    expect(fire('mouseup').defaultPrevented).toBe(false)
  })

  it('gives up after a second when the click never ends here', () => {
    vi.useFakeTimers()
    swallowMiddleClick()
    vi.advanceTimersByTime(999)
    expect(fire('paste').defaultPrevented).toBe(true)
    vi.advanceTimersByTime(1)
    expect(fire('paste').defaultPrevented).toBe(false)
  })
})
