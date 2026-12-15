import type { NotifyOptions } from '../app-views'
import { RequestError, requestError } from '../hooks/use-mux-api'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { fetchDesktopAppSettings } from './desktop-app-settings'
import { fileName } from './file-paths'
import { visibleUnsafe } from './unsafe-chars'

// Opening a file of Files with the system's app in the desktop app, or
// showing it in the file manager (desktop/internal/core/open_file.go): the
// page posts OPEN_FILE_PATH with the pane, root and path; the app has the
// server check them (files/open-local, offered when the tree says
// localOpen), checks the item again itself and runs the system's opener.
// desktop-net.ts adds the app's token.
export const OPEN_FILE_PATH = '/desktop/open-file'

export interface LocalOpenTarget {
  paneId: string
  place?: string
  root: string
  // "/"-separated under root; "" is the root itself
  path: string
  reveal: boolean
  // Shown selected in the file manager rather than opened
  select?: boolean
  // The user confirmed that the system runs this file as a program
  run?: boolean
}

// Why the system may run a file whose name reads as a document: its
// metadata (macOS), a download from the internet (macOS), or the name or
// content itself
export type LocalRunsWhy = 'metadata' | 'downloaded' | 'other'

// The file manager the app shows an item in, by the app's OS
export type FileManager = 'finder' | 'explorer' | 'folder'

export function fileManagerFor(platform: string): FileManager {
  if (platform === 'darwin') return 'finder'
  if (platform === 'windows') return 'explorer'
  return 'folder'
}

let manager: Promise<FileManager> | undefined

// The app's file manager, read once from its settings; 'folder' when the
// app does not say
export function desktopFileManager(): Promise<FileManager> {
  manager ??= fetchDesktopAppSettings().then((s) =>
    fileManagerFor(s?.platform ?? ''),
  )
  return manager
}

export function resetDesktopFileManagerForTest() {
  manager = undefined
}

// Why the item was not opened, from the app's or the server's refusal
export function localOpenError(
  err: unknown,
  name: string,
  t: Translate<MessageKey>,
): string {
  if (!(err instanceof RequestError))
    return t('files.openLocal.failed', { name })
  if (err.status === 409 && err.root) return t('files.rootChanged')
  if (err.status === 404) return t('files.downloadError.gone', { name })
  switch (err.code) {
    case 'use_windows':
      return t('files.openLocal.useWindows')
    case 'unavailable':
      return t('files.openLocal.unavailable')
    case 'changed':
      return t('files.openLocal.changed', { name })
    case 'sensitive':
      return t('files.openWindows.sensitive', { name })
    case 'not_allowed':
      return t('files.openWindows.notAllowed', { name })
    case 'symlink':
      return t('files.openWindows.symlink')
    case 'windows_name':
      return t('files.openWindows.windowsName', { name })
    case 'folder_reaches':
      return t('files.openWindows.folderReaches', { name })
    case 'busy':
      return t('files.downloadError.busy')
    case 'view_only':
      return t('files.downloadError.viewOnly')
    default:
      return t('files.openLocal.failed', { name })
  }
}

// Has the system open the file (or folder) with its default app, or show
// it in the file manager. Nothing is said once done: the user is at this
// computer and sees it. onRootChanged: a 409 naming the pane's root now.
// onRunsProgram: the system may run the file as a program, so the user is
// asked first, then it is opened again with run.
export async function openFileLocally(
  file: LocalOpenTarget,
  notify: (message: string, options?: NotifyOptions) => void,
  t: Translate<MessageKey>,
  onRootChanged?: (root: string) => void,
  onRunsProgram?: (file: LocalOpenTarget, why: LocalRunsWhy) => void,
): Promise<void> {
  const name = visibleUnsafe(fileName(file.path) || file.root)
  try {
    const res = await fetch(OPEN_FILE_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        pane: file.paneId,
        ...(file.place ? { place: file.place } : {}),
        root: file.root,
        path: file.path || '.',
        reveal: file.reveal,
        run: !!file.run,
        select: !!file.select,
      }),
    })
    if (res.ok) return
    const why = (await res
      .clone()
      .json()
      .catch(() => ({}))) as { why?: unknown }
    const err = await requestError(res)
    if (onRunsProgram && !file.run && err.code === 'runs_program') {
      onRunsProgram(
        file,
        why.why === 'metadata' || why.why === 'downloaded' ? why.why : 'other',
      )
      return
    }
    throw err
  } catch (err) {
    if (err instanceof RequestError && err.status === 409 && err.root)
      onRootChanged?.(err.root)
    notify(localOpenError(err, name, t), { variant: 'danger' })
  }
}
