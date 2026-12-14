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
  anchorOf,
  clearShellRuns,
  commandOutput,
  isKnownPrompt,
  isPromptAgain,
  promptLine,
  type RunAnchor,
  type ShellRun,
  screenTail,
  shellRuns,
  shellRunsGeneration,
  subscribeShellRuns,
  updateShellRun,
  wholeHistory,
} from '../utils/shell-chat'
import { byteLength } from './chat-composer'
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

// The most bytes the keys route takes in one request (server maxKeysLen),
// the Enter after a command or reply included, and the most its JSON body
// may take (server maxJSONBody): "\\", '"' and control characters take
// more there
export const MAX_KEYS_BYTES = 4096
const MAX_KEYS_BODY = 8192
// How long the read before a command, and the typing, may take: the
// composer waits for them, and a typing cut short is an unknown outcome
const REQUEST_MS = 15_000

// Whether data fits in one keys request: its bytes, and its body as sent
export const fitsKeys = (data: string) =>
  byteLength(data) <= MAX_KEYS_BYTES &&
  byteLength(JSON.stringify({ keys: data })) <= MAX_KEYS_BODY
// tmux refuses keys that start with "-" (send-keys would read them as a
// flag): such a command or reply is not sent, and Chat says why
export const startsWithDash = (data: string) => data.startsWith('-')

// Types raw input into the pane itself, through the server (POST
// panes/{id}/keys: that pane exactly, whichever one a terminal shows, a
// tmux pane by its %N): typed, refused before typing, or unknown
export function typeInPane(paneId: string, data: string): Promise<KeysOutcome> {
  return typeKeys(paneId, data, AbortSignal.timeout(REQUEST_MS))
}

// Why a command was not run: the cursor is not at the end of the pane's
// last line, or the server did not say where it is (pending), the server
// refused it before typing (failed), no answer said whether it was typed
// (unknown), it is longer than the keys route takes (tooLong), or it starts
// with "-", which tmux refuses (dash)
export type RunRefusal = 'pending' | 'failed' | 'unknown' | 'tooLong' | 'dash'

// The command line is not one the user confirmed empty: line is what it
// shows, to ask about
export interface RunConfirm {
  confirm: string
}

// Types command into the pane, then Enter, and keeps it as a run: only when
// the cursor sits at the end of the pane's last line (the server reads it,
// tmux only) and that line is exactly one the user confirmed empty
// (rememberPrompt). A line it does not know comes back to ask about: text
// typed after a prompt cannot be told from the prompt by its shape ("ready:
// echo >"), and the command must never join it. confirmed: the line the
// user just confirmed, which the pane must show exactly (another line, even
// one confirmed before, is asked about again). A run typed after a sign-out
// that cleared the device began is not kept.
export async function runShellCommand(
  paneId: string,
  command: string,
  confirmed?: string,
): Promise<RunRefusal | RunConfirm | null> {
  if (!fitsKeys(`${command}\r`)) return 'tooLong'
  if (startsWithDash(command)) return 'dash'
  const gen = shellRunsGeneration()
  let anchor: RunAnchor
  try {
    // As many lines as the output's reads: the prompt's line number is
    // theirs too while the pane's history fits in them
    const read = await fetchPaneText(
      paneId,
      PANE_TEXT_LINES,
      AbortSignal.timeout(REQUEST_MS),
    )
    const line = promptLine(read.text)
    if (read.cursor?.atEnd !== true || line === '') return 'pending'
    const known =
      confirmed === undefined ? isKnownPrompt(paneId, line) : line === confirmed
    if (!known) return { confirm: line }
    anchor = anchorOf(read.text, wholeHistory(read))
  } catch {
    return 'failed'
  }
  const outcome = await typeInPane(paneId, `${command}\r`)
  if (outcome === 'refused') return 'failed'
  if (outcome === 'unknown') return 'unknown'
  if (gen === shellRunsGeneration()) addShellRun(paneId, command, anchor)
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
  const prompt = run?.prompt ?? ''
  // As JSON: [""] (one blank line above the prompt) is not []
  const before = JSON.stringify(run?.before ?? [])
  const index = run?.index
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
      // Each read ends after REQUEST_MS, a body that stalls too: the next
      // one is asked as after a failed read
      const readCtrl = new AbortController()
      const abortRead = () => readCtrl.abort()
      ctrl.signal.addEventListener('abort', abortRead)
      const deadline = setTimeout(abortRead, REQUEST_MS)
      try {
        const got = await fetchPaneText(
          paneId,
          PANE_TEXT_LINES,
          readCtrl.signal,
        )
        const { text, cursor } = got
        if (stopped) return
        // The shell waits, both when the read was asked and now that it
        // answered, and the cursor sits at the end of the last line: only
        // then can that line be the prompt it came back to. A script, a
        // read or a continuation keeps the pane's shell, so idle alone
        // never ends a run
        const atPrompt = idleBefore && idleRef.current && cursor?.atEnd === true
        const anchor = {
          prompt,
          before: JSON.parse(before) as string[],
          index,
        }
        const out = commandOutput(
          text,
          command,
          anchor,
          atPrompt,
          wholeHistory(got),
        )
        if (out.found) {
          misses = 0
          updateShellRun(paneId, id, { output: out.output, done: out.done })
          if (out.done) return
          setSeen(`${paneId}\n${id}`)
        } else {
          // Not confirmed running by this read: what is typed waits for one
          // that is. Whether it is lost is decided apart
          setSeen(null)
          if (
            ++misses >= LOST_AFTER &&
            atPrompt &&
            isPromptAgain(promptLine(text), prompt)
          ) {
            // What the screen shows is kept, its start unknown
            updateShellRun(paneId, id, {
              output: screenTail(text),
              done: true,
              lost: true,
            })
            return
          }
        }
      } catch {
        if (stopped) return
        setSeen(null)
      } finally {
        clearTimeout(deadline)
        ctrl.signal.removeEventListener('abort', abortRead)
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
  }, [paneId, id, command, prompt, before, index])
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
        {running ? (
          // A run Chat cannot see end (a prompt it does not know came back):
          // no longer followed, nothing typed, nothing said about its end
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              updateShellRun(paneId, last.id, { done: true, stopped: true })
            }
          >
            <CircleStop size={14} aria-hidden="true" />
            {t('chat.shell.stopTracking')}
          </Button>
        ) : null}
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
          stuckRef.current = atBottom(e.currentTarget)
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

// Scrolled to its end, give or take a few pixels
const atBottom = (el: HTMLElement) =>
  el.scrollHeight - el.scrollTop - el.clientHeight < 24

function RunEntry({ run }: { run: ShellRun }) {
  const { t } = useT()
  // The output box scrolls on its own (at most 60vh): it follows what is
  // printed while its reader is at its end, and stays where they scrolled
  // up to otherwise
  const outRef = useRef<HTMLPreElement>(null)
  const stuckRef = useRef(true)
  // biome-ignore lint/correctness/useExhaustiveDependencies: follows each new output
  useLayoutEffect(() => {
    const out = outRef.current
    if (out && stuckRef.current) out.scrollTop = out.scrollHeight
  }, [run.output])
  return (
    <div data-shell-run={run.id} className="flex flex-col gap-1">
      <div className="self-end max-w-[90%] rounded-panel bg-accent/10 px-3 py-1.5 font-mono text-[0.875em] text-fg whitespace-pre-wrap break-all">
        <span aria-hidden="true" className="select-none text-fg-subtle">
          ${' '}
        </span>
        {run.command}
      </div>
      {run.output !== '' && (
        <pre
          ref={outRef}
          onScroll={(e) => {
            stuckRef.current = atBottom(e.currentTarget)
          }}
          className="max-h-[60vh] overflow-auto rounded-panel border border-border bg-surface px-3 py-2 font-mono text-[0.8em] leading-snug text-fg whitespace-pre-wrap break-all"
        >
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
        {run.stopped
          ? t('chat.shell.stopped')
          : run.lost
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

// What the box says when a key was not typed
const KEYS_FAILURE = {
  refused: 'chat.shell.notSent',
  unknown: 'chat.shell.unknown',
  tooLong: 'chat.shell.tooLong',
  dash: 'chat.shell.dash',
} as const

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
  // What the last key typed came to, when not typed, or a reply too long
  const [failed, setFailed] = useState<
    Exclude<KeysOutcome, 'typed'> | 'tooLong' | 'dash' | null
  >(null)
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
    if (!fitsKeys(`${text}\r`)) {
      setFailed('tooLong')
      return
    }
    if (startsWithDash(text)) {
      setFailed('dash')
      return
    }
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
          {t(KEYS_FAILURE[failed])}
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
