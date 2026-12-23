import type {
  SetupDefaults,
  SetupField,
  SetupRunRef,
  WorktreeSetupConfig,
  WorktreeSetupView,
} from '../hooks/use-mux-api'

// The server's limits on a worktree setup (server/worktree_setup_store.go)
export const SETUP_LIMITS = {
  copy: 100,
  symlink: 20,
  commands: 20,
  // Bytes, of a command and of a copied or linked path
  command: 4096,
  item: 1024,
  // Minutes
  setupTimeout: 60,
  teardownTimeout: 30,
  checkTimeout: 60,
} as const

// The longest run of spaces a command may hold (the server's maxSetupSpaces)
export const SETUP_MAX_SPACES = 8

// The lists of commands, and the timeouts, in the form's order
export type SetupCommandField = 'setup' | 'teardown' | 'check'
export const SETUP_TIMEOUT_FIELDS = [
  'setupTimeout',
  'teardownTimeout',
  'checkTimeout',
] as const satisfies readonly SetupField[]
export type SetupTimeoutField = (typeof SETUP_TIMEOUT_FIELDS)[number]

// Why an item cannot be saved, as the form tells it (worktree.check.*)
export type SetupCheck =
  | 'empty'
  | 'tooLong'
  | 'hidden'
  | 'badChar'
  | 'absolute'
  | 'emptyPart'
  | 'outside'
  | 'git'
  | 'oneLine'
  | 'spaces'
  | 'twice'
  | 'tooMany'
  | 'range'
  | 'overlap'

export interface SetupCheckProblem {
  field: SetupField
  // The item's index, -1 for the field as a whole
  index: number
  reason: SetupCheck
}

// Control and format characters, which show nothing or make text read as
// something it is not (U+202E, U+200B), and the variation selectors past
// U+E0100; the zero-width joiner and non-joiner stay (hiddenRune in
// server/template_store.go)
function hiddenChar(c: string): boolean {
  const cp = Number(c.codePointAt(0))
  if (cp === 0x200c || cp === 0x200d) return false
  return (cp >= 0xe0100 && cp <= 0xe01ef) || /[\p{Cc}\p{Cf}]/u.test(c)
}

const hasHidden = (s: string) => Array.from(s).some(hiddenChar)
const bytes = (s: string) => new TextEncoder().encode(s).length

// Why p cannot be a copied or linked item, '' when it can: a relative path
// with / between its parts, none empty, ., .. or .git, no \ or :, no control
// or hidden character. The server checks again and decides.
export function setupItemCheck(p: string): SetupCheck | '' {
  if (p === '') return 'empty'
  if (bytes(p) > SETUP_LIMITS.item) return 'tooLong'
  if (hasHidden(p)) return 'hidden'
  if (/[\\:]/.test(p)) return 'badChar'
  if (p.startsWith('/')) return 'absolute'
  for (const part of p.split('/')) {
    if (part === '' || part === '.') return 'emptyPart'
    if (part === '..') return 'outside'
    if (part.toLowerCase() === '.git') return 'git'
  }
  return ''
}

// Why s cannot be a command, '' when it can: one line, no control or hidden
// character, at most 4096 bytes once trimmed
export function setupCommandCheck(s: string): SetupCheck | '' {
  const t = s.trim()
  if (t === '') return 'empty'
  if (bytes(t) > SETUP_LIMITS.command) return 'tooLong'
  if (/[\r\n]/.test(s)) return 'oneLine'
  if (hasHidden(s)) return 'hidden'
  // A space other than the plain one, or a long run of plain ones, could
  // push the rest of a command out of sight: the server refuses both.
  if (/[^\S ]/.test(s) || t.includes(' '.repeat(SETUP_MAX_SPACES + 1)))
    return 'spaces'
  return ''
}

const inside = (p: string, q: string) => p === q || p.startsWith(`${q}/`)

// What the server would refuse in c, found early so the form can say so
// before saving. Names are compared as typed: the server also ignores case
// where the platform does.
export function checkWorktreeSetup(
  c: WorktreeSetupConfig,
): SetupCheckProblem[] {
  const out: SetupCheckProblem[] = []
  const add = (field: SetupField, index: number, reason: SetupCheck) =>
    out.push({ field, index, reason })
  const paths = (field: 'copy' | 'symlink', most: number) => {
    const list = c[field]
    if (list.length > most) {
      add(field, -1, 'tooMany')
      return
    }
    const seen = new Set<string>()
    list.forEach((p, i) => {
      const reason = setupItemCheck(p)
      if (reason) add(field, i, reason)
      else if (seen.has(p)) add(field, i, 'twice')
      seen.add(p)
    })
  }
  const commands = (field: SetupCommandField) => {
    const list = c[field] ?? []
    if (list.length > SETUP_LIMITS.commands) {
      add(field, -1, 'tooMany')
      return
    }
    list.forEach((s, i) => {
      const reason = setupCommandCheck(s)
      if (reason) add(field, i, reason)
    })
  }
  paths('copy', SETUP_LIMITS.copy)
  paths('symlink', SETUP_LIMITS.symlink)
  commands('setup')
  commands('teardown')
  commands('check')
  const minutes = (field: SetupTimeoutField) => {
    const v = c[field]
    if (v === undefined) return
    if (!Number.isInteger(v) || v < 1 || v > SETUP_LIMITS[field])
      add(field, -1, 'range')
  }
  minutes('setupTimeout')
  minutes('teardownTimeout')
  minutes('checkTimeout')
  // A link inside a copied or linked item, or one holding it, would write
  // into what the other made
  const all = [...c.copy, ...c.symlink]
  c.symlink.forEach((p, i) => {
    if (setupItemCheck(p)) return
    const clash = all.some(
      (q, j) =>
        j !== c.copy.length + i &&
        !setupItemCheck(q) &&
        (inside(p, q) || inside(q, p)),
    )
    if (clash) add('symlink', i, 'overlap')
  })
  return out
}

// A command that installs packages into node_modules: pnpm, npm or bun
// install (i, ci, add), yarn with nothing, flags, install or add after it
const INSTALL_COMMAND =
  /(?:^|[\s;&|(])(?:(?:pnpm|npm|bun)\s+(?:install|i|ci|add)|yarn\s+(?:install|add)|yarn(?=\s+-|\s*(?:$|[;&|)])))(?=$|[\s;&|)])/

// The linked items a setup command is known to write into: a node_modules
// folder, while a command installs packages. Through the link the install
// changes the main checkout's own, so the form says so (it never blocks).
export function linksWrittenBySetup(
  c: Pick<WorktreeSetupConfig, 'symlink' | 'setup'>,
): string[] {
  if (!c.setup.some((s) => INSTALL_COMMAND.test(s))) return []
  return c.symlink.filter((p) => p.split('/').at(-1) === 'node_modules')
}

// The milliseconds a repository's teardown may add to a remove: its
// timeout when it has teardown commands, else none
export function teardownMs(entry: WorktreeSetupView | null): number {
  if (!entry || entry.teardown.length === 0) return 0
  return entry.teardownTimeout * 60_000
}

// The longest a teardown may take: what to allow when it cannot be read
export const MAX_TEARDOWN_MS = SETUP_LIMITS.teardownTimeout * 60_000

// A run that has not ended
export const runRunning = (run: SetupRunRef | undefined) =>
  run?.state === 'running'

// The fields compared as lists in a before-and-after table, in order
export const SETUP_LIST_FIELDS = [
  'copy',
  'symlink',
  'setup',
  'teardown',
  'check',
] as const satisfies readonly SetupField[]

export type SetupListField = (typeof SETUP_LIST_FIELDS)[number]

// One line of a list's before-and-after: kept, added or removed. Lines are
// matched in order (a longest common subsequence), so a moved command shows
// as removed where it was and added where it is now.
export interface SetupDiffLine {
  text: string
  change: 'same' | 'added' | 'removed'
}

export function diffSetupList(
  before: readonly string[],
  after: readonly string[],
): SetupDiffLine[] {
  const n = before.length
  const m = after.length
  // lcs[i][j]: the longest common run of before[i:] and after[j:]
  const lcs = Array.from({ length: n + 1 }, () => new Array<number>(m + 1))
  for (let i = n; i >= 0; i--) {
    for (let j = m; j >= 0; j--) {
      lcs[i][j] =
        i === n || j === m
          ? 0
          : before[i] === after[j]
            ? lcs[i + 1][j + 1] + 1
            : Math.max(lcs[i + 1][j], lcs[i][j + 1])
    }
  }
  const out: SetupDiffLine[] = []
  let i = 0
  let j = 0
  while (i < n || j < m) {
    if (i < n && j < m && before[i] === after[j]) {
      out.push({ text: before[i], change: 'same' })
      i++
      j++
    } else if (j < m && (i === n || lcs[i][j + 1] >= lcs[i + 1][j])) {
      out.push({ text: after[j], change: 'added' })
      j++
    } else {
      out.push({ text: before[i], change: 'removed' })
      i++
    }
  }
  return out
}

// An empty setup, with the default timeouts; a check only for a server that
// keeps one
export function emptySetup(defaults: SetupDefaults): WorktreeSetupConfig {
  return {
    copy: [],
    symlink: [],
    setup: [],
    teardown: [],
    setupTimeout: defaults.setupTimeout,
    teardownTimeout: defaults.teardownTimeout,
    ...(defaults.checkTimeout !== undefined && {
      check: [],
      checkTimeout: defaults.checkTimeout,
    }),
  }
}

// c without its updated, as a PUT sends it: no check when the server sent
// none, since it would drop one unseen
export function setupConfigOf(c: WorktreeSetupConfig): WorktreeSetupConfig {
  return {
    copy: [...c.copy],
    symlink: [...c.symlink],
    setup: [...c.setup],
    teardown: [...c.teardown],
    setupTimeout: c.setupTimeout,
    teardownTimeout: c.teardownTimeout,
    ...(c.check && { check: [...c.check], checkTimeout: c.checkTimeout }),
  }
}
