import { type DragEvent, useEffect, useRef, useState } from 'react'
import { isDesktop } from '../utils/desktop'
import {
  dragHasFiles,
  type FileDropTarget,
  onDesktopFileDrop,
} from '../utils/file-drop'

interface FileDropHandlers {
  // Off: a drop does nothing (view-only), and the browser still never
  // opens the file in place of the app
  enabled: boolean
  // The desktop app: the paths of the files dropped
  onPaths: (paths: string[]) => void
  // A browser: the files dropped, without their paths
  onFiles: (files: File[]) => void
}

// Makes an element take files dropped on it: the props to spread on it, and
// whether files are being dragged over it (for a highlight). The desktop
// app's drop arrives through Wails (the element's data-file-drop-target
// mark), a browser's through the DOM.
export function useFileDrop(target: FileDropTarget, h: FileDropHandlers) {
  const latest = useRef(h)
  latest.current = h
  const [over, setOver] = useState(false)
  // Entered children count too: the highlight goes when the last one is left
  const depth = useRef(0)

  useEffect(
    () =>
      onDesktopFileDrop(target, (paths) => {
        depth.current = 0
        setOver(false)
        if (latest.current.enabled) latest.current.onPaths(paths)
      }),
    [target],
  )

  const props = {
    // Off: no mark, so the desktop app shows no drop highlight either
    'data-file-drop-target': h.enabled ? target : undefined,
    onDragEnter: (e: DragEvent) => {
      if (!dragHasFiles(e)) return
      e.preventDefault()
      depth.current++
      if (latest.current.enabled) setOver(true)
    },
    onDragOver: (e: DragEvent) => {
      if (!dragHasFiles(e)) return
      e.preventDefault()
      if (e.dataTransfer)
        e.dataTransfer.dropEffect = latest.current.enabled ? 'copy' : 'none'
    },
    onDragLeave: (e: DragEvent) => {
      if (!dragHasFiles(e)) return
      depth.current = Math.max(0, depth.current - 1)
      if (depth.current === 0) setOver(false)
    },
    onDrop: (e: DragEvent) => {
      if (!dragHasFiles(e)) return
      e.preventDefault()
      depth.current = 0
      setOver(false)
      // The desktop app hands over the paths instead (onDesktopFileDrop)
      if (isDesktop() || !latest.current.enabled) return
      const files = [...(e.dataTransfer?.files ?? [])]
      if (files.length) latest.current.onFiles(files)
    },
  }
  return { props, over }
}
