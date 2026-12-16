import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AppLogText } from '../utils/desktop-app-log'
import type { Read, ToolError } from '../utils/desktop-tools'
import { DesktopAppLog } from './desktop-app-log'
import { FOLLOW_MIN } from './logs-section'

const mock = vi.hoisted(() => ({
  read: vi.fn<() => Promise<Read<AppLogText>>>(),
  open: vi.fn<() => Promise<ToolError | null>>(),
  save: vi.fn<(name: string, from: { body: Blob }) => Promise<boolean>>(),
}))
vi.mock('../utils/desktop-app-log', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-app-log')>()),
  fetchAppLog: () => mock.read(),
  openAppLogFolder: () => mock.open(),
}))
vi.mock('../utils/desktop-save', () => ({
  desktopSave: (name: string, from: { body: Blob }) => mock.save(name, from),
}))

const text = (s: string, o: Partial<AppLogText> = {}): Read<AppLogText> => ({
  kind: 'ok',
  value: { text: s, cut: false, crash: false, dir: '/cfg/logs', ...o },
})

const click = async (name: string) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
  })
}

beforeEach(() => {
  for (const f of Object.values(mock)) f.mockReset()
  mock.read.mockResolvedValue(text('one\ntwo\n'))
  mock.open.mockResolvedValue(null)
})
afterEach(() => {
  vi.useRealTimers()
})

describe('DesktopAppLog', () => {
  it('shows the log, its folder and a crash', async () => {
    mock.read.mockResolvedValue(text('one\n', { crash: true, cut: true }))
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(screen.getByRole('log').textContent).toBe('one\n')
    expect(screen.getByText('/cfg/logs')).toBeTruthy()
    expect(screen.getByRole('note').textContent).toMatch(/crash\.txt/)
    expect(screen.getByText('Only their end is shown.')).toBeTruthy()
  })

  it('says when the log cannot be read', async () => {
    mock.read.mockResolvedValue({ kind: 'failed' })
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(screen.getByRole('alert').textContent).toBe(
      'The log could not be read.',
    )
  })

  it('follows the log while asked', async () => {
    vi.useFakeTimers()
    await act(async () => {
      render(<DesktopAppLog />)
    })
    expect(mock.read).toHaveBeenCalledTimes(1)
    await act(async () => {
      fireEvent.click(screen.getByRole('checkbox'))
    })
    mock.read.mockResolvedValue(text('one\ntwo\nthree\n'))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FOLLOW_MIN)
    })
    expect(mock.read).toHaveBeenCalledTimes(2)
    expect(screen.getByRole('log').textContent).toBe('one\ntwo\nthree\n')
  })

  it('saves the log as termote-desktop.log', async () => {
    mock.save.mockResolvedValue(true)
    await act(async () => {
      render(<DesktopAppLog />)
    })
    await click('Save as a file')
    expect(mock.save.mock.calls[0][0]).toBe('termote-desktop.log')
    expect(await mock.save.mock.calls[0][1].body.text()).toBe('one\ntwo\n')
    expect(screen.getByRole('status').textContent).toBe('Logs saved.')
  })

  it('opens the logs folder, quiet when it was just opened', async () => {
    await act(async () => {
      render(<DesktopAppLog />)
    })
    await click('Open logs folder')
    expect(mock.open).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('alert')).toBeNull()
    mock.open.mockResolvedValue({
      kind: 'refused',
      code: 'too_fast',
      message: '',
    })
    await click('Open logs folder')
    expect(screen.queryByRole('alert')).toBeNull()
    mock.open.mockResolvedValue({
      kind: 'refused',
      code: 'unavailable',
      message: '',
    })
    await click('Open logs folder')
    expect(screen.getByRole('alert').textContent).toBe(
      'This system has no file manager the app can open.',
    )
    mock.open.mockResolvedValue({ kind: 'failed' })
    await click('Open logs folder')
    expect(screen.getByRole('alert').textContent).toBe(
      'The logs folder could not be opened.',
    )
  })
})
