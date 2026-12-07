import { SquareTerminal } from 'lucide-react'
import { useT } from '../i18n/i18n-context'
import { Button } from './ui/button'

// What covers the terminal while the machine has no session at all: an empty
// terminal with only its cursor looks broken. It offers the way to start one,
// a new group where the backend groups sessions, else a new session; a
// view-only device gets neither.
export function EmptyMachine({
  noun,
  onNewGroup,
  onNewSession,
}: {
  // The backend's name for a group of sessions (groupNoun)
  noun: string
  onNewGroup?: () => void
  onNewSession?: () => void
}) {
  const { t } = useT()
  const canStart = !!(onNewGroup || onNewSession)
  return (
    <div
      data-testid="empty-machine"
      className="absolute inset-0 flex flex-col items-center justify-center gap-3 bg-bg p-6 text-center"
    >
      <SquareTerminal
        size={40}
        strokeWidth={1.5}
        aria-hidden="true"
        className="text-fg-muted"
      />
      <h2 className="m-0 text-lg font-semibold">
        {t('shell.empty.title', { noun })}
      </h2>
      <p className="m-0 max-w-sm text-sm text-fg-muted">
        {canStart ? t('shell.empty.desc', { noun }) : t('shell.empty.descView')}
      </p>
      {onNewGroup ? (
        <Button variant="primary" onClick={onNewGroup}>
          {t('shell.group.new', { noun })}
        </Button>
      ) : (
        onNewSession && (
          <Button variant="primary" onClick={onNewSession}>
            {t('shell.empty.newSession')}
          </Button>
        )
      )}
    </div>
  )
}
