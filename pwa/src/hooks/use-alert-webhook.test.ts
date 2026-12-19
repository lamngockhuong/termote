import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setCurrentMachineForTest } from '../utils/api-base'
import { useAlertWebhook } from './use-alert-webhook'
import type { AlertWebhookView } from './use-mux-api'

const empty: AlertWebhookView = {
  configured: false,
  events: {
    blocked: true,
    done: 'long',
    jobReview: true,
    jobCiFailed: true,
    jobMerged: true,
    jobPrReview: true,
    jobDispatchFailed: true,
    scheduleMissed: true,
  },
  link: true,
  reachableLink: false,
}

const saved: AlertWebhookView = {
  ...empty,
  configured: true,
  preset: 'slack',
  target: 'hooks.slack.com/…',
  reachableLink: true,
  lang: 'en',
}

function json(status: number, body: unknown) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

const UNKNOWN = 'The server could not finish this. Try again'

let fetchMock: ReturnType<typeof vi.fn>

beforeEach(() => {
  fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
  setCurrentMachineForTest('')
})

describe('useAlertWebhook', () => {
  it('reads this server’s destination even with a machine open', async () => {
    setCurrentMachineForTest('0123456789abcdef')
    fetchMock.mockResolvedValueOnce(json(200, saved))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.view).toEqual(saved))
    expect(fetchMock.mock.calls[0][0]).toBe('/api/mux/alerts/webhook')
  })

  it('hides when the server has none to offer', async () => {
    fetchMock.mockResolvedValueOnce(
      json(503, { code: 'alerts_unavailable', error: 'x' }),
    )
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.unavailable).toBe(true))
    expect(result.current.error).toBeNull()
  })

  it('saves, and tells a refusal in its sentence', async () => {
    fetchMock
      .mockResolvedValueOnce(json(200, empty))
      .mockResolvedValueOnce(json(400, { code: 'invalid_webhook', error: 'x' }))
      .mockResolvedValueOnce(json(200, saved))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.view).toEqual(empty))
    let ok = true
    await act(async () => {
      ok = await result.current.save({ preset: 'slack', url: 'bad' })
    })
    expect(ok).toBe(false)
    expect(result.current.error).toBe(
      'The destination is not valid for this service',
    )
    await act(async () => {
      ok = await result.current.save({ preset: 'slack', url: 'good' })
    })
    expect(ok).toBe(true)
    expect(result.current.view).toEqual(saved)
    const [path, init] = fetchMock.mock.calls[2]
    expect(path).toBe('/api/mux/alerts/webhook')
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body)).toEqual({ preset: 'slack', url: 'good' })
  })

  it('sends a test and reports its failure', async () => {
    fetchMock
      .mockResolvedValueOnce(json(200, saved))
      .mockResolvedValueOnce(json(502, { code: 'webhook_failed', error: 'x' }))
      .mockResolvedValueOnce(json(200, { ...saved, lastError: 'HTTP 404' }))
      .mockResolvedValueOnce(json(200, { ok: true }))
      .mockResolvedValueOnce(json(200, saved))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.view).toEqual(saved))
    await act(() => result.current.test())
    expect(result.current.testResult).toEqual({
      error: 'The destination did not take the test message',
    })
    expect(fetchMock.mock.calls[1][0]).toBe('/api/mux/alerts/webhook/test')
    await waitFor(() => expect(result.current.view?.lastError).toBe('HTTP 404'))
    await act(() => result.current.test())
    expect(result.current.testResult).toBe('sent')
  })

  it('removes the destination', async () => {
    fetchMock
      .mockResolvedValueOnce(json(200, saved))
      .mockResolvedValueOnce(json(200, { ok: true }))
      .mockResolvedValueOnce(json(200, empty))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.view).toEqual(saved))
    await act(async () => {
      await result.current.remove()
    })
    const del = fetchMock.mock.calls[1][1]
    expect(del.method).toBe('DELETE')
    // writeGuard refuses a write that is not JSON
    expect(del.headers['Content-Type']).toBe('application/json')
    expect(del.body).toBe('{}')
    expect(result.current.view).toEqual(empty)
  })

  it('says an unknown error when the read fails without an answer', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('offline'))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.unavailable).toBe(true))
    expect(result.current.error).toBe(UNKNOWN)
  })

  it('ignores a read that ends after unmounting', async () => {
    let fail: (e: unknown) => void = () => {}
    fetchMock.mockReturnValueOnce(
      new Promise((_, reject) => {
        fail = reject
      }),
    )
    const { result, unmount } = renderHook(() => useAlertWebhook())
    unmount()
    await act(async () => fail(new TypeError('offline')))
    expect(result.current.unavailable).toBe(false)
  })

  it('keeps the destination when removing it fails', async () => {
    fetchMock
      .mockResolvedValueOnce(json(200, saved))
      .mockRejectedValueOnce(new TypeError('offline'))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.view).toEqual(saved))
    let ok = true
    await act(async () => {
      ok = await result.current.remove()
    })
    expect(ok).toBe(false)
    expect(result.current.error).toBe(UNKNOWN)
    expect(result.current.view).toEqual(saved)
  })

  it('keeps the view when reading it after a test fails', async () => {
    fetchMock
      .mockResolvedValueOnce(json(200, saved))
      .mockResolvedValueOnce(json(200, { ok: true }))
      .mockRejectedValueOnce(new TypeError('offline'))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.view).toEqual(saved))
    await act(() => result.current.test())
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(3))
    expect(result.current.testResult).toBe('sent')
    expect(result.current.view).toEqual(saved)
  })

  it('shows it removed even when reading it again fails', async () => {
    fetchMock
      .mockResolvedValueOnce(json(200, saved))
      .mockResolvedValueOnce(json(200, { ok: true }))
      .mockRejectedValueOnce(new TypeError('offline'))
    const { result } = renderHook(() => useAlertWebhook())
    await waitFor(() => expect(result.current.view).toEqual(saved))
    let ok = false
    await act(async () => {
      ok = await result.current.remove()
    })
    expect(ok).toBe(true)
    expect(result.current.view?.configured).toBe(false)
    expect(result.current.view?.preset).toBeUndefined()
  })
})
