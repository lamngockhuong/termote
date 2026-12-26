import { expect, type Page, test } from './fixtures'

const waitForTerminal = (page: Page, timeout = 10000) =>
  page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout })

// The header's overflow menu holds the dialogs and the cache reset; the theme
// is in Settings
const openMenu = (page: Page) => page.getByRole('button', { name: 'More' }).click()

const openFromMenu = async (page: Page, item: string) => {
  await openMenu(page)
  await page.getByRole('menuitem', { name: item }).click()
}

// On desktop the settings dialog shows one group at a time
const openSettingsGroup = async (page: Page, group: string) => {
  await openFromMenu(page, 'Settings')
  await page
    .getByRole('navigation', { name: 'Settings groups' })
    .getByRole('button', { name: group })
    .click()
}

const storedSettings = async (page: Page) =>
  JSON.parse((await page.evaluate(() => localStorage.getItem('termote-settings')))!)

const reloadFresh = async (page: Page) => {
  await page.goto('/')
  await page.evaluate(() => localStorage.clear())
  await page.reload()
  await waitForTerminal(page)
}

test.describe('overflow menu', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/')
    await waitForTerminal(page)
  })

  test('opens the menu on click', async ({ page }) => {
    await openMenu(page)
    await expect(page.getByRole('menu', { name: 'More' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'About' })).toBeVisible()
    await expect(page.getByRole('menuitemradio')).toHaveCount(0)
  })

  test('closes the menu on click outside', async ({ page }) => {
    await openMenu(page)
    await expect(page.getByRole('menu', { name: 'More' })).toBeVisible()
    await page.click('header', { position: { x: 10, y: 10 } })
    await expect(page.getByRole('menu', { name: 'More' })).toBeHidden()
  })
})

test.describe('theme toggle', () => {
  test.beforeEach(async ({ page }) => {
    await reloadFresh(page)
  })

  const pickTheme = async (page: Page, name: 'Light' | 'Dark') => {
    await openSettingsGroup(page, 'Appearance')
    await page.getByRole('radiogroup', { name: 'Color mode' }).getByRole('radio', { name }).click()
    await page.keyboard.press('Escape')
  }

  test('toggles between light and dark theme', async ({ page }) => {
    await pickTheme(page, 'Light')
    await expect(page.locator('html')).toHaveClass(/light/)
    await pickTheme(page, 'Dark')
    await expect(page.locator('html')).toHaveClass(/dark/)
  })

  test('does not reconnect the terminal on theme switch', async ({ page }) => {
    await page.waitForSelector('[aria-label="Connected"]', { timeout: 10000 })
    // Any new stream token or WebSocket means the terminal was reopened
    const reopened: string[] = []
    page.on('request', (req) => {
      if (req.url().includes('/api/mux/stream-token')) reopened.push(req.url())
    })
    page.on('websocket', (ws) => reopened.push(ws.url()))

    await pickTheme(page, 'Light')
    await page.waitForTimeout(500)
    await expect(page.locator('[data-testid="terminal-view"] .xterm')).toBeVisible()
    await pickTheme(page, 'Dark')
    await page.waitForTimeout(500)
    expect(reopened).toHaveLength(0)
  })

  test('persists theme preference', async ({ page }) => {
    await pickTheme(page, 'Dark')
    await page.reload()
    await waitForTerminal(page)
    await expect(page.locator('html')).toHaveClass(/dark/)
  })

  test('applies correct terminal theme after page reload', async ({ page }) => {
    await pickTheme(page, 'Light')
    await page.waitForTimeout(300)
    await page.reload()
    await waitForTerminal(page)

    // xterm.js paints its scroll area with the theme background
    await expect(async () => {
      const bg = await page
        .locator('[data-testid="terminal-view"] .xterm-scrollable-element')
        .evaluate((el) => getComputedStyle(el).backgroundColor)
      // --tm-term-bg of the default (neutral) style in light: #f7f7f8
      expect(bg).toBe('rgb(247, 247, 248)')
    }).toPass({ timeout: 5000 })
  })
})

test.describe('ui style', () => {
  // [style, --tm-bg in dark, --tm-term-bg in dark]
  const styles = [
    ['terminal', 'rgb(15, 17, 16)', 'rgb(15, 17, 16)'],
    ['native', 'rgb(18, 18, 20)', 'rgb(11, 11, 12)'],
    ['neutral', 'rgb(26, 26, 29)', 'rgb(12, 12, 14)'],
  ] as const

  for (const [style, bg, termBg] of styles) {
    test(`applies the saved ${style} style before the app runs`, async ({ page }) => {
      await page.addInitScript((s) => {
        localStorage.setItem('termote-theme', 'dark')
        localStorage.setItem('termote-settings', JSON.stringify({ uiStyle: s }))
      }, style)
      // With every app script blocked, only the inline script in index.html can set the style.
      await page.route('**/*', (route) =>
        route.request().resourceType() === 'script' ? route.abort() : route.continue(),
      )
      await page.goto('/')
      await expect(page.locator('html')).toHaveAttribute('data-ui-style', style)
    })

    test(`paints the chrome, terminal and theme-color in the ${style} style`, async ({ page }) => {
      await page.addInitScript((s) => {
        localStorage.setItem('termote-theme', 'dark')
        localStorage.setItem('termote-settings', JSON.stringify({ uiStyle: s }))
      }, style)
      await page.goto('/')
      await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 10000 })
      expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe(bg)
      await expect(async () => {
        const term = await page
          .locator('[data-testid="terminal-view"] .xterm-scrollable-element')
          .evaluate((el) => getComputedStyle(el).backgroundColor)
        expect(term).toBe(termBg)
      }).toPass({ timeout: 5000 })
      const themeColor = await page.locator('meta[name="theme-color"]').first().getAttribute('content')
      expect(themeColor).toBe(
        await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--tm-bg').trim()),
      )
    })
  }

  test('opens a config without uiStyle in the neutral style', async ({ page }) => {
    await page.addInitScript(() => {
      localStorage.setItem('termote-settings', JSON.stringify({ pollInterval: 5 }))
    })
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'neutral')
  })
})


test.describe('ui style setting', () => {
  test('picking a style in Settings applies at once and survives a reload', async ({ page }) => {
    await page.addInitScript(() => {
      if (!sessionStorage.getItem('seeded')) {
        localStorage.clear()
        localStorage.setItem('termote-theme', 'dark')
        sessionStorage.setItem('seeded', '1')
      }
    })
    await page.goto('/')
    await waitForTerminal(page)
    await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'neutral')

    await openSettingsGroup(page, 'Appearance')
    await page
      .getByRole('radiogroup', { name: 'Interface style' })
      .getByRole('radio', { name: 'Terminal' })
      .click()
    await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'terminal')
    expect((await storedSettings(page)).uiStyle).toBe('terminal')

    await page.keyboard.press('Escape')
    await page.reload()
    await waitForTerminal(page)
    await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'terminal')
    // --tm-bg of the terminal style in dark
    expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe(
      'rgb(15, 17, 16)',
    )
  })
})

test.describe('accent color', () => {
  // [style, --tm-accent of the style in light, in dark]
  const own = [
    ['neutral', '#4f46e5', '#818cf8'],
    ['terminal', '#0d7a41', '#3ddc84'],
    ['native', '#0062cc', '#4c9cf8'],
  ] as const
  const TEAL = { light: '#0f766e', dark: '#2dd4bf' }
  const accentToken = (page: Page) =>
    page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--tm-accent').trim())

  for (const [style, ownLight, ownDark] of own) {
    for (const mode of ['light', 'dark'] as const) {
      test(`applies a saved accent over the ${style} ${mode} style before the app runs`, async ({ page }) => {
        await page.addInitScript(
          ([s, m]) => {
            localStorage.setItem('termote-theme', m)
            localStorage.setItem('termote-settings', JSON.stringify({ uiStyle: s, uiAccent: 'teal' }))
          },
          [style, mode] as const,
        )
        // With every app script blocked, only the inline script in index.html runs
        await page.route('**/*', (route) =>
          route.request().resourceType() === 'script' ? route.abort() : route.continue(),
        )
        await page.goto('/')
        await expect(page.locator('html')).toHaveAttribute('data-accent', 'teal')
        await expect(page.locator('html')).toHaveAttribute('data-ui-style', style)
        expect(await accentToken(page)).toBe(TEAL[mode])
      })
    }

    test(`keeps the ${style} accent without a known accent`, async ({ page }) => {
      await page.addInitScript((s) => {
        localStorage.setItem('termote-theme', 'dark')
        localStorage.setItem('termote-settings', JSON.stringify({ uiStyle: s, uiAccent: 'gold' }))
      }, style)
      await page.route('**/*', (route) =>
        route.request().resourceType() === 'script' ? route.abort() : route.continue(),
      )
      await page.goto('/')
      await expect(page.locator('html')).not.toHaveAttribute('data-accent', /.*/)
      expect(await accentToken(page)).toBe(ownDark)
      await page.evaluate(() => document.documentElement.classList.replace('dark', 'light'))
      expect(await accentToken(page)).toBe(ownLight)
    })
  }

  test('picking an accent in Settings applies at once and survives a reload', async ({ page }) => {
    await page.addInitScript(() => {
      if (!sessionStorage.getItem('seeded')) {
        localStorage.clear()
        localStorage.setItem('termote-theme', 'dark')
        sessionStorage.setItem('seeded', '1')
      }
    })
    await page.goto('/')
    await waitForTerminal(page)
    await expect(page.locator('html')).not.toHaveAttribute('data-accent', /.*/)

    await openSettingsGroup(page, 'Appearance')
    const group = page.getByRole('radiogroup', { name: 'Accent color' })
    await expect(group.getByRole('radio', { name: 'Follow style' })).toHaveAttribute('aria-checked', 'true')
    await group.getByRole('radio', { name: 'Pink' }).click()
    await expect(page.locator('html')).toHaveAttribute('data-accent', 'pink')
    // The selection ring keeps a gap around the dot: 2px border, 2px gap
    const pink = group.getByRole('radio', { name: 'Pink' })
    const ring = (await pink.boundingBox())!
    const dot = (await pink.locator('[data-accent-dot]').boundingBox())!
    expect(ring.width - dot.width).toBeGreaterThanOrEqual(8)
    expect(await accentToken(page)).toBe('#f472b6')
    expect((await storedSettings(page)).uiAccent).toBe('pink')

    await page.keyboard.press('Escape')
    await page.reload()
    await waitForTerminal(page)
    await expect(page.locator('html')).toHaveAttribute('data-accent', 'pink')
    await openSettingsGroup(page, 'Appearance')
    await page
      .getByRole('radiogroup', { name: 'Accent color' })
      .getByRole('radio', { name: 'Follow style' })
      .click()
    await expect(page.locator('html')).not.toHaveAttribute('data-accent', /.*/)
    expect(await accentToken(page)).toBe('#818cf8')
  })

  // The cursor takes the accent with either renderer. The DOM renderer draws
  // it as an element; WebGL on a canvas, read back from a screenshot.
  for (const gpuRenderer of [false, true]) {
    test.describe(gpuRenderer ? 'terminal cursor (WebGL)' : 'terminal cursor (DOM)', () => {
      test.use({ gpuRenderer })

      test('takes the accent color', async ({ page, context }) => {
        await page.addInitScript(() => {
          const w = window as unknown as { __termoteE2E?: boolean; __termoteSoftwareWebgl?: boolean }
          w.__termoteE2E = true
          w.__termoteSoftwareWebgl = true
          localStorage.setItem('termote-theme', 'dark')
          localStorage.setItem('termote-settings', JSON.stringify({ uiAccent: 'teal' }))
        })
        await page.goto('/')
        await waitForTerminal(page)
        const probeWebgl = () =>
          page.evaluate(
            () =>
              !!(window as unknown as { __termoteTerms?: { webgl: () => boolean }[] }).__termoteTerms?.[0]?.webgl(),
          )
        await expect.poll(probeWebgl, { timeout: 10000 }).toBe(gpuRenderer)
        await page.locator('[data-testid="terminal-view"] .xterm-helper-textarea').focus()

        if (!gpuRenderer) {
          // Focused it is a filled block; it blinks, so look until it is on
          await expect
            .poll(
              () =>
                page
                  .locator('[data-testid="terminal-view"] .xterm-cursor')
                  .first()
                  .evaluate((el) => {
                    const style = getComputedStyle(el)
                    return [style.backgroundColor, style.outlineColor]
                  }),
              { timeout: 10000 },
            )
            .toContain('rgb(45, 212, 191)')
          return
        }

        // Count the pixels of the screen that are the teal of the cursor
        // (#2dd4bf), on a blank page with no CSP to decode the PNG
        const decoder = await context.newPage()
        const tealPixels = async () => {
          const png = await page.locator('[data-testid="terminal-view"] .xterm-screen').screenshot()
          return decoder.evaluate(async (b64) => {
            const img = new Image()
            img.src = `data:image/png;base64,${b64}`
            await img.decode()
            const canvas = document.createElement('canvas')
            canvas.width = img.width
            canvas.height = img.height
            const ctx = canvas.getContext('2d')!
            ctx.drawImage(img, 0, 0)
            const { data } = ctx.getImageData(0, 0, img.width, img.height)
            let n = 0
            for (let i = 0; i < data.length; i += 4) {
              if (Math.abs(data[i] - 45) + Math.abs(data[i + 1] - 212) + Math.abs(data[i + 2] - 191) < 24) n++
            }
            return n
          }, png.toString('base64'))
        }
        await expect.poll(tealPixels, { timeout: 10000 }).toBeGreaterThan(20)
      })
    })
  }

  test.describe('on a narrow phone', () => {
    test.use({ viewport: { width: 360, height: 740 }, isMobile: true, hasTouch: true })

    test('the accent row wraps without scrolling sideways', async ({ page }) => {
      await page.goto('/')
      await waitForTerminal(page)
      await openFromMenu(page, 'Settings')
      await page.getByRole('button', { name: 'Appearance' }).click()
      const group = page.getByRole('radiogroup', { name: 'Accent color' })
      await expect(group).toBeVisible()
      const box = (await group.boundingBox())!
      expect(box.x + box.width).toBeLessThanOrEqual(360)
      // Every swatch is a whole touch target, on two rows
      const radios = await group.getByRole('radio').all()
      expect(radios).toHaveLength(8)
      for (const r of radios) {
        const b = (await r.boundingBox())!
        expect(b.width).toBeGreaterThanOrEqual(44)
        expect(b.x + b.width).toBeLessThanOrEqual(360)
      }
      // Nothing in the sheet scrolls sideways
      const wide = await page.getByRole('dialog').evaluate((dialog) =>
        [dialog, ...dialog.querySelectorAll('*')]
          .filter((el) => el.scrollWidth > el.clientWidth + 1)
          .filter((el) => ['auto', 'scroll'].includes(getComputedStyle(el).overflowX))
          .map((el) => el.className),
      )
      expect(wide).toEqual([])
    })
  })
})

test.describe('terminal stream', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/')
    await page.waitForSelector('[data-testid="terminal-view"] .xterm', {
      timeout: 10000,
    })
    // Keys typed before the stream opens are dropped; ConPTY attaches slower
    await page.waitForSelector('[aria-label="Connected"]', { timeout: 15000 })
  })

  const rows = (page: import('@playwright/test').Page) =>
    page.locator('[data-testid="terminal-view"] .xterm-rows')

  test('runs a typed command and shows its output', async ({ page }) => {
    await page.locator('[data-testid="terminal-view"] .xterm').click()
    await page.keyboard.type('echo termote-$((40+2))')
    await page.keyboard.press('Enter')
    await expect(rows(page)).toContainText('termote-42', { timeout: 10000 })
  })

  test('reconnects after the network comes back', async ({ page, context }) => {
    await page.waitForSelector('[aria-label="Connected"]', { timeout: 10000 })
    await context.setOffline(true)
    await expect(page.locator('[aria-label="Connected"]')).toHaveCount(0, {
      timeout: 10000,
    })
    await context.setOffline(false)
    await page.waitForSelector('[aria-label="Connected"]', { timeout: 15000 })

    await page.locator('[data-testid="terminal-view"] .xterm').click()
    await page.keyboard.type('echo back-$((1+1))')
    await page.keyboard.press('Enter')
    await expect(rows(page)).toContainText('back-2', { timeout: 10000 })
  })

  test('resizing the window sends the new size to the server', async ({ page }) => {
    // Other workers attach to the same shared tmux window and its size follows
    // the latest client, so the check reads what this client sends; the Go
    // stream tests cover the server applying it to the PTY.
    const sizes: number[] = []
    page.on('websocket', (ws) => {
      // The opening size travels in the URL, later ones as resize messages
      const cols = new URL(ws.url()).searchParams.get('cols')
      if (cols) sizes.push(Number(cols))
      ws.on('framesent', ({ payload }) => {
        if (typeof payload !== 'string') return
        try {
          const msg = JSON.parse(payload)
          if (msg.type === 'resize') sizes.push(msg.cols)
        } catch {
          // terminal input, not a control message
        }
      })
    })
    await page.setViewportSize({ width: 1280, height: 720 })
    await page.reload()
    await page.waitForSelector('[aria-label="Connected"]', { timeout: 15000 })
    await expect.poll(() => sizes.length, { timeout: 10000 }).toBeGreaterThan(0)
    const wide = sizes[sizes.length - 1]

    await page.setViewportSize({ width: 700, height: 720 })
    await expect.poll(() => sizes[sizes.length - 1], { timeout: 10000 }).toBeLessThan(wide)
  })

  test('prompt has no leaked terminal query replies', async ({ page }) => {
    // Give tmux time to query the terminal and draw the prompt
    await page.waitForTimeout(1500)
    const text = await rows(page).innerText()
    expect(text).not.toMatch(/\d+;\d+(;\d+)*c|\[\?\d/)
  })
})

test.describe('font size controls', () => {
  test.beforeEach(async ({ page }) => {
    await reloadFresh(page)
  })

  const fontSize = async (page: Page) =>
    Number.parseInt((await page.getByTestId('font-size').textContent()) || '0', 10)

  test('displays current font size', async ({ page }) => {
    // Default font size should be 14
    await expect(page.getByTestId('font-size')).toHaveText('14')
  })

  test('increases font size on A+ click', async ({ page }) => {
    const initialSize = await fontSize(page)
    await page.getByRole('button', { name: 'Increase font size' }).click()
    await expect.poll(() => fontSize(page)).toBeGreaterThan(initialSize)
  })

  test('decreases font size on A- click', async ({ page }) => {
    // First increase to have room to decrease
    await page.getByRole('button', { name: 'Increase font size' }).click()
    await expect.poll(() => fontSize(page)).toBeGreaterThan(14)
    const initialSize = await fontSize(page)
    await page.getByRole('button', { name: 'Decrease font size' }).click()
    await expect.poll(() => fontSize(page)).toBeLessThan(initialSize)
  })

  test('respects minimum font size', async ({ page }) => {
    for (let i = 0; i < 10; i++) {
      await page.getByRole('button', { name: 'Decrease font size' }).click()
    }
    expect(await fontSize(page)).toBeGreaterThanOrEqual(6) // MIN_SIZE = 6
  })

  test('respects maximum font size', async ({ page }) => {
    for (let i = 0; i < 10; i++) {
      await page.getByRole('button', { name: 'Increase font size' }).click()
    }
    expect(await fontSize(page)).toBeLessThanOrEqual(24) // MAX_SIZE = 24
  })
})

test.describe('about sheet', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/')
    await waitForTerminal(page)
    await openFromMenu(page, 'About')
  })

  test('opens from the menu', async ({ page }) => {
    const dialog = page.getByRole('dialog', { name: 'About Termote' })
    await expect(dialog).toBeVisible()
    await expect(dialog).toContainText(/v\d+\.\d+\.\d+ · MIT/)
    await expect(dialog).toContainText('Author')
    await expect(
      dialog.getByRole('button', { name: 'Check for updates' }),
    ).toBeVisible()
  })

  test('closes on the close button', async ({ page }) => {
    await page.getByRole('dialog').getByRole('button', { name: 'Close' }).click()
    await expect(page.getByRole('dialog')).toBeHidden()
  })

  test('closes on Escape', async ({ page }) => {
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toBeHidden()
  })

  test('contains the expected links', async ({ page }) => {
    const dialog = page.getByRole('dialog')
    for (const name of ['Star on GitHub', 'Documentation', 'Changelog', 'Report an issue']) {
      await expect(dialog.getByRole('link', { name })).toBeVisible()
    }
  })
})

test.describe('settings sheet', () => {
  test.beforeEach(async ({ page }) => {
    await reloadFresh(page)
  })

  const imeRadio = (page: Page) => page.getByRole('radio', { name: 'Send + Enter' })

  test('opens from the menu', async ({ page }) => {
    await openFromMenu(page, 'Settings')
    const dialog = page.getByRole('dialog', { name: 'Settings' })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('navigation', { name: 'Settings groups' })).toBeVisible()
  })

  test('changes IME send behavior', async ({ page }) => {
    await openSettingsGroup(page, 'Keyboard')
    await imeRadio(page).click()
    await expect(imeRadio(page)).toHaveAttribute('aria-checked', 'true')
    expect((await storedSettings(page)).imeSendBehavior).toBe('send-enter')
  })

  test('toggles toolbar default expanded', async ({ page }) => {
    await openSettingsGroup(page, 'Keyboard')
    const toggle = page.getByRole('switch', { name: 'Toolbar default expanded' })
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    expect((await storedSettings(page)).toolbarDefaultExpanded).toBe(true)
  })

  test('toggles disable context menu', async ({ page }) => {
    await openSettingsGroup(page, 'Terminal')
    const toggle = page.getByRole('switch', { name: 'Disable right-click menu' })
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    expect((await storedSettings(page)).disableContextMenu).toBe(false)
  })

  test('disable context menu setting persists after reload', async ({ page }) => {
    await openSettingsGroup(page, 'Terminal')
    await page.getByRole('switch', { name: 'Disable right-click menu' }).click()
    await page.keyboard.press('Escape')
    await page.reload()
    await waitForTerminal(page)

    await openSettingsGroup(page, 'Terminal')
    await expect(
      page.getByRole('switch', { name: 'Disable right-click menu' }),
    ).toHaveAttribute('aria-checked', 'false')
  })

  test('changes poll interval', async ({ page }) => {
    await openSettingsGroup(page, 'Sidebar & tabs')
    await page.getByRole('combobox', { name: 'Session poll interval' }).selectOption('30')
    await expect.poll(async () => (await storedSettings(page)).pollInterval).toBe(30)
  })

  test('poll interval persists after reload', async ({ page }) => {
    await openSettingsGroup(page, 'Sidebar & tabs')
    await page.getByRole('combobox', { name: 'Session poll interval' }).selectOption('60')
    await page.keyboard.press('Escape')
    await page.reload()
    await waitForTerminal(page)

    await openSettingsGroup(page, 'Sidebar & tabs')
    await expect(page.getByRole('combobox', { name: 'Session poll interval' })).toHaveValue('60')
  })

  test('preferences persist after page reload', async ({ page }) => {
    await openSettingsGroup(page, 'Keyboard')
    await imeRadio(page).click()
    await page.keyboard.press('Escape')
    await page.reload()
    await waitForTerminal(page)

    await openSettingsGroup(page, 'Keyboard')
    await expect(imeRadio(page)).toHaveAttribute('aria-checked', 'true')
  })
})

test.describe('clear cache button', () => {
  test('shows the clear cache item in the menu', async ({ page }) => {
    await page.goto('/')
    await waitForTerminal(page)
    await openMenu(page)
    await expect(page.getByRole('menuitem', { name: 'Clear cache & reload' })).toBeVisible()
  })
})

test.describe('help sheet', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/')
    await waitForTerminal(page)
    await openFromMenu(page, 'Help')
  })

  test('opens the usage guide from the menu', async ({ page }) => {
    await expect(page.getByRole('dialog', { name: 'Usage Guide' })).toBeVisible()
  })

  test('opens on the shortcuts, with no touch gestures on a desktop layout', async ({ page }) => {
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('radio', { name: 'Shortcuts' })).toBeChecked()
    await expect(dialog.getByRole('radio', { name: 'Gestures' })).toHaveCount(0)
    await expect(dialog).not.toContainText('Swipe')
    await dialog.getByRole('radio', { name: 'Toolbar' }).click()
    await expect(dialog).toContainText('Ctrl')
  })

  test('closes on the close button', async ({ page }) => {
    await page.getByRole('dialog').getByRole('button', { name: 'Close' }).click()
    await expect(page.getByRole('dialog')).toBeHidden()
  })
})

test.describe('sidebar collapse', () => {
  test.beforeEach(async ({ page }) => {
    await reloadFresh(page)
  })

  test('sidebar collapse and expand toggle works', async ({ page }) => {
    const collapseBtn = page.getByRole('button', { name: 'Collapse sidebar' })
    await collapseBtn.click()
    await expect(page.getByRole('button', { name: 'Expand sidebar' })).toBeVisible()
    await page.getByRole('button', { name: 'Expand sidebar' }).click()
    await expect(collapseBtn).toBeVisible()
  })

  test('sidebar collapse state persists after reload', async ({ page }) => {
    await page.getByRole('button', { name: 'Collapse sidebar' }).click()
    await page.reload()
    await waitForTerminal(page)
    await expect(page.getByRole('button', { name: 'Expand sidebar' })).toBeVisible()
  })
})

test.describe('fullscreen toggle', () => {
  test('fullscreen and the palette are in the desktop menu', async ({ page }) => {
    await page.goto('/')
    await waitForTerminal(page)
    await expect(page.getByRole('button', { name: 'Enter fullscreen' })).toHaveCount(0)
    await page.getByRole('button', { name: /^More/ }).click()
    await expect(page.getByRole('menuitem', { name: /Enter fullscreen/ })).toBeVisible()
    await page.getByRole('menuitem', { name: /Command palette/ }).click()
    await expect(page.getByRole('dialog').filter({ has: page.getByRole('combobox') })).toBeVisible()
  })
})

test.describe('sidebar scroll', () => {
  test.beforeEach(async ({ page }) => {
    await reloadFresh(page)
  })

  test('sidebar scrolls when many sessions added', async ({ page }) => {
    const tag = Date.now()
    for (let i = 0; i < 8; i++) {
      await page.click('button[title="Add new session"]')
      await page.waitForSelector('input[placeholder="Session name"]', { timeout: 3000 })
      await page.fill('input[placeholder="Session name"]', `s${tag}-${i}`)
      await page.getByRole('button', { name: 'Add', exact: true }).click()
      await page.waitForTimeout(300)
    }

    const sidebar = page.locator('aside')
    await expect(sidebar).toBeVisible()
    await expect(sidebar).toContainText(`s${tag}-0`)
  })
})

test.describe('mobile layout', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })

  // Before the redesign the terminal got 674px at 390x844: a header, a key
  // toolbar and a bottom navigation shared the rest.
  const BEFORE_REDESIGN_PX = 674

  for (const style of ['terminal', 'native', 'neutral'] as const) {
    test(`the terminal is taller than before the redesign (${style})`, async ({ page }) => {
      await page.addInitScript((s) => {
        localStorage.setItem(
          'termote-settings',
          JSON.stringify({ uiStyle: s }),
        )
      }, style)
      await page.goto('/')
      await waitForTerminal(page)
      const height = await page
        .getByTestId('terminal-view')
        .evaluate((el) => el.getBoundingClientRect().height)
      test.info().annotations.push({ type: 'terminal height', description: `${style}: ${height}px` })
      expect(height).toBeGreaterThan(BEFORE_REDESIGN_PX)
    })
  }

  test('the Extra keys button is pinned and opens the expanded rows with Actions', async ({ page }) => {
    await page.goto('/')
    await waitForTerminal(page)

    const more = page.getByRole('button', { name: 'Extra keys' })
    await expect(more).toHaveAttribute('aria-expanded', 'false')
    await more.click()
    await expect(more).toHaveAttribute('aria-expanded', 'true')
    const actions = page.getByRole('group', { name: 'Actions' })
    await expect(actions.getByRole('button', { name: 'Clear line' })).toBeVisible()
    await more.click()
    await expect(actions).toBeHidden()

    // The bottom row scrolls under a pinned button that stays on screen; the
    // end still hiding keys fades
    const scroller = page.getByTestId('toolbar-scroller')
    const mask = () =>
      scroller.evaluate((el) => {
        const style = getComputedStyle(el)
        return style.maskImage || style.webkitMaskImage
      })
    // Browsers report transparent as rgba(0, 0, 0, 0)
    const clear = 'rgba\\(0, 0, 0, 0\\)'
    await expect.poll(mask).toMatch(new RegExp(`^linear-gradient\\(to right, rgb\\(0, 0, 0\\).*${clear}\\)$`))
    const before = await more.boundingBox()
    await scroller.evaluate((el) => {
      el.scrollLeft = el.scrollWidth
    })
    const after = await more.boundingBox()
    expect(after).toEqual(before)
    expect(after!.x + after!.width).toBeLessThanOrEqual(390)
    await expect.poll(mask).toMatch(new RegExp(`^linear-gradient\\(to right, ${clear}.*rgb\\(0, 0, 0\\)\\)$`))
  })
})

test.describe('history list on a short screen', () => {
  // About what stays visible above an iPhone keyboard
  test.use({ viewport: { width: 390, height: 420 }, isMobile: true, hasTouch: true })

  test('fits between the top of the app and the toolbar', async ({ page }) => {
    await page.addInitScript(() => {
      localStorage.setItem(
        'termote-command-history',
        JSON.stringify(Array.from({ length: 30 }, (_, i) => ({ id: `${i}`, text: `cmd ${i}`, timestamp: i }))),
      )
    })
    await page.goto('/')
    await waitForTerminal(page)
    await page.getByRole('button', { name: 'Extra keys' }).click()
    await page.locator('[data-key="HistoryToggle"]').click()
    const search = page.getByRole('textbox', { name: 'Search command history' })
    await expect(search).toBeVisible()
    const box = (await search.boundingBox())!
    expect(box.y).toBeGreaterThanOrEqual(0)
    const toolbarTop = (await page.getByTestId('toolbar-scroller').boundingBox())!.y
    const list = (await page.getByRole('listbox').boundingBox())!
    expect(list.y + list.height).toBeLessThanOrEqual(toolbarTop)
  })
})

test.describe('desktop toolbar', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test('the bottom row fits, so it does not fade', async ({ page }) => {
    await page.goto('/')
    await waitForTerminal(page)
    const scroller = page.getByTestId('toolbar-scroller')
    await expect(scroller).toBeVisible()
    const mask = await scroller.evaluate((el) => {
      const style = getComputedStyle(el)
      return style.maskImage || style.webkitMaskImage
    })
    expect(mask).toBe('none')
  })
})

test.describe('settings on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })

  test.beforeEach(async ({ page }) => {
    await reloadFresh(page)
  })

  const dialog = (page: Page) => page.getByRole('dialog')
  const list = (page: Page) => page.getByRole('navigation', { name: 'Settings groups' })
  const back = (page: Page) => page.getByRole('button', { name: 'Back to Settings' })

  test('opens at the list, one group at a time, and ‹ goes back', async ({ page }) => {
    await openFromMenu(page, 'Settings')
    await expect(list(page)).toBeVisible()
    await expect(page.getByRole('radiogroup')).toHaveCount(0)

    await list(page).getByRole('button', { name: 'Keyboard' }).click()
    await expect(dialog(page)).toHaveAccessibleName('Keyboard')
    await expect(list(page)).toHaveCount(0)
    await expect(page.getByRole('radio', { name: 'Send + Enter' })).toBeVisible()
    await expect(page.getByRole('region')).toHaveCount(1)

    await back(page).click()
    await expect(list(page)).toBeVisible()
    await expect(list(page).getByRole('button', { name: 'Keyboard' })).toBeFocused()
    // Nothing wider than the screen
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  })

  test('Back of the browser leaves a group for the list, not the page', async ({ page }) => {
    const url = page.url()
    await openFromMenu(page, 'Settings')
    await list(page).getByRole('button', { name: 'Sidebar & tabs' }).click()
    await expect(back(page)).toBeVisible()
    await page.goBack()
    await expect(list(page)).toBeVisible()
    await expect(dialog(page)).toHaveAccessibleName('Settings')
    expect(page.url()).toBe(url)
  })

  test('closed from inside a group, it leaves no entry behind', async ({ page }) => {
    const length = await page.evaluate(() => history.length)
    await openFromMenu(page, 'Settings')
    // In and out of several groups, then closed from inside one
    for (const group of ['Appearance', 'Keyboard', 'Terminal', 'Sidebar & tabs']) {
      await list(page).getByRole('button', { name: group }).click()
      await back(page).click()
      await expect(list(page)).toBeVisible()
    }
    await list(page).getByRole('button', { name: 'Files' }).click()
    await dialog(page).getByRole('button', { name: 'Close' }).click()
    await expect(dialog(page)).toBeHidden()
    await expect.poll(() => page.evaluate(() => history.state?.termoteViewer)).toBeUndefined()
    // One entry at most stays ahead, for Forward
    expect(await page.evaluate(() => history.length)).toBeLessThanOrEqual(length + 1)
    // The first Back is not spent on an entry Settings left: it leaves the
    // app for the page before it, as if Settings had never opened
    const origin = new URL(page.url()).origin
    await page.goBack()
    await expect.poll(() => page.url()).not.toContain(origin)
  })

  test('picks the colour mode in Appearance', async ({ page }) => {
    await openFromMenu(page, 'Settings')
    await list(page).getByRole('button', { name: 'Appearance' }).click()
    await page.getByRole('radiogroup', { name: 'Color mode' }).getByRole('radio', { name: 'Dark' }).click()
    await expect(page.locator('html')).toHaveClass(/\bdark\b/)
    await back(page).click()
    await expect(list(page).getByRole('button', { name: 'Appearance' })).toContainText('Dark')
  })
})

test.describe('settings rail on desktop in Vietnamese', () => {
  test.use({ viewport: { width: 1280, height: 800 }, locale: 'vi-VN' })

  test('no group name spills out of its button', async ({ page }) => {
    await reloadFresh(page)
    await page.getByRole('button', { name: 'Tùy chọn khác' }).click()
    await page.getByRole('menuitem', { name: 'Cài đặt' }).click()
    const rail = page.getByRole('navigation', { name: 'Các nhóm cài đặt' })
    await expect(rail).toBeVisible()
    for (const button of await rail.getByRole('button').all()) {
      const { height, scroll } = await button.evaluate((b) => ({
        height: b.clientHeight,
        scroll: b.scrollHeight,
      }))
      expect(height, (await button.textContent()) ?? '').toBeGreaterThanOrEqual(scroll)
    }
  })
})
