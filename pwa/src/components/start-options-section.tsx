import { RotateCcw, X } from 'lucide-react'
import {
  type ReactNode,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import { RowHintId, useRowHint } from '../hooks/use-row-hint'
import { useT } from '../i18n/i18n-context'
import {
  applyStartOptions,
  fetchStartOptions,
  previewStartOptions,
  REMOTE_NAMES,
  type RemoteName,
  type StartChange,
  type StartOptions,
  type StartOptionsError,
  type StartOptionsState,
  validName,
} from '../utils/desktop-start-options'
import { startOptionsErrorText } from '../utils/start-options-error'
import { describeFields, RowHint } from './row-hint'
import { SettingsCard } from './settings-card'
import { Button, FOCUS_RING } from './ui/button'
import { SegmentedControl } from './ui/segmented-control'
import { Switch } from './ui/switch'

const FIELD =
  'h-9 min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60 pointer-coarse:h-touch'
const AREA =
  'min-h-16 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 py-1.5 font-term text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60'

// Whether each option that takes a name is on
type NamesOn = Record<RemoteName, boolean>

// The form's values: the options as text where the user types them. A name
// counts only while it is on: off, its field shows the last one used.
export interface Draft {
  port: string
  web: boolean
  lan: boolean
  noAuth: boolean
  mux: string
  tailscale: string
  cloudflare: string
  proxyClientHeader: string
  on: NamesOn
  allowHerdrNoAuth: boolean
  allowHcNoAuth: boolean
  user: string
  allowHosts: string
  allowPaths: string
  allowLocalUsers: string
  fresh: boolean
}

const ALL_OFF: NamesOn = {
  tailscale: false,
  cloudflare: false,
  proxyClientHeader: false,
}

export function draftOf(
  o: StartOptions,
  last: Record<RemoteName, string>,
): Draft {
  return {
    port: String(o.port),
    web: o.web,
    lan: o.lan,
    noAuth: o.noAuth,
    mux: o.mux,
    tailscale: o.tailscale || last.tailscale,
    cloudflare: o.cloudflare || last.cloudflare,
    proxyClientHeader: o.proxyClientHeader || last.proxyClientHeader,
    on: {
      tailscale: o.tailscale !== '',
      cloudflare: o.cloudflare !== '',
      proxyClientHeader: o.proxyClientHeader !== '',
    },
    allowHerdrNoAuth: o.allowHerdrNoAuth,
    allowHcNoAuth: o.allowHcNoAuth,
    user: o.user,
    allowHosts: o.allowHosts.join('\n'),
    allowPaths: o.allowPaths.join('\n'),
    allowLocalUsers: o.allowLocalUsers.join('\n'),
    fresh: false,
  }
}

// carryDraft is draft, made over the options of was, over those of now: what
// the user changed stays, but the backend is the one in use now. It is for a
// change of backend made elsewhere: a choice from before it would undo it.
export function carryDraft(
  was: StartOptionsState,
  draft: Draft,
  now: StartOptionsState,
): Draft {
  const dirty = dirtyFields(was.options, draft)
  const old = draftOf(was.options, was.lastNames)
  const base = draftOf(now.options, now.lastNames)
  const out = { ...draft, on: { ...draft.on }, mux: base.mux }
  const keep = <K extends keyof Draft>(k: K) => {
    out[k] = base[k]
  }
  for (const k of Object.keys(base) as (keyof Draft)[])
    if (k !== 'on' && !NAMES.has(k) && !dirty.has(k)) keep(k)
  for (const k of REMOTE_NAMES) {
    if (draft[k] === old[k]) out[k] = base[k]
    if (draft.on[k] === old.on[k]) out.on[k] = base.on[k]
  }
  return out
}

// lines are the entries of a list typed one per line
function lines(s: string): string[] {
  return s
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '')
}

const sameList = (a: string[], b: string[]) =>
  a.length === b.length && a.every((v, i) => v === b[i])

// nameOf is the name the draft runs k with: '' while its switch is off
const nameOf = (d: Draft, k: RemoteName) => (d.on[k] ? d[k].trim() : '')

// nameProblem says why k cannot go on as the draft has it: no name, or not
// one the app takes; null when it can, is off, or keeps the name in use
export function nameProblem(
  o: StartOptions,
  d: Draft,
  k: RemoteName,
): 'empty' | 'invalid' | null {
  if (!d.on[k]) return null
  const v = nameOf(d, k)
  if (v === '') return 'empty'
  if (v === o[k]) return null
  return validName(k, v) ? null : 'invalid'
}

// What goes off with web access, and comes back with it in the same draft
type Reach = Pick<Draft, 'lan' | 'on'>

// withWeb is d with web access on or off. Off, everything that reaches the
// port goes off with it, the names kept; on, what this draft turned off that
// way (before) comes back, but no tunnel once sign-in is off.
export function withWeb(d: Draft, web: boolean, before: Reach | null): Draft {
  if (!web) return { ...d, web, lan: false, on: ALL_OFF }
  if (!before) return { ...d, web }
  return {
    ...d,
    web,
    lan: before.lan,
    on: { ...before.on, cloudflare: before.on.cloudflare && !d.noAuth },
  }
}

// changeOf is what the draft changes of o: only the fields that differ;
// null when the port is not a number
export function changeOf(o: StartOptions, d: Draft): StartChange | null {
  const port = Number(d.port.trim())
  if (!Number.isInteger(port) || d.port.trim() === '') return null
  const c: StartChange = {}
  if (port !== o.port) c.port = port
  const flags = [
    'web',
    'lan',
    'noAuth',
    'allowHerdrNoAuth',
    'allowHcNoAuth',
  ] as const
  for (const k of flags) if (d[k] !== o[k]) c[k] = d[k]
  const texts = ['mux', 'user'] as const
  for (const k of texts) if (d[k].trim() !== o[k]) c[k] = d[k].trim()
  for (const k of REMOTE_NAMES) if (nameOf(d, k) !== o[k]) c[k] = nameOf(d, k)
  const lists = ['allowHosts', 'allowPaths', 'allowLocalUsers'] as const
  for (const k of lists) {
    const l = lines(d[k])
    if (!sameList(l, o[k])) c[k] = l
  }
  if (d.fresh) c.fresh = true
  return c
}

// The backends an OS can run, in the order Termote prefers them (osMuxes in
// server/cli_start.go; zellij has no Windows build)
export function muxChoices(goos: string): string[] {
  return goos === 'windows'
    ? ['hc', 'herdr', 'tmux']
    : ['hc', 'herdr', 'tmux', 'zellij']
}

// muxOptions are the backends Settings offers: those the machine runs
// (available, from the CLI) and the one in use, in muxChoices' order; every
// one the OS can run when the CLI predates the list
export function muxOptions(
  goos: string,
  available: string[] | undefined,
  current: string,
): string[] {
  const all = muxChoices(goos)
  if (!available) return all
  return all.filter((m) => m === current || available.includes(m))
}

// dirtyFields are the fields of the draft that differ from o, as typed:
// a port that is not a number yet counts as changed. A name counts when it
// is on and differs, or its switch does: typed beside a switch that is off, it
// changes nothing.
export function dirtyFields(o: StartOptions, d: Draft): Set<keyof Draft> {
  const base = draftOf(o, o)
  const out = new Set<keyof Draft>()
  for (const k of REMOTE_NAMES)
    if (d.on[k] !== base.on[k] || nameOf(d, k) !== o[k]) out.add(k)
  for (const k of Object.keys(base) as (keyof Draft)[]) {
    if (k === 'on' || NAMES.has(k)) continue
    const a = base[k]
    const b = d[k]
    const same =
      typeof a === 'string' && typeof b === 'string'
        ? LISTS.has(k)
          ? sameList(lines(a), lines(b))
          : a.trim() === b.trim()
        : a === b
    if (!same) out.add(k)
  }
  return out
}

const NAMES = new Set<keyof Draft>(REMOTE_NAMES)

const LISTS = new Set<keyof Draft>([
  'allowHosts',
  'allowPaths',
  'allowLocalUsers',
])

type Notice = { tone: 'status' | 'alert'; text: string } | null

// The new password the user types instead of a generated one: kept out of
// the draft, so it is never counted as a change of its own nor kept after
// Apply. The app passes it to Termote on its CLI's standard input
// (--password-stdin), never in the command line.
interface PasswordDraft {
  own: boolean
  value: string
  confirm: string
}

const NO_PASSWORD: PasswordDraft = { own: false, value: '', confirm: '' }

// The fewest characters of a password typed here (server/cli_start.go
// stdinPasswordMin, desktop/internal/core/start_options.go startPasswordMin)
export const PASSWORD_MIN = 8

// passwordProblem says why the typed password cannot be sent yet: fewer than
// PASSWORD_MIN characters, or the two fields differ; null when it can (or
// when a generated one is asked for)
export function passwordProblem(
  pw: PasswordDraft,
): 'short' | 'mismatch' | null {
  if (!pw.own) return null
  if ([...pw.value].length < PASSWORD_MIN) return 'short'
  if (pw.value !== pw.confirm) return 'mismatch'
  return null
}

function RevertButton({
  label,
  onClick,
  disabled,
}: {
  label: string
  onClick: () => void
  disabled: boolean
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className={ICON_BUTTON}
    >
      <RotateCcw size={14} aria-hidden="true" />
    </button>
  )
}

const ICON_BUTTON = `inline-flex size-7 shrink-0 items-center justify-center rounded-control text-fg-muted hover:bg-surface hover:text-fg disabled:opacity-50 pointer-coarse:size-touch ${FOCUS_RING}`

// One option: its name on the left, its control on the right (under it for a
// list), a dot while it differs from what Termote runs with, and a button that
// puts that one back. Its hint (desc) stays out of sight like a settings
// row's (RowHint); why it cannot change now (note) and a warning show always.
function Row({
  label,
  htmlFor,
  desc,
  note,
  warn,
  stack = false,
  wide = false,
  changed,
  revert,
  revertable = changed,
  disabled,
  children,
}: {
  label: string
  htmlFor?: string
  desc?: string
  note?: string
  warn?: string
  stack?: boolean
  // wide: a text field, the whole width once it wraps under its name
  wide?: boolean
  changed: boolean
  // Left out for a row that is never a change of its own
  revert?: { onClick: () => void; label: string }
  // Whether revert has something to put back, when that is not changed
  revertable?: boolean
  disabled: boolean
  children: ReactNode
}) {
  const title =
    'text-[15px] text-fg ui-terminal:font-label ui-terminal:text-[13px]'
  const revertButton = revertable && revert && (
    <RevertButton
      label={revert.label}
      onClick={revert.onClick}
      disabled={disabled}
    />
  )
  const hint = useRowHint({ hasHint: !!desc })
  const id = useId()
  const hintId = desc ? `${id}-hint` : undefined
  const control = (
    <RowHintId.Provider value={hintId}>
      {describeFields(children, hintId)}
    </RowHintId.Provider>
  )
  return (
    <div
      ref={hint.rowRef}
      {...hint.rowEvents}
      data-changed={changed || undefined}
      className={`flex px-4 py-2.5 ui-native:bg-surface-raised ${
        stack
          ? 'flex-col gap-2'
          : 'min-h-14 flex-wrap items-center gap-x-3 gap-y-2'
      }`}
    >
      <div
        className={`flex min-w-0 items-start gap-2 ${stack ? '' : 'flex-1 basis-40'}`}
      >
        <div className="min-w-0 flex-1">
          <div data-row-text="" className="flex items-center gap-1.5">
            {changed && (
              <span
                aria-hidden="true"
                className="size-1.5 shrink-0 rounded-full bg-accent"
              />
            )}
            {htmlFor ? (
              <label htmlFor={htmlFor} className={title}>
                {label}
              </label>
            ) : (
              <span className={title}>{label}</span>
            )}
          </div>
          {desc && hintId && (
            <RowHint
              id={hintId}
              mode={hint.mode}
              rowRef={hint.rowRef}
              onLeaveView={hint.close}
            >
              {desc}
            </RowHint>
          )}
          {note && <p className="m-0 text-[12px] text-fg-muted">{note}</p>}
          {warn && (
            <p role="note" className="m-0 text-[12px] text-danger">
              {warn}
            </p>
          )}
        </div>
        {stack && revertButton}
      </div>
      {stack ? (
        control
      ) : (
        <div
          className={`flex min-w-0 max-w-full items-center gap-2 ${wide ? 'w-full sm:w-auto' : ''}`}
        >
          {revertButton}
          {control}
        </div>
      )}
    </div>
  )
}

// Settings > Termote on this computer, its options (the desktop app only):
// the options the Termote the app reaches runs with, in titled cards. A
// change only marks its row (a dot, and a button that puts it back); a bar
// pinned to the bottom counts the changes and applies them all in one
// restart, since every option needs one. Apply first has Termote check the
// change, shows a refusal in that bar, then the app asks in a native dialog
// what the change lets in, and restarts Termote with it (back as before when
// it does not come up). A row Termote would refuse with the others is held,
// with the reason under it. Tailscale, Cloudflare and the client address
// header each have a switch beside their name: off, the name is only kept,
// never sent. Web access off turns them and the LAN off with it.
export function StartOptionsSection({
  onOpenUpdates,
  onApplied,
  reread = 0,
}: {
  onOpenUpdates?: () => void
  // Termote restarted with the new options
  onApplied?: () => void
  // Another number: the backend was changed elsewhere in Settings, read the
  // options again
  reread?: number
}) {
  const { t } = useT()
  const id = useId()
  const [state, setState] = useState<StartOptionsState | null>(null)
  const [error, setError] = useState<StartOptionsError | null>(null)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [working, setWorking] = useState(false)
  const [notice, setNotice] = useState<Notice>(null)
  const [pw, setPw] = useState<PasswordDraft>(NO_PASSWORD)
  const fresh = draft?.fresh ?? false
  // What this draft turned off with web access, until it is on again
  const [reach, setReach] = useState<Reach | null>(null)

  // Turning "Set a new password" off, by its switch, its revert button,
  // Reset or a reload after Apply, forgets the typed password
  useEffect(() => {
    if (!fresh) setPw(NO_PASSWORD)
  }, [fresh])

  // The options on screen, and the newest read: an older one that ends later
  // does not put the options from before a move back
  const shown = useRef<StartOptionsState | null>(null)
  const reads = useRef(0)

  const show = useCallback((s: StartOptionsState) => {
    shown.current = s
    setState(s)
    setDraft(draftOf(s.options, s.lastNames))
    setReach(null)
  }, [])

  const load = useCallback(async () => {
    const read = ++reads.current
    const r = await fetchStartOptions()
    if (read !== reads.current) return
    const was = shown.current
    if (r.kind === 'ok' && was) {
      shown.current = r.state
      setState(r.state)
      setDraft((d) => d && carryDraft(was, d, r.state))
      setError(null)
    } else if (r.kind === 'ok') {
      show(r.state)
      setError(null)
    } else {
      shown.current = null
      setState(null)
      setError(r)
    }
  }, [show])

  // biome-ignore lint/correctness/useExhaustiveDependencies: reread asks for it
  useEffect(() => {
    void load()
  }, [load, reread])

  const say = (e: StartOptionsError): Notice => ({
    tone: 'alert',
    text: startOptionsErrorText(e, t),
  })

  if (error?.kind === 'old') {
    return (
      <div className="flex flex-col gap-2 px-4 py-2.5 ui-native:bg-surface-raised">
        <p className="m-0 text-sm text-fg-muted">{t('settings.options.old')}</p>
        {onOpenUpdates && (
          <div>
            <Button size="sm" variant="secondary" onClick={onOpenUpdates}>
              {t('settings.options.openUpdates')}
            </Button>
          </div>
        )}
      </div>
    )
  }
  if (error) {
    return (
      <div className="px-4 py-2.5 ui-native:bg-surface-raised">
        <p role="alert" className="m-0 text-sm text-danger">
          {say(error)?.text}
        </p>
      </div>
    )
  }
  if (!state || !draft) return null

  const o = state.options
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    setDraft({ ...draft, [k]: v })
    setNotice(null)
  }
  const busy = working || state.busy !== ''
  const change = changeOf(o, draft)

  const apply = async (change: StartChange) => {
    setWorking(true)
    setNotice(null)
    const pv = await previewStartOptions(change)
    if (pv.kind !== 'ok') {
      setNotice(say(pv))
      setWorking(false)
      return
    }
    const res = await applyStartOptions(change)
    setWorking(false)
    switch (res.kind) {
      case 'cancelled':
        return
      case 'done':
        onApplied?.()
        // Set now: forgotten even when the options cannot be read again
        setPw(NO_PASSWORD)
        setNotice({
          tone: res.devicesSignedOut && !res.paired ? 'alert' : 'status',
          text: !res.devicesSignedOut
            ? t('settings.options.applied')
            : res.paired
              ? t('settings.options.appliedPaired')
              : t('settings.options.appliedNotPaired', {
                  code: res.pairError ?? '?',
                }),
        })
        break
      default:
        setNotice(say(res))
    }
    const read = ++reads.current
    const r = await fetchStartOptions()
    if (r.kind === 'ok' && read === reads.current) show(r.state)
  }

  const dirty = dirtyFields(o, draft)
  const base = draftOf(o, state.lastNames)
  const revertField = (k: keyof Draft) => () => set(k, base[k])
  const setWeb = (web: boolean) => {
    setReach(web ? null : { lan: draft.lan, on: draft.on })
    setDraft(withWeb(draft, web, reach))
    setNotice(null)
  }
  const rowProps = (k: keyof Draft, label: string) => ({
    label,
    changed: dirty.has(k),
    revert: {
      onClick: revertField(k),
      label: t('settings.options.revert', { label }),
    },
    disabled: busy,
  })
  // What Termote refuses together (server/cli_start.go, cloudflare.go):
  // the port off while anything reaches it from elsewhere (withWeb turns that
  // off), and sign-in off behind a Cloudflare Tunnel
  const noWeb = !draft.web
  const noAuthHeld = !draft.noAuth && draft.on.cloudflare
  const badName = REMOTE_NAMES.some((k) => nameProblem(o, draft, k) !== null)
  // The row of an option that takes a name: its field, and its switch
  const nameRow = (
    k: RemoteName,
    text: { label: string; sw: string; hint: string; invalid: string },
    note?: string,
  ) => {
    const held = noWeb || note !== undefined
    const problem = nameProblem(o, draft, k)
    const setName = (v: string, on: boolean) => {
      setDraft({ ...draft, [k]: v, on: { ...draft.on, [k]: on } })
      setNotice(null)
    }
    // While its switch is held, only the name goes back
    const on = held ? draft.on[k] : base.on[k]
    const input = `${id}-${k}`
    return (
      <Row
        {...rowProps(k, text.label)}
        wide
        htmlFor={input}
        desc={text.hint}
        note={note}
        warn={
          problem === 'empty'
            ? t('settings.options.nameEmpty')
            : problem === 'invalid'
              ? text.invalid
              : undefined
        }
        revert={{
          onClick: () => setName(base[k], on),
          label: t('settings.options.revert', { label: text.label }),
        }}
        revertable={draft.on[k] !== on || draft[k].trim() !== base[k]}
      >
        <input
          id={input}
          value={draft[k]}
          disabled={busy || held}
          aria-invalid={problem !== null || undefined}
          spellCheck={false}
          autoCapitalize="off"
          onChange={(e) => setName(e.target.value, draft.on[k])}
          className={`${FIELD} flex-1 sm:w-64 sm:flex-none`}
        />
        <Switch
          label={text.sw}
          checked={draft.on[k]}
          onChange={(v) => setName(draft[k], v)}
          disabled={busy || held}
        />
      </Row>
    )
  }
  const badPort = change === null
  // Sign-in off has no password to set: the typed one is not offered
  const ownPassword = draft.fresh && !draft.noAuth && pw.own
  const pwProblem = ownPassword ? passwordProblem(pw) : null
  const toSend =
    change && ownPassword ? { ...change, password: pw.value } : change

  return (
    <div className="flex flex-col gap-4 pt-4">
      <div className="flex flex-col gap-1 px-4">
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.options.intro')}
        </p>
        {o.warnings.map((w) => (
          <p key={w} className="m-0 text-[12px] text-fg-muted">
            {w}
          </p>
        ))}
      </div>
      <SettingsCard title={t('settings.options.access')}>
        <Row
          {...rowProps('port', t('settings.options.port'))}
          htmlFor={`${id}-port`}
          warn={badPort ? t('settings.options.badPort') : undefined}
        >
          <input
            id={`${id}-port`}
            inputMode="numeric"
            value={draft.port}
            disabled={busy}
            aria-invalid={badPort || undefined}
            onChange={(e) => set('port', e.target.value)}
            className={`${FIELD} w-28`}
          />
        </Row>
        <Row
          {...rowProps('web', t('settings.options.web'))}
          revert={{
            onClick: () => setWeb(base.web),
            label: t('settings.options.revert', {
              label: t('settings.options.web'),
            }),
          }}
          note={noWeb ? t('settings.options.webOff') : undefined}
        >
          <Switch
            label={t('settings.options.web')}
            checked={draft.web}
            onChange={setWeb}
            disabled={busy}
          />
        </Row>
        <Row
          {...rowProps('lan', t('settings.options.lan'))}
          revertable={dirty.has('lan') && !noWeb}
        >
          <Switch
            label={t('settings.options.lan')}
            checked={draft.lan}
            onChange={(v) => set('lan', v)}
            disabled={busy || noWeb}
          />
        </Row>
        {nameRow('tailscale', {
          label: t('settings.options.tailscale'),
          sw: t('settings.options.tailscaleOn'),
          hint: t('settings.options.tailscaleHint'),
          invalid: t('settings.options.badHost'),
        })}
        {nameRow(
          'cloudflare',
          {
            label: t('settings.options.cloudflare'),
            sw: t('settings.options.cloudflareOn'),
            hint: t('settings.options.cloudflareHint'),
            invalid: t('settings.options.badHost'),
          },
          draft.noAuth && !draft.on.cloudflare
            ? t('settings.options.cloudflareHeld')
            : undefined,
        )}
        {nameRow('proxyClientHeader', {
          label: t('settings.options.proxyHeader'),
          sw: t('settings.options.proxyHeaderOn'),
          hint: t('settings.options.proxyHeaderHint'),
          invalid: t('settings.options.badHeader'),
        })}
        <Row
          {...rowProps('noAuth', t('settings.options.noAuth'))}
          note={noAuthHeld ? t('settings.options.noAuthHeld') : undefined}
          warn={draft.noAuth ? t('settings.options.noAuthWarn') : undefined}
        >
          <Switch
            label={t('settings.options.noAuth')}
            checked={draft.noAuth}
            onChange={(v) => set('noAuth', v)}
            disabled={busy || noAuthHeld}
          />
        </Row>
      </SettingsCard>
      <SettingsCard title={t('settings.options.backend')}>
        <Row
          {...rowProps('mux', t('settings.options.mux'))}
          htmlFor={`${id}-mux`}
        >
          <select
            id={`${id}-mux`}
            value={draft.mux}
            disabled={busy}
            onChange={(e) => set('mux', e.target.value)}
            className={`${FIELD} w-40 max-w-full`}
          >
            {muxOptions(
              state.goos,
              state.options.availableMuxes,
              state.options.mux,
            ).map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        </Row>
        {draft.mux === 'herdr' && (
          <Row
            {...rowProps('allowHerdrNoAuth', t('settings.options.herdrNoAuth'))}
            warn={
              draft.noAuth && !draft.allowHerdrNoAuth
                ? t('settings.options.herdrNoAuthNeeded')
                : undefined
            }
          >
            <Switch
              label={t('settings.options.herdrNoAuth')}
              checked={draft.allowHerdrNoAuth}
              onChange={(v) => set('allowHerdrNoAuth', v)}
              disabled={busy}
            />
          </Row>
        )}
        {draft.mux === 'hc' && (
          <Row
            {...rowProps('allowHcNoAuth', t('settings.options.hcNoAuth'))}
            warn={
              draft.noAuth && !draft.allowHcNoAuth
                ? t('settings.options.hcNoAuthNeeded')
                : undefined
            }
          >
            <Switch
              label={t('settings.options.hcNoAuth')}
              checked={draft.allowHcNoAuth}
              onChange={(v) => set('allowHcNoAuth', v)}
              disabled={busy}
            />
          </Row>
        )}
      </SettingsCard>
      <SettingsCard title={t('settings.options.places')}>
        <Row
          {...rowProps('allowPaths', t('settings.options.paths'))}
          htmlFor={`${id}-paths`}
          desc={t('settings.options.onePerLine')}
          stack
        >
          <textarea
            id={`${id}-paths`}
            value={draft.allowPaths}
            disabled={busy}
            spellCheck={false}
            onChange={(e) => set('allowPaths', e.target.value)}
            className={AREA}
          />
        </Row>
        <Row
          {...rowProps('allowHosts', t('settings.options.hostsLabel'))}
          htmlFor={`${id}-hosts`}
          desc={t('settings.options.onePerLine')}
          stack
        >
          <textarea
            id={`${id}-hosts`}
            value={draft.allowHosts}
            disabled={busy}
            spellCheck={false}
            onChange={(e) => set('allowHosts', e.target.value)}
            className={AREA}
          />
        </Row>
      </SettingsCard>
      <SettingsCard title={t('settings.options.account')}>
        <Row
          {...rowProps('user', t('settings.options.user'))}
          wide
          htmlFor={`${id}-user`}
        >
          <input
            id={`${id}-user`}
            value={draft.user}
            disabled={busy}
            spellCheck={false}
            autoCapitalize="off"
            onChange={(e) => set('user', e.target.value)}
            className={`${FIELD} w-full sm:w-64`}
          />
        </Row>
        {state.goos !== 'darwin' && (
          <Row
            {...rowProps('allowLocalUsers', t('settings.options.localUsers'))}
            htmlFor={`${id}-lu`}
            desc={t('settings.options.localUsersHint')}
            stack
          >
            <textarea
              id={`${id}-lu`}
              value={draft.allowLocalUsers}
              disabled={busy}
              spellCheck={false}
              onChange={(e) => set('allowLocalUsers', e.target.value)}
              className={AREA}
            />
          </Row>
        )}
        <Row {...rowProps('fresh', t('settings.options.fresh'))}>
          <Switch
            label={t('settings.options.fresh')}
            checked={draft.fresh}
            onChange={(v) => set('fresh', v)}
            disabled={busy}
          />
        </Row>
        {draft.fresh && !draft.noAuth && (
          <Row
            label={t('settings.options.passwordMode')}
            desc={
              pw.own ? undefined : t('settings.options.passwordGeneratedHint')
            }
            changed={false}
            disabled={busy}
          >
            <SegmentedControl
              label={t('settings.options.passwordMode')}
              value={pw.own ? 'own' : 'generate'}
              disabled={busy}
              onChange={(v) => {
                // The mode already chosen keeps what was typed
                if ((v === 'own') === pw.own) return
                setPw({ ...NO_PASSWORD, own: v === 'own' })
                setNotice(null)
              }}
              options={[
                {
                  value: 'generate',
                  content: t('settings.options.passwordGenerate'),
                },
                { value: 'own', content: t('settings.options.passwordOwn') },
              ]}
            />
          </Row>
        )}
        {ownPassword && (
          <>
            <Row
              label={t('settings.options.password')}
              htmlFor={`${id}-pw`}
              wide
              note={t('settings.options.passwordShort', { min: PASSWORD_MIN })}
              changed={false}
              disabled={busy}
            >
              <input
                id={`${id}-pw`}
                type="password"
                autoComplete="new-password"
                value={pw.value}
                disabled={busy}
                aria-invalid={
                  (pw.value !== '' && pwProblem === 'short') || undefined
                }
                onChange={(e) => {
                  setPw({ ...pw, value: e.target.value })
                  setNotice(null)
                }}
                className={`${FIELD} w-full sm:w-64`}
              />
            </Row>
            <Row
              label={t('settings.options.passwordConfirm')}
              htmlFor={`${id}-pw2`}
              wide
              warn={
                pw.confirm !== '' && pwProblem === 'mismatch'
                  ? t('settings.options.passwordMismatch')
                  : undefined
              }
              changed={false}
              disabled={busy}
            >
              <input
                id={`${id}-pw2`}
                type="password"
                autoComplete="new-password"
                value={pw.confirm}
                disabled={busy}
                aria-invalid={
                  (pw.confirm !== '' && pwProblem === 'mismatch') || undefined
                }
                onChange={(e) => {
                  setPw({ ...pw, confirm: e.target.value })
                  setNotice(null)
                }}
                className={`${FIELD} w-full sm:w-64`}
              />
            </Row>
          </>
        )}
      </SettingsCard>
      {(dirty.size > 0 || working || notice) && (
        // Pinned to the bottom of the scrolled settings while the form shows,
        // so Apply is never a scroll away from the row just changed
        <div className="sticky bottom-3 z-10 mx-4 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-panel border border-border bg-surface-raised px-3 py-2.5 shadow-lg">
          <div className="min-w-0 flex-1 basis-48">
            {notice && (
              <p
                role={notice.tone}
                className={`m-0 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg'}`}
              >
                {notice.text}
              </p>
            )}
            {dirty.size > 0 && (
              <p className="m-0 text-[12px] text-fg-muted">
                {t('settings.options.pending', { count: dirty.size })}
              </p>
            )}
          </div>
          {dirty.size > 0 || working ? (
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="secondary"
                disabled={busy}
                onClick={() => {
                  setDraft(base)
                  setReach(null)
                  setNotice(null)
                }}
              >
                {t('settings.options.reset')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                disabled={busy || badPort || badName || pwProblem !== null}
                // No change to send while the port is not a number, a
                // switch that is on has no name to use, or the
                // typed password is short or differs from its copy (their
                // rows say so)
                onClick={
                  toSend && !badName ? () => void apply(toSend) : undefined
                }
              >
                {working
                  ? t('settings.server.working')
                  : t('settings.options.apply')}
              </Button>
            </div>
          ) : (
            <button
              type="button"
              aria-label={t('common.close')}
              title={t('common.close')}
              onClick={() => setNotice(null)}
              className={ICON_BUTTON}
            >
              <X size={16} aria-hidden="true" />
            </button>
          )}
        </div>
      )}
    </div>
  )
}
