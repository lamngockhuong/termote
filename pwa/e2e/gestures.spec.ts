import { type CDPSession, expect, type Page, test } from './fixtures'

// The phone's gestures live on an overlay over the terminal that exists only
// on a narrow screen. A page that becomes narrow after it opened (a phone
// turned upright, or a launch that first reports a wide screen) gets a new
// overlay, and the gestures must work on it. Touches go through CDP, so only
// Chromium runs it.
test.skip(({ browserName }) => browserName !== 'chromium', 'sends touches through CDP')

test.use({ isMobile: true, hasTouch: true })

const PORTRAIT = { width: 390, height: 844 }
const LANDSCAPE = { width: 932, height: 430 }

const fontSize = (page: Page) =>
  page.evaluate(() => Number(localStorage.getItem('terminal-font-size') ?? 0))

// Two fingers spreading apart over the terminal: the font grows.
async function pinchOut(cdp: CDPSession, x: number, y: number) {
  const touch = (type: string, d: number) =>
    cdp.send('Input.dispatchTouchEvent', {
      type,
      touchPoints:
        type === 'touchEnd'
          ? []
          : [
              { x, y: y - d, id: 0 },
              { x, y: y + d, id: 1 },
            ],
    })
  await touch('touchStart', 20)
  for (let d = 35; d <= 170; d += 15) await touch('touchMove', d)
  await touch('touchEnd', 0)
}

async function openTerminal(page: Page) {
  await page.goto('/')
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 10000 })
}

for (const [name, sizes] of [
  ['opened wide, then upright', [LANDSCAPE, PORTRAIT]],
  ['upright, turned sideways and back', [PORTRAIT, LANDSCAPE, PORTRAIT]],
] as const) {
  test(`a pinch zooms the terminal when ${name}`, async ({ page }) => {
    await page.setViewportSize(sizes[0])
    await openTerminal(page)
    for (const size of sizes.slice(1)) {
      await page.setViewportSize(size)
      // The overlay is there again once the screen is narrow
      await expect(page.getByTestId('gesture-overlay')).toHaveCount(
        size.width < 768 ? 1 : 0,
      )
    }
    const before = await fontSize(page)
    const cdp = await page.context().newCDPSession(page)
    await pinchOut(cdp, PORTRAIT.width / 2, 400)
    await expect.poll(() => fontSize(page)).toBeGreaterThan(before)
  })
}

// The WebGL renderer adds a link layer (z-index 2) that takes touches; the
// overlay has to stay above it, or a touch on the rows reaches xterm.js
// instead: it still focuses, but nothing scrolls, zooms or pastes.
test.describe('drawn by WebGL', () => {
  // fixtures.ts turns the GPU renderer off for every other spec
  test.use({ gpuRenderer: true })

  test('a pinch over the rows zooms the terminal', async ({ page }) => {
    await page.setViewportSize(PORTRAIT)
    // Headless Chromium's WebGL is SwiftShader, refused unless asked for
    await page.addInitScript(() => {
      const w = window as unknown as { __termoteE2E?: boolean; __termoteSoftwareWebgl?: boolean }
      w.__termoteE2E = true
      w.__termoteSoftwareWebgl = true
    })
    await openTerminal(page)
    const layer = page.locator('[data-testid="terminal-view"] .xterm-link-layer')
    await expect(layer).toHaveCount(1, { timeout: 10000 })
    const box = (await layer.boundingBox())!
    const x = box.x + box.width / 2
    const y = box.y + Math.min(box.height / 2, 120)
    const top = await page.evaluate(
      ([px, py]) => document.elementFromPoint(px, py)?.getAttribute('data-testid'),
      [x, y],
    )
    expect(top).toBe('gesture-overlay')
    const before = await fontSize(page)
    await pinchOut(await page.context().newCDPSession(page), x, y + 170)
    await expect.poll(() => fontSize(page)).toBeGreaterThan(before)
  })
})
