import { type FormEvent, useId, useRef, useState } from 'react'
import { RequestError, type UserTask } from '../hooks/use-mux-api'
import { createTask, updateTask } from '../hooks/use-user-tasks'
import { useT } from '../i18n/i18n-context'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  MAX_USER_TASK_NAME,
  userTaskErrorText,
  userTaskProblem,
} from '../utils/user-tasks'
import { Button } from './ui/button'
import { Sheet } from './ui/sheet'

interface Props {
  // The task to change; null makes a new one
  task: UserTask | null
  // What a new task's fields start with (a listed task saved as the user's)
  initial?: { name: string; command: string }
  onClose: () => void
  // Saved (before onClose): the caller reads its list again
  onSaved?: () => void
}

// What a refused save offers: another device changed the task (take theirs,
// or save over it) or deleted it (save this one as new)
type Refusal =
  | { kind: 'conflict'; theirs: UserTask }
  | { kind: 'gone' }
  | { kind: 'other'; text: string }

const FIELD =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent pointer-coarse:h-touch'

// Makes or changes a task: a name and one command line, run in the shell of
// a tab at the pane's root. The limits are checked here first; the
// server's answer is final.
export function UserTaskEditor({ task, initial, onClose, onSaved }: Props) {
  const { t } = useT()
  const [base, setBase] = useState(task)
  const [name, setName] = useState(task?.name ?? initial?.name ?? '')
  const [command, setCommand] = useState(
    task?.command ?? initial?.command ?? '',
  )
  const [problem, setProblem] = useState<string | null>(null)
  const [refusal, setRefusal] = useState<Refusal | null>(null)
  const [saving, setSaving] = useState(false)
  const [bad, setBad] = useState<'name' | 'command' | null>(null)
  const nameRef = useRef<HTMLInputElement>(null)
  const ids = useId()

  const save = async (over: UserTask | null = base) => {
    const p = userTaskProblem(name, command, t)
    if (p) {
      setProblem(p.message)
      setBad(p.field)
      setRefusal(null)
      return
    }
    setProblem(null)
    setBad(null)
    setRefusal(null)
    setSaving(true)
    try {
      if (over)
        await updateTask(over.id, { name, command, updated: over.updated })
      else await createTask({ name, command })
      onSaved?.()
      onClose()
    } catch (err) {
      setSaving(false)
      if (err instanceof RequestError && err.code === 'conflict' && err.task)
        setRefusal({ kind: 'conflict', theirs: err.task })
      else if (err instanceof RequestError && err.code === 'not_found')
        setRefusal({ kind: 'gone' })
      else {
        setRefusal({ kind: 'other', text: userTaskErrorText(err, t) })
        if (err instanceof RequestError)
          setBad(
            err.field === 'name' || err.field === 'command' ? err.field : null,
          )
      }
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    void save()
  }

  return (
    <Sheet
      isOpen
      onClose={onClose}
      title={
        base
          ? t('settings.editName', { name: visibleUnsafe(base.name) })
          : t('settings.tasks.new')
      }
      focusOnOpen={() => nameRef.current?.focus()}
    >
      <form onSubmit={submit} className="flex flex-col gap-3 p-4">
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.tasks.editorIntro')}
        </p>
        <label htmlFor={`${ids}-name`} className="text-sm text-fg-muted">
          {t('settings.name')}
        </label>
        <input
          ref={nameRef}
          id={`${ids}-name`}
          type="text"
          value={name}
          maxLength={MAX_USER_TASK_NAME * 2}
          autoComplete="off"
          aria-invalid={bad === 'name' || undefined}
          aria-describedby={bad === 'name' ? `${ids}-error` : undefined}
          onChange={(e) => setName(e.target.value)}
          className={FIELD}
        />
        <label htmlFor={`${ids}-command`} className="text-sm text-fg-muted">
          {t('settings.tasks.command')}
        </label>
        <input
          id={`${ids}-command`}
          type="text"
          value={command}
          spellCheck={false}
          autoComplete="off"
          autoCapitalize="off"
          aria-invalid={bad === 'command' || undefined}
          aria-describedby={
            bad === 'command' ? `${ids}-hint ${ids}-error` : `${ids}-hint`
          }
          // One line: a pasted line break becomes a space
          onChange={(e) => setCommand(e.target.value.replace(/[\r\n]+/g, ' '))}
          className={`${FIELD} font-term text-[13px]`}
        />
        <p id={`${ids}-hint`} className="m-0 text-[12px] text-fg-muted">
          {t('settings.tasks.commandHint')}
        </p>
        {(problem || refusal?.kind === 'other') && (
          <p
            id={`${ids}-error`}
            role="alert"
            className="m-0 text-sm text-danger"
          >
            {problem ?? (refusal as { text: string }).text}
          </p>
        )}
        {refusal?.kind === 'conflict' && (
          <div role="alert" className="flex flex-col gap-2">
            <p className="m-0 text-sm text-danger">
              {t('settings.changedElsewhere')}
            </p>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                onClick={() => {
                  setBase(refusal.theirs)
                  setName(refusal.theirs.name)
                  setCommand(refusal.theirs.command)
                  setRefusal(null)
                }}
              >
                {t('settings.loadTheirs')}
              </Button>
              <Button
                size="sm"
                disabled={saving}
                onClick={() => {
                  setBase(refusal.theirs)
                  void save(refusal.theirs)
                }}
              >
                {t('settings.keepMine')}
              </Button>
            </div>
          </div>
        )}
        {refusal?.kind === 'gone' && (
          <div role="alert" className="flex flex-col gap-2">
            <p className="m-0 text-sm text-danger">
              {t('settings.deletedElsewhere')}
            </p>
            <Button
              size="sm"
              className="self-start"
              disabled={saving}
              onClick={() => {
                setBase(null)
                void save(null)
              }}
            >
              {t('settings.saveAsNew')}
            </Button>
          </div>
        )}
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button type="submit" variant="primary" disabled={saving}>
            {t('settings.save')}
          </Button>
        </div>
      </form>
    </Sheet>
  )
}
