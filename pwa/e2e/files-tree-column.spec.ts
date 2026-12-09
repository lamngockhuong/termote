import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Locator, type Page, test } from './fixtures'
import { expectHeaderPressed, pressHeaderAction } from './header-actions'

// The files list beside an open file in Files, against a pane whose
// directory is a throwaway folder, in a window of the server's tmux
// (TMUX_SOCKET, TMUX_SESSION), as in files-search.spec.ts.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })

test.describe('files list beside an open file', () => {
  test.skip(
    !socket || process.platform !== 'linux',
    'needs TMUX_SOCKET of the server under test (Linux)',
  )
  test.describe.configure({ mode: 'serial' })

  let dir = ''
  let windowId = ''
  let link = ''

  test.beforeAll(async ({ playwright }, testInfo) => {
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    const snap = await (await api.get('/api/mux/snapshot')).json()
    test.skip(!snap.caps.files, 'the backend reports no pane directory')

    dir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-tree-'))
    mkdirSync(path.join(dir, 'src'))
    writeFileSync(path.join(dir, 'alpha.txt'), 'the alpha file\n')
    writeFileSync(path.join(dir, 'beta.txt'), 'the beta file\n')
    writeFileSync(path.join(dir, 'src/gamma.ts'), 'export const gamma = 3\n')

    const name = `tree-${Date.now()}`
    windowId = tmux(
      'new-window', '-d', '-P', '-F', '#{window_id}', '-t', `${tmuxSession}:`, '-n', name, '-c', dir, 'bash',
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
    if (dir) rmSync(dir, { recursive: true, force: true })
  })

  const filesPanel = (page: Page) => page.getByRole('complementary', { name: 'Files' })
  const filesList = (panel: Locator) => panel.getByRole('region', { name: 'Files list' })

  // Maximized, unless it already is
  async function widePanel(panel: Locator) {
    const restore = panel.getByRole('button', { name: 'Restore panel' })
    const maximize = panel.getByRole('button', { name: 'Maximize panel' })
    await expect(restore.or(maximize)).toBeVisible()
    if (await maximize.isVisible()) await maximize.click()
    await expect(restore).toBeVisible()
  }

  // Files maximized (wide enough for the column), with alpha.txt open
  async function openAlphaWide(page: Page) {
    await page.setViewportSize({ width: 1400, height: 850 })
    await page.goto(`${link}?view=files`)
    const panel = filesPanel(page)
    await widePanel(panel)
    await panel.getByRole('treeitem', { name: 'alpha.txt' }).click()
    await expect(panel.getByTestId('code-block')).toContainText('the alpha file')
    return panel
  }

  test('the tree shows beside a file and opens another one from there', async ({ page }) => {
    const panel = await openAlphaWide(page)
    const list = filesList(panel)
    await expect(list).toBeVisible()
    await expect(list.getByRole('treeitem', { name: 'alpha.txt' })).toHaveAttribute('aria-current', 'true')
    // On the left of the file
    const listBox = (await list.boundingBox())!
    const codeBox = (await panel.getByTestId('code-block').boundingBox())!
    expect(listBox.x + listBox.width).toBeLessThanOrEqual(codeBox.x + 1)

    await list.getByRole('treeitem', { name: 'beta.txt' }).click()
    await expect(panel.getByTestId('code-block')).toContainText('the beta file')
    await expect(panel.getByRole('tab', { selected: true })).toContainText('beta.txt')
    await expect(list.getByRole('treeitem', { name: 'beta.txt' })).toHaveAttribute('aria-current', 'true')
    // A folder opens in the list, the file stays
    await list.getByRole('treeitem', { name: 'src' }).click()
    await list.getByRole('treeitem', { name: 'gamma.ts' }).click()
    await expect(panel.getByTestId('code-block')).toContainText('export const gamma = 3')
  })

  test('the header hides it, and a new page keeps it hidden', async ({ page }) => {
    const panel = await openAlphaWide(page)
    await expectHeaderPressed(page, panel, 'Files list', true)
    await pressHeaderAction(page, panel, 'Files list')
    await expect(filesList(panel)).toHaveCount(0)
    await expectHeaderPressed(page, panel, 'Files list', false)

    await page.reload()
    const again = filesPanel(page)
    // Maximized again (or still), alpha.txt open again (or still)
    await widePanel(again)
    const alpha = again.getByRole('treeitem', { name: 'alpha.txt' })
    const code = again.getByTestId('code-block')
    await expect(alpha.or(code).first()).toBeVisible()
    if (await alpha.isVisible()) await alpha.click()
    await expect(code).toContainText('the alpha file')
    await expect(filesList(again)).toHaveCount(0)
    // Shown again for the next tests
    await pressHeaderAction(page, again, 'Files list')
    await expect(filesList(again)).toBeVisible()
  })

  test('a narrow panel opens it over the file; a file picked closes it', async ({ page }) => {
    await page.setViewportSize({ width: 1400, height: 850 })
    await page.goto(`${link}?view=files`)
    const panel = filesPanel(page)
    // A new page: the panel at its 440 px, the tree showing
    await expect(panel.getByRole('button', { name: 'Maximize panel' })).toBeVisible()
    await panel.getByRole('treeitem', { name: 'alpha.txt' }).click()
    await expect(panel.getByTestId('code-block')).toContainText('the alpha file')
    // 440 px: no column
    await expect(filesList(panel)).toHaveCount(0)
    await pressHeaderAction(page, panel, 'Files list')
    const overlay = filesList(panel)
    await expect(overlay).toBeVisible()
    await overlay.getByRole('treeitem', { name: 'beta.txt' }).click()
    await expect(filesList(panel)).toHaveCount(0)
    await expect(panel.getByTestId('code-block')).toContainText('the beta file')
    // Escape closes it too
    await pressHeaderAction(page, panel, 'Files list')
    await expect(filesList(panel)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(filesList(panel)).toHaveCount(0)
    // And so does its Close button (it covers the file's header)
    await pressHeaderAction(page, panel, 'Files list')
    await expect(filesList(panel)).toBeVisible()
    await filesList(panel).getByRole('button', { name: 'Close' }).click()
    await expect(filesList(panel)).toHaveCount(0)
    await expectHeaderPressed(page, panel, 'Files list', false)
  })

  test('Ctrl+Shift+F with a file open searches beside it', async ({ page }) => {
    const panel = await openAlphaWide(page)
    await panel.getByTestId('code-block').click()
    await page.keyboard.press('Control+Shift+F')
    const box = filesList(panel).getByRole('searchbox', { name: 'Search file contents' })
    await expect(box).toBeFocused()
    // The file stays open
    await expect(panel.getByTestId('code-block')).toContainText('the alpha file')
    await expect(panel.getByRole('tab', { selected: true })).toContainText('alpha.txt')
    await box.fill('gamma')
    await filesList(panel)
      .getByRole('list', { name: 'Search results' })
      .getByRole('button', { name: /^1\s*export const gamma = 3/ })
      .click()
    await expect(panel.getByTestId('code-block')).toContainText('export const gamma = 3')
    // The results stay listed
    await expect(box).toHaveValue('gamma')
    await expect(filesList(panel).getByRole('list', { name: 'Search results' })).toBeVisible()
  })
})
