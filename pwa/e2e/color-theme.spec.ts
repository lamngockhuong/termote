import { chosenTheme } from '../src/themes/theme-choice'
import { expect, type Page, settledBox, test } from './fixtures'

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
const keptPaint = (page: Page) => page.evaluate((key) => JSON.parse(localStorage.getItem(key) ?? '{}'), PAINT_KEY)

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
  // The app would keep nord's colors if it rendered again before the reload,
  // so the setting is changed on a page that has none of its code
  await reloadWithoutApp(page)
  await expect(themed(page)).toHaveCount(1)
  await choose(page, 'nord')
  await reloadWithoutApp(page)
  // Dracula's colors are still kept, and left out
  expect((await keptPaint(page)).darkTheme).toBe('dracula')
  await expect(themed(page)).toHaveCount(0)
  expect(await ground(page)).not.toBe(rgb(theme('dracula').tokens['--tm-bg']))
})

test('a loading page takes nothing but colors from the storage', async ({ page }) => {
  await openWith(page, 'dracula')
  // Without the app, which could write its own colors over these
  await reloadWithoutApp(page)
  await expect(themed(page)).toHaveCount(1)
  const notColor = '#ff0000}body{display:none'
  await page.evaluate(
    ([key, value]) => {
      const paint = JSON.parse(localStorage.getItem(key) ?? '{}')
      paint.dark['--tm-bg'] = value
      localStorage.setItem(key, JSON.stringify(paint))
    },
    [PAINT_KEY, notColor],
  )
  await reloadWithoutApp(page)
  expect((await keptPaint(page)).dark['--tm-bg']).toBe(notColor)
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

// Settings, at the group of the themes
async function openAppearance(page: Page) {
  await page.getByRole('button', { name: /^More/ }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  const settings = page.getByRole('dialog')
  await settings.getByRole('navigation').getByRole('button', { name: 'Appearance' }).click()
  return settings
}

for (const [device, use] of [
  ['desktop', { viewport: { width: 1280, height: 800 } }],
  ['phone', { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }],
] as const) {
  test.describe(`picked in Settings on a ${device}`, () => {
    test.use(use)

    test('a dark theme colors the app and the terminal, and light keeps the style', async ({ page }) => {
      await page.goto('/')
      await page.waitForSelector('[data-testid="terminal-view"] .xterm')
      const settings = await openAppearance(page)
      const dark = settings.getByRole('radiogroup', { name: 'Dark theme' })
      const light = settings.getByRole('radiogroup', { name: 'Light theme' })
      await expect(dark).toHaveAccessibleDescription('In use now')
      // The dialog grows or slides in as it opens, and its cards with it:
      // each box below is a read of its own, so they wait for it to be still
      await settledBox(settings)
      const cards = await dark.getByRole('radio').all()
      const first = (await cards[0].boundingBox())!
      const second = (await cards[1].boundingBox())!
      const third = (await cards[2].boundingBox())!
      expect(first.height).toBeGreaterThanOrEqual(44)
      expect(second.y).toBe(first.y)
      if (device === 'phone') expect(third.y).toBeGreaterThan(first.y)
      // Nothing to scroll sideways
      expect(await dark.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)

      // Nor the dialog around the page, whose title would go out of sight
      expect(await settings.evaluate((el) => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(1)

      const { tokens, terminal } = theme('dracula')
      await dark.getByRole('radio', { name: 'Dracula' }).click()
      await expect.poll(() => ground(page)).toBe(rgb(tokens['--tm-bg']))
      const drawn = page.locator('[data-testid="terminal-view"] .xterm-scrollable-element, [data-testid="terminal-view"] .xterm-viewport')
      await expect(drawn.first()).toHaveCSS('background-color', rgb(terminal.background))

      await expect(settings.locator('[data-accent-name]')).toHaveText('Follow theme')

      // The other mode's theme changes nothing on screen. On a phone it is
      // folded to its name until it is asked for.
      if (device === 'phone') {
        await expect(light).toBeHidden()
        const toggle = settings.getByRole('button', { name: 'Light theme: Follow style' })
        expect((await toggle.boundingBox())!.height).toBeGreaterThanOrEqual(44)
        await toggle.focus()
        await page.keyboard.press('Enter')
        await expect(toggle).toHaveAttribute('aria-expanded', 'true')
      }
      await light.getByRole('radio', { name: 'Gruvbox Light' }).click()
      expect(await ground(page)).toBe(rgb(tokens['--tm-bg']))
      await light.getByRole('radio', { name: 'Follow style' }).click()

      await settings.getByRole('radiogroup', { name: 'Color mode' }).getByRole('radio', { name: 'Light' }).click()
      // --tm-bg of the neutral style in light
      await expect.poll(() => ground(page)).toBe('rgb(247, 247, 248)')
      await expect(light).toHaveAccessibleDescription('In use now')
    })
  })
}

test.describe('searched for on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })

  test('a theme of the other mode shows in the results and in its page', async ({ page }) => {
    await page.goto('/')
    await page.waitForSelector('[data-testid="terminal-view"] .xterm')
    await page.getByRole('button', { name: /^More/ }).click()
    await page.getByRole('menuitem', { name: 'Settings' }).click()
    const settings = page.getByRole('dialog')
    await settings.getByRole('searchbox').fill('gruvbox light')
    const found = settings.getByRole('radio', { name: 'Gruvbox Light' })
    await expect(found).toBeVisible()
    await settings.locator('[data-search-group="appearance"]').click()
    await expect(settings.getByRole('button', { name: 'Back to Settings' })).toBeVisible()
    await found.scrollIntoViewIfNeeded()
    await expect(found).toBeInViewport()
  })
})

// A theme file of the user's own, as the import takes one
const OWN = {
  termote: 'theme',
  v: 1,
  name: 'Hổ phách',
  dark: { background: '#181613', foreground: '#d8d0c3', accent: '#f0a830', red: '#ff7b70' },
}
const themeFile = (name: string, content: unknown) => ({
  name,
  mimeType: 'application/json',
  buffer: Buffer.from(JSON.stringify(content)),
})

test('a theme file is previewed, saved, still there after a reload, and deleted', async ({ page }) => {
  await page.goto('/')
  await page.waitForSelector('[data-testid="terminal-view"] .xterm')
  const before = await ground(page)
  let settings = await openAppearance(page)
  const file = settings.getByLabel('Theme file to import')

  await file.setInputFiles(themeFile('bad.json', { ...OWN, dark: { ...OWN.dark, red: 'red' } }))
  await expect(settings.getByRole('alert')).toHaveText('"dark.red" is not a color such as #1a2b3c')
  await file.setInputFiles(themeFile('grey.json', { ...OWN, dark: undefined, light: { background: '#707070', foreground: '#000000' } }))
  await expect(settings.getByRole('alert')).toContainText("The light side's background is too dark")

  await file.setInputFiles(themeFile('own.json', OWN))
  const preview = page.getByRole('dialog', { name: 'Theme preview' })
  await expect(preview).toContainText('Hổ phách')
  // Drawn there, and nowhere else yet
  await expect(preview.locator('[data-side-preview="dark"]')).toHaveCSS('background-color', rgb('#181613'))
  expect(await ground(page)).toBe(before)
  await preview.getByRole('button', { name: 'Save and use' }).click()
  await expect.poll(() => ground(page)).toBe(rgb('#181613'))
  const drawn = page.locator('[data-testid="terminal-view"] .xterm-scrollable-element, [data-testid="terminal-view"] .xterm-viewport')
  await expect(drawn.first()).toHaveCSS('background-color', rgb('#181613'))
  await expect(settings.getByRole('radiogroup', { name: 'Dark theme' }).getByRole('radio').nth(1)).toHaveText('Hổ phách')

  await reloadWithoutApp(page)
  expect(await ground(page)).toBe(rgb('#181613'))
  await page.unrouteAll()
  await page.reload()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm')
  expect(await ground(page)).toBe(rgb('#181613'))

  settings = await openAppearance(page)
  const saved = page.waitForEvent('download')
  await settings.getByRole('button', { name: 'Export Hổ phách' }).click()
  expect((await saved).suggestedFilename()).toBe('termote-theme-ho-phach.json')
  await settings.getByRole('button', { name: 'Delete Hổ phách' }).click()
  await page.getByRole('dialog', { name: 'Delete Hổ phách?' }).getByRole('button', { name: 'Delete' }).click()
  await expect.poll(() => ground(page)).toBe(before)
  // The buttons that opened the dialogs are gone, and a page behind a modal
  // dialog takes no focus: it goes on from the import button
  const importFile = settings.getByRole('button', { name: 'Import a file…' })
  await expect(importFile).toBeFocused()
  await settings.getByRole('button', { name: 'Paste JSON' }).click()
  await settings.getByLabel('A theme as JSON').fill(JSON.stringify(OWN))
  await settings.getByRole('button', { name: 'Preview', exact: true }).click()
  await preview.getByRole('button', { name: 'Save and use' }).click()
  await expect(importFile).toBeFocused()
})

test.describe('with the service worker', () => {
  test.use({ serviceWorkers: 'allow' })

  test('the credits open as the text file, not as the app', async ({ page }) => {
    await page.goto('/')
    await page.waitForSelector('[data-testid="terminal-view"] .xterm')
    await page.evaluate(() => navigator.serviceWorker.ready)
    // In charge of the page, so of what it opens too
    await page.reload()
    await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true)
    const settings = await openAppearance(page)
    const opened = page.waitForEvent('popup')
    await settings.getByRole('link', { name: 'Sources and licenses' }).click()
    const credits = await opened
    await expect(credits.locator('body')).toContainText('Colour themes in Termote: sources and licenses')
    await expect(credits.locator('#root')).toHaveCount(0)
  })
})
