import { createContext, useContext, useState } from 'react'
import type { TranscriptPart } from '../hooks/use-mux-api'
import type { ChatFindQuery } from '../utils/chat-find'
import { toolTexts } from '../utils/tool-part'

// The tool calls find went to, when it searches them (use-chat-find.ts):
// what is folded over the words opens by itself, and folds again once find
// goes to another message, unless the reader pressed it.
export interface FoundTool {
  // Another object each time find goes to a message, the same one too
  stop: object
  // The entry, and its tool calls
  id: string
  parts: TranscriptPart[]
  query: ChatFindQuery
}

export const ChatFoundToolContext = createContext<FoundTool | null>(null)

// What find went to, when part is of it and holds the words
export function useFoundTool(part: TranscriptPart) {
  const found = useContext(ChatFoundToolContext)
  return found?.parts.includes(part) &&
    toolTexts(part).some((text) => found.query.test.test(text))
    ? found
    : null
}

// The stop, when it is for words in text
export const stopIn = (found: FoundTool | null, text?: string | null) =>
  text && found?.query.test.test(text) ? found.stop : undefined

// A fold's state: open as the reader set it, or while find stands on words
// under it. forced: only find holds it open.
export function useFoundOpen(stop?: object, initial = false) {
  const [open, setOpen] = useState(initial)
  const [pressed, setPressed] = useState<object>()
  const forced = !!stop && pressed !== stop
  const set = (next: boolean) => {
    setOpen(next)
    setPressed(stop)
  }
  return [open || forced, set, forced] as const
}
