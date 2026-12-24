import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, type Page, seedSettings, skipReleaseCheck, specSettings, test, watchViolations } from './fixtures'
import { type ApiRequest, BUDGET, checkBudget, limitOf, type Screen, WINDOW } from './request-budget'

// How often the PWA asks the server for each API while nothing happens, on the
// screens people leave open, against the limits of request-budget.ts. The
// agent is the stand-in Claude Code (tests/fixtures/fake-claude.sh) in a
// window of the server's tmux, working all along: Chat asks the most then. It
// needs the socket and session the server under test uses (TMUX_SOCKET,
// TMUX_SESSION); Linux only, like the stand-in.
const socket = process.env.TMUX_SOCKET
const tmuxSession = process.env.TMUX_SESSION || 'main'
const fakeClaude = path.resolve(import.meta.dirname, '../../tests/fixtures/fake-claude.sh')

const tmux = (...args: string[]) => execFileSync('tmux', ['-S', socket as string, ...args], { encoding: 'utf-8' })

const SCREENS = Object.keys(BUDGET) as Screen[]

// What shows once a screen is open
const shown: Record<Screen, (page: Page) => ReturnType<Page['locator']>> = {
  Terminal: (page) => page.locator('[data-testid="terminal-view"] .xterm'),
  Chat: (page) => page.getByRole('region', { name: 'Conversation' }),
  Changes: (page) => page.getByRole('complementary', { name: 'Changes' }),
  Overview: (page) => page.getByRole('region', { name: 'Agents' }),
}

test.describe('the check itself', () => {
  const asked = (n: number, url: string): ApiRequest[] => Array.from({ length: n }, () => ({ url, method: 'GET' }))
  // Each API of the Terminal screen, as often as it is expected
  const usual = [
    ...asked(6, '/api/mux/snapshot'),
    ...asked(6, '/api/mux/overview?pane=%251&limits=1'),
    ...asked(6, '/api/mux/overview?limits=1&only=accounts'),
    ...asked(6, '/api/mux/asks?state=open&delivery=1'),
    ...asked(3, '/api/mux/system'),
    ...asked(2, '/api/mux/jobs?all=1&listHash=x'),
  ]

  test('the usual requests are within the budget', () => {
    expect(checkBudget('Terminal', usual).problems).toEqual([])
  })

  test('an API over its limit fails, with its count and its limit in the table', () => {
    const { table, problems } = checkBudget('Terminal', [...usual, ...asked(4, '/api/mux/snapshot')])
    expect(problems).toEqual([`snapshot: 10 in ${WINDOW} s, limit ${limitOf({ period: 5 })} (OVER)`])
    expect(table).toMatch(/^snapshot +10 +9 +20 +18 +OVER$/m)
  })

  test('a new poll fails, a single read does not', () => {
    expect(checkBudget('Terminal', [...usual, ...asked(1, '/api/mux/templates')]).problems).toEqual([])
    expect(checkBudget('Terminal', [...usual, ...asked(2, '/api/mux/templates')]).problems).toHaveLength(1)
  })

  test('a screen that did not ask fails', () => {
    expect(checkBudget('Terminal', usual.slice(6)).problems).toEqual([expect.stringMatching(/^snapshot: 0 .*NEVER ASKED/)])
  })
})

test.describe('request budget', () => {
  test.skip(!socket || process.platform !== 'linux', 'needs TMUX_SOCKET of the server under test (Linux)')

  let dir = ''
  let windowId = ''

  test.afterEach(() => {
    try {
      if (windowId) tmux('kill-window', '-t', windowId)
    } catch {
      // Already gone
    }
    // The stand-in writes its session file once more as it exits
    if (dir) rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
  })

  test('no screen asks more often than its budget', async ({ browser, request }, testInfo) => {
    test.setTimeout(120_000)
    dir = mkdtempSync(path.join(tmpdir(), 'termote-e2e-budget-'))
    const repo = path.join(dir, 'repo')
    // A change for the Changes view
    execFileSync('git', ['init', '-q', repo])
    writeFileSync(path.join(repo, 'new.txt'), 'new\n')

    // The server creates its tmux session on the first snapshot
    expect((await request.get('/api/mux/snapshot')).ok()).toBe(true)
    const name = `budget-${Date.now()}`
    // Without -d it is the session's current window from the start. Opening a
    // pane's terminal makes its window the current one, and every page
    // follows: the Overview, opened with another window current, could take
    // the other pages away from the agent.
    windowId = tmux(
      'new-window', '-P', '-F', '#{window_id}', '-t', `${tmuxSession}:`, '-n', name, '-c', repo,
      'env', `CLAUDE_CONFIG_DIR=${path.join(dir, 'claude')}`, 'FAKE_CLAUDE_SLOW=300', 'bash', fakeClaude, 'slow',
    ).trim()
    // The tab's link, once the server sees its agent at work
    const working = async () => {
      const snap = await (await request.get('/api/mux/snapshot')).json()
      for (const g of snap.groups) {
        const tab = g.tabs.find((t: { name: string }) => t.name === name)
        if (tab?.panes[0]?.agent?.status === 'working') {
          return `/#/s/${encodeURIComponent(g.id)}/${encodeURIComponent(tab.id)}`
        }
      }
      return ''
    }
    await expect.poll(working, { timeout: 15_000 }).not.toBe('')
    const link = await working()

    // All at once, each in a browser context of its own: the time of one
    const pages = await Promise.all(
      SCREENS.map(async (screen) => {
        const context = await browser.newContext({
          ...testInfo.project.use,
          viewport: { width: 1280, height: 800 },
        })
        const page = await context.newPage()
        const violations = await watchViolations(page)
        await skipReleaseCheck(page)
        await seedSettings(page, specSettings())
        const requests: (ApiRequest & { at: number })[] = []
        page.on('request', (r) => requests.push({ url: r.url(), method: r.method(), at: Date.now() }))
        await page.goto(screen === 'Overview' ? '/#/overview' : `${link}?view=${screen.toLowerCase()}`)
        await expect(shown[screen](page)).toBeVisible({ timeout: 20_000 })
        return { screen, context, page, requests, violations }
      }),
    )
    // The reads a page makes as it opens are over
    await pages[0].page.waitForTimeout(6000)
    const from = Date.now()
    await pages[0].page.waitForTimeout(WINDOW * 1000)

    const results = pages.map(({ screen, requests }) =>
      checkBudget(screen, requests.filter((r) => r.at >= from && r.at < from + WINDOW * 1000)),
    )
    // Still at work: Chat asks less for an agent at rest
    expect(await working(), 'the agent works until the end').toBe(link)
    for (const { screen, page, violations } of pages) {
      await expect(shown[screen](page)).toBeVisible()
      expect(violations, `${screen}: Content-Security-Policy violations`).toEqual([])
    }
    await Promise.all(pages.map((p) => p.context.close()))

    // In the log of a run that passes too: what a new limit is read from
    const report = results.map((r) => r.table).join('\n\n')
    console.log(`\n${report}\n`)
    const problems = results.flatMap((r, i) => r.problems.map((p) => `${SCREENS[i]}: ${p}`))
    expect(
      problems.length,
      `Requests over the budget of pwa/e2e/request-budget.ts (docs/performance-measurement.md):\n${problems.join('\n')}\n\n${report}\n`,
    ).toBe(0)
  })
})
