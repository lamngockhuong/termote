import { expect, type Page, test } from './fixtures'

// A settings row's hint stays out of sight: a card under the row while the
// mouse rests on it or Tab moved focus into it, a line under the name after a
// tap on the name, inline for a row a search found by its hint. Its switch
// names it in aria-describedby throughout.

const row = (page: Page, key: string) => page.locator(`dialog[open] [data-setting="${key}"]`)
const card = (page: Page, key: string) => row(page, key).locator('[data-row-hint-card]')
const toggle = (page: Page, key: string) => row(page, key).getByRole('switch')

// The line the switch names: hidden for screen readers only, or shown
async function hintOf(page: Page, key: string) {
  const id = await toggle(page, key).getAttribute('aria-describedby')
  expect(id).toBeTruthy()
  return page.locator(`[id="${id}"]`)
}

async function openTerminalGroup(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  const settings = page.getByRole('dialog')
  await expect(settings).toBeVisible()
  await settings
    .getByRole('navigation', { name: 'Settings groups' })
    .getByRole('button', { name: 'Terminal' })
    .click()
  await expect(row(page, 'settings.copyOnSelect')).toBeVisible()
  return settings
}

test.describe('settings row hints on desktop', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test('a mouse resting on a row opens its card, the next row follows at once', async ({ page }) => {
    await openTerminalGroup(page)
    const hint = await hintOf(page, 'settings.copyOnSelect')
    await expect(hint).toHaveClass(/sr-only/)
    await expect(hint).toContainText('hold Shift while dragging')
    await expect(card(page, 'settings.copyOnSelect')).toHaveCount(0)

    await row(page, 'settings.copyOnSelect').getByText('Copy on select').hover()
    await expect(card(page, 'settings.copyOnSelect')).toBeVisible()
    await expect(card(page, 'settings.copyOnSelect')).toHaveAttribute('aria-hidden', 'true')
    // Just above the name, never over the row's switch nor the row below
    const nameBox = await row(page, 'settings.copyOnSelect').getByText('Copy on select').boundingBox()
    const switchBox = await toggle(page, 'settings.copyOnSelect').boundingBox()
    const cardBox = await card(page, 'settings.copyOnSelect').boundingBox()
    expect(cardBox!.y + cardBox!.height).toBeLessThanOrEqual(Math.min(nameBox!.y, switchBox!.y) + 1)
    expect(nameBox!.y - (cardBox!.y + cardBox!.height)).toBeLessThan(24)

    await row(page, 'settings.gpuRenderer').getByText('Draw the terminal with the GPU').hover()
    await expect(card(page, 'settings.gpuRenderer')).toBeVisible()
    await expect(card(page, 'settings.copyOnSelect')).toHaveCount(0)

    await page.mouse.move(2, 2)
    await expect(card(page, 'settings.gpuRenderer')).toHaveCount(0)
  })

  test('Tab into a row opens its card, Escape closes it before Settings', async ({ page }) => {
    const settings = await openTerminalGroup(page)
    // Focus from code opens nothing; Tab from there reaches the next row
    await toggle(page, 'settings.contextMenu').focus()
    await expect(card(page, 'settings.contextMenu')).toHaveCount(0)
    await page.keyboard.press('Tab')
    await expect(toggle(page, 'settings.copyOnSelect')).toBeFocused()
    await expect(card(page, 'settings.copyOnSelect')).toBeVisible()

    await page.keyboard.press('Escape')
    await expect(card(page, 'settings.copyOnSelect')).toHaveCount(0)
    await expect(settings).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(settings).toBeHidden()
  })

  test('a search by a word only in the hint shows that hint inline', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: 'More' }).click()
    await page.getByRole('menuitem', { name: 'Settings' }).click()
    await page.getByRole('searchbox', { name: 'Search settings' }).fill('htop')
    await expect(row(page, 'settings.copyOnSelect')).toBeVisible()
    await expect(row(page, 'settings.gpuRenderer')).toBeHidden()
    const hint = await hintOf(page, 'settings.copyOnSelect')
    await expect(hint).not.toHaveClass(/sr-only/)
    await expect(hint).toBeVisible()
    // Found by its name, the hint stays out of sight
    await page.getByRole('searchbox', { name: 'Search settings' }).fill('copy on select')
    await expect(await hintOf(page, 'settings.copyOnSelect')).toHaveClass(/sr-only/)
  })
})

test.describe('settings row hints on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })

  test('a tap on the name shows the hint under it, a tap on the switch does not', async ({ page }) => {
    await openTerminalGroup(page)
    const name = row(page, 'settings.copyOnSelect').getByText('Copy on select')
    await expect(await hintOf(page, 'settings.copyOnSelect')).toHaveClass(/sr-only/)

    await name.tap()
    const hint = await hintOf(page, 'settings.copyOnSelect')
    await expect(hint).not.toHaveClass(/sr-only/)
    await expect(hint).toBeVisible()
    await expect(card(page, 'settings.copyOnSelect')).toHaveCount(0)
    await name.tap()
    await expect(await hintOf(page, 'settings.copyOnSelect')).toHaveClass(/sr-only/)

    const sw = toggle(page, 'settings.copyOnSelect')
    const was = await sw.getAttribute('aria-checked')
    await sw.tap()
    await expect(sw).not.toHaveAttribute('aria-checked', was ?? '')
    await expect(await hintOf(page, 'settings.copyOnSelect')).toHaveClass(/sr-only/)
  })
})
