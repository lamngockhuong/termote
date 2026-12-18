import type { Page, Route } from '@playwright/test'
import { expect, test } from './fixtures'

// A job's run and Settings → Automation in the PWA. Approving needs a
// browser signed in with the password (canGrant), which CI's server does not
// have, and starting an agent needs the dispatcher's own rounds, so this
// spec answers /api/mux/jobs and /api/mux/dispatch itself; what the server
// checks and does is in the Go tests (job_run_test.go, job_dispatch*_test.go).

const tag = `${Date.now()}`
const TITLE = `e2e run ${tag}`
const JOBS = /\/api\/mux\/jobs(?:[/?]|$)/
const DISPATCH = /\/api\/mux\/dispatch(?:\?|$)/

const answer = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

function fakeLedger(page: Page) {
  const now = new Date().toISOString()
  const job: Record<string, unknown> = {
    id: '0123456789abcdef',
    title: TITLE,
    state: 'todo',
    createdBy: 'pwa',
    prompt: 'Fix the docs\n!rm -rf ~\nthen run the tests',
    live: {},
    run: { kind: 'claude', mode: 'bypass', worktree: { branch: 'fix-docs', base: 'main' } },
    runView: { approved: false, digest: 'd1', loosens: true },
    created: now,
    updated: 'u1',
  }
  const sent: { method: string; path: string; body: unknown }[] = []
  return {
    job,
    sent,
    install: () =>
      page.route(JOBS, async (route) => {
        const req = route.request()
        const path = new URL(req.url()).pathname
        const body = req.postData() ? JSON.parse(req.postData() as string) : undefined
        sent.push({ method: req.method(), path, body })
        if (req.method() === 'GET') {
          return answer(route, {
            jobs: [job],
            readOnly: false,
            serverNow: new Date().toISOString(),
            canGrant: true,
            jobFields: ['priority', 'after', 'workspace'],
          })
        }
        if (req.method() === 'POST' && path.endsWith('/run/approve')) {
          if (body.digest !== 'd1') {
            return answer(route, { code: 'run_changed', error: 'changed' }, 409)
          }
          job.updated = 'u2'
          job.run = {
            ...(job.run as object),
            approval: { by: 'password', at: new Date().toISOString(), digest: 'd1' },
          }
          job.runView = { approved: true, digest: 'd1', loosens: true }
          return answer(route, { job })
        }
        if (req.method() === 'POST' && path.endsWith('/run/retry')) {
          job.updated = 'u3'
          job.dispatch = {}
          return answer(route, { job })
        }
        return answer(route, { code: 'unknown', error: 'not in this test' }, 500)
      }),
  }
}

async function openPlan(page: Page) {
  await page.goto('/#/overview')
  await expect(page.getByRole('region', { name: 'Agents' })).toBeVisible({ timeout: 15000 })
  await page.getByRole('tab', { name: /^Plan/ }).click()
}

async function details(page: Page) {
  const panel = page
    .getByRole('complementary', { name: TITLE })
    .or(page.getByRole('dialog', { name: TITLE }))
  await page
    .getByRole('region', { name: 'Plan' })
    .getByRole('article', { name: TITLE })
    .getByRole('button', { name: TITLE })
    .click()
  await expect(panel).toBeVisible()
  return panel
}

test.describe("a job's run, answered here", () => {
  test('shows what an approval covers, then approves it', async ({ page }) => {
    const ledger = fakeLedger(page)
    await ledger.install()
    await openPlan(page)
    const run = (await details(page)).getByRole('region', { name: 'Run on its own' })
    await expect(run).toContainText('Claude Code, mode bypass')
    await expect(run).toContainText('fix-docs')
    await expect(run.getByRole('status')).toHaveText('Waits for your approval')
    // The bypass warning and the line an agent may run as a shell command
    await expect(run).toContainText('A worktree is no boundary')
    await expect(run).toContainText('1 line starts with "!"')
    await run.getByRole('button', { name: 'Approve' }).click()
    await expect(run.getByRole('status')).toContainText('Approved', { timeout: 10000 })
    await expect(run.getByRole('button', { name: 'Approve' })).toHaveCount(0)
    expect(ledger.sent.find((s) => s.method === 'POST')).toEqual({
      method: 'POST',
      path: '/api/mux/jobs/0123456789abcdef/run/approve',
      body: { updated: 'u1', digest: 'd1' },
    })
  })

  test('offers Try again after Termote gave up', async ({ page }) => {
    const ledger = fakeLedger(page)
    ledger.job.runView = { approved: true, digest: 'd1' }
    ledger.job.dispatch = { failed: true, fails: 3, error: 'start' }
    await ledger.install()
    await openPlan(page)
    const run = (await details(page)).getByRole('region', { name: 'Run on its own' })
    await expect(run.getByRole('status')).toContainText('Termote stopped after 3 failed starts')
    await run.getByRole('button', { name: 'Try again' }).click()
    await expect(run.getByRole('button', { name: 'Try again' })).toHaveCount(0, { timeout: 10000 })
    expect(ledger.sent.some((s) => s.path.endsWith('/run/retry'))).toBe(true)
  })
})

test.describe('Settings → Automation, answered here', () => {
  test('says why the gate waits, and turns Automation on', async ({ page }) => {
    const settings = { enabled: false, maxWorking: 2, cpuPercent: 70, memPercent: 80, planPercent: 90 }
    const saved: unknown[] = []
    await page.route(DISPATCH, async (route) => {
      const req = route.request()
      if (req.method() === 'PUT') {
        const body = JSON.parse(req.postData() as string)
        saved.push(body)
        Object.assign(settings, body)
        return answer(route, {
          settings,
          gate: { enabled: true, open: false, reason: 'unmeasured', working: 0 },
          canGrant: true,
        })
      }
      return answer(route, {
        settings,
        gate: { enabled: false, open: false, reason: 'off', working: 0 },
        canGrant: true,
      })
    })
    await page.goto('/')
    await page.getByRole('button', { name: 'More' }).click()
    await page.getByRole('menuitem', { name: 'Settings' }).click()
    const dialog = page.getByRole('dialog', { name: 'Settings' })
    await dialog
      .getByRole('navigation', { name: 'Settings groups' })
      .getByRole('button', { name: 'Automation' })
      .click()
    const status = dialog.getByRole('status').filter({ hasText: /no job starts/ })
    await expect(status).toHaveText('Off: no job starts on its own')
    await dialog.getByRole('switch', { name: 'Start approved jobs on their own' }).click()
    await expect(status).toHaveText("The gate cannot measure the machine's load: no job starts")
    expect(saved).toEqual([{ ...settings, enabled: true }])
  })
})
