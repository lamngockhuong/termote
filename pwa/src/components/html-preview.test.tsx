import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  htmlFrameSrc,
  htmlPreviewState,
  htmlPreviewUrl,
  isHtmlPath,
  keepHtmlPreviews,
  resetHtmlPreviewsForTest,
  setHtmlPreviewState,
} from '../utils/html-preview'
import { HtmlPreview, htmlSandbox } from './html-preview'

const FORBIDDEN = [
  'allow-same-origin',
  'allow-top-navigation',
  'allow-popups',
  'allow-forms',
  'allow-modals',
]

// files/html?check=1 answers ok, or with the refusal given
function stubCheck(refusal?: { status: number; code: string; size?: number }) {
  const fetch = vi.fn(async (url: string) =>
    refusal
      ? new Response(
          JSON.stringify({
            error: 'x',
            code: refusal.code,
            size: refusal.size,
          }),
          {
            status: refusal.status,
            headers: { 'Content-Type': 'application/json' },
          },
        )
      : new Response(JSON.stringify({ root: '/r', path: url, size: 10 }), {
          headers: { 'Content-Type': 'application/json' },
        }),
  )
  vi.stubGlobal('fetch', fetch)
  return fetch
}

function preview(tab = '%1\u0000t1', path = 'site/index.html') {
  return render(
    <HtmlPreview
      target={{ paneId: '%1' }}
      root="/r"
      path={path}
      reveal={false}
      tab={tab}
      version="h1"
    />,
  )
}

const frame = () => document.querySelector('iframe') as HTMLIFrameElement | null

beforeEach(() => {
  resetHtmlPreviewsForTest()
  localStorage.clear()
  sessionStorage.clear()
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
})

describe('html preview utils', () => {
  it('knows an HTML file by its name', () => {
    expect(isHtmlPath('a/index.html')).toBe(true)
    expect(isHtmlPath('OLD.HTM')).toBe(true)
    expect(isHtmlPath('a.xhtml')).toBe(false)
    expect(isHtmlPath('a.html.txt')).toBe(false)
  })

  it('builds the route of this server or a machine, scripts=1 only when asked', () => {
    expect(
      htmlPreviewUrl({ paneId: '%1' }, 'a b.html', {
        root: '/r',
        v: 'h',
      }),
    ).toBe('/api/mux/panes/%251/files/html?path=a+b.html&root=%2Fr&v=h')
    expect(
      htmlPreviewUrl({ paneId: '%1', place: 'p1' }, 'a.html', {
        reveal: true,
        scripts: true,
      }),
    ).toBe(
      '/api/mux/panes/%251/files/html?path=a.html&reveal=1&scripts=1&place=p1',
    )
  })

  it('keeps a choice per tab and file, in memory only', () => {
    setHtmlPreviewState('%1\u0000t1', '/r\u0000a.html', {
      preview: true,
      scripts: true,
    })
    expect(htmlPreviewState('%1\u0000t1', '/r\u0000a.html')).toEqual({
      preview: true,
      scripts: true,
    })
    // Another tab of the same file starts without either
    expect(htmlPreviewState('%1\u0000t2', '/r\u0000a.html')).toEqual({
      preview: false,
      scripts: false,
    })
    // The tab showing another file forgets it
    expect(htmlPreviewState('%1\u0000t1', '/r\u0000b.html').scripts).toBe(false)
    expect(htmlPreviewState('%1\u0000t1', '/r\u0000a.html').scripts).toBe(false)
    // Back to the source: the tab forgets its preview
    setHtmlPreviewState('%1\u0000t3', 'f', { preview: true, scripts: true })
    setHtmlPreviewState('%1\u0000t3', 'f', { preview: false, scripts: true })
    expect(htmlPreviewState('%1\u0000t3', 'f')).toEqual({
      preview: false,
      scripts: false,
    })
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })

  it('forgets the tabs that closed, of that pane only', () => {
    const on = { preview: true, scripts: true }
    setHtmlPreviewState('%1\u0000t1', 'f', on)
    setHtmlPreviewState('%1\u0000t2', 'f', on)
    setHtmlPreviewState('%2\u0000t1', 'f', on)
    keepHtmlPreviews('%1', ['t2'])
    expect(htmlPreviewState('%1\u0000t1', 'f').scripts).toBe(false)
    expect(htmlPreviewState('%1\u0000t2', 'f').scripts).toBe(true)
    expect(htmlPreviewState('%2\u0000t1', 'f').scripts).toBe(true)
  })
})

describe('htmlFrameSrc', () => {
  const url = '/api/mux/panes/%251/files/html?path=a.html&scripts=1'

  it('frames the route itself on the web', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    expect(await htmlFrameSrc(url)).toBe(url)
    expect(fetch).not.toHaveBeenCalled()
  })

  it("frames the desktop app's route with a one-time key, never the token", async () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn(
      async () =>
        new Response(JSON.stringify({ key: 'k-1_' }), {
          headers: { 'Content-Type': 'application/json' },
        }),
    )
    vi.stubGlobal('fetch', fetch)
    expect(await htmlFrameSrc(url)).toBe('/desktop/html-frame?key=k-1_')
    expect(fetch).toHaveBeenCalledWith(
      '/desktop/html-frame',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ url }),
      }),
    )
  })

  it('fails when the app gives no key', async () => {
    vi.stubEnv('MODE', 'desktop')
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('{}')),
    )
    await expect(htmlFrameSrc(url)).rejects.toMatchObject({ code: 'failed' })
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(JSON.stringify({ error: 'x', code: 'bad_request' }), {
            status: 400,
          }),
      ),
    )
    await expect(htmlFrameSrc(url)).rejects.toMatchObject({
      code: 'bad_request',
    })
  })
})

describe('HtmlPreview', () => {
  it('never gives the frame more than scripts', () => {
    for (const on of [false, true]) {
      const sandbox = htmlSandbox(on)
      for (const flag of FORBIDDEN) expect(sandbox).not.toContain(flag)
    }
    expect(htmlSandbox(false)).toBe('')
    expect(htmlSandbox(true)).toBe('allow-scripts')
  })

  it('checks first, then frames the page without scripts', async () => {
    const fetch = stubCheck()
    preview()
    await waitFor(() => expect(frame()).not.toBeNull())
    const f = frame() as HTMLIFrameElement
    expect(fetch).toHaveBeenCalledWith(
      '/api/mux/panes/%251/files/html?path=site%2Findex.html&root=%2Fr&check=1',
      expect.objectContaining({ cache: 'no-store' }),
    )
    expect(f.getAttribute('src')).toBe(
      '/api/mux/panes/%251/files/html?path=site%2Findex.html&root=%2Fr&v=h1',
    )
    expect(f.getAttribute('sandbox')).toBe('')
    expect(f.getAttribute('referrerpolicy')).toBe('no-referrer')
    expect(f.getAttribute('allow')).toBe('')
    expect(f.title).toBe('Preview of index.html')
    // The label is Termote's, outside the frame
    expect(
      screen.getByText("HTML preview: the file's content, not Termote"),
    ).toBeInTheDocument()
    expect(screen.getByText('Scripts: off')).toBeInTheDocument()
    expect(
      screen.getByText(/they can send this file's content elsewhere/),
    ).toBeInTheDocument()
  })

  it('runs scripts in this tab only, in a new frame', async () => {
    stubCheck()
    preview()
    await waitFor(() => expect(frame()).not.toBeNull())
    const before = frame()
    fireEvent.click(screen.getByRole('button', { name: 'Run scripts' }))
    await waitFor(() =>
      expect(frame()?.getAttribute('sandbox')).toBe('allow-scripts'),
    )
    expect(frame()).not.toBe(before)
    expect(frame()?.getAttribute('src')).toContain('&scripts=1')
    expect(screen.getByText('Scripts: running (isolated)')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Stop scripts' }),
    ).toHaveAttribute('aria-pressed', 'true')
    cleanup()
    // Another tab of the same file: no scripts
    preview('%1\u0000t2')
    await waitFor(() => expect(frame()).not.toBeNull())
    expect(frame()?.getAttribute('sandbox')).toBe('')
    cleanup()
    // The same tab shown again keeps them, until it closes
    preview()
    await waitFor(() =>
      expect(frame()?.getAttribute('sandbox')).toBe('allow-scripts'),
    )
    cleanup()
    keepHtmlPreviews('%1', [])
    preview()
    await waitFor(() => expect(frame()).not.toBeNull())
    expect(frame()?.getAttribute('sandbox')).toBe('')
    expect(localStorage.length).toBe(0)
  })

  it('says why the server refused, and frames nothing', async () => {
    stubCheck({ status: 403, code: 'sensitive' })
    preview()
    expect(
      await screen.findByText('This file may contain secrets'),
    ).toBeInTheDocument()
    expect(frame()).toBeNull()
    cleanup()
    stubCheck({ status: 413, code: 'too_large', size: 5 << 20 })
    preview()
    expect(
      await screen.findByText('Larger than 4 MiB (5.0 MiB)'),
    ).toBeInTheDocument()
    expect(frame()).toBeNull()
  })

  it('says too large without a size, and why for any other failure', async () => {
    stubCheck({ status: 413, code: 'too_large' })
    preview()
    expect(await screen.findByText('Larger than 4 MiB')).toBeInTheDocument()
    cleanup()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('offline')
      }),
    )
    render(
      <HtmlPreview
        target={{ paneId: '%1' }}
        path="a.html"
        reveal={false}
        tab="%1\u0000t1"
      />,
    )
    expect(
      await screen.findByText('Could not load the file'),
    ).toBeInTheDocument()
    expect(frame()).toBeNull()
  })

  it('hands a moved root to the viewer, or says why without one', async () => {
    const moved = () =>
      vi.stubGlobal(
        'fetch',
        vi.fn(
          async () =>
            new Response(
              JSON.stringify({
                error: 'x',
                code: 'root_changed',
                root: '/new',
              }),
              {
                status: 409,
                headers: { 'Content-Type': 'application/json' },
              },
            ),
        ),
      )
    moved()
    const onRootChanged = vi.fn()
    render(
      <HtmlPreview
        target={{ paneId: '%1' }}
        root="/r"
        path="a.html"
        reveal={false}
        tab="%1\u0000t1"
        onRootChanged={onRootChanged}
      />,
    )
    await waitFor(() => expect(onRootChanged).toHaveBeenCalledWith('/new'))
    expect(frame()).toBeNull()
    cleanup()
    // Nobody to hand it to: a refusal like any other
    moved()
    preview()
    expect(
      await screen.findByText('Could not load the file'),
    ).toBeInTheDocument()
    expect(frame()).toBeNull()
  })

  it('drops a check that ends after it was closed', async () => {
    const pending: ((r: Response) => void)[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>((done) => pending.push(done))),
    )
    preview()
    await waitFor(() => expect(pending).toHaveLength(1))
    cleanup()
    // Answered after the close: framed by nobody, refused to nobody
    pending[0](
      new Response(JSON.stringify({ root: '/r', path: 'a', size: 1 }), {
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    preview()
    await waitFor(() => expect(pending).toHaveLength(2))
    cleanup()
    pending[1](
      new Response(JSON.stringify({ error: 'x', code: 'busy' }), {
        status: 429,
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    await act(async () => {})
    expect(frame()).toBeNull()
  })

  it('retries a busy server', async () => {
    const fetch = stubCheck({ status: 429, code: 'busy' })
    preview()
    fireEvent.click(await screen.findByRole('button', { name: 'Retry' }))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
  })

  it('replaces a frame that went elsewhere with Reload', async () => {
    stubCheck()
    preview()
    await waitFor(() => expect(frame()).not.toBeNull())
    act(() => {
      frame()?.dispatchEvent(new Event('load'))
    })
    expect(frame()).not.toBeNull()
    act(() => {
      frame()?.dispatchEvent(new Event('load'))
    })
    expect(frame()).toBeNull()
    expect(
      screen.getByText(
        'The page went to another address. Only the file itself is shown here.',
      ),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Reload' }))
    await waitFor(() => expect(frame()).not.toBeNull())
  })
})
