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
    show(true)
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

  it('reads again after a failed read', async () => {
    addShellRun(PANE, 'ls')
    mockText.mockRejectedValueOnce(new Error('offline'))
    mockText.mockResolvedValueOnce({ text: '$ ls\na.txt\n$' })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 1000)
    })
    expect(mockText).toHaveBeenCalledTimes(2)
    expect(screen.getByText('a.txt')).toBeTruthy()
  })

  it('stops reading once gone, a read under way too', async () => {
    addShellRun(PANE, 'ls')
    for (const settle of ['reject', 'resolve'] as const) {
      mockText.mockReset()
      let done: (v?: unknown) => void = () => {}
      mockText.mockImplementation(
        () =>
          new Promise((ok, fail) => {
            done = settle === 'reject' ? fail : () => ok({ text: '$ ls\nx' })
          }),
      )
      const view = render(
        <ShellChat
          {...({ showView } as unknown as ViewProps)}
          paneId={PANE}
          idle={false}
          type={vi.fn(() => true)}
          composer={null}
        />,
      )
      await act(async () => {
        await vi.advanceTimersByTimeAsync(300)
      })
      view.unmount()
      await act(async () => {
        done(new Error('aborted'))
        await vi.advanceTimersByTimeAsync(5000)
      })
      expect(mockText).toHaveBeenCalledTimes(1)
    }
    expect(shellRuns(PANE)[0].output).toBe('')
  })

  it('follows the output only while scrolled to the end', () => {
    addShellRun(PANE, 'ls')
    mockText.mockResolvedValue({ text: '$ ls' })
    show(false)
    const log = screen.getByRole('log')
    Object.defineProperty(log, 'scrollHeight', { value: 500 })
    Object.defineProperty(log, 'clientHeight', { value: 100 })
    log.scrollTop = 0
    fireEvent.scroll(log)
    const run = shellRuns(PANE)[0]
    act(() => updateShellRun(PANE, run.id, { output: 'more' }))
    expect(log.scrollTop).toBe(0)
    log.scrollTop = 400
    fireEvent.scroll(log)
    act(() => updateShellRun(PANE, run.id, { output: 'more and more' }))
    expect(log.scrollTop).toBe(500)
  })

  it('keeps the input and says so when the terminal took nothing, and sends only on the send key', async () => {
    addShellRun(PANE, 'read x')
    mockText.mockResolvedValue({ text: '$ read x' })
    const type = show(
      false,
      vi.fn(() => false),
    )
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    }) as HTMLTextAreaElement
    fireEvent.change(input, { target: { value: 'yes' } })
    fireEvent.keyDown(input, { key: 'a' })
    expect(type).not.toHaveBeenCalled()
    expect(screen.queryByRole('alert')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(type).toHaveBeenCalledWith('yes\r')
    expect(input.value).toBe('yes')
    expect(screen.getByRole('alert').textContent).toMatch(/not connected/)
    // Ctrl+C refused too: said, not a silent no-op
    fireEvent.click(screen.getByRole('button', { name: 'Ctrl+C' }))
    expect(type).toHaveBeenCalledWith('\x03')
    expect(screen.getByRole('alert')).toBeTruthy()
  })

  it('offers no input or Ctrl+C until a read found the command still running', async () => {
    addShellRun(PANE, 'read x')
    // The command ended while Chat was not shown; the pane is idle again
    mockText.mockResolvedValue({ text: '$ read x\nhi\n$' })
    const type = show(true)
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    })
    expect(input.getAttribute('placeholder')).toBe(
      'Checking that it still runs…',
    )
    const stop = screen.getByRole('button', { name: 'Ctrl+C' })
    expect((stop as HTMLButtonElement).disabled).toBe(true)
    expect(
      (screen.getByRole('button', { name: 'Send' }) as HTMLButtonElement)
        .disabled,
    ).toBe(true)
    fireEvent.change(input, { target: { value: 'yes' } })
    fireEvent.keyDown(input, { key: 'Enter', ctrlKey: true })
    expect(type).not.toHaveBeenCalled()
    expect(screen.queryByRole('alert')).toBeNull()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    // The fresh read found it done: the composer, nothing typed
    expect(screen.getByText('composer')).toBeTruthy()
    expect(type).not.toHaveBeenCalled()
  })

  it('a new run starts with an empty input, the draft of the last one not carried over', async () => {
    addShellRun(PANE, 'read x')
    mockText.mockResolvedValue({ text: '$ read x' })
    show(false)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const box = () =>
      screen.getByRole('textbox', {
        name: 'Input to the running command',
      }) as HTMLTextAreaElement
    fireEvent.change(box(), { target: { value: 'my password' } })
    act(() => {
      addShellRun(PANE, 'read y')
    })
    expect(box().value).toBe('')
  })

  it('types input into the running command, and Ctrl+C', async () => {
    addShellRun(PANE, 'read x')
    mockText.mockResolvedValue({ text: '$ read x' })
    const type = show(false)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300)
    })
    const input = screen.getByRole('textbox', {
      name: 'Input to the running command',
    })
    expect(input.getAttribute('placeholder')).toBe(
      'Input to the running command',
    )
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

  it('keeps what the screen ends with when the echo scrolled away', async () => {
    addShellRun(PANE, 'seq 5000')
    mockText.mockResolvedValue({ text: '4999\n5000\n$ ' })
    show(true)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300 + 2000)
    })
    const [run] = shellRuns(PANE)
    expect(run).toMatchObject({ done: true, lost: true, output: '4999\n5000' })
    expect(screen.getByText(/4999\s+5000/)).toBeTruthy()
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
