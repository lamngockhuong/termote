// The editor's keys (components/code-editor.tsx), and the list the Usage
// Guide shows of them, made from the same KeyBinding arrays so a key
// CodeMirror adds in an update is listed (a test fails until it has a
// description). Imports CodeMirror: load it only where the editor is.

import {
  addCursorAbove,
  addCursorBelow,
  copyLineDown,
  copyLineUp,
  cursorCharLeft,
  cursorCharRight,
  cursorDocEnd,
  cursorDocStart,
  cursorGroupLeft,
  cursorGroupRight,
  cursorLineBoundaryBackward,
  cursorLineBoundaryForward,
  cursorLineBoundaryLeft,
  cursorLineBoundaryRight,
  cursorLineDown,
  cursorLineEnd,
  cursorLineStart,
  cursorLineUp,
  cursorMatchingBracket,
  cursorPageDown,
  cursorPageUp,
  cursorSyntaxLeft,
  cursorSyntaxRight,
  defaultKeymap,
  deleteCharBackward,
  deleteCharForward,
  deleteGroupBackward,
  deleteGroupForward,
  deleteLine,
  deleteLineBoundaryBackward,
  deleteLineBoundaryForward,
  deleteToLineEnd,
  historyKeymap,
  indentLess,
  indentMore,
  indentSelection,
  indentWithTab,
  insertBlankLine,
  insertNewlineAndIndent,
  moveLineDown,
  moveLineUp,
  redo,
  redoSelection,
  selectAll,
  selectCharLeft,
  selectCharRight,
  selectDocEnd,
  selectDocStart,
  selectGroupLeft,
  selectGroupRight,
  selectLine,
  selectLineBoundaryBackward,
  selectLineBoundaryForward,
  selectLineBoundaryLeft,
  selectLineBoundaryRight,
  selectLineDown,
  selectLineEnd,
  selectLineStart,
  selectLineUp,
  selectPageDown,
  selectPageUp,
  selectParentSyntax,
  selectSyntaxLeft,
  selectSyntaxRight,
  simplifySelection,
  splitLine,
  toggleBlockComment,
  toggleComment,
  toggleTabFocusMode,
  transposeChars,
  undo,
  undoSelection,
} from '@codemirror/commands'
import {
  closeSearchPanel,
  findNext,
  findPrevious,
  gotoLine,
  openSearchPanel,
  searchKeymap,
  selectNextOccurrence,
  selectSelectionMatches,
} from '@codemirror/search'
import type { Command, EditorView, KeyBinding } from '@codemirror/view'
import type { MessageKey } from '../i18n/messages/en'

// Ctrl+H opens the search panel with its replace field focused
export function openReplace(view: EditorView): boolean {
  openSearchPanel(view)
  view.dom.querySelector<HTMLInputElement>('.cm-search [name=replace]')?.focus()
  return true
}

// Termote's own keys, before CodeMirror's: the real Ctrl key on every
// system, so Cmd+G stays find next on macOS and Cmd+H hides the browser there
export const TERMOTE_EDITOR_KEYMAP: readonly KeyBinding[] = [
  { key: 'Ctrl-g', run: gotoLine, preventDefault: true },
  { key: 'Ctrl-h', run: openReplace, preventDefault: true },
  { mac: 'Mod-Alt-f', run: openReplace, preventDefault: true },
]

// CodeMirror's own keys, in the order the editor gives them
export const CODEMIRROR_KEYMAP: readonly KeyBinding[] = [
  ...searchKeymap,
  ...historyKeymap,
  ...defaultKeymap,
  indentWithTab,
]

// What each command a key runs does, as the key of its description
export const EDITOR_COMMAND_DESC = new Map<Command, MessageKey>([
  [openSearchPanel, 'help.editor.find'],
  [openReplace, 'help.editor.replace'],
  [findNext, 'help.editor.findNext'],
  [findPrevious, 'help.editor.findPrevious'],
  [closeSearchPanel, 'help.editor.closeFind'],
  [selectSelectionMatches, 'help.editor.selectMatches'],
  [gotoLine, 'help.editor.gotoLine'],
  [selectNextOccurrence, 'help.editor.selectNextOccurrence'],
  [undo, 'help.editor.undo'],
  [redo, 'help.editor.redo'],
  [undoSelection, 'help.editor.undoSelection'],
  [redoSelection, 'help.editor.redoSelection'],
  [cursorSyntaxLeft, 'help.editor.cursorSyntaxLeft'],
  [selectSyntaxLeft, 'help.editor.selectSyntaxLeft'],
  [cursorSyntaxRight, 'help.editor.cursorSyntaxRight'],
  [selectSyntaxRight, 'help.editor.selectSyntaxRight'],
  [moveLineUp, 'help.editor.moveLineUp'],
  [copyLineUp, 'help.editor.copyLineUp'],
  [moveLineDown, 'help.editor.moveLineDown'],
  [copyLineDown, 'help.editor.copyLineDown'],
  [addCursorAbove, 'help.editor.addCursorAbove'],
  [addCursorBelow, 'help.editor.addCursorBelow'],
  [simplifySelection, 'help.editor.simplifySelection'],
  [insertBlankLine, 'help.editor.insertBlankLine'],
  [selectLine, 'help.editor.selectLine'],
  [selectParentSyntax, 'help.editor.selectParentSyntax'],
  [indentLess, 'help.editor.indentLess'],
  [indentMore, 'help.editor.indentMore'],
  [indentSelection, 'help.editor.indentSelection'],
  [deleteLine, 'help.editor.deleteLine'],
  [cursorMatchingBracket, 'help.editor.cursorMatchingBracket'],
  [toggleComment, 'help.editor.toggleComment'],
  [toggleBlockComment, 'help.editor.toggleBlockComment'],
  [toggleTabFocusMode, 'help.editor.toggleTabFocusMode'],
  [cursorCharLeft, 'help.editor.cursorCharLeft'],
  [selectCharLeft, 'help.editor.selectCharLeft'],
  [cursorCharRight, 'help.editor.cursorCharRight'],
  [selectCharRight, 'help.editor.selectCharRight'],
  [cursorGroupLeft, 'help.editor.cursorGroupLeft'],
  [selectGroupLeft, 'help.editor.selectGroupLeft'],
  [cursorGroupRight, 'help.editor.cursorGroupRight'],
  [selectGroupRight, 'help.editor.selectGroupRight'],
  [cursorLineBoundaryLeft, 'help.editor.cursorLineBoundaryLeft'],
  [selectLineBoundaryLeft, 'help.editor.selectLineBoundaryLeft'],
  [cursorLineBoundaryRight, 'help.editor.cursorLineBoundaryRight'],
  [selectLineBoundaryRight, 'help.editor.selectLineBoundaryRight'],
  [cursorLineUp, 'help.editor.cursorLineUp'],
  [selectLineUp, 'help.editor.selectLineUp'],
  [cursorLineDown, 'help.editor.cursorLineDown'],
  [selectLineDown, 'help.editor.selectLineDown'],
  [cursorDocStart, 'help.editor.cursorDocStart'],
  [selectDocStart, 'help.editor.selectDocStart'],
  [cursorDocEnd, 'help.editor.cursorDocEnd'],
  [selectDocEnd, 'help.editor.selectDocEnd'],
  [cursorPageUp, 'help.editor.cursorPageUp'],
  [selectPageUp, 'help.editor.selectPageUp'],
  [cursorPageDown, 'help.editor.cursorPageDown'],
  [selectPageDown, 'help.editor.selectPageDown'],
  [cursorLineBoundaryBackward, 'help.editor.cursorLineBoundaryBackward'],
  [selectLineBoundaryBackward, 'help.editor.selectLineBoundaryBackward'],
  [cursorLineBoundaryForward, 'help.editor.cursorLineBoundaryForward'],
  [selectLineBoundaryForward, 'help.editor.selectLineBoundaryForward'],
  [cursorLineStart, 'help.editor.cursorLineStart'],
  [selectLineStart, 'help.editor.selectLineStart'],
  [cursorLineEnd, 'help.editor.cursorLineEnd'],
  [selectLineEnd, 'help.editor.selectLineEnd'],
  [insertNewlineAndIndent, 'help.editor.insertNewline'],
  [selectAll, 'help.editor.selectAll'],
  [deleteCharBackward, 'help.editor.deleteCharBackward'],
  [deleteCharForward, 'help.editor.deleteCharForward'],
  [deleteGroupBackward, 'help.editor.deleteGroupBackward'],
  [deleteGroupForward, 'help.editor.deleteGroupForward'],
  [deleteLineBoundaryBackward, 'help.editor.deleteLineBoundaryBackward'],
  [deleteLineBoundaryForward, 'help.editor.deleteLineBoundaryForward'],
  [deleteToLineEnd, 'help.editor.deleteToLineEnd'],
  [splitLine, 'help.editor.splitLine'],
  [transposeChars, 'help.editor.transposeChars'],
])

// The keys CodeMirror picks: a Mac's, Windows', Linux's, or (any other
// system) only the ones every system has
export type EditorPlatform = 'mac' | 'linux' | 'win' | 'key'

// This system, as CodeMirror tells it (a Mac as the app does)
export function editorPlatform(apple: boolean): EditorPlatform {
  if (apple) return 'mac'
  const platform = navigator.platform || ''
  if (/Win/.test(platform)) return 'win'
  if (/Linux|X11/.test(platform)) return 'linux'
  return 'key'
}

// CodeMirror's names of the modifiers, as a chord of utils/shortcuts.ts
// writes them (Mod is Cmd on a Mac and Ctrl elsewhere; Ctrl on a Mac is
// the real Control key)
function modifierOf(name: string, mac: boolean): string | undefined {
  switch (name) {
    case 'Mod':
      return 'Mod'
    case 'Cmd':
    case 'Meta':
      return mac ? 'Mod' : 'Meta'
    case 'Ctrl':
      return mac ? 'Ctrl' : 'Mod'
    case 'Alt':
    case 'Shift':
      return name
  }
}

// The KeyboardEvent.code name of a punctuation key CodeMirror names by its
// character
const CHAR_CODES: Record<string, string> = {
  '[': 'BracketLeft',
  ']': 'BracketRight',
  '\\': 'Backslash',
  '/': 'Slash',
}

// Keys CodeMirror and utils/shortcuts.ts name alike
const SAME_NAME =
  /^(Arrow(Left|Right|Up|Down)|Enter|Escape|Tab|Backspace|Delete|Home|End|PageUp|PageDown|F([1-9]|1[0-2]))$/

const ORDER = ['Mod', 'Ctrl', 'Meta', 'Alt', 'Shift']

// A CodeMirror key ("Shift-Mod-k", "Alt-A") as a chord of
// utils/shortcuts.ts ("Mod+Shift+K", "Alt+Shift+A"), or undefined for a
// name it does not know. A capital letter is typed with Shift.
export function chordOfKey(text: string, mac: boolean): string | undefined {
  const tokens = text.split('-')
  const name = tokens.pop() as string
  const mods = new Set<string>()
  for (const token of tokens) {
    const mod = modifierOf(token, mac)
    if (!mod) return
    mods.add(mod)
  }
  let key: string | undefined
  if (/^[a-z0-9]$/.test(name)) key = name.toUpperCase()
  else if (/^[A-Z]$/.test(name)) {
    key = name
    mods.add('Shift')
  } else if (SAME_NAME.test(name)) key = name
  else key = CHAR_CODES[name]
  if (!key) return
  return [...ORDER.filter((m) => mods.has(m)), key].join('+')
}

// The key a binding has on this platform, as CodeMirror picks it
function keyOn(b: KeyBinding, platform: EditorPlatform): string | undefined {
  return platform === 'key' ? b.key : (b[platform] ?? b.key)
}

export interface EditorShortcut {
  desc: MessageKey
  chords: string[]
}

// The keys of the editor on this platform, one row per thing they do, in
// the order of the keymaps: a CodeMirror key Termote's own key takes is
// left out. A key or a command not known is skipped (the tests list them).
export function editorShortcuts(
  platform: EditorPlatform,
  own: readonly KeyBinding[] = TERMOTE_EDITOR_KEYMAP,
  others: readonly KeyBinding[] = CODEMIRROR_KEYMAP,
): EditorShortcut[] {
  const mac = platform === 'mac'
  const rows = new Map<MessageKey, string[]>()
  const taken = new Set<string>()
  const add = (
    run: Command | undefined,
    chord: string | undefined,
    termote: boolean,
  ) => {
    const desc = run && EDITOR_COMMAND_DESC.get(run)
    if (!desc || !chord || (!termote && taken.has(chord))) return
    if (termote) taken.add(chord)
    const chords = rows.get(desc) ?? []
    if (!chords.includes(chord)) chords.push(chord)
    rows.set(desc, chords)
  }
  const list = (keymap: readonly KeyBinding[], termote: boolean) => {
    for (const b of keymap) {
      const text = keyOn(b, platform)
      if (!text) continue
      add(b.run, chordOfKey(text, mac), termote)
      if (b.shift) add(b.shift, chordOfKey(`Shift-${text}`, mac), termote)
    }
  }
  list(own, true)
  list(others, false)
  return [...rows].map(([desc, chords]) => ({ desc, chords }))
}
