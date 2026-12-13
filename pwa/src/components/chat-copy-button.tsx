import { Check, Copy, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import { copyText } from '../utils/copy-text'
import { Button, IconButton } from './ui/button'

// Copies text from the Chat view (a code block, an answer) and shows how it
// went on the button itself for a moment: the view has no toast of its own.
export function CopyButton({
  text,
  label,
  caption,
  className = '',
}: {
  // Read on click
  text: () => string
  label: string
  // A short word shown beside the icon (CSV); the button is an icon alone
  // without it
  caption?: string
  className?: string
}) {
  const { t } = useT()
  const [state, setState] = useState<'idle' | 'done' | 'failed'>('idle')
  useEffect(() => {
    if (state === 'idle') return
    const id = setTimeout(() => setState('idle'), 1500)
    return () => clearTimeout(id)
  }, [state])
  // copyText, not navigator.clipboard: over plain HTTP (a phone on the LAN)
  // there is no Clipboard API, and Safari may refuse writeText
  const copy = () => {
    void copyText(text()).then((r) => setState(r === 'ok' ? 'done' : 'failed'))
  }
  const title =
    state === 'done'
      ? t('chat.copy.done')
      : state === 'failed'
        ? t('chat.copy.failed')
        : label
  const Icon = state === 'done' ? Check : state === 'failed' ? X : Copy
  if (caption)
    return (
      <Button
        variant="ghost"
        size="sm"
        onClick={copy}
        aria-label={title}
        title={title}
        className={`text-fg-subtle ${className}`}
      >
        <Icon size={13} aria-hidden="true" />
        {caption}
      </Button>
    )
  return (
    <IconButton
      size="sm"
      onClick={copy}
      aria-label={title}
      title={title}
      className={`text-fg-subtle ${className}`}
    >
      <Icon size={14} aria-hidden="true" />
    </IconButton>
  )
}
