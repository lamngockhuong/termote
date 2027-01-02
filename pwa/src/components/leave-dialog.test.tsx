import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  confirmLeave,
  LEAVE_EVENT,
  leavingLoses,
  resetLeaveForTest,
  setUnsavedDrafts,
  stayedOnPage,
} from '../utils/leave-guard'
import { LeaveDialog } from './leave-dialog'

const desktop = { on: false }
vi.mock('../utils/desktop', () => ({ isDesktop: () => desktop.on }))

const browserAsks = () => {
  const ev = new Event('beforeunload', { cancelable: true })
  window.dispatchEvent(ev)
  return ev.defaultPrevented
}
const button = (name: string) => screen.getByRole('button', { name })

// Starts a question; the answer is read once it was given
function ask(leaving?: 'keep' | 'clear') {
  const got: { yes?: boolean } = {}
  let done: Promise<void> = Promise.resolve()
  act(() => {
    done = confirmLeave(leaving).then((yes) => {
      got.yes = yes
    })
  })
  return { got, answered: () => act(async () => done) }
}

// jsdom has no modal dialogs
const stubDialog = () => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
}

describe('LeaveDialog', () => {
  beforeEach(() => {
    stubDialog()
    resetLeaveForTest()
  })
  afterEach(resetLeaveForTest)

  it('asks nothing without changes, nor where no dialog can answer', async () => {
    setUnsavedDrafts({ dirty: true, lost: true })
    expect(await confirmLeave()).toBe(true)
    // The browser still asks then
    expect(browserAsks()).toBe(true)
    setUnsavedDrafts({ dirty: false, lost: false })
    render(<LeaveDialog />)
    expect(await confirmLeave('clear')).toBe(true)
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('Cancel keeps the page, and the browser still asks', async () => {
    render(<LeaveDialog />)
    setUnsavedDrafts({ dirty: true, lost: true })
    const first = ask()
    expect(screen.getByRole('dialog')).toHaveAccessibleName(
      'Lose unsaved changes?',
    )
    // Asked once, however often the page would leave meanwhile
    expect(await confirmLeave()).toBe(false)
    fireEvent.click(button('Cancel'))
    await first.answered()
    expect(first.got.yes).toBe(false)
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(browserAsks()).toBe(true)
  })

  it('after a yes the browser does not ask again, unless the page stays', async () => {
    render(<LeaveDialog />)
    setUnsavedDrafts({ dirty: true, lost: true })
    const q = ask()
    fireEvent.click(button('Continue anyway'))
    await q.answered()
    expect(q.got.yes).toBe(true)
    // Clearing the device marks every draft lost on the way out
    setUnsavedDrafts({ dirty: true, lost: true })
    expect(browserAsks()).toBe(false)
    stayedOnPage()
    expect(browserAsks()).toBe(true)
  })

  it('the desktop app that asked itself ends the question of the browser', () => {
    desktop.on = true
    setUnsavedDrafts({ dirty: true, lost: true })
    expect(browserAsks()).toBe(true)
    window.dispatchEvent(new Event(LEAVE_EVENT))
    expect(browserAsks()).toBe(false)
    desktop.on = false
  })

  it('changes kept on the device are asked about only when it is cleared', () => {
    render(<LeaveDialog />)
    setUnsavedDrafts({ dirty: true, lost: false })
    expect(leavingLoses()).toBe(false)
    expect(leavingLoses('clear')).toBe(true)
  })

  it('stays open while another dialog can still answer', async () => {
    render(<LeaveDialog />)
    const other = render(<LeaveDialog />)
    setUnsavedDrafts({ dirty: true, lost: true })
    const q = ask()
    other.unmount()
    fireEvent.click(button('Continue anyway'))
    await q.answered()
    expect(q.got.yes).toBe(true)
  })

  it('a dialog that goes away keeps the page', async () => {
    const { unmount } = render(<LeaveDialog />)
    setUnsavedDrafts({ dirty: true, lost: true })
    const q = ask()
    unmount()
    await q.answered()
    expect(q.got.yes).toBe(false)
  })
})
