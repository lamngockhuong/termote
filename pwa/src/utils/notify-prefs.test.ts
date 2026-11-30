import { afterEach, describe, expect, it, vi } from 'vitest'
import { keepNotifyDoneForWorker, NOTIFY_DONE_URL } from './notify-prefs'

describe('keepNotifyDoneForWorker', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('keeps the mode where the worker reads it', async () => {
    const kept = new Map<string, string>()
    const open = vi.fn(async () => ({
      put: async (url: string, res: Response) => {
        kept.set(url, await res.text())
      },
    }))
    vi.stubGlobal('caches', { open })
    await keepNotifyDoneForWorker('long')
    // The worker reads /__notify-done in termote-prefs (public/notify-sw.js)
    expect(open).toHaveBeenCalledWith('termote-prefs')
    expect(NOTIFY_DONE_URL).toBe('/__notify-done')
    expect(kept.get('/__notify-done')).toBe('long')
  })

  it('does nothing without Cache Storage or when it is refused', async () => {
    vi.stubGlobal('caches', undefined)
    await expect(keepNotifyDoneForWorker('off')).resolves.toBeUndefined()
    vi.stubGlobal('caches', {
      open: vi.fn().mockRejectedValue(new Error('refused')),
    })
    await expect(keepNotifyDoneForWorker('off')).resolves.toBeUndefined()
  })
})
