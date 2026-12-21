import { describe, expect, it } from 'vitest'
import {
  fillPRPrompt,
  PR_VARS,
  prJobBranch,
  prPromptValid,
  samplePRValues,
} from './pr-trigger-prompt'

describe('pull request trigger prompts', () => {
  const values = samplePRValues('dev')

  it('fills in every variable, a doubled brace as one', () => {
    expect(fillPRPrompt(PR_VARS.map((v) => `{${v}}`).join(' '), values)).toBe(
      `42 ${values.head} 3f9c2a1 octo-org/app dev octocat 1 https://github.com/octo-org/app/pull/42`,
    )
    expect(fillPRPrompt('{{pr}} }} {{', values)).toBe('{pr} } {')
    expect(samplePRValues('').base).toBe('main')
  })

  it('takes what the server takes, and returns one it refuses as it is', () => {
    for (const ok of ['', 'plain', '{pr}{url}', '{{', '}}', '{{title}}'])
      expect(prPromptValid(ok)).toBe(true)
    for (const bad of ['{', '}', '{title}', '{ pr }', '{pr', 'a}b', '{}'])
      expect(prPromptValid(bad)).toBe(false)
    expect(fillPRPrompt('Review {title}', values)).toBe('Review {title}')
  })

  it("names a job's branch as the server does", () => {
    expect(prJobBranch('review', 7, 2)).toBe('review-pr7-r2-a1b2c3')
  })
})
