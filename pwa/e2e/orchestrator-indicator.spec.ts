import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import http from 'node:http'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// The orchestrator's mark against a real server: the stand-in Claude Code
// (tests/fixtures/fake-claude.sh) in a split tmux window of the server under
// test makes a job and asks a question over the server's local socket, as
// termote agents does, naming its own pane. The compact sidebar's Agents and
// the pane strip then mark that pane, and its tab in the tab strip; the
// mark opens the Plan filtered to it, as the chip on the job's card does. Only a native server (a saved config) opens that socket, so the spec
// runs only with TERMOTE_E2E_ASKS=1, as orchestrator-asks.spec.ts does: CI
// sets it in the machines job, against that job's native server.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'
const stateDir = process.env.TERMOTE_E2E_STATE
const fakeClaude = path.resolve(import.meta.dirname, '../../tests/fixtures/fake-claude.sh')
const tag = `${Date.now()}`
const windowName = `fake-lead-${tag}`

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })

interface SocketReply {
  status: number
  body: { ask?: { id: string }; job?: { id: string }; code?: string }
}

// A request over the server's local socket, as termote agents makes it.
function overSocket(port: string, method: string, route: string, body?: unknown): Promise<SocketReply> {
  const data = body === undefined ? '' : JSON.stringify(body)
  return new Promise((resolve, reject) => {
    const req = http.request(
      {
        socketPath: path.join(stateDir as string, 'termote', 'run', `${port}.sock`),
        path: route,
        method,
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

const agentsList = (page: Page) => page.getByRole('region', { name: 'Running agents' })
// The orchestrator's row in the sidebar's Agents, by its window's name
const leadRow = (page: Page) => agentsList(page).getByRole('listitem').filter({ hasText: windowName })
const strip = (page: Page) => page.getByRole('group', { name: 'Panes' })
const MARK = /^Orchestrator: 1 job · 1 question waiting\. Show its jobs in the Plan$/

test.describe('orchestrator mark', () => {
  test.skip(
    process.env.TERMOTE_E2E_ASKS !== '1' || !socket || !stateDir || process.platform !== 'linux',
    'needs TERMOTE_E2E_ASKS=1, TMUX_SOCKET and TERMOTE_E2E_STATE of a native server under test (Linux, tmux)',
  )
  test.use({ viewport: { width: 1280, height: 800 } })

  let port = ''
  let windowId = ''
  let pane = ''
  let claudeDir = ''
  let cwd = ''
  let jobId = ''
  let askId = ''
  const jobTitle = `Split the parser ${tag}`

  test.beforeAll(async ({ playwright }, testInfo) => {
    port = new URL(testInfo.project.use.baseURL as string).port
    // The first snapshot also makes the server's tmux session
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    expect((await api.get('/api/mux/snapshot')).ok()).toBe(true)
    await api.dispose()
    claudeDir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-claude-'))
    cwd = mkdtempSync(path.join(tmpdir(), 'termote-e2e-cwd-'))
    windowId = tmux(
      'new-window', '-d', '-P', '-F', '#{window_id}', '-t', `${tmuxSession}:`, '-n', windowName, '-c', cwd,
      'env', `CLAUDE_CONFIG_DIR=${claudeDir}`, 'bash', fakeClaude,
    ).trim()
    pane = tmux('display-message', '-p', '-t', windowId, '#{pane_id}').trim()
    // A second pane: the pane strip shows for a split tab only
    tmux('split-window', '-d', '-t', pane, '-c', cwd, 'bash')
    tmux('select-window', '-t', windowId)
  })

  test.afterAll(async () => {
    if (askId) await overSocket(port, 'POST', `/api/mux/asks/${askId}/close`, { pane }).catch(() => undefined)
    if (jobId) {
      await overSocket(port, 'PATCH', `/api/mux/jobs/${jobId}`, { state: 'abandoned' }).catch(() => undefined)
      await overSocket(port, 'DELETE', `/api/mux/jobs/${jobId}`).catch(() => undefined)
    }
    try {
      if (windowId) tmux('kill-window', '-t', windowId)
    } catch {
      // Already gone
    }
    for (const dir of [claudeDir, cwd]) {
      if (dir) rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
    }
  })

  test('marks the pane that owns a job and a question, and opens the Plan on it', async ({ page }) => {
    test.setTimeout(120_000)
    const made = await overSocket(port, 'POST', '/api/mux/jobs', { title: jobTitle, createdBy: pane })
    expect(made.status).toBe(201)
    jobId = made.body.job?.id as string
    // The server sees the stand-in's agent a few seconds after it starts
    let reply: SocketReply = { status: 0, body: {} }
    await expect(async () => {
      reply = await overSocket(port, 'POST', '/api/mux/asks', { pane, text: `Keep the old parser? ${tag}`, job: jobId })
      expect(reply.body.code).not.toBe('job_no_agent')
    }).toPass({ timeout: 20_000 })
    expect(reply.status).toBe(201)
    askId = reply.body.ask?.id as string

    await page.addInitScript(() => {
      if (sessionStorage.getItem('e2e-opened')) return
      sessionStorage.setItem('e2e-opened', '1')
      localStorage.clear()
      localStorage.setItem('termote-settings', JSON.stringify({ sidebarLayout: 'compact' }))
    })
    await page.goto('/')
    await expect(leadRow(page)).toBeVisible({ timeout: 15_000 })
    // The row opens the pane; its mark is a button of its own
    await leadRow(page).getByRole('button', { name: new RegExp(windowName) }).click()
    const sideMark = leadRow(page).getByTestId('orchestrator-icon')
    await expect(sideMark).toHaveAccessibleName(MARK, { timeout: 20_000 })
    await expect(sideMark).toHaveAttribute('title', 'Orchestrator: 1 job · 1 question waiting')
    const stripMark = strip(page).getByTestId('orchestrator-icon')
    await expect(stripMark).toHaveCount(1)
    await expect(stripMark).toHaveAccessibleName(MARK)
    // Its tab in the tab strip: a quiet mark, its summary in the tooltip
    const tab = page.getByRole('tab', { name: new RegExp(windowName) })
    const tabMark = tab.getByTestId('tab-orchestrator-mark')
    await expect(tabMark).toHaveAttribute('title', 'Orchestrator: 1 job · 1 question waiting')

    // The Plan, that orchestrator's only
    await sideMark.click()
    await expect(page.getByRole('tab', { name: /^Plan/ })).toHaveAttribute('aria-selected', 'true')
    const chip = page.getByTestId('plan-owner-chip')
    await expect(chip).toContainText('Orchestrator:')
    const cards = page.getByTestId('job-card')
    await expect(cards).toHaveCount(1)
    await expect(cards.first()).toHaveAccessibleName(jobTitle)
    // The card names its orchestrator in a chip, a button beside the card's
    const ownerChip = cards.first().getByTestId('job-owner-chip')
    await expect(ownerChip).toHaveAccessibleName(/^Assigned by .+\. Show its jobs in the Plan$/)
    const waiting = page.getByRole('region', { name: 'Waiting on you' })
    await expect(waiting.getByRole('article')).toHaveCount(1)
    await expect(waiting.getByRole('article', { name: askId })).toBeVisible()
    // Cleared: every job again; the card's chip filters to it once more,
    // without opening the job's details
    await chip.getByRole('button', { name: 'Show every orchestrator' }).click()
    await expect(chip).toHaveCount(0)
    const card = page.getByRole('article', { name: jobTitle })
    await card.getByTestId('job-owner-chip').click()
    await expect(chip).toContainText('Orchestrator:')
    await expect(cards).toHaveCount(1)
    await expect(card.getByRole('button', { name: jobTitle })).toHaveAttribute('aria-pressed', 'false')
    await chip.getByRole('button', { name: 'Show every orchestrator' }).click()
    await expect(chip).toHaveCount(0)

    // The job finished and the question closed: the mark goes at the next
    // read of the jobs (every 15 s with the overview closed)
    await page.goBack()
    await expect(leadRow(page)).toBeVisible()
    expect((await overSocket(port, 'PATCH', `/api/mux/jobs/${jobId}`, { state: 'done' })).status).toBe(200)
    expect((await overSocket(port, 'POST', `/api/mux/asks/${askId}/close`, { pane })).status).toBe(200)
    askId = ''
    await expect(leadRow(page).getByTestId('orchestrator-icon')).toHaveCount(0, { timeout: 25_000 })
    await expect(strip(page).getByTestId('orchestrator-icon')).toHaveCount(0)
    await expect(page.getByTestId('tab-orchestrator-mark')).toHaveCount(0)
  })
})
