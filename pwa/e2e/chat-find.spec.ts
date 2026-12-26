import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// Find in a long conversation: the stand-in Claude Code
// (tests/fixtures/fake-claude.sh) resumes a transcript laid here, longer
// than the Chat view draws and than one read holds. It needs the socket of
// the server under test (TMUX_SOCKET); Linux only, like the stand-in.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'
const fakeClaude = path.resolve(
  import.meta.dirname,
  '../../tests/fixtures/fake-claude.sh',
)
const SESSION = 'aaaaaaaa-0000-4000-8000-00000000f1d1'
const TURNS = 260

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], {
    encoding: 'utf-8',
  })

function transcript(cwd: string) {
  const rows = Array.from({ length: TURNS }, (_, i) => {
    const at = (s: number) => new Date(Date.UTC(2026, 10, 14, 10, i % 60, s)).toISOString()
    const row = (role: string, n: number, content: unknown) => ({
      type: role,
      uuid: `${role}-${i}`,
      timestamp: at(n),
      sessionId: SESSION,
      cwd,
      message: { role, content },
    })
    const said =
      i === 3 ? 'The **marmalade** `recipe` is here.' : `Reply number ${i}.\n\nA second paragraph.`
    const question = row('user', 0, i === 150 ? 'More Marmalade please' : `Question number ${i}`)
    const reply = row('assistant', 3, [{ type: 'text', text: said }])
    if (i !== 200) return [question, reply]
    // A command whose output says it early, past the last lines a card shows
    const output = ['quince found', ...Array.from({ length: 40 }, (_, n) => `output line ${n}`)].join('\n')
    const call = { type: 'tool_use', id: 'toolu_find', name: 'Bash', input: { command: 'make jam' } }
    const result = { type: 'tool_result', tool_use_id: 'toolu_find', content: output }
    return [
      question,
      { ...row('assistant', 1, [call]), uuid: `call-${i}` },
      { ...row('user', 2, [result]), uuid: `result-${i}` },
      reply,
    ]
  }).flat()
  return `${rows.map((r) => JSON.stringify(r)).join('\n')}\n`
}

test.describe('find in a conversation', () => {
  test.skip(
    !socket || process.platform !== 'linux',
    'needs TMUX_SOCKET of the server under test (Linux)',
  )
  test.describe.configure({ mode: 'serial' })

  let windowName = ''
  let windowId = ''
  let claudeDir = ''
  let cwd = ''

  test.beforeAll(async ({ playwright }, testInfo) => {
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    expect((await api.get('/api/mux/snapshot')).ok()).toBe(true)
    await api.dispose()
    windowName = `find-${Date.now()}`
    claudeDir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-claude-'))
    cwd = realpathSync(mkdtempSync(path.join(tmpdir(), 'termote-e2e-find-')))
    const project = path.join(claudeDir, 'projects', cwd.replace(/[^A-Za-z0-9]/g, '-'))
    mkdirSync(project, { recursive: true })
    writeFileSync(path.join(project, `${SESSION}.jsonl`), transcript(cwd))
    windowId = tmux(
      'new-window', '-P', '-F', '#{window_id}', '-t', `${tmuxSession}:`, '-n', windowName, '-c', cwd,
      'env', `CLAUDE_CONFIG_DIR=${claudeDir}`, 'bash', fakeClaude, '--resume', SESSION,
    ).trim()
  })

  test.afterAll(() => {
    try {
      if (windowId) tmux('kill-window', '-t', windowId)
    } catch {
      // Already gone
    }
    for (const dir of [claudeDir, cwd]) {
      if (dir) rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
    }
  })

  // What is painted as the current match, and whether it is in the view
  const currentMatch = (page: Page) =>
    page.evaluate(() => {
      const [range] = [...(CSS.highlights.get('termote-find-current') ?? [])] as Range[]
      const list = document.querySelector('[data-chat-view] section')
      if (!range || !list) return null
      const at = range.getBoundingClientRect()
      const view = list.getBoundingClientRect()
      return { text: range.toString(), shows: at.top >= view.top && at.bottom <= view.bottom }
    })

  test('goes to old messages, drawn as needed', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('tab', { name: new RegExp(windowName) }).click()
    await page.getByRole('tablist', { name: 'View' }).getByRole('tab', { name: 'Chat' }).click({ timeout: 15000 })
    const conversation = page.getByRole('region', { name: 'Conversation' })
    await expect(conversation).toContainText(`Reply number ${TURNS - 1}.`)
    await expect(conversation).not.toContainText('Marmalade')

    // From the message box
    await page.getByRole('textbox', { name: 'Message to Claude Code' }).click()
    await page.keyboard.press('ControlOrMeta+f')
    const box = page.getByRole('textbox', { name: 'Find', exact: true })
    await expect(box).toBeFocused()
    await box.fill('marmalade')
    await expect(page.getByText('Message 1 of 2', { exact: true })).toBeVisible()
    await expect.poll(() => currentMatch(page)).toEqual({ text: 'Marmalade', shows: true })

    // Across Markdown's marks, in the oldest page
    await box.fill('marmalade recipe')
    await expect(page.getByText('Message 1 of 1', { exact: true })).toBeVisible()
    await expect.poll(() => currentMatch(page)).toEqual({ text: 'marmalade recipe', shows: true })
    // It stays there while the conversation is polled
    await page.waitForTimeout(2500)
    expect(await currentMatch(page)).toEqual({ text: 'marmalade recipe', shows: true })

    await page.keyboard.press('Escape')
    await expect(box).toBeHidden()
    expect(await currentMatch(page)).toBeNull()
  })

  test('finds what a command printed, once asked, and unfolds it', async ({ page }) => {
    tmux('select-window', '-t', windowId)
    await page.goto('/')
    await page.getByRole('tab', { name: new RegExp(windowName) }).click()
    await page.getByRole('tablist', { name: 'View' }).getByRole('tab', { name: 'Chat' }).click({ timeout: 15000 })
    await page.getByRole('button', { name: 'Find in conversation' }).click()
    const box = page.getByRole('textbox', { name: 'Find', exact: true })
    await box.fill('quince')
    await expect(page.getByText('No matches', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Search commands and output too' }).click()
    await expect(page.getByText('Message 1 of 1', { exact: true })).toBeVisible()
    await expect.poll(() => currentMatch(page)).toEqual({ text: 'quince', shows: true })

    // Gone from: folded again
    const conversation = page.getByRole('region', { name: 'Conversation' })
    await expect(conversation).toContainText('output line 5')
    await box.fill('marmalade recipe')
    await expect.poll(() => currentMatch(page)).toEqual({ text: 'marmalade recipe', shows: true })
    await expect(conversation).not.toContainText('output line 5')
  })

  test.describe('on a phone', () => {
    test.use({ viewport: { width: 360, height: 640 }, isMobile: true, hasTouch: true })

    test('fits the screen', async ({ page }, testInfo) => {
      tmux('select-window', '-t', windowId)
      await page.goto('/')
      await page.getByRole('button', { name: /^View: / }).click({ timeout: 15000 })
      await page.getByRole('menuitemradio', { name: 'Chat' }).click()
      await page.getByRole('button', { name: 'Find in conversation' }).click()
      await page.getByRole('textbox', { name: 'Find', exact: true }).fill('marmalade')
      await expect(page.getByText('Message 1 of 2', { exact: true })).toBeVisible()
      await page.getByRole('button', { name: 'Older message' }).click()
      await expect.poll(() => currentMatch(page)).toEqual({ text: 'marmalade', shows: true })
      const tools = page.getByRole('button', { name: 'Search commands and output too' })
      await tools.click()
      await page.getByRole('textbox', { name: 'Find', exact: true }).fill('quince')
      await expect.poll(() => currentMatch(page)).toEqual({ text: 'quince', shows: true })
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
      await page.screenshot({ path: testInfo.outputPath('phone.png') })
    })
  })
})
