import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { TranscriptEntry, TranscriptPart } from '../hooks/use-mux-api'
import { TranscriptReader } from './history-transcript-view'

const tool = (id: string, part: Partial<TranscriptPart>): TranscriptEntry => ({
  id,
  role: 'assistant',
  parts: [{ kind: 'tool', toolId: id, tool: 'Bash', result: 'ok', ...part }],
})
const bash = (id: string, command: string, more?: Partial<TranscriptPart>) =>
  tool(id, { detail: { command }, ...more })
const said = (id: string, text: string): TranscriptEntry => ({
  id,
  role: 'assistant',
  parts: [{ kind: 'text', text }],
})
const lines = (n: number, first: string) =>
  [first, ...Array.from({ length: n }, (_, i) => `line ${i}`)].join('\n')

const reader = (entries: TranscriptEntry[], working = false) => (
  <TranscriptReader
    entries={entries}
    hasOlder={false}
    loadingOlder={false}
    loadOlder={vi.fn()}
    scroll="follow"
    working={working}
    notify={vi.fn()}
    imagePane=""
    testId="reader"
  />
)

const toggle = () =>
  screen.queryByRole('button', { name: 'Search commands and output too' })
const status = (text: string) => screen.findByText(text)
const words = (value: string) =>
  fireEvent.change(screen.getByRole('textbox', { name: 'Find' }), {
    target: { value },
  })
const older = () =>
  fireEvent.click(screen.getByRole('button', { name: 'Older message' }))
// Find open over the entries, tool calls searched
const find = (entries: TranscriptEntry[], value: string, working?: boolean) => {
  const view = render(reader(entries, working))
  fireEvent.keyDown(document.body, { key: 'f', ctrlKey: true })
  fireEvent.click(toggle() as HTMLElement)
  words(value)
  return view
}
const runHeaders = () =>
  screen.getAllByRole('button', { name: /^(Working|Worked)/ })
const isOpen = (el: HTMLElement) => el.getAttribute('aria-expanded') === 'true'
const shown = (text: string) =>
  screen.getByTestId('reader').textContent?.includes(text)

beforeEach(() => {
  Element.prototype.scrollIntoView ??= () => {}
})

describe('find in tool calls', () => {
  it('is offered only where there are some, and off at first', async () => {
    const { unmount } = render(reader([said('a', 'needle')]))
    fireEvent.keyDown(document.body, { key: 'f', ctrlKey: true })
    expect(toggle()).toBeNull()
    unmount()

    render(reader([said('a', 'hello'), bash('b', 'ls', { result: 'needle' })]))
    fireEvent.keyDown(document.body, { key: 'f', ctrlKey: true })
    expect(toggle()).toHaveAttribute('aria-pressed', 'false')
    words('needle')
    expect(await status('No matches')).toBeTruthy()
    fireEvent.click(toggle() as HTMLElement)
    expect(toggle()).toHaveAttribute('aria-pressed', 'true')
    expect(await status('Message 1 of 1')).toBeTruthy()
  })

  it('opens the run, the step and its whole output, and folds them on leaving', async () => {
    const entries = [
      bash('a', 'first', { result: lines(20, 'needle one') }),
      bash('b', 'other'),
      said('t', 'between'),
      bash('c', 'second', { result: lines(20, 'needle two') }),
    ]
    find(entries, 'needle')
    await status('Message 1 of 2')
    expect(runHeaders().map(isOpen)).toEqual([false, true])
    expect(shown('needle two')).toBe(true)
    expect(shown('line 19')).toBe(true)
    older()
    expect(runHeaders().map(isOpen)).toEqual([true, false])
    expect(shown('needle one')).toBe(true)
    expect(shown('needle two')).toBe(false)
    // The step beside it stays a line
    expect(screen.getByRole('button', { name: 'Ran other' })).toHaveAttribute(
      'aria-expanded',
      'false',
    )
    // Other words, found nowhere: nothing stays open
    words('nowhere')
    await status('No matches')
    expect(runHeaders().map(isOpen)).toEqual([false, false])
  })

  it('leaves what it opened as find closes', async () => {
    find([bash('a', 'ls', { result: 'needle' })], 'needle')
    await status('Message 1 of 1')
    fireEvent.click(screen.getByRole('button', { name: 'Close find' }))
    expect(shown('needle')).toBe(true)
  })

  it('the reader folds it, and going there again opens it', async () => {
    find([bash('a', 'ls', { result: 'needle' })], 'needle')
    await status('Message 1 of 1')
    fireEvent.click(screen.getByRole('button', { name: 'Ran ls' }))
    expect(shown('needle')).toBe(false)
    older()
    expect(shown('needle')).toBe(true)
    fireEvent.click(runHeaders()[0])
    expect(runHeaders().map(isOpen)).toEqual([false])
    older()
    expect(runHeaders().map(isOpen)).toEqual([true])
    expect(shown('needle')).toBe(true)
  })

  it('what the reader pressed inside stays open', async () => {
    const entries = [
      said('s', 'needle said'),
      bash('a', 'ls', { result: lines(20, 'needle') }),
    ]
    find(entries, 'needle')
    await status('Message 1 of 2')
    fireEvent.click(screen.getByText(/^needle\s+line 0/))
    older()
    expect(await status('Message 2 of 2')).toBeTruthy()
    expect(runHeaders().map(isOpen)).toEqual([true])
    expect(shown('line 0')).toBe(true)
    // Its output's own button folds it
    fireEvent.click(screen.getByRole('button', { name: 'Hide output' }))
    expect(shown('line 0')).toBe(false)
  })

  it('a press in another run is kept as without find', async () => {
    const entries = [
      bash('a', 'ls'),
      said('t', 'between'),
      bash('b', 'pwd', { result: 'needle' }),
    ]
    find(entries, 'needle')
    await status('Message 1 of 1')
    fireEvent.click(runHeaders()[0])
    fireEvent.click(screen.getByRole('button', { name: 'Ran ls' }))
    expect(runHeaders().map(isOpen)).toEqual([true, true])
    fireEvent.click(runHeaders()[0])
    expect(runHeaders().map(isOpen)).toEqual([false, true])
  })

  it('shows an earlier step of the run going on', async () => {
    const steps = Array.from({ length: 10 }, (_, i) => bash(`${i}`, `cmd${i}`))
    find(steps, 'cmd2', true)
    await status('Message 1 of 1')
    expect(screen.queryByText('Ran cmd1')).toBeNull()
    expect(screen.getByText('Ran cmd2')).toBeTruthy()
    // Newer steps, in the tail anyway, take nothing away
    words('cmd9')
    await waitFor(() => expect(screen.queryByText('Ran cmd2')).toBeNull())
    expect(screen.getByText('Ran cmd4')).toBeTruthy()
  })

  it('opens a long command and a long edit whole', async () => {
    const { container } = find(
      [
        bash('a', lines(9, 'needle')),
        tool('b', {
          tool: 'Edit',
          input: '/repo/deep/file.ts',
          detail: { edits: [{ old: '', new: lines(30, 'needle') }] },
        }),
      ],
      'needle',
    )
    await status('Message 1 of 2')
    expect(container.querySelector('[data-quote-clip]')).toBeNull()
    expect(screen.getByRole('button', { name: 'Show less' })).toBeTruthy()
    // Pressed inside, it stays so
    fireEvent.click(screen.getByText('line 3'))
    older()
    expect(screen.getAllByRole('button', { name: 'Show less' })).toHaveLength(2)
  })

  it('shows a path whole when the words are in it', async () => {
    const edit = tool('a', { tool: 'Edit', input: '/repo/deep/file.ts' })
    find([edit], 'repo/deep')
    await status('Message 1 of 1')
    expect(screen.getByText('/repo/deep/file.ts')).toBeTruthy()
    words('file.ts')
    await waitFor(() =>
      expect(screen.getByText('/repo/deep/file.ts')).toBeTruthy(),
    )
  })

  it('opens a skill asked to do it, or failing with it', async () => {
    const skill = (id: string, more: Partial<TranscriptPart>) =>
      tool(id, { tool: 'Skill', input: 'ak-cook', ...more })
    find(
      [
        skill('a', { isError: true, result: 'needle unknown' }),
        skill('b', { detail: { description: 'the needle' } }),
      ],
      'needle',
    )
    await status('Message 1 of 2')
    expect(screen.getByText('the needle')).toBeTruthy()
    older()
    expect(screen.getByText('needle unknown')).toBeTruthy()
    expect(screen.queryByText('the needle')).toBeNull()
  })

  it('a step outside a run opens too', async () => {
    const mixed: TranscriptEntry = {
      id: 'm',
      role: 'assistant',
      parts: [
        { kind: 'text', text: 'Look' },
        { kind: 'tool', tool: 'Bash', result: lines(20, 'needle') },
      ],
    }
    find([mixed], 'needle')
    await status('Message 1 of 1')
    expect(shown('needle')).toBe(true)
  })
})
