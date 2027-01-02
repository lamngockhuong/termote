import { expect, type Page, test } from './fixtures'

// A language that does not come with the app, whose catalog cannot be fetched
// at first: the app is in English and says so, and another try brings it. Some
// browsers keep a failed import() for as long as the page lives, so this is
// worth running in one of those too (Chromium before 156). Skips while the
// build offers no such language: VITE_I18N_PREVIEW=<locale> makes one that does.
const CATALOGS = '**/assets/i18n/**'

// Opens the app with such a language saved and its catalog out of reach
async function openWithout(page: Page): Promise<string> {
  await page.goto('/')
  const locale = await page.evaluate(
    () => Object.keys((window as { termoteCatalogs?: object }).termoteCatalogs ?? {})[0],
  )
  test.skip(!locale, 'this build offers no language but English and Vietnamese')
  await page.context().route(CATALOGS, (route) => route.abort())
  await page.evaluate((language) => {
    const saved = JSON.parse(localStorage.getItem('termote-settings') ?? '{}')
    localStorage.setItem('termote-settings', JSON.stringify({ ...saved, language }))
  }, locale)
  await page.reload()
  await expect(notice(page)).toBeVisible({ timeout: 10000 })
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await expect(page.getByText('A new version is ready')).toHaveCount(0)
  return locale
}

const notice = (page: Page) => page.getByText('could not be loaded, so Termote is in English for now')

test.describe('without a service worker', () => {
  test.use({ serviceWorkers: 'block' })

  test('Try again brings the language, without a reload', async ({ page }) => {
    const locale = await openWithout(page)
    const retry = page.getByRole('button', { name: 'Try again' })
    await retry.click()
    await expect(retry).toBeEnabled()
    await expect(notice(page)).toBeVisible()
    await page.evaluate(() => Object.assign(window, { samePage: true }))
    await page.context().unroute(CATALOGS)
    await retry.click()
    await expect(page.locator('html')).toHaveAttribute('lang', locale)
    await expect(notice(page)).toHaveCount(0)
    expect(await page.evaluate(() => 'samePage' in window)).toBe(true)
  })

  test('so does coming back online', async ({ page }) => {
    const locale = await openWithout(page)
    await page.context().unroute(CATALOGS)
    await page.evaluate(() => window.dispatchEvent(new Event('online')))
    await expect(page.locator('html')).toHaveAttribute('lang', locale)
  })
})

test('a catalog that came at another try is there offline', async ({ page, context }) => {
  await page.goto('/')
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined))
  const locale = await openWithout(page)
  // The worker answers this page's requests
  expect(await page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true)
  await context.unroute(CATALOGS)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
  const kept = () =>
    page.evaluate(async () => (await (await caches.open('i18n')).keys()).map((r) => new URL(r.url).search))
  await expect.poll(kept).toEqual([''])
  await context.setOffline(true)
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('lang', locale, { timeout: 10000 })
  await context.setOffline(false)
})
