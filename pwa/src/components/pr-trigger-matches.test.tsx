import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ read: vi.fn() }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchPRTriggerMatches: (c: unknown) => api.read(c),
}))

import { RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { PRTriggerMatches } from './pr-trigger-matches'

const t = tFor('en')
const CONDITION = {
  workspace: 'w1',
  logins: ['alice'],
  reviewers: [],
  base: 'main',
  drafts: false,
}
const button = () =>
  screen.getByRole('button', { name: t('jobs.prTriggers.matches.show') })
const list = () =>
  screen.queryByRole('region', { name: t('jobs.prTriggers.matches.title') })

beforeEach(() => {
  api.read.mockReset()
})

describe('PRTriggerMatches', () => {
  it('reads once asked and lists what matches, with what it does not do', async () => {
    let land: (m: unknown) => void = () => {}
    api.read.mockReturnValue(
      new Promise((r) => {
        land = r
      }),
    )
    const { rerender } = render(<PRTriggerMatches condition={CONDITION} />)
    expect(api.read).not.toHaveBeenCalled()
    fireEvent.click(button())
    expect(button()).toBeDisabled()
    expect(screen.getByRole('status')).toHaveTextContent(
      t('jobs.prTriggers.matches.reading'),
    )
    await act(async () =>
      land({
        prs: [
          {
            number: 7,
            url: 'https://github.com/o/r/pull/7',
            author: 'alice',
            created: '2026-12-23T00:00:00Z',
          },
          {
            number: 8,
            url: 'javascript:alert(1)',
            author: 'alice',
            draft: true,
            created: '2026-12-23T00:00:00Z',
          },
        ],
        more: true,
      }),
    )
    expect(screen.getAllByRole('link')).toHaveLength(1)
    expect(screen.getByRole('link', { name: '#7' })).toHaveAttribute(
      'href',
      'https://github.com/o/r/pull/7',
    )
    expect(list()).toHaveTextContent('#8')
    expect(list()).toHaveTextContent(t('jobs.prTriggers.matches.draft'))
    expect(list()).toHaveTextContent(t('jobs.prTriggers.matches.more'))
    expect(list()).toHaveTextContent(t('jobs.prTriggers.matches.note'))
    // Other conditions: what was read says nothing about them
    rerender(<PRTriggerMatches condition={{ ...CONDITION, base: 'dev' }} />)
    expect(list()).toBeNull()
  })

  it('says when none matches, and why it could not read', async () => {
    api.read.mockResolvedValue({ prs: [], more: false })
    render(<PRTriggerMatches condition={CONDITION} />)
    await act(async () => fireEvent.click(button()))
    expect(list()).toHaveTextContent(t('jobs.prTriggers.matches.none'))
    api.read.mockRejectedValue(new RequestError(429, 'ci_busy', 'x'))
    await act(async () => fireEvent.click(button()))
    expect(screen.getByRole('alert')).toHaveTextContent(t('errors.ci_busy'))
    expect(list()).toBeNull()
  })

  it('asks nothing without a base or an author, and lands nowhere once gone', async () => {
    const { rerender, unmount } = render(
      <PRTriggerMatches condition={{ ...CONDITION, base: '' }} label="See" />,
    )
    expect(screen.getByRole('button', { name: 'See' })).toBeDisabled()
    rerender(<PRTriggerMatches condition={{ ...CONDITION, logins: [] }} />)
    expect(button()).toBeDisabled()
    rerender(<PRTriggerMatches condition={CONDITION} />)
    let land: (m: unknown) => void = () => {}
    api.read.mockReturnValue(
      new Promise((r) => {
        land = r
      }),
    )
    fireEvent.click(button())
    unmount()
    await act(async () => land({ prs: [], more: false }))
    expect(list()).toBeNull()
  })
})
