import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Page, test, watchViolations } from './fixtures'
import { makeCode, pairStranger } from './pairing'

// Finish and clean up, in a job's details, against the real server and the
// stand-in Claude Code (tests/fixtures/fake-claude.sh) in a tmux tab: the
// tab closes and the job in review is done. Only a browser signed in to the
// server may do it, so this runs against CI's server with sign-in
// (TERMOTE_E2E_AUTH=1), from a paired full device. A worktree a job made
// needs an agent Termote started: the Go tests remove one.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'
const fakeClaude = path.resolve(import.meta.dirname, '../../tests/fixtures/fake-claude.sh')
const tag = `${Date.now()}`
const TITLE = `e2e cleanup ${tag}`
const TAB = `cleanup-${tag}`
const DEVICE = `e2e-cleanup-${tag}`
const JSON_TYPE = { 'Content-Type': 'application/json' }

const tmux = (...args: string[]) => execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })
const windows = () => tmux('list-windows', '-a', '-F', '#{window_name}').split('\n')

test.describe('a job cleaned up by the user', () => {
  test.skip(
    process.env.TERMOTE_E2E_AUTH !== '1' || !socket || process.platform !== 'linux',
    'needs a server with sign-in (TERMOTE_E2E_AUTH=1) and TMUX_SOCKET (Linux)',
  )

  let dir = ''

  test.beforeAll(() => {
    dir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-cleanup-'))
    tmux(
      'new-window', '-d', '-t', `${tmuxSession}:`, '-n', TAB, '-c', dir,
      'env', `CLAUDE_CONFIG_DIR=${dir}`, 'bash', fakeClaude,
    )
    // Wide enough for the message on one line
    tmux('resize-window', '-t', `${tmuxSession}:${TAB}`, '-x', '200', '-y', '40')
  })

  test.afterAll(async ({ playwright }, testInfo) => {
    if (windows().includes(TAB)) tmux('kill-window', '-t', `${tmuxSession}:${TAB}`)
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    const { jobs } = await (await api.get('/api/mux/jobs?all=1')).json()
    for (const j of jobs ?? []) {
      if (j.title !== TITLE) continue
      await api.delete(`/api/mux/jobs/${j.id}?updated=${encodeURIComponent(j.updated)}`, { headers: JSON_TYPE })
    }
    const { devices } = await (await api.get('/api/mux/devices')).json()
    for (const d of devices ?? []) {
      if (d.name === DEVICE) await api.delete(`/api/mux/devices/${d.id}`, { headers: JSON_TYPE })
    }
    await api.dispose()
    rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
  })

  test('closes the tab it names, over an answer nobody read, and is done', async ({ browser, baseURL, request }) => {
    test.setTimeout(120_000)
    const pane = tmux('display-message', '-p', '-t', `${tmuxSession}:${TAB}`, '#{pane_id}').trim()
    let job: { id: string; updated: string } | undefined
    // The server sees the stand-in's session a moment after it starts
    await expect(async () => {
      const res = await request.post('/api/mux/jobs', { data: { title: TITLE, pane } })
      expect(res.status()).toBe(201)
      job = (await res.json()).job
    }).toPass({ timeout: 20_000 })
    tmux('send-keys', '-t', pane, '-l', `done ${tag}`)
    tmux('send-keys', '-t', pane, 'Enter')
    const listed = async () => {
      const { jobs } = await (await request.get('/api/mux/jobs?all=1')).json()
      return jobs.find((j: { id: string }) => j.id === job?.id)
    }
    await expect.poll(async () => (await listed())?.live.unread, { timeout: 30_000 }).toBe(true)
    const res = await request.patch(`/api/mux/jobs/${job?.id}`, {
      data: { state: 'review', updated: (await listed()).updated },
    })
    expect(res.status()).toBe(200)

    // The password sent with each request (Basic) is no signed-in browser
    const refused = await request.post(`/api/mux/jobs/${job?.id}/finish/user`, {
      data: { updated: (await listed()).updated, close: true, readTs: '' },
    })
    expect(refused.status()).toBe(403)
    expect((await refused.json()).code).toBe('finish_user_pwa_only')

    const violations: string[][] = []
    let page: Page | undefined
    try {
      page = await pairStranger(browser, baseURL, (await makeCode(request, 'full', DEVICE)).code, async (p) => {
        violations.push(await watchViolations(p))
        // No release check (GitHub)
        await p.addInitScript(() =>
          localStorage.setItem(
            'termote-update-check',
            JSON.stringify({ version: '1.0.0', url: '', checkedAt: Date.now() }),
          ),
        )
      })
      await page.goto('/#/overview')
      await expect(page.getByRole('region', { name: 'Agents', exact: true })).toBeVisible({ timeout: 15_000 })
      await page.getByRole('tab', { name: /^Plan/ }).click()
      const card = page.getByRole('region', { name: 'Plan' }).getByRole('article', { name: TITLE })
      await card.getByRole('button', { name: TITLE }).click()
      const panel = page
        .getByRole('complementary', { name: TITLE })
        .or(page.getByRole('dialog', { name: TITLE }))
      await panel.getByRole('button', { name: 'Finish and clean up' }).click()
      const dialog = page.getByRole('dialog', { name: 'Finish and clean up this job?' })
      await expect(dialog).toContainText(`Closes the tab ${TAB}`)
      await expect(dialog).toContainText("has not read the agent's last answer")
      await expect(dialog).not.toContainText('worktree')
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      expect(windows()).toContain(TAB)

      await panel.getByRole('button', { name: 'Finish and clean up' }).click()
      await dialog.getByRole('button', { name: 'Finish and clean up' }).click()
      await expect(panel.getByText('The job was cleaned up')).toBeVisible({ timeout: 30_000 })
      expect(windows()).not.toContain(TAB)
      expect((await listed()).state).toBe('done')
    } finally {
      await page?.context().close()
    }
    expect(violations.flat()).toEqual([])
  })
})
