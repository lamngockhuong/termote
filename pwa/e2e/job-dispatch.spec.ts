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
    await expect(run).toContainText('Claude Code, mode Bypass permissions')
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

// Three jobs that wait on one another, and the server's part of what the sheet
// asks: a run changed waits for its approval again, and an approval takes all
// the jobs or none
function fakeChain(page: Page) {
  const now = new Date().toISOString()
  const one = (n: number, over: Record<string, unknown>) => ({
    id: `${n}`.repeat(16),
    title: `${TITLE} step ${n}`,
    state: 'todo',
    createdBy: 'pwa',
    prompt: `Do step ${n}`,
    live: {},
    run: { kind: 'claude', mode: 'plan', worktree: { branch: `step-${n}`, base: 'main' } },
    runView: {
      approved: false,
      digest: `d${n}`,
      checkCommands: ['make test'],
      checkTimeout: 15,
      checkSum: 'sum1',
    },
    created: now,
    updated: `${n}-1`,
    ...over,
  })
  const jobs: Record<string, any>[] = [
    one(1, {}),
    one(2, { after: ['1'.repeat(16)], waitsOn: ['1'.repeat(16)] }),
    one(3, { after: ['2'.repeat(16)], waitsOn: ['2'.repeat(16)] }),
  ]
  const approvals: any[] = []
  const changes: { id: string; body: any }[] = []
  // The next approval finds this job changed by somebody else
  const stale = { id: '' }
  return {
    jobs,
    approvals,
    changes,
    stale,
    install: () =>
      page.route(JOBS, async (route) => {
        const req = route.request()
        const path = new URL(req.url()).pathname
        const body = req.postData() ? JSON.parse(req.postData() as string) : undefined
        if (req.method() === 'GET') {
          return answer(route, {
            jobs,
            readOnly: false,
            serverNow: new Date().toISOString(),
            canGrant: true,
            jobFields: ['priority', 'after', 'workspace', 'afterCheck'],
          })
        }
        if (req.method() === 'POST' && path.endsWith('/jobs/runs/approve')) {
          approvals.push(body)
          const refused = body.jobs
            .filter((b: any) => {
              const j = jobs.find((x) => x.id === b.id)
              return b.id === stale.id || !j || b.updated !== j.updated || b.digest !== j.runView.digest
            })
            .map((b: any) => ({ id: b.id, code: 'run_changed' }))
          stale.id = ''
          if (refused.length > 0) {
            return answer(route, { code: 'runs_refused', error: 'refused', jobs: refused }, 409)
          }
          for (const j of jobs) {
            j.updated = `${j.updated}a`
            j.runView = { ...j.runView, approved: true }
          }
          return answer(route, { jobs })
        }
        const job = jobs.find((j) => path.endsWith(`/jobs/${j.id}`))
        if (req.method() === 'PATCH' && job) {
          changes.push({ id: job.id, body })
          if (body.updated !== job.updated) {
            return answer(route, { code: 'job_conflict', error: 'changed', job }, 409)
          }
          job.updated = `${job.updated}p`
          if (body.state) job.state = body.state
          if (body.run) {
            const { branch, base, ...rest } = body.run
            job.run = { ...rest, worktree: { branch, base } }
            job.runView = { ...job.runView, approved: false, digest: `${job.runView.digest}x` }
          }
          return answer(route, { job })
        }
        return answer(route, { code: 'unknown', error: 'not in this test' }, 500)
      }),
  }
}

test.describe('a chain of jobs, answered here', () => {
  const step = (n: number) => `${TITLE} step ${n}`
  const openSheet = async (page: Page) => {
    await page
      .getByRole('region', { name: 'Plan' })
      .getByRole('article', { name: step(2) })
      .getByRole('button', { name: step(2) })
      .click()
    const panel = page
      .getByRole('complementary', { name: step(2) })
      .or(page.getByRole('dialog', { name: step(2) }))
    await panel.getByRole('button', { name: /^Approve the chain/ }).click()
    const sheet = page.getByRole('dialog', { name: 'Approve the chain' })
    await expect(sheet.getByTestId('job-chain-item')).toHaveCount(3)
    return sheet
  }

  test('is set to go on once checked, then approved in one request', async ({ page }) => {
    const chain = fakeChain(page)
    await chain.install()
    await openPlan(page)
    const sheet = await openSheet(page)
    await expect(sheet.getByTestId('job-chain-item').first()).toContainText('Do step 1')
    const toggle = sheet.getByRole('switch', { name: 'Go on once the check passes' })
    await expect(toggle).not.toBeChecked()
    await toggle.click()
    await expect(toggle).toBeChecked()
    expect(chain.changes.map((c) => [c.id[0], c.body.run.check, c.body.run.afterCheck])).toEqual([
      ['1', true, undefined],
      ['2', true, true],
      ['3', true, true],
    ])
    await expect(sheet.getByTestId('job-run-check')).toHaveText(/make test/)
    await expect(sheet).toContainText('with nobody watching')
    await sheet
      .getByRole('button', { name: 'Approve 3 jobs (3 with looser permissions or check commands)' })
      .click()
    await expect(sheet.getByRole('status')).toHaveText('Every job here is approved or has started')
    // Escape closes the sheet alone, wherever the focus went meanwhile
    await page.keyboard.press('Escape')
    await expect(sheet).toHaveCount(0)
    await expect(page.getByRole('region', { name: 'Plan' })).toBeVisible()
    expect(chain.approvals).toHaveLength(1)
    expect(chain.approvals[0].jobs.map((j: any) => [j.id[0], j.digest, j.shown, j.checkSum, j.after])).toEqual([
      ['1', 'd1x', ['check'], 'sum1', undefined],
      ['2', 'd2x', ['check', 'afterCheck'], 'sum1', ['1'.repeat(16)]],
      ['3', 'd3x', ['check', 'afterCheck'], 'sum1', ['2'.repeat(16)]],
    ])
  })

  test('approves none when one job changed meanwhile', async ({ page }) => {
    const chain = fakeChain(page)
    await chain.install()
    await openPlan(page)
    const sheet = await openSheet(page)
    chain.stale.id = '2'.repeat(16)
    await sheet.getByRole('button', { name: /^Approve 3 jobs/ }).click()
    await expect(sheet.getByRole('alert')).toContainText('No job was approved')
    await expect(sheet.getByTestId('job-chain-item').nth(1)).toContainText('The job changed since you read it')
    await expect(sheet.getByText('Waits for your approval')).toHaveCount(3)
    await expect(sheet.getByText(/^Approved\./)).toHaveCount(0)
    expect(chain.approvals).toHaveLength(1)
  })

  test('asks to read a chain again when it changed while the sheet was open', async ({ page }) => {
    const chain = fakeChain(page)
    await chain.install()
    await openPlan(page)
    const sheet = await openSheet(page)
    Object.assign(chain.jobs[2], { prompt: 'Do something else', updated: '3-2' })
    // The jobs are read again with the overview, every few seconds
    await expect(sheet.getByRole('alert')).toContainText('The chain changed while you were reading it', {
      timeout: 20_000,
    })
    const approve = sheet.getByRole('button', { name: /^Approve 3 jobs/ })
    await expect(approve).toBeDisabled()
    await sheet.getByRole('button', { name: 'I have read it' }).click()
    await expect(approve).toBeEnabled()
    expect(chain.approvals).toHaveLength(0)
  })

  test('tells the checked jobs apart, and lets the next ones go on', async ({ page }) => {
    const chain = fakeChain(page)
    const [one, two, three] = chain.jobs
    Object.assign(one, { state: 'review', check: { state: 'passed', head: 'a'.repeat(40) } })
    Object.assign(two, { state: 'review', check: { state: 'failed', error: 'check_failed' }, waitsOn: [] })
    three.run = { ...three.run, check: true, afterCheck: true }
    three.runView = { ...three.runView, approved: true }
    three.autoWaits = [{ job: two.id, reason: 'check_failed' }]
    await chain.install()
    await openPlan(page)
    const card = (n: number) => page.getByRole('region', { name: 'Plan' }).getByRole('article', { name: step(n) })
    await expect(card(1).getByTestId('job-check-mark')).toHaveText('Check passed')
    await expect(card(2).getByTestId('job-check-mark')).toHaveText('Check did not pass')
    await expect(card(3).getByTestId('job-chain-wait')).toContainText('did not pass')
    await card(2).getByRole('button', { name: step(2) }).click()
    await page.getByRole('button', { name: 'Let the next jobs go on' }).click()
    const ask = page.getByRole('dialog', { name: 'Let the next jobs go on?' })
    await expect(ask).toContainText(step(3))
    await ask.getByRole('button', { name: 'Let the next jobs go on' }).click()
    await expect(card(2)).toHaveCount(0)
    expect(chain.changes).toEqual([{ id: two.id, body: { state: 'done', updated: '2-1' } }])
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
