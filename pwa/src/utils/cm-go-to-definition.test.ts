import { javascript } from '@codemirror/lang-javascript'
import { EditorSelection, EditorState, StateEffect } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { goToDefinition, nameAtPoint } from './cm-go-to-definition'

const TEXT = 'const value = 1\nexport function f() { return value }\n'

let view: EditorView | undefined
afterEach(() => {
  view?.destroy()
  view = undefined
})

// An editor whose point (x, 0) is offset x of the text, each character 10px
// wide: jsdom lays nothing out
function setup() {
  const onDefinition = vi.fn()
  const v = new EditorView({
    parent: document.body,
    state: EditorState.create({
      doc: TEXT,
      selection: EditorSelection.single(3),
      extensions: [
        javascript({ typescript: true }),
        goToDefinition({
          lang: 'js',
          held: (e) => e.ctrlKey,
          click: (e) =>
            e.altKey
              ? null
              : e.button === 1
                ? 'newTab'
                : e.button === 0 && e.ctrlKey
                  ? e.shiftKey
                    ? 'newTab'
                    : 'here'
                  : null,
          onDefinition,
        }),
      ],
    }),
  })
  vi.spyOn(v, 'posAtCoords').mockImplementation(({ x }) =>
    Math.min(Math.floor(x / 10), v.state.doc.length),
  )
  vi.spyOn(v, 'coordsAtPos').mockImplementation((pos) => ({
    left: pos * 10,
    right: pos * 10,
    top: 0,
    bottom: 10,
  }))
  view = v
  return { view: v, onDefinition }
}

const at = (offset: number) => offset * 10 + 5
const valueUse = TEXT.lastIndexOf('value')

function mouse(
  v: EditorView,
  type: string,
  x: number,
  init: MouseEventInit = {},
) {
  const e = new MouseEvent(type, {
    bubbles: true,
    cancelable: true,
    button: 0,
    clientX: x,
    clientY: 5,
    ...init,
  })
  v.contentDOM.dispatchEvent(e)
  return e
}

const underlined = (v: EditorView) =>
  [...v.contentDOM.querySelectorAll('.cm-definition-link')].map(
    (el) => el.textContent,
  )

describe('nameAtPoint', () => {
  it('finds the name under the point, not a keyword nor the end of a line', () => {
    const { view } = setup()
    expect(nameAtPoint(view, 'js', at(valueUse + 2), 5)).toEqual({
      from: valueUse,
      to: valueUse + 5,
    })
    // const
    expect(nameAtPoint(view, 'js', at(1), 5)).toBeNull()
    // Past the line's end: the last name of the line is not under it
    expect(nameAtPoint(view, 'js', 10_000, 5)).toBeNull()
    // Below the name's line
    expect(nameAtPoint(view, 'js', at(valueUse + 2), 50)).toBeNull()
  })

  it('finds nothing off the text, nor where the name cannot be placed', () => {
    const { view } = setup()
    vi.mocked(view.posAtCoords).mockReturnValueOnce(null)
    expect(nameAtPoint(view, 'js', at(valueUse + 2), 5)).toBeNull()
    vi.mocked(view.coordsAtPos).mockReturnValueOnce(null)
    expect(nameAtPoint(view, 'js', at(valueUse + 2), 5)).toBeNull()
  })

  it('takes a component tag, not an HTML element', () => {
    const doc = 'const a = <div><Card /></div>\n'
    const v = new EditorView({
      parent: document.body,
      state: EditorState.create({
        doc,
        extensions: [javascript({ typescript: true, jsx: true })],
      }),
    })
    view = v
    vi.spyOn(v, 'posAtCoords').mockImplementation(({ x }) => Math.floor(x / 10))
    vi.spyOn(v, 'coordsAtPos').mockImplementation((pos) => ({
      left: pos * 10,
      right: pos * 10,
      top: 0,
      bottom: 10,
    }))
    const card = doc.indexOf('Card')
    expect(nameAtPoint(v, 'js', at(card + 1), 5)).toEqual({
      from: card,
      to: card + 4,
    })
    expect(nameAtPoint(v, 'js', at(doc.indexOf('div') + 1), 5)).toBeNull()
  })
})

describe('goToDefinition', () => {
  it('Ctrl+click on a name gives the text and its offset, the cursor left where it was', () => {
    const { view, onDefinition } = setup()
    const e = mouse(view, 'mousedown', at(valueUse + 1), { ctrlKey: true })
    expect(e.defaultPrevented).toBe(true)
    expect(onDefinition).toHaveBeenCalledWith(
      TEXT,
      valueUse,
      { x: at(valueUse + 1), y: 5 },
      false,
    )
    expect(view.state.selection.ranges).toHaveLength(1)
    expect(view.state.selection.main.head).toBe(3)
  })

  it('Ctrl+Shift+click opens it in a new tab', () => {
    const { view, onDefinition } = setup()
    const e = mouse(view, 'mousedown', at(valueUse + 1), {
      ctrlKey: true,
      shiftKey: true,
    })
    expect(e.defaultPrevented).toBe(true)
    expect(onDefinition).toHaveBeenCalledWith(
      TEXT,
      valueUse,
      { x: at(valueUse + 1), y: 5 },
      true,
    )
    // Shift+click did not extend the selection
    expect(view.state.selection.main.empty).toBe(true)
    expect(view.state.selection.main.head).toBe(3)
  })

  it('a middle click on a name opens it in a new tab, and pastes nothing', () => {
    vi.useFakeTimers()
    const { view, onDefinition } = setup()
    const down = mouse(view, 'mousedown', at(valueUse + 1), { button: 1 })
    expect(down.defaultPrevented).toBe(true)
    expect(onDefinition).toHaveBeenCalledWith(
      TEXT,
      valueUse,
      { x: at(valueUse + 1), y: 5 },
      true,
    )
    // The primary selection's paste (Linux) never reaches the editor
    expect(
      mouse(view, 'mouseup', at(valueUse + 1), { button: 1 }).defaultPrevented,
    ).toBe(true)
    const paste = new Event('paste', { bubbles: true, cancelable: true })
    view.contentDOM.dispatchEvent(paste)
    expect(paste.defaultPrevented).toBe(true)
    expect(view.state.doc.toString()).toBe(TEXT)
    mouse(view, 'auxclick', at(valueUse + 1), { button: 1 })
    vi.runAllTimers()
    vi.useRealTimers()
  })

  it("a middle click off a name is the editor's", () => {
    const { view, onDefinition } = setup()
    const down = mouse(view, 'mousedown', at(1), { button: 1 })
    expect(down.defaultPrevented).toBe(false)
    expect(onDefinition).not.toHaveBeenCalled()
    const up = mouse(view, 'mouseup', at(1), { button: 1 })
    expect(up.defaultPrevented).toBe(false)
  })

  it('leaves any other click to the editor', () => {
    const { view, onDefinition } = setup()
    // No modifier, or Alt with it (a cursor added)
    mouse(view, 'mousedown', at(valueUse + 1))
    mouse(view, 'mousedown', at(valueUse + 1), { shiftKey: true })
    mouse(view, 'mousedown', at(valueUse + 1), { ctrlKey: true, altKey: true })
    // The right button, not a name
    mouse(view, 'mousedown', at(valueUse + 1), { ctrlKey: true, button: 2 })
    mouse(view, 'mousedown', at(1), { ctrlKey: true })
    expect(onDefinition).not.toHaveBeenCalled()
  })

  it('underlines the name under the pointer while the key is held', () => {
    const { view } = setup()
    mouse(view, 'mousemove', at(valueUse + 1))
    expect(underlined(view)).toEqual([])
    window.dispatchEvent(new KeyboardEvent('keydown', { ctrlKey: true }))
    expect(underlined(view)).toEqual(['value'])
    // Let go: gone
    window.dispatchEvent(new KeyboardEvent('keyup', { ctrlKey: false }))
    expect(underlined(view)).toEqual([])
    mouse(view, 'mousemove', at(valueUse + 1), { ctrlKey: true })
    expect(underlined(view)).toEqual(['value'])
    // On a keyword: nothing
    mouse(view, 'mousemove', at(1), { ctrlKey: true })
    expect(underlined(view)).toEqual([])
    mouse(view, 'mousemove', at(valueUse + 1), { ctrlKey: true })
    // The pointer left, or the window lost the focus
    mouse(view, 'mouseleave', 0)
    expect(underlined(view)).toEqual([])
    mouse(view, 'mousemove', at(valueUse + 1), { ctrlKey: true })
    window.dispatchEvent(new Event('blur'))
    expect(underlined(view)).toEqual([])
  })

  it('drops the underline when the text changes, and its listeners with the editor', () => {
    const { view: v } = setup()
    mouse(v, 'mousemove', at(valueUse + 1), { ctrlKey: true })
    // Another extension's effect leaves it
    v.dispatch({ effects: StateEffect.define<null>().of(null) })
    expect(underlined(v)).toEqual(['value'])
    v.dispatch({ changes: { from: 0, insert: ' ' } })
    expect(underlined(v)).toEqual([])
    // Still held, the pointer still: the name of the new text again
    window.dispatchEvent(new KeyboardEvent('keydown', { ctrlKey: true }))
    expect(underlined(v)).toEqual(['value'])
    const remove = vi.spyOn(window, 'removeEventListener')
    v.destroy()
    view = undefined
    expect(remove.mock.calls.map((c) => c[0])).toEqual(
      expect.arrayContaining(['keydown', 'keyup', 'blur']),
    )
    remove.mockRestore()
  })
})
