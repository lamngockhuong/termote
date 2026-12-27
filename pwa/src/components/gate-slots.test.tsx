import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { renderWithLocale } from '../i18n/test-utils'
import { setCurrentMachineForTest } from '../utils/api-base'
import { GateSection } from './gate-section'

vi.mock('../hooks/use-machines', () => ({ useMachines: () => [] }))

const PI = '0000000000000001'
const basis = { commands: 40, days: 5, waitedPercent: 35 }
let limit: number
let slots: Record<string, unknown>
let refuse: (() => Promise<Response>) | null
let status: () => Promise<Response>
const asked: string[] = []
const sent: unknown[] = []

const json = (body: unknown, code = 200) =>
  new Response(JSON.stringify(body), { status: code })

beforeEach(() => {
  limit = 2
  refuse = null
  asked.length = 0
  sent.length = 0
  slots = { default: 2, custom: false, max: 16, canChange: true, advice: null }
  status = async () =>
    json({
      verdict: 'go',
      slots: { limit, used: 2 },
      running: 2,
      waiting: 0,
      commands: [],
    })
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    asked.push(`${init?.method ?? 'GET'} ${url}`)
    if (url.endsWith('/gate')) return status()
    if (init?.method === 'PUT') {
      const { slots: n } = JSON.parse(init.body as string)
      sent.push(n)
      if (refuse) return refuse()
      limit = n ?? 2
      slots = { ...slots, custom: n !== null }
    }
    return json({ slots: limit, ...slots })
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
const button = (name: string | RegExp) => screen.getByRole('button', { name })
const press = async (name: string | RegExp) => {
  fireEvent.click(button(name))
  await settle()
}
const disabled = (name: string) => (button(name) as HTMLButtonElement).disabled
const number = () => screen.getByRole('status').textContent

describe('the number of slots', () => {
  it('opens from the slots in use, and sends nothing until Save', async () => {
    render(<GateSection />)
    await settle()
    const toggle = button('2 of 2 slots in use')
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull()
    await press('2 of 2 slots in use')
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
    const panel = document.getElementById(
      toggle.getAttribute('aria-controls') as string,
    ) as HTMLElement
    expect(
      within(panel).getByText('Default of this machine: 2 slots'),
    ).toBeTruthy()
    expect(within(panel).getByText(/use more CPU and memory/)).toBeTruthy()
    expect(disabled('Save')).toBe(true)
    expect(screen.queryByRole('button', { name: 'Use the default' })).toBeNull()
    await press('More slots')
    expect(number()).toBe('3')
    expect(screen.queryByText(/not stopped/)).toBeNull()
    await press('Fewer slots')
    await press('Fewer slots')
    expect(number()).toBe('1')
    expect(button('Fewer slots').getAttribute('aria-disabled')).toBe('true')
    await press('Fewer slots')
    expect(number()).toBe('1')
    expect(
      screen.getByText('Commands that already run are not stopped.'),
    ).toBeTruthy()
    expect(sent).toEqual([])
  })

  it('shows the saved number at once, and goes back to the default', async () => {
    render(<GateSection />)
    await settle()
    await press('2 of 2 slots in use')
    await press('More slots')
    // The status after the save is slow: the number is shown all the same
    const answer = status
    let go = () => {}
    status = () =>
      new Promise((r) => {
        go = () => void answer().then(r)
      })
    await press('Save')
    expect(sent).toEqual([3])
    expect(button('2 of 3 slots in use')).toBeTruthy()
    const saved = screen.getByText(/^Saved\./)
    expect(document.activeElement).toBe(saved)
    go()
    await settle()
    expect(button('2 of 3 slots in use')).toBeTruthy()
    expect(asked.filter((a) => a === 'GET /api/mux/gate')).toHaveLength(2)
    // With the first status, and when the block opened
    expect(asked.filter((a) => a === 'GET /api/mux/gate/slots')).toHaveLength(2)
    status = answer
    await press('More slots')
    expect(screen.queryByText(/^Saved\./)).toBeNull()
    // Only picked, as a number is; a second press takes it back
    await press('Use the default')
    expect(button('Use the default').getAttribute('aria-pressed')).toBe('true')
    expect(number()).toBe('2')
    await press('Use the default')
    expect(number()).toBe('3')
    expect(disabled('Save')).toBe(true)
    await press('Use the default')
    expect(sent).toEqual([3])
    await press('Save')
    expect(sent).toEqual([3, null])
    expect(number()).toBe('2')
    expect(button('2 of 2 slots in use')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Use the default' })).toBeNull()
  })

  it('keeps the picked number when a save fails, and says why', async () => {
    render(<GateSection />)
    await settle()
    await press('2 of 2 slots in use')
    await press('More slots')
    const ends: [() => Promise<Response>, RegExp][] = [
      [
        async () => json({ code: 'gate_settings_unreadable' }, 409),
        /cannot be read, so nothing was changed/,
      ],
      [
        async () => json({ error: '/home/x: failed' }, 500),
        /^It could not be saved/,
      ],
      [async () => Promise.reject(new TypeError('x')), /^No answer came/],
    ]
    for (const [answer, text] of ends) {
      refuse = answer
      await press('Save')
      expect(screen.getByText(text)).toBeTruthy()
      expect(number()).toBe('3')
      expect(button('2 of 2 slots in use')).toBeTruthy()
    }
    expect(screen.queryByText(/home/)).toBeNull()
  })

  it('locks its buttons while it saves', async () => {
    slots.custom = true
    render(<GateSection />)
    await settle()
    await press('2 of 2 slots in use')
    await press('More slots')
    refuse = () => new Promise(() => {})
    await press('Save')
    for (const name of [
      'Saving…',
      'More slots',
      'Fewer slots',
      'Use the default',
    ])
      expect(disabled(name), name).toBe(true)
  })

  it('shows advice for another number without a tap, and only fills it in', async () => {
    slots.advice = { action: 'raise', suggested: 3, basis }
    render(<GateSection />)
    await settle()
    expect(
      screen.getByText(
        'Try 3 slots: 35% of commands had to wait, mostly while the machine had room',
      ),
    ).toBeTruthy()
    await press('Choose 3')
    expect(number()).toBe('3')
    expect(sent).toEqual([])
    slots.advice = { action: 'keep', suggested: null, basis }
    await press('Save')
    expect(sent).toEqual([3])
    expect(screen.queryByText(/^Try/)).toBeNull()
    expect(
      screen.getByText(/^The last 40 commands do not call for/),
    ).toBeTruthy()
  })

  it('tells the other advice only once opened', async () => {
    for (const [action, text] of [
      ['not_enough', /Commands: 40, days: 2; it takes 30 on 3 days/],
      ['not_measured', /^No advice: too little/],
    ] as const) {
      slots.advice = {
        action,
        suggested: null,
        basis: { ...basis, days: 2 },
      }
      const { unmount } = render(<GateSection />)
      await settle()
      expect(screen.queryByText(text)).toBeNull()
      await press('2 of 2 slots in use')
      expect(screen.getByText(text)).toBeTruthy()
      unmount()
    }
  })

  it('gives the command to a client that may not change it', async () => {
    slots.canChange = false
    slots.advice = { action: 'lower', suggested: 1, basis }
    render(<GateSection />)
    await settle()
    expect(screen.getByText(/^Try 1 slot: memory ran short/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: /^Choose/ })).toBeNull()
    await press('2 of 2 slots in use')
    expect(screen.getByText('termote gate config set slots 1')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull()
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('names the default in that command without advice for a number', async () => {
    slots.canChange = false
    render(<GateSection />)
    await settle()
    await press('2 of 2 slots in use')
    expect(screen.getByText('termote gate config set slots 2')).toBeTruthy()
  })

  it('stays as it was for a Termote without the request', async () => {
    slots = { slots: 'x' }
    render(<GateSection />)
    await settle()
    expect(screen.getByText('2 of 2 slots in use')).toBeTruthy()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('keeps the number being picked when one status is lost', async () => {
    const { rerender } = render(<GateSection />)
    await settle()
    await press('2 of 2 slots in use')
    await press('More slots')
    status = async () => json({ code: 'machine_offline' }, 502)
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await settle()
    expect(button('Slots in use not known, of 2')).toBeTruthy()
    expect(number()).toBe('3')
    // Another machine starts anew
    setCurrentMachineForTest(PI)
    status = () => new Promise(() => {})
    rerender(<GateSection />)
    await settle()
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.getByText('Asking the machine…')).toBeTruthy()
  })

  it('follows a number set elsewhere, once', async () => {
    slots.advice = { action: 'raise', suggested: 4, basis }
    render(<GateSection />)
    await settle()
    await press('2 of 2 slots in use')
    limit = 4
    slots = { ...slots, custom: true, advice: null }
    const again = () => {
      act(() => {
        document.dispatchEvent(new Event('visibilitychange'))
      })
      return settle()
    }
    await again()
    expect(button('2 of 4 slots in use')).toBeTruthy()
    expect(number()).toBe('4')
    expect(screen.queryByText(/^Try/)).toBeNull()
    await press('Fewer slots')
    expect(disabled('Save')).toBe(false)
    await again()
    expect(number()).toBe('3')
    expect(asked.filter((a) => a === 'GET /api/mux/gate/slots')).toHaveLength(3)
  })

  it('offers the default also when somebody else set that same number', async () => {
    render(<GateSection />)
    await settle()
    slots.custom = true
    await press('2 of 2 slots in use')
    await press('Use the default')
    expect(number()).toBe('2')
    expect(disabled('Save')).toBe(false)
    await press('Save')
    expect(sent).toEqual([null])
    expect(screen.queryByRole('button', { name: 'Use the default' })).toBeNull()
  })

  it('shows the saved number also when a status came meanwhile', async () => {
    render(<GateSection />)
    await settle()
    await press('2 of 2 slots in use')
    await press('More slots')
    let done = (_: Response) => {}
    refuse = () =>
      new Promise((r) => {
        done = r
      })
    await press('Save')
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await settle()
    // The user moves on, and keeps the focus
    const toggle = button('2 of 2 slots in use')
    toggle.focus()
    status = () => new Promise(() => {})
    done(json({ ...slots, slots: 3, custom: true }))
    await settle()
    expect(button('2 of 3 slots in use')).toBe(toggle)
    expect(screen.getByText(/^Saved\./)).toBeTruthy()
    expect(document.activeElement).toBe(toggle)
  })

  it('speaks Vietnamese', async () => {
    slots.advice = { action: 'raise', suggested: 3, basis }
    renderWithLocale(<GateSection />, 'vi')
    await settle()
    expect(
      screen.getByText(
        'Nên thử 3 suất: 35% lệnh phải chờ, phần lớn là lúc máy còn rảnh',
      ),
    ).toBeTruthy()
    await press('Đang dùng 2/2 suất')
    expect(screen.getByText('Mặc định của máy này: 2 suất')).toBeTruthy()
  })
})
