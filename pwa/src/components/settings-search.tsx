import { Search } from 'lucide-react'
import {
  createContext,
  type ReactNode,
  type RefObject,
  useContext,
  useState,
} from 'react'
import { tFor, useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { fold } from '../utils/text-fold'
import { FOCUS_RING } from './ui/button'

// The folded words of Settings' search box; none outside a search. Each row
// and group reads them and decides itself whether it matches, so there is no
// index to keep in step with the rows, and a row shown only under a condition
// is a result only where it shows.
export const SettingsQuery = createContext<readonly string[]>([])
// The title (and keywords) of the group a row is in, in both languages: a
// row matches "terminal font" with its group's words and its own
export const SettingsGroupTexts = createContext<readonly string[]>([])

// Under a group whose title matched: everything in it shows
export const NO_WORDS: readonly string[] = []
// Under a section kept hidden: a word no folded text holds, so its rows hide
const NEVER: readonly string[] = ['\0']

const en = tFor('en')

export function useSettingsWords(): readonly string[] {
  return useContext(SettingsQuery)
}

// Every word is in the texts joined (several words, in any order, may each
// come from another text)
export function matchesSettings(
  words: readonly string[],
  texts: readonly (string | false | undefined)[],
): boolean {
  if (words.length === 0) return true
  const all = fold(texts.filter(Boolean).join('\n'))
  return words.every((w) => all.includes(w))
}

// What a message says in the app's language and, when that is not English,
// in English too: an English word finds a row of the Vietnamese app
export function useMessageTexts(): (
  ...keys: (MessageKey | undefined)[]
) => string[] {
  const { t, locale } = useT()
  return (...keys) =>
    keys.flatMap((k) => (!k ? [] : locale === 'en' ? [t(k)] : [t(k), en(k)]))
}

// A part of Settings that fetches its own data (a section, the herdr-core
// rows) or is not a row (Data & help's buttons): a search does not look
// inside it, and typing never mounts it, so a word typed starts no request.
// It shows during a search only under a group whose title matched. Once
// mounted it stays mounted while a search hides it, keeping what it holds.
// rows: it holds only settings rows, which hide themselves, so it adds no
// box (a box of its own would take the line between them).
export function SearchGate({
  rows = false,
  children,
}: {
  rows?: boolean
  children: ReactNode
}) {
  const words = useSettingsWords()
  const searching = words.length > 0
  const [seen, setSeen] = useState(!searching)
  if (!searching && !seen) setSeen(true)
  if (!seen) return null
  const query = (
    <SettingsQuery.Provider value={searching ? NEVER : NO_WORDS}>
      {children}
    </SettingsQuery.Provider>
  )
  if (rows) return query
  return (
    // contents: the gate adds no box, so the rows' list draws as before
    <div className="contents" hidden={searching}>
      {query}
    </div>
  )
}

// Where the box sits, so its icon and text line up with the buttons under
// it: a rail button's (px-3, a 16px icon, gap-2.5, 14px), or a phone list
// row's (px-4, a 16px icon, gap-3, 15px; edge to edge in the terminal style,
// as the list is)
const BOX_LAYOUT = {
  rail: {
    icon: 'left-3',
    input:
      'h-9 pl-9.5 pr-3 text-[14px] pointer-coarse:h-touch ui-terminal:text-[13px]',
  },
  list: {
    icon: 'left-4',
    input:
      'h-touch pl-11 pr-4 text-[15px] ui-terminal:rounded-none ui-terminal:border-x-0 ui-terminal:text-[13px]',
  },
}

// The search box, at the top of the rail (desktop) or of the list of groups
// (a phone)
export function SettingsSearchBox({
  value,
  onChange,
  inputRef,
  controls,
  layout,
}: {
  layout: keyof typeof BOX_LAYOUT
  value: string
  onChange: (value: string) => void
  inputRef: RefObject<HTMLInputElement | null>
  // The id of the results while they show
  controls?: string
}) {
  const { t } = useT()
  return (
    <div className="relative">
      <Search
        size={16}
        aria-hidden="true"
        className={`pointer-events-none absolute top-1/2 -translate-y-1/2 text-fg-subtle ${BOX_LAYOUT[layout].icon}`}
      />
      <input
        ref={inputRef}
        type="search"
        data-settings-search=""
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={t('settings.search')}
        aria-label={t('settings.search')}
        aria-controls={controls}
        spellCheck={false}
        autoCapitalize="off"
        autoCorrect="off"
        autoComplete="off"
        className={`w-full rounded-control border border-border bg-bg text-fg ui-terminal:font-label ${BOX_LAYOUT[layout].input} ${FOCUS_RING}`}
      />
    </div>
  )
}
