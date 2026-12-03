import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  BLOB_REVOKE_MS,
  downloadErrorMessage,
  downloadFile,
  isIosStandalone,
  saveMadeFile,
  startDownload,
} from './download-file'

const mockCheck = vi.fn()
const mockSave = vi.hoisted(() => vi.fn(async () => true))
vi.mock('./desktop-save', () => ({ desktopSave: mockSave }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  checkFileDownload: (...a: unknown[]) => mockCheck(...a),
}))

const err = (status: number, code = '', root?: string) =>
  new RequestError(status, code, 'x', { root })

// The links clicked: href, download name, and whether it was in the page
function watchLinks() {
  const clicks: { href: string; download: string; attached: boolean }[] = []
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    clicks.push({
      href: this.getAttribute('href') ?? '',
      download: this.download,
      attached: this.isConnected,
    })
  })
  return clicks
}

beforeEach(() => {
  mockCheck.mockReset()
  URL.createObjectURL = vi.fn(() => 'blob:x')
  URL.revokeObjectURL = vi.fn()
})
afterEach(() => {
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('downloadErrorMessage', () => {
  it.each([
    [err(403, 'sensitive'), 'a.bin may contain secrets; not downloaded'],
    [err(403, 'not_allowed'), "a.bin can't be downloaded from here"],
    [err(403, 'symlink'), 'A link on that path; not downloaded'],
    [err(400, 'not_file'), 'a.bin is not a regular file; not downloaded'],
    [
      err(413, 'too_large'),
      'a.bin is larger than 100 MiB, too large to download',
    ],
    [err(429, 'busy'), 'Too many files at once; try again'],
    [err(403, 'view_only'), 'This device is view only'],
    [err(409, 'changed'), 'a.bin changed; try again'],
    [err(404), 'a.bin is gone'],
    [err(409, '', '/new'), "The pane's directory changed"],
    [err(500), 'Could not download a.bin'],
    [new Error('offline'), 'Could not download a.bin'],
  ])('%s', (e, text) => {
    expect(downloadErrorMessage(e, 'a.bin', tFor('en'))).toBe(text)
  })
})

describe('isIosStandalone', () => {
  const iphone =
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15'
  const nav = (userAgent: string, standalone?: boolean) =>
    ({ userAgent, maxTouchPoints: 5, standalone }) as Navigator & {
      standalone?: boolean
    }
  it('is the iOS home-screen app only', () => {
    expect(isIosStandalone(nav(iphone, true))).toBe(true)
    expect(isIosStandalone(nav(iphone))).toBe(false)
    expect(isIosStandalone(nav('Mozilla/5.0 (Linux; Android 14)', true))).toBe(
      false,
    )
  })
})

describe('startDownload', () => {
  const deps = (over = {}) => ({
    iosStandalone: false,
    fetchBlob: vi.fn(async () => new Blob(['x'])),
    nav: { share: vi.fn(), canShare: vi.fn(() => true) },
    ...over,
  })

  it('clicks a link with download, then removes it', async () => {
    const clicks = watchLinks()
    const d = deps()
    await startDownload('/api/x', 'a.bin', d)
    expect(clicks).toEqual([
      { href: '/api/x', download: 'a.bin', attached: true },
    ])
    expect(document.querySelector('a')).toBeNull()
    expect(d.fetchBlob).not.toHaveBeenCalled()
  })

  it('iOS home-screen app: shares the file', async () => {
    const clicks = watchLinks()
    const d = deps({ iosStandalone: true })
    await startDownload('/api/x', 'a.bin', d)
    expect(d.fetchBlob).toHaveBeenCalledWith('/api/x')
    const file = d.nav.share.mock.calls[0][0].files[0] as File
    expect(file.name).toBe('a.bin')
    expect(clicks).toEqual([])
  })

  it('iOS: a closed sheet says nothing and starts nothing', async () => {
    const clicks = watchLinks()
    const d = deps({ iosStandalone: true })
    d.nav.share.mockRejectedValue(new DOMException('no', 'AbortError'))
    await startDownload('/api/x', 'a.bin', d)
    expect(clicks).toEqual([])
  })

  it('iOS: a blob: link when the sheet takes no file', async () => {
    vi.useFakeTimers()
    const clicks = watchLinks()
    const nav = { canShare: vi.fn(() => false), share: vi.fn() }
    await startDownload('/api/x', 'a.bin', deps({ iosStandalone: true, nav }))
    expect(nav.share).not.toHaveBeenCalled()
    expect(clicks).toEqual([
      { href: 'blob:x', download: 'a.bin', attached: true },
    ])
    expect(URL.revokeObjectURL).not.toHaveBeenCalled()
    vi.advanceTimersByTime(BLOB_REVOKE_MS)
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:x')
  })

  it('iOS: the tap ran out while reading: shares again from a new tap', async () => {
    const clicks = watchLinks()
    const share = vi
      .fn()
      .mockRejectedValueOnce(new DOMException('no', 'NotAllowedError'))
      .mockResolvedValueOnce(undefined)
    const onShareBlocked = vi.fn()
    await startDownload(
      '/api/x',
      'a.bin',
      deps({
        iosStandalone: true,
        nav: { canShare: () => true, share },
        onShareBlocked,
      }),
    )
    expect(clicks).toEqual([])
    expect(onShareBlocked).toHaveBeenCalledTimes(1)
    onShareBlocked.mock.calls[0][0]()
    expect(share).toHaveBeenCalledTimes(2)
    // A refusal from the new tap is ignored
    share.mockRejectedValueOnce(new TypeError('bad'))
    onShareBlocked.mock.calls[0][0]()
    await Promise.resolve()
    expect(share).toHaveBeenCalledTimes(3)
    expect(share.mock.calls[1][0].files[0]).toBe(
      share.mock.calls[0][0].files[0],
    )
  })

  it('iOS: another share failure is thrown', async () => {
    const share = vi.fn().mockRejectedValue(new TypeError('bad'))
    await expect(
      startDownload(
        '/api/x',
        'a.bin',
        deps({ iosStandalone: true, nav: { canShare: () => true, share } }),
      ),
    ).rejects.toThrow('bad')
  })
})

describe('downloadFile', () => {
  const file = { paneId: '%1', root: '/r', path: 'dir/a b.bin', reveal: true }

  it('checks first, then downloads the file by its base name', async () => {
    const clicks = watchLinks()
    mockCheck.mockResolvedValue({ root: '/r', path: 'dir/a b.bin', size: 1 })
    const notify = vi.fn()
    await downloadFile(file, notify, tFor('en'), undefined, {
      iosStandalone: false,
    })
    expect(mockCheck).toHaveBeenCalledWith({ paneId: '%1' }, 'dir/a b.bin', {
      root: '/r',
      reveal: true,
    })
    expect(clicks).toEqual([
      {
        href: '/api/mux/panes/%251/files/download?path=dir%2Fa+b.bin&reveal=1&root=%2Fr',
        download: 'a b.bin',
        attached: true,
      },
    ])
    expect(notify).not.toHaveBeenCalled()
  })

  it('saves under the name without unsafe characters, else download', async () => {
    const clicks = watchLinks()
    mockCheck.mockResolvedValue({ root: '/r', path: 'x', size: 1 })
    await downloadFile(
      { ...file, path: 'dir/evil\u202egpj.exe' },
      vi.fn(),
      tFor('en'),
      undefined,
      {
        iosStandalone: false,
      },
    )
    await downloadFile(
      { ...file, path: 'dir/\u200b\u0007' },
      vi.fn(),
      tFor('en'),
      undefined,
      {
        iosStandalone: false,
      },
    )
    expect(clicks.map((c) => c.download)).toEqual(['evilgpj.exe', 'download'])
    const share = vi.fn()
    await downloadFile(
      { ...file, path: 'dir/evil\u202egpj.exe' },
      vi.fn(),
      tFor('en'),
      undefined,
      {
        iosStandalone: true,
        fetchBlob: async () => new Blob(['x']),
        nav: { share, canShare: () => true },
      },
    )
    expect(share.mock.calls[0][0].files[0].name).toBe('evilgpj.exe')
  })

  it('a refusal is told and starts nothing', async () => {
    const clicks = watchLinks()
    mockCheck.mockRejectedValue(err(413, 'too_large'))
    const notify = vi.fn()
    await downloadFile(file, notify, tFor('en'), undefined, {
      iosStandalone: false,
    })
    expect(notify).toHaveBeenCalledWith(
      'a b.bin is larger than 100 MiB, too large to download',
      { variant: 'danger' },
    )
    expect(clicks).toEqual([])
  })

  it('reads the bytes through the API by default (iOS)', async () => {
    const fetchSpy = vi.fn(async (_url: string) => new Response('x'))
    vi.stubGlobal('fetch', fetchSpy)
    const share = vi.fn()
    await downloadFile(file, vi.fn(), tFor('en'), undefined, {
      iosStandalone: true,
      nav: { share, canShare: () => true },
    })
    expect(fetchSpy.mock.calls[0][0]).toBe(
      '/api/mux/panes/%251/files/download?path=dir%2Fa+b.bin&reveal=1&root=%2Fr',
    )
    expect(share).toHaveBeenCalled()
    vi.unstubAllGlobals()
  })

  it('outside the iOS app, a link (the browser tells it apart)', async () => {
    const clicks = watchLinks()
    mockCheck.mockResolvedValue({ root: '/r', path: 'dir/a b.bin', size: 1 })
    await downloadFile(file, vi.fn(), tFor('en'))
    expect(clicks).toHaveLength(1)
  })

  it('a moved root is handed on', async () => {
    mockCheck.mockRejectedValue(err(409, '', '/new'))
    const moved = vi.fn()
    await downloadFile(file, vi.fn(), tFor('en'), moved, {
      iosStandalone: false,
    })
    expect(moved).toHaveBeenCalledWith('/new')
  })

  it('iOS: no check (the read tells a refusal); says it is downloading', async () => {
    const notify = vi.fn()
    const share = vi.fn()
    await downloadFile(file, notify, tFor('en'), undefined, {
      iosStandalone: true,
      fetchBlob: async () => new Blob(['x']),
      nav: { share, canShare: () => true },
    })
    expect(mockCheck).not.toHaveBeenCalled()
    expect(notify).toHaveBeenCalledWith('Downloading a b.bin')
    expect(share).toHaveBeenCalled()
  })

  it('iOS: a refused read is told', async () => {
    const notify = vi.fn()
    await downloadFile(file, notify, tFor('en'), undefined, {
      iosStandalone: true,
      fetchBlob: async () => {
        throw err(413, 'too_large')
      },
      nav: { share: vi.fn(), canShare: () => true },
    })
    expect(notify).toHaveBeenLastCalledWith(
      'a b.bin is larger than 100 MiB, too large to download',
      { variant: 'danger' },
    )
  })

  it('iOS: the tap ran out: a toast offers Save', async () => {
    const notify = vi.fn()
    const share = vi
      .fn()
      .mockRejectedValueOnce(new DOMException('no', 'NotAllowedError'))
    await downloadFile(file, notify, tFor('en'), undefined, {
      iosStandalone: true,
      fetchBlob: async () => new Blob(['x']),
      nav: { share, canShare: () => true },
    })
    const [text, opts] = notify.mock.calls[notify.mock.calls.length - 1]
    expect(text).toBe('a b.bin is ready')
    expect(opts.action.label).toBe('Save')
    opts.action.onClick()
    expect(share).toHaveBeenCalledTimes(2)
  })
})

describe('saveMadeFile', () => {
  afterEach(() => vi.useRealTimers())

  it('saves through a blob: link, revoked later', async () => {
    vi.useFakeTimers()
    const created = vi.fn(() => 'blob:x')
    const revoked = vi.fn()
    Object.assign(URL, { createObjectURL: created, revokeObjectURL: revoked })
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(function (this: HTMLAnchorElement) {
        expect(this.download).toBe('t.json')
        expect(this.href).toBe('blob:x')
      })
    const file = new File(['{}'], 't.json')
    await saveMadeFile(file, { iosStandalone: false })
    expect(click).toHaveBeenCalled()
    expect(document.querySelector('a[download]')).toBeNull()
    vi.advanceTimersByTime(BLOB_REVOKE_MS)
    expect(revoked).toHaveBeenCalledWith('blob:x')
    click.mockRestore()
  })

  it('goes to the share sheet in the iOS home-screen app', async () => {
    const share = vi.fn(async () => {})
    const file = new File(['{}'], 't.json')
    await saveMadeFile(file, {
      iosStandalone: true,
      nav: { share, canShare: () => true },
    })
    expect(share).toHaveBeenCalledWith({ files: [file] })
  })

  it('a sheet that takes no file, or the default navigator, use a link', async () => {
    const created = vi.fn(() => 'blob:y')
    Object.assign(URL, { createObjectURL: created, revokeObjectURL: vi.fn() })
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(() => {})
    await saveMadeFile(new File(['{}'], 'a.json'), {
      iosStandalone: true,
      nav: { share: vi.fn(), canShare: () => false },
    })
    await saveMadeFile(new File(['{}'], 'b.json'))
    expect(click).toHaveBeenCalledTimes(2)
    click.mockRestore()
  })
})

describe('the desktop app', () => {
  beforeEach(() => {
    vi.stubEnv('MODE', 'desktop')
    mockSave.mockClear()
  })
  afterEach(() => {
    vi.unstubAllEnvs()
  })

  it("saves a route of the server through the app's dialog", async () => {
    const clicks = watchLinks()
    const fetchBlob = vi.fn()
    await startDownload('/api/mux/panes/1/files/download?path=a', 'a', {
      iosStandalone: true,
      fetchBlob,
      nav: navigator,
    })
    expect(mockSave).toHaveBeenCalledWith('a', {
      url: '/api/mux/panes/1/files/download?path=a',
    })
    expect(fetchBlob).not.toHaveBeenCalled()
    expect(clicks).toEqual([])
  })

  it('saves a page of its own (a blob:) as its bytes', async () => {
    const blob = new Blob(['svg'])
    await startDownload('blob:x', 'd.svg', {
      iosStandalone: false,
      fetchBlob: async () => blob,
      nav: navigator,
    })
    expect(mockSave).toHaveBeenCalledWith('d.svg', { body: blob })
  })

  it('saves a file the page made', async () => {
    const clicks = watchLinks()
    const file = new File(['{}'], 'settings.json')
    await saveMadeFile(file)
    expect(mockSave).toHaveBeenCalledWith('settings.json', { body: file })
    expect(clicks).toEqual([])
  })
})
