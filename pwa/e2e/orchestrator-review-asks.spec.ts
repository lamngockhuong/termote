import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import http from 'node:http'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// A review ask against a real server: the stand-in Claude Code
// (tests/fixtures/fake-claude.sh) in a tmux window is the agent of a job
// whose worktree is a linked git worktree of a throwaway repository, open in
// a tmux session of its own. The spec makes the job and the review over the
// server's local socket (<TERMOTE_E2E_STATE>/termote/run/<port>.sock), as
// termote agents does; the user reads the files and answers in the PWA. Only
// a native server opens that socket, so it runs only with TERMOTE_E2E_ASKS=1,
// as orchestrator-asks.spec.ts does. That server runs without sign-in, so no
// browser of it answers a review: the spec checks the refusal, and the
// answers themselves, with the paths refused (out of the worktree, a
// secret), are the Go and unit tests'.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'
const stateDir = process.env.TERMOTE_E2E_STATE
const fakeClaude = path.resolve(import.meta.dirname, '../../tests/fixtures/fake-claude.sh')
const tag = `${Date.now()}`
const branch = `e2e-review-${tag}`
const groupName = `e2e-review-${tag}`

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })
const git = (cwd: string, ...args: string[]) =>
  execFileSync('git', ['-C', cwd, '-c', 'user.name=e2e', '-c', 'user.email=e2e@example.invalid', ...args], {
    encoding: 'utf-8',
  })

function transcriptText(dir: string): string {
  let out = ''
  for (const e of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (e.isFile() && e.name.endsWith('.jsonl')) {
      out += readFileSync(path.join(e.parentPath, e.name), 'utf-8')
    }
  }
  return out
}

interface SocketReply {
  status: number
  body: {
    ask?: { id: string }
    job?: { id: string }
    asks?: { id: string; state: string; note?: string; delivery?: string }[]
    code?: string
  }
}

function overSocket(port: string, route: string, body?: unknown, method?: string): Promise<SocketReply> {
  const data = body === undefined ? '' : JSON.stringify(body)
  return new Promise((resolve, reject) => {
    const req = http.request(
      {
        socketPath: path.join(stateDir as string, 'termote', 'run', `${port}.sock`),
        path: route,
        method: method ?? (body === undefined ? 'GET' : 'POST'),
        headers: { Host: 'termote.local-socket', 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) },
      },
      (res) => {
        let text = ''
        res.setEncoding('utf-8')
        res.on('data', (c) => {
          text += c
        })
        res.on('end', () => resolve({ status: res.statusCode ?? 0, body: text ? JSON.parse(text) : {} }))
      },
    )
    req.on('error', reject)
    req.end(data)
  })
}

const waiting = (page: Page) => page.getByRole('region', { name: 'Waiting on you' })

async function openPlan(page: Page) {
  await page.goto('/#/overview')
  await expect(page.getByRole('region', { name: 'Agents' })).toBeVisible({ timeout: 15000 })
  await page.getByRole('tab', { name: /^Plan/ }).click()
}

test.describe('review asks', () => {
  test.skip(
    process.env.TERMOTE_E2E_ASKS !== '1' || !socket || !stateDir || process.platform !== 'linux',
    'needs TERMOTE_E2E_ASKS=1, TMUX_SOCKET and TERMOTE_E2E_STATE of a native server under test (Linux, tmux)',
  )
  test.describe.configure({ mode: 'serial' })

  let port = ''
  let windowId = ''
  let pane = ''
  let claudeDir = ''
  let cwd = ''
  let repo = ''
  let tree = ''
  let jobId = ''
  const asked: string[] = []

  async function review(files: string[], text?: string): Promise<string> {
    const reply = await overSocket(port, '/api/mux/asks', { pane, job: jobId, review: files, ...(text ? { text } : {}) })
    expect(reply.status, JSON.stringify(reply.body)).toBe(201)
    const id = reply.body.ask?.id as string
    asked.push(id)
    return id
  }

  test.beforeAll(async ({ playwright }, testInfo) => {
    test.setTimeout(60_000)
    port = new URL(testInfo.project.use.baseURL as string).port
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    expect((await api.get('/api/mux/snapshot')).ok()).toBe(true)
    // A repository with a linked worktree holding the files to review
    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-review-repo-'))
    git(repo, 'init', '-q', '-b', 'main')
    writeFileSync(path.join(repo, 'README.md'), '# repo\n')
    git(repo, 'add', '.')
    git(repo, 'commit', '-q', '-m', 'init')
    tree = path.join(mkdtempSync(path.join(tmpdir(), 'termote-e2e-review-tree-')), 'wt')
    git(repo, 'worktree', 'add', '-q', '-b', branch, tree)
    mkdirSync(path.join(tree, 'docs'))
    writeFileSync(path.join(tree, 'docs', 'plan.md'), `# Plan ${tag}\n\n- parse the input\n`)
    writeFileSync(path.join(tree, 'notes.txt'), `plain notes ${tag}\n`)
    // The repository's workspace: a tmux session working in it
    tmux('new-session', '-d', '-s', groupName, '-c', repo)
    let source = ''
    await expect(async () => {
      const snap = await (await api.get('/api/mux/snapshot')).json()
      source = snap.groups.find((g: { name: string }) => g.name === groupName)?.id ?? ''
      expect(source).not.toBe('')
    }).toPass({ timeout: 15_000 })
    await api.dispose()
    // The job's agent
    claudeDir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-claude-'))
    cwd = tree
    windowId = tmux(
      'new-window', '-d', '-P', '-F', '#{window_id}', '-t', `${tmuxSession}:`, '-n', `fake-review-${tag}`, '-c', cwd,
      'env', `CLAUDE_CONFIG_DIR=${claudeDir}`, 'bash', fakeClaude,
    ).trim()
    tmux('select-window', '-t', windowId)
    pane = tmux('display-message', '-p', '-t', windowId, '#{pane_id}').trim()
    let reply: SocketReply = { status: 0, body: {} }
    await expect(async () => {
      reply = await overSocket(port, '/api/mux/jobs', {
        title: `Parser ${tag}`,
        pane,
        worktree: { source, branch },
      })
      expect(reply.body.code).not.toBe('job_no_agent')
    }).toPass({ timeout: 20_000 })
    expect(reply.status, JSON.stringify(reply.body)).toBe(201)
    jobId = reply.body.job?.id as string
  })

  test.afterAll(async () => {
    for (const id of asked) {
      await overSocket(port, `/api/mux/asks/${id}/close`, { pane }).catch(() => undefined)
    }
    if (jobId) {
      await overSocket(port, `/api/mux/jobs/${jobId}`, { state: 'abandoned' }, 'PATCH').catch(() => undefined)
    }
    for (const target of [windowId, `=${groupName}`]) {
      try {
        if (target) tmux(target === windowId ? 'kill-window' : 'kill-session', '-t', target)
      } catch {
        // Already gone
      }
    }
    for (const dir of [claudeDir, repo, tree && path.dirname(tree)]) {
      if (dir) rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
    }
  })

  test('the user reads the files read only; only a signed-in browser answers', async ({ page }) => {
    test.setTimeout(60_000)
    const id = await review(['docs/plan.md', 'notes.txt'], `Check the plan ${tag}`)
    await openPlan(page)
    const card = waiting(page).getByRole('article', { name: id })
    await expect(card).toContainText(`Check the plan ${tag}`)
    const files = card.getByRole('list', { name: `Files to review for ${id}` })
    await files.getByRole('button', { name: 'docs/plan.md' }).click()
    const viewer = card.getByTestId('review-ask-file')
    // Markdown, rendered, nothing to edit
    await expect(viewer.getByRole('heading', { name: `Plan ${tag}` })).toBeVisible()
    await expect(viewer.getByRole('textbox')).toHaveCount(0)
    await files.getByRole('button', { name: 'notes.txt' }).click()
    await expect(viewer).toContainText(`plain notes ${tag}`)
    // The server under test runs without sign-in: no browser of it answers
    await expect(card).toContainText('Only a browser signed in to Termote answers a review')
    await expect(card.getByRole('button', { name: 'Approve' })).toHaveCount(0)
  })

  test('the server refuses an answer from anything but a signed-in browser', async ({ page }) => {
    test.setTimeout(60_000)
    const id = await review(['notes.txt'])
    // The PWA told it may answer: the server still refuses
    await page.route(/\/api\/mux\/asks\?/, async (route) => {
      const res = await route.fetch()
      await route.fulfill({ response: res, json: { ...(await res.json()), canReview: true } })
    })
    await openPlan(page)
    const card = waiting(page).getByRole('article', { name: id })
    await card.getByRole('button', { name: 'Approve' }).click()
    await expect(card.getByRole('alert')).toHaveText('Only you answer a review, signed in from a browser')
    await expect(card).toBeVisible()
    // Nor does the agent close it for the user, over the local socket
    const closed = await overSocket(port, `/api/mux/asks/${id}/close`, { pane, answer: 'approved' })
    expect(closed).toMatchObject({ status: 403, body: { code: 'review_ask_user_only' } })
    expect(transcriptText(claudeDir)).not.toContain(`${id} answered`)
  })

  test('an open review holds its job back', async ({ page }) => {
    const jobs = await overSocket(port, '/api/mux/jobs')
    const j = (jobs.body as { jobs?: { id: string; openAsks?: string[] }[] }).jobs?.find((x) => x.id === jobId)
    expect(j?.openAsks?.length).toBeGreaterThan(0)
    await openPlan(page)
    await expect(page.getByTestId('job-asks').filter({ hasText: 'Waits on you' }).first()).toBeVisible()
  })
})
