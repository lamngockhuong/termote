import { expect, type Page, test } from './fixtures'

// The Usage Guide's Shortcuts tab on a desktop: every key of the app, the
// ones changed in Settings > Shortcuts marked, read only

const rows = (page: Page) => page.locator('[data-testid="terminal-view"] .xterm-rows')

// Keys typed before the stream opens are dropped: wait for the prompt
const waitForTerminal = async (page: Page) => {
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', {
    timeout: 10000,
  })
  await expect(rows(page)).toHaveText(/\S/, { timeout: 15000 })
}

const openFromMenu = async (page: Page, item: string) => {
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('menuitem', { name: item }).click()
}

const guide = (page: Page) => page.getByRole('dialog', { name: 'Usage Guide' })
const settings = (page: Page) => page.getByRole('dialog', { name: 'Settings' })

test.describe('shortcuts in the usage guide', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test.beforeEach(async ({ page }) => {
    await page.goto('/')
    await page.evaluate(() => localStorage.removeItem('termote-shortcuts'))
    await page.reload()
    await waitForTerminal(page)
  })

  test('lists a key changed in Settings, filters, and goes back to Settings', async ({ page }) => {
    // Go to file gets Ctrl+Alt+O instead of its Ctrl+P
    await openFromMenu(page, 'Settings')
    await settings(page)
      .getByRole('navigation', { name: 'Settings groups' })
      .getByRole('button', { name: 'Shortcuts' })
      .click()
    await settings(page).getByRole('button', { name: 'Change the key of Go to file' }).click()
    await page.keyboard.press('Control+Alt+O')
    await expect(settings(page).getByText('Ctrl+Alt+O')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(settings(page)).toBeHidden()

    // ? from the page (not typing) opens the guide on Shortcuts, its first tab
    await page.keyboard.press('Shift+Slash')
    await expect(guide(page)).toBeVisible()
    const tabs = guide(page).getByRole('radio')
    await expect(tabs.first()).toHaveAccessibleName('Shortcuts')
    await expect(tabs.first()).toBeChecked()
    await expect(guide(page).getByRole('radio', { name: 'Gestures' })).toHaveCount(0)

    const row = guide(page).getByRole('listitem').filter({ hasText: 'Go to file' })
    await expect(row).toContainText('Ctrl+Alt+O')
    await expect(row).toContainText('changed, default: Ctrl+P')
    // The fixed keys, the editor's keymap among them
    const editor = guide(page).getByRole('region', { name: 'In the editor' })
    await expect(editor).toContainText('cannot be changed')
    await expect(editor.getByRole('listitem').filter({ hasText: /^Ctrl\+ZUndo$/ })).toBeVisible()

    await guide(page).getByRole('searchbox', { name: 'Filter shortcuts' }).fill('go to file')
    await expect(row).toBeVisible()
    await expect(guide(page).getByText('Rename the tab')).toHaveCount(0)
    await guide(page).getByRole('searchbox', { name: 'Filter shortcuts' }).fill('ctrl+alt+o')
    await expect(guide(page).getByRole('listitem')).toHaveCount(1)

    await guide(page).getByRole('button', { name: 'Change keys in Settings' }).click()
    await expect(guide(page)).toBeHidden()
    await expect(settings(page).getByRole('button', { name: 'Change the key of Go to file' })).toBeVisible()
  })

  test('? typed in the terminal stays the terminal’s', async ({ page }) => {
    // The prompt line ends with the ? typed, nothing after it
    const typed = async () => /\$ \?\s*$/m.test(await rows(page).innerText())
    await page.locator('[data-testid="terminal-view"] .xterm-helper-textarea').focus()
    await page.keyboard.press('Shift+Slash')
    await expect.poll(typed, { timeout: 10000 }).toBe(true)
    await expect(page.getByRole('dialog')).toHaveCount(0)
    // The specs share one shell: leave its line empty for the next one
    await page.keyboard.press('Backspace')
    await expect.poll(typed, { timeout: 10000 }).toBe(false)
  })
})
