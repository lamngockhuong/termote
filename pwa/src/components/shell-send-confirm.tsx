import { useT } from '../i18n/i18n-context'
import { ConfirmDialog } from './ui/confirm-dialog'

// Asks before a message that starts with "!", which the agent runs as a
// shell command. Drawn by the app, never window.confirm: the desktop app's
// web view on macOS shows no such dialog and answers it "no" at once.
export function ShellSendConfirm({
  message,
  agent,
  onConfirm,
  onCancel,
}: {
  // The message that waits; null while none does
  message: string | null
  agent: string
  onConfirm: () => void
  onCancel: () => void
}) {
  const { t } = useT()
  return (
    <ConfirmDialog
      isOpen={message !== null}
      title={t('chat.composer.shellConfirm', { agent })}
      confirmLabel={t('chat.composer.shellRun')}
      onCancel={onCancel}
      onConfirm={onConfirm}
    >
      <pre className="max-h-60 overflow-auto whitespace-pre-wrap break-words font-mono text-[13px] text-fg">
        {message?.trim()}
      </pre>
    </ConfirmDialog>
  )
}
