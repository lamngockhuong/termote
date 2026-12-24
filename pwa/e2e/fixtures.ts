import { test as base, type BrowserContext, expect, type Locator, type Page } from '@playwright/test'
import { WELCOME_VERSION } from '../src/utils/welcome'

export * from '@playwright/test'

const CSP_MESSAGE = /Content[- ]Security[- ]Policy/i

// Records every Content-Security-Policy violation on the page, from its first
// script on, and every console message the browser logs for one, the page's
// and each of its workers' (a worker has a policy of its own, from its
// script's response: the document viewers parse in workers). A violation
// in a document whose URL ignore matches is left out: only an HTML preview's
// frame, whose blocked requests are what its spec checks.
export async function watchViolations(page: Page, ignore?: (url: string) => boolean): Promise<string[]> {
  const violations: string[] = []
  page.on('console', (msg) => {
    if (CSP_MESSAGE.test(msg.text()) && !ignore?.(msg.location().url)) violations.push(msg.text())
  })
  page.on('worker', (worker) => {
    worker.on('console', (msg) => {
      if (CSP_MESSAGE.test(msg.text())) violations.push(`worker ${worker.url()}: ${msg.text()}`)
    })
    // A violation the browser does not log is still an event in the worker:
    // logged there, so the listener above sees it
    worker
      .evaluate(() => {
        self.addEventListener('securitypolicyviolation', (e) => {
          console.error(`Content-Security-Policy violation: ${e.violatedDirective} blocked ${e.blockedURI || 'inline'}`)
        })
      })
      .catch(() => {
        // The worker ended first
      })
  })
  await page.exposeFunction('__cspViolation', (v: string, from: string) => {
    if (!ignore?.(from)) violations.push(v)
  })
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (e) => {
      ;(window as unknown as { __cspViolation: (v: string, from: string) => void }).__cspViolation(
        `${e.violatedDirective} blocked ${e.blockedURI || 'inline'}`,
        e.documentURI,
      )
    })
  })
  return violations
}

// The box of an element once it is still: its own and its children's
// animations and transitions over (a menu sliding in, a sheet growing) and two
// reads in a row equal. A box read as soon as the element shows can be
// mid-transition on a slow runner.
export async function settledBox(locator: Locator, timeout = 5000) {
  let last = ''
  let box: { x: number; y: number; width: number; height: number } | null = null
  await expect
    .poll(
      async () => {
        await locator.evaluate((el) =>
          Promise.all(
            el
              .getAnimations({ subtree: true })
              // A spinner never ends
              .filter((a) => a.effect?.getComputedTiming().endTime !== Number.POSITIVE_INFINITY)
              .map((a) => a.finished.catch(() => undefined)),
          ),
        )
        box = await locator.boundingBox()
        const key = JSON.stringify(box)
        const same = box !== null && key === last
        last = key
        return same
      },
      { timeout, intervals: [50, 100, 250] },
    )
    .toBe(true)
  return box as unknown as { x: number; y: number; width: number; height: number }
}

// The settings every spec starts with. The app opens with the compact sidebar
// and the right bar; specs were written against the detailed sidebar and the
// header's buttons, and keep them unless their own settings name another.
export function specSettings(firstRunSeen = true, gpuRenderer = false): Record<string, unknown> {
  const defaults: Record<string, unknown> = {
    sidebarLayout: 'detailed',
    toolbarPosition: 'header',
  }
  if (firstRunSeen) defaults.welcomeSeenVersion = WELCOME_VERSION
  if (!gpuRenderer) defaults.gpuRenderer = false
  return defaults
}

// Seeds the settings the app starts with on every page of target, as the
// welcomeSeen fixture does for each spec's own page: a spec that opens a page
// in a browser context of its own passes it here.
export async function seedSettings(target: Page | BrowserContext, defaults: Record<string, unknown>) {
  await target.addInitScript((defaults) => {
    const KEY = 'termote-settings'
    const setItem = Storage.prototype.setItem
    const seen = (value: string) => {
      try {
        const settings = JSON.parse(value)
        if (settings && typeof settings === 'object') {
          for (const [k, v] of Object.entries(defaults)) {
            if (!(k in settings)) settings[k] = v
          }
        }
        return JSON.stringify(settings)
      } catch {
        return value
      }
    }
    Storage.prototype.setItem = function (key: string, value: string) {
      setItem.call(this, key, key === KEY ? seen(String(value)) : value)
    }
    // A spec that clears the storage and then reloads leaves this page
    // running in between: the app reading nothing there would write
    // its own defaults whole, which the reloaded page then keeps. On
    // the page that cleared, no settings read as these defaults; a new
    // page still reads none.
    const clear = Storage.prototype.clear
    const getItem = Storage.prototype.getItem
    let cleared = false
    Storage.prototype.clear = function () {
      if (this === localStorage) cleared = true
      clear.call(this)
    }
    Storage.prototype.getItem = function (key: string) {
      const value = getItem.call(this, key)
      if (value !== null || key !== KEY || !cleared || this !== localStorage)
        return value
      return seen('{}')
    }
    // Written once the page is parsed: after every spec's own init
    // script (one that seeds the settings only when there are none
    // still sees none, one that clears the storage is undone), before
    // the app's module runs
    document.addEventListener('readystatechange', () => {
      if (document.readyState !== 'interactive') return
      try {
        localStorage.setItem(KEY, localStorage.getItem(KEY) ?? '{}')
      } catch {
        // No storage here (about:blank)
      }
    })
  }, defaults)
}

// Keeps a page from asking GitHub for the newest release, as the
// noReleaseCheck fixture does for each spec's own page: a spec that opens a
// page in a browser context of its own calls it before the page loads.
export async function skipReleaseCheck(page: Page) {
  await page.addInitScript(() => {
    try {
      localStorage.setItem(
        'termote-update-check',
        JSON.stringify({ version: '1.0.0', url: '', checkedAt: Date.now() }),
      )
    } catch {
      // No storage here (about:blank)
    }
  })
}

// An HTML preview's frame: the server's files/html route (of a machine too),
// or the desktop app's frame route
export function isHtmlPreviewFrame(url: string): boolean {
  try {
    const { pathname } = new URL(url)
    return (
      /^\/api\/(?:mux|machines\/[0-9a-f]{16}\/mux)\/panes\/[^/]+\/files\/html$/.test(pathname) ||
      pathname === '/desktop/html-frame'
    )
  } catch {
    return false
  }
}

// Every spec runs under the server's policy: a test that triggers a
// violation (a blocked script, style, connection or worker) fails.
export const test = base.extend<{
  cspViolations: string[]
  htmlPreviewViolations: boolean
  noReleaseCheck: void
  firstRunSeen: boolean
  gpuRenderer: boolean
  welcomeSeen: void
}>({
  cspViolations: [
    async ({ page, htmlPreviewViolations }, use) => {
      const violations = await watchViolations(page, htmlPreviewViolations ? isHtmlPreviewFrame : undefined)
      await use(violations)
      expect(violations, 'Content-Security-Policy violations').toEqual([])
    },
    { auto: true },
  ],
  // files-html-preview.spec.ts turns it on: what an HTML preview's frame
  // blocks is what it checks. A violation of the app's page still fails.
  htmlPreviewViolations: [false, { option: true }],
  // The app asks GitHub for the newest release when it opens: a fresh kept
  // result (src/hooks/use-update-check.ts) keeps every spec off the network
  // (CI's rate limit, a test that counts the page's requests).
  noReleaseCheck: [
    async ({ page }, use) => {
      await skipReleaseCheck(page)
      await use()
    },
    { auto: true },
  ],
  // The welcome screen opens on a device's first visit, which is every
  // spec's: each one starts as a device that saw it. Its version goes into
  // every write of the settings, since many specs write their own settings
  // whole. welcome.spec.ts turns it off with test.use({ firstRunSeen: false }).
  firstRunSeen: [true, { option: true }],
  // The WebGL renderer draws on a canvas, where .xterm-rows (which most specs
  // read the screen through) is gone: specs run with the DOM renderer unless
  // they ask for it (terminal-webgl.spec.ts: test.use({ gpuRenderer: true })).
  gpuRenderer: [false, { option: true }],
  welcomeSeen: [
    async ({ page, firstRunSeen, gpuRenderer }, use) => {
      await seedSettings(page, specSettings(firstRunSeen, gpuRenderer))
      await use()
    },
    { auto: true },
  ],
})
