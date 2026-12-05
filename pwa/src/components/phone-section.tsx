import { Check, Copy } from 'lucide-react'
import {
  type ReactNode,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import type { Translate } from '../i18n/translate'
import { writeClipboard } from '../utils/copy-text'
import {
  fetchPhoneAddresses,
  PHONE_EXPIRES,
  type PhoneAddress,
  type PhoneAddresses,
  type PhoneCode,
  type PhoneError,
  type PhoneExpires,
  type PhoneRole,
  pairPhone,
  showPassword,
} from '../utils/desktop-phone'
import { applyStartOptions } from '../utils/desktop-start-options'
import {
  formatLeft,
  validityNote,
  validityOptionLabel,
} from './pair-device-sheet'
import { Button, FOCUS_RING } from './ui/button'
import { SegmentedControl } from './ui/segmented-control'

// Microsoft's page on WSL's mirrored networking mode
export const WSL_MIRRORED_URL =
  'https://learn.microsoft.com/windows/wsl/networking#mirrored-mode-networking'

const MAX_NAME_BYTES = 64

const FIELD = `h-9 rounded-control border border-border bg-bg px-2 text-[13px] text-fg pointer-coarse:h-touch ${FOCUS_RING}`

const DAY = 86400

// Each lifetime in seconds, for the pair sheet's labels; null: no limit
const EXPIRES_SECS: Record<PhoneExpires, number | null> = {
  '1d': DAY,
  '7d': 7 * DAY,
  '30d': 30 * DAY,
  '90d': 90 * DAY,
  never: null,
}

// The app's refusals the page words itself
const PROBLEM: Record<string, MessageKey> = {
  not_full: 'settings.phone.error.not_full',
  signed_out: 'settings.phone.error.signed_out',
  signin_off: 'settings.phone.error.signin_off',
  busy: 'settings.phone.error.busy',
  limit: 'settings.phone.error.limit',
  container: 'settings.phone.error.container',
  no_password: 'settings.phone.error.no_password',
  old: 'settings.phone.error.old',
  too_many_codes: 'settings.pair.tooManyCodes',
}

// "Your network · wlan0", "Tailscale", ...
export function addressLabel(
  a: PhoneAddress,
  t: Translate<MessageKey>,
): string {
  switch (a.kind) {
    case 'tailscale':
      return t('settings.phone.kind.tailscale')
    case 'cloudflare':
      return t('settings.phone.kind.cloudflare')
    case 'tailnet':
      return a.iface
        ? t('settings.phone.kind.tailnetOn', { iface: a.iface })
        : t('settings.phone.kind.tailnet')
    default:
      return a.iface
        ? t('settings.phone.kind.lanOn', { iface: a.iface })
        : t('settings.phone.kind.lan')
  }
}

// What a refusal of the app means, in the page's words
export function phoneProblem(e: PhoneError, t: Translate<MessageKey>): string {
  if (e.kind === 'failed') {
    return e.message
      ? t('settings.server.failed', { message: e.message })
      : t('settings.server.failedPlain')
  }
  const key = Object.hasOwn(PROBLEM, e.code) ? PROBLEM[e.code] : undefined
  return key ? t(key) : e.message || t('settings.server.failedPlain')
}

type Notice = { tone: 'status' | 'alert'; text: string } | null

export function CopyButton({ text, label }: { text: string; label: string }) {
  const { t } = useT()
  const [copied, setCopied] = useState(false)
  return (
    <Button
      size="sm"
      onClick={async () => {
        try {
          await writeClipboard(text)
          setCopied(true)
        } catch {
          // No clipboard: the text stays selectable.
        }
      }}
    >
      {copied ? (
        <Check size={14} aria-hidden="true" />
      ) : (
        <Copy size={14} aria-hidden="true" />
      )}
      {copied ? t('settings.copied') : label}
    </Button>
  )
}

// The code made, its QR code and link, counting down until it expires
function CodeView({ code, onNew }: { code: PhoneCode; onNew: () => void }) {
  const { t } = useT()
  const [deadline] = useState(() => Date.now() + code.expiresIn * 1000)
  const [now, setNow] = useState(() => Date.now())
  const expired = !(now < deadline)
  useEffect(() => {
    if (expired) return
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [expired])
  if (expired) {
    return (
      <div className="flex flex-col items-start gap-2">
        <p role="alert" className="m-0 text-sm text-danger">
          {t('settings.pair.expired')}
        </p>
        <Button size="sm" variant="primary" onClick={onNew}>
          {t('settings.pair.newCode')}
        </Button>
      </div>
    )
  }
  return (
    <div className="flex flex-col items-center gap-2 text-center">
      <p className="m-0 text-sm text-fg-muted">{t('settings.phone.scan')}</p>
      {code.qr && (
        <img
          src={code.qr}
          alt={t('settings.pair.qr')}
          width={192}
          height={192}
          className="size-48 rounded-control bg-white p-2 [image-rendering:pixelated]"
        />
      )}
      <output
        aria-label={t('settings.pair.code')}
        className="font-term text-xl font-semibold tracking-widest text-fg"
      >
        {code.code}
      </output>
      <p className="m-0 text-sm text-fg-muted" aria-live="off">
        {t('settings.pair.expires', { left: formatLeft(deadline - now) })}
      </p>
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.pair.validFor', { note: validityNote(code.validFor, t) })}
      </p>
      <p className="m-0 w-full break-all font-term text-xs text-fg-subtle select-all">
        {code.url}
      </p>
      <div className="flex flex-wrap justify-center gap-2">
        <CopyButton text={code.url} label={t('settings.pair.copyLink')} />
        <Button size="sm" onClick={onNew}>
          {t('settings.pair.newCode')}
        </Button>
      </div>
    </div>
  )
}

// Settings > Open on your phone (the desktop app only): the addresses a phone
// reaches this Termote at, a QR code that pairs the phone (the app asks in a
// native dialog first) or opens the address alone, and the password behind a
// button of its own (asked too). With no address, it offers to turn on LAN
// access, through the start options' own dialog.
export function PhoneSection() {
  const { t } = useT()
  const id = useId()
  const [list, setList] = useState<PhoneAddresses | null>(null)
  const [error, setError] = useState<PhoneError | null>(null)
  const [address, setAddress] = useState(0)
  const [role, setRole] = useState<PhoneRole>('full')
  const [expires, setExpires] = useState<PhoneExpires>('30d')
  const [name, setName] = useState('')
  const [plain, setPlain] = useState(false)
  const [code, setCode] = useState<PhoneCode | null>(null)
  const [working, setWorking] = useState(false)
  const [notice, setNotice] = useState<Notice>(null)
  const [password, setPassword] = useState<{
    user: string
    password: string
  } | null>(null)
  // A reply after the section closed shows nothing
  const closed = useRef(false)
  useEffect(
    () => () => {
      closed.current = true
    },
    [],
  )

  const load = useCallback(async () => {
    const r = await fetchPhoneAddresses()
    if (closed.current) return
    if (r.kind === 'ok') {
      setList(r.addresses)
      setError(null)
      // A list read again may differ: start from its first address
      setAddress(0)
      setCode(null)
    } else {
      setList(null)
      setError(r)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const turnOnLAN = async () => {
    setWorking(true)
    setNotice(null)
    const r = await applyStartOptions({ lan: true, web: true })
    if (closed.current) return
    setWorking(false)
    if (r.kind === 'cancelled') return
    if (r.kind === 'done') {
      setNotice({ tone: 'status', text: t('settings.phone.lanOn') })
      await load()
      return
    }
    setNotice({
      tone: 'alert',
      text:
        r.kind === 'busy'
          ? t('settings.server.busy')
          : r.kind === 'old'
            ? t('settings.options.old')
            : 'message' in r && r.message
              ? r.message
              : t('settings.server.failedPlain'),
    })
  }

  const makeCode = async () => {
    const trimmed = name.trim()
    if (new TextEncoder().encode(trimmed).length > MAX_NAME_BYTES) {
      setNotice({
        tone: 'alert',
        text: t('settings.pair.nameTooLong', { max: MAX_NAME_BYTES }),
      })
      return
    }
    setWorking(true)
    setNotice(null)
    const r = await pairPhone({ address, role, name: trimmed, expires })
    if (closed.current) return
    setWorking(false)
    if (r.kind === 'ok') setCode(r.code)
    else if (r.kind !== 'cancelled')
      setNotice({ tone: 'alert', text: phoneProblem(r, t) })
  }

  const reveal = async () => {
    setWorking(true)
    setNotice(null)
    const r = await showPassword()
    if (closed.current) return
    setWorking(false)
    if (r.kind === 'ok') setPassword({ user: r.user, password: r.password })
    else if (r.kind !== 'cancelled')
      setNotice({ tone: 'alert', text: phoneProblem(r, t) })
  }

  const noticeView = notice && (
    <p
      role={notice.tone}
      className={`m-0 text-sm ${notice.tone === 'alert' ? 'text-danger' : 'text-fg-muted'}`}
    >
      {notice.text}
    </p>
  )

  const shell = (children: ReactNode) => (
    <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
      <p className="m-0 text-[12px] text-fg-muted">
        {t('settings.phone.intro')}
      </p>
      {children}
      {noticeView}
    </div>
  )

  if (error) {
    return shell(
      <p role="alert" className="m-0 text-sm text-danger">
        {phoneProblem(error, t)}
      </p>,
    )
  }
  if (!list) return null
  if (!list.running) {
    return shell(
      <p className="m-0 text-sm text-fg-muted">
        {t('settings.phone.notRunning')}
      </p>,
    )
  }

  const addrs = list.addresses
  if (addrs.length === 0) {
    return shell(
      <>
        <p className="m-0 text-sm text-fg">
          {list.wslNat
            ? t('settings.phone.wslNat')
            : t('settings.phone.noAddress')}
        </p>
        {list.wslNat ? (
          <a
            href={WSL_MIRRORED_URL}
            target="_blank"
            rel="noreferrer"
            className="text-sm text-accent underline"
          >
            {t('settings.phone.wslNatLink')}
          </a>
        ) : (
          !list.lan && (
            <div>
              <Button
                size="sm"
                variant="primary"
                disabled={working}
                onClick={turnOnLAN}
              >
                {t('settings.phone.turnOnLAN')}
              </Button>
            </div>
          )
        )}
        {list.hidden > 0 && !list.wslNat && (
          <p className="m-0 text-[12px] text-fg-muted">
            {t('settings.phone.hidden', { count: list.hidden })}
          </p>
        )}
      </>,
    )
  }

  const chosen = addrs[Math.min(address, addrs.length - 1)]
  return shell(
    <>
      <div className="flex min-w-0 flex-col gap-1">
        <label htmlFor={`${id}-address`} className="text-sm text-fg">
          {t('settings.phone.address')}
        </label>
        <select
          id={`${id}-address`}
          value={address}
          disabled={working}
          onChange={(e) => {
            setAddress(Number(e.target.value))
            setCode(null)
          }}
          className={`${FIELD} min-w-0`}
        >
          {addrs.map((a, i) => (
            <option key={a.url} value={i}>
              {addressLabel(a, t)} · {a.url}
            </option>
          ))}
        </select>
        {list.wslNat && (
          <p className="m-0 text-[12px] text-fg-muted">
            {t('settings.phone.wslNatSome')}
          </p>
        )}
        {list.hidden > 0 && !list.wslNat && (
          <p className="m-0 text-[12px] text-fg-muted">
            {t('settings.phone.hidden', { count: list.hidden })}
          </p>
        )}
        {chosen.kind === 'lan' && (
          <p className="m-0 text-[12px] text-fg-muted">
            {t('settings.phone.firewall')}
          </p>
        )}
      </div>

      {list.auth ? (
        <SegmentedControl
          label={t('settings.phone.how')}
          options={[
            { value: 'pair', content: t('settings.phone.howPair') },
            { value: 'plain', content: t('settings.phone.howPlain') },
          ]}
          value={plain ? 'plain' : 'pair'}
          onChange={(v) => setPlain(v === 'plain')}
          className="self-start"
        />
      ) : (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('settings.phone.noAuth')}
        </p>
      )}

      {plain || !list.auth ? (
        <div className="flex flex-col items-center gap-2 text-center">
          {chosen.qr && (
            <img
              src={chosen.qr}
              alt={t('settings.phone.plainQr')}
              width={192}
              height={192}
              className="size-48 rounded-control bg-white p-2 [image-rendering:pixelated]"
            />
          )}
          <p className="m-0 w-full break-all font-term text-xs text-fg-subtle select-all">
            {chosen.url}
          </p>
          <CopyButton text={chosen.url} label={t('settings.pair.copyLink')} />
          {list.auth && (
            <p className="m-0 text-[12px] text-fg-muted">
              {t('settings.phone.plainHint')}
            </p>
          )}
        </div>
      ) : code ? (
        <CodeView code={code} onNew={() => setCode(null)} />
      ) : (
        <div className="flex flex-col gap-2">
          <span className="text-sm text-fg">{t('settings.pair.role')}</span>
          <SegmentedControl
            label={t('settings.pair.role')}
            options={[
              { value: 'full', content: t('settings.devices.full') },
              { value: 'view', content: t('settings.devices.viewOnly') },
            ]}
            value={role}
            onChange={setRole}
            className="self-start"
          />
          <p
            className={`m-0 text-[12px] ${role === 'full' ? 'text-warning' : 'text-fg-muted'}`}
          >
            {t(
              role === 'full'
                ? 'settings.phone.fullWarn'
                : 'settings.pair.viewHint',
            )}
          </p>
          <label htmlFor={`${id}-expires`} className="text-sm text-fg">
            {t('settings.pair.validity')}
          </label>
          <select
            id={`${id}-expires`}
            value={expires}
            disabled={working}
            onChange={(e) => setExpires(e.target.value as PhoneExpires)}
            className={`${FIELD} self-start`}
          >
            {PHONE_EXPIRES.map((e) => (
              <option key={e} value={e}>
                {validityOptionLabel(EXPIRES_SECS[e], t)}
              </option>
            ))}
          </select>
          <label htmlFor={`${id}-name`} className="text-sm text-fg">
            {t('settings.pair.name')}
          </label>
          <input
            id={`${id}-name`}
            type="text"
            value={name}
            placeholder={t('settings.phone.namePlaceholder')}
            maxLength={MAX_NAME_BYTES}
            autoComplete="off"
            disabled={working}
            onChange={(e) => setName(e.target.value)}
            className={`${FIELD} w-full min-w-0 px-2.5 text-sm outline-none placeholder:text-fg-subtle`}
          />
          <div>
            <Button
              size="sm"
              variant="primary"
              disabled={working}
              onClick={makeCode}
            >
              {t('settings.phone.make')}
            </Button>
          </div>
        </div>
      )}

      {list.auth && (
        <div className="flex flex-col gap-1.5 border-t border-border pt-3">
          <span className="text-sm text-fg">
            {t('settings.phone.password')}
          </span>
          <p className="m-0 text-[12px] text-fg-muted">
            {t('settings.phone.passwordHint')}
          </p>
          {password ? (
            <div className="flex flex-col gap-1">
              <p className="m-0 text-sm text-fg">
                {t('settings.phone.user')}{' '}
                <code className="select-all">{password.user}</code>
              </p>
              <p className="m-0 text-sm text-fg">
                {t('settings.phone.passwordLabel')}{' '}
                <code className="select-all">{password.password}</code>
              </p>
              <div>
                <Button size="sm" onClick={() => setPassword(null)}>
                  {t('settings.phone.hide')}
                </Button>
              </div>
            </div>
          ) : (
            <div>
              <Button size="sm" disabled={working} onClick={reveal}>
                {t('settings.phone.show')}
              </Button>
            </div>
          )}
        </div>
      )}
    </>,
  )
}
