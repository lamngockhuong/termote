import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { DefLocation } from '../utils/definition-find'
import { DefinitionPicker } from './definition-picker'

const loc = (path: string, line: number, verified = true): DefLocation => ({
  path,
  line,
  col: 0,
  text: `func run${line}()`,
  verified,
})
const locations = [
  loc('server/a.go', 3),
  loc('b.go', 9),
  loc('lib/c.go', 1, false),
]
const point = { x: 10, y: 10 }
const from = { scrollTop: 0 }

function setup(partial?: boolean) {
  const onPick = vi.fn()
  const onClose = vi.fn()
  const r = render(
    <DefinitionPicker
      view={{ kind: 'list', name: 'run', locations, point, from, partial }}
      onPick={onPick}
      onClose={onClose}
    />,
  )
  return { ...r, onPick, onClose, list: screen.getByRole('listbox') }
}

describe('DefinitionPicker', () => {
  afterEach(() => vi.restoreAllMocks())

  it('says under the list when the search stopped early', () => {
    setup(true)
    expect(screen.getByTestId('definition-partial')).toHaveTextContent(
      'Results were cut short; a definition may be missing',
    )
  })

  it('says nothing of the kind after a full search', () => {
    setup()
    expect(screen.queryByTestId('definition-partial')).toBeNull()
  })

  it('follows the pointer, and leaves other keys alone', () => {
    const { list, onPick } = setup()
    const options = screen.getAllByRole('option')
    fireEvent.pointerMove(options[2])
    expect(options[2]).toHaveAttribute('aria-selected', 'true')
    fireEvent.keyDown(list, { key: 'a' })
    expect(options[2]).toHaveAttribute('aria-selected', 'true')
    expect(onPick).not.toHaveBeenCalled()
  })

  it('is capped in height when the screen is short', () => {
    vi.spyOn(window, 'innerHeight', 'get').mockReturnValue(40)
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(200)
    const { list } = setup()
    expect(list.style.maxHeight).not.toBe('')
  })

  it('goes in the top layer where the browser has one, shown once', () => {
    const show = vi.fn()
    Object.defineProperty(HTMLElement.prototype, 'showPopover', {
      configurable: true,
      value: show,
    })
    const matches = HTMLElement.prototype.matches
    vi.spyOn(HTMLElement.prototype, 'matches').mockImplementation(function (
      this: HTMLElement,
      sel: string,
    ) {
      return sel === ':popover-open'
        ? show.mock.contexts.includes(this)
        : matches.call(this, sel)
    })
    try {
      const props = { onPick: vi.fn(), onClose: vi.fn() }
      const { rerender } = render(
        <DefinitionPicker view={{ kind: 'searching', point }} {...props} />,
      )
      expect(screen.getByTestId('definition-searching')).toHaveAttribute(
        'popover',
        'manual',
      )
      // The same element, from the search to the list (its point moved)
      rerender(
        <DefinitionPicker
          view={{ kind: 'searching', point: { x: 20, y: 20 } }}
          {...props}
        />,
      )
      expect(show).toHaveBeenCalledTimes(1)
      rerender(
        <DefinitionPicker
          view={{ kind: 'list', name: 'run', locations, point, from }}
          {...props}
        />,
      )
      // jsdom hides a popover it cannot show: found by its test id
      expect(screen.getByTestId('definition-picker')).toHaveAttribute(
        'popover',
        'manual',
      )
    } finally {
      delete (HTMLElement.prototype as Partial<HTMLElement>).showPopover
    }
  })

  it('lists every declaration with its place and line, the unchecked marked', () => {
    const { list } = setup()
    expect(list).toHaveAccessibleName('Definitions of run')
    const options = screen.getAllByRole('option')
    expect(options.map((o) => o.textContent)).toEqual([
      'server/a.go:3func run3()',
      'b.go:9func run9()',
      'lib/c.go:1not checkedfunc run1()',
    ])
    expect(screen.getByText('not checked')).toHaveAttribute(
      'title',
      'Found by the search, not read to check that it declares run',
    )
    expect(options[0]).toHaveAttribute('aria-selected', 'true')
    expect(list).toHaveFocus()
  })

  it('moves with the arrows, wraps, and picks with Enter', () => {
    const { list, onPick } = setup()
    const options = screen.getAllByRole('option')
    fireEvent.keyDown(list, { key: 'ArrowUp' })
    expect(list).toHaveAttribute('aria-activedescendant', options[2].id)
    fireEvent.keyDown(list, { key: 'ArrowDown' })
    fireEvent.keyDown(list, { key: 'ArrowDown' })
    expect(list).toHaveAttribute('aria-activedescendant', options[1].id)
    fireEvent.keyDown(list, { key: 'End' })
    fireEvent.keyDown(list, { key: 'Home' })
    fireEvent.keyDown(list, { key: 'Enter' })
    expect(onPick).toHaveBeenCalledWith(locations[0])
  })

  it('picks with a click', () => {
    const { onPick } = setup()
    fireEvent.click(screen.getAllByRole('option')[1])
    expect(onPick).toHaveBeenCalledWith(locations[1])
  })

  it('closes on Escape, a click elsewhere or a scroll, not on one inside', () => {
    const { list, onClose } = setup()
    fireEvent.pointerDown(list)
    fireEvent.scroll(list)
    expect(onClose).not.toHaveBeenCalled()
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledTimes(1)
    fireEvent.pointerDown(document.body)
    expect(onClose).toHaveBeenCalledTimes(2)
    fireEvent.scroll(document)
    expect(onClose).toHaveBeenCalledTimes(3)
  })

  it('gives the focus back on Escape and on a pick, not on a click elsewhere', () => {
    const editor = document.createElement('textarea')
    document.body.append(editor)
    const once = () => {
      editor.focus()
      const r = setup()
      expect(r.list).toHaveFocus()
      return r
    }
    let r = once()
    fireEvent.keyDown(r.list, { key: 'Escape' })
    expect(editor).toHaveFocus()
    r.unmount()
    r = once()
    fireEvent.keyDown(r.list, { key: 'Enter' })
    expect(r.onPick).toHaveBeenCalledWith(locations[0])
    expect(editor).toHaveFocus()
    r.unmount()
    r = once()
    fireEvent.pointerDown(document.body)
    expect(r.onClose).toHaveBeenCalled()
    expect(editor).not.toHaveFocus()
    r.unmount()
    editor.remove()
  })

  it('closes when the focus leaves it, not when it moves inside', () => {
    const { list, onClose } = setup()
    fireEvent.blur(list, { relatedTarget: screen.getAllByRole('option')[0] })
    expect(onClose).not.toHaveBeenCalled()
    fireEvent.blur(list, { relatedTarget: document.body })
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('says a search is going on', () => {
    render(
      <DefinitionPicker
        view={{ kind: 'searching', point }}
        onPick={vi.fn()}
        onClose={vi.fn()}
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'Looking for the definition…',
    )
  })

  it('opens inside a dialog the viewer is in', () => {
    const dialog = document.createElement('dialog')
    dialog.setAttribute('open', '')
    document.body.append(dialog)
    render(
      <DefinitionPicker
        view={{ kind: 'list', name: 'run', locations, point, from }}
        onPick={vi.fn()}
        onClose={vi.fn()}
      />,
      { container: dialog },
    )
    expect(dialog.contains(screen.getByRole('listbox'))).toBe(true)
    dialog.remove()
  })
})
