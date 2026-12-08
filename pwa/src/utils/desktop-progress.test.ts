import { describe, expect, it, vi } from 'vitest'
import { onDesktopProgress, PROGRESS_EVENT } from './desktop-progress'

const send = (detail: unknown) =>
  window.dispatchEvent(new CustomEvent(PROGRESS_EVENT, { detail }))

describe('onDesktopProgress', () => {
  it('passes the known phases and the end, nothing else', () => {
    const cb = vi.fn()
    const stop = onDesktopProgress(cb)
    send('web-checking')
    send('web-restarting')
    send('')
    send('something else')
    send(42)
    expect(cb.mock.calls).toEqual([
      ['web-checking'],
      ['web-restarting'],
      [null],
    ])
    stop()
    send('web-checking')
    expect(cb).toHaveBeenCalledTimes(3)
  })
})
