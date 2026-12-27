import path from 'node:path'
import { expect, test } from './fixtures'
import { Gates, openHostSheet } from './gate'

// Heavy commands in the Host sheet, against a real server and real commands
// run through `termote gate`. TERMOTE_E2E_STATE is the server's own
// (throwaway) XDG_STATE_HOME: the queue is there. TERMOTE_E2E_CONFIG is its
// XDG_CONFIG_HOME, throwaway too: the test writes its gate.json, for two
// slots. Nothing else may use them meanwhile.
const stateDir = process.env.TERMOTE_E2E_STATE ?? ''
const configDir = process.env.TERMOTE_E2E_CONFIG ?? ''
test.skip(!path.isAbsolute(stateDir) || !path.isAbsolute(configDir), 'needs TERMOTE_E2E_STATE and TERMOTE_E2E_CONFIG')

const SIZES = { phone: { width: 390, height: 844 }, desktop: { width: 1280, height: 800 } }

for (const [name, viewport] of Object.entries(SIZES)) {
  test.describe(`heavy commands on a ${name}`, () => {
    test.use({ viewport })
    let gates: Gates
    test.beforeEach(() => {
      gates = new Gates(stateDir, configDir)
      gates.setSlots(2)
    })
    test.afterEach(() => gates.stop())

    test('a third command waits for a slot, then runs', async ({ page }) => {
      test.setTimeout(90000)
      await page.goto('/')
      await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
      const sheet = await openHostSheet(page)
      const section = sheet.locator('section').filter({ has: page.getByRole('heading', { name: 'Heavy commands' }) })
      await expect(section.getByText('0 of 2 slots in use')).toBeVisible({ timeout: 15000 })
      await expect(section.getByText(/^Nothing runs or waits here/)).toBeVisible()

      // Without sign-in nobody changes the slots here: the command does it
      const slots = section.getByRole('button', { name: '0 of 2 slots in use' })
      await slots.click()
      await expect(section.getByText(/^termote gate config set slots \d+$/)).toBeVisible()
      await expect(section.getByRole('button', { name: 'Save' })).toHaveCount(0)
      await slots.click()

      gates.start('first')
      gates.start('second')
      await expect(section.getByText('2 running · 0 waiting')).toBeVisible({ timeout: 20000 })
      await expect(section.getByText('2 of 2 slots in use')).toBeVisible()
      gates.start('third')
      const third = section.getByRole('listitem').filter({ hasText: 'third' })
      await expect(third).toContainText('Waiting for a free slot', { timeout: 20000 })
      await expect(section.getByText('2 running · 1 waiting')).toBeVisible()
      // Nothing of the sheet runs past its side
      expect(await sheet.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
      await third.scrollIntoViewIfNeeded()
      await page.screenshot({ path: test.info().outputPath(`heavy-commands-${name}.png`) })

      gates.finish('first')
      await expect(third).toContainText('Running for', { timeout: 20000 })
      await expect(section.getByText('2 running · 0 waiting')).toBeVisible()
      await expect(section.getByRole('listitem').filter({ hasText: 'first' })).toHaveCount(0)
    })
  })
}

test('asks only while the sheet is open', async ({ page }) => {
  test.setTimeout(60000)
  let asked = 0
  page.on('request', (r) => {
    if (r.url().endsWith('/api/mux/gate')) asked++
  })
  await page.goto('/')
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
  expect(asked).toBe(0)
  const sheet = await openHostSheet(page)
  await expect(sheet.getByText(/slots in use$/).first()).toBeVisible({ timeout: 15000 })
  await expect.poll(() => asked, { timeout: 15000 }).toBeGreaterThan(1)
  await page.keyboard.press('Escape')
  await expect(sheet).toBeHidden()
  const before = asked
  await page.waitForTimeout(6000)
  expect(asked).toBe(before)
})
