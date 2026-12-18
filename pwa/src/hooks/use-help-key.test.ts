import { renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { opensShortcuts, useHelpKey } from './use-help-key'

// A ? pressed on el (the page when none), as a US keyboard sends it
function press(el: Element | Window = window, init: KeyboardEventInit = {}) {
  const e = new KeyboardEvent('keydown', {
    key: '?',
    shiftKey: true,
    bubbles: true,
    cancelable: true,
    ...init,
  })
  el.dispatchEvent(e)
  return e
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('useHelpKey', () => {
  it('opens the list on ? from the page', () => {
    const open = vi.fn()
    renderHook(() => useHelpKey(open))
    const e = press(document.body)
    expect(open).toHaveBeenCalledTimes(1)
    expect(e.defaultPrevented).toBe(true)
  })

  it('runs the latest callback, and stops once unmounted', () => {
    const first = vi.fn()
    const second = vi.fn()
    const { rerender, unmount } = renderHook(({ fn }) => useHelpKey(fn), {
      initialProps: { fn: first },
    })
    rerender({ fn: second })
    press()
    expect(first).not.toHaveBeenCalled()
    expect(second).toHaveBeenCalledTimes(1)
    unmount()
    press()
    expect(second).toHaveBeenCalledTimes(1)
  })

  it('leaves another key alone', () => {
    const open = vi.fn()
    renderHook(() => useHelpKey(open))
    press(window, { key: '/' })
    expect(open).not.toHaveBeenCalled()
  })
})

describe('opensShortcuts', () => {
  const event = (init: KeyboardEventInit, target?: Element) => {
    const e = new KeyboardEvent('keydown', { key: '?', ...init })
    if (target) Object.defineProperty(e, 'target', { value: target })
    return e
  }

  it('takes ? with Shift alone', () => {
    expect(opensShortcuts(event({ shiftKey: true }))).toBe(true)
  })

  it.each([
    ['Ctrl', { ctrlKey: true }],
    ['Meta', { metaKey: true }],
    ['Alt', { altKey: true }],
    ['a repeat', { repeat: true }],
    ['a composition', { isComposing: true }],
  ])('leaves ? with %s', (_, init) => {
    expect(opensShortcuts(event(init))).toBe(false)
  })

  it('leaves ? a handler already took', () => {
    const e = event({ cancelable: true })
    e.preventDefault()
    expect(opensShortcuts(e)).toBe(false)
  })

  it.each([
    ['a text box', '<input id="t">'],
    [
      'a text area (the terminal)',
      '<div class="xterm"><textarea id="t"></textarea></div>',
    ],
    ['an editable text', '<div contenteditable="true"><p id="t">x</p></div>'],
    ['the editor', '<div class="cm-editor"><div id="t"></div></div>'],
    ['a select', '<select id="t"></select>'],
    ['a menu', '<div role="menu"><button id="t"></button></div>'],
  ])('leaves ? typed in %s', (_, html) => {
    document.body.innerHTML = html
    const target = document.getElementById('t') as Element
    expect(opensShortcuts(event({}, target))).toBe(false)
  })

  it('takes ? on an element that does not take text', () => {
    document.body.innerHTML =
      '<div contenteditable="false"><button id="t"></button></div>'
    const target = document.getElementById('t') as Element
    expect(opensShortcuts(event({}, target))).toBe(true)
  })

  it('leaves ? while a dialog is open', () => {
    document.body.innerHTML = '<dialog open></dialog>'
    expect(opensShortcuts(event({}))).toBe(false)
  })

  // jsdom lays nothing out: a box stands for an element on screen
  const onScreen = (el: Element) => {
    el.getClientRects = () =>
      [new DOMRect(0, 0, 10, 10)] as unknown as DOMRectList
  }

  it.each(['dialog', 'alertdialog'])(
    'leaves ? while a %s popover is on screen, the focus out of it',
    (role) => {
      document.body.innerHTML = `<button id="t"></button><div role="${role}"></div>`
      onScreen(document.querySelector('[role]') as Element)
      const target = document.getElementById('t') as Element
      expect(opensShortcuts(event({}, target))).toBe(false)
    },
  )

  it('takes ? with a dialog popover hidden or inert', () => {
    document.body.innerHTML =
      '<div role="dialog" style="display:none"></div><div inert><div role="alertdialog" id="d"></div></div>'
    onScreen(document.getElementById('d') as Element)
    expect(opensShortcuts(event({}))).toBe(true)
  })
})
