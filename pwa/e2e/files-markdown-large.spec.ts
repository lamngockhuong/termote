import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { pressHeaderAction } from './header-actions'

// A Markdown file of about 1.5 MB in its preview: drawn chunk by chunk, a
// link to a heading near its end goes there, and Back returns to it.

const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })
const git = (cwd: string, ...args: string[]) =>
  execFileSync('git', args, { cwd, encoding: 'utf-8' })

const SECTIONS = 1500
// All of it read and searched, on a loaded machine
const SEARCHED = { timeout: 40_000 }
const LARGE = [
  '# Large',
  '[Near the end](#section-1450)',
  ...Array.from({ length: SECTIONS }, (_, i) =>
    [
      `## Section ${i}`,
      'Some *words* of a [paragraph][site]. '.repeat(26),
      ...(i === 1450 ? ['[Another file](other.md)'] : []),
    ].join('\n\n'),
  ),
  '[site]: https://example.invalid/',
].join('\n\n')

test.describe('A large Markdown file in its preview', () => {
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

    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-mdlarge-'))
    git(repo, 'init', '-q', '-b', 'main')
    git(repo, 'config', 'user.email', 'e2e@example.com')
    git(repo, 'config', 'user.name', 'e2e')
    writeFileSync(path.join(repo, 'LARGE.md'), LARGE)
    writeFileSync(path.join(repo, 'other.md'), '# Other file\n')
    git(repo, 'add', '.')
    git(repo, 'commit', '-q', '-m', 'init')

    const name = `mdlarge-${Date.now()}`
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

  test('draws what is near, goes to a heading near the end and back to it', async ({ page }) => {
    await page.setViewportSize({ width: 1600, height: 900 })
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'LARGE.md' }).click()
    const preview = panel.getByTestId('markdown-preview')
    await expect(preview.getByRole('heading', { name: 'Large' })).toBeVisible()
    const target = preview.getByRole('heading', { name: 'Section 1450', exact: true })
    await expect(target).toHaveCount(0)

    await preview.getByRole('button', { name: 'Near the end' }).click()
    await expect(target).toBeInViewport()
    // Most of the file is still not drawn
    expect(await preview.getByRole('heading').count()).toBeLessThan(SECTIONS / 5)

    await preview.getByRole('button', { name: 'Another file' }).click()
    await expect(preview.getByRole('heading', { name: 'Other file' })).toBeVisible()
    await panel.getByRole('button', { name: 'Back to LARGE.md' }).click()
    await expect(target).toBeInViewport()
  })

  test('keeps only the chunks around what is read, without moving it', async ({ page }) => {
    await page.setViewportSize({ width: 1600, height: 900 })
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'LARGE.md' }).click()
    const preview = panel.getByTestId('markdown-preview')
    await expect(preview.getByRole('heading', { name: 'Large' })).toBeVisible()

    // Down through the first 70 chunks, each drawn before the next
    const moves = await preview.evaluate(async (box) => {
      const frame = () => new Promise((r) => requestAnimationFrame(r))
      const chunks = box.querySelectorAll<HTMLElement>('[data-chunk]')
      const moved: number[] = []
      for (let i = 0; i < 70; i++) {
        chunks[i].scrollIntoView({ block: 'start' })
        for (let n = 0; n < 200 && chunks[i].style.height; n++) await frame()
        const top = chunks[i].getBoundingClientRect().top
        for (let n = 0; n < 4; n++) await frame()
        moved.push(Math.abs(chunks[i].getBoundingClientRect().top - top))
      }
      return moved
    })
    expect(Math.max(...moves)).toBeLessThanOrEqual(1)
    const drawn = preview.locator('[data-chunk]:not([style*="height"])')
    await expect.poll(() => drawn.count()).toBeLessThanOrEqual(45)
    // Emptied, and drawn again on the way back
    await expect(preview.getByRole('heading', { name: 'Large' })).toHaveCount(0)
    await preview.evaluate((box) => box.scrollTo(0, 0))
    await expect(preview.getByRole('heading', { name: 'Large' })).toBeInViewport()
  })

  // The page with LARGE.md open and find over it
  async function openFind(page: Page) {
    await page.setViewportSize({ width: 1600, height: 900 })
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'LARGE.md' }).click()
    const preview = panel.getByTestId('markdown-preview')
    await expect(preview.getByRole('heading', { name: 'Large' })).toBeVisible()
    await pressHeaderAction(page, panel, 'Find in file')
    // What find said, and how many chunks were drawn at most, every frame
    await page.evaluate(() => {
      const seen = { said: [] as string[], drawn: 0 }
      Object.assign(window, { seen })
      const look = () => {
        const said = document.querySelector('search [aria-live]')?.textContent ?? ''
        if (said && said !== seen.said.at(-1)) seen.said.push(said)
        const drawn = document.querySelectorAll('[data-chunk]:not([style*="height"])')
        seen.drawn = Math.max(seen.drawn, drawn.length)
        requestAnimationFrame(look)
      }
      look()
    })
    return { panel, preview, count: panel.locator('search [aria-live]') }
  }
  const seen = (page: Page) =>
    page.evaluate(() => (window as unknown as { seen: { said: string[]; drawn: number } }).seen)
  // The current match as painted, its element's text, and whether it shows
  const current = (page: Page) =>
    page.evaluate(() => {
      const [range] = (CSS.highlights.get('termote-find-current') ?? []) as Iterable<Range>
      if (!range) return null
      const box = document.querySelector('[data-testid="markdown-preview"]') as Element
      const { top, bottom } = box.getBoundingClientRect()
      const at = range.getBoundingClientRect()
      return {
        text: range.toString(),
        of: range.startContainer.parentElement?.textContent,
        shows: at.height > 0 && at.top >= top && at.bottom <= bottom,
      }
    })

  test('finds text of a chunk not drawn yet, drawing only what is near it', async ({ page }) => {
    test.setTimeout(60_000)
    const { preview, count } = await openFind(page)
    await page.keyboard.type('another FILE')
    await expect(count).toHaveText('1 of 1', SEARCHED)
    await expect
      .poll(() => current(page))
      .toEqual({ text: 'Another file', of: 'Another file', shows: true })
    await expect(preview.getByRole('button', { name: 'Another file' })).toBeInViewport()
    const { said, drawn } = await seen(page)
    expect(drawn).toBeLessThanOrEqual(45)
    // Never that there is none while the rest of the file is still read
    expect(said).not.toContain('No matches')

    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type('no such words')
    await expect(count).toHaveText('No matches')
  })

  test('steps to matches far apart, in chunks emptied since', async ({ page }) => {
    test.setTimeout(60_000)
    const { panel, preview, count } = await openFind(page)
    await panel.getByRole('button', { name: 'Regular expression' }).click()
    await panel.getByRole('textbox', { name: 'Find' }).fill('^Section (3|700|1490)$')
    await expect(count).toHaveText('1 of 3', SEARCHED)
    const at = (n: number) =>
      expect
        .poll(() => current(page))
        .toEqual({ text: `Section ${n}`, of: `Section ${n}`, shows: true })
    await at(3)
    for (const n of [700, 1490, 3, 700]) {
      await page.keyboard.press('F3')
      await at(n)
    }
    // Read on until the chunk of the match is emptied
    await preview.evaluate(async (box) => {
      const chunks = box.querySelectorAll<HTMLElement>('[data-chunk]')
      for (let i = 0; i < 60; i++) {
        chunks[i].scrollIntoView({ block: 'start' })
        for (let n = 0; n < 200 && chunks[i].style.height; n++)
          await new Promise((r) => requestAnimationFrame(r))
      }
    })
    await expect(preview.getByRole('heading', { name: 'Section 700', exact: true })).toHaveCount(0)
    await page.keyboard.press('Shift+F3')
    await at(3)
    await page.keyboard.press('F3')
    await at(700)
    expect((await seen(page)).drawn).toBeLessThanOrEqual(45)
  })
})
