import { history } from '@codemirror/commands'
import { search, searchPanelOpen } from '@codemirror/search'
import { EditorState } from '@codemirror/state'
import { EditorView, type KeyBinding } from '@codemirror/view'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { tFor } from '../i18n/i18n-context'
import {
  CODEMIRROR_KEYMAP,
  chordOfKey,
  EDITOR_COMMAND_DESC,
  type EditorPlatform,
  editorPlatform,
  editorShortcuts,
  openReplace,
  TERMOTE_EDITOR_KEYMAP,
} from './editor-shortcuts'
import { formatChord } from './shortcuts'

const PLATFORMS: EditorPlatform[] = ['mac', 'linux', 'win', 'key']
const KEYMAPS = [...TERMOTE_EDITOR_KEYMAP, ...CODEMIRROR_KEYMAP]

// The keys of one row, by its description
function keysOf(platform: EditorPlatform, desc: string): string[] | undefined {
  return editorShortcuts(platform).find((r) => r.desc === desc)?.chords
}

describe('the editor keymap', () => {
  // An update of CodeMirror that adds a command fails here until the
  // command has a description, instead of leaving it out of the guide
  it('describes every command a key of the editor runs', () => {
    const missing = KEYMAPS.flatMap((b) =>
      [b.run, b.shift].filter((run) => run && !EDITOR_COMMAND_DESC.has(run)),
    ).map((run) => run?.name || '(anonymous)')
    expect(missing).toEqual([])
  })

  it('reads every key of the editor, on every platform', () => {
    const unread: string[] = []
    for (const platform of PLATFORMS)
      for (const b of KEYMAPS) {
        const text = platform === 'key' ? b.key : (b[platform] ?? b.key)
        if (text && !chordOfKey(text, platform === 'mac'))
          unread.push(`${platform}: ${text}`)
      }
    expect(unread).toEqual([])
  })

  it('has every description in English and Vietnamese', () => {
    const en = tFor('en')
    const vi = tFor('vi')
    for (const desc of EDITOR_COMMAND_DESC.values()) {
      expect(en(desc)).not.toBe(desc)
      expect(vi(desc)).not.toBe(desc)
    }
  })
})

describe('chordOfKey', () => {
  it('writes the modifiers as a chord of the app does', () => {
    expect(chordOfKey('Shift-Mod-k', false)).toBe('Mod+Shift+K')
    expect(chordOfKey('Mod-Alt-\\', true)).toBe('Mod+Alt+Backslash')
    expect(chordOfKey('Mod-[', false)).toBe('Mod+BracketLeft')
    expect(chordOfKey('Mod-]', false)).toBe('Mod+BracketRight')
    expect(chordOfKey('Mod-/', false)).toBe('Mod+Slash')
    expect(chordOfKey('ArrowLeft', false)).toBe('ArrowLeft')
    expect(chordOfKey('F3', true)).toBe('F3')
    expect(chordOfKey('Mod-1', false)).toBe('Mod+1')
  })

  it('takes Ctrl for Mod off a Mac, and Cmd or Meta for Mod on one', () => {
    expect(chordOfKey('Ctrl-g', false)).toBe('Mod+G')
    expect(chordOfKey('Ctrl-g', true)).toBe('Ctrl+G')
    expect(chordOfKey('Cmd-ArrowUp', true)).toBe('Mod+ArrowUp')
    expect(chordOfKey('Meta-x', true)).toBe('Mod+X')
    expect(chordOfKey('Meta-x', false)).toBe('Meta+X')
  })

  it('adds Shift for a capital letter', () => {
    expect(chordOfKey('Alt-A', false)).toBe('Alt+Shift+A')
  })

  it('reads no modifier or key it does not know', () => {
    expect(chordOfKey('Hyper-a', false)).toBeUndefined()
    expect(chordOfKey('Mod-%', false)).toBeUndefined()
  })
})

describe('editorShortcuts', () => {
  it("lists a key Termote's own key takes from CodeMirror only for Termote's", () => {
    // Ctrl+G off a Mac goes to a line, not to the next match
    expect(keysOf('linux', 'help.editor.gotoLine')).toEqual([
      'Mod+G',
      'Mod+Alt+G',
    ])
    expect(keysOf('linux', 'help.editor.findNext')).toEqual(['F3'])
    expect(keysOf('mac', 'help.editor.findNext')).toEqual(['F3', 'Mod+G'])
    // Ctrl+H on a Mac finds and replaces, no longer deletes backward
    expect(keysOf('mac', 'help.editor.replace')).toEqual([
      'Ctrl+H',
      'Mod+Alt+F',
    ])
    expect(keysOf('mac', 'help.editor.deleteCharBackward')).not.toContain(
      'Ctrl+H',
    )
  })

  it('lists the keys of the platform', () => {
    expect(keysOf('linux', 'help.editor.redo')).toEqual([
      'Mod+Y',
      'Mod+Shift+Z',
    ])
    expect(keysOf('win', 'help.editor.redo')).toEqual(['Mod+Y'])
    expect(keysOf('key', 'help.editor.redo')).toEqual(['Mod+Y'])
    expect(keysOf('mac', 'help.editor.redo')).toEqual(['Mod+Shift+Z'])
    expect(keysOf('mac', 'help.editor.toggleBlockComment')).toEqual([
      'Ctrl+Shift+A',
    ])
    expect(
      keysOf('linux', 'help.editor.cursorLineBoundaryLeft'),
    ).toBeUndefined()
  })

  it('lists the Shift key of a binding with what it does', () => {
    expect(keysOf('linux', 'help.editor.selectCharLeft')).toEqual([
      'Shift+ArrowLeft',
    ])
    expect(keysOf('win', 'help.editor.indentLess')).toEqual([
      'Mod+BracketLeft',
      'Shift+Tab',
    ])
  })

  it('every key it lists is one the app can show', () => {
    for (const platform of PLATFORMS)
      for (const row of editorShortcuts(platform))
        for (const chord of row.chords)
          expect(formatChord(chord, platform === 'mac')).not.toContain('-')
  })

  it('skips a key it cannot read and a command it cannot describe', () => {
    const unknown = () => true
    const own: KeyBinding[] = [{ key: 'Ctrl-%', run: unknown }]
    const others: KeyBinding[] = [
      { key: 'Mod-q', run: unknown },
      { key: 'Mod-k' },
      { mac: 'Mod-j', run: EDITOR_COMMAND_DESC.keys().next().value },
    ]
    expect(editorShortcuts('linux', own, others)).toEqual([])
  })

  it('lists a key once for what it does', () => {
    const own: KeyBinding[] = [
      { key: 'Ctrl-g', run: openReplace },
      { key: 'Ctrl-g', run: openReplace },
    ]
    expect(editorShortcuts('win', own, [])).toEqual([
      { desc: 'help.editor.replace', chords: ['Mod+G'] },
    ])
  })
})

describe('openReplace', () => {
  it('opens the search panel with its replace field focused', () => {
    const parent = document.createElement('div')
    document.body.append(parent)
    const view = new EditorView({
      parent,
      state: EditorState.create({ extensions: [history(), search()] }),
    })
    expect(openReplace(view)).toBe(true)
    expect(searchPanelOpen(view.state)).toBe(true)
    expect(document.activeElement).toBe(
      view.dom.querySelector('.cm-search [name=replace]'),
    )
    view.destroy()
    parent.remove()
  })
})

describe('editorPlatform', () => {
  afterEach(() => vi.unstubAllGlobals())

  it.each([
    ['Win32', 'win'],
    ['Linux x86_64', 'linux'],
    ['X11', 'linux'],
    ['', 'key'],
  ])('reads %j as %s', (platform, want) => {
    vi.stubGlobal('navigator', { platform })
    expect(editorPlatform(false)).toBe(want)
  })

  it('is a Mac when the app says the platform is Apple', () => {
    expect(editorPlatform(true)).toBe('mac')
  })
})
