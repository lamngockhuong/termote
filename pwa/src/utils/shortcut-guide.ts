// What the Usage Guide's Shortcuts tab lists: every command of Settings >
// Shortcuts with the key it answers to now (the user's own marked), then
// the keys no setting changes. Read only: keys change in Settings.

import type { Locale } from '../i18n'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import type { AppCommand } from './app-commands'
import type { EditorShortcut } from './editor-shortcuts'
import {
  docsUrl,
  FIXED_SHORTCUTS,
  type FixedKey,
  type FixedShortcut,
} from './fixed-shortcuts'
import { formatChord, type Keymap } from './shortcuts'

export interface GuideRow {
  id: string
  desc: MessageKey
  // The keys as shown; none: the command has no key
  keys: string[]
  // The user changed (or removed) this command's key
  custom?: boolean
  // Its default key as shown, when the user changed it
  defaultKey?: string
  // The command whose own key is this one's default
  replacedBy?: MessageKey
}

export interface GuideGroup {
  id: string
  title: MessageKey
  // Keys no setting changes
  fixed: boolean
  docs?: string
  note?: MessageKey
  rows: GuideRow[]
}

// A fixed key as shown: "Ctrl+click" and "⌘ click" for a mouse action
export function fixedKeyLabel(
  key: FixedKey,
  apple: boolean,
  t: Translate<MessageKey>,
): string {
  if (typeof key === 'string') return formatChord(key, apple)
  const word = t(key.pointer)
  if (!key.mods) return word
  // The modifiers as a chord shows them, without its key
  const mods = formatChord(`${key.mods}+A`, apple).slice(0, -1)
  return apple ? `${mods} ${word}` : `${mods}${word}`
}

function fixedRow(
  group: string,
  item: FixedShortcut,
  apple: boolean,
  t: Translate<MessageKey>,
): GuideRow {
  const keys = (apple && item.apple) || item.keys
  return {
    id: `${group}:${item.desc}`,
    desc: item.desc,
    keys: keys.map((k) => fixedKeyLabel(k, apple, t)),
  }
}

export interface GuideInput {
  // The commands of Settings > Shortcuts; none on a device without them
  commands?: AppCommand[]
  keymap?: Keymap
  apple: boolean
  locale: Locale
  t: Translate<MessageKey>
  // The editor's keymap, once loaded
  editor?: EditorShortcut[]
}

// The groups of the tab: the commands by category, as Settings lists them,
// then the fixed keys by the part of the app they work in
export function shortcutGuide({
  commands = [],
  keymap,
  apple,
  locale,
  t,
  editor = [],
}: GuideInput): GuideGroup[] {
  const titles = new Map(commands.map((c) => [c.id, c.title]))
  const groups: GuideGroup[] = []
  for (const category of new Set(commands.map((c) => c.category))) {
    const rows = commands
      .filter((c) => c.category === category)
      .map((c): GuideRow => {
        const resolved = keymap?.byId[c.id]
        const custom = !!resolved?.custom
        return {
          id: c.id,
          desc: c.title,
          keys: resolved?.key ? [formatChord(resolved.key, apple)] : [],
          custom,
          defaultKey:
            custom && c.defaultKey
              ? formatChord(c.defaultKey, apple)
              : undefined,
          replacedBy: resolved?.replacedBy && titles.get(resolved.replacedBy),
        }
      })
    groups.push({ id: category, title: category, fixed: false, rows })
  }
  for (const group of FIXED_SHORTCUTS) {
    const rows = group.items.map((item) => fixedRow(group.id, item, apple, t))
    if (group.editor)
      for (const e of editor)
        rows.push({
          id: `${group.id}:${e.desc}`,
          desc: e.desc,
          keys: e.chords.map((c) => formatChord(c, apple)),
        })
    groups.push({
      id: group.id,
      title: group.title,
      fixed: true,
      docs: docsUrl(group.docs, locale),
      note: group.note,
      rows,
    })
  }
  return groups
}

// The rows whose description (in the app's language or English) or one of
// whose keys holds the text typed; a group left without rows is dropped
export function filterGuide(
  groups: GuideGroup[],
  query: string,
  t: Translate<MessageKey>,
  en: Translate<MessageKey>,
): GuideGroup[] {
  const q = query.trim().toLowerCase()
  if (!q) return groups
  const matches = (row: GuideRow) =>
    t(row.desc).toLowerCase().includes(q) ||
    en(row.desc).toLowerCase().includes(q) ||
    row.keys.some((k) => k.toLowerCase().includes(q))
  return groups
    .map((g) => ({ ...g, rows: g.rows.filter(matches) }))
    .filter((g) => g.rows.length)
}
