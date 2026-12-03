import type { Locator, Page } from '@playwright/test'
import { expect, test } from './fixtures'

// The Plan's column headings stay at the top of the overview's scroller while
// their column scrolls by, on a wide screen (columns side by side) and on a
// phone (one under another). The jobs are answered here: enough of them to
// scroll, which CI's server has no agent for.

const JOBS = /\/api\/mux\/jobs(?:[/?]|$)/

function jobs() {
  const now = new Date().toISOString()
  // Ids are 16 hex digits, or the client drops the job
  const make = (state: string, n: number, live: Record<string, unknown> = {}) =>
    Array.from({ length: n }, (_, i) => ({
      id: `${state.length.toString(16)}${String(i).padStart(15, '0')}`,
      title: `e2e ${state} ${i}`,
      state,
      live,
      created: now,
      updated: now,
    }))
  return [
    ...make('active', 14, { status: 'working', paneId: '%e2e', ref: 'e2e:claude' }),
    ...make('review', 3),
    ...make('todo', 14),
  ]
}

async function open(page: Page) {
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
  await page.goto('/#/overview')
  await expect(page.getByRole('region', { name: 'Agents' })).toBeVisible({ timeout: 15000 })
  await page.getByRole('tab', { name: /^Plan/ }).click()
  await expect(plan(page).getByRole('article', { name: 'e2e todo 13' })).toBeAttached()
}

const plan = (page: Page) => page.getByRole('region', { name: 'Plan' })
const heading = (page: Page, name: RegExp) => plan(page).getByRole('heading', { name, level: 4 })

// Scrolls the overview so that el's top is `by` px above the scroller's
// top. The scroller is found in the page (the nearest ancestor that scrolls
// on its own): no eval, which the app's CSP refuses
async function scrollPast(el: Locator, by: number) {
  await el.evaluate((node, by) => {
    let s = node.parentElement
    while (s && !/auto|scroll/.test(getComputedStyle(s).overflowY)) s = s.parentElement
    if (!s) throw new Error('no scroller')
    s.scrollTop += node.getBoundingClientRect().top - s.getBoundingClientRect().top + by
  }, by)
}

// Where the heading is against the scroller's top, and whether it is the
// topmost element at its own centre (nothing scrolls over it)
async function placement(h: Locator) {
  return h.evaluate((node) => {
    let s = node.parentElement
    while (s && !/auto|scroll/.test(getComputedStyle(s).overflowY)) s = s.parentElement
    if (!s) throw new Error('no scroller')
    const r = node.getBoundingClientRect()
    const hit = document.elementFromPoint(r.left + 4, r.top + r.height / 2)
    return {
      offset: Math.round(r.top - s.getBoundingClientRect().top),
      onTop: !!hit && node.contains(hit),
      scrolled: s.scrollTop,
    }
  })
}

// A card partly under the stuck heading, focused: brought fully below it
async function focusClearsHeading(page: Page, h: Locator, card: Locator) {
  await scrollPast(card, 10)
  await card.getByRole('button').first().focus()
  const [cardTop, headingBottom] = await Promise.all([
    card.evaluate((n) => n.getBoundingClientRect().top),
    h.evaluate((n) => n.getBoundingClientRect().bottom),
  ])
  // Within a pixel: scrollTop is whole, the scroller's top may not be
  expect(cardTop).toBeGreaterThanOrEqual(headingBottom - 1)
}

test.describe('the Plan, wide', () => {
  test.use({ viewport: { width: 1600, height: 900 } })

  test('keeps every column heading at the top while the columns scroll', async ({ page }) => {
    await open(page)
    const running = heading(page, /^Running · 14/)
    const todo = heading(page, /^To do · 14/)
    // Side by side: one row
    const [a, b] = await Promise.all([running.boundingBox(), todo.boundingBox()])
    expect(Math.round(a!.y)).toBe(Math.round(b!.y))

    await scrollPast(plan(page).getByRole('article', { name: 'e2e todo 5' }), 0)
    for (const h of [running, todo, heading(page, /^Waiting for you/)]) {
      const p = await placement(h)
      expect(p.scrolled).toBeGreaterThan(0)
      expect(p.offset).toBe(0)
      expect(p.onTop).toBe(true)
      await expect(h).toBeInViewport()
    }
    // The toolbar is not pinned
    await expect(plan(page).getByRole('button', { name: 'New job' })).not.toBeInViewport()

    await focusClearsHeading(page, todo, plan(page).getByRole('listitem').filter({
      has: page.getByRole('article', { name: 'e2e todo 8', exact: true }),
    }))
  })
})

test.describe('the Plan, on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })

  test('keeps only the heading of the column on screen at the top', async ({ page }) => {
    await open(page)
    const running = heading(page, /^Running · 14/)
    const todo = heading(page, /^To do · 14/)
    // One under another
    const [a, b] = await Promise.all([running.boundingBox(), todo.boundingBox()])
    expect(b!.y).toBeGreaterThan(a!.y + a!.height)

    // Inside Running: its heading stuck, To do's further down
    await scrollPast(plan(page).getByRole('article', { name: 'e2e active 6' }), 0)
    let p = await placement(running)
    expect(p.offset).toBe(0)
    expect(p.onTop).toBe(true)
    expect((await placement(todo)).offset).toBeGreaterThan(0)

    // Inside To do: its heading stuck, Running's gone with its column
    await scrollPast(plan(page).getByRole('article', { name: 'e2e todo 6' }), 0)
    p = await placement(todo)
    expect(p.offset).toBe(0)
    expect(p.onTop).toBe(true)
    await expect(running).not.toBeInViewport()

    await focusClearsHeading(page, todo, plan(page).getByRole('listitem').filter({
      has: page.getByRole('article', { name: 'e2e todo 9', exact: true }),
    }))
  })
})
