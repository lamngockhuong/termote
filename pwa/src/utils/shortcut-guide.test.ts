import { describe, expect, it } from 'vitest'
import { tFor } from '../i18n/i18n-context'
import type { AppCommand } from './app-commands'
import { FIXED_SHORTCUTS } from './fixed-shortcuts'
import {
  filterGuide,
  fixedKeyLabel,
  type GuideGroup,
  shortcutGuide,
} from './shortcut-guide'
import { resolveKeymap, type SavedShortcuts } from './shortcuts'

const en = tFor('en')
const vi = tFor('vi')

const COMMANDS: AppCommand[] = [
  {
    id: 'palette.commands',
    title: 'tasks.command.commands',
    category: 'tasks.category.palette',
    defaultKey: 'Mod+Shift+P',
    run: () => {},
  },
  {
    id: 'palette.quickOpen',
    title: 'tasks.command.quickOpen',
    category: 'tasks.category.palette',
    defaultKey: 'Mod+P',
    run: () => {},
  },
  {
    id: 'app.help',
    title: 'tasks.command.help',
    category: 'tasks.category.app',
    run: () => {},
  },
  {
    id: 'app.about',
    title: 'tasks.command.about',
    category: 'tasks.category.app',
    defaultKey: 'F1',
    run: () => {},
  },
]

function guide(saved: SavedShortcuts = {}, apple = false, extra = {}) {
  return shortcutGuide({
    commands: COMMANDS,
    keymap: resolveKeymap(COMMANDS, saved, apple),
    apple,
    locale: 'en',
    t: en,
    ...extra,
  })
}

function row(groups: GuideGroup[], id: string) {
  return groups.flatMap((g) => g.rows).find((r) => r.id === id)
}

describe('shortcutGuide', () => {
  it('lists the commands by category, then the fixed keys', () => {
    const groups = guide()
    expect(groups.map((g) => g.id)).toEqual([
      'tasks.category.palette',
      'tasks.category.app',
      ...FIXED_SHORTCUTS.map((g) => g.id),
    ])
    expect(groups[0]).toMatchObject({
      title: 'tasks.category.palette',
      fixed: false,
    })
    expect(groups[0].docs).toBeUndefined()
    expect(groups[2]).toMatchObject({
      fixed: true,
      docs: 'https://termote.ohnice.app/usage/keyboard-shortcuts/#opening-the-palette',
    })
  })

  it('shows the key each command answers to now', () => {
    const groups = guide()
    expect(row(groups, 'palette.commands')).toEqual({
      id: 'palette.commands',
      desc: 'tasks.command.commands',
      keys: ['Ctrl+Shift+P'],
      custom: false,
      defaultKey: undefined,
      replacedBy: undefined,
    })
    // A command without a default key has none
    expect(row(groups, 'app.help')?.keys).toEqual([])
  })

  it('marks a key the user set, with the default it took over from', () => {
    const groups = guide({ 'app.about': { key: 'Mod+Shift+A' } })
    expect(row(groups, 'app.about')).toMatchObject({
      keys: ['Ctrl+Shift+A'],
      custom: true,
      defaultKey: 'F1',
    })
  })

  it('shows a key the user set on a command without a default', () => {
    const groups = guide({ 'app.help': { key: 'F2' } })
    expect(row(groups, 'app.help')).toMatchObject({
      keys: ['F2'],
      custom: true,
      defaultKey: undefined,
    })
  })

  it('shows no key for a command whose key the user removed', () => {
    const groups = guide({ 'palette.quickOpen': { key: null } })
    expect(row(groups, 'palette.quickOpen')).toMatchObject({
      keys: [],
      custom: true,
      defaultKey: 'Ctrl+P',
    })
  })

  it('names the command another took its default key for', () => {
    const groups = guide({ 'app.help': { key: 'Mod+P' } })
    expect(row(groups, 'palette.quickOpen')).toMatchObject({
      keys: [],
      custom: false,
      replacedBy: 'tasks.command.help',
    })
  })

  it('shows the keys as an Apple platform writes them', () => {
    const groups = guide({}, true)
    expect(row(groups, 'palette.commands')?.keys).toEqual(['⇧⌘P'])
    // A fixed key of its own on Apple platforms
    expect(row(groups, 'terminal:help.keys.terminalCopy')?.keys).toEqual(['⌘C'])
    expect(row(groups, 'definition:help.keys.historyBack')?.keys).toEqual([
      '⌃-',
    ])
  })

  it('lists only the fixed keys without commands', () => {
    const groups = shortcutGuide({ apple: false, locale: 'vi', t: vi })
    expect(groups.every((g) => g.fixed)).toBe(true)
    expect(groups[0].docs).toBe(
      'https://termote.ohnice.app/vi/usage/keyboard-shortcuts/#opening-the-palette',
    )
    expect(row(groups, 'definition:help.keys.definitionGo')?.keys).toEqual([
      'Ctrl+nhấp',
    ])
  })

  it("adds the editor's keymap after the editor's own keys", () => {
    const groups = guide({}, false, {
      editor: [
        { desc: 'help.editor.undo', chords: ['Mod+Z'] },
        { desc: 'help.editor.redo', chords: ['Mod+Y', 'Mod+Shift+Z'] },
      ],
    })
    const editor = groups.find((g) => g.id === 'editor')
    expect(editor?.note).toBe('help.keys.editorVim')
    expect(editor?.rows.slice(-2)).toEqual([
      {
        id: 'editor:help.editor.undo',
        desc: 'help.editor.undo',
        keys: ['Ctrl+Z'],
      },
      {
        id: 'editor:help.editor.redo',
        desc: 'help.editor.redo',
        keys: ['Ctrl+Y', 'Ctrl+Shift+Z'],
      },
    ])
  })
})

describe('fixedKeyLabel', () => {
  it('shows a chord, a character and a mouse action', () => {
    expect(fixedKeyLabel('Alt+ArrowLeft', false, en)).toBe('Alt+←')
    expect(fixedKeyLabel('?', false, en)).toBe('?')
    expect(fixedKeyLabel({ pointer: 'help.keys.middleClick' }, true, en)).toBe(
      'Middle click',
    )
    expect(
      fixedKeyLabel(
        { mods: 'Mod+Shift', pointer: 'help.keys.click' },
        false,
        en,
      ),
    ).toBe('Ctrl+Shift+click')
    expect(
      fixedKeyLabel(
        { mods: 'Mod+Shift', pointer: 'help.keys.click' },
        true,
        en,
      ),
    ).toBe('⇧⌘ click')
  })
})

describe('filterGuide', () => {
  it('keeps every group without a query', () => {
    const groups = guide()
    expect(filterGuide(groups, '  ', en, en)).toBe(groups)
  })

  it('finds a row by its name, in the language of the app or in English', () => {
    const groups = shortcutGuide({
      commands: COMMANDS,
      keymap: resolveKeymap(COMMANDS, {}, false),
      apple: false,
      locale: 'vi',
      t: vi,
    })
    const byVi = filterGuide(groups, vi('help.keys.tabRename'), vi, en)
    expect(byVi.flatMap((g) => g.rows.map((r) => r.id))).toEqual([
      'session-tabs:help.keys.tabRename',
    ])
    const byEn = filterGuide(groups, 'RENAME THE TAB', vi, en)
    expect(byEn.flatMap((g) => g.rows.map((r) => r.id))).toEqual([
      'session-tabs:help.keys.tabRename',
    ])
  })

  it('finds a row by its key, and drops the groups left empty', () => {
    const found = filterGuide(guide(), 'ctrl+shift+p', en, en)
    expect(found.map((g) => g.id)).toEqual(['tasks.category.palette'])
    expect(found[0].rows.map((r) => r.id)).toEqual(['palette.commands'])
    expect(filterGuide(guide(), 'no such key at all', en, en)).toEqual([])
  })
})
