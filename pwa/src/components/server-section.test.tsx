import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  DesktopServerStatus,
  ServerActionResult,
} from '../utils/desktop-server'
import { ServerSection } from './server-section'

const mock = vi.hoisted(() => ({
  status: vi.fn<() => Promise<DesktopServerStatus | null>>(),
  action: vi.fn<(a: string) => Promise<ServerActionResult>>(),
}))
vi.mock('../utils/desktop-server', () => ({
  fetchServerStatus: () => mock.status(),
  runServerAction: (a: string) => mock.action(a),
}))

const running: DesktopServerStatus = {
  running: true,
  status: 'ok',
  version: '2.40.0',
  backend: 'tmux',
  port: 7680,
  web: false,
  supervisor: 'systemd',
  busy: '',
}

const button = (name: string) => screen.getByRole('button', { name })

beforeEach(() => {
  mock.status.mockReset()
  mock.action.mockReset()
})

describe('ServerSection', () => {
  it('shows a running server; only Restart and Stop are offered', async () => {
    mock.status.mockResolvedValue(running)
    render(<ServerSection />)
    expect(await screen.findByText('Running · v2.40.0 · tmux')).toBeTruthy()
    expect(screen.getByText('Web access off: no TCP port')).toBeTruthy()
    expect((button('Start') as HTMLButtonElement).disabled).toBe(true)
    expect((button('Restart') as HTMLButtonElement).disabled).toBe(false)
    expect((button('Stop') as HTMLButtonElement).disabled).toBe(false)
  })

  it('reads the state again after a change elsewhere', async () => {
    mock.status
      .mockResolvedValueOnce(running)
      .mockResolvedValue({ ...running, backend: 'hc' })
    const { rerender } = render(<ServerSection reread={0} />)
    await screen.findByText('Running · v2.40.0 · tmux')
    rerender(<ServerSection reread={1} />)
    expect(await screen.findByText('Running · v2.40.0 · hc')).toBeTruthy()
  })

  it('shows the web port, and a server not running with Start only', async () => {
    mock.status.mockResolvedValueOnce({ ...running, web: true })
    const { unmount } = render(<ServerSection />)
    expect(await screen.findByText('Web access on, port 7680')).toBeTruthy()
    unmount()
    mock.status.mockResolvedValueOnce({
      ...running,
      running: false,
      version: '',
      backend: '',
    })
    render(<ServerSection />)
    expect(await screen.findByText('Not running')).toBeTruthy()
    expect((button('Start') as HTMLButtonElement).disabled).toBe(false)
    expect((button('Stop') as HTMLButtonElement).disabled).toBe(true)
  })

  it('shows ? for a version or backend the status does not name', async () => {
    mock.status.mockResolvedValueOnce({ ...running, version: '', backend: '' })
    render(<ServerSection />)
    expect(await screen.findByText('Running · v? · ?')).toBeTruthy()
  })

  it('says when the state cannot be read', async () => {
    mock.status.mockResolvedValue(null)
    render(<ServerSection />)
    expect(
      await screen.findByText('The app cannot read the state of this Termote.'),
    ).toBeTruthy()
  })

  it('disables every button while another change holds the server', async () => {
    mock.status.mockResolvedValue({ ...running, busy: 'update' })
    render(<ServerSection />)
    expect(
      await screen.findByText(/Another change of this Termote is in progress/),
    ).toBeTruthy()
    for (const name of ['Start', 'Restart', 'Stop'])
      expect((button(name) as HTMLButtonElement).disabled).toBe(true)
  })

  it('restarts, says so and reads the state again', async () => {
    mock.status.mockResolvedValue(running)
    let finish: (r: ServerActionResult) => void = () => {}
    mock.action.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve
      }),
    )
    render(<ServerSection />)
    fireEvent.click(await screen.findByRole('button', { name: 'Restart' }))
    expect(mock.action).toHaveBeenCalledWith('restart')
    expect(await screen.findByRole('button', { name: 'Working…' })).toBeTruthy()
    finish({ kind: 'done' })
    expect((await screen.findByRole('status')).textContent).toBe(
      'Termote restarted.',
    )
    await waitFor(() => expect(mock.status).toHaveBeenCalledTimes(2))
  })

  it.each([
    [
      { kind: 'done', warning: 'Your PATH was not read' },
      'Your PATH was not read',
    ],
    [
      { kind: 'busy' },
      'Another change of this Termote is in progress. Try again once it ends.',
    ],
    [
      { kind: 'failed', message: 'port in use' },
      'It did not work: port in use',
    ],
    [{ kind: 'failed' }, 'It did not work.'],
  ] as [ServerActionResult, string][])('tells %o', async (res, text) => {
    mock.status.mockResolvedValue({ ...running, running: false })
    mock.action.mockResolvedValue(res)
    render(<ServerSection />)
    fireEvent.click(await screen.findByRole('button', { name: 'Start' }))
    expect((await screen.findByRole('alert')).textContent).toBe(text)
  })

  it('says nothing after Cancel', async () => {
    mock.status.mockResolvedValue(running)
    mock.action.mockResolvedValue({ kind: 'cancelled' })
    render(<ServerSection />)
    fireEvent.click(await screen.findByRole('button', { name: 'Stop' }))
    await waitFor(() => expect(mock.status).toHaveBeenCalledTimes(2))
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.queryByRole('status')).toBeNull()
    expect(mock.action).toHaveBeenCalledWith('stop')
  })
})
