import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useFileDrop } from './use-file-drop'

function Zone({
  enabled,
  onPaths = () => {},
  onFiles = () => {},
}: {
  enabled: boolean
  onPaths?: (paths: string[]) => void
  onFiles?: (files: File[]) => void
}) {
  const drop = useFileDrop('chat', { enabled, onPaths, onFiles })
  return (
    <div data-testid="zone" data-over={drop.over} {...drop.props}>
      <span data-testid="child" />
    </div>
  )
}

const files = (list: File[] = []) => ({
  dataTransfer: { types: ['Files'], files: list, dropEffect: 'move' },
})
const text = { dataTransfer: { types: ['text/plain'], files: [] } }
const zone = () => screen.getByTestId('zone')
const over = () => zone().getAttribute('data-over')

afterEach(() => {
  vi.unstubAllEnvs()
})

describe('useFileDrop', () => {
  it('highlights while files are over it, until the last child is left', () => {
    render(<Zone enabled />)
    fireEvent.dragEnter(zone(), text)
    expect(over()).toBe('false')
    fireEvent.dragEnter(zone(), files())
    fireEvent.dragEnter(screen.getByTestId('child'), files())
    expect(over()).toBe('true')
    fireEvent.dragLeave(zone(), text)
    fireEvent.dragLeave(screen.getByTestId('child'), files())
    expect(over()).toBe('true')
    fireEvent.dragLeave(zone(), files())
    expect(over()).toBe('false')
    // More leaves than enters never go below none
    fireEvent.dragLeave(zone(), files())
    fireEvent.dragEnter(zone(), files())
    expect(over()).toBe('true')
  })

  it('offers a copy when on, nothing when off', () => {
    const { rerender } = render(<Zone enabled />)
    const on = files()
    fireEvent.dragOver(zone(), on)
    expect(on.dataTransfer.dropEffect).toBe('copy')
    rerender(<Zone enabled={false} />)
    const off = files()
    fireEvent.dragOver(zone(), off)
    expect(off.dataTransfer.dropEffect).toBe('none')
    const plain = { dataTransfer: { ...text.dataTransfer, dropEffect: 'move' } }
    fireEvent.dragOver(zone(), plain)
    expect(plain.dataTransfer.dropEffect).toBe('move')
  })

  it('off: no mark, no highlight, and a drop does nothing', () => {
    const onFiles = vi.fn()
    render(<Zone enabled={false} onFiles={onFiles} />)
    expect(zone()).not.toHaveAttribute('data-file-drop-target')
    fireEvent.dragEnter(zone(), files())
    expect(over()).toBe('false')
    fireEvent.drop(zone(), files([new File(['x'], 'a.png')]))
    expect(onFiles).not.toHaveBeenCalled()
  })

  it("a browser's drop hands over its files, none for text", () => {
    const onFiles = vi.fn()
    render(<Zone enabled onFiles={onFiles} />)
    expect(zone()).toHaveAttribute('data-file-drop-target', 'chat')
    const png = new File(['x'], 'a.png', { type: 'image/png' })
    fireEvent.dragEnter(zone(), files())
    fireEvent.drop(zone(), files([png]))
    expect(over()).toBe('false')
    expect(onFiles).toHaveBeenCalledWith([png])
    fireEvent.drop(zone(), text)
    fireEvent.drop(zone(), files())
    expect(onFiles).toHaveBeenCalledTimes(1)
  })

  it('takes the paths dragged from the Files tree, in a browser too', () => {
    const onPaths = vi.fn()
    const onFiles = vi.fn()
    render(<Zone enabled onFiles={onFiles} onPaths={onPaths} />)
    const type = 'application/x-termote-paths'
    const drag = (json: string) => ({
      dataTransfer: {
        types: [type, 'text/plain'],
        files: [],
        getData: (t: string) => (t === type ? json : '/srv/a.md'),
      },
    })
    fireEvent.dragEnter(zone(), drag(''))
    expect(over()).toBe('true')
    const ev = drag(JSON.stringify(['/srv/a.md', 5]))
    expect(fireEvent.drop(zone(), ev)).toBe(false)
    expect(over()).toBe('false')
    expect(onPaths).toHaveBeenCalledWith(['/srv/a.md'], 'files')
    // Not JSON: nothing
    fireEvent.drop(zone(), drag('{'))
    expect(onPaths).toHaveBeenCalledTimes(1)
    expect(onFiles).not.toHaveBeenCalled()
  })

  describe('the desktop app', () => {
    const pathsArrive = (paths: string[]) =>
      act(() => {
        window.dispatchEvent(
          new CustomEvent('termote-file-drop', {
            detail: { paths, target: 'chat' },
          }),
        )
      })
    const png = new File(['x'], 'shot.png', { type: 'image/png' })

    afterEach(() => {
      vi.useRealTimers()
    })

    it('uploads the images its page gets, the other files as paths', () => {
      vi.stubEnv('MODE', 'desktop')
      const onFiles = vi.fn()
      const onPaths = vi.fn()
      render(<Zone enabled onFiles={onFiles} onPaths={onPaths} />)
      const pdf = new File(['x'], 'a.pdf', { type: 'application/pdf' })
      fireEvent.drop(zone(), files([png, pdf]))
      expect(onFiles).toHaveBeenCalledWith([png])
      pathsArrive(['C:\\Users\\u\\shot.png', 'C:\\Users\\u\\a.pdf'])
      expect(onPaths).toHaveBeenCalledWith(['C:\\Users\\u\\a.pdf'], 'os')
      // Only that drop's: the next one gives every path
      pathsArrive(['/home/u/shot.png'])
      expect(onPaths).toHaveBeenLastCalledWith(['/home/u/shot.png'], 'os')
    })

    it('takes only the paths when its page gets no files (macOS, Linux)', () => {
      vi.stubEnv('MODE', 'desktop')
      const onFiles = vi.fn()
      const onPaths = vi.fn()
      render(<Zone enabled onFiles={onFiles} onPaths={onPaths} />)
      fireEvent.drop(zone(), files([new File(['x'], 'a.pdf')]))
      pathsArrive(['/home/u/shot.png'])
      expect(onFiles).not.toHaveBeenCalled()
      expect(onPaths).toHaveBeenCalledWith(['/home/u/shot.png'], 'os')
    })

    it('gives every path when they come long after the drop', () => {
      vi.stubEnv('MODE', 'desktop')
      vi.useFakeTimers()
      const onPaths = vi.fn()
      render(<Zone enabled onFiles={vi.fn()} onPaths={onPaths} />)
      fireEvent.drop(zone(), files([png]))
      vi.advanceTimersByTime(6000)
      pathsArrive(['/home/u/shot.png'])
      expect(onPaths).toHaveBeenCalledWith(['/home/u/shot.png'], 'os')
    })
  })
})
