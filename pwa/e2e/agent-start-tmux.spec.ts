import { execFileSync } from 'node:child_process'
import {
  chmodSync,
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, test } from './fixtures'

// Starting an agent with its first message from the Chat view on tmux, which
// has no agent.start: the server types `claude` into the pane's shell itself,
// the message read back from a file as its prompt argument. The window runs a
// bash without profile or rc files whose PATH starts with a `claude` that
// runs the stand-in (tests/fixtures/fake-claude.sh), so a real Claude Code
// is never started. Needs the socket and session of the server under test
// (TMUX_SOCKET, TMUX_SESSION); Linux only, like the stand-in.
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

test.describe('agent start on tmux', () => {
  test.skip(
    !socket || process.platform !== 'linux',
    'needs TMUX_SOCKET of the server under test (Linux)',
  )

  let windowName = ''
  // Windows made by a test, killed at the end
  const windows: string[] = []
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

    claudeDir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-start-claude-'))
    cwd = mkdtempSync(path.join(tmpdir(), 'termote-e2e-start-cwd-'))
    shims = mkdtempSync(path.join(tmpdir(), 'termote-e2e-start-shims-'))
    // The shim keeps the arguments it was run with, one per line
    writeFileSync(
      path.join(shims, 'claude'),
      `#!/usr/bin/env bash\nprintf '%s\\n' "$@" >${JSON.stringify(path.join(shims, 'args'))}\nexec bash ${JSON.stringify(fakeClaude)} "$@"\n`,
    )
    chmodSync(path.join(shims, 'claude'), 0o755)

    windowName = `agent-start-${Date.now()}`
    newWindow(windowName)
  })

  // A window with an idle bash whose claude is the stand-in
  const newWindow = (name: string) => {
    const id = tmux(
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
      `PATH=${shims}:${process.env.PATH ?? '/usr/bin:/bin'}`,
      `CLAUDE_CONFIG_DIR=${claudeDir}`,
      'bash',
      '--noprofile',
      '--norc',
    ).trim()
    windows.push(id)
    return id
  }

  test.afterAll(() => {
    for (const id of windows) {
      try {
        tmux('kill-window', '-t', id)
      } catch {
        // Already gone
      }
    }
    for (const dir of [claudeDir, cwd, shims]) {
      if (dir) rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
    }
  })

  test('starts Claude Code with the first message typed in the Chat view', async ({
    page,
  }) => {
    test.setTimeout(60_000)
    await page.goto('/')
    await page.evaluate(() => localStorage.clear())
    await page.reload()
    await page.getByRole('tab', { name: new RegExp(windowName) }).click()

    // An idle shell offers the Chat view with the start composer: the agent
    // is its chip, picked from a menu over it
    await page
      .getByRole('tablist', { name: 'View' })
      .getByRole('tab', { name: 'Chat' })
      .click({ timeout: 15_000 })
    const chip = page.getByRole('button', { name: 'Agent: Claude Code' })
    await chip.click()
    await expect(
      page.getByRole('menuitemradio', { name: 'Claude Code' }),
    ).toHaveAttribute('aria-checked', 'true')
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toBeHidden()

    // The first message starts the agent with it: shown at once, then read
    // back from the transcript (the stand-in sends its prompt argument as
    // its first message)
    const first = `hello from the start composer ${Date.now()}`
    const box = page.getByRole('textbox', { name: 'Message to Claude Code' })
    await box.fill(first)
    await page.getByRole('button', { name: 'Send' }).click()
    await expect(page.getByText(first, { exact: true }).first()).toBeVisible()

    // The line was typed into the pane's shell: once the agent runs there
    // its conversation shows, with the message and its answer
    const conversation = page.getByRole('region', { name: 'Conversation' })
    await expect(conversation).toContainText(`You said: ${first}`, {
      timeout: 20_000,
    })
    await expect(conversation).toContainText('Fix the build please')
    await expect(
      page.getByRole('textbox', { name: 'Message to Claude Code' }),
    ).toHaveValue('')
  })

  test('starts Claude Code in the mode picked on the composer chip', async ({
    page,
  }) => {
    test.setTimeout(60_000)
    const name = `agent-start-mode-${Date.now()}`
    newWindow(name)
    rmSync(path.join(shims, 'args'), { force: true })
    await page.goto('/')
    await page.evaluate(() => localStorage.clear())
    await page.reload()
    await page.getByRole('tab', { name: new RegExp(name) }).click()
    await page
      .getByRole('tablist', { name: 'View' })
      .getByRole('tab', { name: 'Chat' })
      .click({ timeout: 15_000 })

    // The mode chip starts at the agent's default from Settings: Claude
    // Code's default asks first
    const mode = page.getByRole('button', { name: 'Mode: Ask first' })
    await mode.click()
    await page.getByRole('menuitemradio', { name: /^Plan/ }).click()
    await expect(
      page.getByRole('button', { name: 'Mode: Plan' }),
    ).toBeVisible()

    const first = `plan this ${Date.now()}`
    await page
      .getByRole('textbox', { name: 'Message to Claude Code' })
      .fill(first)
    await page.getByRole('button', { name: 'Send' }).click()
    const conversation = page.getByRole('region', { name: 'Conversation' })
    await expect(conversation).toContainText(`You said: ${first}`, {
      timeout: 20_000,
    })
    // The server typed the mode's flags before the prompt's words
    const args = path.join(shims, 'args')
    await expect.poll(() => existsSync(args)).toBe(true)
    const argv = readFileSync(args, 'utf-8').split('\n')
    expect(argv.slice(0, 2)).toEqual(['--permission-mode', 'plan'])
    expect(argv).toContain(first)
  })
})
