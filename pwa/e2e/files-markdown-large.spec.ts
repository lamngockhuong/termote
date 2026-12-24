import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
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

  test('finds text of a chunk not drawn yet', async ({ page }) => {
    // The whole file is drawn
    test.setTimeout(90_000)
    await page.setViewportSize({ width: 1600, height: 900 })
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'LARGE.md' }).click()
    const preview = panel.getByTestId('markdown-preview')
    await expect(preview.getByRole('heading', { name: 'Large' })).toBeVisible()
    await pressHeaderAction(page, panel, 'Find in file')
    await page.keyboard.type('Another file')
    // Read in the page: a locator by role takes seconds over the whole file
    await page.waitForFunction(
      () => {
        const box = document.querySelector('[data-testid="markdown-preview"]')
        const found = [...(box?.querySelectorAll('button') ?? [])].find((b) => b.textContent === 'Another file')
        const top = found?.getBoundingClientRect().top ?? -1
        return top > 0 && top < innerHeight
      },
      undefined,
      { timeout: 60_000, polling: 250 },
    )
  })
})
