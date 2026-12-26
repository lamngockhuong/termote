import { execFileSync } from 'node:child_process'
import { mkdirSync, rmSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import type { APIRequestContext } from '@playwright/test'
import { expect, type Page, test } from './fixtures'
import { Gates, openHostSheet } from './gate'
import { deviceId, makeCode, pairStranger } from './pairing'

// Machines: this server reaching another Termote over its bridge. The
// e2e-machines CI job starts a second, native server (a saved config, its
// own HOME and XDG dirs, tmux on its own socket) and this one with
// TERMOTE_E2E_MACHINE_BRIDGE naming that server's bridge socket, so no sshd
// is needed: the ssh argv is checked by the Go tests. Without
// TERMOTE_E2E_MACHINE=1 the spec skips. TERMOTE_E2E_MACHINE_HOME is the
// machine's HOME: what a terminal or the Files view there shows proves the
// page works on that machine, not on this one.
const enabled = process.env.TERMOTE_E2E_MACHINE === '1'
const machineHome = process.env.TERMOTE_E2E_MACHINE_HOME ?? ''
const LABEL = 'Remote box'
const user = process.env.TERMOTE_USER || 'admin'
const pass = process.env.TERMOTE_PASS ?? ''
// The machine's own address (no sign-in there): reading its ledger directly
// proves a change through Machines landed on it, not on this server.
const machineURL = process.env.TERMOTE_E2E_MACHINE_URL ?? ''
// The machine's own XDG_STATE_HOME, where its heavy commands queue
const machineState = process.env.TERMOTE_E2E_MACHINE_STATE ?? ''
const SAME = { 'Sec-Fetch-Site': 'same-origin' }
// A change is sent as JSON, a DELETE too
const JSON_HEADERS = { ...SAME, 'Content-Type': 'application/json' }

test.skip(!enabled || !path.isAbsolute(machineHome), 'needs TERMOTE_E2E_MACHINE=1 and TERMOTE_E2E_MACHINE_HOME')

const rows = (page: Page) => page.locator('[data-testid="terminal-view"] .xterm-rows')

// Signs the page in on the server's sign-in form (Basic credentials reach
// the API, not the page).
async function signIn(page: Page) {
  await page.goto('/login')
  await page.getByLabel('Username').fill(user)
  await page.getByLabel('Password').fill(pass)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
}

// Opens the machine from the sidebar and waits for its terminal; a paired
// device (signed: false) is signed in already.
async function openMachine(page: Page, signed = false) {
  if (!signed) await signIn(page)
  else await page.goto('/')
  const machines = page.getByRole('region', { name: 'Machines' })
  await expect(machines.getByRole('img', { name: 'Online' })).toBeVisible({ timeout: 20000 })
  await machines.getByRole('button', { name: new RegExp(`^${LABEL}`) }).click()
  await expect(page).toHaveURL(/\?machine=[0-9a-f]{16}/)
  // The open tab first (the page title setting), then the machine
  await expect(page).toHaveTitle(new RegExp(` · ${LABEL} · Termote$`))
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 20000 })
}

interface LedgerJob {
  id: string
  title: string
  state: string
  updated: string
  createdBy?: string
}

async function ledger(request: APIRequestContext, base: string): Promise<LedgerJob[]> {
  const res = await request.get(`${base}/api/mux/jobs?all=1`, { headers: SAME })
  expect(res.ok()).toBe(true)
  return ((await res.json()) as { jobs: LedgerJob[] }).jobs
}

async function removeJob(request: APIRequestContext, j: LedgerJob) {
  const res = await request.delete(`${machineURL}/api/mux/jobs/${j.id}?updated=${encodeURIComponent(j.updated)}`, {
    headers: JSON_HEADERS,
  })
  expect(res.ok(), await res.text()).toBe(true)
}

// Removes the jobs this run made on the machine, whatever a test left.
async function cleanMachine(request: APIRequestContext, tag: string) {
  for (const j of await ledger(request, machineURL)) {
    if (!j.title.endsWith(tag)) continue
    await removeJob(request, j)
  }
}

// Opens the Plan tab of the Overview of the machine open in page.
async function openPlan(page: Page) {
  await page.goto(`${page.url().split('#')[0]}#/overview`)
  await page.getByRole('tab', { name: /^Plan/ }).click()
}

const planRegion = (page: Page) => page.getByRole('region', { name: 'Plan' })

test.describe('machines', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
  })

  test('lists the machine with its status, and nothing of its host', async ({ page, request }) => {
    const res = await request.get('/api/mux/machines')
    expect(res.ok()).toBe(true)
    const body = await res.text()
    expect(body).toContain(`"label":"${LABEL}"`)
    expect(body).not.toContain(machineHome)
    await signIn(page)
    const machines = page.getByRole('region', { name: 'Machines' })
    await expect(machines.getByRole('button', { name: 'This machine' })).toHaveAttribute('aria-current', 'true')
    await expect(machines.getByRole('img', { name: 'Online' })).toBeVisible({ timeout: 20000 })
  })

  test("types into the machine's terminal and reads its files", async ({ page }) => {
    const proof = `machine-proof-${Date.now()}.txt`
    mkdirSync(machineHome, { recursive: true })
    writeFileSync(path.join(machineHome, proof), 'on the machine\n')

    await openMachine(page)
    await page.waitForSelector('[aria-label="Connected"]', { timeout: 20000 })
    await page.locator('[data-testid="terminal-view"] .xterm').click()
    // The shell there runs with the machine's HOME
    await page.keyboard.type('printf "home=%s\\n" "$HOME"')
    await page.keyboard.press('Enter')
    await expect(rows(page)).toContainText(`home=${machineHome}`, { timeout: 15000 })

    await page.keyboard.type(`cd ~ && ls ${proof}`)
    await page.keyboard.press('Enter')
    await expect(rows(page)).toContainText(proof, { timeout: 15000 })

    // The Files routes read the machine's disk: the pane's folder there
    // holds the file written into its HOME
    const listed = await page.evaluate(async (name) => {
      const base = `/api/machines/${new URLSearchParams(window.location.search).get('machine')}/mux`
      const snap = await (await fetch(`${base}/snapshot`)).json()
      const pane = snap.groups[0].tabs[0].panes[0].id
      const res = await fetch(`${base}/panes/${encodeURIComponent(pane)}/files/tree?path=`)
      return (await res.text()).includes(name)
    }, proof)
    expect(listed).toBe(true)

    // Back to this machine from the sidebar
    await page
      .getByRole('region', { name: 'Machines' })
      .getByRole('button', { name: 'This machine' })
      .click()
    await expect(page).not.toHaveURL(/machine=/)
  })

  test('a view-only device here only watches the machine', async ({ browser, baseURL, page, request }) => {
    const name = `e2e-machine-viewer-${Date.now()}`
    const { code } = await makeCode(request, 'view', name)
    const viewer = await pairStranger(browser, baseURL, code)
    try {
      await viewer.setViewportSize({ width: 1280, height: 800 })
      await openMachine(viewer, true)
      await expect(viewer.getByText('View only: you can watch this terminal but not type')).toBeVisible({
        timeout: 20000,
      })
      // A write through the proxy is refused at the edge
      const status = await viewer.evaluate(async () => {
        const id = new URLSearchParams(window.location.search).get('machine')
        const res = await fetch(`/api/machines/${id}/mux/tabs`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: '{}',
        })
        return res.status
      })
      expect(status).toBe(403)

      // The full browser types; the viewer sees it
      await openMachine(page)
      await page.waitForSelector('[aria-label="Connected"]', { timeout: 20000 })
      const word = `watched-${Date.now()}`
      await page.locator('[data-testid="terminal-view"] .xterm').click()
      await page.keyboard.type(`echo ${word}`)
      await page.keyboard.press('Enter')
      await expect(rows(viewer)).toContainText(word, { timeout: 20000 })
    } finally {
      await viewer.context().close()
      const id = await deviceId(request, name)
      await request.delete(`/api/mux/devices/${id}`, { headers: { 'Content-Type': 'application/json' } })
    }
  })

  test("shows the machine's heavy commands beside this one's", async ({ browser, baseURL, page, request }) => {
    test.skip(!path.isAbsolute(machineState), 'needs TERMOTE_E2E_MACHINE_STATE')
    test.setTimeout(90000)
    const gates = new Gates(machineState)
    const name = `e2e-gate-viewer-${Date.now()}`
    const { code } = await makeCode(request, 'view', name)
    const viewer = await pairStranger(browser, baseURL, code)
    const row = (p: Page) => p.getByRole('dialog', { name: 'Host', exact: true }).getByRole('button', { name: LABEL })
    try {
      gates.start('nightly')
      await signIn(page)
      const sheet = await openHostSheet(page)
      await expect(row(page)).toContainText('1 running · 0 waiting', { timeout: 20000 })
      await row(page).click()
      await expect(sheet.getByRole('listitem').filter({ hasText: 'nightly' }).last()).toContainText('Running for')
      // This server's own queue is another one
      await expect(sheet.getByText(/^0 of \d+ slots in use$/)).toBeVisible()
      await row(page).scrollIntoViewIfNeeded()
      await page.screenshot({ path: test.info().outputPath('other-machines.png') })

      // A view-only device: how many, never which
      await viewer.goto('/')
      const seen = await openHostSheet(viewer)
      await expect(row(viewer)).toContainText('1 running · 0 waiting', { timeout: 20000 })
      await row(viewer).click()
      await expect(seen.getByText(/^Only a device with full access/)).toBeVisible()
      await expect(seen.getByText('nightly')).toHaveCount(0)
      const body = await viewer.evaluate(async () => {
        const { machines } = await (await fetch('/api/mux/machines')).json()
        return (await fetch(`/api/machines/${machines[0].id}/mux/gate`)).json()
      })
      expect(body.running).toBe(1)
      expect(Object.keys(body)).not.toContain('commands')
      expect(Object.keys(body)).not.toContain('programs')
      expect(JSON.stringify(body)).not.toContain('nightly')
    } finally {
      await gates.stop()
      await viewer.context().close()
      const id = await deviceId(request, name)
      await request.delete(`/api/mux/devices/${id}`, { headers: { 'Content-Type': 'application/json' } })
    }
  })

  test.describe("the machine's Plan", () => {
    const tag = `${Date.now()}`
    test.skip(!machineURL, 'needs TERMOTE_E2E_MACHINE_URL')
    test.afterEach(async ({ request }) => cleanMachine(request, tag))

    test("the Plan tab reads and changes the machine's jobs", async ({ page, request }) => {
      await openMachine(page)
      await openPlan(page)
      const title = `machine-job-${tag}`
      await planRegion(page).getByRole('button', { name: 'New job' }).click()
      const sheet = page.getByRole('dialog', { name: 'New job' })
      await sheet.getByRole('textbox', { name: 'Title' }).fill(title)
      await sheet.getByRole('button', { name: 'Add' }).click()
      await expect(sheet).toBeHidden()
      const card = planRegion(page).getByRole('article', { name: title })
      await expect(card).toContainText('To do')
      // On the machine, made by the user's browser; not on this server
      expect((await ledger(request, machineURL)).find((j) => j.title === title)).toMatchObject({ createdBy: 'pwa' })
      expect((await ledger(request, '')).some((j) => j.title === title)).toBe(false)

      await card.getByRole('button', { name: title }).click()
      const panel = page.getByRole('complementary', { name: title }).or(page.getByRole('dialog', { name: title }))
      await panel.getByRole('button', { name: `Edit ${title}` }).click()
      let edit = page.getByRole('dialog', { name: `Edit ${title}` })
      await edit.getByRole('combobox', { name: 'State' }).selectOption('review')
      await edit.getByRole('button', { name: 'Save' }).click()
      await expect(edit).toBeHidden()
      await expect(card).toContainText('Review')
      await expect
        .poll(async () => (await ledger(request, machineURL)).find((j) => j.title === title)?.state)
        .toBe('review')

      await panel.getByRole('button', { name: `Edit ${title}` }).click()
      edit = page.getByRole('dialog', { name: `Edit ${title}` })
      await edit.getByRole('button', { name: 'Delete' }).click()
      await page.getByRole('dialog', { name: `Delete ${title}?` }).getByRole('button', { name: 'Delete' }).click()
      await expect(card).toHaveCount(0)
      await expect.poll(async () => (await ledger(request, machineURL)).some((j) => j.title === title)).toBe(false)
    })

    // A signed-in browser here gives a machine's job its grants (a machine
    // run with --web=false has no page of its own): the machine takes the
    // request, and refuses it only because this job has no agent yet. Its
    // history stays the orchestrators', adding a question this server's.
    test('grants reach the machine from a browser here; history and adding a question do not', async ({
      page,
      request,
    }) => {
      const title = `machine-kept-${tag}`
      const made = await request.post(`${machineURL}/api/mux/jobs`, {
        headers: { ...SAME, 'Content-Type': 'application/json' },
        data: { title },
      })
      expect(made.status()).toBe(201)
      const { job } = (await made.json()) as { job: LedgerJob }
      await openMachine(page)
      const answers = await page.evaluate(async (id) => {
        const base = `/api/machines/${new URLSearchParams(window.location.search).get('machine')}/mux`
        const post = async (path: string, body: object) => {
          const res = await fetch(`${base}/${path}`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          })
          return { status: res.status, code: ((await res.json()) as { code?: string }).code }
        }
        const asks = await fetch(`${base}/asks`)
        return {
          grants: await post(`jobs/${id}/grants`, { kind: 'bash', prefix: 'ls', minutes: 5 }),
          event: await post(`jobs/${id}/event`, { kind: 'sent', text: 'x' }),
          addAsk: await post('asks', { pane: 'x', text: 'q' }),
          asks: { status: asks.status, body: await asks.json() },
        }
      }, job.id)
      expect(answers.grants).toEqual({ status: 400, code: 'job_invalid' })
      expect(answers.event).toEqual({ status: 403, code: 'socket_only' })
      expect(answers.addAsk).toEqual({ status: 404, code: 'machine_route_forbidden' })
      expect(answers.asks.status).toBe(200)
      expect(Array.isArray(answers.asks.body.asks)).toBe(true)
    })

    // The machine's Automation and a run's approval, from the browser signed
    // in here: the machine has no sign-in, so nobody can do either on it.
    // Automation is never turned on, so no agent starts.
    test("a signed-in browser here changes the machine's Automation", async ({ page, request }) => {
      type Settings = Record<'enabled' | 'maxWorking' | 'cpuPercent' | 'memPercent' | 'planPercent', number | boolean>
      const read = async () =>
        ((await (await request.get(`${machineURL}/api/mux/dispatch`, { headers: SAME })).json()) as { settings: Settings })
          .settings
      const before = await read()
      expect(before.enabled).toBe(false)
      const next = before.cpuPercent === 61 ? 62 : 61
      await openMachine(page)
      try {
        await page.getByRole('button', { name: 'More' }).click()
        await page.getByRole('menuitem', { name: 'Settings' }).click()
        const settings = page.getByRole('dialog', { name: 'Settings' })
        await settings.getByRole('button', { name: 'Automation' }).click()
        await expect(settings.getByText(`These are ${LABEL}'s settings, the machine open now`)).toBeVisible()
        await settings.getByLabel('Below CPU %').fill(String(next))
        await settings.getByRole('button', { name: 'Save' }).click()
        await expect(settings.getByText('Saved', { exact: true })).toBeVisible()
        expect(await read()).toEqual({ ...before, cpuPercent: next })
      } finally {
        const status = await page.evaluate(async (body) => {
          const base = `/api/machines/${new URLSearchParams(window.location.search).get('machine')}/mux`
          const res = await fetch(`${base}/dispatch`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          })
          return res.status
        }, before)
        expect(status).toBe(200)
      }
      expect(await read()).toEqual(before)
    })

    test("a signed-in browser here approves a run of the machine's job", async ({ page, request }) => {
      const repo = path.join(machineHome, `run-repo-${tag}`)
      const git = (...args: string[]) =>
        execFileSync('git', ['-C', repo, '-c', 'user.name=e2e', '-c', 'user.email=e2e@example.com', ...args])
      mkdirSync(repo, { recursive: true })
      git('init', '-q', '-b', 'main')
      git('commit', '-q', '--allow-empty', '-m', 'first')
      const group = await request.post(`${machineURL}/api/mux/groups`, {
        headers: JSON_HEADERS,
        data: { name: `run-${tag}`, cwd: repo },
      })
      expect(group.ok(), await group.text()).toBe(true)
      const { id: workspace } = (await group.json()) as { id: string }
      try {
        const title = `machine-run-${tag}`
        type RunJob = LedgerJob & { runView?: { approved: boolean; blocked?: string } }
        const find = async () => (await ledger(request, machineURL)).find((j) => j.title === title) as RunJob | undefined
        // The machine looks a workspace's repository up in the background, from
        // the last snapshot read: a job made before it is known is kept out of
        // one, so it is made again
        await expect(async () => {
          await request.get(`${machineURL}/api/mux/snapshot`, { headers: SAME })
          const old = await find()
          if (old) await removeJob(request, old)
          const made = await request.post(`${machineURL}/api/mux/jobs`, {
            headers: JSON_HEADERS,
            data: { title, prompt: 'say hello', workspace, run: { kind: 'claude', branch: `run-${tag}` } },
          })
          expect(made.status(), await made.text()).toBe(201)
          const job = await find()
          expect(job?.runView).toBeTruthy()
          expect(job?.runView?.blocked ?? '').toBe('')
        }).toPass({ timeout: 20000 })

        await openMachine(page)
        await openPlan(page)
        await planRegion(page).getByRole('article', { name: title }).getByRole('button', { name: title }).click()
        const run = page.getByRole('region', { name: 'Run on its own' })
        await expect(run.getByText(`Its agent starts on ${LABEL}`)).toBeVisible()
        await run.getByRole('button', { name: 'Approve' }).click()
        await expect(run.getByRole('status')).toContainText('Approved')
        await expect(run.getByRole('button', { name: 'Approve' })).toHaveCount(0)
        expect((await find())?.runView?.approved).toBe(true)
        expect((await find())?.state).toBe('todo')
      } finally {
        await request.delete(`${machineURL}/api/mux/groups/${encodeURIComponent(workspace)}`, { headers: JSON_HEADERS })
        rmSync(repo, { recursive: true, force: true })
      }
    })

    // The machine's schedules, from the browser signed in here. The one made
    // is off, so it never runs; the triggers are only read (gh is not signed
    // in there).
    test("a signed-in browser here keeps the machine's schedules", async ({ page, request }) => {
      const repo = path.join(machineHome, `schedule-repo-${tag}`)
      mkdirSync(repo, { recursive: true })
      const git = (...args: string[]) =>
        execFileSync('git', ['-C', repo, '-c', 'user.name=e2e', '-c', 'user.email=e2e@example.com', ...args])
      git('init', '-q', '-b', 'main')
      git('commit', '-q', '--allow-empty', '-m', 'first')
      const group = await request.post(`${machineURL}/api/mux/groups`, {
        headers: JSON_HEADERS,
        data: { name: `schedule-${tag}`, cwd: repo },
      })
      expect(group.ok(), await group.text()).toBe(true)
      const { id: workspace } = (await group.json()) as { id: string }
      const title = `machine-schedule-${tag}`
      type Kept = { id: string; title: string; cron: string; enabled: boolean; updated: string }
      const kept = async (base: string) => {
        const res = await request.get(`${base}/api/mux/schedules`, { headers: SAME })
        // This server keeps none (no saved config): it runs no Automation
        if (base === '' && !res.ok()) return []
        expect(res.ok(), await res.text()).toBe(true)
        return ((await res.json()) as { schedules: Kept[] }).schedules
      }
      const mine = async () => (await kept(machineURL)).filter((s) => s.title.startsWith(title))
      try {
        await openMachine(page)
        // Sent twice under one id: one schedule. The machine looks the
        // workspace's repository up in the background, so the first may wait
        const create = () =>
          page.evaluate(
            async (body) => {
              const base = `/api/machines/${new URLSearchParams(window.location.search).get('machine')}/mux`
              const res = await fetch(`${base}/schedules`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
              })
              return { status: res.status, text: await res.text() }
            },
            {
              id: tag.padStart(16, '0').slice(-16),
              title,
              cron: '0 3 * * *',
              timezone: 'UTC',
              workspace,
              prompt: 'say hello',
              run: { kind: 'claude', mode: 'plan' },
              keep: 5,
              enabled: false,
            },
          )
        await expect(async () => {
          await request.get(`${machineURL}/api/mux/snapshot`, { headers: SAME })
          const made = await create()
          expect(made.status, made.text).toBe(200)
        }).toPass({ timeout: 20000 })
        expect((await create()).status).toBe(200)
        expect(await mine()).toMatchObject([{ title, enabled: false }])
        expect((await kept('')).some((s) => s.title === title)).toBe(false)

        await openPlan(page)
        const schedules = page.getByRole('region', { name: 'Schedules', exact: true })
        await expect(page.getByRole('region', { name: 'Pull request triggers' })).toBeVisible()
        await schedules.getByRole('button', { name: `Edit ${title}` }).click()
        const sheet = page.getByRole('dialog', { name: `Edit ${title}` })
        await expect(sheet.getByText(LABEL)).toBeVisible()
        await sheet.getByRole('textbox', { name: 'When (cron)' }).fill('30 4 * * *')
        await sheet.getByRole('button', { name: 'Save and approve' }).click()
        await expect(sheet).toBeHidden()
        expect(await mine()).toMatchObject([{ cron: '30 4 * * *', enabled: false }])

        await schedules.getByRole('button', { name: `Delete ${title}` }).click()
        await page
          .getByRole('dialog', { name: `Delete the schedule ${title}?` })
          .getByRole('button', { name: 'Delete' })
          .click()
        await expect(schedules.getByText(title)).toHaveCount(0)
        expect(await mine()).toEqual([])
      } finally {
        for (const s of await mine())
          await request.delete(`${machineURL}/api/mux/schedules/${s.id}?updated=${encodeURIComponent(s.updated)}`, {
            headers: JSON_HEADERS,
          })
        await request.delete(`${machineURL}/api/mux/groups/${encodeURIComponent(workspace)}`, { headers: JSON_HEADERS })
        rmSync(repo, { recursive: true, force: true })
      }
    })

    test('a view-only device here reads the brief of the machine\'s jobs', async ({
      browser,
      baseURL,
      request,
    }) => {
      const title = `machine-brief-${tag}`
      const made = await request.post(`${machineURL}/api/mux/jobs`, {
        headers: { ...SAME, 'Content-Type': 'application/json' },
        data: { title, prompt: 'secret prompt', note: 'secret note' },
      })
      expect(made.status()).toBe(201)
      const name = `e2e-machine-plan-viewer-${Date.now()}`
      const { code } = await makeCode(request, 'view', name)
      const viewer = await pairStranger(browser, baseURL, code)
      try {
        await viewer.setViewportSize({ width: 1280, height: 800 })
        await openMachine(viewer, true)
        const read = await viewer.evaluate(async () => {
          const base = `/api/machines/${new URLSearchParams(window.location.search).get('machine')}/mux`
          const list = await (await fetch(`${base}/jobs?all=1`)).json()
          const asks = await (await fetch(`${base}/asks`)).json()
          const add = await fetch(`${base}/jobs`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: '{"title":"no"}',
          })
          return { list, asks, add: add.status }
        })
        expect(read.add).toBe(403)
        expect(read.list.readOnly).toBe(true)
        expect(read.asks.readOnly).toBe(true)
        const allowed = new Set(['id', 'title', 'state', 'branch', 'live', 'updated', 'ciSummary'])
        const mine = (read.list.jobs as Record<string, unknown>[]).find((j) => j.title === title)
        expect(mine).toBeTruthy()
        for (const j of read.list.jobs as Record<string, unknown>[])
          expect(Object.keys(j).filter((k) => !allowed.has(k))).toEqual([])
        expect(JSON.stringify(read.list)).not.toContain('secret')

        await openPlan(viewer)
        await expect(planRegion(viewer).getByText(title)).toBeVisible({ timeout: 15000 })
        await expect(planRegion(viewer).getByRole('button', { name: 'New job' })).toHaveCount(0)
      } finally {
        await viewer.context().close()
        const id = await deviceId(request, name)
        await request.delete(`/api/mux/devices/${id}`, { headers: { 'Content-Type': 'application/json' } })
      }
    })
  })
})
