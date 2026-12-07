import { useT } from '../i18n/i18n-context'
import type { Outgoing } from '../utils/chat-outgoing'
import { UserText } from './chat-message'
import { ENTER_MESSAGE } from './chat-transcript-list'

// The messages just sent that the transcript does not show yet, drawn as the
// user's own at the end of the conversation: on screen the moment Send is
// pressed, "Sending…" under one until the server has it. The transcript's
// own message takes its place without a second fade.
export function ChatOutgoing({ list }: { list: Outgoing[] }) {
  const { t } = useT()
  if (list.length === 0) return null
  return list.map((o) => (
    <div
      key={o.key}
      data-role="outgoing"
      className={`flex items-end justify-end ${ENTER_MESSAGE}`}
    >
      <div
        aria-busy={o.state === 'sending'}
        className="w-fit min-w-0 max-w-[85%] space-y-1 rounded-control border border-border bg-surface px-3 py-2"
      >
        <UserText text={o.text} />
        {o.state === 'sending' && (
          <p className="chat-outgoing-late text-right text-[12px] text-fg-subtle">
            {t('chat.outgoing.sending')}
          </p>
        )}
      </div>
    </div>
  ))
}
