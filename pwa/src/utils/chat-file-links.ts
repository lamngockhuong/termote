// The file paths an agent writes in the Chat view, as places in the pane's
// Files view: which inline code is a path (and the line it names), and the
// path under the pane's root a path the agent wrote is. No React: plain
// functions.

import {
  type LineMark,
  rangeEnd,
  splitLineSuffix,
  suffixPlace,
} from './file-position'

export interface FileRef {
  path: string
  // The first line named: ":12", ":12:5", ":12-20", ":12,40", "#L12"
  line?: number
  // The lines marked from there: a range (":12-20", "#L12-L20") or a list
  // (":176,183"); none for one line
  marks?: LineMark[]
}

// A drive ("C:/", "C:\") or a "/" at the start
const ABSOLUTE = /^(?:[A-Za-z]:)?[\\/]/
// Characters a path the agent means rarely holds, and code often does: a
// glob, a call, an assignment, a shell word
const NOT_A_PATH = /[\s*?<>|"'`$(){}[\],;=]/

function lineOf(s: string | undefined) {
  const n = s ? Number(s) : 0
  return n > 0 ? n : undefined
}

// The path inline code names, or null when it does not look like one.
// link: the text is a Markdown link's href, which is a path by being a link;
// inline code is one only when it names a file (its last part has a dot),
// says where it starts ("/" with a directory, "./", "../") or names a line.
// "and/or", "text/html", "owner/repo" or a slash command ("/clear") are not.
export function parseFileRef(text: string, link = false): FileRef | null {
  let s = text.trim()
  if (!s || s.length > 1024) return null
  // A scheme (a URL), except a Windows drive or a line ("Makefile:3");
  // another host without one
  if (
    /^[a-z][a-z\d+.-]*:(?!\d+(?:(?::\d+)?(?:-\d+)?|(?:-\d+)?(?:,\d+(?:-\d+)?)+)$)/i.test(
      s,
    ) &&
    !/^[A-Za-z]:[\\/]/.test(s)
  )
    return null
  if (s.startsWith('//') || s.startsWith('~')) return null
  let line: number | undefined
  let marks: LineMark[] | undefined
  const hash = s.indexOf('#')
  if (hash >= 0) {
    const m = s.slice(hash + 1).match(/^L(\d+)(?:-L?(\d+))?$/)
    line = lineOf(m?.[1])
    const to = line && rangeEnd(line, lineOf(m?.[2]))
    if (line && to) marks = [{ from: line, to }]
    s = s.slice(0, hash)
  }
  const at = splitLineSuffix(s)
  if (at) {
    const place = suffixPlace(at)
    if (!line && place) {
      line = place.line
      marks = place.marks
    }
    s = at.rest
  }
  // biome-ignore lint/suspicious/noControlCharactersInRegex: control characters are what it refuses
  if (!s || /[\0-\x1f]/.test(s)) return null
  if (!link) {
    if (NOT_A_PATH.test(s) || !/[A-Za-z_]/.test(s)) return null
    // A name alone ("menu.tsx:12") is a file by its extension; the Files
    // view finds where it is (followPathInFiles)
    if (!/[\\/]/.test(s)) return isFileName(s) ? ref(s, line, marks) : null
    const parts = s
      .replace(/^[A-Za-z]:/, '')
      .split(/[\\/]/)
      .filter(Boolean)
    const name = parts[parts.length - 1]
    const named = /.\.[^.]+$/.test(name) || /^\.[^.]/.test(name)
    // "/clear": one name under "/" is a command, not a file
    const deep = ABSOLUTE.test(s) && parts.length > 1
    if (!named && !deep && !/^\.\.?[\\/]/.test(s) && !line) return null
  }
  return ref(s, line, marks)
}

const ref = (path: string, line?: number, marks?: LineMark[]): FileRef => ({
  path,
  ...(line && { line }),
  ...(marks && { marks }),
})

// The extensions of the files an agent names alone: code, docs, config.
// Code it names the same way ("window.location", "os.Root") and hosts
// ("example.com") end otherwise.
const FILE_EXT =
  /^[\w@+-][\w.@+-]*\.(?:[cm]?[jt]sx?|go|mod|sum|mdx?|json[c5]?|ya?ml|toml|ini|conf|lock|css|scss|sass|less|html?|xml|svg|py|pyi|rs|rb|php|java|kts?|swift|c|h|cc|cpp|hpp|cs|fs|dart|lua|zig|ex|exs|sh|bash|zsh|fish|ps1|psm1|bat|cmd|sql|graphql|gql|proto|tf|nix|vue|svelte|astro|txt|csv|tsv)$/i

// Whether a name with no directory reads as a file (a bare "README.md")
export const isFileName = (name: string) => FILE_EXT.test(name)

// A Markdown link's href as a file, or null for a URL, another host or an
// anchor of the same message
export function fileRefFromHref(href: string | undefined): FileRef | null {
  if (!href || href.startsWith('#')) return null
  let s = href.replace(/\?[^#]*/, '')
  try {
    s = decodeURIComponent(s)
  } catch {
    return null
  }
  return parseFileRef(s, true)
}

export const isAbsolutePath = (path: string) => ABSOLUTE.test(path)

// path under root ("/"-separated, "" for the root itself), or null when it
// is elsewhere or steps out of it. A relative path is taken from the root.
// On Windows (a root with a drive) "\" and "/" are the same and case does
// not matter.
export function underRoot(path: string, root: string): string | null {
  const p = path.replace(/\\/g, '/')
  let rest = p
  if (isAbsolutePath(path)) {
    const r = root.replace(/\\/g, '/').replace(/\/+$/, '')
    if (!r) return null
    const windows = /^[A-Za-z]:/.test(r)
    const same = (a: string, b: string) =>
      windows ? a.toLowerCase() === b.toLowerCase() : a === b
    if (same(p, r)) return ''
    const head = p.slice(0, r.length + 1)
    if (!same(head, `${r}/`)) return null
    rest = p.slice(r.length + 1)
  }
  const parts: string[] = []
  for (const seg of rest.split('/')) {
    if (seg === '' || seg === '.') continue
    if (seg === '..') {
      if (parts.length === 0) return null
      parts.pop()
    } else {
      parts.push(seg)
    }
  }
  return parts.join('/')
}
