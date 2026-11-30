import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { type APIRequestContext, expect, type Page, test } from './fixtures'

// The in-app banner: while the page is on screen, an agent of another pane
// that needs the user shows a banner, not a notification. The suite has no
// fake agent: each pane's agent and its status are set in the snapshot the
// page reads, in a group of two tabs made (and removed) through the API.
const JSON_HEADERS = { 'Content-Type': 'application/json' }

let groupId = ''
let dir = ''
// The tabs a (on screen) and b, by name: their ids and their pane's id
let tabs: Record<string, { id: string; pane: string }> = {}
// Each tab's agent as the snapshot shows it: its status and since
let agents: Record<string, { status: string; since: string } | undefined> = {}

const at = (s: number) => new Date(Date.UTC(2026, 10, 30, 10, 0, s)).toISOString()

async function readTabs(request: APIRequestContext) {
  const snap = await (await request.get('/api/mux/snapshot')).json()
  const group = snap.groups.find((g: { id: string }) => g.id === groupId)
  const out: typeof tabs = {}
  for (const t of group?.tabs ?? []) out[t.name] = { id: t.id, pane: t.panes?.[0]?.id ?? '' }
  return out
}

test.use({ viewport: { width: 1366, height: 768 } })

test.beforeEach(async ({ page, request }) => {
  const snap = await (await request.get('/api/mux/snapshot')).json()
  test.skip(!snap.caps.groups || snap.caps.renameTab === false, 'the server makes no groups or renames no tabs')
  dir = mkdtempSync(join(tmpdir(), 'e2e-agent-banner-'))
  const run = Math.random().toString(36).slice(2, 8)
  const res = await request.post('/api/mux/groups', { headers: JSON_HEADERS, data: { name: `ab-${run}`, cwd: dir } })
  expect(res.ok()).toBe(true)
  groupId = (await res.json()).id
  const [first] = Object.values(await readTabs(request))
  await request.patch(`/api/mux/tabs/${encodeURIComponent(first.id)}`, { headers: JSON_HEADERS, data: { name: 'a' } })
  await request.post('/api/mux/tabs', { headers: JSON_HEADERS, data: { groupId, name: 'b' } })
  await expect.poll(async () => Object.keys(await readTabs(request)).sort()).toEqual(['a', 'b'])
  tabs = await readTabs(request)
  agents = { a: { status: 'working', since: at(0) }, b: { status: 'working', since: at(0) } }

  await page.route(/\/api\/mux\/snapshot(\?|$)/, async (route) => {
    const res = await route.fetch()
    const body = await res.json()
    const group = body.groups?.find((g: { id: string }) => g.id === groupId)
    for (const t of group?.tabs ?? []) {
      const agent = agents[t.name]
      const pane = t.panes?.[0]
      if (pane) pane.agent = agent && { name: 'claude', ...agent }
    }
    await route.fulfill({ response: res, json: body })
  })
  // The test browser's page counts as focused, as a window the user is in
  await page.addInitScript(() => {
    Document.prototype.hasFocus = () => true
  })
})

test.afterEach(async ({ request }) => {
  if (groupId) await request.delete(`/api/mux/groups/${encodeURIComponent(groupId)}`, { headers: JSON_HEADERS })
  groupId = ''
  if (dir) rmSync(dir, { recursive: true, force: true })
  dir = ''
})

// Opens tab a with settings (polling every 3 s)
async function open(page: Page, settings: Record<string, unknown> = {}) {
  if (process.env.TERMOTE_PASS) {
    await page.goto('/login')
    await page.getByLabel('Username').fill(process.env.TERMOTE_USER || 'admin')
    await page.getByLabel('Password').fill(process.env.TERMOTE_PASS)
    await page.getByRole('button', { name: 'Sign in' }).click()
    await page.waitForURL((u) => !u.pathname.startsWith('/login'))
  }
  await page.goto('/')
  await page.evaluate((s) => {
    localStorage.clear()
    localStorage.setItem('termote-settings', JSON.stringify({ pollInterval: 3, ...s }))
  }, settings)
  await page.goto(`/#/s/${encodeURIComponent(groupId)}/${encodeURIComponent(tabs.a.id)}`)
  await page.reload()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 10000 })
  // Two polls: each agent's first status is known before it changes
  await page.waitForTimeout(6500)
}

const banner = (page: Page) => page.getByTestId('agent-banner')
const card = (page: Page) => banner(page).getByRole('button', { name: /^Open the pane: / })
// No banner across two polls
async function noBanner(page: Page) {
  await page.waitForTimeout(6500)
  await expect(banner(page)).toHaveCount(0)
}

test('a blocked agent in another pane shows the banner, which opens it', async ({ page }) => {
  await open(page)
  agents.b = { status: 'blocked', since: at(30) }
  await expect(card(page)).toBeVisible({ timeout: 10000 })
  await expect(card(page)).toHaveAccessibleName(/Agent needs you, claude · ab-\w+ \/ b$/)
  await card(page).click()
  await expect(page).toHaveURL(new RegExp(`#/s/[^/]+/${encodeURIComponent(tabs.b.id)}`))
  await expect(banner(page)).toHaveCount(0)
})

test('a swipe up dismisses the banner, and it leaves by itself', async ({ page }) => {
  await open(page)
  agents.b = { status: 'blocked', since: at(30) }
  await expect(card(page)).toBeVisible({ timeout: 10000 })
  const box = await card(page).boundingBox()
  if (!box) throw new Error('no banner box')
  const x = box.x + box.width / 2
  const y = box.y + box.height / 2
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x, y - 30, { steps: 4 })
  await page.mouse.move(x, y - 80, { steps: 4 })
  await page.mouse.up()
  await expect(banner(page)).toHaveCount(0, { timeout: 2000 })
  // The URL did not move: a drag is no tap
  await expect(page).toHaveURL(new RegExp(`#/s/[^/]+/${encodeURIComponent(tabs.a.id)}`))

  agents.b = { status: 'working', since: at(40) }
  await page.waitForTimeout(3500)
  agents.b = { status: 'blocked', since: at(50) }
  await expect(card(page)).toBeVisible({ timeout: 10000 })
  await expect(banner(page)).toHaveCount(0, { timeout: 8000 })
})

test('the pane on screen never shows the banner', async ({ page }) => {
  await open(page)
  agents.a = { status: 'blocked', since: at(30) }
  await noBanner(page)
})

test('turned off, no banner shows', async ({ page }) => {
  await open(page, { inAppAlerts: false })
  agents.b = { status: 'blocked', since: at(30) }
  await noBanner(page)
})

test('the banner shows above Settings, and opens the pane from there', async ({ page }) => {
  await open(page)
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  const settings = page.getByRole('dialog', { name: 'Settings' })
  await expect(settings).toBeVisible()
  agents.b = { status: 'blocked', since: at(30) }
  await expect(card(page)).toBeVisible({ timeout: 10000 })
  // Inside the dialog, so the dialog does not make it inert
  await card(page).click()
  await expect(page).toHaveURL(new RegExp(`#/s/[^/]+/${encodeURIComponent(tabs.b.id)}`))
})

test('with reduced motion it only fades', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await open(page)
  agents.b = { status: 'blocked', since: at(30) }
  await expect(card(page)).toBeVisible({ timeout: 10000 })
  const motion = await banner(page).evaluate((el) => ({
    banner: getComputedStyle(el).animationName,
    drip: getComputedStyle(el.querySelector('.agent-banner-drip') as Element).display,
    filter: getComputedStyle(el.querySelector('.agent-banner-goo') as Element).filter,
  }))
  expect(motion.drip).toBe('none')
  expect(motion.filter).not.toContain('url(')
  expect(['agent-banner-fade-in', 'none']).toContain(motion.banner)
})

test('long turns only: a short turn shows no banner, a long one does', async ({ page }) => {
  await open(page, { notifyDone: 'long' })
  // 10 s of work
  agents.b = { status: 'idle', since: at(10) }
  await noBanner(page)
  agents.b = { status: 'working', since: at(20) }
  await page.waitForTimeout(3500)
  // 90 s of work
  agents.b = { status: 'done', since: at(110) }
  await expect(card(page)).toBeVisible({ timeout: 10000 })
  await expect(card(page)).toHaveAccessibleName(/^Open the pane: Agent finished/)
})
