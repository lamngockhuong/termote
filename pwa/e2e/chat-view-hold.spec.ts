import { execFileSync } from 'node:child_process'
import {
  chmodSync,
  copyFileSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, test } from './fixtures'

// The Chat view across an agent's start and exit on tmux. The snapshot lags
// both: the pane already runs `claude` (not a shell, so no start is offered)
// before the agent is reported, and after /exit the agent is gone while the
// process still ends. The stand-in (tests/fixtures/fake-claude.sh) makes each
// gap longer than the shortest poll (3 s), so a snapshot read always lands in
// it: FAKE_CLAUDE_REGISTER_DELAY before its session file, FAKE_CLAUDE_EXIT_DELAY
// after it removed it on /exit. It runs through a copy of bash named
// `claude`, so the pane's command is not a shell. Needs the socket and
// session of the server under test (TMUX_SOCKET, TMUX_SESSION); Linux only,
// like the stand-in.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'
const fakeClaude = path.resolve(
  import.meta.dirname,
  '../../tests/fixtures/fake-claude.sh',
)
const GAP_SECONDS = '3.5'

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], {
    encoding: 'utf-8',
  })

declare global {
  interface Window {
    __chatHold?: { gone: number; unselected: number; watchSelected: boolean }
    __startingShown?: number
  }
}

test.describe('Chat view across an agent start and exit', () => {
  test.skip(
    !socket || process.platform !== 'linux',
    'needs TMUX_SOCKET of the server under test (Linux)',
  )

  let windowName = ''
  let windowId = ''
  let claudeDir = ''
  let cwd = ''
  let shims = ''

  test.beforeAll(async ({ playwright }, testInfo) => {
    // The server creates its tmux session on the first snapshot
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    const snap = await api.get('/api/mux/snapshot')
    expect(snap.ok()).toBe(true)
    await api.dispose()

    claudeDir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-hold-claude-'))
    cwd = mkdtempSync(path.join(tmpdir(), 'termote-e2e-hold-cwd-'))
    shims = mkdtempSync(path.join(tmpdir(), 'termote-e2e-hold-shims-'))
    // bin/claude is bash under another name: the process the pane shows
    mkdirSync(path.join(shims, 'bin'))
    copyFileSync('/bin/bash', path.join(shims, 'bin', 'claude'))
    chmodSync(path.join(shims, 'bin', 'claude'), 0o755)
    writeFileSync(
      path.join(shims, 'claude'),
      `#!/bin/sh\nexec ${JSON.stringify(path.join(shims, 'bin', 'claude'))} ${JSON.stringify(fakeClaude)} "$@"\n`,
    )
    chmodSync(path.join(shims, 'claude'), 0o755)

    windowName = `chat-hold-${Date.now()}`
    windowId = tmux(
      'new-window',
      '-d',
      '-P',
      '-F',
      '#{window_id}',
      '-t',
      `${tmuxSession}:`,
      '-n',
      windowName,
      '-c',
      cwd,
      'env',
      `PATH=${shims}:${process.env.PATH ?? '/usr/bin:/bin'}`,
      `CLAUDE_CONFIG_DIR=${claudeDir}`,
      `FAKE_CLAUDE_REGISTER_DELAY=${GAP_SECONDS}`,
      `FAKE_CLAUDE_EXIT_DELAY=${GAP_SECONDS}`,
      'bash',
      '--noprofile',
      '--norc',
    ).trim()
  })

  test.afterAll(() => {
    try {
      if (windowId) tmux('kill-window', '-t', windowId)
    } catch {
      // Already gone
    }
    for (const dir of [claudeDir, cwd, shims]) {
      if (dir) rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
    }
  })

  test('keeps the Chat button, and a reader on the Chat, through both edges', async ({
    page,
  }) => {
    test.setTimeout(90_000)
    await page.goto('/')
    // The shortest poll: a read lands in each gap
    await page.evaluate(() => {
      localStorage.clear()
      localStorage.setItem(
        'termote-settings',
        JSON.stringify({ pollInterval: 3 }),
      )
    })
    await page.reload()
    await page.getByRole('tab', { name: new RegExp(windowName) }).click()
    const chatTab = page
      .getByRole('tablist', { name: 'View' })
      .getByRole('tab', { name: 'Chat' })
    // An idle shell offers the Chat (its start composer)
    await expect(chatTab).toBeVisible({ timeout: 15_000 })

    // Records every moment the Chat button is gone from the switcher, and
    // once asked, every moment it is not the current view
    await page.evaluate(() => {
      const state = { gone: 0, unselected: 0, watchSelected: false }
      window.__chatHold = state
      const check = () => {
        const tab = document.querySelector(
          '[role="tablist"][aria-label="View"] [role="tab"][title="Chat"]',
        )
        if (!tab) state.gone++
        else if (
          state.watchSelected &&
          tab.getAttribute('aria-selected') !== 'true'
        )
          state.unselected++
      }
      new MutationObserver(check).observe(document.body, {
        subtree: true,
        childList: true,
        attributes: true,
        attributeFilter: ['aria-selected', 'title'],
      })
    })
    const seen = () => page.evaluate(() => ({ ...window.__chatHold }))

    // Start: typed in the terminal, as a user would
    tmux('send-keys', '-t', windowId, 'claude', 'Enter')
    await chatTab.click()
    const conversation = page.getByRole('region', { name: 'Conversation' })
    await expect(conversation).toContainText('Fix the build please', {
      timeout: 30_000,
    })
    expect((await seen()).gone).toBe(0)

    // Exit, read from the Chat: it stays the current view and ends on the
    // start composer of the shell that is back
    await page.evaluate(() => {
      if (window.__chatHold) window.__chatHold.watchSelected = true
    })
    tmux('send-keys', '-t', windowId, '-l', '/exit')
    tmux('send-keys', '-t', windowId, 'Enter')
    await expect(
      page.getByRole('button', { name: 'Agent: Claude Code' }),
    ).toBeVisible({ timeout: 30_000 })
    await expect(chatTab).toHaveAttribute('aria-selected', 'true')
    expect(await seen()).toMatchObject({ gone: 0, unselected: 0 })
  })

  // An agent started from the Chat keeps its start record while it runs.
  // After /exit the snapshot drops the agent while the pane still names
  // `claude`: that record must not make the exit read as a start ("Claude
  // Code is starting…").
  test('an agent started from the Chat never reads as starting once it quits', async ({
    page,
  }) => {
    test.setTimeout(90_000)
    await page.goto('/')
    await page.evaluate(() => {
      localStorage.clear()
      localStorage.setItem(
        'termote-settings',
        JSON.stringify({ pollInterval: 3 }),
      )
    })
    await page.reload()
    await page.getByRole('tab', { name: new RegExp(windowName) }).click()
    await page
      .getByRole('tablist', { name: 'View' })
      .getByRole('tab', { name: 'Chat' })
      .click()
    // The start composer's chip: the first message starts Claude Code
    const chip = page.getByRole('button', { name: 'Agent: Claude Code' })
    await expect(chip).toBeVisible({ timeout: 30_000 })
    const first = `started from the Chat ${Date.now()}`
    await page
      .getByRole('textbox', { name: 'Message to Claude Code' })
      .fill(first)
    await page.getByRole('button', { name: 'Send' }).click()
    // The message shows at once as a pending bubble: wait for the agent's
    // answer, read from its transcript, so the agent runs before /exit
    const conversation = page.getByRole('region', { name: 'Conversation' })
    await expect(conversation).toContainText(`You said: ${first}`, {
      timeout: 30_000,
    })

    // Every moment the starting line shows from here on
    await page.evaluate(() => {
      window.__startingShown = 0
      const main = document.querySelector('main') ?? document.body
      new MutationObserver(() => {
        if (main.textContent?.includes('Claude Code is starting…')) {
          window.__startingShown = (window.__startingShown ?? 0) + 1
        }
      }).observe(main, { subtree: true, childList: true, characterData: true })
    })
    tmux('send-keys', '-t', windowId, '-l', '/exit')
    tmux('send-keys', '-t', windowId, 'Enter')
    await expect(chip).toBeVisible({ timeout: 30_000 })
    expect(await page.evaluate(() => window.__startingShown)).toBe(0)
  })
})
