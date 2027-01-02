import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadLocale } from '../i18n/catalogs'
import { renderWithLocale } from '../i18n/test-utils'
import type { BackendOffer, SwitchResult } from '../utils/backend-switch'
import { BackendMoveHint, BackendSwitchCard } from './backend-switch-card'

const mock = vi.hoisted(() => ({
  offer: vi.fn<() => Promise<BackendOffer | null>>(),
  move: vi.fn<(to: string) => Promise<SwitchResult>>(),
  write: vi.fn<(text: string) => Promise<void>>(),
  desktop: true,
  machine: '',
}))
vi.mock('../utils/backend-switch', async (orig) => ({
  ...(await orig<typeof import('../utils/backend-switch')>()),
  fetchBackendOffer: () => mock.offer(),
  switchBackend: (to: string) => mock.move(to),
}))
vi.mock('../utils/copy-text', () => ({
  writeClipboard: (text: string) => mock.write(text),
}))
vi.mock('../utils/desktop', async (orig) => ({
  ...(await orig<typeof import('../utils/desktop')>()),
  isDesktop: () => mock.desktop,
}))
vi.mock('../utils/api-base', async (orig) => ({
  ...(await orig<typeof import('../utils/api-base')>()),
  currentMachine: () => mock.machine,
}))

const onTmux: BackendOffer = {
  saved: 'tmux',
  savedName: 'psmux',
  to: ['hc', 'herdr'],
  back: '',
  backName: '',
  resume: false,
}
const onHc: BackendOffer = {
  saved: 'hc',
  savedName: 'herdr-core',
  to: [],
  back: 'tmux',
  backName: 'tmux',
  resume: false,
}

beforeEach(() => {
  localStorage.clear()
  mock.offer.mockReset()
  mock.move.mockReset()
  mock.write.mockReset()
  mock.write.mockResolvedValue()
  mock.desktop = true
  mock.machine = ''
})
afterEach(() => vi.useRealTimers())

describe('BackendSwitchCard', () => {
  it('joins an agent and why it stayed with the marks of the language', async () => {
    await loadLocale('zh-CN')
    mock.offer.mockResolvedValueOnce(onTmux).mockResolvedValue(onHc)
    mock.move.mockResolvedValue({
      kind: 'done',
      agents: [
        {
          workspace: 'api',
          tab: 'tab 2',
          name: 'claude',
          state: 'stays',
          reason: 'working',
          command: '',
        },
      ],
    })
    renderWithLocale(<BackendSwitchCard />, 'zh-CN')
    const go = await screen.findByRole('button', {
      name: '切换到 herdr-core…',
    })
    await act(async () => fireEvent.click(go))
    expect(
      screen.getByText('api / tab 2：claude（正在工作）'),
    ).toBeInTheDocument()
  })

  it('tells what became of the agents taken along', async () => {
    mock.offer.mockResolvedValueOnce(onTmux).mockResolvedValue(onHc)
    const agent = { workspace: 'api', name: 'claude', tab: '', command: '' }
    mock.move.mockResolvedValue({
      kind: 'done',
      agents: [
        { ...agent, state: 'moved' },
        { ...agent, name: 'codex', state: 'stays', reason: 'working' },
        { ...agent, tab: 'tab 2', state: 'stays', reason: 'target_busy' },
        { ...agent, state: 'failed', command: 'claude --resume x' },
      ],
    })
    render(<BackendSwitchCard />)
    const go = await screen.findByRole('button', {
      name: 'Move to herdr-core…',
    })
    await act(async () => fireEvent.click(go))
    expect(screen.getByText(/^Agents that came along: 1\./)).toBeInTheDocument()
    expect(screen.getByText('api: codex (it works)')).toBeInTheDocument()
    expect(
      screen.getByText(
        'api / tab 2: claude (its pane in herdr-core runs something else)',
      ),
    ).toBeInTheDocument()
    expect(screen.getByText('claude --resume x')).toBeInTheDocument()
    mock.move.mockResolvedValue({ kind: 'cancelled' })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Go back to tmux…' })),
    )
    expect(screen.queryByText('claude --resume x')).toBeNull()
  })

  it('suggests the move, runs it and offers the way back', async () => {
    mock.offer.mockResolvedValueOnce(onTmux).mockResolvedValue(onHc)
    let end: (r: SwitchResult) => void = () => {}
    mock.move.mockReturnValue(new Promise((r) => (end = r)))
    render(<BackendSwitchCard />)
    expect(await screen.findByText(/^psmux only keeps/)).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Move to Herdr…' }),
    ).toBeInTheDocument()
    const go = screen.getByRole('button', { name: 'Move to herdr-core…' })
    fireEvent.click(go)
    expect(mock.move).toHaveBeenCalledWith('hc')
    expect(go).toBeDisabled()
    expect(screen.getByRole('status')).toHaveTextContent('every device drops')
    await act(async () => end({ kind: 'done', agents: [] }))
    expect(screen.getByRole('status')).toHaveTextContent(
      'Termote now uses herdr-core.',
    )
    mock.move.mockResolvedValue({ kind: 'cancelled' })
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Go back to tmux…' })),
    )
    expect(mock.move).toHaveBeenLastCalledWith('tmux')
  })

  it('goes on with a move that was cut short', async () => {
    mock.offer.mockResolvedValue({ ...onHc, resume: true })
    mock.move.mockResolvedValue({ kind: 'cancelled' })
    render(<BackendSwitchCard />)
    fireEvent.click(
      await screen.findByRole('button', {
        name: 'Finish the move to herdr-core…',
      }),
    )
    await waitFor(() => expect(mock.offer).toHaveBeenCalledTimes(2))
    expect(mock.move).toHaveBeenCalledWith('hc')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it.each([
    [
      { kind: 'rolledBack', message: 'why' },
      'herdr-core did not start, so Termote uses psmux again. Reason: why',
    ],
    [
      { kind: 'unfinished', agents: [] },
      'Termote now uses herdr-core, but not everything was made there.',
    ],
    [{ kind: 'busy' }, /Another change/],
    [{ kind: 'failed', message: 'why' }, 'It did not work: why'],
    [{ kind: 'failed' }, 'It did not work.'],
  ] as [SwitchResult, string | RegExp][])('says %j', async (res, text) => {
    mock.offer.mockResolvedValue(onTmux)
    mock.move.mockResolvedValue(res)
    render(<BackendSwitchCard />)
    fireEvent.click(
      await screen.findByRole('button', { name: 'Move to herdr-core…' }),
    )
    expect(await screen.findByRole('alert')).toHaveTextContent(text)
  })

  it('keeps only the buttons after Not now', async () => {
    mock.offer.mockResolvedValue(onTmux)
    const { unmount } = render(<BackendSwitchCard />)
    fireEvent.click(await screen.findByRole('button', { name: 'Not now' }))
    expect(screen.queryByText(/only keeps/)).toBeNull()
    unmount()
    render(<BackendSwitchCard />)
    expect(
      await screen.findByRole('button', { name: 'Move to herdr-core…' }),
    ).toBeInTheDocument()
    expect(screen.queryByText(/only keeps/)).toBeNull()
  })

  it('shows nothing for an older Termote, without a move, or on a machine', async () => {
    mock.offer.mockResolvedValueOnce(null)
    const a = render(<BackendSwitchCard />)
    await waitFor(() => expect(mock.offer).toHaveBeenCalledTimes(1))
    expect(a.container).toBeEmptyDOMElement()
    mock.offer.mockResolvedValue({ ...onHc, back: '', backName: '' })
    const b = render(<BackendSwitchCard />)
    await waitFor(() => expect(mock.offer).toHaveBeenCalledTimes(2))
    await act(async () => {})
    expect(b.container).toBeEmptyDOMElement()
    mock.machine = 'pi'
    const c = render(<BackendSwitchCard />)
    await act(async () => {})
    expect(c.container).toBeEmptyDOMElement()
    expect(mock.offer).toHaveBeenCalledTimes(2)
  })
})

describe('BackendSwitchCard among the other cards', () => {
  it('tells of every move that may have restarted Termote', async () => {
    mock.offer.mockResolvedValue(onTmux)
    const moved = vi.fn()
    render(<BackendSwitchCard onMoved={moved} />)
    const go = await screen.findByRole('button', {
      name: 'Move to herdr-core…',
    })
    const ends: [SwitchResult, number][] = [
      [{ kind: 'cancelled' }, 0],
      [{ kind: 'busy' }, 0],
      [{ kind: 'done', agents: [] }, 1],
      [{ kind: 'rolledBack' }, 2],
      [{ kind: 'unfinished', agents: [] }, 3],
      [{ kind: 'failed' }, 4],
    ]
    for (const [res, calls] of ends) {
      mock.move.mockResolvedValue(res)
      await act(async () => fireEvent.click(go))
      expect(moved).toHaveBeenCalledTimes(calls)
    }
  })

  it('reads the offer again when the options changed', async () => {
    mock.offer.mockResolvedValueOnce(onTmux).mockResolvedValue(onHc)
    const { rerender } = render(<BackendSwitchCard reread={0} />)
    await screen.findByRole('button', { name: 'Move to herdr-core…' })
    rerender(<BackendSwitchCard reread={1} />)
    expect(
      await screen.findByRole('button', { name: 'Go back to tmux…' }),
    ).toBeInTheDocument()
  })
})

describe('BackendMoveHint', () => {
  it('shows the command to copy in a browser, and no button to move', async () => {
    mock.desktop = false
    render(<BackendMoveHint from="tmux" to="hc" />)
    expect(screen.getByText('termote backend switch hc')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Move to/ })).toBeNull()
    vi.useFakeTimers()
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Copy' })),
    )
    expect(mock.write).toHaveBeenCalledWith('termote backend switch hc')
    expect(screen.getByRole('status')).toHaveTextContent(/copied/i)
    // Copied again: it says so for two seconds from then
    act(() => vi.advanceTimersByTime(1500))
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Copied' })),
    )
    act(() => vi.advanceTimersByTime(1500))
    expect(screen.getByRole('status')).toHaveTextContent(/copied/i)
    act(() => vi.advanceTimersByTime(500))
    expect(screen.getByRole('status')).toHaveTextContent('')
    mock.write.mockRejectedValue(new Error('no clipboard'))
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Copy' })),
    )
    expect(screen.getByRole('status')).toHaveTextContent('')
    fireEvent.click(screen.getByRole('button', { name: 'Not now' }))
    expect(screen.queryByText('termote backend switch hc')).toBeNull()
  })

  it('names the machine, in the desktop app too, which hides its own', () => {
    const { container, unmount } = render(
      <BackendMoveHint from="tmux" to="hc" />,
    )
    expect(container).toBeEmptyDOMElement()
    unmount()
    render(<BackendMoveHint from="Zellij" to="herdr" machine="pi" />)
    expect(screen.getByText(/in a terminal on pi:/)).toBeInTheDocument()
    expect(screen.getByText('termote backend switch herdr')).toBeInTheDocument()
  })
})
