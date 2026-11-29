import { expect, type Locator, type Page } from './fixtures'

// A file header's buttons after the main ones are icons, or in its More
// actions menu when the side panel has no room for them all beside the name
// (how many depends on the file: a Markdown file has Preview and Outline, a
// tracked one Blame). These find one either way; call them once the file
// shows, when the header has all its buttons.

// The icon, or the More actions button when the header has none
async function iconOrMenu(scope: Locator, name: string) {
  const icon = scope.getByRole('button', { name, exact: true })
  const more = scope.getByRole('button', { name: 'More actions' })
  await expect(icon.or(more)).toBeVisible()
  return (await icon.isVisible()) ? { icon } : { more }
}

// The item named in the open menu, a plain or an on/off one
function menuItem(page: Page, name: string) {
  const menu = page.getByRole('menu')
  return menu
    .getByRole('menuitem', { name, exact: true })
    .or(menu.getByRole('menuitemcheckbox', { name, exact: true }))
}

// Presses one: the icon, or its item in the menu
export async function pressHeaderAction(page: Page, scope: Locator, name: string) {
  const { icon, more } = await iconOrMenu(scope, name)
  if (icon) return icon.click()
  await more?.click()
  await menuItem(page, name).click()
}

// Whether an on/off one is on: the icon's pressed state, or its item's
// check in the menu (closed again after)
export async function expectHeaderPressed(page: Page, scope: Locator, name: string, on: boolean) {
  const { icon, more } = await iconOrMenu(scope, name)
  if (icon) return expect(icon).toHaveAttribute('aria-pressed', String(on))
  await more?.click()
  await expect(menuItem(page, name)).toHaveAttribute('aria-checked', String(on))
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)
}
