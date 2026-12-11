import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ViewProps } from '../app-views'
import {
  addShellRun,
  resetShellRunsForTest,
  shellRuns,
  updateShellRun,
} from '../utils/shell-chat'
import { runShellCommand, ShellChat } from './shell-chat'

const mockText = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPaneText: (...a: unknown[]) => mockText(...a),
}))

const PANE = 'w1:p1'
const showView = vi.fn()

function show(idle: boolean, type = vi.fn(() => true)) {
  render(
    <ShellChat
      {...({ showView } as unknown as ViewProps)}
      paneId={PANE}
      idle={idle}
      type={type}
      composer={<p>composer</p>}
    />,
  )
  return type
}

beforeEach(() => {
  vi.useFakeTimers()
  sessionStorage.clear()
  resetShellRunsForTest()
  mockText.mockReset()
})
afterEach(() => vi.useRealTimers())

describe('runShellCommand', () => {
  it('types the command with Enter and keeps it as a run', () => {
    const type = vi.fn(() => true)
    expect(runShellCommand(PANE, 'ls', type)).toBe(true)
    expect(type).toHaveBeenCalledWith('ls\r')
    expect(shellRuns(PANE).map((r) => r.command)).toEqual(['ls'])
  })

  it('keeps nothing when the terminal took nothing', () => {
    expect(runShellCommand(PANE, 'ls', () => false)).toBe(false)
    expect(shellRuns(PANE)).toEqual([])
  })
})

describe('ShellChat', () => {
  it('reads the running command its output until the prompt comes back', async () => {
    addShellRun(PANE, 'ls')
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt' })
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt\nb.txt\n$' })
    show(false)
    expect(screen.getByText('Running…')).toBeTruthy()
    expect(screen.queryByText('composer')).toBeNull()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    expect(screen.getByText('a.txt')).toBeTruthy()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })
    expect(screen.getByText(/a\.txt\s+b\.txt/)).toBeTruthy()
    expect(screen.queryByText('Running…')).toBeNull()
    expect(screen.getByText('composer')).toBeTruthy()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000)
    })
    expect(mockText).toHaveBeenCalledTimes(2)
  })

  it('types input into the running command, and Ctrl+C', () => {
    addShellRun(PANE, 'read x')
    mockText.mockResolvedValue({ text: '$ read x' })
    const type = show(false)
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    })
    fireEvent.change(input, { target: { value: 'yes' } })
    fireEvent.keyDown(input, { key: 'Enter', ctrlKey: true })
    expect(type).toHaveBeenCalledWith('yes\r')
    fireEvent.click(screen.getByRole('button', { name: 'Ctrl+C' }))
    expect(type).toHaveBeenCalledWith('\x03')
  })

  it('gives a command up once its echo is gone and the shell waits', async () => {
    addShellRun(PANE, 'clear')
    mockText.mockResolvedValue({ text: '$' })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 2000)
    })
    expect(screen.getByText(/no longer on the screen/)).toBeTruthy()
  })

  it('clears the runs once none runs, and opens the terminal', () => {
    addShellRun(PANE, 'ls')
    addShellRun(PANE, 'pwd')
    show(true)
    const clear = screen.getByRole('button', { name: 'Clear' })
    expect((clear as HTMLButtonElement).disabled).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: /Open terminal/ }))
    expect(showView).toHaveBeenCalledWith('terminal')
  })

  it('clears the runs of a pane whose commands finished', () => {
    addShellRun(PANE, 'ls')
    addShellRun(PANE, 'pwd')
    // The second closes the first; mark the last one done too
    const [, last] = shellRuns(PANE)
    updateShellRun(PANE, last.id, { done: true })
    show(true)
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    expect(shellRuns(PANE)).toEqual([])
  })
})
