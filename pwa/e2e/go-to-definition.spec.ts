import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { expect, test } from './fixtures'

// Ctrl+click on a name in Files goes to where it is declared, against a pane
// whose directory is a throwaway repo, in a window of the server's tmux
// (TMUX_SOCKET, TMUX_SESSION), as in files-search.spec.ts.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })
const git = (cwd: string, ...args: string[]) =>
  execFileSync('git', ['-C', cwd, ...args], { encoding: 'utf-8' })

// Far enough down that the line has to be scrolled to
const filler = (n: number) => Array.from({ length: n }, (_, i) => `// filler ${i + 1}`).join('\n')

const APP = [
  "import { helperFn } from './util'",
  '',
  'export function main() {',
  '  const local = helperFn(3)',
  '  return local + twice + missingName',
  '}',
  '',
].join('\n')
// helperFn at line 82
const UTIL = `${filler(80)}\n\nexport function helperFn(n: number) {\n  return n * 2\n}\n\nexport const twice = 1\n`
const TWICE = 'export const twice = 2\n'
const TOOL = 'package src\n\nfunc tool() int {\n\tvalue := 1\n\treturn value\n}\n'

// A click on the first occurrence of word in a line: Ctrl+click (Cmd on
// macOS), with Shift too, or with the middle button
async function clickName(
  page: Page,
  line: Locator,
  word: string,
  how: 'ctrl' | 'ctrlShift' | 'middle' = 'ctrl',
) {
  const box = await line.evaluate((el, w) => {
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const at = n.textContent?.indexOf(w) ?? -1
      if (at < 0) continue
      const r = document.createRange()
      r.setStart(n, at + 1)
      r.setEnd(n, at + 2)
      const b = r.getBoundingClientRect()
      return { x: b.x + b.width / 2, y: b.y + b.height / 2 }
    }
    return null
  }, word)
  if (!box) throw new Error(`${word} not in the line`)
  await page.mouse.move(box.x, box.y)
  if (how === 'middle') {
    await page.mouse.down({ button: 'middle' })
    await page.mouse.up({ button: 'middle' })
    return
  }
  const keys = [process.platform === 'darwin' ? 'Meta' : 'Control']
  if (how === 'ctrlShift') keys.push('Shift')
  for (const k of keys) await page.keyboard.down(k)
  await page.mouse.down()
  await page.mouse.up()
  for (const k of keys.reverse()) await page.keyboard.up(k)
}
const ctrlClick = (page: Page, line: Locator, word: string) =>
  clickName(page, line, word)

const openTabs = (page: Page) =>
  page.getByRole('tablist', { name: 'Open files' }).getByRole('tab')

test.describe('go to definition', () => {
  test.skip(
    !socket || process.platform !== 'linux',
    'needs TMUX_SOCKET of the server under test (Linux)',
  )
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

    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-def-'))
    git(repo, 'init', '-q', '-b', 'main')
    mkdirSync(path.join(repo, 'src'))
    writeFileSync(path.join(repo, 'src/app.ts'), APP)
    writeFileSync(path.join(repo, 'src/util.ts'), UTIL)
    writeFileSync(path.join(repo, 'src/twice.ts'), TWICE)
    writeFileSync(path.join(repo, 'src/tool.go'), TOOL)

    const name = `definition-${Date.now()}`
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

  const open = async (page: Page, file: string) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.goto(`${link}?view=files`)
    const panel = page.getByRole('complementary', { name: 'Files' })
    await panel.getByRole('treeitem', { name: 'src' }).click()
    await panel.getByRole('treeitem', { name: file }).click()
    return panel
  }

  test('opens the declaration of an imported function at its line, and Alt+Left/Right go back and forth', async ({ page }) => {
    const panel = await open(page, 'app.ts')
    const code = panel.getByTestId('code-block')
    await expect(code.locator('[data-line="4"]')).toContainText('helperFn(3)')
    await ctrlClick(page, code.locator('[data-line="4"] code'), 'helperFn')

    // util.ts, its line scrolled to and marked
    await expect(code).toContainText('// filler 80')
    const decl = code.locator('[data-line="82"]')
    await expect(decl).toContainText('export function helperFn')
    await expect(decl).toBeInViewport()

    // Back: app.ts again; Forward: util.ts again
    const back = process.platform === 'darwin' ? 'Control+Minus' : 'Alt+ArrowLeft'
    const forward = process.platform === 'darwin' ? 'Control+Shift+Minus' : 'Alt+ArrowRight'
    await page.keyboard.press(back)
    await expect(code.locator('[data-line="4"]')).toContainText('helperFn(3)')
    await page.keyboard.press(forward)
    await expect(code.locator('[data-line="82"]')).toContainText('export function helperFn')
    await page.keyboard.press(back)
    await expect(code.locator('[data-line="4"]')).toContainText('helperFn(3)')
  })

  test('Ctrl+Shift+click opens the declaration in a new tab, shown, the file clicked in kept', async ({ page }) => {
    const panel = await open(page, 'app.ts')
    const code = panel.getByTestId('code-block')
    await expect(code.locator('[data-line="4"]')).toContainText('helperFn(3)')
    await clickName(page, code.locator('[data-line="4"] code'), 'helperFn', 'ctrlShift')
    await expect(code.locator('[data-line="82"]')).toContainText('export function helperFn')
    await expect(code.locator('[data-line="82"]')).toBeInViewport()
    // A pinned tab of its own, shown; app.ts still open beside it
    await expect(openTabs(page).filter({ hasText: /^util\.ts$/ })).toHaveAttribute('aria-selected', 'true')
    await expect(openTabs(page).filter({ hasText: /^app\.ts/ })).toHaveCount(1)
  })

  test('a middle click on a name declared twice lists them, and opens the one picked in a new tab', async ({ page }) => {
    const panel = await open(page, 'app.ts')
    const code = panel.getByTestId('code-block')
    await clickName(page, code.locator('[data-line="5"] code'), 'twice', 'middle')
    const list = page.getByRole('listbox', { name: 'Definitions of twice' })
    await expect(list.getByRole('option')).toHaveCount(2)
    await list.getByRole('option', { name: /src\/twice\.ts:1/ }).click()
    await expect(list).toHaveCount(0)
    await expect(code.locator('[data-line="1"]')).toContainText('export const twice = 2')
    await expect(openTabs(page).filter({ hasText: /^twice\.ts$/ })).toHaveAttribute('aria-selected', 'true')
    await expect(openTabs(page).filter({ hasText: /^app\.ts/ })).toHaveCount(1)
  })

  test('in the editor, a middle click on a name opens it in a new tab and pastes nothing', async ({ page }) => {
    const panel = await open(page, 'app.ts')
    await panel.getByRole('button', { name: 'Edit', exact: true }).click()
    const box = panel.getByRole('textbox', { name: 'Text of src/app.ts' })
    const line = box.locator('.cm-line').nth(3)
    await expect(line).toHaveText('  const local = helperFn(3)')
    // Text selected: on Linux the middle button would paste it
    await box.locator('.cm-line').nth(2).dblclick()
    await clickName(page, line, 'helperFn', 'middle')
    const code = panel.getByTestId('code-block')
    await expect(code.locator('[data-line="82"]')).toContainText('export function helperFn')
    await expect(openTabs(page).filter({ hasText: /^util\.ts$/ })).toHaveAttribute('aria-selected', 'true')
    // Back in app.ts: its text as it was
    await openTabs(page).filter({ hasText: /^app\.ts/ }).click()
    await expect(panel.getByRole('textbox', { name: 'Text of src/app.ts' }).locator('.cm-line').nth(3)).toHaveText(
      '  const local = helperFn(3)',
    )
    await expect(panel.getByRole('textbox', { name: 'Text of src/app.ts' })).toHaveText(APP.replaceAll('\n', ''))
  })

  test('lists a name declared twice, and opens the one picked', async ({ page }) => {
    const panel = await open(page, 'app.ts')
    const code = panel.getByTestId('code-block')
    await ctrlClick(page, code.locator('[data-line="5"] code'), 'twice')
    const list = page.getByRole('listbox', { name: 'Definitions of twice' })
    await expect(list.getByRole('option')).toHaveCount(2)
    await list.getByRole('option', { name: /src\/twice\.ts:1/ }).click()
    await expect(list).toHaveCount(0)
    await expect(code.locator('[data-line="1"]')).toContainText('export const twice = 2')
  })

  test('says when a name is declared nowhere', async ({ page }) => {
    const panel = await open(page, 'app.ts')
    const code = panel.getByTestId('code-block')
    await ctrlClick(page, code.locator('[data-line="5"] code'), 'missingName')
    await expect(page.getByText('No definition of missingName found')).toBeVisible()
    // Still the same file
    await expect(code.locator('[data-line="5"]')).toContainText('missingName')
  })

  test('in the editor, moves the cursor to a local variable without a search', async ({ page }) => {
    const panel = await open(page, 'tool.go')
    await panel.getByRole('button', { name: 'Edit', exact: true }).click()
    const box = panel.getByRole('textbox', { name: 'Text of src/tool.go' })
    await expect(box.locator('.cm-line').nth(4)).toHaveText('\treturn value')
    let searches = 0
    page.on('request', (r) => {
      if (r.url().includes('/files/search?')) searches++
    })
    await ctrlClick(page, box.locator('.cm-line').nth(4), 'value')
    await expect(panel.locator('.cm-activeLine')).toHaveText('\tvalue := 1')
    expect(searches).toBe(0)
  })
})
