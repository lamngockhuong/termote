import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import {
  FLING,
  type Offset,
  SWIPE_PX,
  swipeStyle,
  useSwipeDismiss,
} from './use-swipe-dismiss'

function Card({
  sideways,
  disabled,
  onSwipe,
  onTap,
}: {
  sideways: boolean
  disabled?: boolean
  onSwipe: (o: Offset) => void
  onTap?: (dragged: boolean) => void
}) {
  const { offset, handlers, wasDrag } = useSwipeDismiss({
    sideways,
    disabled,
    ignore: (t) => !!t.closest('[data-keep]'),
    onSwipe,
  })
  return (
    <div
      data-testid="card"
      data-held={offset ? `${offset.x},${offset.y}` : ''}
      {...handlers}
      onClick={() => onTap?.(wasDrag())}
    >
      <span data-keep>keep</span>
    </div>
  )
}

const press = (el: Element, x = 0, y = 0) =>
  fireEvent.pointerDown(el, { pointerId: 1, button: 0, clientX: x, clientY: y })
const move = (el: Element, x: number, y: number) =>
  fireEvent.pointerMove(el, { pointerId: 1, clientX: x, clientY: y })
const release = (el: Element, x: number, y: number) =>
  fireEvent.pointerUp(el, { pointerId: 1, clientX: x, clientY: y })

describe('useSwipeDismiss', () => {
  it('flings a long enough swipe up the way it went', () => {
    const onSwipe = vi.fn()
    render(<Card sideways={false} onSwipe={onSwipe} />)
    const card = screen.getByTestId('card')
    press(card)
    // Down is held at 0: it never covers what it sits above
    move(card, 0, 30)
    expect(card.dataset.held).toBe('0,0')
    move(card, 0, -SWIPE_PX)
    release(card, 0, -SWIPE_PX)
    expect(onSwipe).toHaveBeenCalledWith({ x: 0, y: -SWIPE_PX * FLING })
    expect(card.dataset.held).toBe('')
  })

  it('goes sideways only where allowed', () => {
    const onSwipe = vi.fn()
    const { rerender } = render(<Card sideways={false} onSwipe={onSwipe} />)
    const card = screen.getByTestId('card')
    press(card)
    release(card, 80, 0)
    expect(onSwipe).not.toHaveBeenCalled()
    rerender(<Card sideways onSwipe={onSwipe} />)
    press(card)
    release(card, 80, -10)
    expect(onSwipe).toHaveBeenCalledWith({ x: 80 * FLING, y: 0 })
  })

  it('springs back from a short swipe or a cancel', () => {
    const onSwipe = vi.fn()
    render(<Card sideways onSwipe={onSwipe} />)
    const card = screen.getByTestId('card')
    press(card)
    release(card, 0, -(SWIPE_PX - 1))
    press(card)
    fireEvent.pointerCancel(card, { pointerId: 1, clientX: 0, clientY: -200 })
    expect(onSwipe).not.toHaveBeenCalled()
  })

  it('tells a drag from a tap, once', () => {
    const onTap = vi.fn()
    render(<Card sideways={false} onSwipe={vi.fn()} onTap={onTap} />)
    const card = screen.getByTestId('card')
    press(card)
    move(card, 0, -10)
    release(card, 0, -10)
    fireEvent.click(card)
    fireEvent.click(card)
    expect(onTap.mock.calls).toEqual([[true], [false]])
    // A drag the browser cancelled leaves no drag for the next click (a key)
    press(card)
    move(card, 0, -10)
    fireEvent.pointerCancel(card, { pointerId: 1, clientX: 0, clientY: -10 })
    fireEvent.click(card)
    expect(onTap).toHaveBeenLastCalledWith(false)
    // A finger that barely moved still taps
    press(card)
    move(card, 2, -3)
    release(card, 2, -3)
    fireEvent.click(card)
    expect(onTap).toHaveBeenLastCalledWith(false)
  })

  it('ignores a press where told to, a second finger, or when disabled', () => {
    const onSwipe = vi.fn()
    const { rerender } = render(<Card sideways onSwipe={onSwipe} />)
    const card = screen.getByTestId('card')
    press(screen.getByText('keep'))
    expect(card.dataset.held).toBe('')
    fireEvent.pointerDown(card, { pointerId: 1, button: 2 })
    expect(card.dataset.held).toBe('')
    press(card)
    // Another finger's moves and release are not this drag's
    fireEvent.pointerUp(card, { pointerId: 2, clientX: 0, clientY: -200 })
    expect(onSwipe).not.toHaveBeenCalled()
    release(card, 0, 0)
    rerender(<Card sideways disabled onSwipe={onSwipe} />)
    press(card)
    expect(card.dataset.held).toBe('')
  })
})

describe('swipeStyle', () => {
  it('follows the finger, fading toward the threshold', () => {
    expect(swipeStyle(null, null)).toBeUndefined()
    expect(swipeStyle({ x: 0, y: -SWIPE_PX }, null)).toEqual({
      translate: `0px -${SWIPE_PX}px`,
      transition: 'none',
      opacity: 0.5,
    })
    // Flung: it moves on with its transition
    expect(swipeStyle(null, { x: 0, y: -120 })).toEqual({
      translate: '0px -120px',
      transition: undefined,
      opacity: undefined,
    })
  })
})
