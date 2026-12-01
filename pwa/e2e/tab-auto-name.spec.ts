import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { APIRequestContext } from '@playwright/test'
import { expect, test } from './fixtures'

// A tmux window nobody named that runs Claude Code (the stand-in,
// tests/fixtures/fake-claude.sh, setting the title Claude Code gives a
// conversation) shows that title as its tab's name; Rename starts from
// tmux's own name and gives a fixed one. It needs the socket and session of
// the server under test (TMUX_SOCKET, TMUX_SESSION), so it never opens a
// window in someone's own tmux; Linux only, like the stand-in.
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

interface Tab {
  key?: string
  name: string
  autoNamed?: boolean
}

// The window's tab in the snapshot, by its tmux window id
async function tabOf(request: APIRequestContext, windowId: string) {
  const snap = await (await request.get('/api/mux/snapshot')).json()
  return (snap.groups as { tabs: Tab[] }[])
    .flatMap((g) => g.tabs)
    .find((t) => t.key === windowId)
}

test.describe('tab named by its agent', () => {
  test.skip(
    !socket || process.platform !== 'linux',
    'needs TMUX_SOCKET of the server under test (Linux)',
  )

  const topic = `Fix upload test ${Date.now()}`
  const renamed = `uploads-${Date.now()}`
  let claudeDir = ''
  let cwd = ''
  let windowId = ''

  test.beforeAll(() => {
    claudeDir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-claude-'))
    cwd = mkdtempSync(path.join(tmpdir(), 'termote-e2e-cwd-'))
    // No -n: tmux names the window itself (automatic-rename)
    windowId = tmux(
      'new-window',
      '-d',
      '-P',
      '-F',
      '#{window_id}',
      '-t',
      `${tmuxSession}:`,
      '-c',
      cwd,
      'env',
      `CLAUDE_CONFIG_DIR=${claudeDir}`,
      `FAKE_CLAUDE_TITLE=✳ ${topic}`,
      'bash',
      fakeClaude,
    ).trim()
    tmux('select-window', '-t', windowId)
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

  test("shows the agent's title until the tab is renamed", async ({ page, request }) => {
    test.setTimeout(60_000)
    await expect
      .poll(async () => (await tabOf(request, windowId))?.autoNamed, { timeout: 15_000 })
      .toBe(true)
    // tmux names the window after what runs in it (it changes as the
    // stand-in starts), so the tests below read its name when they need it
    const windowName = () =>
      tmux('display-message', '-p', '-t', windowId, '#{window_name}').trim()
    const autoRename = () =>
      tmux('display-message', '-p', '-t', windowId, '#{automatic-rename}').trim()

    await page.goto('/')
    const tab = page.getByRole('tab', { name: topic })
    await expect(tab).toBeVisible({ timeout: 15_000 })
    // The hover names the tab as tmux does too, on a line of its own. The
    // page may have read the window while tmux still called it after its
    // first program: it follows tmux at its next poll (5 s), so the wait
    // covers more than one.
    await expect
      .poll(
        async () => {
          const [first, second] = (await tab.getAttribute('title'))?.split('\n') ?? []
          return second === windowName() ? first : `${first} / ${second} (tmux: ${windowName()})`
        },
        { timeout: 15_000 },
      )
      .toBe(topic)
    // Nothing was renamed in tmux: it still names the window itself
    expect(autoRename()).toBe('1')

    await tab.focus()
    await page.keyboard.press('F2')
    // The field starts from tmux's name, not the agent's title
    const field = page.getByRole('textbox', { name: /^New name for / })
    await expect(field).toHaveValue(windowName())
    await field.fill(renamed)
    await field.press('Enter')

    await expect(page.getByRole('tab', { name: renamed })).toBeVisible()
    await expect(page.getByRole('tab', { name: topic })).toHaveCount(0)
    await expect
      .poll(async () => await tabOf(request, windowId))
      .toMatchObject({ name: renamed })
    expect((await tabOf(request, windowId))?.autoNamed).toBeFalsy()
    expect(autoRename()).toBe('0')
    // After the next snapshot too
    await page.reload()
    await expect(page.getByRole('tab', { name: renamed })).toBeVisible({ timeout: 15_000 })
    await expect(page.getByRole('tab', { name: topic })).toHaveCount(0)
  })
})
