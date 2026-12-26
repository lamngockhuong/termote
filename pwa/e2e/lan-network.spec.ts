import { expect, type Page, test } from './fixtures'

// LAN access on in a network that is not trusted. The suite's server has LAN
// access off: what the server says of its networks is set in the answers the
// page reads, and a change is answered here, never sent.
interface Lan {
  id: string
  trust: 'ok' | 'unidentified' | 'local_only'
  noAuth: boolean
  blocking: boolean
}

const UNKNOWN: Lan = { id: 'net-1', trust: 'ok', noAuth: false, blocking: false }

let lan: Lan | undefined
let block: boolean
let networks: { id: string; subnet: string; addedAt: string; inUse: boolean }[]
let posts: string[]

const view = () => ({
  state: lan ? 'unknown' : 'trusted',
  ...lan,
  block,
  fileUnusable: false,
  networks,
  unidentified: [{ card: 'tun0', subnet: '203.0.113.0/24' }],
})

test.beforeEach(async ({ page }) => {
  lan = UNKNOWN
  block = false
  networks = [{ id: 'a1', subnet: '198.51.100.0/24', addedAt: '2026-12-01T09:00:00Z', inUse: false }]
  posts = []
  await page.route(/\/api\/mux\/snapshot(\?|$)/, async (route) => {
    const res = await route.fetch()
    await route.fulfill({ response: res, json: { ...(await res.json()), lanNetwork: lan } })
  })
  await page.route('**/api/mux/lan-network', (route) => route.fulfill({ json: view() }))
  await page.route('**/api/mux/lan-network/trust', (route) => {
    const { id } = route.request().postDataJSON()
    posts.push(id)
    if (id !== lan?.id) {
      return route.fulfill({ status: 409, json: { error: 'x', code: 'network_changed' } })
    }
    lan = undefined
    return route.fulfill({ json: view() })
  })
})

const banner = (page: Page) => page.getByRole('status').filter({ hasText: /LAN access is on|refuses other devices/ })

async function openLanSettings(page: Page) {
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  await page
    .getByRole('navigation', { name: 'Settings groups' })
    .getByRole('button', { name: 'LAN network' })
    .click()
}

for (const [device, viewport] of [
  ['phone', { width: 390, height: 844 }],
  ['desktop', { width: 1280, height: 800 }],
] as const) {
  test.describe(`LAN network on a ${device}`, () => {
    test.use({ viewport, ...(device === 'phone' ? { isMobile: true, hasTouch: true } : {}) })

    test('the banner trusts the network, its buttons all in sight', async ({ page }) => {
      await page.goto('/')
      await expect(banner(page)).toHaveAttribute('data-variant', 'warning')
      for (const name of ['Later', 'Turn LAN off', 'Trust this network']) {
        const box = await banner(page).getByRole('button', { name }).boundingBox()
        expect(box, name).not.toBeNull()
        expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(viewport.width)
      }
      // The machine moves to another network as the button is pressed: that
      // one's banner shows, and is not trusted by itself
      const seen = page.waitForResponse('**/api/mux/lan-network/trust')
      await page.route(
        '**/api/mux/lan-network/trust',
        (route) => {
          lan = { ...UNKNOWN, id: 'net-2' }
          return route.fallback()
        },
        { times: 1 },
      )
      await banner(page).getByRole('button', { name: 'Trust this network' }).click()
      expect((await seen).status()).toBe(409)
      await expect(page.getByText('The machine is on another network now')).toBeVisible()
      await expect(banner(page).getByRole('button', { name: 'Trust this network' })).toBeEnabled()
      expect(posts).toEqual(['net-1'])
      await banner(page).getByRole('button', { name: 'Trust this network' }).click()
      await expect(banner(page)).toHaveCount(0)
      expect(posts).toEqual(['net-1', 'net-2'])
    })

    test('Later holds over a reload, for that network only', async ({ page }) => {
      await page.goto('/')
      await banner(page).getByRole('button', { name: 'Later' }).click()
      await expect(banner(page)).toHaveCount(0)
      const read = page.waitForResponse(/\/api\/mux\/snapshot/)
      await page.reload()
      await read
      await expect(page.getByRole('button', { name: 'More' })).toBeVisible()
      await expect(banner(page)).toHaveCount(0)
      lan = { ...UNKNOWN, id: 'net-2', noAuth: true }
      await expect(banner(page)).toHaveAttribute('data-variant', 'danger', { timeout: 15_000 })
      await expect(banner(page).getByRole('button', { name: 'Later' })).toHaveCount(0)
    })

    test('Turn LAN off shows the command', async ({ page }) => {
      await page.goto('/')
      await banner(page).getByRole('button', { name: 'Turn LAN off' }).click()
      const dialog = page.getByRole('dialog', { name: 'Turn LAN access off' })
      await expect(dialog).toContainText('termote restart --lan=false')
      await expect(dialog.getByRole('button', { name: 'Copy the command' })).toBeVisible()
      // The page is open at 127.0.0.1: nothing cuts it off
      await expect(dialog.getByRole('note')).toHaveCount(0)
    })

    test('Settings blocks, stops trusting, and says when there was no answer', async ({ page }) => {
      await page.route('**/api/mux/lan-network/block', (route) => {
        block = route.request().postDataJSON().enabled
        if (lan) lan = { ...lan, blocking: block }
        return route.fulfill({ json: view() })
      })
      await page.route('**/api/mux/lan-network/trusted/a1', (route) => {
        networks = []
        return route.fulfill({ json: view() })
      })
      await page.goto('/')
      await openLanSettings(page)
      await expect(page.getByText('tun0')).toBeVisible()
      const toggle = page.getByRole('switch', { name: 'Block other devices on unknown networks' })
      await toggle.click()
      await expect(toggle).toBeChecked()
      await page.getByRole('button', { name: 'Stop trusting 198.51.100.0/24' }).click()
      await expect(page.getByText('No trusted network yet.')).toBeVisible()
      // No connection any more. The page is open at 127.0.0.1, which is
      // never refused: not told as blocked
      await page.route('**/api/mux/lan-network**', (route) => route.abort('connectionreset'))
      await page.route('**/api/mux/lan-network/block', (route) => route.abort('connectionreset'))
      await toggle.click()
      await expect(page.getByText('Termote did not answer, so the change may not have been made.')).toBeVisible()
    })
  })
}

test('a server that says nothing of its networks shows nothing', async ({ page }) => {
  lan = undefined
  await page.route('**/api/mux/lan-network', (route) => route.fulfill({ status: 404, json: { error: 'not found' } }))
  const asked = page.waitForResponse('**/api/mux/lan-network')
  await page.goto('/')
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  await asked
  const groups = page.getByRole('navigation', { name: 'Settings groups' })
  await expect(groups.getByRole('button', { name: 'Machines' })).toBeVisible()
  await expect(groups.getByRole('button', { name: 'LAN network' })).toHaveCount(0)
  await expect(banner(page)).toHaveCount(0)
})
