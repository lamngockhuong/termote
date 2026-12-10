import type { ViewProps } from '../app-views'
import { agentLabel } from '../chat-agents'
import { useChatColumn } from '../hooks/use-chat-column'
import type { StartRecord } from '../hooks/use-start-agent'
import { useT } from '../i18n/i18n-context'
import { ChatActivityRow } from './chat-activity-row'
import { CopyButton } from './chat-copy-button'
import { UserText } from './chat-message'
import { OpenTerminalButton } from './open-terminal-button'

// The first message an agent was started with, before its conversation
// shows it: the user's bubble at once, then the working row while the agent
// starts and reads it. A message the pane's shell could not hand to Codex or
// OpenCode (inTerminal) is shown with Copy and the terminal instead, never
// sent from here. working false: the agent asks something (its trust
// dialog, shown by the composer), so no working row hides that.
export function ChatPendingFirst({
  record,
  working = true,
  showView,
}: {
  record: StartRecord
  working?: boolean
  showView: ViewProps['showView']
}) {
  const { t } = useT()
  const column = useChatColumn()
  const agent = agentLabel(record.kind)
  // Shown only for a start with its first message
  const text = record.first as string
  return (
    <section
      aria-label={t('chat.view.conversation')}
      className="flex h-full min-h-0 flex-col overflow-y-auto px-3 py-3"
    >
      <div data-chat-column className={`space-y-3 ${column}`}>
        <div className="flex items-end justify-end gap-2">
          {record.inTerminal && (
            <CopyButton
              text={() => text}
              label={t('chat.message.copyMessage')}
            />
          )}
          <div className="w-fit min-w-0 max-w-[85%] rounded-control border border-border bg-surface px-3 py-2">
            <UserText text={text} />
          </div>
        </div>
        {record.inTerminal ? (
          <div className="flex flex-col items-center gap-3 p-3 text-center text-fg-muted">
            <p>{t('chat.view.inTerminal', { agent })}</p>
            <OpenTerminalButton showView={showView} />
          </div>
        ) : (
          working && <ChatActivityRow activity={null} agent={agent} />
        )}
      </div>
    </section>
  )
}
