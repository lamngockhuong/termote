import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Page, test } from './fixtures'
import { docx, p } from './fixtures/docs/office'
import { pressHeaderAction } from './header-actions'

// Going to a place near the end of a file in its preview (a footnote, a
// heading, a match of find) scrolls the preview alone: the clipped boxes of
// the app around it stay where they are. Against a pane whose directory is a
// throwaway git repo in a window of the server's tmux (as files-changes.spec).
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'

const tmux = (...args: string[]) => execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })

// The notes are listed at the end of the page, under a heading only a
// screen reader reads
const notes = (sections: number) =>
  [
    '# Start',
    'First[^first] and [last](#the-end).',
    ...Array.from({ length: sections }, (_, i) =>
      [`## Section ${i}`, 'Some words of a paragraph. '.repeat(30)].join('\n\n'),
    ),
    '## The end',
    '| a | b |\n|---|---|\n| cell | needle at the end |',
    'Last[^last].',
    '[^first]: The first note.',
    '[^last]: The last note.',
  ].join('\n\n')

const FILES = { 'small.md': notes(40), 'large.md': notes(400) }

const MEMO = docx([...Array.from({ length: 120 }, (_, i) => p(`Paragraph ${i}`)), p('needle at the end')].join(''))

// The boxes that moved though the user cannot scroll them: the preview's own
// content aside, whatever scrolled without a scrollbar
const pushed = (page: Page) =>
  page.evaluate(() =>
    [...document.querySelectorAll('*')]
      .filter(
        (el) =>
          el.scrollTop !== 0 &&
          !el.closest('[data-testid="markdown-preview"]') &&
          !/auto|scroll/.test(getComputedStyle(el).overflowY),
      )
      .map((el) => `${el.tagName}.${el.className}: ${el.scrollTop}`),
  )

test.describe('Going to a place in a preview', () => {
  test.skip(!socket || process.platform !== 'linux', 'needs TMUX_SOCKET of the server under test (Linux)')
  test.setTimeout(60_000)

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

    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-anchor-'))
    execFileSync('git', ['-C', repo, 'init', '-q', '-b', 'main'])
    for (const [name, text] of Object.entries(FILES)) writeFileSync(path.join(repo, name), text)
    writeFileSync(path.join(repo, 'index.md'), '[into small](small.md#the-end) [into large](large.md#the-end)\n')
    writeFileSync(path.join(repo, 'memo.docx'), Buffer.from(MEMO))

    const name = `anchor-${Date.now()}`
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

  async function openFile(page: Page, file: string) {
    await page.setViewportSize({ width: 1600, height: 900 })
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: file }).click()
    return { panel, preview: panel.getByTestId('markdown-preview') }
  }

  for (const file of Object.keys(FILES)) {
    test(`${file}: a footnote at the end and back`, async ({ page }) => {
      const { preview } = await openFile(page, file)
      await expect(preview.getByText('First1 and last.')).toBeVisible()
      // Its box has no height (a sup's line), which Playwright's click takes
      // for hidden: clicked where its number is
      const number = await preview.getByRole('button', { name: '1', exact: true }).boundingBox()
      await page.mouse.click(number!.x + number!.width / 2, number!.y)
      expect(await pushed(page)).toEqual([])
      await expect(preview.getByText('The first note.')).toBeInViewport()
      expect(await pushed(page)).toEqual([])
      await preview.getByRole('button', { name: 'Back to reference 1' }).click()
      await expect(preview.getByText('First1 and last.')).toBeInViewport()
      expect(await pushed(page)).toEqual([])
    })

    test(`${file}: the last heading of the outline`, async ({ page }) => {
      const { panel, preview } = await openFile(page, file)
      await expect(preview.getByRole('heading', { name: 'Start' })).toBeVisible()
      const outline = panel.getByTestId('markdown-outline')
      if (!(await outline.isVisible())) await pressHeaderAction(page, panel, 'Outline')
      await outline.getByRole('button').last().click()
      expect(await pushed(page)).toEqual([])
      await expect(preview.getByText('The last note.')).toBeInViewport()
      expect(await pushed(page)).toEqual([])
    })

    test(`${file}: a match of find at the end`, async ({ page }) => {
      const { panel, preview } = await openFile(page, file)
      await expect(preview.getByRole('heading', { name: 'Start' })).toBeVisible()
      await pressHeaderAction(page, panel, 'Find in file')
      await page.keyboard.type('the last note')
      await expect(panel.locator('search [aria-live]')).toHaveText('1 of 1', { timeout: 40_000 })
      await expect(preview.getByText('The last note.')).toBeInViewport()
      expect(await pushed(page)).toEqual([])
    })

    test(`${file}: opened at its last heading`, async ({ page }) => {
      const { preview } = await openFile(page, 'index.md')
      await preview.getByRole('button', { name: `into ${file.replace('.md', '')}` }).click()
      await expect(preview.getByRole('heading', { name: 'The end' })).toBeInViewport()
      expect(await pushed(page)).toEqual([])
    })
  }

  test('a Word document: a match of find at the end', async ({ page }) => {
    const { panel } = await openFile(page, 'memo.docx')
    await expect(panel.getByText('Paragraph 0')).toBeVisible({ timeout: 20_000 })
    await pressHeaderAction(page, panel, 'Find in file')
    await page.keyboard.type('needle')
    await expect(panel.getByText('needle at the end')).toBeInViewport()
    expect(await pushed(page)).toEqual([])
  })
})
