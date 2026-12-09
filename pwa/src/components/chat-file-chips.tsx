import { FileText, X } from 'lucide-react'
import type { ChatFile } from '../hooks/use-chat-files'
import { useT } from '../i18n/i18n-context'
import { baseName, fileTypeLabel } from '../utils/file-drop'

interface ChatFileChipsProps {
  items: ChatFile[]
  // Opens the file in Files; none: the chips only show (no Files view)
  onOpen?: (path: string) => void
  onRemove: (key: number) => void
  // While a message is being sent, nothing can be removed
  disabled?: boolean
}

// The files dropped on the Chat composer, above its box: a chip per file,
// its name and type, the whole path in its title. The message sends their
// paths; nothing is uploaded.
export function ChatFileChips({
  items,
  onOpen,
  onRemove,
  disabled,
}: ChatFileChipsProps) {
  const { t } = useT()
  if (items.length === 0) return null
  return (
    <ul
      aria-label={t('chat.files.list')}
      className="flex flex-wrap gap-2 px-2 pt-2"
    >
      {items.map((f) => {
        const name = baseName(f.path)
        const type = fileTypeLabel(f.path)
        const body = (
          <>
            <FileText
              size={14}
              aria-hidden="true"
              className="shrink-0 text-fg-muted"
            />
            <span className="min-w-0 truncate">{name}</span>
            {type && (
              <span className="shrink-0 rounded-sm bg-surface px-1 text-[11px] text-fg-muted">
                {type}
              </span>
            )}
          </>
        )
        return (
          <li
            key={f.key}
            className="flex max-w-64 items-center rounded-control border border-border bg-bg text-[13px]"
          >
            {onOpen ? (
              <button
                type="button"
                title={t('chat.files.open', { path: f.path })}
                onClick={() => onOpen(f.path)}
                className="flex min-h-8 min-w-0 pointer-coarse:min-h-touch items-center gap-1.5 pl-2 text-left hover:text-accent"
              >
                {body}
              </button>
            ) : (
              <span
                title={f.path}
                className="flex min-h-8 min-w-0 pointer-coarse:min-h-touch items-center gap-1.5 pl-2"
              >
                {body}
              </span>
            )}
            <button
              type="button"
              aria-label={t('chat.files.remove', { name })}
              title={t('chat.files.remove', { name })}
              disabled={disabled}
              onClick={() => onRemove(f.key)}
              className="flex size-8 shrink-0 pointer-coarse:size-touch items-center justify-center text-fg-muted hover:text-fg disabled:opacity-50"
            >
              <X size={12} aria-hidden="true" />
            </button>
          </li>
        )
      })}
    </ul>
  )
}
