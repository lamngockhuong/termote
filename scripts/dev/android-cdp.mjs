#!/usr/bin/env node
// Drives Chrome on an Android phone over the DevTools protocol, for testing the PWA on a real
// device (docs/android-device-testing.md). Needs `adb forward tcp:9333 localabstract:chrome_devtools_remote`
// first (another port: ANDROID_CDP_PORT). Node 22+ (its global WebSocket).
//
//   android-cdp.mjs                     list the tabs: id and URL
//   android-cdp.mjs <id> <expression>   evaluate a JavaScript expression in a tab, print the result
//   android-cdp.mjs <id> --fresh <url>  drop the tab's service workers and caches, then open <url>
//   android-cdp.mjs <id> --log          record the terminal textarea's key, input and composition events
//   android-cdp.mjs <id> --log-read     print the events recorded since the last read, and the textarea
//
// Only ever pass the id of a tab you opened for the test: the phone's other tabs are its owner's.

const port = process.env.ANDROID_CDP_PORT || '9333'
const [id, arg, url] = process.argv.slice(2)

// Records each event on the xterm textarea as one line: type, key, keyCode, composing,
// inputType, data, then the textarea's value at the event and after it. The listener captures on
// window, so it sees the events Termote stops, but before Termote handles them: "at" is the value
// then, "after" the value once every handler of the event has run (read in the next task, so the
// keyboard's next edit may already be in it).
const LOG = `(() => {
  if (window.__imeLog) return 'already recording'
  window.__imeLog = []
  for (const t of ['keydown', 'keyup', 'beforeinput', 'input', 'compositionstart', 'compositionupdate', 'compositionend'])
    window.addEventListener(t, (e) => {
      const ta = document.querySelector('.xterm-helper-textarea')
      if (e.target !== ta) return
      const line = [t, e.key ?? '', e.keyCode ?? '', e.isComposing ? 'C' : '', e.inputType ?? '',
        JSON.stringify(e.data ?? ''), 'at=' + JSON.stringify(ta.value)].join(' ')
      // Its own record, not its index: a read may empty the log before the timer runs.
      const rec = { line }
      window.__imeLog.push(rec)
      setTimeout(() => { rec.line += ' after=' + JSON.stringify(ta.value) })
    }, true)
  return 'recording'
})()`
// Waits a task first, so the last events' "after" values are in.
const LOG_READ = `(async () => {
  if (!window.__imeLog) return ['not recording: run --log first']
  await new Promise((r) => setTimeout(r))
  const log = window.__imeLog.splice(0).map((r) => r.line)
  return [...log, 'textarea: ' + JSON.stringify(document.querySelector('.xterm-helper-textarea')?.value)]
})()`
// A URL that differs only in its fragment would not load the document again: set the fragment,
// then reload, so the new build runs either way.
const FRESH = (to) => `(async () => {
  for (const r of await navigator.serviceWorker.getRegistrations()) await r.unregister()
  for (const k of await caches.keys()) await caches.delete(k)
  const u = new URL(${JSON.stringify(to)}, location.href)
  const doc = (l) => l.origin + l.pathname + l.search
  if (doc(u) === doc(location)) {
    location.hash = u.hash
    setTimeout(() => location.reload())
  } else location.href = u.href
  return 'opening ' + u.href
})()`

if (!id) {
  const res = await fetch(`http://127.0.0.1:${port}/json/list`)
  for (const p of await res.json()) if (p.type === 'page') console.log(p.id, p.url)
  process.exit(0)
}

let expression = arg
if (arg === '--log') expression = LOG
else if (arg === '--log-read') expression = LOG_READ
else if (arg === '--fresh') {
  if (!url) throw new Error('--fresh needs the URL to open')
  expression = FRESH(url)
} else if (!arg) throw new Error('give an expression, --fresh <url>, --log or --log-read')

const ws = new WebSocket(`ws://127.0.0.1:${port}/devtools/page/${id}`)
ws.onopen = () =>
  ws.send(JSON.stringify({
    id: 1,
    method: 'Runtime.evaluate',
    params: { expression, awaitPromise: true, returnByValue: true },
  }))
ws.onmessage = (m) => {
  const r = JSON.parse(m.data)
  if (r.id !== 1) return
  const v = r.result?.result?.value
  if (Array.isArray(v)) for (const line of v) console.log(line)
  else console.log(JSON.stringify(v ?? r.result ?? r.error, null, 1))
  ws.close()
}
ws.onerror = () => {
  console.error(`cannot reach tab ${id} on port ${port}: is adb forward running, is the id right?`)
  process.exit(1)
}
