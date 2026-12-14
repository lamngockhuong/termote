// Shell commands run from the Chat view of a pane with no agent: each one is
// typed into that pane through the server (panes/{id}/keys), as a person
// types it, and its output is read back from the pane's text
// (panes/{id}/text), the screen and history its terminal shows. Nothing
// here talks to an agent or its API.

import { currentMachine } from './api-base'
import {
  onSignedOutElsewhere,
  onSignedOutHere,
  SIGNED_OUT_KEY,
} from './files-persist'

export interface ShellRun {
  id: number
  command: string
  // When it was typed (ms, this device's clock)
  at: number
  // Where it was typed (anchorOf the text read just before): its echo is
  // looked for there only, and only this prompt (or a bounded variant of
  // it) ends it
  prompt: string
  before: string[]
  index?: number
  // What it printed so far, without the line that echoed it or the prompt
  // it came back to
  output: string
  // Back at the shell's prompt
  done: boolean
  // Its echo line was not found in the text read (the screen was cleared,
  // or the history read is too short): the output is the screen's end
  lost?: boolean
  // The user stopped following it (Stop tracking): nothing says it ended
  stopped?: boolean
}

// Where a command is typed: the exact command line read just before (the
// prompt the user confirmed empty, the cursor at its end) and the lines
// right above it, which stay above the command's echo
export interface RunAnchor {
  prompt: string
  before: string[]
  // The prompt's line number from the history's start, when the read held
  // all of it (wholeHistory): the echo is on that very line while the next
  // reads hold all of it too
  index?: number
}

// A read of the pane's text from the start of its history: not cut, and
// none left past it
export function wholeHistory(read: {
  more?: boolean
  truncated?: boolean
}): boolean {
  return !read.more && !read.truncated
}

// Lines kept above the prompt to find the echo by
const BEFORE_LINES = 3

function textLines(text: string): string[] {
  const lines = text.split('\n').map((l) => l.trimEnd())
  while (lines.length && lines[lines.length - 1] === '') lines.pop()
  return lines
}

export function anchorOf(text: string, whole = false): RunAnchor {
  const lines = textLines(text)
  const prompt = lines.pop() ?? ''
  const anchor: RunAnchor = { prompt, before: lines.slice(-BEFORE_LINES) }
  if (whole) anchor.index = lines.length
  return anchor
}

// What a command printed, found in the pane's text: everything after the
// line that echoed it (its prompt, then the command) at the place it was
// typed (below the anchor's lines, so an earlier run of the same command is
// never taken for it), up to the prompt the shell came back to.
export interface CommandOutput {
  found: boolean
  output: string
  done: boolean
}

// The prompt marks a prompt ends in (bash, zsh, sh, fish, PowerShell)
const MARK = /[$#%>❯›»]+$/

// The line the shell shows when it waits again: the run's own prompt, or
// one a cd changed in a bounded way: the same marks at its end and the same
// head (what comes before its first space, ":", "~" or "/": a user@host),
// so a script's last line ("Downloading 100%"), a read's question
// ("Value>") or a continuation (">") is never taken for it
export function isPromptAgain(line: string, prompt: string): boolean {
  if (line === prompt) return true
  const mark = prompt.match(MARK)?.[0]
  const head = prompt.slice(0, prompt.search(/[\s:~/]|$/))
  return (
    !!mark &&
    head.length >= 2 &&
    line.length <= 200 &&
    line.match(MARK)?.[0] === mark &&
    line.startsWith(head)
  )
}

// atPrompt: the shell waits (the pane shows its shell, both when the read
// was asked and when it answered) and the cursor sits at the end of the
// last line: only then can that line be the prompt it came back to. whole:
// this read holds the pane's history from its start (wholeHistory).
export function commandOutput(
  text: string,
  command: string,
  anchor: RunAnchor,
  atPrompt = false,
  whole = false,
): CommandOutput {
  const lines = textLines(text)
  const first = command.trim().split('\n')[0].trim()
  const { prompt, before, index } = anchor
  const none = { found: false, output: '', done: false }
  if (!first || !prompt) return none
  // A line where the prompt could have been: it starts with the prompt,
  // under the lines that were above it (and at the text's start when fewer
  // were there)
  const placeAt = (i: number) => {
    if (!lines[i].startsWith(prompt)) return false
    const above = lines.slice(i - before.length, i)
    if (above.some((l, j) => l !== before[j])) return false
    return before.length === BEFORE_LINES || i === before.length
  }
  // The echo: such a place, the prompt then the command
  const echoAt = (i: number) =>
    placeAt(i) && lines[i].slice(prompt.length).trim() === first
  let at: number
  if (index !== undefined && whole) {
    // Both reads from the history's start: on that very line, or nowhere
    if (index >= lines.length || !echoAt(index)) return none
    at = index
  } else {
    // No line number to go by: the echo is taken only where it is the one
    // place the prompt could have been. An earlier run of the same command
    // under the same lines ("echo x" four times) is such a place too, as is
    // the prompt still waiting below it: then this run's echo cannot be told
    // from an earlier one, and none is taken
    const places: number[] = []
    for (let i = before.length; i < lines.length; i++) {
      if (placeAt(i)) places.push(i)
    }
    if (places.length !== 1 || !echoAt(places[0])) return none
    at = places[0]
  }
  const rest = lines.slice(at + 1)
  const end = rest[rest.length - 1]
  const done = atPrompt && end !== undefined && isPromptAgain(end, prompt)
  const body = done ? rest.slice(0, -1) : rest
  return { found: true, output: trimBlankEdges(body).join('\n'), done }
}

// The pane's last line that is not blank: the command line, when the
// cursor sits at its end
export function promptLine(text: string): string {
  const lines = trimBlankEdges(text.split('\n'))
  return (lines[lines.length - 1] ?? '').trimEnd()
}

// The strict mode runs only on tmux, for a pane named by its own id (%N):
// the keys route types into that very pane, and its text read tells where
// the cursor is, which no other backend gives (Herdr and herdr-core read no
// terminal cursor, Zellij none at all). Without the cursor no command line
// can be known empty. A tmux tab id stands for whichever pane of the window
// has the focus (a tmux that gave no pane id), so the read and the typing
// could reach different panes.
export function exactPane(
  backend: string | undefined,
  paneId: string,
): boolean {
  return backend === 'tmux' && /^%[0-9]+$/.test(paneId)
}

// How Chat runs commands in a pane: strict (tmux, exactPane) types only at
// a prompt known empty and follows each command; simple (Herdr, herdr-core:
// no cursor to know the prompt empty by) types a line as a keyboard does,
// refusing only at a password prompt, and shows the pane's text. None
// elsewhere: Zellij types through a client of the session that another
// browser's stream can move to another pane, and a tmux tab id names
// whichever pane has the focus.
export type ShellChatMode = 'strict' | 'simple'

export function shellChatMode(
  backend: string | undefined,
  paneId: string,
): ShellChatMode | null {
  if (exactPane(backend, paneId)) return 'strict'
  if (backend === 'herdr' || backend === 'hc') return 'simple'
  return null
}

// The end of the pane's text when a command's echo is not in it, the shell
// back at its prompt: what the screen shows, without that prompt
export function screenTail(text: string): string {
  return trimBlankEdges(textLines(text).slice(0, -1)).join('\n')
}

function trimBlankEdges(lines: string[]): string[] {
  let a = 0
  let b = lines.length
  while (a < b && lines[a].trim() === '') a++
  while (b > a && lines[b - 1].trim() === '') b--
  return lines.slice(a, b)
}

// The runs of each pane, kept for this tab of the browser (sessionStorage),
// per machine (two machines can both have a pane %1): switching views,
// panes or machines keeps them, a new browser tab starts empty, and signing
// out with "clear this device" forgets them.
const KEY = 'termote-shell-chat'
const MAX_RUNS = 50
// Output kept per run: the last part of a long one
export const MAX_OUTPUT_CHARS = 64 * 1024

type Listener = () => void
const listeners = new Map<string, Set<Listener>>()
let cache: Record<string, ShellRun[]> | null = null

// When a tab of the origin last cleared this device (SIGNED_OUT_KEY, a
// time): a tab that missed it, one the browser discarded then restored with
// its sessionStorage, still drops what it ran before
function clearedAt(): number {
  try {
    return Number(localStorage.getItem(SIGNED_OUT_KEY)) || 0
  } catch {
    return 0
  }
}

// A store's lists per pane, read from sessionStorage, without what was
// kept before the last clear (dropped from storage too)
function loadKept<T extends { at: number }>(
  storageKey: string,
): Record<string, T[]> {
  let all: Record<string, T[]> = {}
  try {
    const raw = sessionStorage.getItem(storageKey)
    const parsed = raw ? JSON.parse(raw) : {}
    if (parsed && typeof parsed === 'object') all = parsed
  } catch {
    // Nothing kept
  }
  const since = clearedAt()
  const kept: Record<string, T[]> = {}
  let dropped = false
  for (const [key, items] of Object.entries(all)) {
    const list = Array.isArray(items) ? items : []
    const after = list.filter((r) => r.at > since)
    if (after.length !== list.length || !after.length) dropped = true
    if (after.length) kept[key] = after
  }
  if (dropped) store(storageKey, kept)
  return kept
}

function store(storageKey: string, value: unknown) {
  try {
    sessionStorage.setItem(storageKey, JSON.stringify(value))
  } catch {
    // Kept for this page only
  }
}

function load(): Record<string, ShellRun[]> {
  if (!cache) cache = loadKept<ShellRun>(KEY)
  return cache
}

function save() {
  store(KEY, cache)
}

// The command lines the user confirmed empty, per pane (keyed as the runs):
// a command is typed only at one of them, the cursor at its end. Text
// heuristics cannot tell a prompt from a prompt with text typed after it
// ("ready: " and "ready: echo >"); the user, looking at the line, can.
const PROMPTS_KEY = 'termote-shell-prompts'
const MAX_PROMPTS = 20
interface KnownPrompt {
  line: string
  at: number
}
let prompts: Record<string, KnownPrompt[]> | null = null

function loadPrompts(): Record<string, KnownPrompt[]> {
  if (!prompts) prompts = loadKept<KnownPrompt>(PROMPTS_KEY)
  return prompts
}

export function isKnownPrompt(paneId: string, line: string): boolean {
  return (loadPrompts()[keyOf(paneId)] ?? []).some((p) => p.line === line)
}

export function rememberPrompt(paneId: string, line: string, at = Date.now()) {
  const all = loadPrompts()
  const key = keyOf(paneId)
  const others = (all[key] ?? []).filter((p) => p.line !== line)
  all[key] = [...others, { line, at }].slice(-MAX_PROMPTS)
  store(PROMPTS_KEY, all)
}

// The Terminal choice's unsent command, per pane (keyed as the runs), apart
// from the agents' draft (chat-draft): a message written for an agent never
// comes back as a command. Each change has a revision, so a send that ends
// clears only the draft it sent.
const DRAFTS_KEY = 'termote-shell-drafts'
interface KeptDraft {
  text: string
  at: number
}
let drafts: Record<string, KeptDraft[]> | null = null
const draftRevs = new Map<string, number>()

function loadDrafts(): Record<string, KeptDraft[]> {
  if (!drafts) drafts = loadKept<KeptDraft>(DRAFTS_KEY)
  return drafts
}

export function loadShellDraft(paneId: string): string {
  return loadDrafts()[keyOf(paneId)]?.[0]?.text ?? ''
}

export function shellDraftRevision(paneId: string): number {
  return draftRevs.get(keyOf(paneId)) ?? 0
}

export function saveShellDraft(paneId: string, text: string, at = Date.now()) {
  const all = loadDrafts()
  const key = keyOf(paneId)
  if (text) all[key] = [{ text, at }]
  else delete all[key]
  store(DRAFTS_KEY, all)
  draftRevs.set(key, shellDraftRevision(paneId) + 1)
}

// The Terminal composers shown for each pane, told when their draft was
// cleared: one drawn anew while its command was on its way holds it too
const draftCleared = new Map<string, Set<() => void>>()

export function onShellDraftCleared(paneId: string, fn: () => void) {
  const key = keyOf(paneId)
  const set = draftCleared.get(key) ?? new Set()
  set.add(fn)
  draftCleared.set(key, set)
  return () => {
    set.delete(fn)
  }
}

// Clears the draft when it is still at revision: true when it was. Nothing
// changed it since, so every Terminal composer of the pane shows that very
// text, and each is told to empty its box.
export function clearShellDraft(paneId: string, revision: number): boolean {
  if (shellDraftRevision(paneId) !== revision) return false
  saveShellDraft(paneId, '')
  for (const fn of [...(draftCleared.get(keyOf(paneId)) ?? [])]) fn()
  return true
}

const EMPTY: ShellRun[] = []

// The pane's key: the machine open (none: this server's own), then the pane
function keyOf(paneId: string): string {
  const machine = currentMachine()
  return machine ? `${machine}/${paneId}` : paneId
}

export function shellRuns(paneId: string): ShellRun[] {
  return load()[keyOf(paneId)] ?? EMPTY
}

function setRuns(paneId: string, runs: ShellRun[]) {
  const all = load()
  const key = keyOf(paneId)
  if (runs.length) all[key] = runs
  else delete all[key]
  save()
  for (const l of listeners.get(key) ?? []) l()
}

export function subscribeShellRuns(paneId: string, listener: Listener) {
  const key = keyOf(paneId)
  let set = listeners.get(key)
  if (!set) {
    set = new Set()
    listeners.set(key, set)
  }
  set.add(listener)
  return () => {
    set.delete(listener)
  }
}

export function addShellRun(
  paneId: string,
  command: string,
  anchor: RunAnchor,
  at = Date.now(),
) {
  const runs = shellRuns(paneId)
  const id = (runs[runs.length - 1]?.id ?? 0) + 1
  // An earlier run still open is left as it was read
  const closed = runs.map((r) => (r.done ? r : { ...r, done: true }))
  const run: ShellRun = { id, command, at, ...anchor, output: '', done: false }
  setRuns(paneId, [...closed, run].slice(-MAX_RUNS))
  return run
}

// A command the simple mode typed: kept as a run already done, with no
// output (the pane's text shows it), so the pane keeps its Chat, Clear
// forgets it and a sign-out that clears the device drops it
export function recordSentCommand(
  paneId: string,
  command: string,
  at = Date.now(),
) {
  const runs = shellRuns(paneId)
  const id = (runs[runs.length - 1]?.id ?? 0) + 1
  const run: ShellRun = {
    id,
    command,
    at,
    prompt: '',
    before: [],
    output: '',
    done: true,
  }
  setRuns(paneId, [...runs, run].slice(-MAX_RUNS))
}

export function updateShellRun(
  paneId: string,
  id: number,
  change: Partial<Pick<ShellRun, 'output' | 'done' | 'lost' | 'stopped'>>,
) {
  const runs = shellRuns(paneId)
  const i = runs.findIndex((r) => r.id === id)
  if (i < 0) return
  const next = { ...runs[i], ...change }
  if (next.output.length > MAX_OUTPUT_CHARS) {
    next.output = next.output.slice(-MAX_OUTPUT_CHARS)
  }
  const old = runs[i]
  if (
    old.output === next.output &&
    old.done === next.done &&
    old.lost === next.lost &&
    old.stopped === next.stopped
  ) {
    return
  }
  setRuns(
    paneId,
    runs.map((r, j) => (j === i ? next : r)),
  )
}

// Times each pane's commands were cleared: a command typed before then is
// not kept after it
const clears = new Map<string, number>()

export function shellRunsClears(paneId: string): number {
  return clears.get(keyOf(paneId)) ?? 0
}

export function clearShellRuns(paneId: string) {
  clears.set(keyOf(paneId), shellRunsClears(paneId) + 1)
  setRuns(paneId, [])
}

// Signed out with "clear this device", here or in another tab: the
// commands and what they printed are forgotten. A plain sign-out keeps them
// for this tab.
// Changes each time the runs are forgotten: a command typed before then
// is not kept after it
let generation = 0

export function shellRunsGeneration(): number {
  return generation
}

function forget(cleared: boolean) {
  if (!cleared) return
  generation++
  cache = {}
  prompts = {}
  drafts = {}
  try {
    sessionStorage.removeItem(KEY)
    sessionStorage.removeItem(PROMPTS_KEY)
    sessionStorage.removeItem(DRAFTS_KEY)
  } catch {
    // Nothing kept
  }
  for (const set of listeners.values()) for (const l of set) l()
}

onSignedOutHere(forget)
onSignedOutElsewhere(forget)

// For tests: forget every run, and forget them again on sign-out
// (resetFilesPersist drops the listeners).
export function resetShellRunsForTest() {
  cache = null
  prompts = null
  drafts = null
  draftRevs.clear()
  draftCleared.clear()
  clears.clear()
  listeners.clear()
  onSignedOutHere(forget)
  onSignedOutElsewhere(forget)
}
