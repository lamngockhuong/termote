import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  Change,
  LogLines,
  LogsText,
  LogWhich,
  Read,
} from '../utils/desktop-tools'
import { FOLLOW_MAX, FOLLOW_MIN, LogsSection } from './logs-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<(w: LogWhich, n: LogLines) => Promise<Read<LogsText>>>(),
  clean: vi.fn<() => Promise<Change<number>>>(),
  save: vi.fn<(name: string, from: { body: Blob }) => Promise<boolean>>(),
}))
vi.mock('../utils/desktop-tools', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-tools')>()),
  fetchLogs: (w: LogWhich, n: LogLines) => mock.read(w, n),
  cleanLogs: () => mock.clean(),
}))
vi.mock('../utils/desktop-save', () => ({
  desktopSave: (name: string, from: { body: Blob }) => mock.save(name, from),
}))

const text = (s: string, cut = false): Read<LogsText> => ({
  kind: 'ok',
  value: { text: s, cut },
})

const setHidden = (hidden: boolean) =>
  Object.defineProperty(document, 'hidden', {
    configurable: true,
    get: () => hidden,
  })

const click = async (name: string) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
  })
}

const tick = async (ms: number) => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
}

beforeEach(() => {
  for (const f of Object.values(mock)) f.mockReset()
  mock.read.mockResolvedValue(text('one\ntwo\n'))
  setHidden(false)
})
afterEach(() => {
  vi.useRealTimers()
  setHidden(false)
})

describe('LogsSection', () => {
  it('reads the server log, then what was picked', async () => {
    render(<LogsSection />)
    const log = await screen.findByRole('log', { name: 'Logs' })
    expect(log.textContent).toBe('one\ntwo\n')
    expect(mock.read).toHaveBeenLastCalledWith('server', 200)
    await act(async () => {
      fireEvent.click(screen.getByRole('radio', { name: 'All' }))
    })
    expect(mock.read).toHaveBeenLastCalledWith('all', 200)
    mock.read.mockResolvedValue(text('', true))
    await act(async () => {
      fireEvent.change(screen.getByLabelText('Lines'), {
        target: { value: '2000' },
      })
    })
    expect(mock.read).toHaveBeenLastCalledWith('all', 2000)
    expect(screen.getByRole('log').textContent).toBe('The logs are empty.')
    expect(screen.getByText('Only their end is shown.')).toBeTruthy()
    expect(
      (
        screen.getByRole('button', {
          name: 'Save as a file',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true)
  })

  it('shows a refusal, and the logs again once read', async () => {
    mock.read.mockResolvedValueOnce({
      kind: 'refused',
      code: 'old',
      message: '',
    })
    render(<LogsSection />)
    expect((await screen.findByRole('alert')).textContent).toContain(
      'too old to empty its logs',
    )
    await click('Read again')
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.getByRole('log').textContent).toBe('one\ntwo\n')
  })

  it('follows them, slower while nothing changes, never while hidden', async () => {
    vi.useFakeTimers()
    render(<LogsSection />)
    await tick(0)
    expect(mock.read).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('checkbox', { name: 'Follow' }))
    await tick(FOLLOW_MIN)
    expect(mock.read).toHaveBeenCalledTimes(2)
    // Unchanged: the next read waits twice as long
    await tick(FOLLOW_MIN)
    expect(mock.read).toHaveBeenCalledTimes(2)
    await tick(FOLLOW_MIN)
    expect(mock.read).toHaveBeenCalledTimes(3)
    await tick(FOLLOW_MAX * 4)
    const slow = mock.read.mock.calls.length
    await tick(FOLLOW_MAX)
    expect(mock.read).toHaveBeenCalledTimes(slow + 1)
    // Changed: back to the shortest wait
    mock.read.mockResolvedValue(text('three\n'))
    await tick(FOLLOW_MAX)
    await tick(FOLLOW_MIN)
    expect(mock.read).toHaveBeenCalledTimes(slow + 3)
    expect(screen.getByRole('log').textContent).toBe('three\n')
    // Hidden: no read; shown again: one at once
    setHidden(true)
    const before = mock.read.mock.calls.length
    await tick(FOLLOW_MAX * 3)
    expect(mock.read).toHaveBeenCalledTimes(before)
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mock.read).toHaveBeenCalledTimes(before)
    setHidden(false)
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mock.read).toHaveBeenCalledTimes(before + 1)
    // Off: no more reads
    fireEvent.click(screen.getByRole('checkbox', { name: 'Follow' }))
    await tick(FOLLOW_MAX * 3)
    expect(mock.read).toHaveBeenCalledTimes(before + 1)
  })

  it('reads one at a time, and drops a reply after it closed', async () => {
    vi.useFakeTimers()
    let done: (r: Read<LogsText>) => void = () => {}
    mock.read.mockReturnValue(new Promise((r) => (done = r)))
    const { unmount } = render(<LogsSection />)
    await tick(0)
    await click('Read again')
    expect(mock.read).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('checkbox', { name: 'Follow' }))
    await tick(FOLLOW_MIN)
    expect(mock.read).toHaveBeenCalledTimes(1)
    unmount()
    await act(async () => done(text('late')))
    await tick(FOLLOW_MAX * 2)
    expect(mock.read).toHaveBeenCalledTimes(1)
  })

  it('a follow tick stopped mid-read schedules nothing', async () => {
    vi.useFakeTimers()
    render(<LogsSection />)
    await tick(0)
    let done: (r: Read<LogsText>) => void = () => {}
    mock.read.mockReturnValue(new Promise((r) => (done = r)))
    fireEvent.click(screen.getByRole('checkbox', { name: 'Follow' }))
    await tick(FOLLOW_MIN)
    expect(mock.read).toHaveBeenCalledTimes(2)
    fireEvent.click(screen.getByRole('checkbox', { name: 'Follow' }))
    await act(async () => done(text('x')))
    await tick(FOLLOW_MAX * 2)
    expect(mock.read).toHaveBeenCalledTimes(2)
  })

  it('saves them with the save dialog', async () => {
    mock.save.mockResolvedValueOnce(true)
    render(<LogsSection />)
    await screen.findByRole('log')
    await click('Save as a file')
    const [name, from] = mock.save.mock.calls[0]
    expect(name).toBe('termote-server.log')
    expect(await from.body.text()).toBe('one\ntwo\n')
    expect(screen.getByRole('status').textContent).toBe('Logs saved.')
    // Cancelled: nothing said
    mock.save.mockResolvedValueOnce(false)
    await click('Save as a file')
    expect(screen.queryByRole('status')).toBeNull()
    mock.save.mockRejectedValueOnce(new Error('x'))
    await click('Save as a file')
    expect(screen.getByRole('alert').textContent).toBe(
      'The logs could not be saved.',
    )
    await act(async () => {
      fireEvent.click(screen.getByRole('radio', { name: 'All' }))
    })
    mock.save.mockResolvedValueOnce(true)
    await click('Save as a file')
    expect(mock.save.mock.calls[3][0]).toBe('termote-logs.txt')
  })

  it('a save answered after it closed says nothing', async () => {
    let done: (v: boolean) => void = () => {}
    mock.save.mockReturnValueOnce(new Promise((r) => (done = r)))
    const { unmount } = render(<LogsSection />)
    await screen.findByRole('log')
    await click('Save as a file')
    unmount()
    await act(async () => done(true))
    let fail: (e: Error) => void = () => {}
    mock.save.mockReturnValueOnce(new Promise((_, r) => (fail = r)))
    const again = render(<LogsSection />)
    await screen.findByRole('log')
    await click('Save as a file')
    again.unmount()
    await act(async () => fail(new Error('x')))
    expect(mock.save).toHaveBeenCalledTimes(2)
  })

  it('empties them after the app asked', async () => {
    render(<LogsSection />)
    await screen.findByRole('log')
    mock.clean.mockResolvedValueOnce({ kind: 'cancelled' })
    await click('Empty the logs')
    expect(screen.queryByRole('status')).toBeNull()
    mock.clean.mockResolvedValueOnce({ kind: 'ok', value: 10 })
    mock.read.mockResolvedValue(text(''))
    await click('Empty the logs')
    expect(screen.getByRole('status').textContent).toBe('Logs emptied.')
    expect(screen.getByRole('log').textContent).toBe('The logs are empty.')
    mock.clean.mockResolvedValueOnce({
      kind: 'refused',
      code: 'cli_refused',
      message: 'termote.log could not be emptied',
    })
    await click('Empty the logs')
    expect(screen.getByRole('alert').textContent).toBe(
      'It did not work: termote.log could not be emptied',
    )
  })

  it('an empty answered after it closed changes nothing', async () => {
    let done: (r: Change<number>) => void = () => {}
    mock.clean.mockReturnValue(new Promise((r) => (done = r)))
    const { unmount } = render(<LogsSection />)
    await screen.findByRole('log')
    await click('Empty the logs')
    unmount()
    await act(async () => done({ kind: 'ok', value: 1 }))
    expect(mock.read).toHaveBeenCalledTimes(1)
  })
})
