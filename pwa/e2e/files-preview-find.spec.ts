import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Locator, type Page, test } from './fixtures'
import { docx, p } from './fixtures/docs/office'
import { pressHeaderAction } from './header-actions'

// Find in file: the viewer's own find for a Markdown preview, the code view
// (a long file too) and a Word document, against a pane whose directory is a
// throwaway git repo in a window of the server's tmux (as files-changes.spec).
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'

const tmux = (...args: string[]) => execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })

const NOTES = `# Beta notes

The first **beta** is bold.

${'Filler paragraph.\n\n'.repeat(60)}
\`\`\`ts
const beta = 1
\`\`\`

The last beta.
`

// 5000 lines, the word only on line 4500: past the lines the code view puts
// in the page at once
const LONG = Array.from({ length: 5000 }, (_, i) => (i === 4499 ? 'the needle is here' : `line ${i + 1}`)).join('\n')

const MEMO = docx(`${p('Release memo')}<w:tbl><w:tr><w:tc>${p('budget cell')}</w:tc><w:tc>${p('other')}</w:tc></w:tr></w:tbl>`)

// The current match's box, from the Highlight API (Chromium has it)
function currentMatch(page: Page) {
  return page.evaluate(() => {
    const h = CSS.highlights.get('termote-find-current')
    const r = h && ([...h][0] as Range | undefined)
    if (!r) return null
    const box = r.getBoundingClientRect()
    return { text: r.toString(), top: box.top, bottom: box.bottom, height: innerHeight }
  })
}

test.describe('Find in file', () => {
  test.skip(!socket || process.platform !== 'linux', 'needs TMUX_SOCKET of the server under test (Linux)')
  test.describe.configure({ mode: 'serial' })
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

    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-find-'))
    execFileSync('git', ['-C', repo, 'init', '-q', '-b', 'main'])
    writeFileSync(path.join(repo, 'notes.md'), NOTES)
    writeFileSync(path.join(repo, 'long.txt'), LONG)
    writeFileSync(path.join(repo, 'memo.docx'), Buffer.from(MEMO))
    writeFileSync(path.join(repo, 'page.html'), '<!doctype html><p>beta in a page</p>\n')

    const name = `find-${Date.now()}`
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

  async function openFile(page: Page, file: string, width = 1280, height = 800) {
    await page.setViewportSize({ width, height })
    await page.goto(`${link}?view=files`)
    // A phone shows Files as the page's view, not a side panel
    const panel = width < 768 ? page.locator('body') : page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: file }).click()
    return panel
  }

  const bar = (panel: Locator) => panel.getByRole('search', { name: 'Find in file' })

  test('Markdown: Ctrl+F in the preview, count, step, Escape', async ({ page }) => {
    const panel = await openFile(page, 'notes.md')
    const preview = panel.getByTestId('markdown-preview')
    await preview.getByText('The first').click()
    await page.keyboard.press('Control+f')
    const find = bar(panel)
    await expect(find.getByRole('textbox', { name: 'Find' })).toBeFocused()
    await page.keyboard.type('beta')
    await expect(find.getByText('1 of 4')).toBeVisible()
    await page.keyboard.press('Enter')
    await expect(find.getByText('2 of 4')).toBeVisible()
    await expect.poll(async () => (await currentMatch(page))?.text).toBe('beta')
    // The last one, past the filler: scrolled into the view
    await page.keyboard.press('Shift+Enter')
    await page.keyboard.press('Shift+Enter')
    await expect(find.getByText('4 of 4')).toBeVisible()
    await expect
      .poll(async () => {
        const m = await currentMatch(page)
        return !!m && m.top >= 0 && m.bottom <= m.height
      })
      .toBe(true)
    await page.keyboard.press('Escape')
    await expect(find).toBeHidden()
    expect(await page.evaluate(() => CSS.highlights.has('termote-find'))).toBe(false)
  })

  test('code: a match on line 4500 of 5000 is brought into the view', async ({ page }) => {
    const panel = await openFile(page, 'long.txt')
    const code = panel.getByTestId('code-block')
    await code.getByText('line 1', { exact: true }).click()
    await page.keyboard.press('Control+f')
    await page.keyboard.type('needle')
    await expect(bar(panel).getByText('1 of 1')).toBeVisible()
    await expect(code.locator('[data-line="4500"]')).toBeInViewport()
    await expect.poll(async () => (await currentMatch(page))?.text).toBe('needle')
    // Only the code: the line numbers are not searched
    await page.keyboard.press('Control+a')
    await page.keyboard.type('4500')
    await expect(bar(panel).getByText('No matches')).toBeVisible()
  })

  test('a Word document', async ({ page }) => {
    const panel = await openFile(page, 'memo.docx')
    await expect(panel.getByText('budget cell')).toBeVisible({ timeout: 20_000 })
    await pressHeaderAction(page, panel, 'Find in file')
    await page.keyboard.type('budget')
    await expect(bar(panel).getByText('1 of 1')).toBeVisible()
    await expect.poll(async () => (await currentMatch(page))?.text).toBe('budget')
  })

  test('on a phone, from the menu', async ({ page }) => {
    const panel = await openFile(page, 'notes.md', 390, 844)
    await expect(panel.getByTestId('markdown-preview')).toBeVisible()
    await panel.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menu').getByRole('menuitemcheckbox', { name: 'Find in file' }).click()
    await expect(bar(panel).getByRole('textbox', { name: 'Find' })).toBeFocused()
    await page.keyboard.type('beta')
    await expect(bar(panel).getByText('1 of 4')).toBeVisible()
  })

  test('an HTML preview has none', async ({ page }) => {
    const panel = await openFile(page, 'page.html')
    // Its source is code: find is there
    await pressHeaderAction(page, panel, 'Find in file')
    await expect(bar(panel)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(bar(panel)).toBeHidden()
    await pressHeaderAction(page, panel, 'Preview')
    await expect(panel.locator('iframe')).toBeVisible()
    // Neither the key from the viewer nor the frame opens it
    await panel.getByRole('button', { name: /^Back/ }).focus()
    await page.keyboard.press('Control+f')
    await expect(bar(panel)).toBeHidden()
  })
})
