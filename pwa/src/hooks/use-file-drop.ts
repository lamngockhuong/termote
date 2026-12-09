import { type DragEvent, useEffect, useRef, useState } from 'react'
import { isDesktop } from '../utils/desktop'
import {
  baseName,
  draggedPaths,
  dragHasFiles,
  dragHasPaths,
  type FileDropTarget,
  onDesktopFileDrop,
} from '../utils/file-drop'

// Where dropped paths come from: the computer's file manager (the desktop
// app; a Windows path may need mapping, another machine cannot see it), or
// Termote's own Files tree (already the server's paths)
export type DropSource = 'os' | 'files'

interface FileDropHandlers {
  // Off: a drop does nothing (view-only), and the browser still never
  // opens the file in place of the app
  enabled: boolean
  // The desktop app, or the Files tree: the paths of the files dropped
  onPaths: (paths: string[], from: DropSource) => void
  // A browser: the files dropped, without their paths; the desktop app: the
  // images among them, when its page gets their content too (Windows)
  onFiles: (files: File[]) => void
}

// How long after a drop its paths may still arrive: Wails sends them
// through Go back to the page
const PATHS_AFTER_DROP_MS = 5000

const isImage = (f: File) => f.type.startsWith('image/')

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
  // The names of the images a desktop drop uploaded, whose paths are not
  // given as well when they come
  const uploaded = useRef<{ names: string[]; until: number } | null>(null)

  useEffect(
    () =>
      onDesktopFileDrop(target, (paths) => {
        depth.current = 0
        setOver(false)
        const up = uploaded.current
        uploaded.current = null
        const rest =
          up && Date.now() <= up.until
            ? paths.filter((p) => {
                const i = up.names.indexOf(baseName(p))
                if (i < 0) return true
                up.names.splice(i, 1)
                return false
              })
            : paths
        if (latest.current.enabled && rest.length)
          latest.current.onPaths(rest, 'os')
      }),
    [target],
  )

  const carries = (e: DragEvent) => dragHasFiles(e) || dragHasPaths(e)
  const props = {
    // Off: no mark, so the desktop app shows no drop highlight either
    'data-file-drop-target': h.enabled ? target : undefined,
    onDragEnter: (e: DragEvent) => {
      if (!carries(e)) return
      e.preventDefault()
      depth.current++
      if (latest.current.enabled) setOver(true)
    },
    onDragOver: (e: DragEvent) => {
      if (!carries(e)) return
      e.preventDefault()
      e.dataTransfer.dropEffect = latest.current.enabled ? 'copy' : 'none'
    },
    onDragLeave: (e: DragEvent) => {
      if (!carries(e)) return
      depth.current = Math.max(0, depth.current - 1)
      if (depth.current === 0) setOver(false)
    },
    onDrop: (e: DragEvent) => {
      if (!carries(e)) return
      // Also keeps a text field from taking the paths' text as typed
      e.preventDefault()
      depth.current = 0
      setOver(false)
      if (!latest.current.enabled) return
      const dt = e.dataTransfer
      if (!dragHasFiles(e)) {
        const paths = draggedPaths(dt)
        if (paths.length) latest.current.onPaths(paths, 'files')
        return
      }
      const files = [...e.dataTransfer.files]
      if (isDesktop()) {
        // The desktop app hands over the paths (onDesktopFileDrop). Where
        // its page gets the files too (Windows), images are uploaded like a
        // browser's, their paths left out; elsewhere they come as paths.
        const images = files.filter(isImage)
        if (images.length === 0) return
        uploaded.current = {
          names: images.map((f) => f.name),
          until: Date.now() + PATHS_AFTER_DROP_MS,
        }
        latest.current.onFiles(images)
        return
      }
      if (files.length) latest.current.onFiles(files)
    },
  }
  return { props, over }
}
