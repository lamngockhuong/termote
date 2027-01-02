import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ClaudeHookState } from '../hooks/use-mux-api'

const { mockFetch, mockSet } = vi.hoisted(() => ({
  mockFetch: vi.fn(),
  mockSet: vi.fn(),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchClaudeHookState: () => mockFetch(),
  setClaudeHook: (...a: unknown[]) => mockSet(...a),
}))

import { PlanLimitsError } from '../hooks/use-mux-api'
import { loadLocale } from '../i18n/catalogs'
import { renderWithLocale } from '../i18n/test-utils'
import { ClaudeHookSection } from './claude-hook-section'

const state = (over: Partial<ClaudeHookState> = {}): ClaudeHookState => ({
  available: true,
  full: true,
  enabled: false,
  dirs: [{ key: 'c', agent: 'claude', name: '/home/u/.claude' }],
  pendingDirs: [],
  ...over,
})

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  })
})
afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const NAME = 'Answer questions in Termote'

async function flip() {
  const sw = await screen.findByRole('switch', { name: NAME })
  await act(async () => fireEvent.click(sw))
}

describe('ClaudeHookSection', () => {
  it.each([
    [
      'en',
      'On in /a/.claude, /b/.claude',
      'Claude Code questions Only a full device',
    ],
    ['zh-CN', '已在 /a/.claude、/b/.claude 中开启', '的问题。只有拥有'],
  ] as const)(
    'joins folders and sentences in %s',
    async (locale, dirs, gap) => {
      await loadLocale('zh-CN')
      mockFetch.mockResolvedValue(
        state({
          available: false,
          reason: 'native_only',
          full: false,
          enabled: true,
          dirs: [
            { key: 'a', agent: 'claude', name: '/a/.claude' },
            { key: 'b', agent: 'claude', name: '/b/.claude' },
          ],
        }),
      )
      renderWithLocale(<ClaudeHookSection />, locale)
      expect(await screen.findByText(dirs)).toBeInTheDocument()
      expect(document.body.textContent).toContain(gap)
    },
  )

  it('asks before writing settings.json, naming the file', async () => {
    mockFetch.mockResolvedValue(state())
    const on = state({ enabled: true })
    mockSet.mockResolvedValue({ results: [], state: on })
    render(<ClaudeHookSection />)
    await flip()
    const dialog = screen.getByTestId('claude-hook-consent')
    expect(dialog.textContent).toContain('/home/u/.claude')
    expect(dialog.textContent).toContain('termote uninstall')
    expect(mockSet).not.toHaveBeenCalled()
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Change settings.json' }),
      ),
    )
    expect(mockSet).toHaveBeenCalledWith(true, [])
    expect(screen.getByRole('switch', { name: NAME })).toBeChecked()
    expect(screen.getByText('On in /home/u/.claude')).not.toHaveClass('sr-only')
    // What it does stays out of sight, describing the switch
    const sw = screen.getByRole('switch', { name: NAME })
    expect(
      document.getElementById(sw.getAttribute('aria-describedby')!),
    ).toHaveClass('sr-only')
  })

  it('turns off without asking and says what was left alone', async () => {
    mockFetch.mockResolvedValue(state({ enabled: true }))
    mockSet.mockResolvedValue({
      results: [{ key: 'c', name: '/home/u/.claude', outcome: 'changed' }],
      state: state(),
    })
    render(<ClaudeHookSection />)
    await flip()
    expect(mockSet).toHaveBeenCalledWith(false, [])
    expect(screen.getByRole('status').textContent).toContain('/home/u/.claude')
  })

  it("confirms a pane's own Claude dir", async () => {
    mockFetch.mockResolvedValue(
      state({
        enabled: true,
        pendingDirs: [{ key: 'p', agent: 'claude', name: '/work/.claude' }],
      }),
    )
    mockSet.mockResolvedValue({ results: [], state: state({ enabled: true }) })
    render(<ClaudeHookSection />)
    await screen.findByText('Claude Code in a pane uses /work/.claude')
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Turn on there too' }),
      ),
    )
    expect(mockSet).toHaveBeenCalledWith(true, ['p'])
  })

  it('only turns it off from a client that is not a signed-in browser', async () => {
    mockFetch.mockResolvedValue(state({ full: false, browserOnly: true }))
    render(<ClaudeHookSection />)
    const sw = await screen.findByRole('switch', { name: NAME })
    expect(sw).toBeDisabled()
    expect(
      screen.getByText(/here it can only be turned off/).textContent,
    ).toBeTruthy()
  })

  it('says why it is unavailable and shows a refusal', async () => {
    mockFetch.mockResolvedValue(
      state({ available: false, reason: 'native_only' }),
    )
    const { unmount } = render(<ClaudeHookSection />)
    expect(
      await screen.findByText(
        'Only a native server takes Claude Code questions',
      ),
    ).not.toHaveClass('sr-only')
    expect(screen.getByRole('switch', { name: NAME })).toBeDisabled()
    unmount()

    mockFetch.mockResolvedValue(state())
    mockSet.mockRejectedValue(new PlanLimitsError('claude_hook_managed'))
    render(<ClaudeHookSection />)
    await flip()
    await act(async () =>
      fireEvent.click(
        screen.getByRole('button', { name: 'Change settings.json' }),
      ),
    )
    expect(screen.getByRole('alert').textContent).toContain(
      "administrator's policy",
    )
  })

  it('shows nothing when its state cannot be read', async () => {
    mockFetch.mockRejectedValue(new Error('down'))
    const { container } = render(<ClaudeHookSection />)
    await act(async () => {})
    expect(container).toBeEmptyDOMElement()
  })

  it('names the machine open and the default folder, and cancels', async () => {
    mockFetch.mockResolvedValue(
      state({ dirs: [{ key: 'c', agent: 'claude' }] }),
    )
    render(<ClaudeHookSection machine="pi" />)
    await flip()
    const dialog = screen.getByTestId('claude-hook-consent')
    expect(dialog.textContent).toContain('~/.claude')
    expect(dialog.textContent).toContain('These files are on pi')
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' })),
    )
    expect(screen.queryByTestId('claude-hook-consent')).toBeNull()
    expect(mockSet).not.toHaveBeenCalled()
  })

  it('a dir it may not name: in a pane, and left alone when turned off', async () => {
    mockFetch.mockResolvedValue(
      state({
        enabled: true,
        pendingDirs: [{ key: 'p', agent: 'claude' }],
      }),
    )
    mockSet.mockResolvedValue({
      results: [{ key: 'c', outcome: 'changed' }],
      state: state(),
    })
    render(<ClaudeHookSection />)
    expect(
      await screen.findByText('Claude Code in a pane uses another folder'),
    ).toBeTruthy()
    await flip()
    expect(screen.getByRole('status').textContent).toContain('Left  alone')
  })

  it('says only a full device changes it', async () => {
    mockFetch.mockResolvedValue(state({ full: false }))
    render(<ClaudeHookSection />)
    expect(
      await screen.findByText(/Only a full device changes this/),
    ).toBeTruthy()
    expect(screen.getByRole('switch', { name: NAME })).toBeDisabled()
  })
})
