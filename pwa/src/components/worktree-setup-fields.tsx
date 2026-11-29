import { ArrowDown, ArrowUp, X } from 'lucide-react'
import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useId,
  useState,
} from 'react'
import { RequestError, suggestWorktreeSetup } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  type SetupCheck,
  setupCommandCheck,
  setupItemCheck,
} from '../utils/worktree-setup'
import { Button, IconButton } from './ui/button'

export const INPUT_CLASSES =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60 pointer-coarse:h-touch'

export const CHECK_WORDS: Record<SetupCheck | 'server', MessageKey> = {
  empty: 'worktree.check.empty',
  tooLong: 'worktree.check.tooLong',
  hidden: 'worktree.check.hidden',
  badChar: 'worktree.check.badChar',
  absolute: 'worktree.check.absolute',
  emptyPart: 'worktree.check.emptyPart',
  outside: 'worktree.check.outside',
  git: 'worktree.check.git',
  oneLine: 'worktree.check.oneLine',
  spaces: 'worktree.check.spaces',
  twice: 'worktree.check.twice',
  tooMany: 'worktree.check.tooMany',
  range: 'worktree.check.range',
  overlap: 'worktree.check.overlap',
  server: 'worktree.check.server',
}

interface ListProps {
  label: string
  help: string
  items: string[]
  // Paths are checked as copied or linked items, commands as commands
  kind: 'path' | 'command'
  // Most items the list takes
  most: number
  editable: boolean
  onChange: (items: string[]) => void
  // What is wrong, by item index; -1 for the list as a whole
  problems: ReadonlyMap<number, SetupCheck | 'server'>
  // Under the help: a fixed warning, the suggestions
  children?: ReactNode
}

// One list of the setup: its items, each whole (a command is never cut),
// removable, commands movable up and down; a field to add one, checked as the
// server would before it is added.
export function SetupListField({
  label,
  help,
  items,
  kind,
  most,
  editable,
  onChange,
  problems,
  children,
}: ListProps) {
  const { t } = useT()
  const [draft, setDraft] = useState('')
  const [refused, setRefused] = useState<SetupCheck>()
  const inputId = useId()
  const errorId = useId()
  const add = (e: FormEvent) => {
    e.preventDefault()
    const value = kind === 'command' ? draft.trim() : draft
    const reason =
      kind === 'command' ? setupCommandCheck(value) : setupItemCheck(value)
    if (reason) {
      setRefused(reason)
      return
    }
    if (kind === 'path' && items.includes(value)) {
      setRefused('twice')
      return
    }
    if (items.length >= most) {
      setRefused('tooMany')
      return
    }
    onChange([...items, value])
    setDraft('')
    setRefused(undefined)
  }
  const move = (i: number, by: -1 | 1) => {
    const next = [...items]
    ;[next[i], next[i + by]] = [next[i + by], next[i]]
    onChange(next)
  }
  const whole = problems.get(-1)
  return (
    <section className="flex flex-col gap-1.5">
      <h3 className="m-0 text-sm font-semibold text-fg">{label}</h3>
      <p className="m-0 text-[12px] text-fg-muted">{help}</p>
      {children}
      {whole && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {t(CHECK_WORDS[whole])}
        </p>
      )}
      {items.length === 0 ? (
        <p className="m-0 text-[12px] text-fg-subtle">
          {t('worktree.field.none')}
        </p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-1 p-0">
          {items.map((item, i) => {
            const shown = visibleUnsafe(item)
            const problem = problems.get(i)
            return (
              <li
                // biome-ignore lint/suspicious/noArrayIndexKey: an item may be listed twice (a problem the form shows)
                key={i}
                className={`flex items-start gap-1 rounded-control border px-2 py-1 ${problem ? 'border-danger/50' : 'border-border'}`}
              >
                <span className="flex min-w-0 flex-1 flex-col py-1">
                  <span className="break-all font-term text-[12px] text-fg">
                    {shown}
                  </span>
                  {problem && (
                    <span className="text-[11px] text-danger">
                      {t(CHECK_WORDS[problem])}
                    </span>
                  )}
                </span>
                {editable && kind === 'command' && (
                  <>
                    <IconButton
                      size="sm"
                      disabled={i === 0}
                      onClick={() => move(i, -1)}
                      aria-label={t('worktree.field.up', { item: shown })}
                    >
                      <ArrowUp size={14} aria-hidden="true" />
                    </IconButton>
                    <IconButton
                      size="sm"
                      disabled={i === items.length - 1}
                      onClick={() => move(i, 1)}
                      aria-label={t('worktree.field.down', { item: shown })}
                    >
                      <ArrowDown size={14} aria-hidden="true" />
                    </IconButton>
                  </>
                )}
                {editable && (
                  <IconButton
                    size="sm"
                    onClick={() => onChange(items.filter((_, j) => j !== i))}
                    aria-label={t('worktree.field.remove', { item: shown })}
                  >
                    <X size={14} aria-hidden="true" />
                  </IconButton>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {editable && (
        <form onSubmit={add} className="flex flex-col gap-1">
          <div className="flex gap-2">
            <label htmlFor={inputId} className="sr-only">
              {t('worktree.field.addLabel', { field: label })}
            </label>
            <input
              id={inputId}
              type="text"
              value={draft}
              spellCheck={false}
              autoCapitalize="off"
              autoCorrect="off"
              autoComplete="off"
              placeholder={t(
                kind === 'command'
                  ? 'worktree.field.addPlaceholderCommand'
                  : 'worktree.field.addPlaceholderPath',
              )}
              aria-invalid={refused ? true : undefined}
              aria-describedby={refused ? errorId : undefined}
              onChange={(e) => {
                setDraft(e.target.value)
                setRefused(undefined)
              }}
              className={`${INPUT_CLASSES} font-term`}
            />
            <Button type="submit" disabled={draft === ''}>
              {t('worktree.field.add')}
            </Button>
          </div>
          {refused && (
            <p
              id={errorId}
              role="alert"
              className="m-0 text-[12px] text-danger"
            >
              {t(CHECK_WORDS[refused])}
            </p>
          )}
        </form>
      )}
    </section>
  )
}

// How long the filter waits for the typing to stop before reading again
export const SUGGEST_DEBOUNCE_MS = 300

interface SuggestProps {
  groupId: string
  // The files copied now
  selected: readonly string[]
  editable: boolean
  onToggle: (file: string, on: boolean) => void
}

// The files git ignores in the main checkout, by name only (their contents
// are never read), each with a box that adds it to the files to copy or
// takes it out; a filter asks the server again.
export function SetupSuggestions({
  groupId,
  selected,
  editable,
  onToggle,
}: SuggestProps) {
  const { t } = useT()
  const [open, setOpen] = useState(false)
  const [filter, setFilter] = useState('')
  const [found, setFound] = useState<{ files: string[]; truncated: boolean }>()
  const [problem, setProblem] = useState<string>()
  useEffect(() => {
    if (!open) return
    let live = true
    const read = () =>
      suggestWorktreeSetup(groupId, filter.trim()).then(
        (f) => {
          if (!live) return
          setFound(f)
          setProblem(undefined)
        },
        (err) => {
          if (!live) return
          setProblem(
            err instanceof RequestError && err.code
              ? serverErrorText(err, t)
              : t('worktree.suggest.failed'),
          )
        },
      )
    // At once when opened, after the typing stops when filtered
    const timer = filter ? setTimeout(read, SUGGEST_DEBOUNCE_MS) : undefined
    if (!filter) void read()
    return () => {
      live = false
      clearTimeout(timer)
    }
  }, [open, filter, groupId, t])
  if (!open) {
    return (
      <Button size="sm" onClick={() => setOpen(true)} className="self-start">
        {t('worktree.suggest.button')}
      </Button>
    )
  }
  return (
    <div className="flex flex-col gap-1.5 rounded-control border border-border p-2">
      <input
        type="search"
        value={filter}
        placeholder={t('worktree.suggest.filter')}
        aria-label={t('worktree.suggest.filter')}
        spellCheck={false}
        autoCapitalize="off"
        onChange={(e) => setFilter(e.target.value)}
        className={INPUT_CLASSES}
      />
      {problem && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {problem}
        </p>
      )}
      {!found && !problem && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('worktree.suggest.reading')}
        </p>
      )}
      {found && found.files.length === 0 && (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('worktree.suggest.none')}
        </p>
      )}
      {found && found.files.length > 0 && (
        <>
          <p className="m-0 text-[12px] text-fg-muted">
            {t('worktree.suggest.hint')}
          </p>
          <div className="max-h-48 overflow-y-auto">
            {found.files.map((f) => (
              <label
                key={f}
                className="flex min-h-9 items-center gap-2 rounded-control px-2 text-[12px] text-fg hover:bg-surface pointer-coarse:min-h-touch"
              >
                <input
                  type="checkbox"
                  checked={selected.includes(f)}
                  disabled={!editable}
                  onChange={(e) => onToggle(f, e.target.checked)}
                  className="accent-accent"
                />
                <span className="min-w-0 break-all font-term">
                  {visibleUnsafe(f)}
                </span>
              </label>
            ))}
          </div>
        </>
      )}
      {found?.truncated && (
        <p className="m-0 text-[12px] text-fg-subtle">
          {t('worktree.suggest.truncated')}
        </p>
      )}
    </div>
  )
}
