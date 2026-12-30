import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type MachineInfo, onViewOnlyRefusal } from '../hooks/use-mux-api'
import { renderWithLocale } from '../i18n/test-utils'
import { setCurrentMachineForTest } from '../utils/api-base'
import { GATE_MAX_BYTES } from '../utils/gate'
import { GateSection, OtherMachines } from './gate-section'

const { machines } = vi.hoisted(() => ({
  machines: { list: [] as MachineInfo[] },
}))
vi.mock('../hooks/use-machines', () => ({ useMachines: () => machines.list }))

const PI = '0000000000000001'
const NAS = '0000000000000002'
const OFF = '0000000000000003'
const machine = (id: string, label: string, status = 'online') =>
  ({ id, label, status }) as MachineInfo

type Answer = unknown | (() => Promise<Response>)
let answers: Record<string, Answer>
const asked: string[] = []

const calm = {
  verdict: 'go',
  measuring: false,
  slots: { limit: 2, used: 0 },
  running: 0,
  waiting: 0,
  commands: [],
  programs: [],
}
const busy = {
  verdict: 'hold',
  ioCounts: 'disk',
  measuring: false,
  reasons: [{ kind: 'disk' }, { kind: 'disk' }, { kind: 'space' }],
  cpu: 20.4,
  memory: 61,
  disks: [{ busy: 12 }, { busy: 97 }, { busy: null }],
  psi: { cpu: 0, memory: 0, io: 31 },
  slots: { limit: 2, used: 2 },
  running: 3,
  waiting: 5,
  commands: [
    {
      name: 'go build',
      label: 'night\u202Ely',
      state: 'running',
      seconds: 30,
      worktree: 'api',
      agent: 'claude',
    },
    { name: 'cargo test', state: 'paused', seconds: 125 },
    { name: '', state: 'over', seconds: 3700 },
    { name: 'make', state: 'waiting-slot', seconds: 5 },
    { name: 'tsc', state: 'waiting-load', reason: 'disk', seconds: 5 },
    { name: 'pnpm build', state: 'waiting-load', seconds: 5 },
  ],
  programs: [
    { name: 'cargo', readBps: 0, writeBps: 5 * 1024 ** 2, worktree: 'api' },
    { name: 'idler', readBps: 900, writeBps: 0 },
  ],
}

beforeEach(() => {
  answers = {}
  asked.length = 0
  machines.list = []
  vi.stubGlobal('fetch', async (url: string) => {
    asked.push(url)
    const a = answers[url]
    if (typeof a === 'function') return a()
    return a
      ? new Response(JSON.stringify(a))
      : new Response('{"error":"not found"}', { status: 404 })
  })
})
afterEach(() => {
  setCurrentMachineForTest('')
  vi.unstubAllGlobals()
})
const settle = () =>
  act(async () => {
    await new Promise((r) => setTimeout(r, 0))
  })

describe('GateSection', () => {
  it('says how to use it when nothing runs or waits', async () => {
    answers['/api/mux/gate'] = calm
    render(<GateSection />)
    expect(screen.getByText('Asking the machine…')).toBeTruthy()
    expect(await screen.findByText('0 of 2 slots in use')).toBeTruthy()
    expect(screen.getByText('The machine is not busy')).toBeTruthy()
    expect(screen.getByText('termote gate -- pnpm build')).toBeTruthy()
    expect(screen.queryByRole('list')).toBeNull()
  })

  it('lists what runs and what waits, with why', async () => {
    answers['/api/mux/gate'] = busy
    render(<GateSection />)
    expect(
      await screen.findByText('the disk is busy · little free space is left'),
    ).toBeTruthy()
    expect(screen.getByText('Overloaded: commands wait')).toBeTruthy()
    expect(
      screen.getAllByRole('term').map((dt) => dt.parentElement?.textContent),
    ).toEqual([
      'CPU20%',
      'Memory61%',
      'Disk busy97%',
      'Stalled by memory0%',
      'Stalled by the disk31%',
    ])
    expect(screen.getByText('3 running · 5 waiting')).toBeTruthy()
    for (const text of [
      'go build',
      'api · Claude Code',
      'Running for 30 s',
      'Paused after 2 min, until the machine has room',
      'A command',
      'Running beyond the slots for 1 h 01 min',
      'Waiting for a free slot for 5 s',
      'Waiting for 5 s: the disk is busy',
      'Waiting for 5 s: the machine is overloaded',
      'and 2 more',
    ]) {
      expect(screen.getByText(text), text).toBeTruthy()
    }
    expect(
      screen.getByRole('row', { name: 'cargo api 0 MB/s 5 MB/s' }),
    ).toBeTruthy()
    expect(screen.queryByText(/idler/)).toBeNull()
    // What reorders text is shown, not obeyed
    expect(screen.queryByText(/\u202E/)).toBeNull()
    expect(screen.getByText(/^night.+ly$/)).toBeTruthy()
  })

  it('says what the figures hold, and shows no agent it does not know', async () => {
    answers['/api/mux/gate'] = {
      ...busy,
      ioCounts: 'all',
      commands: [{ name: 'make', state: 'running', agent: 'constructor' }],
    }
    render(<GateSection />)
    expect(
      await screen.findByText(
        'Programs that read and write most, pipes and the network too',
      ),
    ).toBeTruthy()
    expect(screen.queryByText('Busiest programs on the disk')).toBeNull()
    expect(screen.getByText('make')).toBeTruthy()
  })

  it('gives a view-only device the counts and says why no more', async () => {
    const { commands: _c, programs: _p, ...view } = busy
    answers['/api/mux/gate'] = view
    render(<GateSection />)
    expect(await screen.findByText('3 running · 5 waiting')).toBeTruthy()
    expect(screen.getByText(/Only a device with full access/)).toBeTruthy()
    expect(screen.queryByRole('list')).toBeNull()
    expect(screen.queryByRole('button')).toBeNull()
    expect(asked).toEqual(['/api/mux/gate'])
  })

  it('says it still measures, or could not', async () => {
    answers['/api/mux/gate'] = { ...calm, verdict: 'unknown', measuring: true }
    const { unmount } = render(<GateSection />)
    expect(await screen.findByText('Measuring…')).toBeTruthy()
    unmount()
    answers['/api/mux/gate'] = { ...calm, verdict: 'unknown' }
    render(<GateSection />)
    expect(
      await screen.findByText('The load could not be measured'),
    ).toBeTruthy()
  })

  it('never shows what is not known as nothing', async () => {
    answers['/api/mux/gate'] = {
      ...calm,
      slots: { limit: 2, used: null },
      running: null,
      waiting: null,
      missing: { queue: 'timed_out', slots: 'timed_out', memory: 'failed' },
    }
    const { unmount } = render(<GateSection />)
    expect(await screen.findByText('Slots in use not known, of 2')).toBeTruthy()
    expect(screen.getByText('The queue is not known')).toBeTruthy()
    expect(
      screen.getByText(
        'Not known: memory (it could not be read), the queue (no answer in time), the slots in use (no answer in time)',
      ),
    ).toBeTruthy()
    expect(screen.queryByText(/Nothing runs or waits/)).toBeNull()
    unmount()
    // A command nobody can read is there all the same, and more slots than the
    // limit are told as they are
    answers['/api/mux/gate'] = {
      ...calm,
      slots: { limit: 2, used: 16 },
      unread: 1,
    }
    render(<GateSection />)
    expect(await screen.findByText('16 of 2 slots in use')).toBeTruthy()
    expect(
      screen.getByText('1 more in the queue could not be read'),
    ).toBeTruthy()
    expect(screen.queryByText(/Nothing runs or waits/)).toBeNull()
  })

  it('reads the open machine, and in Vietnamese', async () => {
    setCurrentMachineForTest(PI)
    answers[`/api/machines/${PI}/mux/gate`] = busy
    renderWithLocale(<GateSection />, 'vi')
    expect(
      await screen.findByText('3 lệnh đang chạy · 5 lệnh đang chờ'),
    ).toBeTruthy()
    expect(screen.getByText('và 2 lệnh nữa')).toBeTruthy()
    // The other machines are never asked for their slots. The open one is once
    // its status is on the screen, so that may come a moment later.
    await waitFor(() =>
      expect(asked).toEqual([
        `/api/machines/${PI}/mux/gate`,
        `/api/machines/${PI}/mux/gate/slots`,
      ]),
    )
  })
})

describe('OtherMachines', () => {
  it('is absent without another machine', () => {
    machines.list = [machine(OFF, 'Off', 'disabled')]
    const { container } = render(<OtherMachines />)
    expect(container.innerHTML).toBe('')
    expect(asked).toEqual([])
  })

  it('shows each machine on its own, a slow one holding up none', async () => {
    machines.list = [
      machine(PI, 'Pi\u202E'),
      machine(NAS, 'NAS'),
      machine(OFF, 'Off', 'disabled'),
    ]
    answers[`/api/machines/${PI}/mux/gate`] = () => new Promise(() => {})
    answers[`/api/machines/${NAS}/mux/gate`] = busy
    render(<OtherMachines />)
    const row = await screen.findByRole('button', {
      name: /NAS.*Overloaded · 3 running · 5 waiting/,
    })
    expect(screen.getByRole('button', { name: /^Pi.*Asking…/ })).toBeTruthy()
    expect(screen.queryByText(/\u202E/)).toBeNull()
    expect(screen.queryByText(/^Off$/)).toBeNull()
    expect(row.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByText('make')).toBeNull()
    fireEvent.click(row)
    expect(row.getAttribute('aria-expanded')).toBe('true')
    const item = within(row.closest('li') as HTMLElement)
    expect(item.getByText('make')).toBeTruthy()
    expect(item.getByText('2 of 2 slots in use')).toBeTruthy()
    expect(item.getByText('Names are as that machine gives them.')).toBeTruthy()
    fireEvent.click(row)
    expect(screen.queryByText('make')).toBeNull()
  })

  it('tells an older Termote, a machine not reached and a late one apart', async () => {
    machines.list = [machine(PI, 'Pi'), machine(NAS, 'NAS', 'offline')]
    answers[`/api/machines/${NAS}/mux/gate`] = async () =>
      new Response('{"error":"x","code":"machine_offline"}', { status: 502 })
    const { unmount } = render(<OtherMachines />)
    await settle()
    const old = screen.getByRole('button', { name: /^Pi.*Older Termote/ })
    const lost = screen.getByRole('button', { name: /^NAS.*Not reached/ })
    fireEvent.click(old)
    fireEvent.click(lost)
    expect(screen.getByText(/Termote is too old to tell/)).toBeTruthy()
    expect(screen.getByText(/^This machine does not answer/)).toBeTruthy()
    unmount()
    machines.list = [machine(PI, 'Pi')]
    answers[`/api/machines/${PI}/mux/gate`] = async () => {
      throw new DOMException('late', 'TimeoutError')
    }
    render(<OtherMachines />)
    await settle()
    fireEvent.click(screen.getByRole('button', { name: /^Pi.*Not reached/ }))
    expect(screen.getByText('It did not answer in 5 seconds.')).toBeTruthy()
    cleanup()
    answers[`/api/machines/${PI}/mux/gate`] = async () => {
      throw new TypeError('Failed to fetch')
    }
    render(<OtherMachines />)
    await settle()
    fireEvent.click(screen.getByRole('button', { name: /^Pi.*Not reached/ }))
    expect(
      screen.getByText('This device could not reach Termote.'),
    ).toBeTruthy()
  })

  it('says of a calm machine that it is not busy, not that a slot is free', async () => {
    machines.list = [machine(PI, 'Pi')]
    answers[`/api/machines/${PI}/mux/gate`] = {
      ...calm,
      slots: { limit: 2, used: 2 },
      running: 2,
    }
    const { unmount } = render(<OtherMachines />)
    expect(
      await screen.findByRole('button', {
        name: /^Pi.*Not busy · 2 running · 0 waiting/,
      }),
    ).toBeTruthy()
    unmount()
    renderWithLocale(<OtherMachines />, 'vi')
    expect(
      await screen.findByRole('button', { name: /^Pi.*Không bận/ }),
    ).toBeTruthy()
  })

  it('takes a refusal of a machine as its own, whatever its size', async () => {
    const heard = vi.fn()
    const off = onViewOnlyRefusal(heard)
    machines.list = [machine(PI, 'Pi'), machine(NAS, 'NAS')]
    answers[`/api/machines/${PI}/mux/gate`] = async () =>
      new Response('{"error":"x","code":"view_only"}', { status: 403 })
    answers[`/api/machines/${NAS}/mux/gate`] = async () =>
      new Response(`{"code":"${'x'.repeat(GATE_MAX_BYTES)}"}`, { status: 502 })
    render(<OtherMachines />)
    await settle()
    expect(
      screen.getByRole('button', { name: /^Pi.*Not reached/ }),
    ).toBeTruthy()
    const big = screen.getByRole('button', { name: /^NAS.*Not reached/ })
    fireEvent.click(big)
    expect(screen.getByText('Its answer could not be read.')).toBeTruthy()
    expect(heard).not.toHaveBeenCalled()
    off()
  })

  it('lists this server while another machine is open', async () => {
    setCurrentMachineForTest(PI)
    machines.list = [machine(PI, 'Pi')]
    answers['/api/mux/gate'] = { ...calm, verdict: 'unknown', measuring: true }
    render(<OtherMachines />)
    expect(
      await screen.findByRole('button', { name: /^This machine.*Measuring…/ }),
    ).toBeTruthy()
    expect(asked).toEqual(['/api/mux/gate'])
  })
})
