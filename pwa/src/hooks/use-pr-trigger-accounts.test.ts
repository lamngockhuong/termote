import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ read: vi.fn() }))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  fetchPRTriggerAccounts: (l: unknown) => api.read(l),
}))

import { usePRTriggerAccounts } from './use-pr-trigger-accounts'

const look = (...logins: string[]) => ({
  workspace: 'w1',
  logins,
  reviewers: [] as string[],
})
const read = (...authors: object[]) => ({ authors, reviewers: [] as never[] })
const ALICE = { id: 101, login: 'alice' }
const BOB = { id: 102, login: 'bob' }

beforeEach(() => {
  api.read.mockReset()
})

describe('usePRTriggerAccounts', () => {
  it('reads only when asked, and keeps what was read to its own logins', async () => {
    api.read.mockResolvedValue(read(ALICE))
    const { result, rerender } = renderHook((l) => usePRTriggerAccounts(l), {
      initialProps: look('alice'),
    })
    expect(result.current).toMatchObject({
      accounts: undefined,
      reading: false,
    })
    expect(api.read).not.toHaveBeenCalled()
    act(() => result.current.check())
    expect(result.current.reading).toBe(true)
    await act(async () => {})
    expect(result.current).toMatchObject({
      accounts: read(ALICE),
      reading: false,
    })
    // The same login in another case is the same account
    rerender(look('Alice'))
    expect(result.current.accounts).toEqual(read(ALICE))
    rerender({ ...look('alice'), reviewers: ['bob'] })
    expect(result.current.accounts).toBeUndefined()
    rerender(look('bob'))
    expect(result.current.accounts).toBeUndefined()
  })

  it('lets only the latest read land, and none once unmounted', async () => {
    const land: ((v: unknown) => void)[] = []
    api.read.mockImplementation(() => new Promise((r) => land.push(r)))
    const { result, rerender, unmount } = renderHook(
      (l) => usePRTriggerAccounts(l),
      { initialProps: look('alice') },
    )
    act(() => result.current.check())
    rerender(look('bob'))
    act(() => result.current.check())
    await act(async () => land[1](read(BOB)))
    await act(async () => land[0](read(ALICE)))
    expect(result.current.accounts).toEqual(read(BOB))
    act(() => result.current.check())
    unmount()
    await act(async () => land[2](read(ALICE)))
    expect(result.current.accounts).toBeUndefined()
  })

  it('starts with the accounts known, and tells a failure', async () => {
    api.read.mockRejectedValue(new Error('x'))
    const { result } = renderHook(() =>
      usePRTriggerAccounts(look('alice'), {
        authors: [ALICE],
        reviewers: [],
      }),
    )
    expect(result.current.accounts).toEqual(read(ALICE))
    act(() => result.current.check())
    await act(async () => {})
    expect(result.current).toMatchObject({
      accounts: undefined,
      reading: false,
      error: new Error('x'),
    })
  })
})
