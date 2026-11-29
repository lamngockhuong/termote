import { execFileSync } from 'node:child_process'
import {
  appendFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join, relative } from 'node:path'
import { expect, type Page, test } from './fixtures'

// The worktree setup on a server of its own, the worktrees spec's: a
// throwaway repo (TERMOTE_E2E_REPO, under a temporary directory) and its
// group e2e-repo. A new worktree made from the PWA gets the repo's ignored
// .env.local and runs a setup command (a marker stands for pnpm install, so
// the job needs no network); the list shows the run and its log; removing
// it runs the teardown first. Only a browser that may give a grant changes
// the setup: with sign-in (TERMOTE_PASS, e2e-hc) the page saves it as the
// form would and also reruns it; without sign-in (e2e, e2e-herdr) the spec
// writes the server's own setup file instead, in the server's
// XDG_STATE_HOME (TERMOTE_E2E_SETUP_STATE), which a throwaway server has.
const enabled =
  process.env.TERMOTE_E2E_WORKTREES === '1' || process.env.TERMOTE_E2E_HERDR === '1'
const repo = process.env.TERMOTE_E2E_REPO ?? ''
const stateHome = process.env.TERMOTE_E2E_SETUP_STATE ?? ''
const pass = process.env.TERMOTE_PASS ?? ''
const SOURCE = 'e2e-repo'

function underTemp(path: string): boolean {
  const roots = [tmpdir(), process.env.RUNNER_TEMP ?? ''].filter(Boolean)
  const real = realpathSync(path)
  return roots.some((root) => {
    const rel = relative(realpathSync(root), real)
    return rel !== '' && !rel.startsWith('..') && !rel.startsWith('/')
  })
}

const git = (...args: string[]) =>
  execFileSync('git', ['-C', repo, ...args], {
    encoding: 'utf-8',
    stdio: ['ignore', 'pipe', 'pipe'],
  }).trim()

const pathOf = (branch: string) =>
  git('worktree', 'list', '--porcelain')
    .split('\n\n')
    .find((b) => b.includes(`branch refs/heads/${branch}\n`) || b.endsWith(`branch refs/heads/${branch}`))
    ?.match(/^worktree (.*)$/m)?.[1] ?? ''

async function open(page: Page) {
  await page.goto('/')
  await page.evaluate(() => localStorage.clear())
  if (pass) {
    await page.goto('/login')
    await page.getByLabel('Username').fill(process.env.TERMOTE_USER || 'admin')
    await page.getByLabel('Password').fill(pass)
    await page.getByRole('button', { name: 'Sign in' }).click()
  } else {
    await page.reload()
  }
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
}

const menuOf = (page: Page, name: string) =>
  page.getByRole('button', {
    name: new RegExp(`^Actions for .+ ${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`),
  })

const sectionOf = (page: Page, branch: string) =>
  page.locator('aside section').filter({ has: page.getByTitle(branch, { exact: true }) })

interface SetupConfig {
  copy: string[]
  symlink: string[]
  setup: string[]
  teardown: string[]
  setupTimeout: number
  teardownTimeout: number
}

// Saves cfg as the repo's setup: through the route, as the form does, for
// a page signed in; else in the server's own file, which it reads again on
// its next read.
async function saveSetup(page: Page, groupId: string, cfg: SetupConfig) {
  if (pass) {
    const res = await page.evaluate(
      async ({ groupId, cfg }) => {
        const get = await fetch(`/api/mux/worktree-setup?groupId=${encodeURIComponent(groupId)}`)
        const cur = await get.json()
        const put = await fetch('/api/mux/worktree-setup', {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ groupId, entry: cfg, updated: cur.entry?.updated ?? '' }),
        })
        return { status: put.status, body: await put.text() }
      },
      { groupId, cfg },
    )
    expect(res.status, res.body).toBe(200)
    return
  }
  const dir = join(stateHome, 'termote', 'worktree-setup')
  mkdirSync(dir, { recursive: true, mode: 0o700 })
  writeFileSync(
    join(dir, 'worktree-setup.json'),
    JSON.stringify({ v: 1, repos: [{ repo: realpathSync(repo), ...cfg, updated: new Date().toISOString() }] }),
    { mode: 0o600 },
  )
}

// Removes the repo's setup, so the other worktree specs run without it.
async function clearSetup(page: Page) {
  if (!pass) {
    rmSync(join(stateHome, 'termote', 'worktree-setup', 'worktree-setup.json'), { force: true })
    return
  }
  await page.evaluate(async (source) => {
    const snap = await (await fetch('/api/mux/snapshot')).json()
    const group = snap.groups.find((g: { name: string }) => g.name === source)
    if (!group) return
    const cur = await (await fetch(`/api/mux/worktree-setup?groupId=${encodeURIComponent(group.id)}`)).json()
    if (!cur.entry) return
    await fetch('/api/mux/worktree-setup', {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ groupId: group.id, updated: cur.entry.updated }),
    })
  }, SOURCE)
}

test.describe('Worktree setup', () => {
  test.skip(
    !enabled,
    'needs TERMOTE_E2E_WORKTREES=1: a server of its own and a throwaway repo (the e2e, e2e-hc and e2e-herdr jobs)',
  )
  test.skip(
    enabled && !pass && !stateHome,
    'without sign-in, needs TERMOTE_E2E_SETUP_STATE (the server under test XDG_STATE_HOME)',
  )

  let branch = ''
  let marks = ''

  test.beforeEach(async ({ request }) => {
    expect(repo, 'TERMOTE_E2E_REPO').not.toBe('')
    expect(underTemp(repo), 'TERMOTE_E2E_REPO is under a temporary directory').toBe(true)
    if (stateHome) expect(underTemp(stateHome), 'TERMOTE_E2E_SETUP_STATE is under a temporary directory').toBe(true)
    let snap = await (await request.get('/api/mux/snapshot')).json()
    expect(snap.caps.worktrees, 'caps.worktrees').toBe(true)
    if (!snap.groups.some((g: { name: string }) => g.name === SOURCE)) {
      const made = await request.post('/api/mux/groups', { data: { name: SOURCE, cwd: repo } })
      expect(made.ok(), await made.text()).toBe(true)
      await expect
        .poll(async () => {
          snap = await (await request.get('/api/mux/snapshot')).json()
          return snap.groups.some((g: { name: string }) => g.name === SOURCE)
        })
        .toBe(true)
    }
    // The file to copy: ignored, never committed
    // node_modules as a repository's .gitignore has it: the remove is clean
    appendFileSync(join(repo, '.git', 'info', 'exclude'), '\n.env.local\nnode_modules/\n')
    writeFileSync(join(repo, '.env.local'), 'E2E_SETUP=1\n', { mode: 0o600 })
    marks = mkdtempSync(join(tmpdir(), 'e2e-setup-'))
    branch = `e2e-setup-${Math.random().toString(36).slice(2, 8)}`
  })

  test.afterEach(async ({ page, request }) => {
    await clearSetup(page)
    const path = pathOf(branch)
    const snap = await (await request.get('/api/mux/snapshot')).json()
    const group = snap.groups.find(
      (g: { worktree?: { branch?: string } }) => g.worktree?.branch === branch,
    )
    if (group && path) {
      await request.delete(`/api/mux/worktrees/${group.id}`, { data: { force: true, path, branch } })
    }
    try {
      if (path) git('worktree', 'remove', '--force', path)
    } catch {
      // Removed by the test
    }
    git('worktree', 'prune')
    try {
      git('branch', '-D', branch)
    } catch {
      // Never made
    }
    rmSync(join(repo, '.env.local'), { force: true })
    rmSync(marks, { recursive: true, force: true })
  })

  test('a new worktree gets its copies and setup, and its teardown runs before the remove', async ({
    page,
    request,
  }) => {
    test.setTimeout(120_000)
    await open(page)
    const snap = await (await request.get('/api/mux/snapshot')).json()
    expect(snap.caps.worktreeSetup, 'caps.worktreeSetup').toBe(true)
    const source = snap.groups.find((g: { name: string }) => g.name === SOURCE)
    const slow = join(marks, 'slow')
    const teardown = join(marks, 'teardown.txt')
    await saveSetup(page, source.id, {
      copy: ['.env.local'],
      symlink: [],
      setup: [
        'mkdir -p node_modules && echo "$WORKTREE_BRANCH" > node_modules/.marker',
        `test ! -e '${slow}' || sleep 6`,
      ],
      teardown: [`echo "$WORKTREE_BRANCH" > '${teardown}'`],
      setupTimeout: 5,
      teardownTimeout: 2,
    })

    // The form shows what will run
    await menuOf(page, SOURCE).click()
    await page.getByRole('menuitem', { name: 'New worktree' }).click()
    await page.getByRole('button', { name: 'Worktree setup' }).click()
    const form = page.getByRole('dialog', { name: 'Worktree setup' })
    await expect(form).toContainText('.env.local', { timeout: 15000 })
    await expect(form).toContainText('mkdir -p node_modules')
    await expect(form).toContainText('Commands run with this PATH')
    if (!pass) await expect(form).toContainText('Only a browser signed in with the password')
    await page.keyboard.press('Escape')
    await expect(form).toBeHidden()

    await page.getByLabel('Branch (new, or one to check out)').fill(branch)
    await page.getByRole('button', { name: 'Create' }).click()
    await expect(sectionOf(page, branch)).toBeVisible({ timeout: 30000 })

    const path = pathOf(branch)
    expect(path).not.toBe('')
    expect(readFileSync(join(path, '.env.local'), 'utf-8')).toBe('E2E_SETUP=1\n')
    await expect.poll(() => existsSync(join(path, 'node_modules', '.marker')), { timeout: 30000 }).toBe(true)
    expect(readFileSync(join(path, 'node_modules', '.marker'), 'utf-8').trim()).toBe(branch)

    // The list shows the run, and its log for a full client
    await menuOf(page, SOURCE).click()
    await page.getByRole('menuitem', { name: 'Open worktree' }).click()
    const list = page.getByRole('dialog', { name: 'Open worktree' })
    // This worktree's row (one a failed run left would have its own)
    const row = list.getByRole('listitem').filter({ hasText: branch })
    await expect(row.getByText('Setup: done')).toBeVisible({ timeout: 15000 })
    await row.getByRole('button', { name: /^Setup log of / }).click()
    const log = page.getByRole('dialog', { name: /Setup log/ })
    await expect(log).toContainText('copy .env.local: copied', { timeout: 15000 })
    await expect(log).not.toContainText('E2E_SETUP=1')
    await page.keyboard.press('Escape')
    await page.keyboard.press('Escape')

    if (pass) {
      // Rerun: the lost file comes back; a second one while it runs is refused
      rmSync(join(path, '.env.local'))
      writeFileSync(slow, '')
      await menuOf(page, SOURCE).click()
      await page.getByRole('menuitem', { name: 'Open worktree' }).click()
      await row.getByRole('button', { name: /^Rerun the setup of / }).click()
      await expect.poll(() => existsSync(join(path, '.env.local')), { timeout: 15000 }).toBe(true)
      const again = await page.evaluate(
        async ({ groupId, path, branch }) => {
          const r = await fetch('/api/mux/worktree-setup/rerun', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ groupId, path, branch }),
          })
          return { status: r.status, body: await r.json() }
        },
        { groupId: source.id, path, branch },
      )
      expect(again.status).toBe(409)
      expect(again.body.code).toBe('setup_running')
      await expect(row.getByText('Setup: running')).toBeVisible({ timeout: 15000 })
      await page.keyboard.press('Escape')
      rmSync(slow)
    }

    // Remove: the teardown runs in the worktree first
    const name = await sectionOf(page, branch).getAttribute('aria-label')
    await menuOf(page, name ?? branch).click()
    await page.getByRole('menuitem', { name: 'Remove worktree' }).click()
    const confirm = page.getByRole('dialog', { name: `Remove worktree "${branch}"?` })
    await expect(confirm).toContainText('Its teardown runs first')
    await confirm.getByRole('button', { name: 'Remove worktree' }).click()
    await expect(sectionOf(page, branch)).toHaveCount(0, { timeout: 60000 })
    expect(existsSync(path)).toBe(false)
    expect(readFileSync(teardown, 'utf-8').trim()).toBe(branch)
  })
})
