import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Page, test, watchViolations } from './fixtures'
import { deviceId, makeCode, pairStranger } from './pairing'

// A pull request trigger against the real server and the stand-in gh
// (pwa/e2e/bin/gh, first on the server's PATH in CI, answering from the
// files this spec writes in TERMOTE_E2E_GH_DIR), in a throwaway repository
// whose origin is on github.com, opened as a tmux session of its own.
// Saving a trigger approves it, which only a browser signed in to the server
// may do: this runs against CI's server with sign-in (TERMOTE_E2E_AUTH=1),
// from a paired full device. Automation is off there, so the job is made
// from the trigger's template and waits; no base is fetched and no agent
// starts. It never reaches GitHub.
const socket = process.env.TMUX_SOCKET
const ghDir = process.env.TERMOTE_E2E_GH_DIR ?? ''
const tag = `${Date.now()}`
const SESSION = `e2e-prs-${tag}`
const TITLE = `e2e reviews ${tag}`
const DEVICE = `e2e-prs-${tag}`
const GH_REPO = 'github.com/e2e/prs'
const PROMPT = 'Review {url} at {head7} into {base} by {author}, round {round}'

const tmux = (...args: string[]) =>
  execFileSync('tmux', ['-S', socket as string, ...args], {
    encoding: 'utf-8',
  })

const git = (cwd: string, ...args: string[]) => execFileSync('git', args, { cwd, encoding: 'utf-8' })

// What the server's --jq filters print (the stand-in applies none): an
// account, and an open pull request into base
const ALICE = { id: 101, login: 'alice', type: 'User' }
const CAROL = { id: 303, login: 'carol', type: 'User' }
const pull = (
  number: number,
  userId: number,
  login: string,
  created: string,
  { base = 'main', reviewers = [CAROL.id] } = {},
) => ({
  number,
  draft: false,
  created_at: created,
  head_sha: String(number).repeat(40).slice(0, 40),
  head_repo: 'e2e/prs',
  base,
  user_id: userId,
  user_login: login,
  user_type: 'User',
  reviewer_ids: reviewers,
})

test.describe('a pull request trigger', () => {
  test.skip(
    process.env.TERMOTE_E2E_GH !== '1' ||
      process.env.TERMOTE_E2E_AUTH !== '1' ||
      !ghDir ||
      !socket ||
      process.platform !== 'linux',
    'needs the stand-in gh on the PATH of a server with sign-in (TERMOTE_E2E_GH=1, TERMOTE_E2E_AUTH=1, TERMOTE_E2E_GH_DIR) and TMUX_SOCKET',
  )

  let repo = ''

  test.beforeAll(() => {
    mkdirSync(ghDir, { recursive: true })
    // The authors are read when the trigger is saved; no pull request yet
    writeFileSync(path.join(ghDir, 'user-alice.json'), JSON.stringify(ALICE))
    writeFileSync(path.join(ghDir, 'user-carol.json'), JSON.stringify(CAROL))
    // The stand-in gh answers as signed in for this spec only: the other
    // specs on this server see a gh without a login, as without the stand-in
    writeFileSync(path.join(ghDir, 'signed-in'), '')
    rmSync(path.join(ghDir, 'pulls.json'), { force: true })
    repo = mkdtempSync(path.join(tmpdir(), 'termote-e2e-prs-repo-'))
    git(repo, 'init', '-q', '-b', 'main')
    git(repo, '-c', 'user.email=e2e@example.com', '-c', 'user.name=e2e', 'commit', '-q', '--allow-empty', '-m', 'init')
    git(repo, 'remote', 'add', 'origin', `https://${GH_REPO}.git`)
    tmux('new-session', '-d', '-s', SESSION, '-c', repo)
  })

  test.afterAll(async ({ playwright }, testInfo) => {
    try {
      tmux('kill-session', '-t', `=${SESSION}`)
    } catch {
      // Already gone
    }
    const api = await playwright.request.newContext({
      baseURL: testInfo.project.use.baseURL,
      httpCredentials: testInfo.project.use.httpCredentials,
    })
    const headers = { 'Content-Type': 'application/json' }
    const list = await (await api.get('/api/mux/jobs?all=1')).json()
    for (const j of list.jobs ?? []) {
      if (!j.title?.startsWith(TITLE)) continue
      await api.delete(`/api/mux/jobs/${j.id}?updated=${encodeURIComponent(j.updated)}`, { headers })
    }
    const triggers = await (await api.get('/api/mux/pr-triggers')).json()
    for (const t of triggers.triggers ?? []) {
      if (t.title !== TITLE) continue
      await api.delete(`/api/mux/pr-triggers/${t.id}?updated=${encodeURIComponent(t.updated)}`, { headers })
    }
    const devices = await (await api.get('/api/mux/devices')).json()
    for (const d of devices.devices ?? []) {
      if (d.name === DEVICE) await api.delete(`/api/mux/devices/${d.id}`, { headers })
    }
    await api.dispose()
    if (repo) rmSync(repo, { recursive: true, force: true, maxRetries: 5 })
    for (const f of ['signed-in', 'user-alice.json', 'user-carol.json', 'pulls.json']) rmSync(path.join(ghDir, f), { force: true })
  })

  test("adds a job from its template for an allowlisted author's new pull request into its base that asks its reviewer, none for others", async ({
    browser,
    baseURL,
    request,
  }) => {
    test.setTimeout(150_000)
    const violations: string[][] = []
    let page: Page | undefined
    try {
      // A paired full device: signed in, so it may save (approve) a trigger
      // As the fixtures do for page: watch the policy, and no release check
      // (GitHub)
      page = await pairStranger(browser, baseURL, (await makeCode(request, 'full', DEVICE)).code, async (p) => {
        violations.push(await watchViolations(p))
        await p.addInitScript(() =>
          localStorage.setItem(
            'termote-update-check',
            JSON.stringify({ version: '1.0.0', url: '', checkedAt: Date.now() }),
          ),
        )
      })
      expect(await deviceId(request, DEVICE)).toBeTruthy()
      await page.goto('/#/overview')
      await expect(page.getByRole('region', { name: 'Agents' })).toBeVisible({ timeout: 15_000 })
      await page.getByRole('tab', { name: /^Plan/ }).click()
      const plan = page.getByRole('region', { name: 'Plan' })
      const section = page.getByRole('region', { name: 'Pull request triggers' })
      await expect(section).toBeVisible({ timeout: 15_000 })

      await section.getByRole('button', { name: 'New trigger' }).click()
      const form = page.getByRole('dialog', { name: 'New pull request trigger' })
      await form.getByLabel('Title').fill(TITLE)
      await form.getByRole('combobox', { name: 'Workspace' }).selectOption({ label: SESSION })
      await form.getByLabel('Authors').fill('@alice')
      // Saved only once the form showed whose each login is
      await form.getByLabel('Reviewers (optional)').fill('@carol')
      await expect(form.getByRole('button', { name: 'Save and approve' })).toBeDisabled()
      await form.getByLabel('Reviewers (optional)').blur()
      await expect(form.getByRole('list', { name: 'Reviewers on GitHub' })).toContainText('@carol is account 303', {
        timeout: 30_000,
      })
      // The base: the default branch of the workspace's GitHub repository
      await expect(form.getByLabel('Base branch')).toHaveValue('main', { timeout: 30_000 })
      // A variable it does not have blocks the save
      const prompt = form.getByRole('textbox', { name: 'Prompt' })
      await prompt.fill('Review {title}')
      await expect(form.getByRole('alert')).toContainText('names a variable a trigger does not have')
      await expect(form.getByRole('button', { name: 'Save and approve' })).toBeDisabled()
      await prompt.fill(PROMPT)
      await expect(form.getByRole('region', { name: 'Preview, for pull request #42' })).toContainText(
        'Review https://github.com/octo-org/app/pull/42 at 3f9c2a1 into main by octocat, round 1',
      )
      await form.getByLabel('Worktree branch (optional)').fill('review')
      await expect(form.getByText(/review-pr42-r1-a1b2c3/)).toBeVisible()
      // The setup is off unless asked for
      await expect(form.getByLabel('Run the worktree setup')).not.toBeChecked()
      // Whatever the mode, the sheet says what the agent reads and may run
      await expect(form.getByTestId('pr-trigger-risk')).toContainText("it runs the author's code")
      await expect(form.getByRole('option', { name: 'Bypass permissions' })).toHaveCount(0)
      await form.getByRole('button', { name: 'Save and approve' }).click()
      await expect(form).toHaveCount(0, { timeout: 60_000 })

      const row = section.getByRole('listitem').filter({ hasText: TITLE })
      await expect(row).toContainText('Authors: @alice · Reviewers: @carol')
      await expect(row).toContainText('Into main')
      // Its first read finds no pull request; the repository is read from
      // the workspace's origin
      await expect(row).toContainText(GH_REPO, { timeout: 60_000 })

      // Opened after the trigger was saved: new to it. #7 by alice into
      // main, #8 by someone the trigger does not take, #9 by alice into
      // another branch, #6 by alice with no reviewer asked
      const created = new Date(Date.now() + 60_000).toISOString().replace(/\.\d+Z$/, 'Z')
      writeFileSync(
        path.join(ghDir, 'pulls.json'),
        JSON.stringify([
          pull(9, ALICE.id, 'alice', created, { base: 'dev' }),
          pull(8, 202, 'mallory', created),
          pull(7, ALICE.id, 'alice', created),
          pull(6, ALICE.id, 'alice', created, { reviewers: [] }),
        ]),
      )
      // Saving it again has the server read its pull requests at once
      await row.getByRole('button', { name: `Edit ${TITLE}` }).click()
      const edit = page.getByRole('dialog', { name: `Edit ${TITLE}` })
      await edit.getByRole('button', { name: 'Save and approve' }).click()
      await expect(edit).toHaveCount(0, { timeout: 60_000 })

      const job = `${TITLE} · PR #7`
      const made = row.getByRole('list', { name: `Pull requests ${TITLE} added jobs for` })
      await expect(made.getByRole('button', { name: job })).toBeVisible({ timeout: 60_000 })
      await expect(made).not.toContainText('#8')
      await expect(made).not.toContainText('#9')
      await expect(made).not.toContainText('#6')

      const card = plan.getByRole('article', { name: job })
      await expect(card).toBeVisible({ timeout: 30_000 })
      await expect(plan.getByRole('article', { name: `${TITLE} · PR #8` })).toHaveCount(0)
      await expect(plan.getByRole('article', { name: `${TITLE} · PR #9` })).toHaveCount(0)
      await card.getByRole('button', { name: job }).click()
      const panel = page.getByRole('complementary', { name: job }).or(page.getByRole('dialog', { name: job }))
      const run = panel.getByRole('region', { name: 'Run on its own' })
      // The prompt filled in, the branch named for the pull request, the
      // round and the job, made from the trigger's base
      await expect(run).toContainText(`Review https://${GH_REPO}/pull/7 at 7777777 into main by alice, round 1`)
      await expect(run).toContainText(/review-pr7-r1-[0-9a-f]{6}/)
      await expect(run).toContainText('from main')
      await expect(run).toContainText('without the worktree setup')
      await expect(run).not.toContainText('Reviews pull request')
      // Approved by the trigger; Automation is off, so it waits
      await expect(run.getByRole('status')).toContainText('Approved')
      expect(violations.flat(), 'Content-Security-Policy violations').toEqual([])
    } finally {
      await page?.context().close()
    }
  })
})
