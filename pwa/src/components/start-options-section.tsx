import { type ReactNode, useCallback, useEffect, useId, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import {
  applyStartOptions,
  fetchStartOptions,
  previewStartOptions,
  type StartChange,
  type StartOptions,
  type StartOptionsError,
  type StartOptionsState,
} from '../utils/desktop-start-options'
import { Button } from './ui/button'
import { Switch } from './ui/switch'

const FIELD =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60 pointer-coarse:h-touch'
const AREA =
  'min-h-16 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 py-1.5 font-term text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-60'

// The form's values: the options as text where the user types them
interface Draft {
  port: string
  web: boolean
  lan: boolean
  noAuth: boolean
  mux: string
  tailscale: string
  cloudflare: string
  proxyClientHeader: string
  allowHerdrNoAuth: boolean
  allowHcNoAuth: boolean
  user: string
  allowHosts: string
  allowPaths: string
  allowLocalUsers: string
  fresh: boolean
}

function draftOf(o: StartOptions): Draft {
  return {
    port: String(o.port),
    web: o.web,
    lan: o.lan,
    noAuth: o.noAuth,
    mux: o.mux,
    tailscale: o.tailscale,
    cloudflare: o.cloudflare,
    proxyClientHeader: o.proxyClientHeader,
    allowHerdrNoAuth: o.allowHerdrNoAuth,
    allowHcNoAuth: o.allowHcNoAuth,
    user: o.user,
    allowHosts: o.allowHosts.join('\n'),
    allowPaths: o.allowPaths.join('\n'),
    allowLocalUsers: o.allowLocalUsers.join('\n'),
    fresh: false,
  }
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
  const texts = [
    'mux',
    'tailscale',
    'cloudflare',
    'proxyClientHeader',
    'user',
  ] as const
  for (const k of texts) if (d[k].trim() !== o[k]) c[k] = d[k].trim()
  const lists = ['allowHosts', 'allowPaths', 'allowLocalUsers'] as const
  for (const k of lists) {
    const l = lines(d[k])
    if (!sameList(l, o[k])) c[k] = l
  }
  if (d.fresh) c.fresh = true
  return c
}

// The backends an OS can run (zellij has no Windows build)
export function muxChoices(goos: string): string[] {
  return goos === 'windows'
    ? ['tmux', 'herdr', 'hc']
    : ['tmux', 'herdr', 'zellij', 'hc']
}

type Notice = { tone: 'status' | 'alert'; text: string } | null

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
      <legend className="mb-1 p-0 text-[13px] font-medium text-fg">
        {title}
      </legend>
      {children}
    </fieldset>
  )
}

function SwitchRow({
  label,
  checked,
  onChange,
  disabled,
}: {
  label: string
  checked: boolean
  onChange: (v: boolean) => void
  disabled: boolean
}) {
  return (
    <div className="flex items-center justify-between gap-3">
      <span className="text-sm text-fg">{label}</span>
      <Switch
        label={label}
        checked={checked}
        onChange={onChange}
        disabled={disabled}
      />
    </div>
  )
}

function TextRow({
  id,
  label,
  hint,
  children,
}: {
  id: string
  label: string
  hint?: string
  children: ReactNode
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={id} className="text-sm text-fg">
        {label}
      </label>
      {children}
      {hint && <p className="m-0 text-[12px] text-fg-muted">{hint}</p>}
    </div>
  )
}

// Settings > Termote on this computer, its options (the desktop app only):
// the options the Termote the app reaches runs with, and a form that changes
// them. Apply first has Termote check the change, shows a refusal under the
// form, then the app asks in a native dialog what the change lets in, and
// restarts Termote with it (back as before when it does not come up).
export function StartOptionsSection({
  onOpenUpdates,
}: {
  onOpenUpdates?: () => void
}) {
  const { t } = useT()
  const id = useId()
  const [state, setState] = useState<StartOptionsState | null>(null)
  const [error, setError] = useState<StartOptionsError | null>(null)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [working, setWorking] = useState(false)
  const [notice, setNotice] = useState<Notice>(null)

  const load = useCallback(async () => {
    const r = await fetchStartOptions()
    if (r.kind === 'ok') {
      setState(r.state)
      setDraft(draftOf(r.state.options))
      setError(null)
    } else {
      setState(null)
      setError(r)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const say = (e: StartOptionsError): Notice => {
    switch (e.kind) {
      case 'busy':
        return { tone: 'alert', text: t('settings.server.busy') }
      case 'old':
        return { tone: 'alert', text: t('settings.options.old') }
      case 'refused':
      case 'bad':
        return { tone: 'alert', text: e.message }
      case 'failed':
        return {
          tone: 'alert',
          text: e.message
            ? t('settings.server.failed', { message: e.message })
            : t('settings.server.failedPlain'),
        }
    }
  }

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
  const nothing = change !== null && Object.keys(change).length === 0

  const apply = async () => {
    if (!change) {
      setNotice({ tone: 'alert', text: t('settings.options.badPort') })
      return
    }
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
    const r = await fetchStartOptions()
    if (r.kind === 'ok') {
      setState(r.state)
      setDraft(draftOf(r.state.options))
    }
  }

  return (
    <div className="flex flex-col gap-4 px-4 py-2.5 ui-native:bg-surface-raised">
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.options.intro')}
      </p>
      <Group title={t('settings.options.access')}>
        <TextRow id={`${id}-port`} label={t('settings.options.port')}>
          <input
            id={`${id}-port`}
            inputMode="numeric"
            value={draft.port}
            disabled={busy}
            onChange={(e) => set('port', e.target.value)}
            className={`${FIELD} max-w-32`}
          />
        </TextRow>
        <SwitchRow
          label={t('settings.options.web')}
          checked={draft.web}
          onChange={(v) => set('web', v)}
          disabled={busy}
        />
        <SwitchRow
          label={t('settings.options.lan')}
          checked={draft.lan}
          onChange={(v) => set('lan', v)}
          disabled={busy}
        />
        <TextRow
          id={`${id}-ts`}
          label={t('settings.options.tailscale')}
          hint={t('settings.options.tailscaleHint')}
        >
          <input
            id={`${id}-ts`}
            value={draft.tailscale}
            disabled={busy}
            spellCheck={false}
            autoCapitalize="off"
            onChange={(e) => set('tailscale', e.target.value)}
            className={FIELD}
          />
        </TextRow>
        <TextRow
          id={`${id}-cf`}
          label={t('settings.options.cloudflare')}
          hint={t('settings.options.cloudflareHint')}
        >
          <input
            id={`${id}-cf`}
            value={draft.cloudflare}
            disabled={busy}
            spellCheck={false}
            autoCapitalize="off"
            onChange={(e) => set('cloudflare', e.target.value)}
            className={FIELD}
          />
        </TextRow>
        <TextRow
          id={`${id}-ph`}
          label={t('settings.options.proxyHeader')}
          hint={t('settings.options.proxyHeaderHint')}
        >
          <input
            id={`${id}-ph`}
            value={draft.proxyClientHeader}
            disabled={busy}
            spellCheck={false}
            autoCapitalize="off"
            onChange={(e) => set('proxyClientHeader', e.target.value)}
            className={FIELD}
          />
        </TextRow>
        <SwitchRow
          label={t('settings.options.noAuth')}
          checked={draft.noAuth}
          onChange={(v) => set('noAuth', v)}
          disabled={busy}
        />
        {draft.noAuth && (
          <p role="note" className="m-0 text-[12px] text-danger">
            {t('settings.options.noAuthWarn')}
          </p>
        )}
      </Group>
      <Group title={t('settings.options.backend')}>
        <TextRow id={`${id}-mux`} label={t('settings.options.mux')}>
          <select
            id={`${id}-mux`}
            value={draft.mux}
            disabled={busy}
            onChange={(e) => set('mux', e.target.value)}
            className={`${FIELD} max-w-48`}
          >
            {muxChoices(state.goos).map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        </TextRow>
        {draft.mux === 'herdr' && (
          <SwitchRow
            label={t('settings.options.herdrNoAuth')}
            checked={draft.allowHerdrNoAuth}
            onChange={(v) => set('allowHerdrNoAuth', v)}
            disabled={busy}
          />
        )}
        {draft.mux === 'hc' && (
          <SwitchRow
            label={t('settings.options.hcNoAuth')}
            checked={draft.allowHcNoAuth}
            onChange={(v) => set('allowHcNoAuth', v)}
            disabled={busy}
          />
        )}
      </Group>
      <Group title={t('settings.options.places')}>
        <TextRow
          id={`${id}-paths`}
          label={t('settings.options.paths')}
          hint={t('settings.options.onePerLine')}
        >
          <textarea
            id={`${id}-paths`}
            value={draft.allowPaths}
            disabled={busy}
            spellCheck={false}
            onChange={(e) => set('allowPaths', e.target.value)}
            className={AREA}
          />
        </TextRow>
      </Group>
      <Group title={t('settings.options.hosts')}>
        <TextRow
          id={`${id}-hosts`}
          label={t('settings.options.hostsLabel')}
          hint={t('settings.options.onePerLine')}
        >
          <textarea
            id={`${id}-hosts`}
            value={draft.allowHosts}
            disabled={busy}
            spellCheck={false}
            onChange={(e) => set('allowHosts', e.target.value)}
            className={AREA}
          />
        </TextRow>
      </Group>
      <Group title={t('settings.options.account')}>
        <TextRow id={`${id}-user`} label={t('settings.options.user')}>
          <input
            id={`${id}-user`}
            value={draft.user}
            disabled={busy}
            spellCheck={false}
            autoCapitalize="off"
            onChange={(e) => set('user', e.target.value)}
            className={`${FIELD} max-w-60`}
          />
        </TextRow>
        {state.goos !== 'darwin' && (
          <TextRow
            id={`${id}-lu`}
            label={t('settings.options.localUsers')}
            hint={t('settings.options.localUsersHint')}
          >
            <textarea
              id={`${id}-lu`}
              value={draft.allowLocalUsers}
              disabled={busy}
              spellCheck={false}
              onChange={(e) => set('allowLocalUsers', e.target.value)}
              className={AREA}
            />
          </TextRow>
        )}
        <SwitchRow
          label={t('settings.options.fresh')}
          checked={draft.fresh}
          onChange={(v) => set('fresh', v)}
          disabled={busy}
        />
      </Group>
      {o.warnings.map((w) => (
        <p key={w} className="m-0 text-[12px] text-fg-muted">
          {w}
        </p>
      ))}
      {notice && (
        <p
          role={notice.tone}
          className={`m-0 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg-muted'}`}
        >
          {notice.text}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="primary"
          disabled={busy || nothing}
          onClick={() => void apply()}
        >
          {working ? t('settings.server.working') : t('settings.options.apply')}
        </Button>
        <Button
          size="sm"
          variant="secondary"
          disabled={busy || nothing}
          onClick={() => {
            setDraft(draftOf(o))
            setNotice(null)
          }}
        >
          {t('settings.options.reset')}
        </Button>
      </div>
    </div>
  )
}
