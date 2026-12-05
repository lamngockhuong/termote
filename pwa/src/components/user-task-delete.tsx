import { type ReactNode, useState } from 'react'
import { RequestError, type UserTask } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { userTaskErrorText } from '../utils/user-tasks'
import { ConfirmDialog } from './ui/confirm-dialog'

// A delete waiting to be confirmed; again: the task changed on another
// device since it was shown, asked a second time with it as it is now
type Deleting = { task: UserTask; again?: boolean }

interface Options {
  // Deleted, or already gone (deleted on another device: the list is stale)
  onDeleted: (task: UserTask, gone: boolean) => void
  // Refused for another reason, explained
  onFailed: (text: string) => void
  // After any answer (focus goes back somewhere)
  onSettled?: () => void
}

// Deleting a user task after a confirmation, as Settings and the Tasks view
// both do: a task changed elsewhere is asked about again as it is now, one
// already gone counts as deleted. ask opens the dialog, which the caller
// renders.
export function useUserTaskDelete(
  remove: (task: UserTask) => Promise<unknown>,
  { onDeleted, onFailed, onSettled }: Options,
): { ask: (task: UserTask) => void; dialog: ReactNode } {
  const { t } = useT()
  const [deleting, setDeleting] = useState<Deleting | null>(null)

  const confirm = async ({ task }: Deleting) => {
    setDeleting(null)
    try {
      await remove(task)
      onDeleted(task, false)
    } catch (err) {
      if (err instanceof RequestError && err.code === 'conflict' && err.task)
        setDeleting({ task: err.task, again: true })
      else if (err instanceof RequestError && err.code === 'not_found')
        onDeleted(task, true)
      else onFailed(userTaskErrorText(err, t))
    } finally {
      onSettled?.()
    }
  }

  const name = visibleUnsafe(deleting?.task.name ?? '')
  const dialog = (
    <ConfirmDialog
      isOpen={!!deleting}
      title={
        deleting?.again
          ? t('settings.deleteAgain')
          : t('settings.deleteTitle', { name })
      }
      confirmLabel={t('settings.delete')}
      destructive
      defaultAction={deleting?.again ? 'cancel' : 'confirm'}
      onConfirm={() => confirm(deleting as Deleting)}
      onCancel={() => setDeleting(null)}
    >
      <p className="m-0">{t('settings.deleteBody', { name })}</p>
    </ConfirmDialog>
  )

  return { ask: (task) => setDeleting({ task }), dialog }
}
