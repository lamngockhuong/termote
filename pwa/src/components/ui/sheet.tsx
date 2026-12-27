import { X } from 'lucide-react'
import {
  type ReactNode,
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useRef,
} from 'react'
import { useDialogModal } from '../../hooks/use-dialog-modal'
import { useExitTransition } from '../../hooks/use-exit-transition'
import { useIsMobile } from '../../hooks/use-media-query'
import { useRestoreFocus } from '../../hooks/use-restore-focus'
import { useSwipeToClose } from '../../hooks/use-swipe-to-close'
import { useT } from '../../i18n/i18n-context'
import { IconButton } from './button'

interface Props {
  isOpen: boolean
  onClose: () => void
  title: ReactNode
  children: ReactNode
  // Accessible name of the close button; common Close when not given
  closeLabel?: string
  // Extra controls in the header, before the close button
  actions?: ReactNode
  // A control before the title, such as a back button
  leading?: ReactNode
  // A close request (Escape, Android's Back) goes here instead of onClose
  onCancel?: () => void
  className?: string
  // Focuses a control of the content once the sheet is open, instead of the
  // dialog itself. Called in the same commit as the opening, so nothing typed
  // into the control can land between the focus and a selection it sets.
  focusOnOpen?: () => void
  // Set to true before closing to leave focus where an action put it, not
  // on the control that opened the sheet
  keepFocus?: RefObject<boolean>
  // Gets the focus on closing when the control that opened the sheet cannot
  // take it back: an action removed or hid it
  focusFallback?: RefObject<HTMLElement | null>
}

// A modal <dialog>: a bottom sheet on phones, a centred dialog on desktop.
// Escape, the close button, a tap on the scrim and (on phones) a pull down
// close it; focus returns to whatever had it when the sheet opened, unless
// keepFocus says otherwise.
// Closing, it fades out (useExitTransition) while already inert.
export function Sheet({ isOpen, onClose, ...rest }: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const { mounted, closing, opens } = useExitTransition(isOpen, dialogRef)
  if (!mounted) return null
  // Opened again while it fades: a sheet of its own, focused as on any open
  return (
    <OpenSheet
      key={opens}
      dialogRef={dialogRef}
      closing={closing}
      onClose={onClose}
      {...rest}
    />
  )
}

function OpenSheet({
  dialogRef,
  closing,
  onClose,
  title,
  children,
  closeLabel,
  actions,
  leading,
  onCancel,
  className = '',
  focusOnOpen,
  keepFocus,
  focusFallback,
}: Omit<Props, 'isOpen'> & {
  dialogRef: RefObject<HTMLDialogElement | null>
  closing: boolean
}) {
  const titleId = useId()
  const isMobile = useIsMobile()
  const { t } = useT()

  const restoreFocus = useRestoreFocus(focusFallback, keepFocus)
  // A stable callback: callers pass inline functions, and a new one would
  // re-run useDialogModal (showModal on an open dialog, listener churn).
  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose
  const close = useCallback(() => onCloseRef.current(), [])
  const onCancelRef = useRef(onCancel)
  onCancelRef.current = onCancel
  const cancel = useCallback(
    () => (onCancelRef.current ?? onCloseRef.current)(),
    [],
  )
  useDialogModal(dialogRef, !closing, cancel)
  // A bottom sheet also closes when pulled down, like its close button
  useSwipeToClose(dialogRef, isMobile, close)
  // Closing, the dialog stops being modal at once (dialog.close), so focus
  // goes back now rather than after the fade: Tab meanwhile stays in the page.
  useEffect(() => {
    if (closing) restoreFocus()
  }, [closing, restoreFocus])
  // useDialogModal gives focus to the dialog itself; a sheet may want one
  // of its fields focused instead
  const focusOnOpenRef = useRef(focusOnOpen)
  useEffect(() => {
    focusOnOpenRef.current?.()
  }, [])
  // Only a press that starts and ends on the scrim closes the sheet; a text
  // selection dragged out of the content ends with a click on the dialog too.
  const pressedScrim = useRef(false)

  const leaving = closing
    ? `pointer-events-none opacity-0 duration-(--duration-fast) backdrop:opacity-0 backdrop:duration-(--duration-fast) ${isMobile ? 'translate-y-8' : 'scale-95'}`
    : 'duration-(--duration-base) backdrop:duration-(--duration-base)'
  const layout = isMobile
    ? 'mb-0 mt-auto max-h-[calc(var(--app-height)*0.9)] w-full max-w-none rounded-t-sheet border-t border-border pb-safe starting:translate-y-8'
    : 'm-auto max-h-[85vh] w-[90vw] max-w-lg rounded-sheet border border-border starting:scale-95'

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      tabIndex={-1}
      data-layout={isMobile ? 'sheet' : 'dialog'}
      data-closing={closing || undefined}
      inert={closing}
      // Out of the accessibility tree too: a closing element is not
      // one of the dialogs, menus or items on screen
      aria-hidden={closing || undefined}
      className={`fixed inset-0 z-50 flex-col outline-none overflow-hidden bg-bg p-0 text-fg shadow-xl backdrop:bg-overlay backdrop:exit-discrete backdrop:ease-emphasized backdrop:starting:opacity-0 open:flex exit-discrete ease-emphasized starting:opacity-0 ui-native:border-0 ui-native:bg-surface ${leaving} ${layout} ${className}`}
      onPointerDown={(e) => {
        pressedScrim.current = e.target === e.currentTarget
      }}
      onClick={(e) => {
        if (pressedScrim.current && e.target === e.currentTarget) close()
      }}
    >
      {isMobile && (
        <div
          aria-hidden="true"
          data-testid="sheet-grabber"
          className="hidden justify-center pt-2 ui-native:flex"
        >
          <span className="h-1.5 w-10 rounded-full bg-border-strong" />
        </div>
      )}
      <div className="flex h-12 shrink-0 items-center justify-between gap-2 border-b border-border px-4 ui-native:border-0">
        {leading && (
          <div className="-ml-2 flex shrink-0 items-center [&_button:focus-visible]:-outline-offset-2">
            {leading}
          </div>
        )}
        <h2
          id={titleId}
          className={`m-0 truncate text-[17px] ${leading ? 'mr-auto' : ''} font-semibold ui-terminal:font-label ui-terminal:text-[14px] ui-terminal:uppercase ui-terminal:tracking-wider`}
        >
          {title}
        </h2>
        {/* The ring is drawn inside the buttons: a 44px touch button leaves
            no room for an outer ring in the 48px header. */}
        <div className="flex items-center gap-1 [&_button:focus-visible]:-outline-offset-2">
          {actions}
          <IconButton
            aria-label={closeLabel ?? t('common.close')}
            onClick={close}
          >
            <X size={18} aria-hidden="true" />
          </IconButton>
        </div>
      </div>
      {/* flex-auto, not flex-1: the dialog's height is fit-content, and WebKit
          (every iOS browser) sizes a 0% flex-basis item to nothing there,
          leaving only the header. min-h-0 still lets it shrink and scroll
          once max-h caps the sheet. overscroll-none: iOS otherwise bounces
          the content past its top, dragging a sticky header (the history
          search) down with a gap above it and a second scroll indicator. */}
      <div className="min-h-0 flex-auto overflow-y-auto overscroll-none">
        {children}
      </div>
    </dialog>
  )
}
