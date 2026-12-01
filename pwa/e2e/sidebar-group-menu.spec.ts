import { execFileSync } from 'node:child_process'
import { expect, type Page, settledBox, test } from './fixtures'

// A workspace's header opens its … menu on a right click, at the pointer, and
// on Shift+F10 at the row. Needs the socket of the server under test: the
// session is made and removed straight through tmux, never through the
// routes under test.
const socket = process.env.TMUX_SOCKET

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], {
    encoding: 'utf-8',
    stdio: ['ignore', 'pipe', 'pipe'],
  }).trim()
const sessionNames = () => tmux('list-sessions', '-F', '#{session_name}').split('\n')

const made: string[] = []

async function open(page: Page) {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')
  await page.evaluate(() => {
    localStorage.clear()
  })
  await page.reload()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 10000 })
}

test.describe('workspace menu on its header', () => {
  test.skip(!socket, 'needs TMUX_SOCKET, the tmux socket of the server under test')

  test.afterEach(() => {
    for (const name of made.splice(0)) {
      try {
        tmux('kill-session', '-t', `=${name}`)
      } catch {
        // Renamed or never made
      }
    }
  })

  test('a right click opens the … menu at the pointer and runs an item', async ({ page, request }) => {
    const snap = await (await request.get('/api/mux/snapshot')).json()
    test.skip(!snap.caps.groups, 'the server cannot manage groups')
    const name = `e2e-menu-${Math.random().toString(36).slice(2, 8)}`
    const renamed = `${name}-2`
    made.push(name, renamed)
    tmux('new-session', '-d', '-s', name, '-c', '/tmp')
    await open(page)

    const section = page.locator(`aside section[aria-label="${name}"]`)
    await expect(section).toBeVisible()
    const header = section.getByRole('button').first()
    const label = `Actions for tmux session ${name}`

    // The … menu's items, to compare with the right click's
    await page.getByRole('button', { name: label }).click()
    const items = await page.getByRole('menu', { name: label }).getByRole('menuitem').allTextContents()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu', { name: label })).toBeHidden()

    const box = (await header.boundingBox())!
    const at = { x: box.x + 20, y: box.y + box.height / 2 }
    await page.mouse.click(at.x, at.y, { button: 'right' })
    const menu = page.getByRole('menu', { name: label })
    await expect(menu).toBeVisible()
    expect(await menu.getByRole('menuitem').allTextContents()).toEqual(items)
    // At the pointer, not under the … button: its top there, or its bottom
    // when there is no room below (a header low in a long list). Read once
    // its slide in is over: mid-way it is up to 4 px off.
    const placed = await settledBox(menu)
    expect(Math.abs(placed.x - at.x)).toBeLessThan(4)
    expect(
      Math.min(Math.abs(placed.y - at.y), Math.abs(placed.y + placed.height - at.y)),
    ).toBeLessThan(4)
    // The group was not collapsed by it
    await expect(header).toHaveAttribute('aria-expanded', 'true')

    await menu.getByRole('menuitem', { name: 'Rename' }).click()
    await page.getByRole('textbox', { name: `New name for tmux session ${name}` }).fill(renamed)
    await page.getByRole('button', { name: 'Save' }).click()
    await expect.poll(sessionNames, { timeout: 10000 }).toContain(renamed)
    await expect(page.locator(`aside section[aria-label="${renamed}"]`)).toBeVisible()

    // Shift+F10 on the focused header opens it at the row, its first item focused
    const row = page.locator(`aside section[aria-label="${renamed}"]`).getByRole('button').first()
    await row.focus()
    await page.keyboard.press('Shift+F10')
    const byKey = page.getByRole('menu', { name: `Actions for tmux session ${renamed}` })
    await expect(byKey).toBeVisible()
    await expect(byKey.getByRole('menuitem').first()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(byKey).toBeHidden()
    await expect(row).toBeFocused()
  })
})
