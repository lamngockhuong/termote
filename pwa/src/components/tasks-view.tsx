import { ChevronDown, Plus } from 'lucide-react'
import { useEffect, useId, useState } from 'react'
import type { ViewProps } from '../app-views'
import { agentLabel } from '../chat-agents'
import {
  fetchPaneText,
  RequestError,
  type UserTask,
} from '../hooks/use-mux-api'
import { useSettings } from '../hooks/use-settings'
import { useTaskGroupsCollapsed } from '../hooks/use-task-groups-collapsed'
import {
  type TaskItem,
  type TaskRunView,
  taskItems,
  taskTabName,
  useTasks,
} from '../hooks/use-tasks'
import { useUserTasks } from '../hooks/use-user-tasks'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { copyText } from '../utils/copy-text'
import { sendToAgent } from '../utils/send-to-agent'
import { serverErrorText } from '../utils/server-error'
import {
  taskFailureMessage,
  taskRunOutput,
} from '../utils/task-failure-message'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { CHAT_VIEW_ID } from '../view-ids'
import {
  type AgentPaneChoice,
  AgentPanePicker,
  agentPanes,
  rememberAgent,
  rememberedAgent,
} from './agent-pane-picker'
import { PaneDirHeader, ViewMessage } from './pane-dir-header'
import { TaskRow } from './task-row'
import { Banner } from './ui/banner'
import { IconButton } from './ui/button'
import { SkeletonLines } from './ui/skeleton'
import { useUserTaskDelete } from './user-task-delete'
import { UserTaskEditor } from './user-task-editor'

// What a refused Run tells, by the server's code
const RUN_ERRORS: Record<string, MessageKey> = {
  no_client: 'tasks.runError.noClient',
  unsupported_shell: 'tasks.runError.unsupportedShell',
  shell_busy: 'tasks.runError.shellBusy',
  task_not_found: 'tasks.runError.notFound',
  unknown_task_kind: 'tasks.runError.unknownKind',
  tab_gone: 'tasks.runError.tabGone',
  invalid_task: 'tasks.runError.invalidTask',
  invalid_root: 'tasks.runError.invalidRoot',
}

// The editor open: a task to change, or a new one (null), filled from a
// listed task when saved as the user's
type Editing = {
  task: UserTask | null
  initial?: { name: string; command: string }
}

const LIST_ERRORS: Record<number, MessageKey> = {
  400: 'tasks.listError.notFound',
  403: 'tasks.listError.forbidden',
  501: 'tasks.listError.unsupported',
}

// Tasks: what the pane's root offers to run (package.json scripts, Makefile
// targets, other build tools' and task runners' tasks, the user's tasks),
// each run in a tab at that root, and the output of a finished run sent to
// an agent pane. A full client only. Each section folds from its header.
// A row's menu copies what it runs and saves it as the user's task; the
// user's own are added, edited and deleted here as in Settings.
export function TasksView({
  session,
  mux,
  readOnly,
  notify,
  sessions,
  openTab,
  refreshSessions,
}: ViewProps) {
  const { settings } = useSettings()
  const { t, locale } = useT()
  const { listComma } = LANGUAGES[locale]
  const { data, error, loading, runs, reload, run } = useTasks(session.paneId)
  const [filter, setFilter] = useState('')
  const { isCollapsed, toggle } = useTaskGroupsCollapsed()
  // Each header's count describes its collapse button
  const countId = useId()
  const [starting, setStarting] = useState<string | null>(null)
  const [sending, setSending] = useState<string | null>(null)
  const [picking, setPicking] = useState<{
    item: TaskItem
    run: TaskRunView
  } | null>(null)
  const canSend = !!mux.caps.paneText && !!mux.caps.agentChat
  const groupId = session.groupId ?? ''
  // The user's tasks change where the server has them, for a full client,
  // and not when a newer Termote saved them (as in Settings)
  const userTasks = useUserTasks()
  const { refresh: refreshUserTasks } = userTasks
  const canWrite = !!mux.caps.userTasks && !readOnly && !userTasks.readOnly
  const [editing, setEditing] = useState<Editing | null>(null)
  const deleter = useUserTaskDelete(userTasks.remove, {
    onDeleted: (task) => {
      notify(t('settings.deleted', { name: visibleUnsafe(task.name) }), {
        variant: 'success',
      })
      void reload()
    },
    onFailed: (text) => notify(text, { variant: 'danger' }),
  })

  // Whether a newer Termote saved them (readOnly) is in the store's read
  useEffect(() => {
    void refreshUserTasks()
  }, [refreshUserTasks])

  if (!session.paneId)
    return <SkeletonLines label={t('tasks.loading')} className="flex-1" />

  const onRun = async (item: TaskItem, newTab = false) => {
    setStarting(item.key)
    try {
      const start = await run(item, newTab)
      void refreshSessions?.()
      notify(t('tasks.running', { name: taskTabName(item) }), {
        variant: 'success',
        action: {
          label: t('tasks.open'),
          onClick: () => openTab?.(start.tabId, start.paneId),
        },
      })
    } catch (err) {
      const code = err instanceof RequestError ? err.code : ''
      if (code === 'task_running') {
        notify(t('tasks.alreadyRunning'), {
          action: {
            label: t('tasks.runInNewTab'),
            onClick: () => void onRun(item, true),
          },
        })
      } else if (err instanceof RequestError && err.root) {
        notify(t('tasks.rootChanged'), {
          variant: 'warning',
        })
      } else {
        if (code === 'task_not_found' || code === 'unknown_task_kind')
          void reload()
        notify(t(RUN_ERRORS[code] ?? 'tasks.runFailed'), {
          variant: 'danger',
        })
      }
    } finally {
      setStarting(null)
    }
  }

  // The output of r, between its markers, as one message to the agent pane
  // root: the root the task was listed in
  const send = async (
    item: TaskItem,
    r: TaskRunView,
    to: AgentPaneChoice,
    root: string,
  ) => {
    rememberAgent(groupId, to.paneId)
    setPicking(null)
    setSending(item.key)
    const openChat = {
      label: t('tasks.openChat'),
      onClick: () => openTab?.(to.sessionId, to.paneId, CHAT_VIEW_ID),
    }
    try {
      const text = await fetchPaneText(r.paneId, settings.taskHistoryLines)
      const output = taskRunOutput(text.text, r.nonce)
      if (!output) {
        notify(t('tasks.outputGone'), {
          variant: 'warning',
        })
        return
      }
      const message = taskFailureMessage({
        label: item.label,
        root,
        code: r.state === 'exited' ? r.code : undefined,
        output,
      })
      await sendToAgent(to.paneId, message)
      notify(t('tasks.sent', { agent: agentLabel(to.agentName) }), {
        variant: 'success',
        action: openChat,
      })
    } catch (err) {
      notify(
        err instanceof RequestError
          ? t('tasks.notSent', { message: serverErrorText(err, t) })
          : t('tasks.sendFailed'),
        { variant: 'danger', action: openChat },
      )
    } finally {
      setSending(null)
    }
  }

  const onCopy = async (text: string) => {
    const ok = (await copyText(text)) === 'ok'
    notify(t(ok ? 'tasks.copied' : 'tasks.copyFailed'), {
      variant: ok ? 'success' : 'danger',
    })
  }

  const onSend = (item: TaskItem, r: TaskRunView, root: string) => {
    const choices = agentPanes(sessions ?? [], r.paneId)
    const last = rememberedAgent(groupId)
    const known = choices.find((c) => c.paneId === last)
    if (known) void send(item, r, known, root)
    else setPicking({ item, run: r })
  }

  if (!data) {
    if (error) {
      const status = error instanceof RequestError ? error.status : 0
      return (
        <ViewMessage>
          {t(LIST_ERRORS[status] ?? 'tasks.listFailed')}
        </ViewMessage>
      )
    }
    return <SkeletonLines label={t('tasks.loading')} className="flex-1" />
  }

  const items = taskItems(data, locale)
  const needle = filter.trim().toLowerCase()
  const shown = (list: TaskItem[]) =>
    needle
      ? list.filter(
          (task) =>
            task.name.toLowerCase().includes(needle) ||
            task.command.toLowerCase().includes(needle),
        )
      : list
  // Sections: id (what is folded), title, the tasks the filter shows
  const groups: [string, string, TaskItem[]][] = [
    [
      'script',
      t('tasks.group.scripts', { tool: data.packageManager || 'npm' }),
      shown(items.scripts),
    ],
    ['make', t('tasks.group.make', { file: data.makefile }), shown(items.make)],
    ...items.tools.map((g): [string, string, TaskItem[]] => [
      g.id,
      g.title,
      shown(g.items),
    ]),
    ['user', t('tasks.group.user'), shown(items.user)],
  ]
  // The folder's own tasks; the user's section shows even without any
  const found =
    items.scripts.length +
    items.make.length +
    items.tools.reduce((n, g) => n + g.items.length, 0)
  const total = found + items.user.length
  // A listed user task as the store has it (its updated, for a write)
  const userTask = (item: TaskItem) =>
    data.userTasks.find((u) => u.id === item.id) as UserTask

  return (
    <div className="flex min-h-0 flex-1 flex-col" data-testid="tasks-view">
      <PaneDirHeader
        root={data.root}
        onRefresh={() => void reload()}
        refreshing={loading}
      />
      {data.tooLarge.length > 0 && (
        <Banner variant="warning" live={false}>
          {t('tasks.tooLarge', { files: data.tooLarge.join(listComma) })}
        </Banner>
      )}
      {data.unreadable.length > 0 && (
        <Banner variant="warning" live={false}>
          {t('tasks.unreadable', { files: data.unreadable.join(listComma) })}
        </Banner>
      )}
      {total > 0 && (
        <div className="shrink-0 border-b border-border px-3 py-1.5">
          <input
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={t('tasks.filterTasks')}
            aria-label={t('tasks.filterTasks')}
            className="h-8 w-full rounded-control border border-border bg-surface px-2 text-sm text-fg pointer-coarse:h-touch"
          />
        </div>
      )}
      <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden">
        {found === 0 && (
          <p className="px-3 py-2 text-sm text-fg-muted">{t('tasks.none')}</p>
        )}
        {groups
          // A filter shows every section with a match; the user's always
          .filter(([id, , list]) => list.length > 0 || id === 'user')
          .map(([id, title, list]) => {
            const open = !!needle || !isCollapsed(id)
            const user = id === 'user'
            return (
              <section key={id} aria-label={title}>
                {/* The count ends every header at the rows' right edge (their
                    px-3), in line with their Run; My tasks' + sits before it */}
                <div className="flex items-center gap-1 bg-surface pr-3 text-[11px] font-medium text-fg-muted">
                  <h3 className="min-w-0 flex-1">
                    <button
                      type="button"
                      aria-expanded={open}
                      aria-describedby={`${countId}-${id}`}
                      disabled={!!needle}
                      onClick={() => toggle(id)}
                      className="flex w-full items-center gap-1.5 bg-surface py-1 pl-3 text-left uppercase tracking-wide hover:text-fg pointer-coarse:min-h-touch"
                    >
                      <ChevronDown
                        size={12}
                        aria-hidden="true"
                        className={`shrink-0 transition-transform duration-(--duration-fast) ease-standard ${open ? '' : '-rotate-90'}`}
                      />
                      <span className="min-w-0 flex-1 truncate">{title}</span>
                    </button>
                  </h3>
                  {user && canWrite && (
                    <IconButton
                      size="sm"
                      aria-label={t('tasks.user.add')}
                      title={t('tasks.user.add')}
                      onClick={() => setEditing({ task: null })}
                    >
                      <Plus size={15} aria-hidden="true" />
                    </IconButton>
                  )}
                  <span
                    id={`${countId}-${id}`}
                    className="shrink-0 tabular-nums"
                    data-testid="task-group-count"
                  >
                    {list.length}
                  </span>
                </div>
                {open && user && items.user.length === 0 && (
                  <p className="border-b border-border px-3 py-2 text-[12px] text-fg-muted">
                    {t(canWrite ? 'tasks.user.emptyAdd' : 'tasks.user.empty')}
                  </p>
                )}
                {open && list.length > 0 && (
                  <ul>
                    {list.map((item) => (
                      <TaskRow
                        key={item.key}
                        item={item}
                        run={runs[item.key]}
                        starting={starting === item.key}
                        sending={sending === item.key}
                        canSend={canSend}
                        onRun={() => void onRun(item)}
                        onOpen={() => {
                          const r = runs[item.key]
                          openTab?.(r.tabId, r.paneId)
                        }}
                        onSend={() => onSend(item, runs[item.key], data.root)}
                        onCopy={(text) => void onCopy(text)}
                        // The invocation, not the script's body: run from a
                        // shell, a body may miss node_modules/.bin and the
                        // pre/post hooks
                        onSaveAsMine={
                          canWrite
                            ? () =>
                                setEditing({
                                  task: null,
                                  initial: {
                                    name: item.name,
                                    command: item.label,
                                  },
                                })
                            : undefined
                        }
                        onEdit={
                          canWrite
                            ? () => setEditing({ task: userTask(item) })
                            : undefined
                        }
                        onDelete={
                          canWrite
                            ? () => deleter.ask(userTask(item))
                            : undefined
                        }
                      />
                    ))}
                  </ul>
                )}
              </section>
            )
          })}
        {data.skipped > 0 && (
          <p className="px-3 py-2 text-[12px] text-fg-muted">
            {t('tasks.skipped', { count: data.skipped })}
          </p>
        )}
      </div>
      {editing && (
        <UserTaskEditor
          task={editing.task}
          initial={editing.initial}
          onSaved={() => void reload()}
          onClose={() => setEditing(null)}
        />
      )}
      {deleter.dialog}
      <AgentPanePicker
        isOpen={!!picking}
        choices={picking ? agentPanes(sessions ?? [], picking.run.paneId) : []}
        onPick={(c) =>
          picking && void send(picking.item, picking.run, c, data.root)
        }
        onClose={() => setPicking(null)}
      />
    </div>
  )
}

export default TasksView
