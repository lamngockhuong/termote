import { syntaxTree } from '@codemirror/language'
import {
  type EditorState,
  type Extension,
  StateEffect,
  StateField,
} from '@codemirror/state'
import {
  Decoration,
  type DecorationSet,
  EditorView,
  ViewPlugin,
  type ViewUpdate,
} from '@codemirror/view'
import type { DefinitionClick, DefLang } from './definition-langs'
import { nameNodeAt } from './definition-local'
import { swallowMiddleClick } from './middle-click'

// Go to definition in the desktop editor: while Ctrl (Cmd on Apple
// platforms) is held, the name under the pointer is underlined; a click on
// it gives the editor's text and the offset to onDefinition, instead of
// placing the cursor, with Shift or the middle button for a new tab (whose
// paste of the primary selection is swallowed). A click anywhere else is the
// editor's as before.

export interface GoToDefinitionOptions {
  lang: DefLang
  // The modifier of a click that goes to a definition
  held: (e: { ctrlKey: boolean; metaKey: boolean }) => boolean
  // Where a click goes to a definition, if it does
  click: (e: MouseEvent) => DefinitionClick | null
  onDefinition: (
    text: string,
    pos: number,
    point: { x: number; y: number },
    newTab: boolean,
  ) => void
}

const underline = StateEffect.define<{ from: number; to: number } | null>()

const LINK = Decoration.mark({ class: 'cm-definition-link' })

const underlined = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(set, tr) {
    let next = tr.docChanged ? Decoration.none : set
    for (const e of tr.effects)
      if (e.is(underline))
        next = e.value
          ? Decoration.set([LINK.range(e.value.from, e.value.to)])
          : Decoration.none
    return next
  },
  provide: (f) => EditorView.decorations.from(f),
})

const theme = EditorView.baseTheme({
  '.cm-definition-link': { textDecoration: 'underline', cursor: 'pointer' },
})

// The name under a point of the screen: its range, when the point is on it
// (not past the end of its line)
export function nameAtPoint(
  view: EditorView,
  lang: DefLang,
  x: number,
  y: number,
): { from: number; to: number } | null {
  const pos = view.posAtCoords({ x, y })
  if (pos === null) return null
  const node = nameAt(view.state, lang, pos)
  if (!node) return null
  const start = view.coordsAtPos(node.from, 1)
  const end = view.coordsAtPos(node.to, -1)
  if (!start || !end) return null
  if (x < start.left || x > end.right || y < start.top || y > end.bottom)
    return null
  return node
}

function nameAt(state: EditorState, lang: DefLang, pos: number) {
  const node = nameNodeAt(syntaxTree(state), lang, pos, (a, b) =>
    state.sliceDoc(a, b),
  )
  return node ? { from: node.from, to: node.to } : null
}

export function goToDefinition(opts: GoToDefinitionOptions): Extension {
  return [
    underlined,
    theme,
    EditorView.domEventHandlers({
      mousedown(e, view) {
        const how = opts.click(e)
        if (!how) return false
        const name = nameAtPoint(view, opts.lang, e.clientX, e.clientY)
        if (!name) return false
        // The cursor stays where it was, no range is added
        e.preventDefault()
        if (e.button === 1) swallowMiddleClick()
        opts.onDefinition(
          view.state.doc.toString(),
          name.from,
          { x: e.clientX, y: e.clientY },
          how === 'newTab',
        )
        return true
      },
    }),
    hover(opts),
  ]
}

// The underline follows the pointer and the modifier: it goes when the key
// is let go, the window loses the focus or the pointer leaves the editor
function hover(opts: GoToDefinitionOptions): Extension {
  return ViewPlugin.fromClass(
    class {
      pointer: { x: number; y: number } | null = null
      shown: { from: number; to: number } | null = null
      constructor(readonly view: EditorView) {
        window.addEventListener('keydown', this.onKey)
        window.addEventListener('keyup', this.onKey)
        window.addEventListener('blur', this.onBlur)
      }
      // The underline goes with a change of the text (underlined)
      update(u: ViewUpdate) {
        if (u.docChanged) this.shown = null
      }
      onKey = (e: KeyboardEvent) => this.refresh(opts.held(e))
      onBlur = () => this.refresh(false)
      refresh(held: boolean) {
        const p = this.pointer
        const next =
          held && p ? nameAtPoint(this.view, opts.lang, p.x, p.y) : null
        const now = this.shown
        if (next?.from === now?.from && next?.to === now?.to) return
        this.shown = next
        this.view.dispatch({ effects: underline.of(next) })
      }
      destroy() {
        window.removeEventListener('keydown', this.onKey)
        window.removeEventListener('keyup', this.onKey)
        window.removeEventListener('blur', this.onBlur)
      }
    },
    {
      eventObservers: {
        mousemove(e) {
          this.pointer = { x: e.clientX, y: e.clientY }
          this.refresh(opts.held(e))
        },
        mouseleave() {
          this.pointer = null
          this.refresh(false)
        },
      },
    },
  )
}
