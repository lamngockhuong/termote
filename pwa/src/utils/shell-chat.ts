// Shell commands run from the Chat view of a pane with no agent: each one is
// typed into the pane's own terminal, as a person types it, and its output
// is read back from the pane's text (panes/{id}/text), the screen and
// history the terminal shows. Nothing here talks to an agent or its API.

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
// the shell came back to. The same prompt again ends it; another one (a cd
// changed its folder) only once the pane shows its shell again (shellIdle),
// since a program's own last line may end as a prompt does.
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

// A line the shell shows when it waits for a command: the same prompt as
// the echo line's, nothing typed after it, or another prompt while the pane
// shows its shell
function isPromptLine(
  line: string,
  prompt: string,
  shellIdle: boolean,
): boolean {
  if (line === prompt.trimEnd()) return true
  return shellIdle && PROMPT_END.test(line) && line.length <= 200
}

function trimBlankEdges(lines: string[]): string[] {
  let a = 0
  let b = lines.length
  while (a < b && lines[a].trim() === '') a++
  while (b > a && lines[b - 1].trim() === '') b--
  return lines.slice(a, b)
}

// The runs of each pane, kept for this tab of the browser (sessionStorage):
// switching views or panes keeps them, a new browser tab starts empty.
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

export function shellRuns(paneId: string): ShellRun[] {
  return load()[paneId] ?? EMPTY
}

function setRuns(paneId: string, runs: ShellRun[]) {
  const all = load()
  if (runs.length) all[paneId] = runs
  else delete all[paneId]
  save()
  for (const l of listeners.get(paneId) ?? []) l()
}

export function subscribeShellRuns(paneId: string, listener: Listener) {
  let set = listeners.get(paneId)
  if (!set) {
    set = new Set()
    listeners.set(paneId, set)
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

export function resetShellRunsForTest() {
  cache = null
  listeners.clear()
}
