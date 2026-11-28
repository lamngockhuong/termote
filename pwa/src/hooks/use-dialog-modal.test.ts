import { renderHook } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { useDialogModal } from './use-dialog-modal'

describe('useDialogModal', () => {
  it('does nothing before the dialog is in the page', () => {
    const onClose = vi.fn()
    expect(() =>
      renderHook(() => useDialogModal({ current: null }, true, onClose)),
    ).not.toThrow()
    expect(onClose).not.toHaveBeenCalled()
  })

  it('opens the dialog modally and turns Escape into onClose', () => {
    const dialog = document.createElement('dialog')
    dialog.showModal = vi.fn()
    const onClose = vi.fn()
    const { unmount } = renderHook(() =>
      useDialogModal({ current: dialog }, true, onClose),
    )
    expect(dialog.showModal).toHaveBeenCalled()
    const cancel = new Event('cancel', { cancelable: true })
    dialog.dispatchEvent(cancel)
    expect(cancel.defaultPrevented).toBe(true)
    expect(onClose).toHaveBeenCalledTimes(1)
    unmount()
    dialog.dispatchEvent(new Event('cancel'))
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('closes the dialog once it is no longer open', () => {
    const dialog = document.createElement('dialog')
    dialog.showModal = vi.fn()
    dialog.close = vi.fn()
    const { rerender } = renderHook(
      ({ open }) => useDialogModal({ current: dialog }, open, vi.fn()),
      { initialProps: { open: true } },
    )
    rerender({ open: false })
    expect(dialog.close).toHaveBeenCalledTimes(1)
  })

  it('takes focus out of the dialog before closing it, so it is not given back by the browser', () => {
    const dialog = document.createElement('dialog')
    const button = document.createElement('button')
    dialog.append(button)
    document.body.append(dialog)
    dialog.showModal = vi.fn(() => dialog.setAttribute('open', ''))
    const blurred = vi.fn()
    button.addEventListener('blur', blurred)
    dialog.close = vi.fn(() => expect(blurred).toHaveBeenCalled())
    const { rerender } = renderHook(
      ({ open }) => useDialogModal({ current: dialog }, open, vi.fn()),
      { initialProps: { open: true } },
    )
    button.focus()
    rerender({ open: false })
    expect(dialog.close).toHaveBeenCalled()
    expect(document.activeElement).toBe(document.body)
    dialog.remove()
  })

  it('gives focus to the dialog itself on open, not its first control', () => {
    const dialog = document.createElement('dialog')
    const button = document.createElement('button')
    dialog.append(button)
    document.body.append(dialog)
    // As a browser does: the first control takes focus
    dialog.showModal = vi.fn(() => {
      dialog.setAttribute('open', '')
      button.focus()
    })
    const { rerender } = renderHook(
      ({ onClose }) => useDialogModal({ current: dialog }, true, onClose),
      { initialProps: { onClose: vi.fn() } },
    )
    expect(dialog.tabIndex).toBe(-1)
    expect(document.activeElement).toBe(dialog)
    // Run again for a new onClose while open: focus stays where it is
    button.focus()
    rerender({ onClose: vi.fn() })
    expect(document.activeElement).toBe(button)
    dialog.remove()
  })

  it('keeps a tabindex the dialog has', () => {
    const dialog = document.createElement('dialog')
    dialog.tabIndex = 0
    document.body.append(dialog)
    dialog.showModal = vi.fn(() => dialog.setAttribute('open', ''))
    renderHook(() => useDialogModal({ current: dialog }, true, vi.fn()))
    expect(dialog.tabIndex).toBe(0)
    expect(document.activeElement).toBe(dialog)
    dialog.remove()
  })
})
