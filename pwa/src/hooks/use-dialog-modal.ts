import { type RefObject, useEffect } from 'react'

/**
 * Syncs a <dialog> element's open/close state with a boolean prop.
 * Intercepts the native cancel event (Escape key) to call onClose.
 * On open the dialog itself takes focus: showModal gives it to the first
 * control, which then shows a focus ring as soon as a key is pressed (or at
 * once after a tap on a phone), as if it were pressed. Tab still reaches
 * the controls, and a component that wants one focused (a text field)
 * focuses it in an effect of its own, which runs after this one.
 */
export function useDialogModal(
  ref: RefObject<HTMLDialogElement | null>,
  isOpen: boolean,
  onClose: () => void,
) {
  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return

    if (isOpen) {
      // Run again for a new onClose: focus stays where it is then
      const opening = !dialog.open
      dialog.showModal()
      if (opening) {
        if (!dialog.hasAttribute('tabindex')) dialog.tabIndex = -1
        dialog.focus()
      }
      const handleCancel = (e: Event) => {
        e.preventDefault()
        onClose()
      }
      dialog.addEventListener('cancel', handleCancel)
      return () => dialog.removeEventListener('cancel', handleCancel)
    }
    // close() on a modal gives focus back by itself when focus is inside it,
    // with a ring after a tap on Safari and over keepFocus: useRestoreFocus
    // decides that instead.
    const active = document.activeElement
    if (active instanceof HTMLElement && dialog.contains(active)) active.blur()
    dialog.close()
  }, [isOpen, onClose, ref])
}
