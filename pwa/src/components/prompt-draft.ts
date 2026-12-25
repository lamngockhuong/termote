import {
  createContext,
  type Dispatch,
  type SetStateAction,
  useCallback,
  useContext,
  useState,
} from 'react'
import type { AgentPrompt } from '../hooks/use-mux-api'
import { onPaneRemap } from '../utils/pane-remap'

// What a question's card holds while it is answered (the tab shown, the
// answers picked, text typed, notes, the card folded), kept for its pane:
// the card leaves the page with the composer whenever the pane shows its
// terminal, and comes back as it was left. Only in the page's memory: a
// reload starts afresh, and typed text is never stored anywhere.

export type Draft = Map<string, unknown>

// One question per pane: the one its draft was made for
const drafts = new Map<string, { sig: string; draft: Draft }>()

// The question as its words: the same one again however often it is read
// (its id expires once unread for a while), another one once anything it
// asks changes. Ticks and the answered marks of tabs change as it is
// answered, so they are left out.
export function promptSig(p: AgentPrompt): string {
  return JSON.stringify([
    p.kind,
    p.title,
    p.body ?? '',
    p.held?.from ?? '',
    p.hook ?? false,
    p.question ?? false,
    p.action ?? '',
    p.options?.map((o) => [o.index, o.label]) ?? [],
    p.steps?.map((s) => [s.label, !!s.current]) ?? [],
    p.freeText?.label ?? '',
    p.fields?.map((f) => [
      f.key,
      f.type,
      f.title ?? '',
      f.description ?? '',
      f.options?.map((o) => o.value) ?? [],
    ]) ?? [],
  ])
}

// The draft of this pane's question: kept while the question stays, a new
// one (the last one dropped) for another question
export function draftFor(paneId: string, sig: string): Draft {
  const kept = drafts.get(paneId)
  if (kept && kept.sig === sig) return kept.draft
  const draft: Draft = new Map()
  drafts.set(paneId, { sig, draft })
  return draft
}

// The pane's question was answered or went away
export function forgetDraft(paneId: string) {
  drafts.delete(paneId)
}

// For tests: forget every draft.
export function forgetAllDrafts() {
  drafts.clear()
}

// A pane id that names another pane now has none of the old one's draft
onPaneRemap((shift) => {
  for (const id of shift.stale) drafts.delete(id)
})

// The draft the parts of a card keep their state in; none: plain state
export const DraftContext = createContext<Draft | null>(null)

// useState kept in a draft under name: read from it when the card is shown
// again, written to it as it changes
export function useKeptIn<T>(
  draft: Draft | null,
  name: string,
  initial: T | (() => T),
): [T, Dispatch<SetStateAction<T>>] {
  const [value, setValue] = useState<T>(() =>
    draft?.has(name)
      ? (draft.get(name) as T)
      : typeof initial === 'function'
        ? (initial as () => T)()
        : initial,
  )
  const set = useCallback(
    (next: SetStateAction<T>) =>
      setValue((prev) => {
        const v =
          typeof next === 'function' ? (next as (p: T) => T)(prev) : next
        draft?.set(name, v)
        return v
      }),
    [draft, name],
  )
  return [value, set]
}

// useKeptIn the card's draft
export function useKept<T>(
  name: string,
  initial: T | (() => T),
): [T, Dispatch<SetStateAction<T>>] {
  return useKeptIn(useContext(DraftContext), name, initial)
}
