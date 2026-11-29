import { describe, expect, it } from 'vitest'
import { agentTitle, pageTitle, WAITING_MARK } from './page-title'

describe('pageTitle', () => {
  it('is the app name alone with nothing open', () => {
    expect(pageTitle({})).toBe('Termote')
  })

  it('names the open tab', () => {
    expect(pageTitle({ target: 'Tab 5' })).toBe('Tab 5 · Termote')
  })

  it('adds the machine when it is another one', () => {
    expect(pageTitle({ target: 'Tab 5', machine: 'pi' })).toBe(
      'Tab 5 · pi · Termote',
    )
    expect(pageTitle({ machine: 'pi' })).toBe('pi · Termote')
  })

  it('marks an agent waiting on you', () => {
    expect(pageTitle({ target: 'Tab 5', waiting: true })).toBe(
      `${WAITING_MARK} Tab 5 · Termote`,
    )
    expect(pageTitle({ waiting: true })).toBe(`${WAITING_MARK} Termote`)
  })
})

describe('agentTitle', () => {
  it('is the task an agent named, without its spinner or mark', () => {
    expect(agentTitle({ hasAgent: true, title: '✳ Fix the login bug' })).toBe(
      'Fix the login bug',
    )
    expect(agentTitle({ hasAgent: true, title: '⠐ Fix it' })).toBe('Fix it')
    expect(agentTitle({ hasAgent: true, title: 'Plain' })).toBe('Plain')
  })

  it('is none for a shell, a pane with no title or only a mark', () => {
    expect(agentTitle(undefined)).toBeUndefined()
    expect(agentTitle({ hasAgent: false, title: 'me@box: ~' })).toBeUndefined()
    expect(agentTitle({ hasAgent: true })).toBeUndefined()
    expect(agentTitle({ hasAgent: true, title: '✳ ' })).toBeUndefined()
  })
})
