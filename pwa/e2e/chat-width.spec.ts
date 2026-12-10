import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// Settings → Appearance → Chat width on a wide screen, against a stand-in
// Claude Code (tests/fixtures/fake-claude.sh) in a window of the server's
// tmux: the conversation and the composer share one centered column, as
// wide as the setting says, or the whole view at Full. Needs the socket and
// session of the server under test (TMUX_SOCKET, TMUX_SESSION); Linux only,
// like the stand-in.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'
const fakeClaude = path.resolve(
  import.meta.dirname,
  '../../tests/fixtures/fake-claude.sh',
)

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], {
    encoding: 'utf-8',
  })

test.describe('chat width', () => {
  test.skip(
    !socket || process.platform !== 'linux',
    'needs TMUX_SOCKET of the server under test (Linux)',
  )
  test.use({ viewport: { width: 1600, height: 900 } })

  let windowId = ''
  let link = ''
  const dirs: string[] = []

  test.beforeAll(async ({ playwright }, testInfo) => {
    // The server creates its tmux session on the first snapshot
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    expect((await api.get('/api/mux/snapshot')).ok()).toBe(true)
    const name = `fake-claude-width-${Date.now()}`
    const claudeDir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-claude-'))
    const cwd = mkdtempSync(path.join(tmpdir(), 'termote-e2e-cwd-'))
    dirs.push(claudeDir, cwd)
    windowId = tmux(
      'new-window',
      '-d',
      '-P',
      '-F',
      '#{window_id}',
      '-t',
      `${tmuxSession}:`,
      '-n',
      name,
      '-c',
      cwd,
      'env',
      `CLAUDE_CONFIG_DIR=${claudeDir}`,
      'bash',
      fakeClaude,
    ).trim()
    await expect(async () => {
      const s = await (await api.get('/api/mux/snapshot')).json()
      const group = s.groups.find((g: { tabs: { name: string }[] }) =>
        g.tabs.some((t) => t.name === name),
      )
      const tab = group?.tabs.find((t: { name: string }) => t.name === name)
      expect(tab?.panes?.[0]?.agent).toBeTruthy()
      link = `/#/s/${encodeURIComponent(group.id)}/${encodeURIComponent(tab.id)}?view=chat`
    }).toPass({ timeout: 15000 })
    await api.dispose()
  })

  test.afterAll(() => {
    try {
      if (windowId) tmux('kill-window', '-t', windowId)
    } catch {
      // Already gone
    }
    for (const dir of dirs)
      rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
  })

  // Opens the chat with the width saved in this browser, and returns the
  // boxes of the conversation's list, its column and the composer's column
  async function measure(page: Page, chatWidth: string) {
    await page.goto('/')
    await page.evaluate((w) => {
      localStorage.setItem('termote-settings', JSON.stringify({ chatWidth: w }))
    }, chatWidth)
    await page.goto(link)
    const conversation = page.getByRole('region', { name: 'Conversation' })
    await expect(conversation).toContainText('Fix the build please', {
      timeout: 15000,
    })
    const composer = page.getByRole('textbox', {
      name: 'Message to Claude Code',
    })
    await expect(composer).toBeVisible()
    const box = async (l: ReturnType<Page['locator']>) => {
      const b = await l.boundingBox()
      if (!b) throw new Error('not on screen')
      return b
    }
    return {
      list: await box(conversation),
      transcript: await box(conversation.locator('[data-chat-column]')),
      input: await box(
        page.locator('[data-chat-column]').filter({ has: composer }),
      ),
    }
  }

  test('Wide centers a 960px column that the composer shares', async ({
    page,
  }) => {
    const { list, transcript, input } = await measure(page, 'wide')
    // The view is wider than the column, or the test proves nothing
    expect(list.width).toBeGreaterThan(1100)
    expect(transcript.width).toBe(960)
    expect(input.width).toBe(960)
    // Centered in the list, edges in line with the composer's
    const leftGap = transcript.x - list.x
    const rightGap = list.x + list.width - (transcript.x + transcript.width)
    expect(Math.abs(leftGap - rightGap)).toBeLessThan(1)
    expect(Math.abs(transcript.x - input.x)).toBeLessThan(1)
  })

  test('Full keeps the whole width of the view', async ({ page }) => {
    const { list, transcript, input } = await measure(page, 'full')
    expect(transcript.width).toBeGreaterThan(1100)
    // The list's own padding on each side, nothing more
    expect(list.width - transcript.width).toBeLessThan(40)
    expect(input.width).toBeGreaterThan(1100)
  })
})
