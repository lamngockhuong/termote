import {
  act,
  createEvent,
  fireEvent,
  render,
  screen,
} from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { LONG_PRESS_MS } from '../hooks/use-long-press'
import type { TaskItem, TaskRunView } from '../hooks/use-tasks'
import { tFor } from '../i18n/i18n-context'
import { runBadge, TaskRow } from './task-row'

const item = (over: Partial<TaskItem> = {}): TaskItem => ({
  key: 'script:test',
  kind: 'script',
  name: 'test',
  command: 'vitest run',
  label: 'pnpm run test',
  ...over,
})
const run = (over: Partial<TaskRunView> = {}): TaskRunView => ({
  runId: 'r1',
  tabId: 't1',
  paneId: '%2',
  nonce: '0123456789abcdef',
  state: 'running',
  ...over,
})

function show(over: Partial<Parameters<typeof TaskRow>[0]> = {}) {
  const fns = {
    onRun: vi.fn(),
    onOpen: vi.fn(),
    onSend: vi.fn(),
    onCopy: vi.fn(),
  }
  render(
    <ul>
      <TaskRow
        item={item()}
        starting={false}
        sending={false}
        canSend
        {...fns}
        {...over}
      />
    </ul>,
  )
  return fns
}

describe('runBadge', () => {
  it.each([
    [{ state: 'running' }, 'running', 'text-info'],
    [{ state: 'exited', code: 0 }, 'exit 0', 'text-success'],
    [{ state: 'exited', code: 2 }, 'exit 2', 'text-danger'],
    [{ state: 'ended' }, 'ended', 'text-fg-muted'],
    [{ state: 'gone' }, 'tab closed', 'text-fg-muted'],
    [{ state: 'unknown' }, 'unknown', 'text-fg-muted'],
  ] as [Partial<TaskRunView>, string, string][])('%j', (over, text, tone) => {
    expect(runBadge(run(over), tFor('en'))).toEqual({ text, tone })
  })
})

describe('TaskRow', () => {
  it('shows the name and command, and Run only without a run', () => {
    const { onRun } = show()
    expect(screen.getByText('test')).toBeInTheDocument()
    expect(screen.getByText('vitest run')).toBeInTheDocument()
    expect(screen.queryByTestId('task-run-state')).toBeNull()
    expect(screen.queryByRole('button', { name: /Open the tab/ })).toBeNull()
    expect(screen.queryByRole('button', { name: /Send the output/ })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Run test' }))
    expect(onRun).toHaveBeenCalledOnce()
  })

  it('disables Run while it starts', () => {
    show({ starting: true })
    expect(screen.getByRole('button', { name: 'Run test' })).toBeDisabled()
  })

  it('running: badge and Open, no Send', () => {
    const { onOpen } = show({ run: run({ state: 'running' }) })
    expect(screen.getByTestId('task-run-state')).toHaveTextContent('running')
    expect(screen.queryByRole('button', { name: /Send the output/ })).toBeNull()
    fireEvent.click(
      screen.getByRole('button', { name: 'Open the tab of test' }),
    )
    expect(onOpen).toHaveBeenCalledOnce()
  })

  it('exited 0: Send is secondary', () => {
    const { onSend } = show({ run: run({ state: 'exited', code: 0 }) })
    expect(screen.getByTestId('task-run-state')).toHaveTextContent('exit 0')
    const send = screen.getByRole('button', {
      name: 'Send the output of test to an agent',
    })
    fireEvent.click(send)
    expect(onSend).toHaveBeenCalledOnce()
    const failing = send.className
    // Compare to the failed run below
    document.body.innerHTML = ''
    show({ run: run({ state: 'exited', code: 1 }) })
    const primary = screen.getByRole('button', {
      name: 'Send the output of test to an agent',
    })
    expect(primary.className).not.toBe(failing)
    expect(screen.getByTestId('task-run-state')).toHaveTextContent('exit 1')
  })

  it('keeps Run last, after the … button and the other actions', () => {
    show({ run: run({ state: 'exited', code: 1 }) })
    const names = screen
      .getAllByRole('button')
      .map((b) => b.getAttribute('aria-label'))
    expect(names).toEqual([
      'Actions for test',
      'Open the tab of test',
      'Send the output of test to an agent',
      'Run test',
    ])
    const row = screen.getByTestId('task-row')
    expect(row.lastElementChild).toBe(
      screen.getByRole('button', { name: 'Run test' }),
    )
  })

  it('ended: Open and Send are offered', () => {
    show({ run: run({ state: 'ended' }) })
    expect(screen.getByTestId('task-run-state')).toHaveTextContent('ended')
    expect(screen.getByRole('button', { name: /Open the tab/ })).toBeEnabled()
    expect(
      screen.getByRole('button', { name: /Send the output/ }),
    ).toBeEnabled()
  })

  it('gone: badge only, no Open, no Send', () => {
    show({ run: run({ state: 'gone' }) })
    expect(screen.getByTestId('task-run-state')).toHaveTextContent('tab closed')
    expect(screen.queryByRole('button', { name: /Open the tab/ })).toBeNull()
    expect(screen.queryByRole('button', { name: /Send the output/ })).toBeNull()
  })

  it('unknown: no Open, Send is still offered', () => {
    show({ run: run({ state: 'unknown' }) })
    expect(screen.queryByRole('button', { name: /Open the tab/ })).toBeNull()
    expect(
      screen.getByRole('button', { name: /Send the output/ }),
    ).toBeEnabled()
  })

  it('hides Send without canSend and disables it while sending', () => {
    show({ run: run({ state: 'exited', code: 1 }), canSend: false })
    expect(screen.queryByRole('button', { name: /Send the output/ })).toBeNull()
    document.body.innerHTML = ''
    show({ run: run({ state: 'exited', code: 1 }), sending: true })
    expect(
      screen.getByRole('button', { name: /Send the output/ }),
    ).toBeDisabled()
  })

  it('lists the hooks the package manager adds', () => {
    show({ item: item({ hooks: ['pretest', 'posttest'] }) })
    expect(screen.getByText('also runs pretest, posttest')).toBeInTheDocument()
  })

  it('shows no hooks line for none or an empty list', () => {
    show({ item: item({ hooks: [] }) })
    expect(screen.queryByText(/also runs/)).toBeNull()
  })

  it('marks a command cut by the server with an ellipsis', () => {
    show({ item: item({ command: 'long cmd', truncated: true }) })
    expect(screen.getByText('long cmd…')).toBeInTheDocument()
  })

  it('shows no ellipsis for a whole command', () => {
    show({ item: item({ command: 'whole', truncated: false }) })
    expect(screen.getByText('whole')).toBeInTheDocument()
  })

  it('makes invisible characters of names and commands visible', () => {
    show({ item: item({ name: 'a‮b', command: 'x​y' }) })
    expect(screen.getByText('a⟨U+202E⟩b')).toBeInTheDocument()
    const cmd = screen.getByText('x⟨U+200B⟩y')
    expect(cmd).toHaveAttribute('title', 'x⟨U+200B⟩y')
  })
})

describe('TaskRow menu', () => {
  const row = () => screen.getByTestId('task-row')
  const menu = () => screen.queryByRole('menu', { name: 'Actions for test' })
  const items = () =>
    screen.getAllByRole('menuitem').map((el) => el.textContent)
  const choose = (name: string) =>
    fireEvent.click(screen.getByRole('menuitem', { name }))
  const writes = () => ({
    onSaveAsMine: vi.fn(),
    onEdit: vi.fn(),
    onDelete: vi.fn(),
  })

  it('opens on a right click at the pointer, marking the row', () => {
    show()
    const ev = createEvent.contextMenu(row(), { clientX: 30, clientY: 40 })
    fireEvent(row(), ev)
    expect(ev.defaultPrevented).toBe(true)
    expect(menu()).toBeInTheDocument()
    expect(row()).toHaveAttribute('data-menu-open', 'true')
    expect(row().className).toContain('select-none')
  })

  it('opens once on a long press, swallowing the click that ends it', () => {
    vi.useFakeTimers()
    try {
      const { onRun } = show()
      const run = screen.getByRole('button', { name: 'Run test' })
      fireEvent.pointerDown(run, {
        pointerType: 'touch',
        clientX: 5,
        clientY: 6,
      })
      act(() => vi.advanceTimersByTime(LONG_PRESS_MS))
      expect(menu()).toBeInTheDocument()
      // The menu the press would open is not opened again
      const ev = createEvent.contextMenu(row())
      fireEvent(row(), ev)
      expect(ev.defaultPrevented).toBe(true)
      fireEvent.click(run)
      expect(onRun).not.toHaveBeenCalled()
    } finally {
      vi.useRealTimers()
    }
  })

  it('a mouse never long-presses', () => {
    vi.useFakeTimers()
    try {
      show()
      fireEvent.pointerDown(row(), { pointerType: 'mouse' })
      act(() => vi.advanceTimersByTime(LONG_PRESS_MS))
      expect(menu()).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it.each([[{ key: 'ContextMenu' }], [{ key: 'F10', shiftKey: true }]])(
    'opens from the keyboard (%j), focusing its first item',
    (key) => {
      show()
      fireEvent.keyDown(screen.getByRole('button', { name: 'Run test' }), key)
      expect(menu()).toBeInTheDocument()
      expect(
        screen.getByRole('menuitem', { name: 'Copy command' }),
      ).toHaveFocus()
    },
  )

  it('ignores other keys, and F10 without Shift', () => {
    show()
    fireEvent.keyDown(row(), { key: 'F10' })
    fireEvent.keyDown(row(), { key: 'Enter' })
    expect(menu()).toBeNull()
  })

  it('places a keyboard menu by its … button where that shows', () => {
    show()
    const dots = screen.getByRole('button', { name: 'Actions for test' })
    Object.defineProperty(dots, 'offsetParent', { get: () => document.body })
    fireEvent.keyDown(row(), { key: 'ContextMenu' })
    expect(menu()).toBeInTheDocument()
  })

  it('leaves events inside the open menu to it', () => {
    vi.useFakeTimers()
    try {
      const fns = show()
      fireEvent.contextMenu(row())
      const item = screen.getByRole('menuitem', { name: 'Copy command' })
      fireEvent.contextMenu(item)
      fireEvent.keyDown(item, { key: 'F10', shiftKey: true })
      // A finger resting on an item is no long press on the row
      fireEvent.pointerDown(item, { pointerType: 'touch' })
      act(() => vi.advanceTimersByTime(LONG_PRESS_MS))
      fireEvent.click(item)
      expect(fns.onCopy).toHaveBeenCalledWith('vitest run')
      expect(menu()).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it('… opens and closes it, from a pointer and from the keyboard', () => {
    show()
    const dots = screen.getByRole('button', { name: 'Actions for test' })
    expect(dots).toHaveAttribute('aria-haspopup', 'menu')
    expect(dots.className).toContain('opacity-0')
    fireEvent.pointerDown(dots)
    fireEvent.click(dots, { detail: 1 })
    expect(menu()).toBeInTheDocument()
    expect(dots).toHaveAttribute('aria-expanded', 'true')
    expect(dots.className).not.toContain('opacity-0')
    // Pressed again while open: closed, not opened again
    fireEvent.pointerDown(dots)
    fireEvent.click(dots, { detail: 1 })
    expect(menu()).toBeNull()
    // Enter or Space: the first item takes focus; again closes it
    fireEvent.click(dots, { detail: 0 })
    expect(screen.getByRole('menuitem', { name: 'Copy command' })).toHaveFocus()
    fireEvent.click(dots, { detail: 0 })
    expect(menu()).toBeNull()
  })

  it('a script: copies the command and the invocation, saves it as mine', () => {
    const w = writes()
    const fns = show(w)
    fireEvent.contextMenu(row())
    expect(items()).toEqual([
      'Copy command',
      'Copy pnpm run test',
      'Save as my task',
    ])
    expect(screen.getByRole('separator')).toBeInTheDocument()
    choose('Copy pnpm run test')
    expect(fns.onCopy).toHaveBeenCalledWith('pnpm run test')
    fireEvent.contextMenu(row())
    choose('Save as my task')
    expect(w.onSaveAsMine).toHaveBeenCalledOnce()
    expect(w.onEdit).not.toHaveBeenCalled()
  })

  it('a make target: no second copy, its invocation is the command', () => {
    show({
      item: item({
        key: 'make:test',
        kind: 'make',
        command: 'make test',
        label: 'make test',
      }),
    })
    fireEvent.contextMenu(row())
    expect(items()).toEqual(['Copy command'])
    expect(screen.queryByRole('separator')).toBeNull()
  })

  it('a cut command is never copied; the invocation still is', () => {
    show({ ...writes(), item: item({ truncated: true }) })
    fireEvent.contextMenu(row())
    expect(items()).toEqual(['Copy pnpm run test', 'Save as my task'])
  })

  it('a user task: copy, edit and delete', () => {
    const w = writes()
    const fns = show({
      ...w,
      item: item({
        key: 'user:a',
        kind: 'user',
        id: 'a',
        name: 'test',
        command: './deploy.sh',
        label: 'test',
      }),
    })
    fireEvent.contextMenu(row())
    expect(items()).toEqual(['Copy command', 'Edit', 'Delete'])
    choose('Copy command')
    expect(fns.onCopy).toHaveBeenCalledWith('./deploy.sh')
    fireEvent.contextMenu(row())
    choose('Edit')
    expect(w.onEdit).toHaveBeenCalledOnce()
    fireEvent.contextMenu(row())
    choose('Delete')
    expect(w.onDelete).toHaveBeenCalledOnce()
    expect(w.onSaveAsMine).not.toHaveBeenCalled()
  })

  it('no writes offered: only the copies', () => {
    show({
      item: item({ key: 'user:a', kind: 'user', id: 'a', label: 'test' }),
    })
    fireEvent.contextMenu(row())
    expect(items()).toEqual(['Copy command'])
  })

  it('with nothing to offer there is no menu, and the browser keeps its own', () => {
    show({
      item: item({
        key: 'tool:x',
        kind: 'go',
        command: 'go vet',
        label: 'go vet',
        truncated: true,
      }),
    })
    expect(
      screen.queryByRole('button', { name: 'Actions for test' }),
    ).toBeNull()
    const ev = createEvent.contextMenu(row())
    fireEvent(row(), ev)
    expect(ev.defaultPrevented).toBe(false)
    fireEvent.keyDown(row(), { key: 'ContextMenu' })
    expect(menu()).toBeNull()
    expect(row()).not.toHaveAttribute('aria-keyshortcuts')
  })

  it('Escape closes it', () => {
    show()
    fireEvent.contextMenu(row())
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
    expect(menu()).toBeNull()
  })
})
