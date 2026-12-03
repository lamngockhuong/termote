// Injected by Go (ExecJS) into the real PWA, one stage per injection
// (window.__spike.stage); each stage posts its result to /spike/result.
;(async () => {
  const cfg = window.__spike || {}
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
  const t0 = performance.now()
  const post = (data) =>
    fetch('/spike/result', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: cfg.stage, data: { ...data, ms: Math.round(performance.now() - t0) } }),
    })
  const waitFor = async (fn, ms = 30000, what = 'element') => {
    const end = performance.now() + ms
    for (;;) {
      const v = fn()
      if (v) return v
      if (performance.now() > end) throw new Error('timeout waiting for ' + what)
      await sleep(200)
    }
  }
  const nameOf = (el) =>
    (el.getAttribute('aria-label') ||
      (el.getAttribute('aria-labelledby') || '')
        .split(/\s+/)
        .map((id) => document.getElementById(id)?.textContent || '')
        .join(' ') ||
      el.textContent ||
      '').trim()
  const roleSel = {
    button: 'button,[role=button]',
    tab: '[role=tab]',
    tablist: '[role=tablist]',
    region: 'section[aria-label],[role=region]',
    complementary: 'aside,[role=complementary]',
    treeitem: '[role=treeitem]',
  }
  const byRole = (role, name, root = document) =>
    [...root.querySelectorAll(roleSel[role])].find((el) =>
      name instanceof RegExp ? name.test(nameOf(el)) : nameOf(el) === name,
    )
  const typeInTerminal = async (text) => {
    const ta = await waitFor(() => document.querySelector('[data-testid="terminal-view"] .xterm-helper-textarea'), 30000, 'xterm textarea')
    ta.focus()
    ta.dispatchEvent(new InputEvent('input', { data: text, inputType: 'insertText', bubbles: true }))
  }
  const machine = new URLSearchParams(location.search).get('machine')
  const api = machine ? `/api/machines/${machine}/mux` : '/api/mux'
  // The terminal draws with WebGL (no DOM rows): the pane's text comes
  // from the server instead.
  // psmux has no pane text route: in pwsh the typed command writes its
  // answer to a file in the pane's directory, read back through Files.
  const paneText = async (id) => {
    if (cfg.shell === 'pwsh') {
      const r = await fetch(`${api}/panes/${encodeURIComponent(id)}/files/content?path=smoke-out.txt`, { cache: 'no-store' })
      return r.ok ? (await r.json()).text || '' : ''
    }
    const r = await fetch(`${api}/panes/${encodeURIComponent(id)}/text?lines=60`)
    const j = await r.json()
    return typeof j === 'string' ? j : j.text || JSON.stringify(j)
  }
  const termEcho = async () => {
    await waitFor(() => document.querySelector('[data-testid="terminal-view"] .xterm'), 30000, 'terminal')
    await sleep(2500)
    const pane = await snapshotPane()
    const n = 40 + Math.floor(Math.random() * 50)
    const t1 = performance.now()
    await typeInTerminal(cfg.shell === 'pwsh' ? `Set-Content smoke-out.txt ("SMOKE_" + (${n}+1))\r` : `echo SMOKE_$((${n}+1))\r`)
    const end = performance.now() + 15000
    let text = ''
    while (performance.now() < end) {
      text = await paneText(pane.id)
      if (text.includes(`SMOKE_${n + 1}`)) break
      await sleep(150)
    }
    if (!text.includes(`SMOKE_${n + 1}`)) throw new Error('echo not in the pane: ' + text.slice(-200))
    return { pane: pane.id, echoed: `SMOKE_${n + 1}`, typedToPaneMs: Math.round(performance.now() - t1) }
  }
  const snapshotPane = async () => {
    const s = await (await fetch(`${api}/snapshot`)).json()
    for (const g of s.groups) for (const t of g.tabs) if (t.active) return t.panes.find((p) => p.active) || t.panes[0]
    return null
  }
  try {
    switch (cfg.stage) {
      case 'smoke.terminal': {
        const r = await termEcho()
        await post({ ok: true, ...r })
        break
      }
      case 'smoke.resize': {
        await waitFor(() => document.querySelector('[data-testid="terminal-view"] .xterm'), 30000, 'terminal')
        await sleep(1500)
        // The pane's size as its shell sees it (stty size: "rows cols")
        const pane = await snapshotPane()
        const size = async () => {
          const tag = 'SZ' + Math.floor(Math.random() * 1e6)
          await typeInTerminal(cfg.shell === 'pwsh'
            ? `Set-Content smoke-out.txt ("${tag} " + $Host.UI.RawUI.WindowSize.Height + " " + $Host.UI.RawUI.WindowSize.Width)\r`
            : `echo ${tag} $(stty size)\r`)
          const end = performance.now() + 10000
          while (performance.now() < end) {
            const m = (await paneText(pane.id)).match(new RegExp(tag + ' (\\d+) (\\d+)'))
            if (m) return { rows: +m[1], cols: +m[2] }
            await sleep(200)
          }
          return null
        }
        const resize = (W, H) => fetch('/spike/resize', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ W, H }) })
        const before = await size()
        await resize(800, 560)
        await sleep(2500)
        const after = await size()
        await resize(1200, 800)
        await sleep(2000)
        const back = await size()
        await post({ ok: !!(before && after && (before.cols !== after.cols || before.rows !== after.rows)), before, after, back })
        break
      }
      case 'smoke.files': {
        const tabFiles = await waitFor(() => byRole('tab', /^Files/) || byRole('button', /^Files$/), 30000, 'Files tab or button')
        tabFiles.click()
        const items = await waitFor(() => {
          const l = document.querySelectorAll('[role=treeitem]')
          return l.length ? l : null
        }, 30000, 'tree items')
        await post({ ok: true, treeItems: items.length, first: nameOf(items[0]).slice(0, 40) })
        break
      }
      case 'smoke.chat': {
        await waitFor(() => document.querySelector('[data-testid="terminal-view"] .xterm'), 30000, 'terminal')
        const tab = await waitFor(() => byRole('tab', new RegExp(cfg.fakeTab)), 30000, 'fake Claude tab')
        tab.click()
        const chat = await waitFor(() => {
          const tl = byRole('tablist', 'View')
          return tl && byRole('tab', 'Chat', tl)
        }, 30000, 'Chat view tab')
        chat.click()
        const conv = await waitFor(() => byRole('region', 'Conversation'), 30000, 'Conversation')
        await waitFor(() => conv.textContent.includes('Fix the build please'), 30000, 'transcript text')
        const img = await waitFor(() => {
          const i = conv.querySelector('[data-testid="mermaid-block"] img[src^="data:image/svg+xml"]')
          return i && i.naturalWidth > 0 ? i : null
        }, 30000, 'Mermaid image')
        await post({ ok: true, transcript: true, mermaid: { width: img.naturalWidth, alt: img.alt } })
        break
      }
      case 'smoke.agents': {
        const b = await waitFor(() => byRole('button', 'Agent overview'), 30000, 'Agent overview button')
        b.click()
        const h = await waitFor(() => [...document.querySelectorAll('h1,h2,h3,[role=heading]')].find((e) => nameOf(e) === 'Agents'), 30000, 'Agents heading')
        const box = h.closest('section,[role=region],main') || h.parentElement
        await post({ ok: true, hash: location.hash, agentsText: box.textContent.slice(0, 160) })
        break
      }
      case 'smoke.machine': {
        const r = await termEcho()
        await post({ ok: true, machine: new URLSearchParams(location.search).get('machine'), ...r })
        break
      }
      default:
        await post({ ok: false, error: 'unknown stage' })
    }
  } catch (e) {
    await post({ ok: false, error: String(e && e.message), url: location.href, title: document.title, bodyStart: (document.body?.innerText || '').slice(0, 300) })
  }
})()
