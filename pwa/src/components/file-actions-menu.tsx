import {
  AtSign,
  Copy,
  Download,
  ExternalLink,
  FilePlus,
  FolderOpen,
  FolderPlus,
  TextCursorInput,
  Trash2,
  Upload,
} from 'lucide-react'
import type { ReactElement } from 'react'
import type { ViewProps } from '../app-views'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { copyText } from '../utils/copy-text'
import type { FileManager } from '../utils/desktop-open'
import {
  absolutePath,
  fileName,
  mentionPath,
  pasteable,
} from '../utils/file-paths'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { MenuItem, MenuSeparator } from './ui/menu'

export interface FileActionsProps {
  // The entry's path in the tree ("/"-separated, under root)
  path: string
  // The root the tree route returned, the pane's directory under it and the
  // Place shown: what the copied and typed paths are made from
  root: string
  place?: string
  // root as Windows names it (the server runs under WSL): adds Copy
  // Windows path
  windowsRoot?: string
  // The pane's directory under root, read when the @path is typed (null,
  // or left out: not known, and the @path is absolute)
  paneDir?: () => Promise<string | null>
  notify: ViewProps['notify']
  // Each action is offered only when given: the caller decides by role
  insertText?: ViewProps['insertText']
  onNewFile?: () => void
  onNewFolder?: () => void
  onUpload?: () => void
  onDownload?: () => void
  // Windows opens it with its default program, or shows it in Explorer
  // (server under WSL)
  onOpenWindows?: () => void
  onShowWindows?: () => void
  // The desktop app has the system open it with its default app, or show
  // it in fileManager (server on this computer)
  onOpenLocal?: () => void
  onShowLocal?: () => void
  fileManager?: FileManager
  onRename?: () => void
  onDelete?: () => void
  // A folder that holds something: Delete stays, off, and says why
  deleteBlocked?: boolean
}

const SHOW_IN: Record<FileManager, MessageKey> = {
  finder: 'files.actions.showInFinder',
  explorer: 'files.actions.showInExplorer',
  folder: 'files.actions.showInFolder',
}

// The items of a file's or folder's menu, for a Menu the caller owns (a tree
// row's, a file tab's, a Changes row's): copy its path (also as Windows
// names it, under WSL) or name, type its @path at the agent, make a file or
// folder in it or upload into it, then Open with Default App and Show in
// Folder (the desktop app), Open in Windows and Show in Explorer (WSL),
// Download, Rename and Delete. Groups with nothing in them are left out with
// their separator.
export function FileActionItems({
  path,
  root,
  place,
  windowsRoot,
  paneDir,
  notify,
  insertText,
  onNewFile,
  onNewFolder,
  onUpload,
  onDownload,
  onOpenWindows,
  onShowWindows,
  onOpenLocal,
  onShowLocal,
  fileManager = 'folder',
  onRename,
  onDelete,
  deleteBlocked = false,
}: FileActionsProps) {
  const { t } = useT()
  // Called from the item's click: the clipboard takes it only in a gesture
  const copy = (text: string, done: MessageKey, failed: MessageKey) => {
    void copyText(text).then((r) =>
      r === 'ok' ? notify(t(done)) : notify(t(failed), { variant: 'danger' }),
    )
  }
  const copyPath = (text: string) =>
    copy(text, 'files.viewer.pathCopied', 'files.viewer.pathCopyFailed')
  const insert =
    insertText &&
    (async () => {
      // Never typed: a line break would run the rest in a shell
      if (!pasteable(absolutePath(root, path))) {
        notify(t('files.actions.notPasteable'), { variant: 'warning' })
        return
      }
      const dir = paneDir && !place ? await paneDir() : null
      const at = mentionPath({ root, dir, place, path })
      if (insertText(at)) return
      notify(t('files.actions.notInserted', { path: visibleUnsafe(at) }), {
        variant: 'warning',
        action: {
          label: t('shell.selectText.copy'),
          onClick: () => copyPath(at),
        },
      })
    })
  const groups: (ReactElement | undefined)[][] = [
    [
      <MenuItem
        key="rel"
        icon={<Copy size={16} />}
        onSelect={() => copyPath(path)}
      >
        {t('files.actions.copyRelative')}
      </MenuItem>,
      <MenuItem
        key="abs"
        icon={<Copy size={16} />}
        onSelect={() => copyPath(absolutePath(root, path))}
      >
        {t('files.actions.copyAbsolute')}
      </MenuItem>,
      windowsRoot ? (
        <MenuItem
          key="windows"
          icon={<Copy size={16} />}
          onSelect={() => copyPath(absolutePath(windowsRoot, path))}
        >
          {t('files.actions.copyWindows')}
        </MenuItem>
      ) : undefined,
      <MenuItem
        key="name"
        icon={<Copy size={16} />}
        onSelect={() =>
          copy(
            fileName(path),
            'files.actions.nameCopied',
            'files.actions.nameCopyFailed',
          )
        }
      >
        {t('files.actions.copyName')}
      </MenuItem>,
    ],
    insert
      ? [
          <MenuItem key="insert" icon={<AtSign size={16} />} onSelect={insert}>
            {t('files.actions.insert')}
          </MenuItem>,
        ]
      : [],
    [
      onNewFile && (
        <MenuItem key="file" icon={<FilePlus size={16} />} onSelect={onNewFile}>
          {t('files.new.title')}
        </MenuItem>
      ),
      onNewFolder && (
        <MenuItem
          key="folder"
          icon={<FolderPlus size={16} />}
          onSelect={onNewFolder}
        >
          {t('files.actions.newFolder')}
        </MenuItem>
      ),
      onUpload && (
        <MenuItem key="upload" icon={<Upload size={16} />} onSelect={onUpload}>
          {t('files.actions.uploadHere')}
        </MenuItem>
      ),
    ],
    [
      onOpenLocal && (
        <MenuItem
          key="open-local"
          icon={<ExternalLink size={16} />}
          onSelect={onOpenLocal}
        >
          {t('files.actions.openLocal')}
        </MenuItem>
      ),
      onShowLocal && (
        <MenuItem
          key="show-local"
          icon={<FolderOpen size={16} />}
          onSelect={onShowLocal}
        >
          {t(SHOW_IN[fileManager])}
        </MenuItem>
      ),
      onOpenWindows && (
        <MenuItem
          key="open-windows"
          icon={<ExternalLink size={16} />}
          onSelect={onOpenWindows}
        >
          {t('files.actions.openWindows')}
        </MenuItem>
      ),
      onShowWindows && (
        <MenuItem
          key="show-windows"
          icon={<FolderOpen size={16} />}
          onSelect={onShowWindows}
        >
          {t('files.actions.showWindows')}
        </MenuItem>
      ),
      onDownload && (
        <MenuItem
          key="download"
          icon={<Download size={16} />}
          onSelect={onDownload}
        >
          {t('files.download')}
        </MenuItem>
      ),
      onRename && (
        <MenuItem
          key="rename"
          icon={<TextCursorInput size={16} />}
          onSelect={onRename}
        >
          {t('files.rename.title')}
        </MenuItem>
      ),
    ],
    [
      onDelete && (
        <MenuItem
          key="delete"
          icon={<Trash2 size={16} />}
          danger
          disabled={deleteBlocked}
          onSelect={onDelete}
        >
          {deleteBlocked ? t('files.tree.deleteNotEmpty') : t('files.delete')}
        </MenuItem>
      ),
    ],
  ]
  return groups
    .map((g) => g.filter((item) => item !== undefined))
    .filter((g) => g.length > 0)
    .flatMap((g, i) =>
      i ? [<MenuSeparator key={`before-${g[0].key}`} />, ...g] : g,
    )
}
