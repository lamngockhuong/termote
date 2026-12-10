import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { Locator } from '@playwright/test'
import { pressHeaderAction } from './header-actions'
import { expect, type Page, test } from './fixtures'

// The HTML of a Markdown file in its preview, in Files and in Changes: the
// tags a README uses render, an image under the root shows, and none of the
// attacks written in the same file runs, navigates, loads from another
// host or breaks the page's CSP (the fixture fails the test on a violation).

const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })
const git = (cwd: string, ...args: string[]) =>
  execFileSync('git', args, { cwd, encoding: 'utf-8' })

// A 4×3 PNG
const RED_PNG =
  'iVBORw0KGgoAAAANSUhEUgAAAAQAAAADCAIAAAA7ljmRAAAAEElEQVR4nGO4o6EBRww4OQAa3g4RLYR9sQAAAABJRU5ErkJggg=='

const README = [
  '# Project', // 1
  '', // 2
  '<p align="center"><img src="./logo.png" width="120" alt="Logo"></p>', // 3
  '', // 4
  '<p align="center"><img src="https://example.invalid/badge.svg" alt="badge"></p>', // 5
  '', // 6
  '<picture><source srcset="./logo.png"><img src="./logo.png" alt="Pic"></picture>', // 7
  '', // 8
  'Press <kbd>Ctrl</kbd>+<kbd>C</kbd>. H<sub>2</sub>O and x<sup>2</sup>.', // 9
  '', // 10
  '<details><summary>More</summary>', // 11
  '', // 12
  'Hidden body', // 13
  '', // 14
  '</details>', // 15
  '', // 16
  '<table><tr><th>Name</th><th>Value</th></tr><tr><td colspan="2">Both</td></tr></table>', // 17
  '', // 18
  '<img src=x onerror="window.__pwned=1">', // 19
  '<a href="javascript:window.__pwned=1">bad link</a>',
  '<div style="position:fixed;inset:0;z-index:9999;background:red">overlay</div>',
  '<form action="https://example.invalid/"><button>Send</button></form>',
  '<base href="https://example.invalid/">',
  '<meta http-equiv="refresh" content="0;url=about:blank">',
  '<svg><script>window.__pwned=1</script></svg>',
  '<img id="location" src="./logo.png" alt="loc">',
  '',
].join('\n')

test.describe('HTML in a previewed Markdown file', () => {
  test.skip(!socket || process.platform !== 'linux', 'needs TMUX_SOCKET of the server under test (Linux)')
  test.describe.configure({ mode: 'serial' })

  let repo = ''
  let windowId = ''
  let link = ''

  test.beforeAll(async ({ playwright }, testInfo) => {
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    const snap = await (await api.get('/api/mux/snapshot')).json()
    test.skip(!snap.caps.files, 'the backend reports no pane directory')

    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-mdhtml-'))
    git(repo, 'init', '-q', '-b', 'main')
    git(repo, 'config', 'user.email', 'e2e@example.com')
    git(repo, 'config', 'user.name', 'e2e')
    writeFileSync(path.join(repo, 'README.md'), README)
    writeFileSync(path.join(repo, 'logo.png'), Buffer.from(RED_PNG, 'base64'))
    git(repo, 'add', '.')
    git(repo, 'commit', '-q', '-m', 'init')

    const name = `mdhtml-${Date.now()}`
    windowId = tmux(
      'new-window', '-d', '-P', '-F', '#{window_id}', '-t', `${tmuxSession}:`, '-n', name, '-c', repo, 'bash',
    ).trim()
    let tab: { id: string } | undefined
    let group: { id: string } | undefined
    await expect(async () => {
      const s = await (await api.get('/api/mux/snapshot')).json()
      group = s.groups.find((g: { tabs: { name: string }[] }) => g.tabs.some((t) => t.name === name))
      tab = group?.tabs.find((t: { name: string }) => t.name === name) as { id: string } | undefined
      expect(tab).toBeDefined()
    }).toPass()
    link = `/#/s/${encodeURIComponent(group!.id)}/${encodeURIComponent(tab!.id)}`
    await api.dispose()
  })

  test.afterAll(() => {
    try {
      if (windowId) tmux('kill-window', '-t', windowId)
    } catch {
      // Already gone
    }
    if (repo) rmSync(repo, { recursive: true, force: true })
  })

  // Every request the page makes to another origin
  function watchRequests(page: Page, origin: string): string[] {
    const away: string[] = []
    page.on('request', (r) => {
      const u = new URL(r.url())
      if (u.protocol.startsWith('http') && u.origin !== origin) away.push(r.url())
    })
    return away
  }

  async function wide(page: Page) {
    await page.setViewportSize({ width: 1600, height: 900 })
    await page.addInitScript(() => {
      if (!localStorage.getItem('termote-settings'))
        localStorage.setItem('termote-settings', JSON.stringify({ sidePanelWidth: 1200, filesTree: false }))
    })
  }

  // What every preview of README shows, and what it never does
  async function expectRendered(page: Page, preview: Locator) {
    const logo = preview.getByRole('img', { name: 'Logo' })
    await expect(logo).toBeVisible()
    await expect(logo).toHaveAttribute('src', /^blob:/)
    await expect(logo).toHaveAttribute('width', '120')
    await expect.poll(() => logo.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(4)
    const centered = preview.locator('p[align="center"]').first()
    expect(await centered.evaluate((el) => getComputedStyle(el).textAlign)).toMatch(/center/)
    // An image on another host is a link that loads nothing
    await expect(preview.getByRole('link', { name: 'image: example.invalid' })).toBeVisible()
    await expect(preview.getByRole('img', { name: 'Pic' })).toBeVisible()
    await expect(preview.locator('kbd')).toHaveText(['Ctrl', 'C'])
    await expect(preview.locator('sub')).toHaveText('2')
    await expect(preview.locator('sup')).toHaveText('2')
    const details = preview.locator('details')
    await expect(details.locator('summary')).toHaveText('More')
    await expect(details.getByText('Hidden body')).toBeHidden()
    await details.locator('summary').click()
    await expect(details.getByText('Hidden body')).toBeVisible()
    await expect(preview.getByRole('cell', { name: 'Both' })).toHaveAttribute('colspan', '2')

    // None of the attacks is left in the page
    // (the app's own icons are SVGs: lucide's)
    await expect(
      preview.locator('form, button:has-text("Send"), base, meta, svg:not(.lucide), script, [style*="fixed"]'),
    ).toHaveCount(0)
    await expect(page.locator('#location, [name="location"]')).toHaveCount(0)
    await expect(preview.locator('[id="user-content-location"]')).toHaveCount(1)
    expect(await page.evaluate(() => window.location instanceof Location)).toBe(true)
    await preview.getByText('bad link').click()
    expect(await page.evaluate(() => (window as { __pwned?: number }).__pwned)).toBeUndefined()
  }

  test('Files shows the HTML of a README and runs none of its attacks', async ({ page, baseURL }) => {
    const away = watchRequests(page, new URL(baseURL as string).origin)
    await wide(page)
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'README.md' }).click()
    const preview = panel.getByTestId('markdown-preview')
    await expect(preview.getByRole('heading', { name: 'Project' })).toBeVisible()
    const url = page.url()
    await expectRendered(page, preview)
    // The meta refresh never ran
    await page.waitForTimeout(500)
    expect(page.url()).toBe(url)
    expect(away).toEqual([])
  })

  test('the preview beside the editor marks the line of an HTML block', async ({ page }) => {
    await wide(page)
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'README.md' }).click()
    await panel.getByRole('button', { name: 'Edit', exact: true }).click()
    await expect(panel.getByRole('textbox', { name: 'Text of README.md' })).toBeVisible()
    const preview = panel.getByTestId('markdown-preview')
    await expect(preview.locator('p[align="center"]').first()).toHaveAttribute('data-line', '3')
    await expect(preview.locator('details')).toHaveAttribute('data-line', '11')
  })

  test('Changes shows the same HTML in its preview of the file', async ({ page, baseURL }) => {
    writeFileSync(path.join(repo, 'README.md'), `${README}\nChanged.\n`)
    const away = watchRequests(page, new URL(baseURL as string).origin)
    await wide(page)
    await page.goto(`${link}?view=changes`)
    const panel = page.getByRole('complementary', { name: 'Changes' })
    await panel.getByRole('region', { name: 'Changes' }).getByRole('button', { name: /:\s*README\.md/ }).click()
    await expect(panel.getByTestId('diff')).toBeVisible()
    await pressHeaderAction(page, panel, 'Preview')
    const preview = panel.getByTestId('markdown-preview')
    await expect(preview.getByText('Changed.')).toBeVisible()
    await expectRendered(page, preview)
    expect(away).toEqual([])
  })
})
