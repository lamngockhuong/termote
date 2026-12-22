import { execFileSync, spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { expect, test } from './fixtures'

// An agent proposes a repository's worktree setup with the CLI (Termote
// worktree-setup propose), which reaches only a native server's local
// socket: the CI job's settings server, without sign-in, in its own HOME and
// XDG dirs (TERMOTE_E2E_SETTINGS_CLI, TERMOTE_E2E_SETTINGS_ROOT). The page
// shows the proposal beside the setup it replaces; without sign-in the
// browser may not apply it, so Apply stays off (the Go tests apply one).
const cli = process.env.TERMOTE_E2E_SETTINGS_CLI
const root = process.env.TERMOTE_E2E_SETTINGS_ROOT

function run(args: string[]) {
  const env: NodeJS.ProcessEnv = {}
  for (const [k, v] of Object.entries(process.env)) if (!k.startsWith('TERMOTE_')) env[k] = v
  Object.assign(env, {
    HOME: `${root}/home`,
    XDG_CONFIG_HOME: `${root}/config`,
    XDG_STATE_HOME: `${root}/state`,
    XDG_CACHE_HOME: `${root}/cache`,
    XDG_DATA_HOME: `${root}/data`,
  })
  return spawnSync(cli as string, args, { env, encoding: 'utf-8' })
}

test.describe('worktree setup proposed by an agent', () => {
  test.skip(!cli || !root, 'needs TERMOTE_E2E_SETTINGS_CLI and TERMOTE_E2E_SETTINGS_ROOT (a native server)')

  let repo = ''
  let groupId = ''

  test.beforeAll(async ({ playwright }, testInfo) => {
    repo = mkdtempSync(join(tmpdir(), 'e2e-setup-repo-'))
    const git = (...a: string[]) => execFileSync('git', ['-C', repo, ...a], { stdio: 'ignore' })
    git('init', '-q', '-b', 'main')
    git('-c', 'user.name=e2e', '-c', 'user.email=e2e@example.com', 'commit', '-q', '--allow-empty', '-m', 'init')
    const api = await playwright.request.newContext({ baseURL: testInfo.project.use.baseURL })
    const made = await api.post('/api/mux/groups', { data: { name: 'e2e-setup-proposal', cwd: repo } })
    expect(made.ok(), await made.text()).toBe(true)
    groupId = (await made.json()).id
    await api.dispose()
  })

  test.afterAll(async ({ playwright }, testInfo) => {
    const api = await playwright.request.newContext({ baseURL: testInfo.project.use.baseURL })
    if (groupId) await api.delete(`/api/mux/groups/${encodeURIComponent(groupId)}`)
    await api.dispose()
    if (repo) rmSync(repo, { recursive: true, force: true })
  })

  test('the CLI checks the setup, and the page shows it beside the current one', async ({ page }) => {
    const bad = run(['worktree-setup', 'propose', '--workspace', groupId, '{"copy":["../x"]}'])
    expect(bad.status, bad.stderr).toBe(1)
    expect(bad.stderr).toContain('copy[0]: goes outside the checkout')

    // A phone, where a sideways scrollbar does not show
    await page.setViewportSize({ width: 390, height: 844 })
    const long = `pnpm install --frozen-lockfile && echo ${'x'.repeat(180)} && echo end`
    const ok = run(['worktree-setup', 'propose', '--workspace', groupId, JSON.stringify({ copy: ['.env.local'], setup: [long] })])
    expect(ok.status, ok.stderr).toBe(0)
    expect(ok.stdout).toContain('Proposed a worktree setup for')
    expect(ok.stdout).toContain('apply it under Worktrees > Setup')

    const shown = run(['worktree-setup', 'show', '--workspace', groupId])
    expect(shown.status, shown.stderr).toBe(0)
    expect(shown.stdout).toContain('None.')

    await page.goto('/')
    const bar = page.getByRole('status').filter({ hasText: /An agent proposes a worktree setup for/ })
    await expect(bar).toBeVisible({ timeout: 15000 })
    await bar.getByRole('button', { name: 'Review' }).click()
    const dialog = page.getByRole('dialog', { name: 'Proposed worktree setup' })
    // Every command whole, never cut short
    await expect(dialog).toContainText(long)
    await expect(dialog).toContainText('.env.local')
    // Nor past the edge of the view: it wraps, to its last character
    const line = dialog.getByTestId('setup-diff-setup').getByText(long)
    await line.scrollIntoViewIfNeeded()
    const box = await line.evaluate((el) => {
      const text = el.firstChild as Text
      const end = document.createRange()
      end.setStart(text, text.length - 1)
      end.setEnd(text, text.length)
      const list = el.closest('ul') as HTMLElement
      const edge = list.getBoundingClientRect()
      const last = end.getBoundingClientRect()
      return {
        scrolls: list.scrollWidth > list.clientWidth,
        inside: last.width > 0 && last.left >= edge.left && last.right <= edge.right,
        onScreen: edge.left >= 0 && edge.right <= window.innerWidth,
      }
    })
    expect(box).toEqual({ scrolls: false, inside: true, onScreen: true })
    await expect(dialog).toContainText('Only a browser signed in with the password')
    await expect(dialog.getByRole('button', { name: 'Apply' })).toBeDisabled()
  })
})
