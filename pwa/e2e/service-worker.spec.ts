import { expect, test } from './fixtures'

test('the service worker leaves the pages of Cloudflare to the network', async ({ page }) => {
  await page.goto('/')
  // Installed and active: it takes the next navigation
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready
  })
  await expect
    .poll(async () => (await page.goto('/some/spa/route'))?.fromServiceWorker(), { timeout: 15000 })
    .toBe(true)
  // Cloudflare Access sets its cookie at the first and signs out at the
  // second: the cached app in their place would do neither
  for (const path of ['/cdn-cgi/access/authorized?nonce=x', '/cdn-cgi/access/logout']) {
    const res = await page.goto(path)
    expect(res?.fromServiceWorker(), path).toBe(false)
  }
})
