import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { removeUiDebugProbe } from '../utils/ui-debug-measure'
import { timeLeft, UiDebugMark } from './ui-debug-mark'

describe('UiDebugMark', () => {
  afterEach(() => {
    vi.useRealTimers()
    removeUiDebugProbe()
    Reflect.deleteProperty(window, 'visualViewport')
  })

  it('formats the time left as h:mm, rounded up', () => {
    expect(timeLeft(2 * 3600_000)).toBe('2:00')
    expect(timeLeft(59_001)).toBe('0:01')
    expect(timeLeft(61 * 60_000)).toBe('1:01')
    expect(timeLeft(-5)).toBe('0:00')
  })

  it('shows the time left and keeps it current', () => {
    vi.useFakeTimers({ now: 0 })
    render(
      <UiDebugMark until={7200_000} onExtend={vi.fn()} onTurnOff={vi.fn()} />,
    )
    expect(screen.getByRole('button', { name: /2:00 left/ })).toHaveTextContent(
      'DBG 2:00',
    )
    act(() => vi.advanceTimersByTime(15 * 60_000))
    expect(
      screen.getByRole('button', { name: /1:45 left/ }),
    ).toBeInTheDocument()
  })

  it('shows 2:00 right after it is extended between two updates', () => {
    vi.useFakeTimers({ now: 0 })
    const { rerender } = render(
      <UiDebugMark until={7200_000} onExtend={vi.fn()} onTurnOff={vi.fn()} />,
    )
    // Extended 10 s later, before the next 15 s update
    act(() => vi.advanceTimersByTime(10_000))
    rerender(
      <UiDebugMark
        until={Date.now() + 7200_000}
        onExtend={vi.fn()}
        onTurnOff={vi.fn()}
      />,
    )
    expect(
      screen.getByRole('button', { name: /UI debug mode on/ }),
    ).toHaveTextContent('DBG 2:00')
  })

  it('extends, shows the numbers and turns off from its menu', () => {
    const vvListeners: Record<string, () => void> = {}
    Object.defineProperty(window, 'visualViewport', {
      configurable: true,
      value: {
        width: 390,
        height: 380,
        offsetTop: 0,
        pageTop: 0,
        addEventListener: (k: string, f: () => void) => {
          vvListeners[k] = f
        },
        removeEventListener: (k: string) => {
          delete vvListeners[k]
        },
      },
    })
    const onExtend = vi.fn()
    const onTurnOff = vi.fn()
    const { unmount } = render(
      <UiDebugMark
        until={Date.now() + 60_000}
        onExtend={onExtend}
        onTurnOff={onTurnOff}
      />,
    )
    const mark = screen.getByRole('button', { name: /UI debug mode on/ })
    expect(mark).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(mark)
    expect(mark).toHaveAttribute('aria-expanded', 'true')
    fireEvent.click(
      screen.getByRole('button', { name: 'Keep on for 2 hours from now' }),
    )
    expect(onExtend).toHaveBeenCalled()
    expect(mark).toHaveAttribute('aria-expanded', 'false')

    fireEvent.click(mark)
    fireEvent.click(screen.getByRole('button', { name: 'Show the numbers' }))
    expect(screen.getByTestId('ui-debug-panel')).toHaveTextContent('vvH=380')
    // It follows the viewport, a frame later
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      cb(0)
      return 1
    })
    ;(window.visualViewport as unknown as { height: number }).height = 300
    act(() => vvListeners.resize())
    expect(screen.getByTestId('ui-debug-panel')).toHaveTextContent('vvH=300')
    act(() => window.dispatchEvent(new Event('scroll')))

    fireEvent.click(mark)
    fireEvent.click(screen.getByRole('button', { name: 'Hide the numbers' }))
    expect(screen.queryByTestId('ui-debug-panel')).toBeNull()

    fireEvent.click(mark)
    fireEvent.click(
      screen.getByRole('button', { name: 'Turn UI debug mode off' }),
    )
    expect(onTurnOff).toHaveBeenCalled()
    unmount()
    expect(vvListeners).toEqual({})
  })

  it('draws the numbers without a visual viewport', () => {
    render(
      <UiDebugMark
        until={Date.now() + 60_000}
        onExtend={vi.fn()}
        onTurnOff={vi.fn()}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /UI debug mode on/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Show the numbers' }))
    expect(screen.getByTestId('ui-debug-panel')).toHaveTextContent('innerW=')
  })
})
