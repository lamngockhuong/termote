import { SquareTerminal, Trash2 } from 'lucide-react'
import {
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import type { ViewProps } from '../app-views'
import { useChatColumn } from '../hooks/use-chat-column'
import { fetchPaneText } from '../hooks/use-mux-api'
import { useSettings } from '../hooks/use-settings'
import { useT } from '../i18n/i18n-context'
import { secretPromptLine } from '../utils/secret-prompt'
import {
  clearShellRuns,
  recordSentCommand,
  shellRunsClears,
  shellRunsGeneration,
} from '../utils/shell-chat'
import { terminalFontFamily } from '../utils/terminal-font'
import { CopyButton } from './chat-copy-button'
import { OpenTerminalButton } from './open-terminal-button'
import { fitsKeys, typeInPane, useShellRuns } from './shell-chat'
import { Button } from './ui/button'

// The simple mode of commands from Chat (shellChatMode 'simple': Herdr,
// herdr-core), where no backend tells where the cursor is, so no command
// line can be known empty. As a keyboard does, a command is typed with its
// Enter into the pane whatever runs there; Chat refuses only at a password
// prompt it recognises, a line break, or a command the keys route would not
// take. What the pane shows is read back as its text, not per command.

// Lines of the pane's text read and shown
export const SIMPLE_TEXT_LINES = 200
// How often the text is read again while it shows
const POLL_MS = 1000
// How long one read, or the read before a command, may take
const REQUEST_MS = 15_000

// Why a command was not typed: the pane asks for a password (secret), it
// holds a line break (multiline), the keys route would not take it
// (tooLong), the text could not be read or the server refused it before
// typing (failed), or no answer said whether it was typed (unknown)
export type SimpleRefusal =
  | 'secret'
  | 'multiline'
  | 'tooLong'
  | 'failed'
  | 'unknown'

// Types command, then Enter, into the pane, and keeps it as a sent command
// (recordSentCommand): after a read that found no password prompt at the
// pane's end. The line can change between that read and the typing: a
// guard, not a proof. A command whose typing a sign-out that cleared the
// device, or Clear, overtook is not kept. typed runs once it is in the pane,
// before it is kept.
export async function runSimpleCommand(
  paneId: string,
  command: string,
  typed?: () => void,
): Promise<SimpleRefusal | null> {
  if (/[\r\n]/.test(command)) return 'multiline'
  if (!fitsKeys(`${command}\r`)) return 'tooLong'
  const gen = shellRunsGeneration()
  const cleared = shellRunsClears(paneId)
  try {
    const { text } = await fetchPaneText(
      paneId,
      SIMPLE_TEXT_LINES,
      AbortSignal.timeout(REQUEST_MS),
    )
    if (secretPromptLine(text) !== null) return 'secret'
  } catch {
    return 'failed'
  }
  const outcome = await typeInPane(paneId, `${command}\r`)
  if (outcome === 'refused') return 'failed'
  if (outcome === 'unknown') return 'unknown'
  typed?.()
  if (gen === shellRunsGeneration() && cleared === shellRunsClears(paneId)) {
    recordSentCommand(paneId, command)
  }
  return null
}

// The pane's text, read every POLL_MS while this shows and the page is in
// front, and at once after each command sent from here. A read that fails
// keeps what was shown; the next one tries again.
function usePaneText(paneId: string, sent: number): string | null {
  const [text, setText] = useState<{ pane: string; text: string } | null>(null)
  useEffect(() => {
    let stopped = false
    let timer: ReturnType<typeof setTimeout> | undefined
    const ctrl = new AbortController()
    const read = async () => {
      if (document.visibilityState === 'visible') {
        const readCtrl = new AbortController()
        const abortRead = () => readCtrl.abort()
        ctrl.signal.addEventListener('abort', abortRead)
        const deadline = setTimeout(abortRead, REQUEST_MS)
        try {
          const got = await fetchPaneText(
            paneId,
            SIMPLE_TEXT_LINES,
            readCtrl.signal,
          )
          if (stopped) return
          setText({ pane: paneId, text: got.text })
        } catch {
          if (stopped) return
        } finally {
          clearTimeout(deadline)
          ctrl.signal.removeEventListener('abort', abortRead)
        }
      }
      timer = setTimeout(read, POLL_MS)
    }
    // The shell echoes a command a moment after it was typed
    timer = setTimeout(read, sent > 0 ? 300 : 0)
    return () => {
      stopped = true
      ctrl.abort()
      clearTimeout(timer)
    }
  }, [paneId, sent])
  return text?.pane === paneId ? text.text : null
}

interface SimpleShellChatProps extends ViewProps {
  paneId: string
  // The composer under the text (start an agent, or send another command)
  composer: ReactNode
}

// The Chat view of a pane with no agent where commands were sent from it in
// the simple mode: what the pane shows, and the composer under it.
export function SimpleShellChat({
  paneId,
  composer,
  showView,
}: SimpleShellChatProps) {
  const { t } = useT()
  const { terminalFont } = useSettings().settings
  const column = useChatColumn()
  const runs = useShellRuns(paneId)
  const last = runs[runs.length - 1]
  const text = usePaneText(paneId, last?.id ?? 0)
  const shown = (text ?? '').replace(/\s+$/, '')
  const boxRef = useRef<HTMLElement>(null)
  const textRef = useRef<HTMLPreElement>(null)
  const stuckRef = useRef(true)
  // Follows the text while it is scrolled to its end
  // biome-ignore lint/correctness/useExhaustiveDependencies: follows each new text
  useLayoutEffect(() => {
    const box = boxRef.current
    if (box && stuckRef.current) box.scrollTop = box.scrollHeight
  }, [shown])
  // A narrower view, or another chat width, wraps the text onto more lines
  // with no new text, and a taller composer leaves the view less room: one
  // at its end stays there
  useEffect(() => {
    const box = boxRef.current
    const lines = textRef.current
    if (!box || !lines || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => {
      if (stuckRef.current) box.scrollTop = box.scrollHeight
    })
    ro.observe(box)
    ro.observe(lines)
    return () => ro.disconnect()
  }, [])
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-2 border-b border-border px-3 py-1.5 text-[12px] text-fg-muted">
        <SquareTerminal size={14} aria-hidden="true" />
        <span className="min-w-0 flex-1 truncate">
          {t('chat.shell.simpleTitle')}
        </span>
        <CopyButton text={() => shown} label={t('chat.shell.copy')} />
        <OpenTerminalButton showView={showView} />
        <Button
          size="sm"
          variant="ghost"
          onClick={() => clearShellRuns(paneId)}
        >
          <Trash2 size={14} aria-hidden="true" />
          {t('chat.shell.clear')}
        </Button>
      </div>
      {/* The pane's text in the terminal's font (the prompt's icons too),
          in the Chat view's column (Settings → Appearance → Chat width):
          a line wider than the column wraps onto the next one. The whole
          view scrolls, its scrollbar taking room on both sides so the
          column stays centered, in line with the composer's under it */}
      <section
        ref={boxRef}
        aria-label={t('chat.shell.name')}
        data-shell-scroll=""
        onScroll={(e) => {
          const el = e.currentTarget
          stuckRef.current =
            el.scrollHeight - el.scrollTop - el.clientHeight < 24
        }}
        className={`min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 py-3 ${column ? '[scrollbar-gutter:stable_both-edges]' : ''}`}
      >
        <pre
          ref={textRef}
          data-shell-text=""
          style={{ fontFamily: terminalFontFamily(terminalFont) }}
          className={`text-[13px] leading-snug text-fg whitespace-pre-wrap [overflow-wrap:anywhere] ${column}`}
        >
          {text === null ? t('chat.shell.reading') : shown}
        </pre>
      </section>
      {/* The composer fills the same column, its edges in line with the
          text's */}
      <div className="px-3">
        <div data-shell-composer="" className={`flex justify-center ${column}`}>
          {composer}
        </div>
      </div>
    </div>
  )
}
