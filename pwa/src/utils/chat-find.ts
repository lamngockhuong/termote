// Finding in a conversation: which messages hold the words, read from the
// entries themselves, so a message not drawn is found too. The match is a
// message, however many times it holds the words; the view paints each.
import type { TranscriptEntry } from '../hooks/use-mux-api'
import { toolTexts } from './tool-part'

export interface ChatFindOptions {
  query: string
  matchCase: boolean
  // The agent's tool calls too: what their cards show
  tools?: boolean
}

export interface ChatFindQuery {
  // Whether a text holds the words
  test: RegExp
  // Each place it does (findRanges)
  all: RegExp
  tools: boolean
}

export interface ChatFindMatch {
  id: string
  // The message's place among the entries searched
  index: number
}

const SPECIAL = /[.*+?^${}()|[\]\\]/g

// What to find, as typed; null for blanks only. A blank matches any run of
// them: a reply breaks its lines where the page may not.
export function compileChatFind(opts: ChatFindOptions): ChatFindQuery | null {
  const words = opts.query.normalize('NFC').trim()
  if (!words) return null
  const source = words.replace(SPECIAL, '\\$&').replace(/\s+/g, '\\s+')
  const flags = opts.matchCase ? 'u' : 'iu'
  return {
    test: new RegExp(source, flags),
    all: new RegExp(source, `g${flags}`),
    tools: !!opts.tools,
  }
}

// The text of a reply about as the page shows it: without the marks of
// Markdown that sit inside a sentence, a link as its text. Inline code keeps
// all it holds, and a "_" inside a word or a "*" between blanks is no mark.
const LINK = /\[([^[\]]*)\]\([^()\s]*\)/g
const MARKS =
  /(`+)([\s\S]*?)\1|`+|~~|\*+(?=\S)|(?<=\S)\*+|(?<![\p{L}\p{N}_])_+|_+(?![\p{L}\p{N}_])/gu

function withoutMarks(text: string) {
  return text
    .replace(LINK, '$1')
    .replace(MARKS, (_, _ticks, code?: string) => code ?? '')
}

// The words of an entry: the reader's and the agent's, as written and as
// shown; none of a note, a summary or a tool call. Kept by
// entry: a poll leaves those it does not change as they are.
const texts = new WeakMap<TranscriptEntry, string[]>()

function textsOf(entry: TranscriptEntry): string[] {
  const kept = texts.get(entry)
  if (kept) return kept
  const written =
    entry.role === 'user' || entry.role === 'assistant'
      ? entry.parts
          .filter((p) => p.kind === 'text' && p.text)
          .map((p) => p.text as string)
          .join('\n\n')
      : ''
  const shown = entry.role === 'assistant' ? withoutMarks(written) : written
  const out = shown === written ? [written] : [written, shown]
  texts.set(entry, out)
  return out
}

function holds(entry: TranscriptEntry, { test, tools }: ChatFindQuery) {
  if (textsOf(entry).some((text) => test.test(text))) return true
  return (
    tools &&
    entry.parts.some(
      (p) => p.kind === 'tool' && toolTexts(p).some((text) => test.test(text)),
    )
  )
}

// The messages that hold the words, newest first. replaced: what the view
// draws in place of an entry (null: nothing), by its index.
export function chatFindMatches(
  entries: TranscriptEntry[],
  query: ChatFindQuery,
  replaced?: Map<number, TranscriptEntry | null>,
): ChatFindMatch[] {
  const out: ChatFindMatch[] = []
  for (let index = entries.length - 1; index >= 0; index--) {
    const e = replaced?.has(index) ? replaced.get(index) : entries[index]
    if (e && holds(e, query)) out.push({ id: e.id, index })
  }
  return out
}

// How many entries follow the one named id: those that came in since it was
// the last. undefined: it is gone, the conversation started over.
export function entriesAfter(entries: TranscriptEntry[], id?: string) {
  const at = entries.map((e) => e.id).lastIndexOf(id ?? '')
  return at < 0 ? undefined : entries.length - 1 - at
}
