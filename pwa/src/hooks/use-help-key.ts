import { useEffect, useRef } from 'react'

// Where ? is a character being typed, or a dialog has the keys: the
// terminal (its textarea), a text box, the editor, a menu
const TYPING =
  'input,textarea,select,[contenteditable]:not([contenteditable="false"]),.xterm,.cm-editor,dialog,[role="dialog"],[role="alertdialog"],[role="menu"],[inert]'

// A dialog on screen: a modal <dialog>, or a popover that is one (the
// overview's usage panel) even once the focus left it. One rendered in a
// view that is hidden takes no room and does not count.
function dialogShown(): boolean {
  if (document.querySelector('dialog[open]')) return true
  for (const el of document.querySelectorAll(
    '[role="dialog"],[role="alertdialog"]',
  ))
    if (!el.closest('[inert]') && el.getClientRects().length) return true
  return false
}

// Whether ? would open the list of keys from this key press: typed with
// no modifier but Shift, outside anything that takes text, with no dialog
// on screen
export function opensShortcuts(e: KeyboardEvent): boolean {
  if (e.key !== '?' || e.ctrlKey || e.metaKey || e.altKey) return false
  if (e.defaultPrevented || e.repeat || e.isComposing) return false
  const target = e.target instanceof Element ? e.target : null
  if (target?.closest(TYPING)) return false
  return !dialogShown()
}

// ? opens the Usage Guide's Shortcuts tab, in the bubble phase so what
// has the focus handles its own keys first
export function useHelpKey(open: () => void) {
  const ref = useRef(open)
  ref.current = open
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!opensShortcuts(e)) return
      e.preventDefault()
      ref.current()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])
}
