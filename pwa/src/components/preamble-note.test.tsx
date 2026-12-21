import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { PreambleNote, schedulePreambleVia } from './preamble-note'

describe('PreambleNote', () => {
  it.each([
    ['system', 'It goes to the agent as instructions of its own'],
    ['prefix', 'It goes before the prompt'],
    ['skipped_slash', 'Not sent: the prompt starts with a "/" command'],
  ])('folds the text and says how it goes (%s)', (via, how) => {
    render(<PreambleNote text={'No one is here.\nAsk.'} v={1} via={via} />)
    const summary = screen.getByText("Termote's note to the agent (version 1)")
    fireEvent.click(summary)
    expect(screen.getByText(/It is not part of what you approve/)).toBeVisible()
    expect(screen.getByText(new RegExp(how))).toBeInTheDocument()
    expect(screen.getByText(/No one is here/).textContent).toBe(
      'No one is here.\nAsk.\n',
    )
  })

  it('leaves out how it goes when the server names no known way', () => {
    render(<PreambleNote text="x" v={2} via="later" />)
    expect(screen.queryByText(/It goes/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Not sent/)).not.toBeInTheDocument()
  })
})

describe('schedulePreambleVia', () => {
  it('follows the agents that take it as instructions, then the prompt', () => {
    expect(schedulePreambleVia(['claude'], 'claude', '/review')).toBe('system')
    expect(schedulePreambleVia(['claude'], 'opencode', '/review')).toBe(
      'skipped_slash',
    )
    expect(schedulePreambleVia([], 'opencode', 'fix it')).toBe('prefix')
  })
})
