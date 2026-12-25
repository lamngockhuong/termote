// The keys of the app that Settings > Shortcuts cannot change, by the part
// of the app they work in, for the Usage Guide's Shortcuts tab. Each group
// links to the section of the docs that describes them (a test checks the
// section is there in both languages). The editor's keys come from its
// keymap (editor-shortcuts.ts), after the few listed here.

import type { Locale } from '../i18n'
import type { MessageKey } from '../i18n/messages/en'

// A key as typed: a chord of utils/shortcuts.ts (Mod+F, Alt+ArrowLeft, F3,
// Enter), a character (?, >); or a mouse action, with its modifiers
export type FixedKey = string | { mods?: string; pointer: MessageKey }

export interface FixedShortcut {
  keys: FixedKey[]
  // On Apple platforms, when they differ
  apple?: FixedKey[]
  desc: MessageKey
}

// A section of the website's docs: the page, and the id of its heading
// (an explicit <a id> in the Vietnamese page)
export interface DocsSection {
  page: string
  id: string
}

export interface FixedGroup {
  id: string
  title: MessageKey
  docs: DocsSection
  items: FixedShortcut[]
  // Followed by the editor's keymap, then this line
  editor?: true
  note?: MessageKey
}

const CLICK: MessageKey = 'help.keys.click'
const DRAG: MessageKey = 'help.keys.drag'

export const FIXED_SHORTCUTS: FixedGroup[] = [
  {
    id: 'palette',
    title: 'help.keys.palette',
    docs: { page: '/usage/keyboard-shortcuts/', id: 'opening-the-palette' },
    items: [
      { keys: ['>'], desc: 'help.keys.paletteCommands' },
      { keys: [':'], desc: 'help.keys.paletteLine' },
      { keys: ['@'], desc: 'help.keys.paletteSessions' },
      { keys: ['ArrowUp', 'ArrowDown'], desc: 'help.keys.paletteMove' },
      { keys: ['PageUp', 'PageDown'], desc: 'help.keys.palettePage' },
      { keys: ['Enter'], desc: 'help.keys.paletteRun' },
      { keys: ['Mod+Enter'], desc: 'help.keys.palettePin' },
      { keys: ['Escape'], desc: 'help.keys.paletteClose' },
    ],
  },
  {
    id: 'terminal',
    title: 'help.keys.terminal',
    docs: { page: '/usage/keyboard/', id: 'copy-text' },
    items: [
      {
        keys: ['Mod+Shift+C'],
        apple: ['Mod+C'],
        desc: 'help.keys.terminalCopy',
      },
      {
        keys: ['Mod+Shift+V'],
        apple: ['Mod+V'],
        desc: 'help.keys.terminalPaste',
      },
      {
        keys: [{ mods: 'Shift', pointer: DRAG }],
        apple: [{ mods: 'Alt', pointer: DRAG }],
        desc: 'help.keys.terminalSelect',
      },
    ],
  },
  {
    id: 'session-tabs',
    title: 'help.keys.sessionTabs',
    docs: {
      page: '/usage/keyboard-shortcuts/',
      id: 'keys-on-the-session-tabs',
    },
    items: [
      {
        keys: ['ArrowLeft', 'ArrowRight', 'Home', 'End'],
        desc: 'help.keys.tabFocus',
      },
      { keys: ['Enter', 'Space'], desc: 'help.keys.tabSwitch' },
      { keys: ['F2'], desc: 'help.keys.tabRename' },
      { keys: ['Alt+ArrowLeft', 'Alt+ArrowRight'], desc: 'help.keys.tabMove' },
      { keys: ['N'], desc: 'help.keys.tabNew' },
      { keys: ['Delete'], desc: 'help.keys.tabClose' },
      {
        keys: ['Shift+F10', { pointer: 'help.keys.menuKey' }],
        desc: 'help.keys.tabMenu',
      },
    ],
  },
  {
    id: 'find',
    title: 'help.keys.find',
    docs: { page: '/usage/keyboard/', id: 'finding-in-a-file' },
    items: [
      { keys: ['Mod+F'], desc: 'help.keys.findOpen' },
      { keys: ['Enter', 'F3'], desc: 'help.keys.findNext' },
      { keys: ['Shift+Enter', 'Shift+F3'], desc: 'help.keys.findPrevious' },
      { keys: ['Escape'], desc: 'help.keys.findClose' },
    ],
  },
  {
    id: 'chat-find',
    title: 'chat.find.label',
    docs: { page: '/usage/agent-chat/', id: 'finding-in-the-conversation' },
    items: [
      { keys: ['Mod+F'], desc: 'help.keys.findOpen' },
      { keys: ['Enter', 'F3'], desc: 'chat.find.up' },
      { keys: ['Shift+Enter', 'Shift+F3'], desc: 'chat.find.down' },
      { keys: ['Escape'], desc: 'help.keys.findClose' },
    ],
  },
  {
    id: 'definition',
    title: 'help.keys.definition',
    docs: { page: '/usage/keyboard/', id: 'going-to-a-definition' },
    items: [
      {
        keys: [{ mods: 'Mod', pointer: CLICK }],
        desc: 'help.keys.definitionGo',
      },
      {
        keys: [
          { mods: 'Mod+Shift', pointer: CLICK },
          { pointer: 'help.keys.middleClick' },
        ],
        desc: 'help.keys.definitionNewTab',
      },
      {
        keys: ['Alt+ArrowLeft'],
        apple: ['Ctrl+Minus'],
        desc: 'help.keys.historyBack',
      },
      {
        keys: ['Alt+ArrowRight'],
        apple: ['Ctrl+Shift+Minus'],
        desc: 'help.keys.historyForward',
      },
    ],
  },
  {
    id: 'editor',
    title: 'help.keys.editor',
    docs: { page: '/usage/file-editing/', id: 'editing-a-file' },
    editor: true,
    note: 'help.keys.editorVim',
    items: [
      { keys: ['Mod+S'], desc: 'help.keys.editorSave' },
      {
        keys: [{ mods: 'Alt', pointer: CLICK }],
        desc: 'help.keys.editorAddCursor',
      },
      {
        keys: [{ mods: 'Alt', pointer: DRAG }],
        desc: 'help.keys.editorColumnSelect',
      },
    ],
  },
  {
    id: 'guide',
    title: 'help.keys.guide',
    docs: { page: '/usage/keyboard-shortcuts/', id: 'the-shortcuts-list' },
    items: [{ keys: ['?'], desc: 'help.keys.openGuide' }],
  },
]

const SITE = 'https://termote.ohnice.app'

// The section's address on the website, in the page's language
export function docsUrl(docs: DocsSection, locale: Locale): string {
  return `${SITE}${locale === 'vi' ? '/vi' : ''}${docs.page}#${docs.id}`
}
