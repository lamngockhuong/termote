import { render, screen } from '@testing-library/react'
import { useRef } from 'react'
import { describe, expect, it, vi } from 'vitest'
import type { RowHintMode } from '../hooks/use-row-hint'
import { describeFields, HintRow, placeRowHint, RowHint } from './row-hint'
import { Button } from './ui/button'
import { Switch } from './ui/switch'

const rect = (top: number, left: number, width: number, height: number) =>
  ({
    top,
    left,
    width,
    height,
    bottom: top + height,
    right: left + width,
    x: left,
    y: top,
    toJSON: () => ({}),
  }) as DOMRect

function Harness({
  mode,
  onLeaveView = () => {},
}: {
  mode: RowHintMode
  onLeaveView?: () => void
}) {
  const rowRef = useRef<HTMLDivElement>(null)
  return (
    <div ref={rowRef} data-testid="row">
      <span data-row-text="">Name</span>
      <RowHint id="hint" mode={mode} rowRef={rowRef} onLeaveView={onLeaveView}>
        What it does
      </RowHint>
    </div>
  )
}

describe('RowHint', () => {
  it('keeps the line for screen readers only while hidden', () => {
    render(<Harness mode="hidden" />)
    const line = document.getElementById('hint')
    expect(line).toHaveClass('sr-only')
    expect(line).toHaveTextContent('What it does')
    expect(document.querySelector('[data-row-hint-card]')).toBeNull()
  })

  it('shows it under the name inline, under the same id', () => {
    render(<Harness mode="inline" />)
    const line = document.getElementById('hint')
    expect(line?.tagName).toBe('P')
    expect(line).not.toHaveClass('sr-only')
    expect(line).toHaveTextContent('What it does')
  })

  it('floats a copy that takes no pointer and is not read twice', () => {
    render(<Harness mode="float" />)
    expect(document.getElementById('hint')).toHaveClass('sr-only')
    const card = document.querySelector<HTMLElement>('[data-row-hint-card]')
    expect(card).toHaveAttribute('aria-hidden', 'true')
    expect(card).toHaveClass('pointer-events-none', 'fixed')
    expect(card).toHaveTextContent('What it does')
  })

  it('places the card over the row, just above its name, from its rect', () => {
    const spy = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: HTMLElement) {
        return this.dataset.testid === 'row'
          ? rect(100, 10, 600, 56)
          : rect(110, 26, 80, 20)
      })
    const tall = vi
      .spyOn(HTMLElement.prototype, 'offsetHeight', 'get')
      .mockReturnValue(40)
    // A row is there before its card opens
    const { rerender } = render(<Harness mode="hidden" />)
    rerender(<Harness mode="float" />)
    const card = document.querySelector<HTMLElement>('[data-row-hint-card]')
    expect(card?.style.top).toBe('66px')
    expect(card?.style.left).toBe('26px')
    expect(card?.style.width).toBe('448px')
    spy.mockRestore()
    tall.mockRestore()
  })

  it('places the card from the row itself when it has no name marked', () => {
    const spy = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(() => rect(100, 10, 600, 56))
    function Bare({ mode }: { mode: RowHintMode }) {
      const rowRef = useRef<HTMLDivElement>(null)
      return (
        <div ref={rowRef}>
          <RowHint id="hint" mode={mode} rowRef={rowRef} onLeaveView={() => {}}>
            What it does
          </RowHint>
        </div>
      )
    }
    const { rerender } = render(<Bare mode="hidden" />)
    rerender(<Bare mode="float" />)
    const card = document.querySelector<HTMLElement>('[data-row-hint-card]')
    expect(card?.style.left).toBe('10px')
    spy.mockRestore()
  })

  it('closes when the row scrolls out of its scroller', () => {
    const onLeaveView = vi.fn()
    const spy = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: HTMLElement) {
        if (this.dataset.testid === 'scroller') return rect(0, 0, 800, 400)
        return this.dataset.testid === 'row'
          ? rect(500, 10, 600, 56)
          : rect(510, 26, 80, 20)
      })
    const at = (mode: RowHintMode) => (
      <div data-testid="scroller" style={{ overflowY: 'auto' }}>
        <Harness mode={mode} onLeaveView={onLeaveView} />
      </div>
    )
    const { rerender } = render(at('hidden'))
    rerender(at('float'))
    expect(onLeaveView).toHaveBeenCalled()
    spy.mockRestore()
  })
})

describe('placeRowHint', () => {
  const view = { width: 1280, height: 800, top: 60 }

  it('goes over the row, just above its name, as wide as the row from the name, at most 28rem', () => {
    expect(
      placeRowHint(
        rect(100, 10, 300, 56),
        rect(110, 26, 80, 20),
        108,
        40,
        view,
      ),
    ).toEqual({ top: 64, left: 26, width: 284 })
  })

  it('goes under the row when there is no room over it in the view that scrolls', () => {
    expect(
      placeRowHint(rect(70, 10, 600, 56), rect(80, 26, 80, 20), 78, 40, view),
    ).toEqual({ top: 130, left: 26, width: 448 })
  })

  it('counts from the window top when given no view top', () => {
    expect(
      placeRowHint(rect(50, 10, 600, 56), rect(60, 26, 80, 20), 58, 40, {
        width: 1280,
        height: 800,
      }).top,
    ).toBe(14)
  })

  it('never goes past the window on the right', () => {
    expect(
      placeRowHint(rect(100, 0, 400, 56), rect(110, 200, 80, 20), 108, 40, {
        width: 390,
        height: 844,
      }).width,
    ).toBe(186)
  })
})

describe('HintRow', () => {
  it('hides the hint, shows the note, and describes the switch inside', () => {
    render(
      <HintRow className="flex" title="Title" desc="What it does" note="Held">
        <Switch label="Title" checked onChange={vi.fn()} />
      </HintRow>,
    )
    expect(screen.getByText('Held')).not.toHaveClass('sr-only')
    expect(screen.getByRole('switch')).toHaveAccessibleDescription(
      'What it does',
    )
    expect(screen.getByText('What it does')).toHaveClass('sr-only')
  })

  it('gives a function the hint id, and none without a hint', () => {
    const { rerender } = render(
      <HintRow className="flex" title="Title" desc="What it does">
        {(id) => <input aria-label="field" aria-describedby={id} />}
      </HintRow>,
    )
    expect(screen.getByLabelText('field')).toHaveAccessibleDescription(
      'What it does',
    )
    rerender(
      <HintRow className="flex" title="Title">
        {(id) => <input aria-label="field" aria-describedby={id} />}
      </HintRow>,
    )
    expect(screen.getByLabelText('field')).not.toHaveAttribute(
      'aria-describedby',
    )
  })
})

describe('describeFields', () => {
  it('adds the id to a field given straight, next to its own', () => {
    render(
      <>
        <span id="hint">What it does</span>
        {describeFields(<input aria-label="i" />, 'hint')}
        {describeFields(<Button>b</Button>, 'hint')}
        {describeFields(
          <div>
            <input aria-label="deep" />
          </div>,
          'hint',
        )}
        {describeFields(<input aria-label="none" />, undefined)}
      </>,
    )
    expect(screen.getByLabelText('i')).toHaveAttribute(
      'aria-describedby',
      'hint',
    )
    expect(screen.getByRole('button', { name: 'b' })).toHaveAttribute(
      'aria-describedby',
      'hint',
    )
    // What is inside another element is left alone
    expect(screen.getByLabelText('deep')).not.toHaveAttribute(
      'aria-describedby',
    )
    expect(screen.getByLabelText('none')).not.toHaveAttribute(
      'aria-describedby',
    )
  })

  it('joins the id to one the field has', () => {
    render(
      <div>
        {describeFields(
          <select aria-label="s" aria-describedby="own" />,
          'hint',
        )}
      </div>,
    )
    expect(screen.getByLabelText('s')).toHaveAttribute(
      'aria-describedby',
      'own hint',
    )
  })
})
