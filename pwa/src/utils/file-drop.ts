// Files dropped on the terminal or the Chat composer. A browser never learns
// a dropped file's path, so only an image goes up (as a paste would); the
// desktop app gets the paths themselves (Wails' file drop, handed to the
// page as FILE_DROP_EVENT) and the agent reads each file where it is. No
// React: plain functions.

import { isDesktop } from './desktop'

// What the desktop app dispatches (desktop/windows.go, fileDropScript)
export const FILE_DROP_EVENT = 'termote-file-drop'

// The data-file-drop-target mark of each element that takes a drop
export type FileDropTarget = 'terminal' | 'chat'

interface FileDropDetail {
  paths?: unknown
  target?: unknown
}

// Runs handler with the paths of the files the desktop app saw dropped on
// target; nothing in a browser. Returns the unsubscribe.
export function onDesktopFileDrop(
  target: FileDropTarget,
  handler: (paths: string[]) => void,
): () => void {
  if (!isDesktop()) return () => {}
  const listener = (e: Event) => {
    const d = (e as CustomEvent<FileDropDetail>).detail
    if (d?.target !== target || !Array.isArray(d.paths)) return
    const paths = d.paths.filter(
      (p): p is string => typeof p === 'string' && p !== '',
    )
    if (paths.length) handler(paths)
  }
  window.addEventListener(FILE_DROP_EVENT, listener)
  return () => window.removeEventListener(FILE_DROP_EVENT, listener)
}

// How a Windows path reaches a server under WSL (the snapshot's caps)
export interface WSLPaths {
  wslMounts?: string
  wslShare?: string
}

const DRIVE = /^([A-Za-z]):(?:[\\/](.*))?$/
const UNC = /^[\\/]{2}([^\\/]+)[\\/]([^\\/]+)(?:[\\/](.*))?$/

// The path the server's panes see for path, a path of the computer the
// desktop app runs on: itself, except under WSL, where a drive path is
// under the drives' mount (C:\x → /mnt/c/x) and one of the distribution's
// own share loses its share (\\wsl.localhost\Ubuntu\home → /home). null for
// a path the server cannot reach (another computer's share, another
// distribution's).
export function serverPath(path: string, wsl: WSLPaths): string | null {
  if (!wsl.wslMounts) return path
  const drive = path.match(DRIVE)
  if (drive) {
    const rest = (drive[2] ?? '').replace(/\\/g, '/').replace(/\/+$/, '')
    const dir = `${wsl.wslMounts}${drive[1].toLowerCase()}`
    return rest ? `${dir}/${rest}` : dir
  }
  const unc = path.match(UNC)
  const share = wsl.wslShare?.match(UNC)
  if (unc && share) {
    const host = unc[1].toLowerCase()
    const same =
      (host === 'wsl.localhost' || host === 'wsl$') &&
      unc[2].toLowerCase() === share[2].toLowerCase()
    if (!same) return null
    return `/${(unc[3] ?? '').replace(/\\/g, '/')}`
  }
  // Already the server's (a path of this Linux)
  return path.startsWith('/') ? path : null
}

// path as typed into an agent's input: double-quoted when it holds
// whitespace, as the server quotes an upload's (pasteablePath)
export function pasteablePath(path: string): string {
  return /[ \t]/.test(path) ? `"${path}"` : path
}

// A path that holds a control character (a newline in a Linux name) is
// never typed into a pane: pasted, it could end the line.
export function hasControlChar(path: string): boolean {
  // biome-ignore lint/suspicious/noControlCharactersInRegex: what it finds
  return /[\0-\x1f\x7f]/.test(path)
}

// path as typed into a terminal, where a shell may read it: as it is when
// it holds only characters no shell treats specially, else single-quoted
// (POSIX: ' as '\''), as a terminal quotes a dropped file. Inside double
// quotes a shell would still expand $(...), backticks or $var. A drive or
// share path is for a Windows server's shell, PowerShell, which also reads
// the curly quotes ‘ ’ ‚ ‛ as single quotes: each of the five is doubled,
// so no name can end the string. cmd.exe gives single quotes no meaning,
// and the quoting does not target it.
export function shellQuotedPath(path: string): string {
  if (/^[\w./:@%+,=-]+$/.test(path)) return path
  if (/^(?:[A-Za-z]:|[\\/]{2})/.test(path) && path.includes('\\'))
    return `'${path.replace(/['\u2018\u2019\u201a\u201b]/g, '$&$&')}'`
  return `'${path.replace(/'/g, "'\\''")}'`
}

// The last part of a path, either separator
export function baseName(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean)
  return parts[parts.length - 1] ?? path
}

// The folder a path is in, as written
export function dirName(path: string): string {
  const i = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'))
  return i > 0 ? path.slice(0, i) : path.slice(0, i + 1)
}

// A file's type as a short label: its extension, upper case ("PDF"), or
// '' without one
export function fileTypeLabel(path: string): string {
  const name = baseName(path)
  const dot = name.lastIndexOf('.')
  return dot > 0 ? name.slice(dot + 1).toUpperCase() : ''
}

// Whether a drag carries files (not text or a link); its dataTransfer is
// then there
export function dragHasFiles<E extends { dataTransfer: DataTransfer | null }>(
  e: E,
): e is E & { dataTransfer: DataTransfer } {
  return !!e.dataTransfer && [...e.dataTransfer.types].includes('Files')
}

// Files and folders dragged from Termote's own Files tree: their paths on
// the server, as JSON (text/plain too, for any other place they land)
export const FILES_PATHS_TYPE = 'application/x-termote-paths'

export function setDraggedPaths(dt: DataTransfer, paths: string[]) {
  dt.setData(FILES_PATHS_TYPE, JSON.stringify(paths))
  dt.setData('text/plain', paths.join('\n'))
  dt.effectAllowed = 'copy'
}

export function dragHasPaths<E extends { dataTransfer: DataTransfer | null }>(
  e: E,
): e is E & { dataTransfer: DataTransfer } {
  return (
    !!e.dataTransfer && [...e.dataTransfer.types].includes(FILES_PATHS_TYPE)
  )
}

// The paths a drag from the Files tree carries; none for anything else
export function draggedPaths(dt: DataTransfer): string[] {
  try {
    const v: unknown = JSON.parse(dt.getData(FILES_PATHS_TYPE))
    return Array.isArray(v)
      ? v.filter((p): p is string => typeof p === 'string' && p !== '')
      : []
  } catch {
    return []
  }
}

// An absolute path of at least two parts: "/clear" or "/model" alone is a
// command, not a file
function isDroppedPath(path: string): boolean {
  if (hasControlChar(path)) return false
  const drive = /^[A-Za-z]:[\\/]/.test(path)
  if (!drive && !/^[\\/]/.test(path)) return false
  return (
    path
      .replace(/^[A-Za-z]:/, '')
      .split(/[\\/]/)
      .filter(Boolean).length > 1
  )
}

// The files a message ends with, as the Chat composer adds the dropped ones
// (messageWithFiles): absolute paths a space apart, each double-quoted when
// it holds whitespace. text: what comes before them. A message that is
// only paths keeps no text; one that ends otherwise has no files.
export function splitTrailingPaths(message: string): {
  text: string
  paths: string[]
} {
  const paths: string[] = []
  let rest = message.trimEnd()
  for (;;) {
    const m = rest.match(/(^|\s)(?:"([^"\n]+)"|([^\s"]+))$/)
    const path = m?.[2] ?? m?.[3]
    if (!m || !path || !isDroppedPath(path)) break
    paths.unshift(path)
    rest = rest.slice(0, rest.length - m[0].length + m[1].length).trimEnd()
  }
  return paths.length ? { text: rest, paths } : { text: message, paths }
}
