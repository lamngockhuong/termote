// Shell commands run from the Chat view of a pane with no agent: each one is
// typed into that pane through the server (panes/{id}/keys), as a person
// types it, and its output is read back from the pane's text
// (panes/{id}/text), the screen and history its terminal shows. Nothing
// here talks to an agent or its API.

import { currentMachine } from './api-base'
import { onSignedOutElsewhere, onSignedOutHere } from './files-persist'

export interface ShellRun {
  id: number
  command: string
  // When it was typed (ms, this device's clock)
  at: number
  // What it printed so far, without the line that echoed it or the prompt
  // it came back to
  output: string
  // Back at the shell's prompt
  done: boolean
  // Its echo line was not found in the text read (the screen was cleared,
  // or the history read is too short): the output is the screen's end
  lost?: boolean
}

// What a command printed, found in the pane's text: everything after the
// last line that echoed it (a prompt, then the command), up to the prompt
// the shell came back to. A prompt ends it only once the pane shows its
// shell again (shellIdle): a program's own last line may read as a prompt
// does, even the same one (printf '$ \n'; sleep 30).
export interface CommandOutput {
  found: boolean
  output: string
  done: boolean
}

// Prompts end in one of these, then a space (bash, zsh, sh, fish, PowerShell)
const PROMPT_END = /[$#%>❯›»]\s*$/

export function commandOutput(
  text: string,
  command: string,
  shellIdle = false,
): CommandOutput {
  const lines = text.split('\n')
  const commandLines = command.trim().split('\n')
  const last = commandLines[commandLines.length - 1].trim()
  if (!last) return { found: false, output: '', done: false }
  for (let i = lines.length - 1; i >= 0; i--) {
    const line = lines[i].trimEnd()
    if (!line.endsWith(last)) continue
    const prompt = line.slice(0, line.length - last.length)
    // The echo line: a prompt, then the command
    if (!PROMPT_END.test(prompt)) continue
    const rest = lines.slice(i + 1)
    const end = rest.length ? rest[rest.length - 1].trimEnd() : ''
    const done = rest.length > 0 && isPromptLine(end, prompt, shellIdle)
    const body = done ? rest.slice(0, -1) : rest
    return { found: true, output: trimBlankEdges(body).join('\n'), done }
  }
  return { found: false, output: '', done: false }
}

// A line the shell shows when it waits for a command, while the pane shows
// its shell: the same prompt as the echo line's, nothing typed after it, or
// another prompt (a cd changed its folder)
function isPromptLine(
  line: string,
  prompt: string,
  shellIdle: boolean,
): boolean {
  if (!shellIdle) return false
  return (
    line === prompt.trimEnd() || (PROMPT_END.test(line) && line.length <= 200)
  )
}

// The pane seems to wait at an empty prompt: its last line that is not
// blank ends in a prompt's mark and holds no other one, so text typed after
// the prompt that ends in a mark too ("$ echo $", "$ echo >") is not taken
// for one, nor a continuation prompt (">"). A heuristic: a prompt of
// another shape, or one with a mark inside it, is not seen as one, and the
// command is then not typed.
export function atEmptyPrompt(text: string): boolean {
  const lines = trimBlankEdges(text.split('\n'))
  const end = (lines[lines.length - 1] ?? '').trimEnd()
  if (!PROMPT_END.test(end) || end.length > 200) return false
  return end.split(/[$#%>❯›»]/).length === 2 && end !== '>'
}

// The pane is named exactly, so the text read and the keys typed reach the
// same pane: on tmux only by its own id (%N). A tab id there stands for
// whichever pane of the window has the focus (a tmux that gave no pane id),
// which a focus change between the read and the typing could move.
export function exactPane(
  backend: string | undefined,
  paneId: string,
): boolean {
  return backend !== 'tmux' || /^%[0-9]+$/.test(paneId)
}

// The end of the pane's text when a command's echo is not in it: what the
// screen shows, without the prompt the shell waits at
export function screenTail(text: string): string {
  const lines = trimBlankEdges(text.split('\n'))
  const end = lines[lines.length - 1]
  if (end !== undefined && PROMPT_END.test(end.trimEnd())) lines.pop()
  return trimBlankEdges(lines).join('\n')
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

function load(): Record<string, ShellRun[]> {
  if (cache) return cache
  try {
    const raw = sessionStorage.getItem(KEY)
    const parsed = raw ? JSON.parse(raw) : {}
    cache = parsed && typeof parsed === 'object' ? parsed : {}
  } catch {
    cache = {}
  }
  return cache as Record<string, ShellRun[]>
}

function save() {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(cache))
  } catch {
    // Kept for this page only
  }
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

export function addShellRun(paneId: string, command: string, at = Date.now()) {
  const runs = shellRuns(paneId)
  const id = (runs[runs.length - 1]?.id ?? 0) + 1
  // An earlier run still open is left as it was read
  const closed = runs.map((r) => (r.done ? r : { ...r, done: true }))
  const run: ShellRun = { id, command, at, output: '', done: false }
  setRuns(paneId, [...closed, run].slice(-MAX_RUNS))
  return run
}

export function updateShellRun(
  paneId: string,
  id: number,
  change: Partial<Pick<ShellRun, 'output' | 'done' | 'lost'>>,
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
    old.lost === next.lost
  ) {
    return
  }
  setRuns(
    paneId,
    runs.map((r, j) => (j === i ? next : r)),
  )
}

export function clearShellRuns(paneId: string) {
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
  try {
    sessionStorage.removeItem(KEY)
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
  listeners.clear()
  onSignedOutHere(forget)
  onSignedOutElsewhere(forget)
}
