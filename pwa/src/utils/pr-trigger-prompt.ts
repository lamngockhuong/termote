// A pull request trigger's prompt: its variables, filled in by the server
// for each job (fillPRPrompt in server/pr_trigger_vars.go), with {{ and }}
// for a brace of their own. A name it does not know, or a lone brace, is
// refused by the server (pr_trigger_placeholder): the form says so first.

export const PR_VARS = [
  'pr',
  'head',
  'head7',
  'repo',
  'base',
  'author',
  'round',
  'url',
] as const

export type PRVar = (typeof PR_VARS)[number]

const isVar = (n: string): n is PRVar =>
  (PR_VARS as readonly string[]).includes(n)

// The prompt's parts in order: text, or a variable's name. null: a name it
// does not know or a lone brace.
function parts(prompt: string): (string | { name: PRVar })[] | null {
  const out: (string | { name: PRVar })[] = []
  let text = ''
  for (let i = 0; i < prompt.length; i++) {
    const c = prompt[i]
    if ((c === '{' || c === '}') && prompt[i + 1] === c) {
      text += c
      i++
    } else if (c === '{') {
      const end = prompt.indexOf('}', i + 1)
      if (end < 0) return null
      const name = prompt.slice(i + 1, end)
      if (!isVar(name)) return null
      out.push(text, { name })
      text = ''
      i = end
    } else if (c === '}') return null
    else text += c
  }
  out.push(text)
  return out
}

// The prompt is one the server takes
export function prPromptValid(prompt: string): boolean {
  return parts(prompt) !== null
}

// The prompt filled in with values; one it does not take is returned as it
// is
export function fillPRPrompt(
  prompt: string,
  values: Readonly<Record<PRVar, string>>,
): string {
  const p = parts(prompt)
  if (!p) return prompt
  return p.map((x) => (typeof x === 'string' ? x : values[x.name])).join('')
}

// Values of a pull request as an example, for the form's preview
export function samplePRValues(base: string): Record<PRVar, string> {
  const head = '3f9c2a1d8e7b6a5c4d3e2f1a0b9c8d7e6f5a4b3c'
  return {
    pr: '42',
    head,
    head7: head.slice(0, 7),
    repo: 'octo-org/app',
    base: base || 'main',
    author: 'octocat',
    round: '1',
    url: 'https://github.com/octo-org/app/pull/42',
  }
}

// The branch of a job's worktree, as the server names it: the trigger's
// branch, the pull request, the round and the start of the job's id
export function prJobBranch(branch: string, pr: number, round: number): string {
  return `${branch}-pr${pr}-r${round}-a1b2c3`
}
