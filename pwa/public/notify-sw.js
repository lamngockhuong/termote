// Notification handlers, imported into the generated service worker
// (workbox.importScripts in vite.config.ts). Plain JS: it is copied as is.

// In a function scope, so no name meets the generated worker's own.
;(() => {
  // The page turns notifications on only once the active worker answers this,
  // since an older worker kept active (registerType 'prompt') lacks the click
  // handler, one from before 2 lacks the push handler, one from before 3
  // the settings proposal push, one from before 4 the job review push, one
  // from before 5 leaves a hidden workspace's name in a push, one from
  // before 6 the worktree setup proposal push, one from before 7 loses
  // the finished-turn choice when the browser renews the subscription, and
  // one from before 8 shows the title of a hidden workspace's job, one from
  // before 10 the schedules' pushes, and one from before 11 the push of a
  // proposed pull request trigger.
  // Equal to NOTIFY_WORKER_VERSION in src/utils/notify-permission.ts.
  const NOTIFY_VERSION = 11

  self.addEventListener('message', (event) => {
    if (event.data?.type !== 'termote-notify-ping') return
    event.ports[0]?.postMessage({ version: NOTIFY_VERSION })
  })

  // A pane's link (#/s/...), or '' for any other value.
  function paneHash(data) {
    const hash = data?.hash
    return typeof hash === 'string' && hash.startsWith('#/s/') ? hash : ''
  }

  // A machine id as the server gives it (isMachineId in
  // src/utils/api-base.ts), or '' for this server and anything else.
  function machineOf(value) {
    return typeof value === 'string' && /^[0-9a-f]{16}$/.test(value)
      ? value
      : ''
  }

  // iOS resumes a home screen app without delivering the message below (and
  // refuses its focus()), so the link is also kept here: the page takes it
  // when it shows again. Equal to PENDING_LINK_CACHE and PENDING_LINK_URL in
  // src/hooks/use-agent-notifications.ts.
  const PENDING_LINK_CACHE = 'termote-notify'
  const PENDING_LINK_URL = '/__termote/pending-link'

  async function keepLink(hash, machine) {
    try {
      const cache = await caches.open(PENDING_LINK_CACHE)
      await cache.put(
        PENDING_LINK_URL,
        new Response(JSON.stringify({ hash, machine, at: Date.now() }), {
          headers: { 'Content-Type': 'application/json' },
        }),
      )
    } catch {
      // The message still carries it where it is delivered.
    }
  }

  // An open window of the app takes the link and is focused; otherwise the app
  // opens on it.
  // focus() and openWindow() are allowed only shortly after the click, so
  // neither waits on the link being kept; the message does, so that the
  // page that takes it also drops the kept copy.
  // machine: the pane is on that machine ('' for this server's); the page
  // switches to it, and a new window opens on it.
  async function openPane(hash, machine) {
    const kept = hash ? keepLink(hash, machine) : Promise.resolve()
    const windows = await self.clients.matchAll({
      type: 'window',
      includeUncontrolled: true,
    })
    const client = windows[0]
    if (client) {
      const focused = client.focus().catch(() => {})
      await kept
      if (hash) client.postMessage({ type: 'termote-open', hash, machine })
      await focused
      return
    }
    const search = machine ? `?machine=${machine}` : ''
    await Promise.all([self.clients.openWindow(`/${search}${hash}`), kept])
  }

  // An agent proposed settings or a worktree setup: this server's own page
  // shows them, never a window open on a machine (its proposals are that
  // machine's).
  async function openProposal() {
    const windows = await self.clients.matchAll({
      type: 'window',
      includeUncontrolled: true,
    })
    const own = windows.find((w) => {
      try {
        return !new URL(w.url).searchParams.has('machine')
      } catch {
        return false
      }
    })
    if (own) {
      await own.focus().catch(() => {})
      return
    }
    await self.clients.openWindow('/')
  }

  // The overview's address that brings its Plan into view. Equal to
  // OVERVIEW_PLAN_HASH in src/utils/deep-link.ts.
  const PLAN_HASH = '#/overview?plan=1'

  // The Plan's address with the job a notification tells of, the same as
  // formatOverviewJobLink in src/utils/deep-link.ts; the Plan alone for
  // anything but a job's id.
  function jobHash(id) {
    return /^[0-9a-f]{16}$/.test(id) ? `${PLAN_HASH}&job=${id}` : PLAN_HASH
  }

  self.addEventListener('notificationclick', (event) => {
    event.notification.close()
    const data = event.notification.data
    if (data?.settings === true || data?.worktreeSetup === true) {
      event.waitUntil(openProposal())
      return
    }
    // A job of this server's plan needs a look: the Plan opens on it
    if (typeof data?.job === 'string') {
      event.waitUntil(openPane(jobHash(data.job), ''))
      return
    }
    // One of its schedules does
    if (data?.schedule === true) {
      event.waitUntil(openPane(PLAN_HASH, ''))
      return
    }
    event.waitUntil(openPane(paneHash(data), machineOf(data?.machine)))
  })

  // Web Push from the server: ids only. The text is made here, with the
  // names read from the snapshot, cleaned as cleanName in
  // src/utils/agent-notify.ts does (the tests hold both to one vector).
  const KINDS = ['blocked', 'done']
  // The words, in each language the app speaks: equal to dialogs.notify.* in
  // src/i18n/messages (notify-sw.test.ts holds them to one table). Every
  // language is in this file, as a push is worded with no page open. English
  // and Vietnamese have every word; another may lack some, which show in
  // English (readText), and may come before the app offers it.
  const TEXT = {
    en: {
      blocked: 'Agent needs you',
      done: 'Agent finished',
      agent: 'Agent',
      fallback: 'An agent may need you',
      settings: 'An agent proposes settings changes',
      worktreeSetup: 'An agent proposes a worktree setup',
      jobReview: 'Ready for review',
      jobFallback: 'A job is ready for you to review',
      jobCIFailed: 'Checks failed',
      jobMerged: 'Pull requests merged',
      jobPRReview: 'New review on a pull request',
      jobDispatchFailed: "Termote could not start a job's agent",
      jobCheck: "A job's check did not pass, or it stopped",
      jobOther: 'A job of the plan needs a look',
      scheduleMissed: 'A scheduled run did not start',
      scheduleSkipped: 'A scheduled run was skipped: the one before is not done',
      scheduleProposed: 'An agent proposes a schedule',
      prTriggerProposed: 'An agent proposes a pull request trigger',
    },
    vi: {
      blocked: 'Agent cần bạn',
      done: 'Agent đã xong',
      agent: 'Agent',
      fallback: 'Có thể một agent đang cần bạn',
      settings: 'Agent đề xuất thay đổi cài đặt',
      worktreeSetup: 'Agent đề xuất thiết lập worktree',
      jobReview: 'Có việc chờ bạn xem lại',
      jobFallback: 'Có một việc đang chờ bạn xem lại',
      jobCIFailed: 'Có check không đạt',
      jobMerged: 'Đã merge mọi pull request',
      jobPRReview: 'Pull request có review mới',
      jobDispatchFailed: 'Termote không khởi động được agent của một việc',
      jobCheck: 'Một việc chưa qua kiểm tra hoặc đã dừng',
      jobOther: 'Một việc trong kế hoạch cần bạn xem',
      scheduleMissed: 'Một lượt theo lịch chưa chạy',
      scheduleSkipped: 'Đã bỏ qua một lượt theo lịch vì lượt trước chưa xong',
      scheduleProposed: 'Agent đề xuất một lịch',
      prTriggerProposed: 'Agent đề xuất một trigger pull request',
    },
    'zh-CN': {
      blocked: '智能体等你处理',
      done: '智能体已完成',
      agent: '智能体',
      fallback: '可能有智能体等你处理',
      settings: '智能体建议更改设置',
      worktreeSetup: '智能体提出了 worktree 初始化方案',
      jobReview: '可以审查了',
      jobFallback: '有任务等你审查',
      jobCIFailed: '检查未通过',
      jobMerged: '拉取请求已合并',
      jobPRReview: '拉取请求有新的审查意见',
      jobDispatchFailed: 'Termote 无法为任务启动智能体',
      jobCheck: '任务的检查未通过或已中止',
      jobOther: '计划中有任务需要查看',
      scheduleMissed: '有定时任务没有按时启动',
      scheduleSkipped: '已跳过一次定时任务：上一次还没完成',
      scheduleProposed: '智能体建议添加定时任务',
      prTriggerProposed: '智能体建议添加拉取请求触发器',
    },
  }
  // Where the page keeps the app's language, so a push read with no page
  // open speaks it too. Equal to LOCALE_CACHE and LOCALE_URL in
  // src/utils/notify-locale.ts.
  const LOCALE_CACHE = 'termote-prefs'
  const LOCALE_URL = '/__locale'
  const ICON = '/pwa-192x192.png'
  // Monochrome mark Android shows in the status bar
  const BADGE = '/badge-96x96.png'
  const NAME_MAX = 64
  const UNSAFE_CHARS =
    /[\u0000-\u001f\u007f-\u009f\u00ad\u061c\u115f\u1160\u180e\u200b\u200e\u200f\u2028-\u202e\u2060-\u2064\u2066-\u2069\u3164\ufeff\uffa0\ufff9-\ufffb\u{e0000}-\u{e007f}]/gu
  const SNAPSHOT_TIMEOUT_MS = 3000

  // The words of a language, English for each it lacks or has empty, so no
  // notification is without a title.
  function wordsOf(locale) {
    const own = Object.hasOwn(TEXT, locale) ? TEXT[locale] : {}
    const text = { ...TEXT.en }
    for (const [key, word] of Object.entries(own)) {
      if (word.trim()) text[key] = word
    }
    return text
  }

  // The words in the app's language; English when none was kept or it
  // cannot be read.
  async function readText() {
    try {
      const res = await caches.match(LOCALE_URL, { cacheName: LOCALE_CACHE })
      return wordsOf(res ? await res.text() : '')
    } catch {
      return TEXT.en
    }
  }

  function cleanName(name) {
    if (typeof name !== 'string') return ''
    return Array.from(name.replace(UNSAFE_CHARS, '').trim())
      .slice(0, NAME_MAX)
      .join('')
  }

  // The agents whose title names the conversation, with the names they go by.
  // This and the functions below are src/utils/tab-auto-name.ts (autoTabName)
  // in plain JS: the tests hold both to the same names.
  const TITLED_AGENTS = { claude: 'claude code', codex: 'codex' }
  const AUTO_NAME_MAX = 32

  const words = (s) => s.toLowerCase().split(/\s+/).filter(Boolean).join(' ')

  // The title of the conversation in the pane, or '' when it has none that
  // names one: a path, a lone word, a user@host: title, the agent's own name
  // or command line, or the pane's folder.
  function paneAutoName(pane) {
    const agent = pane.agent?.name
    if (typeof pane.title !== 'string') return ''
    if (!Object.hasOwn(TITLED_AGENTS, agent ?? '')) return ''
    let title = pane.title.replace(/^[\p{So}\p{Sm}·*\s]+/u, '').trim()
    if (agent === 'codex') title = title.split(' | ')[0].trim()
    title = title.replace(/\s+/g, ' ')
    if (/^(\/|~(\/|$)|\.\.?\/|[A-Za-z]:[\\/])/.test(title)) return ''
    if (/^[\x21-\x7e]*$/.test(title) || /^\S+@\S+:/.test(title)) return ''
    const w = words(title)
    if (w === TITLED_AGENTS[agent] || w.startsWith(`${agent} `)) return ''
    const cwd = pane.process?.cwd ?? ''
    const folder = words(cwd.replace(/[\\/]+$/, '').replace(/^.*[\\/]/, ''))
    return folder && w === folder ? '' : title
  }

  function graphemes(s) {
    if (typeof Intl.Segmenter !== 'function') return Array.from(s)
    const seg = new Intl.Segmenter(undefined, { granularity: 'grapheme' })
    return Array.from(seg.segment(s), (g) => g.segment)
  }

  function shortenAutoName(name) {
    const g = graphemes(name)
    if (g.length <= AUTO_NAME_MAX) return name
    let cut = g.slice(0, AUTO_NAME_MAX - 1)
    const space = cut.lastIndexOf(' ')
    if (space > cut.length / 2) cut = cut.slice(0, space)
    return `${cut.join('').trimEnd()}…`
  }

  // What a tab nobody named shows instead of its backend's name, the active
  // pane's title first; '' for any other.
  function autoTabName(tab) {
    if (!tab?.autoNamed) return ''
    const panes = [...(tab.panes ?? [])].sort(
      (a, b) => Number(!!b.active) - Number(!!a.active),
    )
    for (const pane of panes) {
      const name = paneAutoName(pane)
      if (name) return shortenAutoName(name)
    }
    return ''
  }

  // {groupId, tabId, paneId, kind}, or null for anything else.
  function readEvent(data) {
    let ev
    try {
      ev = data?.json()
    } catch {
      return null
    }
    const ids = [ev?.groupId, ev?.tabId, ev?.paneId]
    if (!ids.every((id) => typeof id === 'string' && id !== '')) return null
    if (!KINDS.includes(ev.kind)) return null
    return ev
  }

  // Every pane, read with this device's credentials (of machine when set,
  // through this server): { snap } when read, { denied: true } when signed
  // out or revoked (401, 403), {} when offline, slow or failed.
  async function readSnapshot(machine) {
    const base = machine ? `/api/machines/${machine}/mux` : '/api/mux'
    try {
      // peek: no page is open, so nothing may be created for this read.
      const res = await fetch(`${base}/snapshot?peek=1`, {
        credentials: 'same-origin',
        signal: AbortSignal.timeout(SNAPSHOT_TIMEOUT_MS),
      })
      if (res.status === 401 || res.status === 403) return { denied: true }
      if (!res.ok) return {}
      return { snap: await res.json() }
    } catch {
      return {}
    }
  }

  // Where the page keeps the workspaces hidden on this browser. Equal to
  // HIDDEN_URL in src/utils/hidden-workspaces.ts, in LOCALE_CACHE.
  const HIDDEN_URL = '/__hidden'

  // The hidden workspaces' keys: none when the page never kept a list (or
  // Cache Storage is refused), null when a kept list cannot be read, so that
  // no workspace's name is shown then.
  async function readHidden() {
    let res
    try {
      res = await caches.match(HIDDEN_URL, { cacheName: LOCALE_CACHE })
    } catch {
      return new Set()
    }
    if (!res) return new Set()
    try {
      const list = await res.json()
      if (!Array.isArray(list)) return null
      return new Set(list.filter((k) => typeof k === 'string'))
    } catch {
      return null
    }
  }

  // A workspace's key: the machine's id ('' for this server) and its own
  // name, trimmed. The same as hiddenKey in src/utils/hidden-workspaces.ts.
  function hiddenKeyOf(machine, name) {
    return `${machine}\u0000${typeof name === 'string' ? name.trim() : ''}`
  }

  // Group, tab, pane and agent names of the event's pane, or null without a
  // snapshot. A tab nobody named goes by its agent's title for the
  // conversation. A hidden workspace's name is left out, and so is such a
  // title in it, which may name the project (all of them when the list cannot
  // be read).
  function namesOf(snap, ev, hidden, machine) {
    if (!snap) return null
    const group = snap.groups?.find((g) => g.id === ev.groupId)
    const tab = group?.tabs?.find((t) => t.id === ev.tabId)
    const pane = tab?.panes?.find((p) => p.id === ev.paneId)
    // A linked worktree is hidden with its repository checkout, as
    // hiddenGroupIds does
    const parent = snap.groups?.find((g) => g.id === group?.worktree?.parent)
    const hide =
      !hidden ||
      hidden.has(hiddenKeyOf(machine, group?.name)) ||
      (!!parent && hidden.has(hiddenKeyOf(machine, parent.name)))
    return {
      group: hide ? undefined : group?.name,
      tab: (!hide && cleanName(autoTabName(tab))) || tab?.name,
      pane: pane?.name,
      agent: pane?.agent?.name,
    }
  }

  // Where the page keeps the badge setting ('0' off). Equal to BADGE_URL in
  // src/utils/app-badge.ts, in LOCALE_CACHE.
  const BADGE_URL = '/__badge'

  // The panes whose agent is blocked or has a finished turn no one saw, each
  // once: badgeCount in src/utils/app-badge.ts counts the page's the same way.
  function badgeCount(snap) {
    let n = 0
    for (const g of snap.groups ?? []) {
      for (const t of g.tabs ?? []) {
        for (const p of t.panes ?? []) {
          const status = p.agent?.status
          if (status === 'blocked' || status === 'done') n++
        }
      }
    }
    return n
  }

  // On unless the page turned it off; on when it cannot be read.
  async function badgeEnabled() {
    try {
      const res = await caches.match(BADGE_URL, { cacheName: LOCALE_CACHE })
      return !res || (await res.text()) !== '0'
    } catch {
      return true
    }
  }

  // Sets the app's badge from the snapshot read for the push. Signed out:
  // cleared. Offline: the last count stays. A page on screen sets its own,
  // from a newer read. The push itself carries ids only, never a count.
  async function updateBadge(read) {
    const nav = self.navigator
    if (!nav || !('setAppBadge' in nav)) return
    try {
      if (read.denied) {
        await nav.clearAppBadge()
        return
      }
      if (!read.snap) return
      const windows = await self.clients.matchAll({
        type: 'window',
        includeUncontrolled: true,
      })
      if (windows.some((w) => w.visibilityState === 'visible')) return
      const n = (await badgeEnabled()) ? badgeCount(read.snap) : 0
      await (n > 0 ? nav.setAppBadge(n) : nav.clearAppBadge())
    } catch {
      // Not installed, or refused: the notification still shows
    }
  }

  // The same link as formatDeepLink in src/utils/deep-link.ts.
  function deepLink(ev) {
    const path = [ev.groupId, ev.tabId, ev.paneId]
      .map(encodeURIComponent)
      .join('/')
    return `#/s/${path}`
  }

  // A push for a pane shows the page's banner instead of a notification
  // while a window of the app is on screen (visible and focused), when that
  // window says it showed it (shown) or wants no alert for it (quiet: the
  // banner is off, or it is the pane open there). No window, or no answer
  // within BANNER_REPLY_MS: the notification shows. A push to Apple's push
  // service always shows one, as Safari revokes the permission of a site
  // whose push shows none.
  const BANNER_REPLY_MS = 1000

  async function focusedWindow() {
    try {
      const windows = await self.clients.matchAll({
        type: 'window',
        includeUncontrolled: true,
      })
      return windows.find((w) => w.visibilityState === 'visible' && w.focused)
    } catch {
      return undefined
    }
  }

  // The window's answer to termote-banner, or null without one in time.
  function askBanner(win, message) {
    return new Promise((resolve) => {
      const channel = new MessageChannel()
      const timer = setTimeout(() => {
        channel.port1.close()
        resolve(null)
      }, BANNER_REPLY_MS)
      channel.port1.onmessage = (e) => {
        clearTimeout(timer)
        channel.port1.close()
        resolve(e.data && typeof e.data === 'object' ? e.data : null)
      }
      try {
        win.postMessage(message, [channel.port2])
      } catch {
        clearTimeout(timer)
        resolve(null)
      }
    })
  }

  // This device's subscription is with Apple's push service (Safari).
  async function applePush() {
    try {
      const sub = await self.registration.pushManager.getSubscription()
      const host = new URL(sub.endpoint).hostname
      return host === 'push.apple.com' || host.endsWith('.push.apple.com')
    } catch {
      return false
    }
  }

  // Whether the window on screen took the alert (its banner, or none
  // wanted), so the push shows no notification.
  async function bannerTook(message) {
    const win = await focusedWindow()
    if (!win) return false
    const reply = await askBanner(win, message)
    if (reply?.shown !== true && reply?.quiet !== true) return false
    return !(await applePush())
  }

  // Every other push shows a notification: Safari revokes the permission of
  // a site whose push shows none, and Chrome shows one of its own.
  // {"kind":"settings"}: an agent proposed settings. Read before
  // readEvent, which wants a pane's ids.
  function isSettingsPush(data) {
    return pushKind(data) === 'settings'
  }

  // The push's kind, '' when it has none
  function pushKind(data) {
    try {
      const kind = data?.json()?.kind
      return typeof kind === 'string' ? kind : ''
    } catch {
      return ''
    }
  }

  // {"kind":"job_review"|"job_ci_failed"|"job_merged"|"job_pr_review"|
  // "job_dispatch_failed"|"job_check", "jobId":...}: a job of the plan moved
  // to review, its pull requests' checks failed anew, every one of them
  // merged, one got a new review, Termote gave up starting its agent, or its
  // check did not pass or stopped.
  // The kind and the job's id (16 hex digits, as the server makes them), or
  // null.
  const JOB_KINDS = [
    'job_review',
    'job_ci_failed',
    'job_merged',
    'job_pr_review',
    'job_dispatch_failed',
    'job_check',
  ]
  function jobPush(data) {
    try {
      const ev = data?.json()
      return JOB_KINDS.includes(ev?.kind) &&
        typeof ev.jobId === 'string' &&
        /^[0-9a-f]{16}$/.test(ev.jobId)
        ? { kind: ev.kind, id: ev.jobId }
        : null
    } catch {
      return null
    }
  }

  // The schedules' pushes, and a proposed trigger's: their words and tag, by
  // kind
  const SCHEDULE_PUSHES = {
    schedule_missed: {
      text: 'scheduleMissed',
      tag: 'termote-schedule-missed',
    },
    schedule_skipped: {
      text: 'scheduleSkipped',
      tag: 'termote-schedule-skipped',
    },
    schedule_proposed: {
      text: 'scheduleProposed',
      tag: 'termote-schedule-proposed',
    },
    pr_trigger_proposed: {
      text: 'prTriggerProposed',
      tag: 'termote-pr-trigger-proposed',
    },
  }

  // The job's title, cleaned as a name, and its workspace (the group id it
  // is in now, as jobWorkspace in src/utils/jobs.ts), read with this
  // device's credentials (a view-only device reads titles too); '' for what
  // cannot be read.
  async function readJob(id) {
    try {
      const res = await fetch('/api/mux/jobs?all=1', {
        credentials: 'same-origin',
        signal: AbortSignal.timeout(SNAPSHOT_TIMEOUT_MS),
      })
      if (!res.ok) return { title: '', workspace: '' }
      const body = await res.json()
      const jobs = Array.isArray(body?.jobs) ? body.jobs : []
      const job = jobs.find((j) => j?.id === id)
      const workspace = job?.workspaceNow || job?.workspace
      return {
        title: cleanName(job?.title),
        workspace: typeof workspace === 'string' ? workspace : '',
      }
    } catch {
      return { title: '', workspace: '' }
    }
  }

  // Whether this server's workspace id is hidden on this browser, as
  // hiddenGroupIds finds it for the page: by its name, or its repository
  // checkout's for a linked worktree. Also true when it cannot be told: the
  // list cannot be read, or the workspaces cannot. A workspace no longer
  // listed is not hidden, as on the page.
  async function workspaceHidden(id) {
    const hidden = await readHidden()
    if (!hidden) return true
    if (hidden.size === 0) return false
    const { snap } = await readSnapshot('')
    if (!snap) return true
    const group = snap.groups?.find((g) => g.id === id)
    if (!group) return false
    const parent = snap.groups?.find((g) => g.id === group.worktree?.parent)
    return (
      hidden.has(hiddenKeyOf('', group.name)) ||
      (!!parent && hidden.has(hiddenKeyOf('', parent.name)))
    )
  }

  async function showPush(data) {
    const text = await readText()
    const job = jobPush(data)
    if (job) {
      const jobId = job.id
      const read = await readJob(jobId)
      // A hidden workspace's job is not named: its title may name the project
      const title =
        read.title && read.workspace && (await workspaceHidden(read.workspace))
          ? ''
          : read.title
      const head =
        job.kind === 'job_ci_failed'
          ? text.jobCIFailed
          : job.kind === 'job_merged'
            ? text.jobMerged
            : job.kind === 'job_pr_review'
              ? text.jobPRReview
              : job.kind === 'job_dispatch_failed'
                ? text.jobDispatchFailed
                : job.kind === 'job_check'
                  ? text.jobCheck
                  : text.jobReview
      await self.registration.showNotification(head, {
        body:
          title || (job.kind === 'job_review' ? text.jobFallback : text.jobOther),
        tag: `termote-job-${jobId}`,
        renotify: true,
        icon: ICON,
        badge: BADGE,
        data: { job: jobId },
      })
      return
    }
    if (isSettingsPush(data)) {
      // Never a value: the page shows what would change
      await self.registration.showNotification(text.settings, {
        tag: 'termote-settings',
        renotify: true,
        icon: ICON,
        badge: BADGE,
        data: { settings: true },
      })
      return
    }
    // {"kind":"schedule_missed"|"schedule_skipped"|"schedule_proposed"}: a
    // schedule's run did not start, one was skipped as the run before it is
    // not done, or an agent proposed a schedule; or
    // {"kind":"pr_trigger_proposed"}, a pull request trigger. The kind alone:
    // never an id, a title or a prompt (the Plan shows them)
    const kind = pushKind(data)
    if (Object.hasOwn(SCHEDULE_PUSHES, kind)) {
      const schedule = SCHEDULE_PUSHES[kind]
      await self.registration.showNotification(text[schedule.text], {
        tag: schedule.tag,
        renotify: true,
        icon: ICON,
        badge: BADGE,
        data: { schedule: true },
      })
      return
    }
    // {"kind":"worktree-setup"}: an agent proposed a worktree setup. Never
    // a command or a path: the page shows the proposal
    if (pushKind(data) === 'worktree-setup') {
      await self.registration.showNotification(text.worktreeSetup, {
        tag: 'termote-worktree-setup',
        renotify: true,
        icon: ICON,
        badge: BADGE,
        data: { worktreeSetup: true },
      })
      return
    }
    const ev = readEvent(data)
    if (!ev) {
      await self.registration.showNotification('Termote', {
        body: text.fallback,
        icon: ICON,
        badge: BADGE,
      })
      return
    }
    const machine = machineOf(ev.machineId)
    const read = await readSnapshot(machine)
    // The badge counts this server's agents only
    if (!machine) await updateBadge(read)
    const names = namesOf(read.snap, ev, await readHidden(), machine)
    const options = {
      tag: machine ? `${machine}/${ev.paneId}` : ev.paneId,
      renotify: true,
      icon: ICON,
      badge: BADGE,
      data: machine
        ? { hash: deepLink(ev), machine }
        : { hash: deepLink(ev) },
    }
    if (names) {
      // The name the user gave the pane tells two agents' panes apart
      const agent =
        cleanName(names.pane) || cleanName(names.agent) || text.agent
      const place = [cleanName(names.group), cleanName(names.tab)]
        .filter(Boolean)
        .join(' / ')
      options.body = place ? `${agent} · ${place}` : agent
    }
    // The same names as the notification: a hidden workspace's left out
    const took = await bannerTook({
      type: 'termote-banner',
      kind: ev.kind,
      title: text[ev.kind],
      body: options.body ?? text.agent,
      agent: cleanName(names?.agent),
      hash: options.data.hash,
      machine,
    })
    if (took) return
    await self.registration.showNotification(text[ev.kind], options)
  }

  self.addEventListener('push', (event) => {
    event.waitUntil(showPush(event.data))
  })

  function keyBytes(key) {
    const b64 = key.replace(/-/g, '+').replace(/_/g, '/')
    const bin = atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4))
    return Uint8Array.from(bin, (c) => c.charCodeAt(0))
  }

  function subscribeRequest(method, body) {
    return fetch('/api/mux/push/subscribe', {
      method,
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  }

  // Where the page keeps this device's choice of finished turns. Equal to
  // NOTIFY_DONE_URL in src/utils/notify-prefs.ts, in LOCALE_CACHE.
  const NOTIFY_DONE_URL = '/__notify-done'
  const DONE_MODES = ['off', 'long', 'always']

  // The kept choice, or undefined when there is none or it cannot be read:
  // the server then keeps the one it has.
  async function readDoneMode() {
    try {
      const res = await caches.match(NOTIFY_DONE_URL, {
        cacheName: LOCALE_CACHE,
      })
      const mode = res ? await res.text() : ''
      return DONE_MODES.includes(mode) ? mode : undefined
    } catch {
      return undefined
    }
  }

  // The browser replaced or dropped the subscription: make a new one and
  // tell the server, with the device's choice of finished turns (the new
  // endpoint has none saved). A failure is left to the page's own repair.
  async function resubscribe(old) {
    try {
      if (old?.endpoint) {
        await subscribeRequest('DELETE', { endpoint: old.endpoint }).catch(
          () => {},
        )
      }
      const res = await fetch('/api/mux/push/key', {
        credentials: 'same-origin',
      })
      if (!res.ok) return
      const { publicKey } = await res.json()
      const sub = await self.registration.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: keyBytes(publicKey),
      })
      const { endpoint, keys } = sub.toJSON()
      const doneMode = await readDoneMode()
      await subscribeRequest('POST', {
        endpoint,
        keys,
        ...(doneMode && { doneMode }),
      })
    } catch {
      // The page subscribes again when it is next opened.
    }
  }

  self.addEventListener('pushsubscriptionchange', (event) => {
    event.waitUntil(resubscribe(event.oldSubscription))
  })
})()
