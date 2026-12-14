import { CircleStop, SendHorizontal, Trash2 } from 'lucide-react'
import {
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react'
import type { ViewProps } from '../app-views'
import {
  fetchPaneText,
  type KeysOutcome,
  PANE_TEXT_LINES,
  typeKeys,
} from '../hooks/use-mux-api'
import { useSettings } from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import { isSendKey } from '../utils/send-key'
import {
  addShellRun,
  atEmptyPrompt,
  clearShellRuns,
  commandOutput,
  type ShellRun,
  screenTail,
  shellRuns,
  shellRunsGeneration,
  subscribeShellRuns,
  updateShellRun,
} from '../utils/shell-chat'
import { OpenTerminalButton } from './open-terminal-button'
import { Button, IconButton } from './ui/button'

// How often a running command's output is read again
const POLL_MS = 1000
// Reads after which a command whose echo is not in the text (the screen was
// cleared) is given up once the shell waits again
const LOST_AFTER = 3

// The runs of a pane, as they change
export function useShellRuns(paneId: string): ShellRun[] {
  return useSyncExternalStore(
    (l) => subscribeShellRuns(paneId, l),
    () => shellRuns(paneId),
  )
}

// Lines read to see the pane's command line before a command is typed
const PROMPT_LINES = 50

// Types raw input into the pane itself, through the server (POST
// panes/{id}/keys: that pane exactly, whichever one a terminal shows, a
// tmux pane by its %N): typed, refused before typing, or unknown
export function typeInPane(paneId: string, data: string): Promise<KeysOutcome> {
  return typeKeys(paneId, data)
}

// Why a command was not run: the pane's command line seems to hold text
// (or ends in no prompt Chat knows), the server refused it before typing
// (failed), or no answer said whether it was typed (unknown)
export type RunRefusal = 'pending' | 'failed' | 'unknown'

// Types command into the pane, then Enter, and keeps it as a run: only once
// the pane's last line seems an empty prompt (atEmptyPrompt), so the command
// is not added to text already there. A run typed after a sign-out that
// cleared the device began is not kept.
export async function runShellCommand(
  paneId: string,
  command: string,
): Promise<RunRefusal | null> {
  const gen = shellRunsGeneration()
  try {
    const { text } = await fetchPaneText(paneId, PROMPT_LINES)
    if (!atEmptyPrompt(text)) return 'pending'
  } catch {
    return 'failed'
  }
  const outcome = await typeInPane(paneId, `${command}\r`)
  if (outcome === 'refused') return 'failed'
  if (outcome === 'unknown') return 'unknown'
  if (gen === shellRunsGeneration()) addShellRun(paneId, command)
  return null
}

// Reads the output of the pane's last run while it is not done; true once
// a read since this view showed found it still running (its echo there, the
// shell not back at its prompt), so that what is typed reaches it
function useRunOutput(
  paneId: string,
  run: ShellRun | undefined,
  idle: boolean,
): boolean {
  const [seen, setSeen] = useState<string | null>(null)
  const idleRef = useRef(idle)
  idleRef.current = idle
  const id = run && !run.done ? run.id : null
  const command = run?.command ?? ''
  useEffect(() => {
    if (id === null) return
    let stopped = false
    let misses = 0
    let timer: ReturnType<typeof setTimeout> | undefined
    const ctrl = new AbortController()
    const read = async () => {
      // The shell seen waiting before this read was asked: its text then
      // shows all a finished command printed
      const idleBefore = idleRef.current
      try {
        const { text } = await fetchPaneText(
          paneId,
          PANE_TEXT_LINES,
          ctrl.signal,
        )
        if (stopped) return
        const out = commandOutput(text, command, idleBefore)
        if (out.found) {
          misses = 0
          updateShellRun(paneId, id, { output: out.output, done: out.done })
          if (out.done) return
          setSeen(`${paneId}\n${id}`)
        } else if (++misses >= LOST_AFTER && idleBefore) {
          // What the screen shows is kept, its start unknown
          updateShellRun(paneId, id, {
            output: screenTail(text),
            done: true,
            lost: true,
          })
          return
        }
      } catch {
        if (stopped) return
      }
      timer = setTimeout(read, POLL_MS)
    }
    // The shell echoes the command a moment after it was typed
    timer = setTimeout(read, 300)
    return () => {
      stopped = true
      ctrl.abort()
      clearTimeout(timer)
      // Another pane or run: what was seen holds for this one no longer
      setSeen(null)
    }
  }, [paneId, id, command])
  return id !== null && seen === `${paneId}\n${id}`
}

interface ShellChatProps extends ViewProps {
  paneId: string
  // The pane shows its shell, waiting for a command
  idle: boolean
  // Types raw input into the pane (typeInPane)
  type: (data: string) => Promise<KeysOutcome>
  // The composer under the runs while the shell waits (start an agent, or
  // run another command)
  composer: ReactNode
}

// The Chat view of a pane with no agent where commands were run from it:
// each command and what it printed, and under them the composer, or while
// a command runs, a box that types into it and a Ctrl+C.
export function ShellChat({
  paneId,
  idle,
  type,
  composer,
  showView,
}: ShellChatProps) {
  const { t } = useT()
  const runs = useShellRuns(paneId)
  const last = runs[runs.length - 1]
  const seen = useRunOutput(paneId, last, idle)
  const running = !!last && !last.done
  const listRef = useRef<HTMLDivElement>(null)
  const stuckRef = useRef(true)
  // Follows the output while the list is scrolled to its end
  useLayoutEffect(() => {
    const list = listRef.current
    if (list && stuckRef.current) list.scrollTop = list.scrollHeight
  })
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-2 border-b border-border px-3 py-1.5 text-[12px] text-fg-muted">
        <span className="min-w-0 flex-1 truncate">{t('chat.shell.title')}</span>
        <OpenTerminalButton showView={showView} />
        <Button
          size="sm"
          variant="ghost"
          onClick={() => clearShellRuns(paneId)}
          disabled={running}
        >
          <Trash2 size={14} aria-hidden="true" />
          {t('chat.shell.clear')}
        </Button>
      </div>
      <div
        ref={listRef}
        role="log"
        aria-label={t('chat.shell.title')}
        onScroll={(e) => {
          const el = e.currentTarget
          stuckRef.current =
            el.scrollHeight - el.scrollTop - el.clientHeight < 24
        }}
        className="min-h-0 flex-1 overflow-y-auto px-3 py-3"
      >
        <div className="mx-auto flex max-w-3xl flex-col gap-3">
          {runs.map((run) => (
            <RunEntry key={run.id} run={run} />
          ))}
        </div>
      </div>
      <div className="mx-auto w-full max-w-3xl">
        {running ? (
          // Its own box per run: a draft never goes to another one
          <RunningInput
            key={`${paneId}\n${last.id}`}
            type={type}
            ready={seen}
          />
        ) : (
          <div className="flex justify-center">{composer}</div>
        )}
      </div>
    </div>
  )
}

function RunEntry({ run }: { run: ShellRun }) {
  const { t } = useT()
  return (
    <div data-shell-run={run.id} className="flex flex-col gap-1">
      <div className="self-end max-w-[90%] rounded-panel bg-accent/10 px-3 py-1.5 font-mono text-[0.875em] text-fg whitespace-pre-wrap break-all">
        <span aria-hidden="true" className="select-none text-fg-subtle">
          ${' '}
        </span>
        {run.command}
      </div>
      {run.output !== '' && (
        <pre className="max-h-[60vh] overflow-auto rounded-panel border border-border bg-surface px-3 py-2 font-mono text-[0.8em] leading-snug text-fg whitespace-pre-wrap break-all">
          {run.output}
        </pre>
      )}
      <p className="flex items-center gap-1.5 text-[12px] text-fg-subtle">
        {!run.done && (
          <span
            aria-hidden="true"
            className="size-1.5 animate-pulse rounded-full bg-warning"
          />
        )}
        {run.lost
          ? t('chat.shell.lost')
          : run.done
            ? run.output === ''
              ? t('chat.shell.noOutput')
              : null
            : t('chat.shell.running')}
      </p>
    </div>
  )
}

// While a command runs: what is typed goes to it (an answer, a password
// prompt reads it as typed), Ctrl+C stops it. Both wait until a read found
// it still running (ready). One key at a time: while a reply is on its
// way nothing else is sent and the box is not edited, so what is cleared
// after is only what was sent. A key not typed says so, and one whose
// outcome no answer told says to look at the terminal before sending again.
function RunningInput({
  type,
  ready,
}: {
  type: (data: string) => Promise<KeysOutcome>
  ready: boolean
}) {
  const { t } = useT()
  const enterSends = useSettings().settings.chatSendKey === 'enter'
  const [text, setText] = useState('')
  // What the last key typed came to, when not typed
  const [failed, setFailed] = useState<KeysOutcome | null>(null)
  // A key on its way: nothing else is sent, the box is not edited (the
  // ref holds a second press in the same render too)
  const [sending, setSending] = useState(false)
  const sendingRef = useRef(false)
  const typeIt = async (data: string) => {
    if (!ready || sendingRef.current) return false
    sendingRef.current = true
    setSending(true)
    const outcome = await type(data)
    sendingRef.current = false
    setSending(false)
    setFailed(outcome === 'typed' ? null : outcome)
    return outcome === 'typed'
  }
  const send = async () => {
    if (await typeIt(`${text}\r`)) setText('')
  }
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (!isSendKey(e, enterSends)) return
    e.preventDefault()
    void send()
  }
  return (
    <div className="m-2">
      {failed && (
        <p role="alert" className="px-1 pb-1 text-[12px] text-danger">
          {t(
            failed === 'unknown' ? 'chat.shell.unknown' : 'chat.shell.notSent',
          )}
        </p>
      )}
      <div className="flex items-end gap-1 rounded-panel border border-border-strong bg-surface-raised p-1 focus-within:border-accent ui-terminal:bg-bg">
        <textarea
          aria-label={t('chat.shell.input')}
          placeholder={t(ready ? 'chat.shell.input' : 'chat.shell.checking')}
          value={text}
          rows={1}
          readOnly={sending}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onKeyDown}
          className="block min-w-0 flex-1 resize-none border-0 bg-transparent px-2 py-1.5 font-mono text-[14px] text-fg placeholder:text-fg-subtle focus:outline-hidden"
        />
        <Button
          size="sm"
          variant="ghost"
          disabled={!ready || sending}
          onClick={() => void typeIt('\x03')}
        >
          <CircleStop size={14} aria-hidden="true" />
          {t('chat.shell.stop')}
        </Button>
        <IconButton
          aria-label={t('chat.composer.send')}
          title={t('chat.composer.send')}
          variant="primary"
          disabled={!ready || sending}
          onClick={send}
        >
          <SendHorizontal size={18} aria-hidden="true" />
        </IconButton>
      </div>
    </div>
  )
}
