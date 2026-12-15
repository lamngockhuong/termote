import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RequestError } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  desktopFileManager,
  fileManagerFor,
  localOpenError,
  OPEN_FILE_PATH,
  openFileLocally,
  resetDesktopFileManagerForTest,
} from './desktop-open'

const mockSettings = vi.fn()
vi.mock('./desktop-app-settings', () => ({
  fetchDesktopAppSettings: () => mockSettings(),
}))

function stubFetch(...answers: Response[]) {
  const fetch = vi.fn(
    async (_url: string, _init?: RequestInit) => answers.shift() as Response,
  )
  vi.stubGlobal('fetch', fetch)
  return fetch
}

const refusal = (status: number, body: Record<string, string>) =>
  Response.json(body, { status })

const err = (status: number, code = '', root?: string) =>
  new RequestError(status, code, 'x', { root })

beforeEach(() => {
  mockSettings.mockReset()
  resetDesktopFileManagerForTest()
})
afterEach(() => vi.unstubAllGlobals())

describe('desktopFileManager', () => {
  it('names the file manager by the app OS', () => {
    expect(fileManagerFor('darwin')).toBe('finder')
    expect(fileManagerFor('windows')).toBe('explorer')
    expect(fileManagerFor('linux')).toBe('folder')
  })

  it("reads the app's OS once, and says folder when the app does not", async () => {
    mockSettings.mockResolvedValue({ platform: 'darwin' })
    expect(await desktopFileManager()).toBe('finder')
    expect(await desktopFileManager()).toBe('finder')
    expect(mockSettings).toHaveBeenCalledOnce()
    resetDesktopFileManagerForTest()
    mockSettings.mockResolvedValue(null)
    expect(await desktopFileManager()).toBe('folder')
  })
})

describe('localOpenError', () => {
  it.each([
    [
      err(409, 'use_windows'),
      'This server runs in WSL: use Open in Windows for its files',
    ],
    [err(501, 'unavailable'), "This app can't open files on this system"],
    [
      err(409, 'changed'),
      'a.pdf changed since it was checked; not opened. Try again',
    ],
    [err(403, 'sensitive'), 'a.pdf may contain secrets; not opened'],
    [err(403, 'not_allowed'), "a.pdf can't be opened from here"],
    [err(403, 'symlink'), 'A link on that path; not opened'],
    [
      err(400, 'windows_name'),
      "a.pdf's path has a character Windows reads differently (such as \\ or a comma); not opened",
    ],
    [
      err(403, 'folder_reaches'),
      'a.pdf, or a folder on the way to it, holds or sits beside entries (shortcuts, desktop.ini, shell folders, broken links) Windows may follow to another computer while it shows them; not opened',
    ],
    [err(429, 'busy'), 'Too many files at once; try again'],
    [err(403, 'view_only'), 'This device is view only'],
    [err(404), 'a.pdf is gone'],
    [err(409, 'x', '/new'), "The pane's directory changed"],
    [err(500, 'open_failed'), 'The system could not open a.pdf'],
    [new Error('offline'), 'The system could not open a.pdf'],
  ])('%s', (e, text) => {
    expect(localOpenError(e, 'a.pdf', tFor('en'))).toBe(text)
  })
})

describe('openFileLocally', () => {
  const file = {
    paneId: '%3',
    root: '/home/me/repo',
    path: 'docs/a.pdf',
    reveal: false,
  }

  it('asks the app to open the item, and says nothing once done', async () => {
    const fetch = stubFetch(new Response(null, { status: 204 }))
    const notify = vi.fn()
    await openFileLocally(file, notify, tFor('en'))
    const [url, init] = fetch.mock.calls[0]
    expect(url).toBe(OPEN_FILE_PATH)
    expect(init?.method).toBe('POST')
    expect(JSON.parse(init?.body as string)).toEqual({
      pane: '%3',
      root: '/home/me/repo',
      path: 'docs/a.pdf',
      reveal: false,
      run: false,
      select: false,
    })
    expect(notify).not.toHaveBeenCalled()
  })

  it('sends the Place, the root as ".", select and run', async () => {
    const fetch = stubFetch(new Response(null, { status: 204 }))
    await openFileLocally(
      {
        ...file,
        place: 'abc',
        path: '',
        reveal: true,
        select: true,
        run: true,
      },
      vi.fn(),
      tFor('en'),
    )
    expect(JSON.parse(fetch.mock.calls[0][1]?.body as string)).toEqual({
      pane: '%3',
      place: 'abc',
      root: '/home/me/repo',
      path: '.',
      reveal: true,
      run: true,
      select: true,
    })
  })

  it('asks before a file the system runs, with why', async () => {
    for (const [why, want] of [
      ['metadata', 'metadata'],
      ['downloaded', 'downloaded'],
      ['content', 'other'],
      [undefined, 'other'],
    ] as const) {
      stubFetch(refusal(403, { code: 'runs_program', ...(why ? { why } : {}) }))
      const ask = vi.fn()
      const notify = vi.fn()
      await openFileLocally(file, notify, tFor('en'), undefined, ask)
      expect(ask).toHaveBeenCalledWith(file, want)
      expect(notify).not.toHaveBeenCalled()
    }
  })

  it('never asks again once run was sent, nor without a question', async () => {
    const ask = vi.fn()
    const notify = vi.fn()
    stubFetch(refusal(403, { code: 'runs_program' }))
    await openFileLocally(
      { ...file, run: true },
      notify,
      tFor('en'),
      undefined,
      ask,
    )
    stubFetch(refusal(403, { code: 'runs_program' }))
    await openFileLocally(file, notify, tFor('en'))
    expect(ask).not.toHaveBeenCalled()
    expect(notify).toHaveBeenCalledTimes(2)
    expect(notify).toHaveBeenCalledWith('The system could not open a.pdf', {
      variant: 'danger',
    })
  })

  it('tells a refusal, and the root that moved', async () => {
    const notify = vi.fn()
    const moved = vi.fn()
    stubFetch(refusal(409, { code: 'root_changed', root: '/elsewhere' }))
    await openFileLocally(file, notify, tFor('en'), moved)
    expect(moved).toHaveBeenCalledWith('/elsewhere')
    expect(notify).toHaveBeenCalledWith("The pane's directory changed", {
      variant: 'danger',
    })
    stubFetch(new Response('not json', { status: 502 }))
    await openFileLocally(file, notify, tFor('en'), moved)
    expect(moved).toHaveBeenCalledOnce()
    expect(notify).toHaveBeenLastCalledWith('The system could not open a.pdf', {
      variant: 'danger',
    })
    stubFetch(refusal(409, { code: 'changed' }))
    await openFileLocally(file, notify, tFor('en'))
    expect(notify).toHaveBeenLastCalledWith(
      'a.pdf changed since it was checked; not opened. Try again',
      { variant: 'danger' },
    )
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('offline')
      }),
    )
    await openFileLocally({ ...file, path: '' }, notify, tFor('en'))
    expect(notify).toHaveBeenLastCalledWith(
      'The system could not open /home/me/repo',
      { variant: 'danger' },
    )
  })
})
