import type { Page, Route } from '@playwright/test'
import { expect, test } from './fixtures'

// The Plan's schedules in the PWA. Saving one approves it, which needs a
// browser signed in with the password (canGrant), and CI's server has none,
// so this spec answers /api/mux/schedules itself, with an empty ledger; the
// preview of the next runs is the server's own. What the server checks and
// runs is in the Go tests (schedule_test.go, cron_expr_test.go).

const tag = `${Date.now()}`
const TITLE = `e2e schedule ${tag}`
const SCHEDULES = /\/api\/mux\/schedules(?:[/?]|$)/
const JOBS = /\/api\/mux\/jobs(?:[/?]|$)/

const answer = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

function fakeSchedules(page: Page) {
  const schedules: Record<string, unknown>[] = []
  const sent: { method: string; path: string; query: string; body: unknown }[] = []
  let n = 0
  const stamp = () => `2026-12-19T00:00:00.${String(++n).padStart(3, '0')}Z`
  return {
    schedules,
    sent,
    install: async () => {
      await page.route(JOBS, (route) =>
        route.request().method() === 'GET'
          ? answer(route, {
              jobs: [],
              readOnly: false,
              serverNow: new Date().toISOString(),
              canGrant: true,
              jobFields: ['priority', 'after', 'workspace'],
            })
          : route.fallback(),
      )
      await page.route(SCHEDULES, async (route) => {
        const req = route.request()
        const url = new URL(req.url())
        const body = req.postData() ? JSON.parse(req.postData() as string) : undefined
        sent.push({ method: req.method(), path: url.pathname, query: url.search, body })
        const id = url.pathname.split('/')[4]
        const at = schedules.findIndex((s) => s.id === id)
        if (req.method() === 'GET') {
          return answer(route, { schedules, proposals: [], readOnly: false, canGrant: true })
        }
        if (req.method() === 'POST' && !id) {
          const { proposal: _, ...input } = body
          const s = {
            ...input,
            id: '0123456789abcdef',
            repoLabel: 'e2e-repo',
            enabled: input.enabled ?? true,
            approved: true,
            next: new Date(Date.now() + 3_600_000).toISOString(),
            jobs: [],
            updated: stamp(),
          }
          schedules.push(s)
          return answer(route, { schedule: s })
        }
        if (at < 0) return answer(route, { code: 'schedule_not_found', error: 'no such schedule' }, 404)
        if (req.method() === 'PUT') {
          if (body.updated !== schedules[at].updated) {
            return answer(route, { code: 'schedule_changed', error: 'changed' }, 409)
          }
          const { updated: _, ...input } = body
          schedules[at] = {
            ...schedules[at],
            ...input,
            next: input.enabled ? schedules[at].next : undefined,
            updated: stamp(),
          }
          return answer(route, { schedule: schedules[at] })
        }
        if (req.method() === 'DELETE') {
          if (url.searchParams.get('updated') !== schedules[at].updated) {
            return answer(route, { code: 'schedule_changed', error: 'changed' }, 409)
          }
          schedules.splice(at, 1)
          return answer(route, { ok: true })
        }
        return answer(route, { code: 'unknown', error: 'not in this test' }, 500)
      })
    },
  }
}

async function openPlan(page: Page) {
  await page.goto('/#/overview')
  await expect(page.getByRole('region', { name: 'Agents' })).toBeVisible({ timeout: 15000 })
  await page.getByRole('tab', { name: /^Plan/ }).click()
  const section = page.getByRole('region', { name: 'Schedules' })
  await expect(section).toBeVisible({ timeout: 10000 })
  return section
}

test.describe('schedules, answered here', () => {
  test('makes a schedule with its next runs, turns it off and deletes it', async ({ page }) => {
    const fake = fakeSchedules(page)
    await fake.install()
    const section = await openPlan(page)
    await expect(section).toContainText('No schedule yet')
    await section.getByRole('button', { name: 'New schedule' }).click()
    const form = page.getByRole('dialog', { name: 'New schedule' })
    await form.getByLabel('Title').fill(TITLE)
    const workspace = form.getByRole('combobox', { name: 'Workspace' })
    await workspace.selectOption({ index: 1 })
    const picked = await workspace.inputValue()
    expect(picked).not.toBe('')
    // The server reads the next runs as the expression is typed, and says
    // what is wrong with one it refuses
    await form.getByLabel('Time zone').selectOption('UTC')
    await form.getByLabel('When (cron)').fill('61 * * * *')
    const preview = form.getByRole('region', { name: 'Next runs' })
    await expect(preview).toContainText('Not valid:', { timeout: 10000 })
    await form.getByLabel('When (cron)').fill('0 9 * * 1-5')
    await expect(preview.getByRole('listitem')).toHaveCount(5, { timeout: 10000 })
    await form.getByLabel('Prompt').fill('Look at the logs\n!rm -rf build')
    await expect(form).toContainText('1 line starts with "!"')
    await form.getByRole('combobox', { name: 'Permission mode' }).selectOption('bypass')
    await expect(form).toContainText('A worktree is no boundary')
    await form.getByRole('combobox', { name: 'Permission mode' }).selectOption('plan')
    await form.getByRole('button', { name: 'Save and approve' }).click()
    await expect(form).toHaveCount(0)
    expect(fake.sent.find((s) => s.method === 'POST')?.body).toEqual({
      // Made by the form, so the same save sent twice makes one schedule
      id: expect.stringMatching(/^[0-9a-f]{16}$/),
      title: TITLE,
      cron: '0 9 * * 1-5',
      timezone: 'UTC',
      workspace: picked,
      prompt: 'Look at the logs\n!rm -rf build',
      run: { kind: 'claude', mode: 'plan', setup: 'full' },
      keep: 5,
    })

    const row = section.getByRole('listitem').filter({ hasText: TITLE })
    await expect(row).toContainText('e2e-repo · 0 9 * * 1-5 · UTC')
    await expect(row).toContainText('Next run:')
    const toggle = row.getByRole('switch', { name: `Run ${TITLE} on schedule` })
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    await expect(row).toContainText('Off: no run is added')
    const put = fake.sent.find((s) => s.method === 'PUT')
    expect(put?.body).toMatchObject({ enabled: false, workspace: picked, updated: '2026-12-19T00:00:00.001Z' })

    await row.getByRole('button', { name: `Delete ${TITLE}` }).click()
    const confirm = page.getByRole('dialog', { name: `Delete the schedule ${TITLE}?` })
    await confirm.getByRole('button', { name: 'Delete' }).click()
    await expect(section).toContainText('No schedule yet')
    const del = fake.sent.find((s) => s.method === 'DELETE')
    expect(del?.query).toBe(`?updated=${encodeURIComponent('2026-12-19T00:00:00.002Z')}`)
  })
})
