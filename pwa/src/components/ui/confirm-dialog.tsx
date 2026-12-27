import {
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
  useEffect,
  useRef,
} from 'react'
import { useIsMobile } from '../../hooks/use-media-query'
import { useT } from '../../i18n/i18n-context'
import { Button } from './button'
import { Sheet } from './sheet'

interface Props {
  isOpen: boolean
  title: ReactNode
  children: ReactNode
  confirmLabel: string
  // Common Cancel when not given
  cancelLabel?: string
  // A destructive action gets the danger colour on its confirm button
  destructive?: boolean
  // The button focused on desktop, so Enter presses it. A second ask that
  // exists to make the user stop and read again passes 'cancel'.
  defaultAction?: 'confirm' | 'cancel'
  // Without it the confirm button shows but cannot be pressed, such as while
  // what it acts on is still being read: the dialog stays open as the
  // content changes
  onConfirm: (() => void) | undefined
  onCancel: () => void
  // As Sheet's: for a confirm that removes the button that opened the dialog
  focusFallback?: RefObject<HTMLElement | null>
}

// Asks before an action that cannot be undone. Escape, the close button, a
// tap on the scrim and Cancel all cancel; only the confirm button confirms.
// On desktop the default button holds focus, so Enter answers the dialog.
export function ConfirmDialog({
  isOpen,
  title,
  children,
  confirmLabel,
  cancelLabel,
  destructive = false,
  defaultAction = 'confirm',
  onConfirm,
  onCancel,
  focusFallback,
}: Props) {
  const { t } = useT()
  const isMobile = useIsMobile()
  const confirmRef = useRef<HTMLButtonElement>(null)
  const cancelRef = useRef<HTMLButtonElement>(null)
  // A held Enter that opened the dialog auto-repeats into the focused button
  // and would click it; block the repeats, a real press is a fresh keydown.
  const confirmDisabled = !onConfirm
  const blockRepeat = (e: KeyboardEvent) => {
    if (e.key === 'Enter' && e.repeat) e.preventDefault()
  }
  // A confirm button that was disabled on open could not take the focus;
  // it gets it once enabled, unless the user has moved the focus meanwhile
  const wasDisabled = useRef(confirmDisabled)
  useEffect(() => {
    const enabled = wasDisabled.current && !confirmDisabled
    wasDisabled.current = confirmDisabled
    if (!enabled || isMobile || defaultAction !== 'confirm') return
    const button = confirmRef.current
    const active = document.activeElement
    if (active === document.body || active === button?.closest('dialog'))
      button?.focus()
  }, [confirmDisabled, isMobile, defaultAction])
  return (
    <Sheet
      isOpen={isOpen}
      onClose={onCancel}
      title={title}
      focusFallback={focusFallback}
      // Not on a phone: focusing a button there draws a focus ring on open
      focusOnOpen={
        isMobile
          ? undefined
          : () =>
              (defaultAction === 'cancel'
                ? cancelRef
                : confirmRef
              ).current?.focus()
      }
    >
      <div className="flex flex-col gap-4 p-4">
        <div className="text-sm text-fg-muted">{children}</div>
        <div className="flex justify-end gap-2">
          <Button ref={cancelRef} onKeyDown={blockRepeat} onClick={onCancel}>
            {cancelLabel ?? t('common.cancel')}
          </Button>
          <Button
            ref={confirmRef}
            onKeyDown={blockRepeat}
            variant={destructive ? 'danger' : 'primary'}
            disabled={confirmDisabled}
            onClick={onConfirm}
            className={destructive ? 'border border-danger/40 bg-danger/5' : ''}
          >
            {confirmLabel}
          </Button>
        </div>
      </div>
    </Sheet>
  )
}
