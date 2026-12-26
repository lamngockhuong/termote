// The name a tab nobody named shows: the title Claude Code or Codex gave the
// conversation in one of its panes. Display only: the backend keeps its own
// name, which a rename and every request still use. public/notify-sw.js has
// its own copy for a push (notify-sw.test.ts holds the two to the same names):
// change both.

import { agentLabel } from '../chat-agents'
import type { MuxPane, MuxTab } from '../hooks/use-mux-api'
import type { Session } from '../types/session'
import { agentTitle } from './page-title'

// Agents whose title names the conversation; the others' state a status.
const TITLED_AGENTS = ['claude', 'codex']

// Graphemes a name keeps, as the server's resumed tabs do.
export const AUTO_NAME_MAX = 32

const words = (s: string) =>
  s.toLowerCase().split(/\s+/).filter(Boolean).join(' ')

const basename = (dir: string) =>
  dir.replace(/[\\/]+$/, '').replace(/^.*[\\/]/, '')

// A title that names nothing: a path, a hostname or command (one ASCII
// word), a shell's user@host: title, the agent's own name or a command line
// starting with it, or the pane's folder.
function isName(title: string, agent: string, cwd?: string): boolean {
  if (!title) return false
  if (/^(\/|~(\/|$)|\.\.?\/|[A-Za-z]:[\\/])/.test(title)) return false
  if (/^[\x21-\x7e]+$/.test(title)) return false
  if (/^\S+@\S+:/.test(title)) return false
  const w = words(title)
  if (w === agent || w === words(agentLabel(agent))) return false
  if (w.startsWith(`${agent} `)) return false
  const folder = cwd ? words(basename(cwd)) : ''
  return !folder || w !== folder
}

// The pane's conversation title, or undefined. Codex may add the folder
// after " | ": only the part before it is the conversation's.
function paneAutoName(pane: MuxPane): string | undefined {
  const agent = pane.agent?.name
  if (!agent || !TITLED_AGENTS.includes(agent)) return undefined
  let title = agentTitle({ hasAgent: true, title: pane.title }) ?? ''
  if (agent === 'codex') title = title.split(' | ')[0].trim()
  title = title.replace(/\s+/g, ' ')
  return isName(title, agent, pane.process?.cwd) ? title : undefined
}

function graphemes(s: string): string[] {
  if (typeof Intl.Segmenter === 'function') {
    const seg = new Intl.Segmenter(undefined, { granularity: 'grapheme' })
    return Array.from(seg.segment(s), (g) => g.segment)
  }
  return Array.from(s)
}

// The name cut to AUTO_NAME_MAX graphemes with an ellipsis, at a space when
// one is past the middle.
export function shortenAutoName(name: string): string {
  const g = graphemes(name)
  if (g.length <= AUTO_NAME_MAX) return name
  let cut = g.slice(0, AUTO_NAME_MAX - 1)
  const space = cut.lastIndexOf(' ')
  if (space > cut.length / 2) cut = cut.slice(0, space)
  return `${cut.join('').trimEnd()}…`
}

// The name a tab shows instead of its backend's, when its backend still
// names it itself and a pane's agent titled its conversation: the active
// pane's first.
export function autoTabName(tab: MuxTab): string | undefined {
  if (!tab.autoNamed) return undefined
  const panes = [...tab.panes].sort(
    (a, b) => Number(b.active) - Number(a.active),
  )
  for (const pane of panes) {
    const name = paneAutoName(pane)
    if (name) return shortenAutoName(name)
  }
  return undefined
}

// What a tab is called wherever its name is shown; a rename and every request
// use session.name.
export const tabName = (session: Pick<Session, 'name' | 'autoName'>) =>
  session.autoName ?? session.name
