import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { expect, type Page, test } from './fixtures'

// Settings > Notifications > Also send to, against a destination of the
// spec's own: a Node server on 127.0.0.1 that records what is POSTed. The
// server under test may be someone's real install, so the spec never
// replaces or removes a destination already saved there: it skips.

test.describe.configure({ mode: 'serial' })

interface Received {
  path: string
  body: Record<string, unknown>
}

let hook: Server
let received: Received[] = []
// Set once this spec saved a destination: afterEach removes it if a step
// failed before Off did.
let created = false

test.beforeAll(async () => {
  hook = createServer((req, res) => {
    let data = ''
    req.on('data', (c) => {
      data += c
    })
    req.on('end', () => {
      try {
        received.push({ path: req.url ?? '', body: JSON.parse(data) })
      } catch {
        received.push({ path: req.url ?? '', body: {} })
      }
      res.writeHead(200).end()
    })
  })
  await new Promise<void>((resolve) => hook.listen(0, '127.0.0.1', resolve))
})

test.afterEach(async ({ request }) => {
  if (created) await request.delete('/api/mux/alerts/webhook', { data: {} })
  created = false
})

test.afterAll(async () => {
  await new Promise<void>((resolve) => hook.close(() => resolve()))
})

async function openNotifications(page: Page) {
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  const settings = page.getByRole('dialog', { name: 'Settings' })
  await settings
    .getByRole('navigation', { name: 'Settings groups' })
    .getByRole('button', { name: 'Notifications' })
    .click()
  return settings
}

test('sends a test to a JSON destination, never showing its URL again', async ({ page, request }) => {
  const res = await request.get('/api/mux/alerts/webhook')
  test.skip(res.status() !== 200, `the server offers no alert destination (${res.status()})`)
  const current = (await res.json()) as { configured: boolean }
  test.skip(current.configured, 'a destination is already saved on this server: left as it is')

  received = []
  const port = (hook.address() as AddressInfo).port
  const url = `http://127.0.0.1:${port}/hook`
  await page.goto('/')
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
  let settings = await openNotifications(page)
  const select = settings.getByRole('combobox', { name: 'Also send to' })
  await expect(select).toBeVisible()
  await expect(settings.getByRole('note')).toHaveCount(0)

  await select.selectOption('json')
  await expect(settings.getByRole('note')).toContainText(
    'Messages carry the names of this machine, its workspaces, tabs and panes',
  )
  await settings.getByLabel('Webhook URL').fill(url)
  created = true
  await settings.getByRole('button', { name: 'Save' }).click()
  const testButton = settings.getByRole('button', { name: 'Send a test' })
  await expect(testButton).toBeEnabled()
  await testButton.click()
  // The settings sheet has a live region of its own: pick the test's
  await expect(settings.getByRole('status').filter({ hasText: 'Sent' })).toBeVisible()
  await expect.poll(() => received.length).toBe(1)
  expect(received[0].path).toBe('/hook')
  expect(received[0].body.type).toBe('test')

  // Read again: the field is empty and only the host shows.
  await page.reload()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
  settings = await openNotifications(page)
  await expect(settings.getByText(`Saved: 127.0.0.1:${port}/…`)).toBeVisible()
  await expect(settings.getByLabel('Webhook URL')).toHaveValue('')
  expect(JSON.stringify(await (await request.get('/api/mux/alerts/webhook')).json())).not.toContain('/hook')

  // Off removes it, after asking.
  await settings.getByRole('combobox', { name: 'Also send to' }).selectOption('off')
  await page.getByRole('button', { name: 'Stop sending' }).click()
  await expect
    .poll(async () => ((await (await request.get('/api/mux/alerts/webhook')).json()) as { configured: boolean }).configured)
    .toBe(false)
})
