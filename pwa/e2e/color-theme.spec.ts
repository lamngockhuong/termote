import { chosenTheme } from '../src/themes/theme-choice'
import { expect, type Page, test } from './fixtures'

// The chosen color themes (Settings lightTheme and darkTheme): the script of
// index.html paints the page with the colors the app kept in this browser
// before any of the app's code is in, the app paints the rest.
// The page's own requests only: the specs hold back the app's code
test.use({ colorScheme: 'dark', serviceWorkers: 'block' })

const PAINT_KEY = 'termote-theme-paint'
const theme = (id: string) => {
  const colors = chosenTheme(id, 'dark', 'auto')
  if (!colors) throw new Error(`no dark theme ${id}`)
  return colors
}
const rgb = (hex: string) => `rgb(${[1, 3, 5].map((i) => Number.parseInt(hex.slice(i, i + 2), 16)).join(', ')})`

const ground = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
const themed = (page: Page) => page.locator('style#tm-theme')

async function choose(page: Page, darkTheme: string) {
  await page.evaluate((darkTheme) => {
    const settings = JSON.parse(localStorage.getItem('termote-settings') ?? '{}')
    localStorage.setItem('termote-settings', JSON.stringify({ ...settings, darkTheme }))
  }, darkTheme)
}

// Opens the app with a theme, so that it keeps the theme's colors
async function openWith(page: Page, darkTheme: string) {
  await page.goto('/')
  await page.waitForSelector('[data-testid="terminal-view"] .xterm')
  await choose(page, darkTheme)
  await page.reload()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm')
  await expect.poll(() => ground(page)).toBe(rgb(theme(darkTheme).tokens['--tm-bg']))
}

// Loads the page again with none of the app's code: only index.html and the
// stylesheet
async function reloadWithoutApp(page: Page) {
  let blocked = 0
  await page.route(/\.js(\?|$)/, (route) => {
    blocked++
    return route.abort()
  })
  await page.reload()
  await expect.poll(() => blocked).toBeGreaterThan(0)
  await expect(page.locator('#root > *')).toHaveCount(0)
}

test('a loading page has the theme colors before the app runs', async ({ page }) => {
  await openWith(page, 'dracula')
  await reloadWithoutApp(page)
  expect(await ground(page)).toBe(rgb(theme('dracula').tokens['--tm-bg']))
})

test('a loading page leaves out colors that are not those of the settings', async ({ page }) => {
  await openWith(page, 'dracula')
  await choose(page, 'nord')
  await reloadWithoutApp(page)
  await expect(themed(page)).toHaveCount(0)
  expect(await ground(page)).not.toBe(rgb(theme('dracula').tokens['--tm-bg']))
})

test('a loading page takes nothing but colors from the storage', async ({ page }) => {
  await openWith(page, 'dracula')
  await page.evaluate((key) => {
    const paint = JSON.parse(localStorage.getItem(key) ?? '{}')
    paint.dark['--tm-bg'] = '#ff0000}body{display:none'
    localStorage.setItem(key, JSON.stringify(paint))
  }, PAINT_KEY)
  await reloadWithoutApp(page)
  await expect(themed(page)).toHaveCount(0)
  expect(await page.evaluate(() => getComputedStyle(document.body).display)).not.toBe('none')
})

test('the terminal is drawn in the theme palette', async ({ page }) => {
  await openWith(page, 'dracula')
  const { terminal } = theme('dracula')
  // A cell of each ANSI color, as xterm's stylesheet draws it
  const drawn = await page.evaluate(() => {
    const rows = document.querySelector('[data-testid="terminal-view"] .xterm-rows') as HTMLElement
    const colors = [1, 2, 4, 9].map((n) => {
      const cell = document.createElement('span')
      cell.className = `xterm-fg-${n}`
      rows.appendChild(cell)
      const { color } = getComputedStyle(cell)
      cell.remove()
      return color
    })
    const ground = document.querySelector('[data-testid="terminal-view"] .xterm-scrollable-element, [data-testid="terminal-view"] .xterm-viewport')
    return { colors, ground: ground && getComputedStyle(ground).backgroundColor }
  })
  expect(drawn).toEqual({
    colors: [terminal.red, terminal.green, terminal.blue, terminal.brightRed].map((c) => rgb(c as string)),
    ground: rgb(terminal.background as string),
  })
})

test('without a theme nothing is kept and nothing is painted', async ({ page }) => {
  await openWith(page, 'dracula')
  await choose(page, 'auto')
  await page.reload()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm')
  await expect(themed(page)).toHaveCount(0)
  expect(await page.evaluate((key) => localStorage.getItem(key), PAINT_KEY)).toBeNull()
})
