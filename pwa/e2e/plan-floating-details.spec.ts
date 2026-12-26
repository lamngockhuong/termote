import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// The Plan on a wide screen: its columns keep one width in one row, past the
// right edge when they must, and a job's details float over them, so no card
// moves or changes size as they open, change or close. The jobs are answered
// here.

const JOBS = /\/api\/mux\/jobs(?:[/?]|$)/

function jobs() {
  const now = new Date().toISOString()
  // Ids are 16 hex digits, or the client drops the job
  const make = (digit: string, state: string, n: number, live: Record<string, unknown> = {}) =>
    Array.from({ length: n }, (_, i) => ({
      id: `${digit}${String(i).padStart(15, '0')}`,
      title: `e2e ${state} ${i}`,
      state,
      live,
      created: now,
      updated: now,
    }))
  return [
    ...make('a', 'active', 2, { status: 'working', paneId: '%e2e', ref: 'e2e:claude' }),
    ...make('b', 'review', 2),
    ...make('c', 'todo', 14),
  ]
}

async function open(page: Page, hash = '#/overview') {
  await page.route(JOBS, (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({
        jobs: jobs(),
        readOnly: false,
        serverNow: new Date().toISOString(),
        jobFields: ['priority', 'after', 'workspace'],
      }),
    }),
  )
  await page.goto(`/${hash}`)
  await expect(page.getByRole('region', { name: 'Agents' })).toBeVisible({ timeout: 15000 })
  await page.getByRole('tab', { name: /^Plan/ }).click()
  await expect(card(page, 'e2e todo 13')).toBeAttached()
}

const plan = (page: Page) => page.getByRole('region', { name: 'Plan' })
const card = (page: Page, name: string) =>
  plan(page).getByRole('article', { name, exact: true })
const details = (page: Page, name: string) =>
  page.getByRole('complementary', { name, exact: true })

// Every card's box, to compare before and after
const boxes = (page: Page) =>
  plan(page)
    .getByRole('article')
    .evaluateAll((all) =>
      all.map((el) => {
        const r = el.getBoundingClientRect()
        return [r.left, r.top, r.width, r.height].map(Math.round)
      }),
    )

test.describe('the Plan, wide', () => {
  test.use({ viewport: { width: 1440, height: 900 } })

  test('opens, changes and closes the details without moving a card', async ({ page }) => {
    await open(page)
    const before = await boxes(page)
    await card(page, 'e2e active 0').click()
    await expect(details(page, 'e2e active 0')).toBeVisible()
    expect(await boxes(page)).toEqual(before)

    // The job after it, from the details: the last one's button does nothing
    const next = page.getByRole('button', { name: 'Next job in the column' })
    await expect(details(page, 'e2e active 0')).toContainText('Running · 1 of 2')
    await next.click()
    await expect(details(page, 'e2e active 1')).toContainText('Running · 2 of 2')
    await expect(next).toBeFocused()
    await expect(next).toHaveAttribute('aria-disabled', 'true')
    expect(await boxes(page)).toEqual(before)

    // Escape closes the details, not the overview, and the next one that
    await page.keyboard.press('Escape')
    await expect(details(page, 'e2e active 1')).toHaveCount(0)
    await expect(card(page, 'e2e active 1').getByRole('button').first()).toBeFocused()
    expect(await boxes(page)).toEqual(before)
    await page.keyboard.press('Escape')
    await expect(page.getByRole('region', { name: 'Agents' })).toHaveCount(0)
  })

  test('closes the details from the empty space of the list', async ({ page }) => {
    await open(page)
    await card(page, 'e2e review 0').click()
    await expect(details(page, 'e2e review 0')).toBeVisible()
    // Under the first column's only line
    const box = (await plan(page).getByText('No job waits for you').boundingBox())!
    await page.mouse.click(box.x + 20, box.y + box.height + 120)
    await expect(details(page, 'e2e review 0')).toHaveCount(0)
    await expect(page.getByRole('region', { name: 'Agents' })).toBeVisible()
  })

  test('keeps the columns one width in one row, and the toolbar in place as they scroll', async ({ page }) => {
    await open(page)
    const measure = () =>
      plan(page)
        .getByRole('heading', { name: / · \d+$/, level: 4 })
        .evaluateAll((all) =>
          all.map((h) => {
            const r = h.getBoundingClientRect()
            return { width: Math.round(r.width), top: Math.round(r.top) }
          }),
        )
    const wide = await measure()
    expect(wide).toHaveLength(4)
    expect(new Set(wide.map((c) => `${c.width}:${c.top}`)).size).toBe(1)
    // Narrower, still wide: the same columns
    await page.setViewportSize({ width: 1290, height: 900 })
    expect((await measure()).map((c) => c.width)).toEqual(wide.map((c) => c.width))

    const add = plan(page).getByRole('button', { name: 'New job' })
    const at = (await add.boundingBox())!
    await expect(add).toBeInViewport({ ratio: 1 })
    const last = card(page, 'e2e todo 0')
    const x = (await last.boundingBox())!.x
    await card(page, 'e2e active 0').hover()
    await page.mouse.wheel(300, 0)
    await expect.poll(async () => (await last.boundingBox())!.x).toBeLessThan(x)
    expect((await add.boundingBox())!.x).toBeCloseTo(at.x, 0)
  })

  test("brings a notification's job out from under its details", async ({ page }) => {
    const todo = jobs().find((j) => j.title === 'e2e todo 9')!
    await open(page, `#/overview?plan=1&job=${todo.id}`)
    const aside = details(page, 'e2e todo 9')
    await expect(aside).toBeVisible()
    await expect
      .poll(async () => {
        const c = (await card(page, 'e2e todo 9').boundingBox())!
        return c.x + c.width <= (await aside.boundingBox())!.x
      })
      .toBe(true)
  })
})
