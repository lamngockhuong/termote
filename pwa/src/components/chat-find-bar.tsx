import { Search } from 'lucide-react'
import { useEffect } from 'react'
import type { ChatFind } from '../hooks/use-chat-find'
import { useT } from '../i18n/i18n-context'
import { type FindFlags, TableFindBar } from './table-find-bar'
import { Button, IconButton } from './ui/button'

// The button that opens find in a conversation
export function ChatFindButton({ find }: { find: ChatFind }) {
  const { t } = useT()
  return (
    <IconButton
      ref={find.buttonRef}
      size="sm"
      aria-label={t('chat.find.label')}
      title={t('chat.find.label')}
      aria-expanded={find.open}
      onClick={find.open ? find.close : find.show}
    >
      <Search size={14} aria-hidden="true" />
    </IconButton>
  )
}

// Find in a conversation, over its messages: Enter goes up, to an older one,
// from the newest that has the words.
export function ChatFindBar({ find }: { find: ChatFind }) {
  return find.open ? <Bar find={find} /> : null
}

function Bar({ find }: { find: ChatFind }) {
  const { t } = useT()
  const { inputRef, focus } = find
  // biome-ignore lint/correctness/useExhaustiveDependencies: only on opening
  useEffect(() => {
    if (!focus) return
    inputRef.current?.focus()
    inputRef.current?.select()
  }, [inputRef])
  const flags: FindFlags = {
    matchCase: find.matchCase,
    wholeCell: false,
    regex: false,
  }
  return (
    <TableFindBar
      label={t('chat.find.label')}
      toggles={['matchCase']}
      input={find.input}
      onInput={find.setInput}
      flags={flags}
      onFlags={(f) => find.setMatchCase(f.matchCase)}
      status={find.busy ? 'busy' : 'ready'}
      count={find.count}
      current={find.current}
      hidden={0}
      searching={find.searching}
      upward
      onStep={find.step}
      onClose={find.close}
      inputRef={inputRef}
    >
      {find.searchOlder && !find.busy && (
        <Button size="sm" variant="ghost" onClick={find.searchOlder}>
          {t('chat.find.older')}
        </Button>
      )}
    </TableFindBar>
  )
}
