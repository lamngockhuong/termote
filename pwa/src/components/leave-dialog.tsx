import { useSyncExternalStore } from 'react'
import { useT } from '../i18n/i18n-context'
import {
  answerLeave,
  isAskingLeave,
  subscribeLeave,
} from '../utils/leave-guard'
import { ConfirmDialog } from './ui/confirm-dialog'

// The question of confirmLeave (utils/leave-guard.ts)
export function LeaveDialog() {
  const { t } = useT()
  const asking = useSyncExternalStore(subscribeLeave, isAskingLeave)
  return (
    <ConfirmDialog
      isOpen={asking}
      title={t('shell.leave.title')}
      confirmLabel={t('shell.leave.confirm')}
      destructive
      defaultAction="cancel"
      onConfirm={() => answerLeave(true)}
      onCancel={() => answerLeave(false)}
    >
      {t('shell.leave.body')}
    </ConfirmDialog>
  )
}
