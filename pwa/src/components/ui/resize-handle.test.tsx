import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { ResizeHandle } from './resize-handle'

const clamp = (w: number) => Math.min(Math.max(w, 100), 500)

function setup({
  edge = 'right' as 'left' | 'right',
  value = 200,
  max = 500,
} = {}) {
  const onCommit = vi.fn()
  const onReset = vi.fn()
  const onDraggingChange = vi.fn()
  const previews: (number | null)[] = []
  function Harness() {
    const [preview, setPreview] = useState<number | null>(null)
    return (
      <div style={{ width: preview ?? value }} data-testid="box">
        <ResizeHandle
          edge={edge}
          label="Resize list"
          value={preview ?? value}
          min={100}
          max={max}
          step={10}
          clamp={clamp}
          onPreview={(w) => {
            previews.push(w)
            setPreview(w)
          }}
          onCommit={onCommit}
          onReset={onReset}
          onDraggingChange={onDraggingChange}
        />
      </div>
    )
  }
  const view = render(<Harness />)
  return { ...view, onCommit, onReset, onDraggingChange, previews }
}

const handle = () => screen.getByRole('separator', { name: 'Resize list' })

describe('ResizeHandle', () => {
  it('is a focusable vertical separator with its values', () => {
    setup()
    expect(handle()).toHaveAttribute('aria-orientation', 'vertical')
    expect(handle()).toHaveAttribute('aria-valuenow', '200')
    expect(handle()).toHaveAttribute('aria-valuemin', '100')
    expect(handle()).toHaveAttribute('aria-valuemax', '500')
    expect(handle()).toHaveAttribute('tabindex', '0')
  })

  it('has no maximum while the row is not measured', () => {
    const { onCommit } = setup({ max: Number.POSITIVE_INFINITY })
    expect(handle()).not.toHaveAttribute('aria-valuemax')
    fireEvent.keyDown(handle(), { key: 'End' })
    expect(onCommit).not.toHaveBeenCalled()
  })

  it('on the right edge, moving right widens, and saves once on release', () => {
    const { onCommit, onDraggingChange, previews } = setup()
    const capture = vi.fn()
    handle().setPointerCapture = capture
    fireEvent.pointerDown(handle(), { button: 0, clientX: 300, pointerId: 2 })
    expect(capture).toHaveBeenCalledWith(2)
    expect(onDraggingChange).toHaveBeenLastCalledWith(true)
    fireEvent.pointerMove(handle(), { clientX: 350 })
    expect(screen.getByTestId('box')).toHaveStyle({ width: '250px' })
    // Within the limits
    fireEvent.pointerMove(handle(), { clientX: 1000 })
    expect(screen.getByTestId('box')).toHaveStyle({ width: '500px' })
    fireEvent.pointerMove(handle(), { clientX: 320 })
    expect(onCommit).not.toHaveBeenCalled()
    fireEvent.pointerUp(handle())
    expect(onCommit).toHaveBeenCalledTimes(1)
    expect(onCommit).toHaveBeenCalledWith(220)
    expect(previews.at(-1)).toBeNull()
    expect(onDraggingChange).toHaveBeenLastCalledWith(false)
    fireEvent.lostPointerCapture(handle())
    expect(onDraggingChange).toHaveBeenCalledTimes(2)
  })

  it('on the left edge, moving left widens', () => {
    const { onCommit } = setup({ edge: 'left' })
    fireEvent.pointerDown(handle(), { button: 0, clientX: 300 })
    fireEvent.pointerMove(handle(), { clientX: 250 })
    fireEvent.pointerUp(handle())
    expect(onCommit).toHaveBeenCalledWith(250)
  })

  it('a drag back to where it started saves nothing', () => {
    const { onCommit } = setup()
    fireEvent.pointerDown(handle(), { button: 0, clientX: 300 })
    fireEvent.pointerMove(handle(), { clientX: 360 })
    fireEvent.pointerMove(handle(), { clientX: 300 })
    fireEvent.pointerCancel(handle())
    expect(onCommit).not.toHaveBeenCalled()
  })

  it('ignores a button other than the main one', () => {
    const { onDraggingChange } = setup()
    fireEvent.pointerDown(handle(), { button: 2, clientX: 300 })
    fireEvent.pointerMove(handle(), { clientX: 400 })
    expect(onDraggingChange).not.toHaveBeenCalled()
  })

  it('steps with the arrow keys in the direction of its edge', () => {
    const right = setup()
    fireEvent.keyDown(handle(), { key: 'ArrowRight' })
    expect(right.onCommit).toHaveBeenLastCalledWith(210)
    fireEvent.keyDown(handle(), { key: 'ArrowLeft' })
    expect(right.onCommit).toHaveBeenLastCalledWith(190)
    right.unmount()
    const left = setup({ edge: 'left' })
    fireEvent.keyDown(handle(), { key: 'ArrowLeft' })
    expect(left.onCommit).toHaveBeenLastCalledWith(210)
    fireEvent.keyDown(handle(), { key: 'ArrowRight' })
    expect(left.onCommit).toHaveBeenLastCalledWith(190)
  })

  it('goes to the limits with Home and End, nothing past them', () => {
    const { onCommit, unmount } = setup()
    fireEvent.keyDown(handle(), { key: 'Home' })
    expect(onCommit).toHaveBeenLastCalledWith(100)
    fireEvent.keyDown(handle(), { key: 'End' })
    expect(onCommit).toHaveBeenLastCalledWith(500)
    fireEvent.keyDown(handle(), { key: 'a' })
    expect(onCommit).toHaveBeenCalledTimes(2)
    unmount()
    const atMax = setup({ value: 500 })
    fireEvent.keyDown(handle(), { key: 'ArrowRight' })
    expect(atMax.onCommit).not.toHaveBeenCalled()
  })

  it('resets on a double-click', () => {
    const { onReset } = setup()
    fireEvent.doubleClick(handle())
    expect(onReset).toHaveBeenCalledTimes(1)
  })

  it('ends a drag an unmount cuts short', () => {
    const { onDraggingChange, unmount, previews } = setup()
    fireEvent.pointerDown(handle(), { button: 0, clientX: 300 })
    unmount()
    expect(onDraggingChange).toHaveBeenLastCalledWith(false)
    expect(previews.at(-1)).toBeNull()
  })
})
