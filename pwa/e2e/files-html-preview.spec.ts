import { execFileSync } from 'node:child_process'
import { mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Page, test } from './fixtures'
import { expectHeaderPressed, pressHeaderAction } from './header-actions'

// An HTML file previewed in Files: a frame sandboxed without
// allow-same-origin, under the server's preview policy, scripts off until
// the user runs them in that tab. Two panes of the server's tmux share a
// throwaway repo (as document-preview.spec). What the frame's policy blocks
// is what this spec checks: the fixture leaves out the frame's violations
// only, a violation of the app's page still fails a test.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'

const tmux = (...args: string[]) => execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })

// Each probe writes what it could do into #ran once its fetch settles
const PROBE = `<!doctype html><html><head><meta charset="utf-8"><title>probe</title></head><body>
<p id="ran">not run</p>
<p><a id="away" href="about:blank">away</a></p>
<script>
const r = { href: location.href }
try { r.cookie = document.cookie } catch (e) { r.cookie = 'threw' }
try { r.parent = parent.document ? 'read' : 'none' } catch (e) { r.parent = 'threw' }
try { r.open = window.open('about:blank') === null ? 'null' : 'window' } catch (e) { r.open = 'threw' }
try { top.location.href = '/#/moved'; r.top = 'tried' } catch (e) { r.top = 'threw' }
try {
  localStorage.setItem('k', 'v'); sessionStorage.s = 'w'
  r.storage = localStorage.getItem('k') + sessionStorage.getItem('s') + localStorage.length
} catch (e) { r.storage = 'threw' }
fetch('/api/mux/health').then(() => { r.fetch = 'read' }, () => { r.fetch = 'refused' })
  .finally(() => { document.getElementById('ran').textContent = 'ran ' + JSON.stringify(r) })
</script></body></html>`

test.describe('HTML file preview', () => {
  test.skip(!socket || process.platform !== 'linux', 'needs TMUX_SOCKET of the server under test (Linux)')
  test.describe.configure({ mode: 'serial' })
  test.use({ htmlPreviewViolations: true })

  let repo = ''
  const windows: string[] = []
  const links: string[] = []

  test.beforeAll(async ({ playwright }, testInfo) => {
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    const snap = await (await api.get('/api/mux/snapshot')).json()
    test.skip(!snap.caps.htmlPreview, 'the backend offers no HTML preview')

    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-html-'))
    execFileSync('git', ['-C', repo, 'init', '-q', '-b', 'main'])
    writeFileSync(path.join(repo, 'probe.html'), PROBE)

    for (const n of [1, 2]) {
      const name = `html-${n}-${Date.now()}`
      windows.push(
        tmux(
          'new-window', '-d', '-P', '-F', '#{window_id}', '-t', `${tmuxSession}:`, '-n', name, '-c', repo, 'bash',
        ).trim(),
      )
      let tab: { id: string } | undefined
      let group: { id: string } | undefined
      await expect(async () => {
        const s = await (await api.get('/api/mux/snapshot')).json()
        group = s.groups.find((g: { tabs: { name: string }[] }) => g.tabs.some((t) => t.name === name))
        tab = group?.tabs.find((t: { name: string }) => t.name === name) as { id: string } | undefined
        expect(tab).toBeDefined()
      }).toPass()
      links.push(`#/s/${encodeURIComponent(group!.id)}/${encodeURIComponent(tab!.id)}?view=files`)
    }
    await api.dispose()
  })

  test.afterAll(() => {
    for (const w of windows) {
      try {
        tmux('kill-window', '-t', w)
      } catch {
        // Already gone
      }
    }
    if (repo) rmSync(repo, { recursive: true, force: true })
  })

  const frameName = 'Preview of probe.html'

  // probe.html open in pane n's Files, previewed. The hash moves within the
  // app: what the app keeps in memory stays.
  async function preview(page: Page, n: number, reload = true) {
    await page.setViewportSize({ width: 1280, height: 800 })
    if (reload) await page.goto(`/${links[n]}`)
    else await page.evaluate((h) => (location.hash = h), links[n])
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'probe.html' }).click()
    return panel
  }

  test('scripts stay off by default, and the frame is not the app', async ({ page }) => {
    const panel = await preview(page, 0)
    // The source first
    await expectHeaderPressed(page, panel, 'Preview', false)
    await expect(panel.getByTitle(frameName)).toHaveCount(0)
    await pressHeaderAction(page, panel, 'Preview')
    await expect(panel.getByText("HTML preview: the file's content, not Termote")).toBeVisible()
    await expect(panel.getByText('Scripts: off')).toBeVisible()
    const frameEl = panel.getByTitle(frameName)
    await expect(frameEl).toHaveAttribute('sandbox', '')
    const frame = page.frameLocator(`iframe[title="${frameName}"]`)
    await expect(frame.locator('#ran')).toHaveText('not run')
    // Still so a moment later: no script ran
    await page.waitForTimeout(500)
    await expect(frame.locator('#ran')).toHaveText('not run')

    // The route's headers: one policy, the preview's, never the app's DENY
    const src = (await frameEl.getAttribute('src')) as string
    expect(src).toMatch(/\/files\/html\?/)
    expect(src).not.toContain('scripts=1')
    // The root is named by an id, never by its path; another one is refused
    const query = new URL(src, page.url()).searchParams
    expect(query.get('rootId')).toMatch(/^[\w-]{22}$/)
    expect(query.has('root')).toBe(false)
    const moved = await page.request.get(src.replace(/rootId=[\w-]+/, 'rootId=another'))
    expect(moved.status()).toBe(409)
    expect(((await moved.json()) as { root: string }).root).toBe(realpathSync(repo))
    const res = await page.request.get(src)
    expect(res.status()).toBe(200)
    const csp = res.headersArray().filter((h) => h.name.toLowerCase() === 'content-security-policy')
    expect(csp).toHaveLength(1)
    expect(csp[0].value).toMatch(/^sandbox; default-src 'none';/)
    expect(csp[0].value).toContain("frame-ancestors 'self'")
    expect(res.headers()['x-frame-options']).toBeUndefined()
    expect(res.headers()['content-type']).toMatch(/^text\/html/)

    // Typed into the address bar (not same-site), the server refuses it
    const typed = await page.context().newPage()
    const refused = await typed.goto(src)
    expect(refused?.status()).toBe(403)
    await expect(typed.locator('#ran')).toHaveCount(0)
    await typed.close()
    // Opened by the app in a tab of its own, it stays sandboxed: no script runs
    const [alone] = await Promise.all([
      page.context().waitForEvent('page'),
      page.evaluate((u) => void window.open(u, '_blank'), src),
    ])
    await expect(alone.locator('#ran')).toHaveText('not run')
    await alone.waitForTimeout(500)
    await expect(alone.locator('#ran')).toHaveText('not run')
    await alone.close()
  })

  test('scripts run isolated from the app, in that tab only', async ({ page, context }) => {
    const panel = await preview(page, 0)
    await pressHeaderAction(page, panel, 'Preview')
    const before = page.url()
    const pages = context.pages().length
    await panel.getByRole('button', { name: 'Run scripts' }).click()
    await expect(panel.getByText('Scripts: running (isolated)')).toBeVisible()
    await expect(panel.getByRole('button', { name: 'Stop scripts' })).toHaveAttribute('aria-pressed', 'true')
    await expect(panel.getByTitle(frameName)).toHaveAttribute('sandbox', 'allow-scripts')
    const ran = page.frameLocator(`iframe[title="${frameName}"]`).locator('#ran')
    await expect(ran).toHaveText(/^ran /)
    const r = JSON.parse(((await ran.textContent()) as string).slice(4))
    // An opaque origin: no cookie of the app, no parent, no request, no popup
    expect(['threw', '']).toContain(r.cookie)
    expect(r.parent).toBe('threw')
    expect(r.fetch).toBe('refused')
    expect(r.open).toBe('null')
    // Its own address tells the file's path in the folder, not the folder's
    expect(r.href).toContain('path=probe.html')
    expect(decodeURIComponent(r.href)).not.toContain(path.basename(repo))
    // A Storage of the frame's own, where the sandbox refuses the browser's
    expect(r.storage).toBe('vw1')
    expect(page.url()).toBe(before)
    expect(context.pages()).toHaveLength(pages)

    // The other pane's preview of the same file runs none
    const other = await preview(page, 1, false)
    await pressHeaderAction(page, other, 'Preview')
    await expect(other.getByText('Scripts: off')).toBeVisible()
    const otherRan = page.frameLocator(`iframe[title="${frameName}"]`).locator('#ran')
    await expect(otherRan).toHaveText('not run')

    // Back in the first: still running, kept in memory
    await page.evaluate((h) => (location.hash = h), links[0])
    await expect(panel.getByText('Scripts: running (isolated)')).toBeVisible()
    await expect(ran).toHaveText(/^ran /)

    // A reload forgets it: the source again (the file's tab is kept), then
    // a preview without scripts
    await page.reload()
    await expectHeaderPressed(page, panel, 'Preview', false)
    await expect(panel.getByTitle(frameName)).toHaveCount(0)
    await pressHeaderAction(page, panel, 'Preview')
    await expect(panel.getByText('Scripts: off')).toBeVisible()
    await expect(ran).toHaveText('not run')
  })

  test('a link followed in the frame replaces it with a notice', async ({ page }) => {
    const panel = await preview(page, 0)
    await pressHeaderAction(page, panel, 'Preview')
    const frame = page.frameLocator(`iframe[title="${frameName}"]`)
    await frame.locator('#away').click()
    await expect(
      panel.getByText('The page went to another address. Only the file itself is shown here.'),
    ).toBeVisible()
    await expect(panel.getByTitle(frameName)).toHaveCount(0)
    await panel.getByRole('button', { name: 'Reload' }).click()
    await expect(frame.locator('#ran')).toHaveText('not run')
  })
})
