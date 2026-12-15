import { javascript } from '@codemirror/lang-javascript'
import { EditorSelection, EditorState } from '@codemirror/state'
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
  })
})

describe('goToDefinition', () => {
  it('Ctrl+click on a name gives the text and its offset, the cursor left where it was', () => {
    const { view, onDefinition } = setup()
    const e = mouse(view, 'mousedown', at(valueUse + 1), { ctrlKey: true })
    expect(e.defaultPrevented).toBe(true)
    expect(onDefinition).toHaveBeenCalledWith(TEXT, valueUse, {
      x: at(valueUse + 1),
      y: 5,
    })
    expect(view.state.selection.ranges).toHaveLength(1)
    expect(view.state.selection.main.head).toBe(3)
  })

  it('leaves any other click to the editor', () => {
    const { view, onDefinition } = setup()
    // No modifier, or another one with it
    mouse(view, 'mousedown', at(valueUse + 1))
    mouse(view, 'mousedown', at(valueUse + 1), {
      ctrlKey: true,
      shiftKey: true,
    })
    mouse(view, 'mousedown', at(valueUse + 1), { ctrlKey: true, altKey: true })
    // Not the main button, not a name
    mouse(view, 'mousedown', at(valueUse + 1), { ctrlKey: true, button: 1 })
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
