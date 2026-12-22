import { type APIRequestContext, type Browser, expect, type Page, test } from './fixtures'
import { WELCOME_VERSION } from '../src/utils/welcome'

// Settings > Devices & sign-in > Signed-in browsers, against a server with sign-in on: the e2e
// CI job's second server (TERMOTE_PASS, its own port), as devices.spec.ts.
// Without TERMOTE_E2E_AUTH=1 the spec skips.
const enabled = process.env.TERMOTE_E2E_AUTH === '1'
const user = process.env.TERMOTE_USER || 'admin'
const pass = process.env.TERMOTE_PASS ?? ''

interface Signin {
  id: string
  via: string
  userAgent: string
  current: boolean
}

// The sign-ins as the CLI reads them: Basic auth, which makes no session.
async function signins(request: APIRequestContext): Promise<Signin[]> {
  const res = await request.get('/api/mux/signins')
  expect(res.status(), await res.text()).toBe(200)
  return ((await res.json()) as { sessions: Signin[] }).sessions
}

// A browser named by its User-Agent: the list shows the first word of one
// it does not know (`tag`), so each test finds its own rows.
async function browserNamed(
  browser: Browser,
  baseURL: string | undefined,
  tag: string,
  basic = false,
): Promise<Page> {
  const context = await browser.newContext({
    baseURL,
    userAgent: `${tag}/1.0`,
    // Sent on every request, page loads included, as a browser opening a
    // user:pass@ link does (httpCredentials waits for a challenge, which a
    // page load never gets: it gets the sign-in form).
    ...(basic
      ? { extraHTTPHeaders: { Authorization: `Basic ${Buffer.from(`${user}:${pass}`).toString('base64')}` } }
      : {}),
  })
  // The first-visit welcome screen would cover the page
  await context.addInitScript((version) => {
    localStorage.setItem('termote-settings', JSON.stringify({ welcomeSeenVersion: version }))
  }, WELCOME_VERSION)
  return context.newPage()
}

// Signs page in on the server's sign-in form and waits for the terminal.
async function signIn(page: Page) {
  await page.goto('/login')
  await page.getByLabel('Username').fill(user)
  await page.getByLabel('Password').fill(pass)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
}

async function openSignins(page: Page) {
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  await page
    .getByRole('navigation', { name: 'Settings groups' })
    .getByRole('button', { name: 'Devices & sign-in' })
    .click()
  return page.getByRole('list', { name: 'Signed-in browsers' })
}

const tagOf = (name: string) => `e2e${name}${Math.random().toString(36).slice(2, 8)}`

test.describe('signed-in browsers', () => {
  test.skip(!enabled, 'needs TERMOTE_E2E_AUTH=1 and a server with sign-in on (TERMOTE_PASS)')

  const opened: Page[] = []
  test.afterEach(async () => {
    for (const p of opened.splice(0)) await p.context().close()
  })

  test('signing another browser out sends it to the sign-in page', async ({ browser, baseURL }) => {
    const mine = tagOf('mine')
    const other = tagOf('other')
    const a = await browserNamed(browser, baseURL, mine)
    const b = await browserNamed(browser, baseURL, other)
    opened.push(a, b)
    await signIn(a)
    await signIn(b)

    const list = await openSignins(a)
    await expect(list.getByRole('listitem').filter({ hasText: mine })).toContainText('This browser')
    await expect(list.getByRole('listitem').filter({ hasText: other })).not.toContainText('This browser')
    await a.getByRole('button', { name: `Sign out ${other}`, exact: true }).click()
    await a.getByRole('button', { name: 'Sign out', exact: true }).click()
    await expect(a.getByRole('status').filter({ hasText: 'Signed out' })).toHaveText(`Signed out ${other}`)
    await expect(list.getByRole('listitem').filter({ hasText: other })).toHaveCount(0)

    // The next read of the other browser is refused: its page signs in again.
    await expect(b).toHaveURL(/\/login/, { timeout: 20000 })
    // This one stays signed in.
    expect((await a.request.get('/api/mux/snapshot')).status()).toBe(200)
  })

  test('Sign out all others keeps only this browser', async ({ browser, baseURL, request }) => {
    const mine = tagOf('keep')
    const a = await browserNamed(browser, baseURL, mine)
    const b = await browserNamed(browser, baseURL, tagOf('b'))
    const c = await browserNamed(browser, baseURL, tagOf('c'))
    opened.push(a, b, c)
    for (const p of [a, b, c]) await signIn(p)

    await openSignins(a)
    await a.getByRole('button', { name: 'Sign out all others' }).click()
    await a.getByRole('button', { name: 'Sign out', exact: true }).click()
    await expect(a.getByRole('status').filter({ hasText: 'Signed out' })).toContainText('other browser')
    await expect(b).toHaveURL(/\/login/, { timeout: 20000 })
    await expect(c).toHaveURL(/\/login/, { timeout: 20000 })

    const left = await signins(request)
    expect(left.map((s) => s.userAgent)).toEqual([`${mine}/1.0`])
    expect((await a.request.get('/api/mux/snapshot')).status()).toBe(200)
  })

  test('a browser signed in with Basic auth is listed, the CLI never is', async ({
    browser,
    baseURL,
    request,
  }) => {
    const tag = tagOf('basic')
    const page = await browserNamed(browser, baseURL, tag, true)
    opened.push(page)
    await page.goto('/')
    await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })

    const before = await signins(request)
    const mine = before.find((s) => s.userAgent === `${tag}/1.0`)
    expect(mine?.via).toBe('basic')
    // The reads above went with Basic auth and no browser headers.
    expect(await signins(request)).toHaveLength(before.length)

    // Signed out from the CLI's side; a client sending the password on every
    // request signs in again, which the Settings note says.
    const del = await request.delete(`/api/mux/signins/${mine?.id}`, {
      headers: { 'Content-Type': 'application/json' },
    })
    expect(del.status()).toBe(200)
    expect((await signins(request)).some((s) => s.id === mine?.id)).toBe(false)
  })

  // Two tabs of one browser, signed in, with tabs, a draft and a view kept
  // for a pane as the Files view writes them
  async function twoTabsWithRecords(browser: Browser, baseURL: string | undefined, tag: string) {
    const a = await browserNamed(browser, baseURL, tagOf(tag))
    opened.push(a)
    await signIn(a)
    const b = await a.context().newPage()
    await b.goto('/')
    await b.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
    await a.evaluate(() => {
      const r = (more: object) => JSON.stringify({ v: 1, pane: '@1', group: 'main', savedAt: Date.now(), ...more })
      localStorage.setItem('termote-files-tabs:i:@1', r({ state: { tabs: [] } }))
      localStorage.setItem('termote-changes-tabs:i:@1', r({ state: { tabs: [] } }))
      localStorage.setItem('termote-file-drafts:i:@1:a.md', r({ editedAt: Date.now(), draft: {} }))
      localStorage.setItem('termote-pane-view:i:@1', r({ view: { view: 'files' } }))
    })
    return { a, b }
  }
  const keptIn = (p: Page) =>
    p.evaluate(() =>
      Object.keys(localStorage)
        .filter((k) => /^termote-(files-tabs|changes-tabs|file-drafts|pane-view):/.test(k))
        .sort(),
    )
  const KEPT = [
    'termote-changes-tabs:i:@1',
    'termote-file-drafts:i:@1:a.md',
    'termote-files-tabs:i:@1',
    'termote-pane-view:i:@1',
  ]

  test('Log out keeps what the app kept on the device, in every tab', async ({ browser, baseURL }) => {
    const { a, b } = await twoTabsWithRecords(browser, baseURL, 'keep')
    await a.getByRole('button', { name: 'More' }).click()
    await a.getByRole('menuitem', { name: 'Log out', exact: true }).click()
    await a.waitForURL(/\/login/)
    expect(await keptIn(a)).toEqual(KEPT)
    // The other tab was told: it stops writing and removes nothing
    await b.waitForTimeout(700)
    await b.evaluate(() => window.dispatchEvent(new Event('pagehide')))
    expect(await keptIn(b)).toEqual(KEPT)
    expect(await b.evaluate(() => localStorage.getItem('termote-signed-out-keep'))).not.toBeNull()
    expect(await b.evaluate(() => localStorage.getItem('termote-signed-out'))).toBeNull()
  })

  test('Log out and clear this device removes what the app kept on the device, in every tab', async ({ browser, baseURL }) => {
    const { a, b } = await twoTabsWithRecords(browser, baseURL, 'clear')
    await a.getByRole('button', { name: 'More' }).click()
    await a.getByRole('menuitem', { name: 'Log out and clear this device' }).click()
    await a.waitForURL(/\/login/)
    expect(await keptIn(a)).toEqual([])
    expect(await a.evaluate(() => localStorage.getItem('termote-sessions'))).toBeNull()
    // The other tab was told: it writes nothing back
    await b.waitForTimeout(700)
    await b.evaluate(() => window.dispatchEvent(new Event('pagehide')))
    expect(await keptIn(b)).toEqual([])
    expect(await b.evaluate(() => localStorage.getItem('termote-signed-out'))).not.toBeNull()
  })

  // Drafts as Chat (with its time, and as a version without times kept one)
  // and a review keep them for a pane, in this tab's sessionStorage
  const keepDrafts = (p: Page) =>
    p.evaluate(() => {
      const at = Date.now()
      sessionStorage.setItem('termote-chat-draft:%999', 'unsent message')
      sessionStorage.setItem('termote-chat-draft-at:%999', String(at))
      sessionStorage.setItem('termote-chat-draft:%998', 'unsent, no time')
      const c = { id: 'c', root: '/r', path: 'a.ts', source: 'file', start: 1, end: 1, quote: 'line', text: 'why?', at }
      sessionStorage.setItem('termote-review:%999', JSON.stringify({ v: 1, comments: [c] }))
    })
  const draftsIn = (p: Page) =>
    p.evaluate(() =>
      Object.keys(sessionStorage)
        .filter((k) => /^termote-(chat-draft|chat-draft-at|review):/.test(k))
        .sort(),
    )
  const DRAFTS = [
    'termote-chat-draft-at:%999',
    'termote-chat-draft:%998',
    'termote-chat-draft:%999',
    'termote-review:%999',
  ]
  const logOut = async (p: Page, item: string) => {
    await p.getByRole('button', { name: 'More' }).click()
    await p.getByRole('menuitem', { name: item, exact: true }).click()
    await p.waitForURL(/\/login/)
  }

  test('a tab on the sign-in page forgets its drafts once another cleared the device', async ({ browser, baseURL }) => {
    const { a, b } = await twoTabsWithRecords(browser, baseURL, 'drafts')
    await keepDrafts(b)
    // A plain Log out keeps them for the next sign-in in that tab
    await logOut(b, 'Log out')
    await signIn(b)
    expect(await draftsIn(b)).toEqual(DRAFTS)

    // On the sign-in page, which runs no script, while the other tab clears
    await logOut(b, 'Log out')
    // The session was that tab's too: it goes to the sign-in page on its own
    await a.waitForURL(/\/login/)
    await signIn(a)
    await logOut(a, 'Log out and clear this device')
    await signIn(b)
    await expect.poll(() => draftsIn(b)).toEqual([])
    // What is written after the clear stays, over a load too
    await b.evaluate(() => {
      sessionStorage.setItem('termote-chat-draft:%999', 'new message')
      sessionStorage.setItem('termote-chat-draft-at:%999', String(Date.now()))
    })
    await b.reload()
    await b.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
    expect(await draftsIn(b)).toEqual(['termote-chat-draft-at:%999', 'termote-chat-draft:%999'])
  })
})
