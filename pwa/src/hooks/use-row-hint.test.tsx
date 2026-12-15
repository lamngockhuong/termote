import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  closeOpenRowHint,
  describedBy,
  ROW_HINT_FOLLOW_MS,
  ROW_HINT_REST_MS,
  useRowHint,
} from './use-row-hint'

function Row({
  name,
  hasHint = true,
  forceInline = false,
  plainName = false,
}: {
  name: string
  hasHint?: boolean
  forceInline?: boolean
  // The name as text, not as the label of the field
  plainName?: boolean
}) {
  const { rowRef, rowEvents, mode, close } = useRowHint({
    hasHint,
    forceInline,
  })
  return (
    <>
      <div ref={rowRef} data-testid={name} data-mode={mode} {...rowEvents}>
        <div data-row-text="">
          {plainName ? (
            <p>{name} title</p>
          ) : (
            <label htmlFor={`${name}-field`}>{name} title</label>
          )}
        </div>
        <input id={`${name}-field`} aria-label={`${name} field`} />
        <button type="button">{name} button</button>
      </div>
      {/* What RowHint calls when the row scrolls out of view */}
      <button type="button" onClick={close}>
        {name} close
      </button>
    </>
  )
}

const mode = (name: string) => screen.getByTestId(name).dataset.mode

const tab = () => fireEvent.keyDown(document, { key: 'Tab' })

describe('useRowHint', () => {
  // Each test's clock starts past when the last one closed a card: no
  // test takes the next row's quick open by chance
  let clock = Date.now()
  beforeEach(() => {
    clock += 60_000
    vi.useFakeTimers({ now: clock })
  })
  afterEach(() => {
    act(() => {
      closeOpenRowHint()
    })
    // The next test starts with no card closed just now
    act(() => vi.advanceTimersByTime(ROW_HINT_FOLLOW_MS + 1))
    vi.useRealTimers()
  })

  it('opens the card after the mouse rests on the row, closes it on leave', () => {
    render(<Row name="a" />)
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS - 1))
    expect(mode('a')).toBe('hidden')
    act(() => vi.advanceTimersByTime(1))
    expect(mode('a')).toBe('float')
    fireEvent.pointerLeave(screen.getByTestId('a'), { pointerType: 'mouse' })
    expect(mode('a')).toBe('hidden')
  })

  it('opens the next row at once right after one closed', () => {
    render(
      <>
        <Row name="a" />
        <Row name="b" />
      </>,
    )
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    fireEvent.pointerLeave(screen.getByTestId('a'), { pointerType: 'mouse' })
    fireEvent.pointerEnter(screen.getByTestId('b'), { pointerType: 'mouse' })
    expect(mode('b')).toBe('float')
    fireEvent.pointerLeave(screen.getByTestId('b'), { pointerType: 'mouse' })
    // Long after, the rest again
    act(() => vi.advanceTimersByTime(ROW_HINT_FOLLOW_MS + 1))
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    expect(mode('a')).toBe('hidden')
  })

  it('opens the next row at once when the leave and the enter render together', () => {
    // A browser batches the pointer leaving a row and entering the next into
    // one render: the card that closes has not run its cleanup yet
    render(
      <>
        <Row name="a" />
        <Row name="b" />
      </>,
    )
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('a')).toBe('float')
    act(() => {
      fireEvent.pointerLeave(screen.getByTestId('a'), { pointerType: 'mouse' })
      fireEvent.pointerEnter(screen.getByTestId('b'), { pointerType: 'mouse' })
    })
    expect(mode('a')).toBe('hidden')
    expect(mode('b')).toBe('float')
  })

  it('keeps one open at a time', () => {
    render(
      <>
        <Row name="a" />
        <Row name="b" />
      </>,
    )
    tab()
    fireEvent.focus(screen.getByLabelText('a field'))
    expect(mode('a')).toBe('float')
    fireEvent.pointerEnter(screen.getByTestId('b'), { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('b')).toBe('float')
    expect(mode('a')).toBe('hidden')
  })

  it('does not open for a touch resting on the row, and a press cancels the rest', () => {
    render(<Row name="a" />)
    const row = screen.getByTestId('a')
    fireEvent.pointerEnter(row, { pointerType: 'touch' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('a')).toBe('hidden')
    fireEvent.pointerEnter(row, { pointerType: 'mouse' })
    fireEvent.pointerDown(row, { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('a')).toBe('hidden')
  })

  it('opens on focus moved in with Tab, not with a click, and closes on blur out', () => {
    render(
      <>
        <Row name="a" />
        <button type="button">outside</button>
      </>,
    )
    const field = screen.getByLabelText('a field')
    fireEvent.pointerDown(field, { pointerType: 'mouse' })
    fireEvent.focus(field)
    expect(mode('a')).toBe('hidden')
    fireEvent.blur(field)
    tab()
    fireEvent.focus(field)
    expect(mode('a')).toBe('float')
    // Moving inside the row keeps it
    fireEvent.blur(field, { relatedTarget: screen.getByText('a button') })
    expect(mode('a')).toBe('float')
    fireEvent.blur(field, { relatedTarget: screen.getByText('outside') })
    expect(mode('a')).toBe('hidden')
  })

  it('closes on typing, and focus in the same row does not open it again', () => {
    render(<Row name="a" />)
    const field = screen.getByLabelText('a field')
    tab()
    fireEvent.focus(field)
    fireEvent.input(field, { target: { value: 'x' } })
    expect(mode('a')).toBe('hidden')
    tab()
    fireEvent.focus(screen.getByText('a button'))
    expect(mode('a')).toBe('hidden')
  })

  it('closeOpenRowHint closes the one open and says whether there was one', () => {
    render(<Row name="a" />)
    let closed = false
    act(() => {
      closed = closeOpenRowHint()
    })
    expect(closed).toBe(false)
    tab()
    fireEvent.focus(screen.getByLabelText('a field'))
    act(() => {
      closed = closeOpenRowHint()
    })
    expect(closed).toBe(true)
    expect(mode('a')).toBe('hidden')
    // Moving on inside the row leaves it closed
    tab()
    fireEvent.focus(screen.getByText('a button'))
    expect(mode('a')).toBe('hidden')
  })

  it('toggles inline with a tap on the name, not on a control, nor with a mouse', () => {
    render(<Row name="a" />)
    const title = screen.getByText('a title')
    fireEvent.pointerDown(title, { pointerType: 'touch' })
    const open = fireEvent.click(title)
    expect(mode('a')).toBe('inline')
    // The label does not focus its field
    expect(open).toBe(false)
    fireEvent.pointerDown(title, { pointerType: 'touch' })
    fireEvent.click(title)
    expect(mode('a')).toBe('hidden')

    const button = screen.getByText('a button')
    fireEvent.pointerDown(button, { pointerType: 'touch' })
    fireEvent.click(button)
    expect(mode('a')).toBe('hidden')

    fireEvent.pointerDown(title, { pointerType: 'mouse' })
    fireEvent.click(title)
    expect(mode('a')).toBe('hidden')
  })

  it('takes a tap on the name inside a dialog that has a tabindex', () => {
    render(
      <div tabIndex={-1}>
        <Row name="a" />
      </div>,
    )
    const title = screen.getByText('a title')
    fireEvent.pointerDown(title, { pointerType: 'touch' })
    fireEvent.click(title)
    expect(mode('a')).toBe('inline')
  })

  it('Escape closes a tapped line too', () => {
    render(<Row name="a" />)
    const title = screen.getByText('a title')
    fireEvent.pointerDown(title, { pointerType: 'touch' })
    fireEvent.click(title)
    act(() => {
      expect(closeOpenRowHint()).toBe(true)
    })
    expect(mode('a')).toBe('hidden')
  })

  it('shows the line inline while forced, without hovering', () => {
    const { rerender } = render(<Row name="a" forceInline />)
    expect(mode('a')).toBe('inline')
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('a')).toBe('inline')
    rerender(<Row name="a" />)
    expect(mode('a')).toBe('hidden')
  })

  it('forgets what was open when the line goes away', () => {
    const { rerender } = render(<Row name="a" />)
    tab()
    fireEvent.focus(screen.getByLabelText('a field'))
    expect(mode('a')).toBe('float')
    rerender(<Row name="a" hasHint={false} />)
    expect(mode('a')).toBe('hidden')
    rerender(<Row name="a" />)
    expect(mode('a')).toBe('hidden')
    let closed = true
    act(() => {
      closed = closeOpenRowHint()
    })
    expect(closed).toBe(false)
  })

  it('closes with the close it returns, which does nothing while idle', () => {
    const { rerender } = render(<Row name="a" />)
    tab()
    fireEvent.focus(screen.getByLabelText('a field'))
    expect(mode('a')).toBe('float')
    fireEvent.click(screen.getByText('a close'))
    expect(mode('a')).toBe('hidden')
    rerender(<Row name="a" forceInline />)
    fireEvent.click(screen.getByText('a close'))
    expect(mode('a')).toBe('inline')
  })

  it('closes a card opened by the mouse on a press', () => {
    render(<Row name="a" />)
    const row = screen.getByTestId('a')
    fireEvent.pointerEnter(row, { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('a')).toBe('float')
    fireEvent.pointerDown(row, { pointerType: 'mouse' })
    expect(mode('a')).toBe('hidden')
  })

  it('keeps a card opened by Tab when the mouse comes and goes', () => {
    render(<Row name="a" />)
    tab()
    fireEvent.focus(screen.getByLabelText('a field'))
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('a')).toBe('float')
    fireEvent.pointerLeave(screen.getByTestId('a'), { pointerType: 'mouse' })
    expect(mode('a')).toBe('float')
  })

  it('does not open over a row that opened while the mouse rested', () => {
    render(
      <>
        <Row name="a" />
        <Row name="b" />
      </>,
    )
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    tab()
    fireEvent.focus(screen.getByLabelText('b field'))
    expect(mode('b')).toBe('float')
    act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS))
    expect(mode('a')).toBe('hidden')
    expect(mode('b')).toBe('float')
  })

  it('takes typing with nothing open as it is', () => {
    render(<Row name="a" />)
    fireEvent.input(screen.getByLabelText('a field'), {
      target: { value: 'x' },
    })
    expect(mode('a')).toBe('hidden')
    // Not dismissed: Tab in opens it
    tab()
    fireEvent.focus(screen.getByLabelText('a field'))
    expect(mode('a')).toBe('float')
  })

  it('lets a tap on a name that is no label go through', () => {
    render(<Row name="a" plainName />)
    const title = screen.getByText('a title')
    fireEvent.pointerDown(title, { pointerType: 'touch' })
    expect(fireEvent.click(title)).toBe(true)
    expect(mode('a')).toBe('inline')
  })

  it('drops the rest timer on unmount', () => {
    const { unmount } = render(<Row name="a" />)
    fireEvent.pointerEnter(screen.getByTestId('a'), { pointerType: 'mouse' })
    unmount()
    expect(() =>
      act(() => vi.advanceTimersByTime(ROW_HINT_REST_MS)),
    ).not.toThrow()
  })
})

describe('describedBy', () => {
  it('joins the ids given', () => {
    expect(describedBy('a', undefined, 'b')).toBe('a b')
    expect(describedBy(undefined, undefined)).toBeUndefined()
  })
})
