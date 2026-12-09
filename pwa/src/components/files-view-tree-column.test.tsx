import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ViewProps } from '../app-views'
import { ThemeProvider } from '../contexts/theme-context'
import { requestFilesFocus, resetFilesStores } from '../hooks/use-files'
import type { FileEntry } from '../hooks/use-mux-api'
import { FILES_VIEWER_MIN } from '../utils/files-tree-width'
import { FilesView } from './files-view'

const mockTree = vi.fn()
const mockContent = vi.fn()
const mockSearch = vi.fn()
const mockFind = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  fetchFilesTree: (...a: unknown[]) => mockTree(...a),
  fetchFileContent: (...a: unknown[]) => mockContent(...a),
  searchFiles: (...a: unknown[]) => mockSearch(...a),
  findFiles: (...a: unknown[]) => mockFind(...a),
}))
vi.mock('../utils/highlight', async (orig) => ({
  ...(await orig<typeof import('../utils/highlight')>()),
  highlight: async () => null,
  highlightLang: async () => null,
}))

const e = (name: string, over: Partial<FileEntry> = {}): FileEntry => ({
  name,
  type: 'file',
  size: 1,
  sensitive: false,
  ...over,
})
const DIRS: Record<string, FileEntry[]> = {
  '': [e('src', { type: 'dir' }), e('b.txt'), e('c.txt')],
  src: [e('a.ts')],
}

// Every element measured is this wide (the Files area, the viewer)
let width = 1000
class FakeResizeObserver {
  constructor(private cb: ResizeObserverCallback) {}
  observe() {
    this.cb(
      [{ contentRect: { width } } as ResizeObserverEntry],
      this as unknown as ResizeObserver,
    )
  }
  disconnect() {}
}

async function show(over: Partial<ViewProps> = {}) {
  const p: ViewProps = {
    mux: {
      backend: 'tmux',
      caps: { clientSideSelect: false, copyMode: true, files: true },
    },
    session: {
      id: '1',
      name: 'Shell',
      icon: '💻',
      description: '',
      paneId: '%1',
    },
    readOnly: false,
    isMobile: false,
    notify: vi.fn(),
    showView: vi.fn(),
    ...over,
  }
  const view = render(
    <ThemeProvider>
      <FilesView {...p} />
    </ThemeProvider>,
  )
  await act(async () => {})
  return view
}

const item = (name: string, within_: HTMLElement = document.body) =>
  within(within_).getByRole('treeitem', {
    name: new RegExp(`^${name.replace('.', '\\.')}`),
  })
const list = () => screen.queryByRole('region', { name: 'Files list' })
const listButton = () => screen.getByRole('button', { name: 'Files list' })
const code = () => screen.findByTestId('code-block')
const saved = () =>
  JSON.parse(localStorage.getItem('termote-settings') ?? '{}') as Record<
    string,
    unknown
  >
const tabs = () =>
  within(screen.getByRole('tablist', { name: 'Open files' }))
    .getAllByRole('tab')
    .map((t) => t.textContent)

async function openB() {
  fireEvent.click(item('b.txt'))
  expect(await code()).toHaveTextContent('text of b.txt')
}

beforeEach(() => {
  localStorage.clear()
  Element.prototype.scrollIntoView = vi.fn()
  resetFilesStores()
  width = 1000
  mockTree.mockReset()
  mockTree.mockImplementation(async (_p: unknown, path: string) => ({
    root: '/home/kim/app',
    isRepo: false,
    path,
    entries: DIRS[path],
    truncated: false,
  }))
  mockContent.mockReset()
  mockContent.mockImplementation(async (_p: unknown, path: string) => ({
    root: '/home/kim/app',
    path,
    size: 3,
    text: `text of ${path}\nfoo`,
    hash: `h:${path}`,
    editable: true,
  }))
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the files list beside an open file', () => {
  beforeEach(() => vi.stubGlobal('ResizeObserver', FakeResizeObserver))

  it('shows the tree on the left of the file, the open file marked', async () => {
    await show()
    expect(list()).toBeNull()
    await openB()
    const column = list() as HTMLElement
    expect(column).toBeInTheDocument()
    expect(column).toHaveStyle({ width: '260px' })
    expect(item('b.txt', column)).toHaveAttribute('aria-current', 'true')
    expect(item('c.txt', column)).not.toHaveAttribute('aria-current')
    expect(Element.prototype.scrollIntoView).toHaveBeenCalledWith({
      block: 'nearest',
    })
    // The list's keys start from the open file's row
    expect(item('b.txt', column)).toHaveAttribute('tabindex', '0')
    expect(listButton()).toHaveAttribute('aria-pressed', 'true')
    expect(listButton()).toHaveAttribute('title', 'Hide the files list')
  })

  it('a file clicked in the list shows in place of the open one', async () => {
    await show()
    await openB()
    // A folder opens in the list, the file stays
    fireEvent.click(item('src'))
    await act(async () => {})
    expect(await code()).toHaveTextContent('text of b.txt')
    fireEvent.click(item('a.ts'))
    expect(await code()).toHaveTextContent('text of src/a.ts')
    // The preview tab took the new file
    expect(tabs()).toEqual(['Files', 'a.ts (preview)'])
    expect(item('a.ts')).toHaveAttribute('aria-current', 'true')
    expect(item('b.txt')).not.toHaveAttribute('aria-current')
  })

  it('a double click on a row of the list keeps the file open', async () => {
    const now = vi.spyOn(Date, 'now').mockReturnValue(1000)
    try {
      await show()
      await openB()
      fireEvent.click(item('c.txt'))
      fireEvent.click(item('c.txt'))
      fireEvent.doubleClick(item('c.txt'))
      expect(await code()).toHaveTextContent('text of c.txt')
      expect(tabs()).toEqual(['Files', 'c.txt'])
    } finally {
      now.mockRestore()
    }
  })

  it('the header button hides it, kept on the device', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    expect(list()).toBeNull()
    expect(listButton()).toHaveAttribute('aria-pressed', 'false')
    expect(listButton()).toHaveAttribute('title', 'Show the files list')
    expect(saved().filesTree).toBe(false)
    // A new page keeps it hidden
    cleanup()
    resetFilesStores()
    await show()
    await openB()
    expect(list()).toBeNull()
    fireEvent.click(listButton())
    expect(list()).toBeInTheDocument()
    expect(saved().filesTree).toBe(true)
  })

  it('is resized from its right edge, saved on the device', async () => {
    await show()
    await openB()
    const handle = screen.getByRole('separator', { name: 'Resize Files list' })
    expect(handle).toHaveAttribute('aria-valuenow', '260')
    expect(handle).toHaveAttribute('aria-valuemin', '200')
    expect(handle).toHaveAttribute(
      'aria-valuemax',
      String(1000 - FILES_VIEWER_MIN),
    )
    fireEvent.keyDown(handle, { key: 'ArrowRight' })
    expect(saved().filesTreeWidth).toBe(276)
    expect(list()).toHaveStyle({ width: '276px' })
    fireEvent.pointerDown(handle, { button: 0, clientX: 300 })
    fireEvent.pointerMove(handle, { clientX: 340 })
    expect(list()).toHaveStyle({ width: '316px' })
    fireEvent.pointerUp(handle)
    expect(saved().filesTreeWidth).toBe(316)
    fireEvent.doubleClick(handle)
    expect(saved().filesTreeWidth).toBe(260)
    fireEvent.keyDown(handle, { key: 'End' })
    expect(saved().filesTreeWidth).toBe(1000 - FILES_VIEWER_MIN)
  })

  it('files dragged over the list go in the folder under the pointer', async () => {
    await show()
    await openB()
    fireEvent.dragOver(item('src'), { dataTransfer: { types: ['Files'] } })
    expect(item('src')).toHaveClass('ring-accent')
    // Over the file: its folder, nothing marked in the list
    fireEvent.dragOver(await code(), { dataTransfer: { types: ['Files'] } })
    expect(item('src')).not.toHaveClass('ring-accent')
  })

  it('the tab of the Files list shows the tree alone, as before', async () => {
    await show()
    await openB()
    fireEvent.click(screen.getByRole('tab', { name: 'Files' }))
    expect(list()).toBeNull()
    expect(screen.getAllByRole('tree')).toHaveLength(1)
  })
})

describe('the files list over a narrow file', () => {
  it('opens over the file from the header, with the focus on the open file', async () => {
    width = 600
    vi.stubGlobal('ResizeObserver', FakeResizeObserver)
    await show()
    await openB()
    expect(list()).toBeNull()
    expect(listButton()).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(listButton())
    const overlay = list() as HTMLElement
    expect(overlay).toBeInTheDocument()
    expect(listButton()).toHaveAttribute('aria-pressed', 'true')
    expect(item('b.txt', overlay)).toHaveFocus()
    // The setting of the column is left as it was
    expect(saved().filesTree).toBeUndefined()
  })

  it('a file picked closes it, the focus back on the file', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    fireEvent.click(item('c.txt', list() as HTMLElement))
    expect(list()).toBeNull()
    expect(await code()).toHaveTextContent('text of c.txt')
    expect(screen.getByRole('tabpanel')).toHaveFocus()
  })

  it('a folder opens in it without closing it', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    fireEvent.click(item('src'))
    await act(async () => {})
    expect(list()).toBeInTheDocument()
    expect(item('a.ts')).toBeInTheDocument()
  })

  it('Escape closes it, unless something in it used the key', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    const box = within(list() as HTMLElement).getByRole('searchbox')
    fireEvent.change(box, { target: { value: 'zzz' } })
    // The name box clears itself first
    fireEvent.keyDown(box, { key: 'Escape' })
    expect(list()).toBeInTheDocument()
    expect(box).toHaveValue('')
    fireEvent.keyDown(item('b.txt'), { key: 'Escape' })
    expect(list()).toBeNull()
    expect(screen.getByRole('tabpanel')).toHaveFocus()
  })

  it('the header button closes it again, its press landing on the file', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    expect(list()).toBeInTheDocument()
    fireEvent.pointerDown(listButton())
    fireEvent.click(listButton())
    expect(list()).toBeNull()
    expect(listButton()).toHaveAttribute('aria-pressed', 'false')
    // And opens it once more
    fireEvent.pointerDown(listButton())
    fireEvent.click(listButton())
    expect(list()).toBeInTheDocument()
  })

  it('its Close button closes it, the focus back on the file', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    fireEvent.click(
      within(list() as HTMLElement).getByRole('button', { name: 'Close' }),
    )
    expect(list()).toBeNull()
    expect(screen.getByRole('tabpanel')).toHaveFocus()
  })

  it('a tap on the file closes it', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    fireEvent.pointerDown(await code())
    expect(list()).toBeNull()
  })

  it('closes with the file', async () => {
    await show()
    await openB()
    fireEvent.click(listButton())
    fireEvent.click(screen.getByRole('tab', { name: 'Files' }))
    fireEvent.click(item('c.txt'))
    expect(await code()).toHaveTextContent('text of c.txt')
    expect(list()).toBeNull()
  })

  it('on a phone, from the header menu, over the file however wide', async () => {
    vi.stubGlobal('ResizeObserver', FakeResizeObserver)
    await show({ isMobile: true })
    await openB()
    expect(list()).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
    fireEvent.click(
      await screen.findByRole('menuitemcheckbox', { name: 'Files list' }),
    )
    await waitFor(() => expect(list()).toBeInTheDocument())
  })
})

// Reports a width only when told: the Files area not measured yet
let report: ((w: number) => void)[] = []
class LateResizeObserver {
  constructor(private cb: ResizeObserverCallback) {}
  observe() {
    report.push((w) =>
      this.cb(
        [{ contentRect: { width: w } } as ResizeObserverEntry],
        this as unknown as ResizeObserver,
      ),
    )
  }
  disconnect() {}
}

describe('the content search beside an open file', () => {
  const answer = {
    root: '/home/kim/app',
    isRepo: false,
    files: [
      {
        path: 'src/a.ts',
        matches: [{ line: 2, text: 'foo', col: 0, ranges: [[0, 3]] }],
        more: 0,
      },
    ],
    truncated: false,
    incomplete: false,
    skipped: { sensitive: 0, hidden: 0, binary: 0, tooLarge: 0 },
  }
  const searchKey = { key: 'F', code: 'KeyF', ctrlKey: true, shiftKey: true }
  const searchBox = () =>
    screen.getByRole('searchbox', { name: 'Search file contents' })
  const hit = () => screen.findByRole('button', { name: /^2foo/ })

  beforeEach(() => {
    mockSearch.mockReset()
    mockSearch.mockResolvedValue(answer)
  })

  it('Ctrl+Shift+F shows it in the column and focuses it, the file stays', async () => {
    vi.stubGlobal('ResizeObserver', FakeResizeObserver)
    await show()
    await openB()
    fireEvent.keyDown(await code(), searchKey)
    expect(within(list() as HTMLElement).getByRole('searchbox')).toBe(
      searchBox(),
    )
    expect(searchBox()).toHaveFocus()
    expect(await code()).toHaveTextContent('text of b.txt')
    expect(screen.getByRole('tab', { selected: true })).toHaveTextContent(
      'b.txt',
    )
    // Its buttons go under the box rather than squeeze it
    expect(screen.getByTestId('content-search-bar')).toHaveClass('flex-wrap')
  })

  it('shows a hidden column again', async () => {
    vi.stubGlobal('ResizeObserver', FakeResizeObserver)
    await show()
    await openB()
    fireEvent.click(listButton())
    expect(list()).toBeNull()
    act(() => requestFilesFocus('%1', 'search'))
    expect(list()).toBeInTheDocument()
    expect(searchBox()).toHaveFocus()
    expect(saved().filesTree).toBe(true)
  })

  it('a result opens its file at the line, the results still listed', async () => {
    vi.stubGlobal('ResizeObserver', FakeResizeObserver)
    await show()
    await openB()
    fireEvent.keyDown(await code(), searchKey)
    fireEvent.change(searchBox(), { target: { value: 'foo' } })
    fireEvent.click(await hit())
    await waitFor(async () =>
      expect(await code()).toHaveTextContent('text of src/a.ts'),
    )
    await waitFor(async () =>
      expect((await code()).querySelector('[data-line="2"]')).toHaveClass(
        'bg-accent/15',
      ),
    )
    expect(searchBox()).toHaveValue('foo')
    expect(await hit()).toBeInTheDocument()
  })

  it('over a narrow file: opened on the search, a result closes it, kept for the next time', async () => {
    await show()
    await openB()
    fireEvent.keyDown(await code(), searchKey)
    expect(list()).toBeInTheDocument()
    expect(searchBox()).toHaveFocus()
    expect(await code()).toHaveTextContent('text of b.txt')
    fireEvent.change(searchBox(), { target: { value: 'foo' } })
    fireEvent.click(await hit())
    expect(list()).toBeNull()
    await waitFor(async () =>
      expect(await code()).toHaveTextContent('text of src/a.ts'),
    )
    fireEvent.click(listButton())
    expect(searchBox()).toHaveValue('foo')
    expect(searchBox()).toHaveFocus()
    expect(await hit()).toBeInTheDocument()
  })

  it('asked for before the area is measured, it ends in the column, shown again', async () => {
    report = []
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ filesTree: false }),
    )
    vi.stubGlobal('ResizeObserver', LateResizeObserver)
    await show()
    await openB()
    act(() => requestFilesFocus('%1', 'search'))
    // Over the file meanwhile
    expect(list()).toBeInTheDocument()
    expect(searchBox()).toHaveFocus()
    act(() => {
      for (const r of report) r(1000)
    })
    const column = list() as HTMLElement
    expect(column).toBeInTheDocument()
    expect(column).toHaveStyle({ width: '260px' })
    expect(within(column).getByRole('searchbox')).toHaveFocus()
    expect(saved().filesTree).toBe(true)
    expect(await code()).toHaveTextContent('text of b.txt')
  })

  it('asked for before the area is measured, with the column on, it ends there', async () => {
    report = []
    vi.stubGlobal('ResizeObserver', LateResizeObserver)
    await show()
    await openB()
    act(() => requestFilesFocus('%1', 'search'))
    act(() => {
      for (const r of report) r(1000)
    })
    expect(within(list() as HTMLElement).getByRole('searchbox')).toHaveFocus()
    // Already on: left as it was
    expect(saved().filesTree).toBeUndefined()
  })

  it('on a narrow area already measured, it opens over the file', async () => {
    width = 600
    vi.stubGlobal('ResizeObserver', FakeResizeObserver)
    await show()
    await openB()
    act(() => requestFilesFocus('%1', 'search'))
    expect(list()).toBeInTheDocument()
    expect(searchBox()).toHaveFocus()
    // Nothing waits to move it into a column
    expect(saved().filesTree).toBeUndefined()
  })

  it('asked for before a narrow area is measured, it stays over the file', async () => {
    report = []
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ filesTree: false }),
    )
    vi.stubGlobal('ResizeObserver', LateResizeObserver)
    await show()
    await openB()
    act(() => requestFilesFocus('%1', 'search'))
    act(() => {
      for (const r of report) r(500)
    })
    expect(list()).toBeInTheDocument()
    expect(searchBox()).toHaveFocus()
    expect(saved().filesTree).toBe(false)
  })

  it('a name found in the list over the file opens it and closes the list', async () => {
    mockFind.mockResolvedValue({
      root: '/home/kim/app',
      isRepo: false,
      results: [{ path: 'src/a.ts', ignored: false, sensitive: false }],
      truncated: false,
      incomplete: false,
    })
    await show()
    await openB()
    fireEvent.click(listButton())
    fireEvent.change(within(list() as HTMLElement).getByRole('searchbox'), {
      target: { value: 'a.ts' },
    })
    fireEvent.click(await screen.findByRole('button', { name: /a\.ts/ }))
    await waitFor(() => expect(list()).toBeNull())
    expect(await code()).toHaveTextContent('text of src/a.ts')
  })
})
