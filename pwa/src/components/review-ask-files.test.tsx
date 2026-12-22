import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { OpenMachineContext } from '../contexts/open-machine-context'
import { type Ask, RequestError } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from '../utils/api-base'
import { ReviewAskFiles } from './review-ask-files'

const api = vi.hoisted(() => ({ fetchAskFile: vi.fn() }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchAskFile: (id: string, path: string) => api.fetchAskFile(id, path),
}))
const preview = vi.hoisted(() => ({
  follow: undefined as undefined | (() => void),
  notify: undefined as undefined | (() => void),
}))
vi.mock('./file-viewer', () => ({
  LazyMarkdownPreview: (p: {
    text: string
    onFollow: () => void
    notify: () => void
  }) => {
    preview.follow = p.onFollow
    preview.notify = p.notify
    return <div data-testid="markdown">{p.text}</div>
  },
}))

const review = (files?: string[]): Ask => ({
  id: 'Q1',
  state: 'open',
  kind: 'review',
  text: 'Review these files.',
  files,
  created: 'c',
  updated: 'u1',
})

const viewer = () => screen.getByTestId('review-ask-file')
const open = (name: string) =>
  fireEvent.click(screen.getByRole('button', { name }))

afterEach(() => {
  api.fetchAskFile.mockReset()
  setCurrentMachineForTest('')
})

describe('ReviewAskFiles', () => {
  it('shows nothing for a review with no files', () => {
    const { container } = render(<ReviewAskFiles ask={review()} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('renders Markdown, whose links lead nowhere, and closes on a second click', async () => {
    api.fetchAskFile.mockResolvedValue({
      kind: 'text',
      text: '# Plan',
      size: 6,
    })
    render(<ReviewAskFiles ask={review(['docs/plan.md'])} />)
    open('docs/plan.md')
    expect(viewer()).toHaveTextContent('Loading')
    expect(await screen.findByTestId('markdown')).toHaveTextContent('# Plan')
    expect(() => {
      preview.follow?.()
      preview.notify?.()
    }).not.toThrow()
    open('docs/plan.md')
    expect(screen.queryByTestId('review-ask-file')).toBeNull()
  })

  it('says a file it cannot show is not previewable', async () => {
    api.fetchAskFile.mockResolvedValue({
      kind: 'unpreviewable',
      reason: 'binary',
      size: 9,
    })
    render(<ReviewAskFiles ask={review(['a.bin'])} />)
    open('a.bin')
    expect(
      await screen.findByText('This file cannot be shown here'),
    ).toBeVisible()
  })

  it('tells a read that failed without a server code', async () => {
    api.fetchAskFile.mockRejectedValue(new Error('network'))
    render(<ReviewAskFiles ask={review(['a.txt'])} />)
    open('a.txt')
    expect(await screen.findByRole('alert')).not.toHaveTextContent('network')
  })

  it('says an image the server refused, and shows another one clean', () => {
    render(<ReviewAskFiles ask={review(['a.png', 'b.png'])} />)
    open('a.png')
    fireEvent.error(screen.getByRole('img'))
    expect(screen.getByRole('alert')).toBeVisible()
    expect(screen.queryByRole('img')).toBeNull()
    open('b.png')
    expect(screen.getByRole('img')).toHaveAttribute(
      'src',
      expect.stringContaining('/asks/Q1/files/raw?path=b.png'),
    )
    expect(screen.queryByRole('alert')).toBeNull()
    // Back to the one that failed: tried again
    open('a.png')
    expect(screen.getByRole('img')).toHaveAttribute(
      'src',
      expect.stringContaining('/asks/Q1/files/raw?path=a.png'),
    )
    // Closed and opened again after another failure: tried again too
    fireEvent.error(screen.getByRole('img'))
    open('a.png')
    open('a.png')
    expect(screen.getByRole('img')).toBeVisible()
  })

  it('tries a refused image again once the server says it changed', () => {
    const ask = review(['a.png'])
    const { rerender } = render(<ReviewAskFiles ask={ask} />)
    open('a.png')
    fireEvent.error(screen.getByRole('img'))
    expect(screen.queryByRole('img')).toBeNull()
    rerender(<ReviewAskFiles ask={ask} reload={1} />)
    expect(screen.getByRole('img')).toBeVisible()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('drops a read that ends after another file was opened', async () => {
    let first: (v: unknown) => void = () => {}
    let fail: (e: unknown) => void = () => {}
    api.fetchAskFile
      .mockReturnValueOnce(new Promise((r) => (first = r)))
      .mockReturnValueOnce(new Promise((_, e) => (fail = e)))
      .mockResolvedValueOnce({ kind: 'text', text: 'last', size: 4 })
    render(<ReviewAskFiles ask={review(['a.txt', 'b.txt', 'c.txt'])} />)
    open('a.txt')
    open('b.txt')
    open('c.txt')
    expect(await screen.findByText('last')).toBeVisible()
    await act(async () => {
      first({ kind: 'text', text: 'stale', size: 5 })
      fail(new RequestError(400, 'review_file_invalid', 'x'))
    })
    expect(viewer()).toHaveTextContent('last')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it("reads a machine's files from that machine", async () => {
    setCurrentMachineForTest('0123456789abcdef')
    api.fetchAskFile.mockResolvedValue({
      kind: 'text',
      text: 'one\u202etwo',
      size: 9,
    })
    render(<ReviewAskFiles ask={review(['a.txt', 'logo.png'])} />)
    open('a.txt')
    expect(await screen.findByText('one⟨U+202E⟩two')).toBeVisible()
    expect(api.fetchAskFile).toHaveBeenCalledWith('Q1', 'a.txt')
    open('logo.png')
    expect(screen.getByRole('img')).toHaveAttribute(
      'src',
      '/api/machines/0123456789abcdef/mux/asks/Q1/files/raw?path=logo.png',
    )
  })

  it('asks to update a machine from before reviews, and words a refusal', async () => {
    setCurrentMachineForTest('0123456789abcdef')
    api.fetchAskFile.mockRejectedValueOnce(new RequestError(404, '', 'x'))
    render(
      <OpenMachineContext
        value={{
          caps: { clientSideSelect: false, copyMode: true },
          capsLoaded: true,
          label: 'pi',
        }}
      >
        <ReviewAskFiles ask={review(['a.txt', 'b.txt'])} />
      </OpenMachineContext>,
    )
    open('a.txt')
    expect(
      await screen.findByText(
        'Termote on pi is too old for this. Update it first',
      ),
    ).toBeVisible()
    expect(screen.queryByRole('alert')).toBeNull()
    api.fetchAskFile.mockRejectedValueOnce(
      new RequestError(502, 'machine_offline', 'x'),
    )
    open('b.txt')
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This machine does not answer',
    )
  })
})
