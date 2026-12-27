import path from 'node:path'
import { expect, type Page, test, watchViolations } from './fixtures'
import { Gates, openHostSheet } from './gate'
import { deviceId, makeCode, pairStranger } from './pairing'

// The number of slots changed in the Host sheet, against a real server and
// real commands run through `termote gate`. Only a browser signed in to the
// server may change it, so this runs against CI's server with sign-in
// (TERMOTE_E2E_AUTH=1), from a paired device. TERMOTE_E2E_STATE and
// TERMOTE_E2E_CONFIG are that server's own (throwaway) XDG_STATE_HOME and
// XDG_CONFIG_HOME, as for command-gate.spec.ts.
const stateDir = process.env.TERMOTE_E2E_STATE ?? ''
const configDir = process.env.TERMOTE_E2E_CONFIG ?? ''
const tag = `${Date.now()}`

const heavyCommands = async (page: Page) => {
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
  const sheet = await openHostSheet(page)
  return sheet.locator('section').filter({ has: page.getByRole('heading', { name: 'Heavy commands' }) })
}

test.describe('the number of slots', () => {
  test.skip(
    process.env.TERMOTE_E2E_AUTH !== '1' || !path.isAbsolute(stateDir) || !path.isAbsolute(configDir),
    'needs a server with sign-in (TERMOTE_E2E_AUTH=1), TERMOTE_E2E_STATE and TERMOTE_E2E_CONFIG',
  )

  let gates: Gates
  test.beforeEach(() => {
    gates = new Gates(stateDir, configDir)
    gates.setSlots(2)
  })
  test.afterEach(async () => {
    gates.setSlots(2)
    await gates.stop()
  })

  test('one more slot lets the waiting command run', async ({ browser, baseURL, request }) => {
    test.setTimeout(120_000)
    const name = `e2e-slots-${tag}`
    const violations: string[][] = []
    let page: Page | undefined
    try {
      page = await pairStranger(browser, baseURL, (await makeCode(request, 'full', name)).code, async (p) => {
        violations.push(await watchViolations(p))
      })
      const section = await heavyCommands(page)
      gates.start('first')
      gates.start('second')
      await expect(section.getByText('2 running · 0 waiting')).toBeVisible({ timeout: 20000 })
      gates.start('third')
      const third = section.getByRole('listitem').filter({ hasText: 'third' })
      await expect(third).toContainText('Waiting for a free slot', { timeout: 20000 })

      await section.getByRole('button', { name: '2 of 2 slots in use' }).click()
      await section.getByRole('button', { name: 'More slots' }).click()
      // Nothing is sent before Save
      await expect(third).toContainText('Waiting for a free slot')
      await section.getByRole('button', { name: 'Save' }).click()
      await expect(section.getByText(/^Saved\./)).toBeVisible()
      await expect(section.getByRole('button', { name: /of 3 slots in use$/ })).toBeVisible()
      await expect(third).toContainText('Running for', { timeout: 20000 })
      await expect(section.getByRole('button', { name: '3 of 3 slots in use' })).toBeVisible()
      expect(violations.flat()).toEqual([])
    } finally {
      await page?.context().close()
      await request.delete(`/api/mux/devices/${await deviceId(request, name)}`, {
        headers: { 'Content-Type': 'application/json' },
      })
    }
  })

  test('a view-only device sees the number and no way to change it', async ({ browser, baseURL, request }) => {
    test.setTimeout(60_000)
    const name = `e2e-slots-view-${tag}`
    let page: Page | undefined
    try {
      page = await pairStranger(browser, baseURL, (await makeCode(request, 'view', name)).code)
      const asked: string[] = []
      page.on('request', (r) => {
        if (r.url().endsWith('/gate/slots')) asked.push(r.url())
      })
      const section = await heavyCommands(page)
      await expect(section.getByText('0 of 2 slots in use')).toBeVisible({ timeout: 15000 })
      await expect(section.getByRole('button')).toHaveCount(0)
      expect(asked).toEqual([])
    } finally {
      await page?.context().close()
      await request.delete(`/api/mux/devices/${await deviceId(request, name)}`, {
        headers: { 'Content-Type': 'application/json' },
      })
    }
  })
})
