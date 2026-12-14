import { execFileSync } from 'node:child_process'
import { readFileSync, realpathSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import type { APIRequestContext } from '@playwright/test'
import { expect, type Page, seedSettings, specSettings, test } from './fixtures'
import { deviceId, makeCode, pairStranger } from './pairing'

// The herdr-core backend (--mux hc) from the PWA, against a core of its own:
// the e2e-hc CI job starts hc on HC_SOCKET with its own HC_SESSION, HOME and
// XDG dirs, then the server with TERMOTE_MUX=hc and sign-in on. Without
// TERMOTE_E2E_HC=1 the spec skips, so a developer's own core is never
// touched; with it, a server on another backend is a failure. The hc CLI, on
// that socket only, sets up what herdr-app would have (labelled terminals,
// herdr-app's document) and reads what the snapshot does not show.
const enabled = process.env.TERMOTE_E2E_HC === '1'
const user = process.env.TERMOTE_USER || 'admin'
const pass = process.env.TERMOTE_PASS ?? ''
const socket = process.env.HC_SOCKET ?? ''
const dir = process.env.TERMOTE_E2E_HC_DIR ?? ''

// Whether the core under test is one of its own: HC_SOCKET inside
// TERMOTE_E2E_HC_DIR, itself inside a temporary directory. Anything else
// could be a core someone uses, whose layout the spec would overwrite.
function isolatedCore(): boolean {
  if (!path.isAbsolute(socket) || !path.isAbsolute(dir)) return false
  const inside = (parent: string, child: string) => {
    const rel = path.relative(parent, child)
    return rel !== '' && !rel.startsWith('..') && !path.isAbsolute(rel)
  }
  try {
    const real = realpathSync(dir)
    const roots = [tmpdir(), process.env.RUNNER_TEMP, '/tmp'].filter((r): r is string => !!r)
    return (
      inside(dir, socket) &&
      roots.some((r) => {
        try {
          return inside(realpathSync(r), real)
        } catch {
          return false
        }
      })
    )
  } catch {
    return false
  }
}
const isolated = isolatedCore()

const hcEnv = () => {
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    HC_SOCKET: socket,
    HC_SESSION: process.env.HC_SESSION ?? 'e2e',
    XDG_RUNTIME_DIR: dir,
    XDG_STATE_HOME: `${dir}/state`,
    XDG_CONFIG_HOME: `${dir}/config`,
  }
  // Run from inside an hc terminal, the CLI would act as that terminal
  delete env.HC_TERMINAL_ID
  return env
}
const hc = (...args: string[]) =>
  execFileSync('hc', [...args, '--json'], { encoding: 'utf-8', env: hcEnv(), stdio: ['ignore', 'pipe', 'pipe'] })

// Plain JSON-RPC lines through `hc connect`: hello, then each call
function rpc(...calls: { method: string; params: unknown }[]) {
  const lines = [{ method: 'hello', params: { generation: 1 } }, ...calls].map((c, id) =>
    JSON.stringify({ jsonrpc: '2.0', id, ...c }),
  )
  const out = execFileSync('hc', ['connect'], { encoding: 'utf-8', env: hcEnv(), input: `${lines.join('\n')}\n` })
  const replies = out
    .trim()
    .split('\n')
    .map((l) => JSON.parse(l))
  for (const r of replies) if (r.error) throw new Error(`hc ${JSON.stringify(r.error)}`)
  return replies
}

interface HcTerminal {
  address: string
  state: string
  labels?: Record<string, string>
}
const terminal = (t: string): HcTerminal & { cols: number; rows: number; turn: number } =>
  JSON.parse(hc('get', t))
// The live terminals labelled key=value (hc ls prints no labels: each one
// is read with hc get)
const liveWith = (key: string, value: string): HcTerminal[] =>
  (JSON.parse(hc('ls')).terminals as HcTerminal[])
    .map((t) => terminal(t.address))
    .filter((t) => t.state === 'live' && t.labels?.[key] === value)

// A shell in space and tab, as herdr-app starts one
function runShell(space: string, tab: string): string {
  const out = hc(
    'run',
    '--bg',
    '--keep',
    '--no-parent',
    '--label',
    `herdr.space=${space}`,
    '--label',
    `herdr.tab=${tab}`,
    '--label',
    'termote.e2e=1',
  )
  return (JSON.parse(out) as HcTerminal).address
}

const hexId = (prefix: string) =>
  prefix +
  Array.from({ length: 32 }, () => '0123456789abcdef'[Math.floor(Math.random() * 16)]).join('')
const marker = (prefix: string) => `${prefix}-${Math.random().toString(36).slice(2, 8)}`
// Echoes a marker so that only the output holds it, not the command line
const echo = (word: string) => `echo ${word.replace('-', '""-')}`

interface Snapshot {
  backend: string
  caps: { paneStream?: boolean; renameGroup?: boolean; paneArrange?: boolean }
  groups: {
    id: string
    name: string
    other?: boolean
    tabs: {
      id: string
      name: string
      unlabeled?: boolean
      layout?: { zoomedPaneId?: string; panes: { id: string; x: number; y: number }[] }
      panes: {
        id: string
        name?: string
        agent?: { name: string; status: string; kind?: string; message?: string; progress?: number }
      }[]
    }[]
  }[]
}
const snapshot = async (request: APIRequestContext): Promise<Snapshot> =>
  (await request.get('/api/mux/snapshot')).json()
const groupOf = async (request: APIRequestContext, id: string) => (await snapshot(request)).groups.find((g) => g.id === id)
const tabOf = async (request: APIRequestContext, id: string) =>
  (await snapshot(request)).groups.flatMap((g) => g.tabs).find((t) => t.id === id)

interface HcDoc {
  value: unknown
  version: number
}
const docOf = (name: string): HcDoc => rpc({ method: 'doc.get', params: { name } })[1].result
// Writes a document over the version the core holds (null: none)
function setDoc(name: string, value: unknown) {
  rpc({ method: 'doc.set', params: { name, version: docOf(name).version, value } })
}
const appDoc = () => docOf('herdr-app')
const ownDoc = () => docOf('termote-layout')
interface OwnLayout {
  source?: string
  seeded?: boolean
  groups?: { id: string; tabs: { id: string }[] }[]
}

// Sets who keeps the layout in termote-layout itself, its layout kept, as
// Settings does through the server (whose PUT takes no Basic credentials),
// and waits until the server follows
async function layoutSource(request: APIRequestContext, source: 'termote' | 'herdr-app') {
  const cur = (ownDoc().value ?? { schema: 1, groups: [] }) as Record<string, unknown>
  const rest = Object.fromEntries(Object.entries(cur).filter(([k]) => k !== 'source'))
  setDoc('termote-layout', source === 'herdr-app' ? { ...rest, source } : rest)
  await expect
    .poll(async () => (await snapshot(request)).caps.paneArrange, { timeout: 15000 })
    .toBe(source === 'termote')
}

// A write sent past the UI (a same-site JSON request)
const WRITE_HEADERS = { 'Content-Type': 'application/json', 'Sec-Fetch-Site': 'same-origin' }

const layoutPane = (page: Page, id: string) => page.locator(`[data-pane-id="${id}"]`)
const screenText = (page: Page, id: string) => layoutPane(page, id).locator('.xterm-rows')
const strip = (page: Page) => page.getByRole('group', { name: 'Panes' })

async function connected(page: Page) {
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
  await expect(page.getByRole('button', { name: 'Connected' }).first()).toBeAttached({ timeout: 20000 })
}

// Signs the page in on the server's sign-in form (Basic credentials reach
// the API, not the page), then opens group and tab
async function openTab(page: Page, group: string, tab: string) {
  await page.addInitScript(() => {
    if (sessionStorage.getItem('e2e-opened')) return
    sessionStorage.setItem('e2e-opened', '1')
    localStorage.clear()
  })
  await page.goto('/login')
  await page.getByLabel('Username').fill(user)
  await page.getByLabel('Password').fill(pass)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
  await page.goto(`/#/s/${encodeURIComponent(group)}/${encodeURIComponent(tab)}`)
  await connected(page)
}

async function typeIn(page: Page, pane: string, command: string) {
  await layoutPane(page, pane).locator('.xterm').click()
  await page.keyboard.type(command)
  await page.keyboard.press('Enter')
}

async function paneAction(page: Page, item: string) {
  await page.getByRole('button', { name: 'Pane', exact: true }).click()
  await page.getByRole('menuitem', { name: item, exact: true }).click()
}

// Switches this page to the compact sidebar, as Settings would, and reloads
async function compactSidebar(page: Page) {
  await page.evaluate(() => {
    const saved = JSON.parse(localStorage.getItem('termote-settings') ?? '{}')
    localStorage.setItem(
      'termote-settings',
      JSON.stringify({ ...saved, sidebarLayout: 'compact' }),
    )
  })
  await page.reload()
  await page.waitForSelector('[data-testid="terminal-view"] .xterm', { timeout: 15000 })
}

test.describe('herdr-core from the PWA', () => {
  test.skip(!enabled, 'needs TERMOTE_E2E_HC=1: a herdr-core of its own (the e2e-hc job)')
  test.describe.configure({ timeout: 90000 })

  // A space as herdr-app keeps one: two shells in one tab, b left of a in
  // herdr-app's document
  const space = hexId('sp')
  const tab = hexId('tb')
  let a = ''
  let b = ''
  const madeTabs: string[] = []

  // herdr-app's document and termote-layout before the spec wrote its own,
  // put back after
  let savedDoc: unknown = null
  let savedOwn: unknown = null

  test.beforeAll(() => {
    expect(socket, 'HC_SOCKET').not.toBe('')
    expect(dir, 'TERMOTE_E2E_HC_DIR').not.toBe('')
    expect(isolated, 'HC_SOCKET inside TERMOTE_E2E_HC_DIR, inside a temporary directory').toBe(true)
    expect(pass, 'TERMOTE_PASS: the server runs with sign-in on').not.toBe('')
    // A worker started again after a failure runs this again: what an
    // earlier one left goes first
    for (const t of liveWith('termote.e2e', '1')) hc('kill', t.address)
    a = runShell(space, tab)
    b = runShell(space, tab)
    savedDoc = appDoc().value
    savedOwn = ownDoc().value
    // herdr-app keeps the layout, and termote-layout is made already: the
    // document below is never made into Termote's layout behind a test
    setDoc('termote-layout', { schema: 1, source: 'herdr-app', seeded: true, groups: [] })
    const block = (id: string, t: string) => ({ id, type: 'block', content: { terminal: t }, size: { weight: 0.5 } })
    setDoc('herdr-app', {
      spaces: [
        {
          id: space,
          name: 'e2e-space',
          folder: '',
          tabs: [{ id: tab, name: 'e2e-tab', root: { id: tab, type: 'row', children: [block('p1', b), block('p2', a)] } }],
        },
      ],
    })
  })

  test.afterAll(() => {
    if (!enabled || !isolated) return
    for (const t of liveWith('termote.e2e', '1')) hc('kill', t.address)
    setDoc('termote-layout', savedOwn)
    setDoc('herdr-app', savedDoc)
  })

  test.beforeEach(async ({ request }) => {
    const snap = await snapshot(request)
    // The job runs herdr-core: another backend is a failure, not a skip
    expect(snap.backend, 'the server under test runs hc').toBe('hc')
    expect(snap.caps.paneStream, 'caps.paneStream').toBe(true)
    // herdr-app keeps the layout unless a test says Termote does
    await layoutSource(request, 'herdr-app')
  })

  test.afterEach(async ({ request }) => {
    for (const id of madeTabs.splice(0)) {
      await request.delete(`/api/mux/tabs/${encodeURIComponent(id)}`, { headers: WRITE_HEADERS })
    }
  })

  test("herdr-app's document: the space, its split tab side by side, typing keeps the size", async ({
    page,
    request,
  }) => {
    await expect
      .poll(async () => {
        const g = await groupOf(request, space)
        return g && { name: g.name, tabs: g.tabs.map((t) => ({ name: t.name, panes: t.panes.map((p) => p.id) })) }
      })
      .toEqual({ name: 'e2e-space', tabs: [{ name: 'e2e-tab', panes: [b, a] }] })
    expect((await tabOf(request, tab))?.layout, 'the tab layout').toBeTruthy()

    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    await expect(page.locator('aside section[aria-label="e2e-space"]')).toBeVisible()
    await expect(layoutPane(page, b)).toBeVisible({ timeout: 15000 })
    await expect(layoutPane(page, a)).toBeVisible()
    const [left, right] = [(await layoutPane(page, b).boundingBox())!, (await layoutPane(page, a).boundingBox())!]
    expect(right.x).toBeGreaterThan(left.x + left.width / 2)

    // Typed from the page: on screen, and the desktop's size is left alone
    const before = terminal(a)
    const word = marker('hc-typed')
    await typeIn(page, a, echo(word))
    await expect(screenText(page, a)).toContainText(word, { timeout: 15000 })
    await expect(screenText(page, b)).not.toContainText(word)
    const after = terminal(a)
    expect({ cols: after.cols, rows: after.rows }).toEqual({ cols: before.cols, rows: before.rows })
    // An agent reporting through OSC 7501 shows as Claude Code. herdr-core
    // keeps a status only while the program that reported it holds the
    // terminal: a printf typed at the shell would lose it as soon as the
    // shell is back. So one program reports working, waits for Enter,
    // reports done and waits again, as an agent stays after its turn.
    await typeIn(
      page,
      a,
      String.raw`bash -c "printf '\033]7501;state=working:app=claude-code\033\\\\'; read -r; printf '\033]7501;state=done:app=claude-code\033\\\\'; read -r"`,
    )
    await expect
      .poll(async () => (await tabOf(request, tab))?.panes.find((p) => p.id === a)?.agent, { timeout: 15000 })
      .toEqual(expect.objectContaining({ name: 'claude', status: 'working' }))
    // The turn ends while the page looks at the pane: herdr.seen takes it,
    // so the desktop does not show it as done and unread
    await typeIn(page, a, '')
    await expect.poll(() => terminal(a).turn, { timeout: 15000 }).toBeGreaterThan(0)
    await expect.poll(() => terminal(a).labels?.['herdr.seen'], { timeout: 15000 }).toBe(String(terminal(a).turn))
    // The agent ends: the shell is back for the tests after this one
    await typeIn(page, a, '')
  })

  test('the compact sidebar: the space on one line, its tab in the header', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    await compactSidebar(page)
    const row = page.getByRole('complementary').getByRole('button', { name: /^e2e-space, 1 tab/ })
    await expect(row).toBeVisible()
    await expect(row).toHaveAttribute('aria-current', 'true')
    await expect(page.getByRole('tablist', { name: 'Sessions' }).getByRole('tab', { name: /e2e-tab/ })).toBeVisible()
  })

  test("a new tab and a split from the page carry herdr-app's labels, then close", async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    const res = await request.post('/api/mux/tabs', { headers: WRITE_HEADERS, data: { groupId: space, name: 'x' } })
    expect(res.ok(), await res.text()).toBe(true)
    const newTab: string = (await res.json()).id
    madeTabs.push(newTab)
    await expect.poll(async () => (await tabOf(request, newTab))?.panes.length, { timeout: 15000 }).toBe(1)
    const [first] = (await tabOf(request, newTab))!.panes
    expect(liveWith('herdr.tab', newTab).map((t) => [t.address, t.labels?.['herdr.space']])).toEqual([
      [first.id, space],
    ])

    await page.goto(`/#/s/${encodeURIComponent(space)}/${encodeURIComponent(newTab)}`)
    await page.reload()
    await connected(page)
    await paneAction(page, 'Split right')
    await expect.poll(async () => (await tabOf(request, newTab))?.panes.length, { timeout: 15000 }).toBe(2)
    await expect(strip(page).locator('button[aria-pressed]')).toHaveCount(2, { timeout: 15000 })
    const added = (await tabOf(request, newTab))!.panes.find((p) => p.id !== first.id)!
    expect(
      liveWith('herdr.tab', newTab)
        .map((t) => t.address)
        .sort(),
    ).toEqual([first.id, added.id].sort())

    // The pane shown closes after the confirmation: its terminal is killed
    await strip(page).locator(`button[aria-pressed="false"]`).click()
    await expect(strip(page).locator('button[aria-pressed="false"]')).toHaveCount(1)
    const shown = (await strip(page).locator('button[aria-pressed="true"]').getAttribute('data-pane-id')) ?? ''
    await paneAction(page, 'Close pane')
    await page.getByRole('dialog', { name: 'Close pane?' }).getByRole('button', { name: 'Close pane' }).click()
    await expect.poll(async () => (await tabOf(request, newTab))?.panes.length, { timeout: 15000 }).toBe(1)
    await expect.poll(() => liveWith('herdr.tab', newTab).length, { timeout: 15000 }).toBe(1)
    if (shown) expect(liveWith('herdr.tab', newTab).map((t) => t.address)).not.toContain(shown)
    await expect(strip(page)).toHaveCount(0)
  })

  // A view-only device shows one pane at a time (no layout view): the
  // tab's first, b
  test('a view-only device watches the pane and types nothing', async ({ browser, baseURL, page, request }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    const name = marker('e2e-hc-viewer')
    const { code } = await makeCode(request, 'view', name)
    const viewer = await pairStranger(browser, baseURL, code)
    try {
      await viewer.setViewportSize({ width: 1280, height: 800 })
      await viewer.goto(`/#/s/${encodeURIComponent(space)}/${encodeURIComponent(tab)}`)
      await expect(viewer.getByText('View only: you can watch this terminal but not type')).toBeVisible({
        timeout: 20000,
      })
      const viewed = viewer.locator('[data-testid="terminal-view"] .xterm-rows')
      await expect(viewed).toHaveText(/\S/, { timeout: 20000 })

      const word = marker('hc-watched')
      await typeIn(page, b, echo(word))
      await expect(viewed).toContainText(word, { timeout: 15000 })

      const ignored = marker('hc-ignored')
      await viewer.locator('[data-testid="terminal-view"] .xterm').click()
      await viewer.keyboard.type(echo(ignored))
      await viewer.keyboard.press('Enter')
      // Typed after the viewer's keys: once it shows on both, keys the
      // viewer could send would have shown before it
      const after = marker('hc-after')
      await typeIn(page, b, echo(after))
      await expect(viewed).toContainText(after, { timeout: 15000 })
      await expect(screenText(page, b)).not.toContainText(ignored.replace('-', '""-'))
      await expect(viewed).not.toContainText(ignored)
    } finally {
      await viewer.context().close()
      const id = await deviceId(request, name)
      await request.delete(`/api/mux/devices/${id}`, { headers: { 'Content-Type': 'application/json' } })
    }
  })
  // Termote keeps the layout, herdr-app's document left over on the core
  // (the default): a new tab named at once and moved, splits in both
  // directions, zoom, swap, resize and a pane name, kept on reload, and
  // herdr-app's document never written; once herdr-app keeps it, the Pane
  // menu has no zoom, swap, resize
  test('Termote keeps the layout without herdr-app', async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    const panesOf = async (id: string) => (await tabOf(request, id))?.panes ?? []
    const at = async (id: string) => {
      const l = (await tabOf(request, id))?.layout
      return Object.fromEntries((l?.panes ?? []).map((p) => [p.id, p]))
    }
    const box = async (id: string) => (await layoutPane(page, id).boundingBox())!
    await layoutSource(request, 'termote')
    const appVersion = appDoc().version
    await openTab(page, space, tab)
    const res = await request.post('/api/mux/tabs', { headers: WRITE_HEADERS, data: { groupId: space, name: 'own' } })
    expect(res.ok(), await res.text()).toBe(true)
    const own: string = (await res.json()).id
    madeTabs.push(own)
    await expect.poll(async () => (await panesOf(own)).length, { timeout: 15000 }).toBe(1)
    const [first] = await panesOf(own)
    // Named at once (no wait for herdr-app), and moved first
    expect((await tabOf(request, own))?.name).toBe('own')
    const moved = await request.post(`/api/mux/tabs/${encodeURIComponent(own)}/move`, {
      headers: WRITE_HEADERS,
      data: { index: 0 },
    })
    expect(moved.ok(), await moved.text()).toBe(true)
    await expect.poll(async () => (await groupOf(request, space))?.tabs[0]?.id, { timeout: 15000 }).toBe(own)
    await page.goto(`/#/s/${encodeURIComponent(space)}/${encodeURIComponent(own)}`)
    await page.reload()
    await connected(page)

    // Split right, then the new pane (picked) down
    await paneAction(page, 'Split right')
    await expect.poll(async () => (await panesOf(own)).length, { timeout: 15000 }).toBe(2)
    const right = (await panesOf(own)).find((p) => p.id !== first.id)!
    await expect(layoutPane(page, right.id)).toBeVisible({ timeout: 15000 })
    await layoutPane(page, right.id).locator('.xterm').click()
    await paneAction(page, 'Split down')
    await expect.poll(async () => (await panesOf(own)).length, { timeout: 15000 }).toBe(3)
    const down = (await panesOf(own)).find((p) => p.id !== first.id && p.id !== right.id)!
    await expect
      .poll(
        async () => {
          const p = await at(own)
          return !!p[down.id] && p[right.id].x > p[first.id].x && p[down.id].x === p[right.id].x && p[down.id].y > p[right.id].y
        },
        { timeout: 15000 },
      )
      .toBe(true)
    await expect(layoutPane(page, down.id)).toBeVisible({ timeout: 15000 })
    const [bf, br, bd] = [await box(first.id), await box(right.id), await box(down.id)]
    expect(br.x).toBeGreaterThan(bf.x + bf.width / 2)
    expect(bd.y).toBeGreaterThan(br.y + br.height / 2)

    // Zoom the picked pane, then back
    await layoutPane(page, down.id).locator('.xterm').click()
    await paneAction(page, 'Zoom')
    await expect.poll(async () => (await tabOf(request, own))?.layout?.zoomedPaneId, { timeout: 15000 }).toBe(down.id)
    await expect(layoutPane(page, first.id)).toBeHidden({ timeout: 15000 })
    await paneAction(page, 'Zoom')
    await expect.poll(async () => (await tabOf(request, own))?.layout?.zoomedPaneId ?? '', { timeout: 15000 }).toBe('')
    await expect(layoutPane(page, first.id)).toBeVisible({ timeout: 15000 })

    // Swap the first pane with the next: it moves right
    await layoutPane(page, first.id).locator('.xterm').click()
    await paneAction(page, 'Swap with next pane')
    await expect.poll(async () => (await at(own))[first.id]?.x ?? 0, { timeout: 15000 }).toBeGreaterThan(0)

    // Resize: its left edge moves
    const width = (await box(first.id)).width
    await paneAction(page, 'Resize left')
    await expect.poll(async () => (await box(first.id)).width, { timeout: 15000 }).not.toBeCloseTo(width, 0)
    await page.keyboard.press('Escape')

    // A pane's name
    const named = await request.patch(`/api/mux/panes/${encodeURIComponent(right.id)}`, {
      headers: WRITE_HEADERS,
      data: { name: 'logs' },
    })
    expect(named.ok(), await named.text()).toBe(true)
    await expect.poll(async () => (await panesOf(own)).find((p) => p.id === right.id)?.name, { timeout: 15000 }).toBe('logs')

    // Reloaded: the same layout, termote-layout untouched
    const before = ownDoc()
    expect(JSON.stringify(before.value)).toContain(first.id)
    await page.reload()
    await connected(page)
    for (const id of [first.id, right.id, down.id]) await expect(layoutPane(page, id)).toBeVisible({ timeout: 15000 })
    expect(ownDoc()).toEqual(before)
    expect(appDoc().version, "herdr-app's document written").toBe(appVersion)

    // herdr-app keeps the layout: Termote splits, never arranges
    await layoutSource(request, 'herdr-app')
    await page.goto(`/#/s/${encodeURIComponent(space)}/${encodeURIComponent(tab)}`)
    await page.reload()
    await connected(page)
    await page.getByRole('button', { name: 'Pane', exact: true }).click()
    await expect(page.getByRole('menuitem', { name: 'Split right', exact: true })).toBeVisible()
    for (const name of [/Zoom/, /Swap/, /Resize/]) await expect(page.getByRole('menuitem', { name })).toHaveCount(0)
    await page.keyboard.press('Escape')
  })

  // An agent's OSC 7501 report while it waits (its msg in base64): the kind,
  // the reason and the progress show; a view-only device gets the status only
  test('a blocked agent shows its reason and progress', async ({ browser, baseURL, page, request }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    const reason = 'Allow bash: rm -rf build?'
    const msg = Buffer.from(reason).toString('base64')
    // The report lasts while the program that made it runs
    await typeIn(
      page,
      a,
      String.raw`bash -c "printf '\033]7501;state=blocked:app=codex:kind=permission:progress=60:msg=${msg}\033\\\\'; sleep 120"`,
    )
    try {
      await expect
        .poll(async () => (await tabOf(request, tab))?.panes.find((p) => p.id === a)?.agent, { timeout: 15000 })
        .toEqual(expect.objectContaining({ status: 'blocked', kind: 'permission', message: reason, progress: 60 }))
      await page.goto('/#/overview')
      const agents = page.getByRole('region', { name: 'Agents', exact: true })
      await expect(agents.locator('[data-agent-report]').filter({ hasText: reason }).first()).toBeVisible({
        timeout: 15000,
      })
      await expect(agents.getByText('Needs permission').first()).toBeVisible()

      const name = marker('e2e-hc-report-viewer')
      const { code } = await makeCode(request, 'view', name)
      const viewer = await pairStranger(browser, baseURL, code)
      try {
        const snap: Snapshot = await (await viewer.request.get('/api/mux/snapshot')).json()
        const agent = snap.groups.flatMap((g) => g.tabs).flatMap((t) => t.panes).find((p) => p.id === a)?.agent
        expect(agent?.status).toBe('blocked')
        expect(agent?.message).toBeUndefined()
        await viewer.goto('/#/overview')
        await expect(viewer.getByRole('region', { name: 'Agents', exact: true })).toBeVisible({ timeout: 20000 })
        await expect(viewer.getByText(reason)).toHaveCount(0)
      } finally {
        await viewer.context().close()
        const id = await deviceId(request, name)
        await request.delete(`/api/mux/devices/${id}`, { headers: { 'Content-Type': 'application/json' } })
      }
    } finally {
      // Stop the reporter: the next prompt clears the report
      await page.goto(`/#/s/${encodeURIComponent(space)}/${encodeURIComponent(tab)}`)
      await connected(page)
      await layoutPane(page, a).locator('.xterm').click()
      await page.keyboard.press('Control+C')
    }
  })

  // Terminals without a space: a helper a pane starts shows in a tab right
  // after its parent's, another program's under Other terminals
  test("a helper terminal shows under its parent's tab; others under Other terminals", async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    // From inside pane a: hc names a as the parent
    await typeIn(page, a, 'hc run --bg --label termote.e2e=1 -- sleep 300')
    const outside = (JSON.parse(hc('run', '--bg', '--keep', '--no-parent', '--label', 'termote.e2e=1')) as HcTerminal)
      .address
    try {
      await expect
        .poll(
          async () => {
            const g = await groupOf(request, space)
            const i = g?.tabs.findIndex((t) => t.id === tab) ?? -1
            return i >= 0 && !!g?.tabs[i + 1]?.unlabeled
          },
          { timeout: 15000 },
        )
        .toBe(true)
      await expect
        .poll(
          async () => {
            const other = (await snapshot(request)).groups.find((g) => g.other)
            return other?.tabs.map((t) => t.id)
          },
          { timeout: 15000 },
        )
        .toContain(`to-${outside}`)
      await expect(page.locator('aside section[aria-label="Other terminals"]')).toBeVisible({ timeout: 15000 })
    } finally {
      for (const t of liveWith('termote.e2e', '1')) if (t.address !== a && t.address !== b) hc('kill', t.address)
    }
  })

  // Settings writes herdr-core's restore_screen into the core's config.toml,
  // only when the switch changes
  test("restore_screen setting writes herdr-core's config only when changed", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    const config = path.join(dir, 'config', 'herdr-core', 'config.toml')
    const original = readFileSync(config, 'utf-8')
    try {
      await openTab(page, space, tab)
      await page.getByRole('button', { name: 'More' }).click()
      await page.getByRole('menuitem', { name: 'Settings' }).click()
      await page.getByRole('navigation', { name: 'Settings groups' }).getByRole('button', { name: 'Terminal' }).click()
      const sw = page.getByRole('switch', { name: 'Restore screen after a lost terminal' })
      await expect(sw).toHaveAttribute('aria-checked', 'false', { timeout: 15000 })
      expect(readFileSync(config, 'utf-8')).toBe(original)
      await sw.click()
      await expect(sw).toHaveAttribute('aria-checked', 'true')
      expect(readFileSync(config, 'utf-8')).toBe(`restore_screen = true\n${original}`)
      await sw.click()
      await expect(sw).toHaveAttribute('aria-checked', 'false')
      expect(readFileSync(config, 'utf-8')).toBe(`restore_screen = false\n${original}`)
    } finally {
      writeFileSync(config, original)
    }
  })

  // Two desktops on one tab of Termote's own layout: the last one to
  // interact sizes the panes to its boxes
  test('two desktops on one tab: the last one to interact sizes the panes', async ({ browser, baseURL, page, request }) => {
    await layoutSource(request, 'termote')
    const other = await browser.newContext({ baseURL })
    await seedSettings(other, specSettings())
    try {
      const res = await request.post('/api/mux/tabs', { headers: WRITE_HEADERS, data: { groupId: space, name: 'drive' } })
      expect(res.ok(), await res.text()).toBe(true)
      const drive: string = (await res.json()).id
      madeTabs.push(drive)
      await expect.poll(async () => (await tabOf(request, drive))?.panes.length, { timeout: 15000 }).toBe(1)
      const [first] = (await tabOf(request, drive))!.panes
      const split = await request.post(`/api/mux/panes/${encodeURIComponent(first.id)}/split`, {
        headers: WRITE_HEADERS,
        data: { direction: 'right' },
      })
      expect(split.ok(), await split.text()).toBe(true)
      await expect.poll(async () => (await tabOf(request, drive))?.panes.length, { timeout: 15000 }).toBe(2)

      await page.setViewportSize({ width: 1280, height: 800 })
      await openTab(page, space, drive)
      await expect(layoutPane(page, first.id)).toBeVisible({ timeout: 15000 })
      await layoutPane(page, first.id).locator('.xterm').click()
      let wide = 0
      await expect
        .poll(
          () => {
            wide = terminal(first.id).cols
            return wide
          },
          { timeout: 15000 },
        )
        .not.toBe(80)

      const page2 = await other.newPage()
      await page2.setViewportSize({ width: 1000, height: 700 })
      await openTab(page2, space, drive)
      await expect(layoutPane(page2, first.id)).toBeVisible({ timeout: 15000 })
      await layoutPane(page2, first.id).locator('.xterm').click()
      await expect.poll(() => terminal(first.id).cols, { timeout: 15000 }).toBeLessThan(wide)

      // The first desktop takes it back by interacting
      await layoutPane(page, first.id).locator('.xterm').click()
      await expect.poll(() => terminal(first.id).cols, { timeout: 15000 }).toBe(wide)
    } finally {
      await other.close()
    }
  })

  // The layout source from Settings, without a restart. To Termote on a core
  // whose termote-layout was never made (a machine where herdr-app ran once):
  // made from herdr-app's document, its names and order kept; to herdr-app
  // and back, the Pane menu follows and nothing is made again. A view-only
  // device is not offered it
  test('the layout source setting switches without a restart', async ({ browser, baseURL, page, request }) => {
    setDoc('termote-layout', { schema: 1, source: 'herdr-app', groups: [] })
    const appVersion = appDoc().version
    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    const choose = async (name: 'Termote' | 'herdr-app') => {
      await page.getByRole('button', { name: 'More' }).click()
      await page.getByRole('menuitem', { name: 'Settings' }).click()
      await page.getByRole('navigation', { name: 'Settings groups' }).getByRole('button', { name: 'Terminal' }).click()
      const radio = page.getByRole('radiogroup', { name: 'Layout source' }).getByRole('radio', { name })
      await radio.click()
      await expect(radio).toHaveAttribute('aria-checked', 'true', { timeout: 15000 })
      await page.keyboard.press('Escape')
    }
    const zoomOffered = async () => {
      await page.getByRole('button', { name: 'Pane', exact: true }).click()
      await expect(page.getByRole('menuitem', { name: 'Split right', exact: true })).toBeVisible()
      const n = await page.getByRole('menuitem', { name: /Zoom/ }).count()
      await page.keyboard.press('Escape')
      return n > 0
    }

    await choose('Termote')
    await expect
      .poll(
        () => {
          const l = ownDoc().value as OwnLayout | null
          return l?.seeded ? l.groups?.find((g) => g.id === space)?.tabs.map((t) => t.id) : undefined
        },
        { timeout: 15000 },
      )
      .toEqual([tab])
    await expect
      .poll(async () => {
        const g = await groupOf(request, space)
        return g && { name: g.name, tabs: g.tabs.map((t) => ({ name: t.name, panes: t.panes.map((p) => p.id) })) }
      })
      .toEqual({ name: 'e2e-space', tabs: [{ name: 'e2e-tab', panes: [b, a] }] })
    await expect(page.locator('aside section[aria-label="e2e-space"]')).toBeVisible({ timeout: 15000 })
    await expect.poll(zoomOffered, { timeout: 15000 }).toBe(true)
    const made = ownDoc()

    await choose('herdr-app')
    await expect.poll(async () => (await snapshot(request)).caps.paneArrange, { timeout: 15000 }).toBe(false)
    await expect.poll(zoomOffered, { timeout: 15000 }).toBe(false)
    await choose('Termote')
    await expect.poll(async () => (await snapshot(request)).caps.paneArrange, { timeout: 15000 }).toBe(true)
    await expect.poll(zoomOffered, { timeout: 15000 }).toBe(true)
    const back = ownDoc()
    expect(back.version, 'two switches, nothing made again').toBe(made.version + 2)
    expect((back.value as OwnLayout).groups).toEqual((made.value as OwnLayout).groups)
    expect(appDoc().version, "herdr-app's document written").toBe(appVersion)

    const name = marker('e2e-hc-source-viewer')
    const { code } = await makeCode(request, 'view', name)
    const viewer = await pairStranger(browser, baseURL, code)
    try {
      const seen = await (await viewer.request.get('/api/mux/hc/layout-source')).json()
      expect(seen).toEqual(expect.objectContaining({ supported: false }))
      expect(seen.source).toBeUndefined()
      await viewer.getByRole('button', { name: 'More' }).click()
      await viewer.getByRole('menuitem', { name: 'Settings' }).click()
      const terminalGroup = viewer.getByRole('navigation', { name: 'Settings groups' }).getByRole('button', { name: 'Terminal' })
      if (await terminalGroup.count()) await terminalGroup.click()
      await expect(viewer.getByRole('radiogroup', { name: 'Layout source' })).toHaveCount(0)
    } finally {
      await viewer.context().close()
      const id = await deviceId(request, name)
      await request.delete(`/api/mux/devices/${id}`, { headers: { 'Content-Type': 'application/json' } })
    }
  })

  test('Chat runs a shell command in the pane as typed, and types nothing at a password prompt', async ({
    page,
    request,
  }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await openTab(page, space, tab)
    // Run commands from Chat on, as Settings would
    await page.evaluate(() => {
      const saved = JSON.parse(localStorage.getItem('termote-settings') ?? '{}')
      localStorage.setItem('termote-settings', JSON.stringify({ ...saved, shellChat: true }))
    })
    await page.reload()
    await connected(page)
    await layoutPane(page, b).locator('.xterm').click()
    await page.getByRole('tablist', { name: 'View' }).getByRole('tab', { name: 'Chat' }).click({ timeout: 15000 })
    await page.getByRole('button', { name: /^Agent: / }).click()
    await page.getByRole('menuitemradio', { name: 'Terminal' }).click()
    // No cursor on hc: typed as a keyboard types, and said so
    await expect(page.getByText(/as a keyboard types/)).toBeVisible()
    const send = async (command: string) => {
      await page.getByRole('textbox', { name: 'Command to run' }).fill(command)
      await page.getByRole('button', { name: 'Send' }).click()
    }
    const word = marker('hc-chat')
    await send(echo(word))
    // Typed into the pane Chat shows, and read back from its text
    await expect(page.locator('[data-shell-text]')).toContainText(word, { timeout: 15000 })
    const paneText = async (id: string) =>
      ((await (await request.get(`/api/mux/panes/${encodeURIComponent(id)}/text?lines=50`)).json()) as { text: string })
        .text
    expect(await paneText(b)).toContain(word)
    expect(await paneText(a)).not.toContain(word)

    // A password prompt at the pane's end: the next command is not typed
    await send(`read -rsp 'Password: ' e2e_secret`)
    await expect(page.locator('[data-shell-text]')).toContainText('Password:', { timeout: 15000 })
    const kept = marker('hc-kept')
    await send(echo(kept))
    await expect(page.getByRole('alert')).toContainText('asking for a password', { timeout: 15000 })
    expect(await paneText(b)).not.toContain(kept)
    // The prompt answered in the terminal, the shell is back for the tests after
    const res = await request.post(`/api/mux/panes/${encodeURIComponent(b)}/keys`, {
      headers: WRITE_HEADERS,
      data: { keys: '\r' },
    })
    expect(res.ok()).toBe(true)
    // Clear forgets the commands: the start composer again
    await page.getByRole('button', { name: 'Clear' }).click()
    await expect(page.locator('[data-shell-text]')).toHaveCount(0)
  })
})
