import { describe, expect, it } from 'vitest'
import type { JobPR } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  botSuggestions,
  CI_WORST_TONE,
  CI_WORST_WORDS,
  ciErrorWords,
  ciFailKey,
  ciSetNumbers,
  parsePRNumber,
  prChecksTone,
  prChecksWords,
  prReviewCounts,
  prStateWords,
  reviewKey,
  reviewKeyGains,
  sameLogin,
  validLogin,
} from './job-ci'

const pr = (over: Partial<JobPR>): JobPR => ({
  number: 1,
  repo: 'github.com/o/r',
  state: 'open',
  ...over,
})

describe('job-ci', () => {
  it('names and colours every worst state', () => {
    const t = tFor('en')
    for (const w of ['fail', 'pending', 'open', 'draft', 'merged'] as const) {
      expect(t(CI_WORST_WORDS[w])).not.toBe(CI_WORST_WORDS[w])
      expect(CI_WORST_TONE[w]).toMatch(/text-/)
    }
    expect(CI_WORST_TONE.fail).toContain('danger')
  })

  it('reads a failed read and a pull request', () => {
    expect(ciErrorWords('ci_gh_auth')).toBe('errors.ci_gh_auth')
    expect(ciErrorWords('something_new')).toBe('errors.ci_failed')
    expect(prStateWords(pr({ state: 'merged' }))).toBe('jobs.ci.state.merged')
    expect(prStateWords(pr({ state: 'closed' }))).toBe('jobs.ci.state.closed')
    expect(prStateWords(pr({ draft: true }))).toBe('jobs.ci.state.draft')
    expect(prStateWords(pr({}))).toBe('jobs.ci.state.open')
    expect(prChecksWords(pr({ checks: 'fail' }))).toBe('jobs.ci.checks.fail')
    expect(prChecksWords(pr({ state: 'merged', checks: 'fail' }))).toBe(
      undefined,
    )
    expect(prChecksTone(pr({ checks: 'fail' }))).toBe('text-danger')
    expect(prChecksTone(pr({ checks: 'pending' }))).toBe('text-warning')
    expect(prChecksTone(pr({ checks: 'pass' }))).toBe('text-success')
    expect(prChecksTone(pr({ checks: 'none' }))).toBe('text-fg-muted')
    expect(prChecksTone(pr({}))).toBe('text-fg-muted')
    expect(prChecksTone(pr({ state: 'closed', checks: 'pass' }))).toBe(
      'text-fg-muted',
    )
  })

  it('keys the failing set as the server does, foreign ones as asked', () => {
    expect(
      ciFailKey([
        pr({ number: 15, checks: 'fail', head: 'b' }),
        pr({ number: 12, checks: 'fail', head: 'a' }),
        pr({ number: 9, checks: 'pass', head: 'c' }),
        pr({ number: 7, checks: 'fail', head: 'd', foreign: true }),
      ]),
    ).toBe('fail:12@a,15@b,7@d')
    expect(
      ciFailKey(
        [
          pr({ number: 12, checks: 'fail', head: 'a' }),
          pr({ number: 7, checks: 'fail', head: 'd', foreign: true }),
        ],
        false,
      ),
    ).toBe('fail:12@a')
    expect(ciFailKey([pr({ checks: 'pass' })])).toBe('')
    expect(ciSetNumbers('12@abc,15@def', 'en')).toBe('#12, #15')
    expect(ciSetNumbers('fail:3@x', 'en')).toBe('#3')
  })

  it('reads a typed pull request number', () => {
    expect(parsePRNumber(' #42 ')).toBe(42)
    expect(parsePRNumber('7')).toBe(7)
    for (const bad of ['', '0', '-1', '1.5', 'x', '12345678901', '#'])
      expect(parsePRNumber(bad)).toBe(null)
  })
})

describe('reviews', () => {
  const prs: JobPR[] = [
    {
      number: 15,
      repo: 'github.com/o/r',
      state: 'open',
      reviews: [
        {
          id: 'c',
          state: 'commented',
          trusted: false,
          author: 'Copilot-Pull-Request-Reviewer',
        },
      ],
    },
    {
      number: 12,
      repo: 'github.com/o/r',
      state: 'open',
      reviews: [
        { id: 'b', state: 'commented', trusted: true, author: 'x' },
        { id: 'a', state: 'commented', trusted: false, author: 'r[bot]' },
        { id: 'd', state: 'commented', trusted: false, author: 'R' },
        { id: 'e', state: 'commented', trusted: false, author: 'someone' },
      ],
    },
    {
      number: 9,
      repo: 'github.com/o/r',
      state: 'merged',
      reviews: [{ id: 'm', state: 'commented', trusted: true, author: 'x' }],
    },
    {
      number: 8,
      repo: 'github.com/o/r',
      state: 'open',
      foreign: true,
      reviews: [{ id: 'f', state: 'commented', trusted: true, author: 'x' }],
    },
  ]

  it('keys the reviews of the open pull requests whose head is the job’s, as the server', () => {
    expect(reviewKey(prs)).toBe('review:12@a,12@b,12@d,12@e,15@c')
    expect(reviewKey(prs.slice(2, 3))).toBe('')
    expect(reviewKeyGains('review:12@a', '')).toBe(true)
    expect(reviewKeyGains('review:12@a', 'review:12@a,12@b')).toBe(false)
    expect(reviewKeyGains('review:12@a,15@c', 'review:12@a')).toBe(true)
    expect(reviewKeyGains('', 'review:12@a')).toBe(false)
  })

  it('compares logins as the server, any case, with or without [bot]', () => {
    expect(sameLogin('coderabbitai', 'CodeRabbitAI[bot]')).toBe(true)
    expect(sameLogin('a[bot]', 'a')).toBe(true)
    expect(sameLogin('a', 'b[bot]')).toBe(false)
    expect(
      prReviewCounts(
        {
          number: 1,
          repo: 'github.com/o/r',
          state: 'open',
          reviews: [
            { id: 'a', state: 'commented', trusted: false, author: 'r[bot]' },
          ],
        },
        ['r'],
      ),
    ).toEqual({ count: 1, counted: 1 })
  })

  it('counts the trusted reviews and those of the picked bots, any case', () => {
    expect(prReviewCounts(prs[1], [])).toEqual({ count: 4, counted: 1 })
    expect(prReviewCounts(prs[1], ['R[bot]'])).toEqual({
      count: 4,
      counted: 3,
    })
    expect(prReviewCounts({ ...prs[1], reviews: undefined }, [])).toEqual({
      count: 0,
      counted: 0,
    })
  })

  it('suggests the review apps seen, each once, never a person', () => {
    expect(botSuggestions(prs)).toEqual([
      'Copilot-Pull-Request-Reviewer',
      'r[bot]',
    ])
  })

  it('offers the review apps gh names without [bot], never an unknown bare login', () => {
    const review = (id: string, author: string, trusted = false) => ({
      id,
      state: 'commented' as const,
      trusted,
      author,
    })
    expect(
      botSuggestions([
        // A pull request gh gave no reviews for
        { number: 2, repo: 'github.com/o/r', state: 'open' },
        {
          number: 3,
          repo: 'github.com/o/r',
          state: 'open',
          reviews: [
            review('a', 'coderabbitai'),
            review('b', 'coderabbitai[bot]'),
            review('c', 'gemini-code-assist'),
            review('d', 'someone'),
            review('e', 'sourcery-ai', true),
          ],
        },
      ]),
    ).toEqual(['coderabbitai', 'gemini-code-assist'])
  })

  it('takes a GitHub login as the server does', () => {
    for (const ok of ['alice', 'a-b', 'coderabbitai[bot]', 'a'.repeat(39)])
      expect(validLogin(ok)).toBe(true)
    for (const bad of ['', 'a b', 'a[bot]x', 'a'.repeat(40), 'a_b', 'é'])
      expect(validLogin(bad)).toBe(false)
  })
})
