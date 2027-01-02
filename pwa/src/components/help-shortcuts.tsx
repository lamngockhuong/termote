import { ArrowUpRight } from 'lucide-react'
import { useEffect, useId, useMemo, useState } from 'react'
import { useKeymap } from '../hooks/use-shortcuts'
import { LANGUAGES } from '../i18n'
import { tFor, useT } from '../i18n/i18n-context'
import type { AppCommand } from '../utils/app-commands'
import type { EditorShortcut } from '../utils/editor-shortcuts'
import { isApplePlatform } from '../utils/platform'
import {
  filterGuide,
  type GuideGroup,
  type GuideRow,
  shortcutGuide,
} from '../utils/shortcut-guide'
import { Button, FOCUS_RING } from './ui/button'

const en = tFor('en')
const NO_COMMANDS: AppCommand[] = []

interface Props {
  // The commands of Settings > Shortcuts; without them only the fixed keys
  commands?: AppCommand[]
  // Opens Settings > Shortcuts, where the keys change
  onOpenSettings?: () => void
}

// The editor's keys, read from its keymap: CodeMirror loads with this tab
// only, as it does with the editor
function useEditorShortcuts(apple: boolean): EditorShortcut[] | undefined {
  const [rows, setRows] = useState<EditorShortcut[]>()
  useEffect(() => {
    let live = true
    import('../utils/editor-shortcuts').then(
      (m) => live && setRows(m.editorShortcuts(m.editorPlatform(apple))),
      // Offline with the chunk not cached: the other keys still show
      () => live && setRows([]),
    )
    return () => {
      live = false
    }
  }, [apple])
  return rows
}

// The Usage Guide's Shortcuts tab: every key of the app, read only
export function HelpShortcuts({ commands, onOpenSettings }: Props) {
  const { t, locale } = useT()
  const apple = isApplePlatform()
  const keymap = useKeymap(commands ?? NO_COMMANDS)
  const editor = useEditorShortcuts(apple)
  const [filter, setFilter] = useState('')
  const filterId = useId()
  const groups = useMemo(
    () =>
      filterGuide(
        shortcutGuide({ commands, keymap, apple, locale, t, editor }),
        filter,
        t,
        en,
      ),
    [commands, keymap, apple, locale, t, editor, filter],
  )

  return (
    <div className="space-y-4">
      <p className="m-0 text-sm text-fg-muted">{t('help.shortcuts.intro')}</p>
      <div className="flex flex-wrap items-center gap-2">
        <label htmlFor={filterId} className="sr-only">
          {t('help.shortcuts.filter')}
        </label>
        <input
          id={filterId}
          type="search"
          value={filter}
          placeholder={t('help.shortcuts.filterPlaceholder')}
          onChange={(e) => setFilter(e.target.value)}
          className="h-9 min-w-0 flex-1 rounded-control border border-border bg-bg px-2 text-[13px] text-fg"
        />
        {onOpenSettings && (
          <Button variant="secondary" size="sm" onClick={onOpenSettings}>
            {t('help.shortcuts.change')}
          </Button>
        )}
      </div>
      {!groups.length && (
        <p className="m-0 text-sm text-fg-muted">{t('help.shortcuts.none')}</p>
      )}
      {groups.map((group) => (
        <ShortcutGroup
          key={group.id}
          group={group}
          loading={group.id === 'editor' && !editor}
        />
      ))}
    </div>
  )
}

function ShortcutGroup({
  group,
  loading,
}: {
  group: GuideGroup
  loading: boolean
}) {
  const { t } = useT()
  const titleId = useId()
  return (
    <section aria-labelledby={titleId}>
      <div className="mb-2 flex flex-wrap items-baseline gap-x-2">
        <h3
          id={titleId}
          className="m-0 font-label text-[11px] font-semibold uppercase tracking-wider text-fg-subtle"
        >
          {t(group.title)}
        </h3>
        {group.fixed && (
          <span className="text-[11px] text-fg-subtle">
            {t('help.shortcuts.fixed')}
          </span>
        )}
        {group.docs && (
          <a
            href={group.docs}
            target="_blank"
            rel="noopener noreferrer"
            className={`ml-auto inline-flex items-center gap-1 rounded-control text-[12px] text-fg-muted hover:text-fg ${FOCUS_RING}`}
          >
            {t('help.shortcuts.docs')}
            <ArrowUpRight size={12} aria-hidden="true" />
            <span className="sr-only"> {t('settings.newTab')}</span>
          </a>
        )}
      </div>
      <ul className="m-0 list-none divide-y divide-border overflow-hidden rounded-panel border border-border p-0 ui-native:border-0 ui-native:bg-surface-raised">
        {group.rows.map((row) => (
          <ShortcutRow key={row.id} row={row} />
        ))}
        {loading && (
          <li className="px-3 py-2 text-[12px] text-fg-subtle">
            {t('help.shortcuts.loading')}
          </li>
        )}
        {group.note && (
          <li className="px-3 py-2 text-[12px] text-fg-subtle">
            {t(group.note)}
          </li>
        )}
      </ul>
    </section>
  )
}

function ShortcutRow({ row }: { row: GuideRow }) {
  const { t, locale } = useT()
  const { comma, stop } = LANGUAGES[locale]
  const notes = [
    row.custom &&
      (row.defaultKey
        ? `${t('help.shortcuts.custom')}${comma}${t('help.shortcuts.default', { key: row.defaultKey })}`
        : t('help.shortcuts.custom')),
    row.replacedBy &&
      t('settings.shortcuts.replacedBy', { name: t(row.replacedBy) }),
  ].filter(Boolean) as string[]
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
      <span className="flex w-28 shrink-0 flex-wrap gap-1 sm:w-36">
        {row.keys.length ? (
          row.keys.map((key) => (
            <kbd
              key={key}
              className="rounded-control bg-surface px-2 py-1 font-label text-xs text-fg ui-native:bg-bg"
            >
              {key}
            </kbd>
          ))
        ) : (
          <span className="px-2 py-1 font-label text-xs text-fg-subtle">
            {t('help.shortcuts.noKey')}
          </span>
        )}
      </span>
      <span className="min-w-0 flex-1 text-sm text-fg-muted">
        {t(row.desc)}
      </span>
      {notes.length > 0 && (
        <span className="basis-full text-[12px] text-accent">
          {notes.join(stop)}
        </span>
      )}
    </li>
  )
}
