// Finding in the text of a preview (a Markdown file, code, a Word
// document): where each match starts and ends, in the order of the text.
// Runs on the main thread for a small text and no regex, else in
// text-find-worker.ts (hooks/use-text-find.ts picks).
import { MAX_FIND } from './csv-find'

export interface TextFindOptions {
  query: string
  matchCase: boolean
  regex: boolean
}

const SPECIAL = /[.*+?^${}()|[\]\\]/g

// What to find, as a global regex: null for no query, 'invalid' for a regex
// that does not compile
export function compileTextFind(
  opts: TextFindOptions,
): RegExp | 'invalid' | null {
  const { query, matchCase, regex } = opts
  if (!query) return null
  // m: ^ and $ are a line's start and end, as in an editor
  const flags = matchCase ? 'gmu' : 'gimu'
  try {
    return new RegExp(regex ? query : query.replace(SPECIAL, '\\$&'), flags)
  } catch {
    return 'invalid'
  }
}

// The matches of re in text, as pairs [start, end) of UTF-16 offsets. An
// empty match is not one (a* matches between every two characters). At most
// max + 1 pairs: one more tells there are more.
export function findRanges(
  text: string,
  re: RegExp,
  max = MAX_FIND,
): Int32Array {
  const out: number[] = []
  re.lastIndex = 0
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const start = m.index
    const end = start + m[0].length
    if (end === start) {
      // Past the character here, whole (a surrogate pair is one)
      const code = text.codePointAt(start) ?? 0
      re.lastIndex = start + (code > 0xffff ? 2 : 1)
      if (re.lastIndex > text.length) break
      continue
    }
    out.push(start, end)
    if (out.length > 2 * max) break
  }
  return Int32Array.from(out)
}

// The index of the first match that ends after offset; their count when none
// does. Keeps the place in the text when the matches are found again.
export function rangeFrom(ranges: Int32Array, offset: number) {
  let lo = 0
  let hi = ranges.length >> 1
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (ranges[2 * mid + 1] <= offset) lo = mid + 1
    else hi = mid
  }
  return lo
}
