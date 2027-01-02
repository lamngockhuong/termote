import { TriangleAlert } from 'lucide-react'
import { useEffect, useId, useState } from 'react'
import { useAlertWebhook } from '../hooks/use-alert-webhook'
import type {
  AlertWebhookEvents,
  AlertWebhookPreset,
  AlertWebhookView,
} from '../hooks/use-mux-api'
import { LANGUAGES } from '../i18n'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { formatAgo } from '../utils/format-ago'
import { CONTROL, SettingsRow } from './settings-row'
import { Button, FOCUS_RING } from './ui/button'
import { ConfirmDialog } from './ui/confirm-dialog'
import { SegmentedControl } from './ui/segmented-control'
import { Switch } from './ui/switch'

type Choice = AlertWebhookPreset | 'off'

const CHOICES: readonly Choice[] = [
  'off',
  'ntfy',
  'slack',
  'discord',
  'telegram',
  'json',
]

const URL_PLACEHOLDER: Record<
  Exclude<AlertWebhookPreset, 'telegram'>,
  string
> = {
  ntfy: 'https://ntfy.sh/<topic>',
  slack: 'https://hooks.slack.com/services/…',
  discord: 'https://discord.com/api/webhooks/…',
  json: 'https://example.com/hook',
}

const DONE_MODES = ['off', 'long', 'always'] as const

const JOB_SWITCHES: readonly {
  key: Exclude<keyof AlertWebhookEvents, 'blocked' | 'done'>
  title: MessageKey
}[] = [
  { key: 'jobReview', title: 'settings.alertWebhook.jobReview' },
  { key: 'jobCiFailed', title: 'settings.alertWebhook.jobCiFailed' },
  { key: 'jobMerged', title: 'settings.alertWebhook.jobMerged' },
  { key: 'jobPrReview', title: 'settings.alertWebhook.jobPrReview' },
  {
    key: 'jobDispatchFailed',
    title: 'settings.alertWebhook.jobDispatchFailed',
  },
  { key: 'scheduleMissed', title: 'settings.alertWebhook.scheduleMissed' },
]

// "Also send to": the outside destination the server sends its agent and
// job alerts to too. Choosing one always shows what goes there: the names
// of the machine, its workspaces, tabs and panes, in plain text. The secret
// is never shown back; an empty field keeps the saved one.
export function AlertWebhookSection() {
  const { t, locale } = useT()
  const hook = useAlertWebhook()
  const { view } = hook
  const [choice, setChoice] = useState<Choice>('off')
  const [url, setUrl] = useState('')
  const [token, setToken] = useState('')
  const [chatId, setChatId] = useState('')
  const [confirmOff, setConfirmOff] = useState(false)
  const [now, setNow] = useState(() => Date.now())
  const ids = { url: useId(), token: useId(), chat: useId(), warn: useId() }
  const lang = LANGUAGES[locale].webhookLang

  // The saved destination's kind, once read.
  const saved = view?.configured ? view.preset : undefined
  useEffect(() => {
    if (saved) setChoice(saved)
  }, [saved])
  useEffect(() => {
    if (hook.testResult) setNow(Date.now())
  }, [hook.testResult])

  if (hook.unavailable || !view) return null

  const pick = (next: Choice) => {
    if (next === 'off') {
      if (view.configured) setConfirmOff(true)
      else setChoice('off')
      return
    }
    setChoice(next)
    setUrl('')
    setToken('')
    setChatId('')
  }

  const preset = choice === 'off' ? null : choice
  const isSaved = !!preset && preset === saved
  const filled =
    preset === 'telegram'
      ? (token.trim() !== '' && chatId.trim() !== '') || isSaved
      : url.trim() !== '' || isSaved

  const save = async (preset: AlertWebhookPreset) => {
    const ok = await hook.save(
      preset === 'telegram'
        ? { preset, token: token.trim(), chatId: chatId.trim(), lang }
        : { preset, url: url.trim(), lang },
    )
    if (ok) {
      setUrl('')
      setToken('')
    }
  }

  // A switch saves at once: the destination stays as saved.
  // One save at a time: each sends every switch from the last answer, so a
  // second one sent before it would put back what the first changed.
  const change = (events: Partial<AlertWebhookEvents>, link?: boolean) => {
    if (!saved || hook.busy) return
    void hook.save({
      preset: saved,
      events: { ...view.events, ...events },
      link: link ?? view.link,
      lang,
    })
  }

  const presetLabel = (c: Choice) => t(`settings.alertWebhook.preset.${c}`)

  return (
    <>
      <SettingsRow
        title="settings.alertWebhook"
        desc={t('settings.alertWebhook.desc')}
        keywords="settings.alertWebhook.keywords"
      >
        <select
          aria-label={t('settings.alertWebhook')}
          value={choice}
          disabled={hook.busy}
          onChange={(e) => pick(e.target.value as Choice)}
          className={`px-2 ${CONTROL} ${FOCUS_RING}`}
        >
          {CHOICES.map((c) => (
            <option key={c} value={c}>
              {presetLabel(c)}
            </option>
          ))}
        </select>
      </SettingsRow>
      {preset && (
        <div className="flex flex-col gap-3 px-4 py-2.5 ui-native:bg-surface-raised">
          <div
            id={ids.warn}
            role="note"
            className="flex gap-2 rounded-control border border-warning/40 bg-warning/10 p-3 text-[13px] text-fg"
          >
            <TriangleAlert
              aria-hidden
              className="mt-0.5 size-4 shrink-0 text-warning"
            />
            <p className="m-0">{t('settings.alertWebhook.warning')}</p>
          </div>
          {preset === 'telegram' ? (
            <>
              <Field
                id={ids.token}
                label={t('settings.alertWebhook.token')}
                type="password"
                value={token}
                onChange={setToken}
                placeholder={isSaved ? t('settings.alertWebhook.keep') : ''}
              />
              <Field
                id={ids.chat}
                label={t('settings.alertWebhook.chatId')}
                value={chatId}
                onChange={setChatId}
                placeholder={
                  isSaved && view.chatId ? view.chatId : '-1001234567890'
                }
              />
            </>
          ) : (
            <Field
              id={ids.url}
              label={t('settings.alertWebhook.url')}
              type="url"
              value={url}
              onChange={setUrl}
              placeholder={URL_PLACEHOLDER[preset]}
              hint={
                preset === 'ntfy' ? t('settings.alertWebhook.ntfyHint') : ''
              }
            />
          )}
          {isSaved && view.target && (
            <p className="m-0 text-[12px] text-fg-muted">
              {t('settings.alertWebhook.saved', { target: view.target })}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="primary"
              size="sm"
              disabled={hook.busy || !filled}
              onClick={() => void save(preset)}
            >
              {t('settings.alertWebhook.save')}
            </Button>
            <Button
              size="sm"
              disabled={!isSaved || hook.testResult === 'sending'}
              onClick={() => void hook.test()}
            >
              {t('settings.alertWebhook.test')}
            </Button>
            {isSaved && <TestResult result={hook.testResult} />}
          </div>
          {hook.error && (
            <p role="alert" className="m-0 text-[13px] text-danger">
              {hook.error}
            </p>
          )}
          {isSaved && <LastFailure view={view} now={now} />}
          {isSaved && view.link && !view.reachableLink && (
            <p className="m-0 text-[12px] text-fg-muted">
              {t(
                view.hasLink === false
                  ? 'settings.alertWebhook.noLink'
                  : 'settings.alertWebhook.unreachable',
              )}
            </p>
          )}
        </div>
      )}
      {saved && preset === saved && (
        <>
          <SettingsRow title="settings.alertWebhook.blocked">
            <Switch
              label={t('settings.alertWebhook.blocked')}
              checked={view.events.blocked}
              disabled={hook.busy}
              onChange={(v) => change({ blocked: v })}
            />
          </SettingsRow>
          <SettingsRow title="settings.alertWebhook.done" layout="stack">
            <SegmentedControl
              label={t('settings.alertWebhook.done')}
              options={DONE_MODES.map((value) => ({
                value,
                content: t(`settings.notifyDone.${value}`),
              }))}
              value={view.events.done}
              onChange={(v) => change({ done: v })}
              className="self-start"
            />
          </SettingsRow>
          {JOB_SWITCHES.map(({ key, title }) => (
            <SettingsRow key={key} title={title}>
              <Switch
                label={t(title)}
                checked={view.events[key]}
                disabled={hook.busy}
                onChange={(v) => change({ [key]: v })}
              />
            </SettingsRow>
          ))}
          <SettingsRow title="settings.alertWebhook.link">
            <Switch
              label={t('settings.alertWebhook.link')}
              checked={view.link}
              disabled={hook.busy}
              onChange={(v) => change({}, v)}
            />
          </SettingsRow>
        </>
      )}
      <ConfirmDialog
        isOpen={confirmOff}
        title={t('settings.alertWebhook.offTitle')}
        confirmLabel={t('settings.alertWebhook.offConfirm')}
        destructive
        onConfirm={async () => {
          setConfirmOff(false)
          if (await hook.remove()) setChoice('off')
        }}
        onCancel={() => setConfirmOff(false)}
      >
        {t('settings.alertWebhook.offBody', {
          preset: saved ? presetLabel(saved) : '',
        })}
      </ConfirmDialog>
    </>
  )
}

function Field({
  id,
  label,
  value,
  onChange,
  type = 'text',
  placeholder,
  hint,
}: {
  id: string
  label: string
  value: string
  onChange: (v: string) => void
  type?: 'text' | 'url' | 'password'
  placeholder?: string
  hint?: string
}) {
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-[13px] text-fg">
        {label}
      </label>
      <input
        id={id}
        type={type}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        autoComplete="off"
        spellCheck={false}
        className={`w-full px-2 ${CONTROL} ${FOCUS_RING}`}
      />
      {hint && <p className="m-0 text-[12px] text-fg-muted">{hint}</p>}
    </div>
  )
}

function TestResult({
  result,
}: {
  result: ReturnType<typeof useAlertWebhook>['testResult']
}) {
  const { t } = useT()
  if (!result || result === 'sending') return null
  if (result === 'sent')
    return (
      <span role="status" className="text-[13px] text-fg-muted">
        {t('settings.alertWebhook.sent')}
      </span>
    )
  return (
    <span role="alert" className="text-[13px] text-danger">
      {result.error}
    </span>
  )
}

// The last send that failed, when it came after the last that went through.
function LastFailure({ view, now }: { view: AlertWebhookView; now: number }) {
  const { t } = useT()
  if (!view.lastError || !view.lastFailureAt) return null
  const failed = Date.parse(view.lastFailureAt)
  const ok = view.lastSuccessAt ? Date.parse(view.lastSuccessAt) : 0
  if (!Number.isFinite(failed) || ok > failed) return null
  return (
    <p className="m-0 text-[12px] text-danger">
      {t('settings.alertWebhook.lastError', {
        error: view.lastError,
        ago: formatAgo(Math.max(0, now - failed), t),
      })}
    </p>
  )
}
