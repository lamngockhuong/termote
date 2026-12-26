import { EDIT_TOOLS } from '../hooks/use-agent-transcript'
import type { TranscriptPart } from '../hooks/use-mux-api'
import { type DiffRow, diffLines, parseUnifiedDiff } from './line-diff'

// What a tool call's card shows (chat-tool-card.tsx), and so what find
// searches of one (chat-find.ts)

// A skill Claude Code ran (its Skill tool): never folded into a run, as
// it decides how the turn goes on, so the reader sees it and can stop a
// wrong one. Its name in a chip; what it was asked to do opens under it.
export function isSkillCall(p: TranscriptPart) {
  return p.kind === 'tool' && p.tool === 'Skill' && !p.orphan && !!p.input
}

export function isEditCall(part: TranscriptPart) {
  return !part.orphan && EDIT_TOOLS.has(part.tool ?? '')
}

// The rows of an edit: from the replacements the server sent, else from a
// unified diff in the result (a Codex file change). null: no edit, or its
// lines are not known.
export function editHunks(part: TranscriptPart): DiffRow[][] | null {
  if (!isEditCall(part)) return null
  const edits = part.detail?.edits
  if (edits?.length) {
    return edits.map((e) => diffLines(e.old ?? '', e.new ?? ''))
  }
  if (part.result && !part.isError && !part.detail?.hidden) {
    const rows = parseUnifiedDiff(part.result)
    return rows.length ? [rows] : null
  }
  return null
}

// The output a card shows. An edit's result only repeats the file; shown
// when the edit failed. Answers shown by their questions say what the
// result says.
export function toolOutput(part: TranscriptPart, hunks: DiffRow[][] | null) {
  const answered = part.detail?.questions?.length && part.answers?.length
  return !hunks && (!isEditCall(part) || part.isError) && !answered
    ? part.result
    : undefined
}

export const hunkText = (hunks: DiffRow[][]) =>
  hunks.map((rows) => rows.map((r) => r.text).join('\n')).join('\n')

function readTexts(part: TranscriptPart) {
  const d = part.detail
  if (isSkillCall(part))
    return [part.input, d?.description, part.isError && part.result]
  const hunks = editHunks(part)
  return [
    d?.description,
    // The input is the start of the command, or of the first question
    d?.command ?? (d?.questions?.length ? undefined : part.input),
    ...(d?.questions ?? []).flatMap((q) => [
      q.header,
      q.question,
      ...(q.options ?? []).flatMap((o) => [o.label, o.description]),
    ]),
    ...(part.answers ?? []).map((a) => a.answer),
    hunks && hunkText(hunks),
    toolOutput(part, hunks),
  ]
}

// The texts of a call's card, each searched alone. Kept by part: a poll
// leaves those it does not change as they are.
const texts = new WeakMap<TranscriptPart, string[]>()

export function toolTexts(part: TranscriptPart): string[] {
  let out = texts.get(part)
  if (!out) {
    out = readTexts(part).filter((text): text is string => !!text)
    texts.set(part, out)
  }
  return out
}
