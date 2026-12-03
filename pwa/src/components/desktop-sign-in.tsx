import { type FormEvent, useId, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import {
  desktopSignIn,
  PAIR_COMMAND,
  type SignInError,
  signInNext,
} from '../utils/desktop-signin'
import { Button } from './ui/button'

const INPUT =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent pointer-coarse:h-touch'

// The desktop app's sign-in screen, at /login and /pair (utils/desktop-signin.ts):
// a pairing code from the target, or the password.
export function DesktopSignIn({
  go = (url: string) => window.location.assign(url),
}: {
  // Opens the app once signed in
  go?: (url: string) => void
}) {
  const { t } = useT()
  const [password, setPassword] = useState(false)
  const [code, setCode] = useState('')
  const [username, setUsername] = useState('admin')
  const [secret, setSecret] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<SignInError | null>(null)
  const errorId = useId()
  const codeId = useId()
  const userId = useId()
  const passId = useId()

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    const req = password
      ? { username: username.trim(), password: secret }
      : { code: code.trim() }
    if ('code' in req ? !req.code : !req.username || !req.password) return
    setBusy(true)
    setError(null)
    const err = await desktopSignIn(req)
    setBusy(false)
    if (err) {
      setError(err)
      return
    }
    go(signInNext(window.location.search))
  }

  const switchMode = () => {
    setPassword((p) => !p)
    setError(null)
  }

  return (
    <main className="flex min-h-dvh items-center justify-center bg-bg p-4 text-fg">
      <form
        onSubmit={submit}
        aria-describedby={error ? errorId : undefined}
        className="flex w-full max-w-sm flex-col gap-3 rounded-panel border border-border bg-surface p-5"
      >
        <h1 className="m-0 text-lg font-semibold">
          {t('desktop.signIn.title')}
        </h1>
        {password ? (
          <>
            <p className="m-0 text-sm text-fg-muted">
              {t('desktop.signIn.passwordHint')}
            </p>
            <label htmlFor={userId} className="text-sm text-fg-muted">
              {t('desktop.signIn.username')}
            </label>
            <input
              id={userId}
              className={INPUT}
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
            <label htmlFor={passId} className="text-sm text-fg-muted">
              {t('desktop.signIn.password')}
            </label>
            <input
              id={passId}
              type="password"
              className={INPUT}
              autoComplete="current-password"
              autoFocus
              value={secret}
              onChange={(e) => setSecret(e.target.value)}
            />
          </>
        ) : (
          <>
            <p className="m-0 text-sm text-fg-muted">
              {t('desktop.signIn.codeHint')}
            </p>
            <code className="block break-words rounded-control bg-bg px-2.5 py-2 font-term text-xs text-fg select-all">
              {PAIR_COMMAND}
            </code>
            <label htmlFor={codeId} className="text-sm text-fg-muted">
              {t('desktop.signIn.code')}
            </label>
            <input
              id={codeId}
              className={`${INPUT} font-term tracking-widest`}
              autoComplete="one-time-code"
              autoCapitalize="characters"
              spellCheck={false}
              autoFocus
              // i18n-ignore: the code's format, not words
              placeholder="XXXXX-XXXXX"
              value={code}
              onChange={(e) => setCode(e.target.value)}
            />
          </>
        )}
        {error && (
          <p id={errorId} role="alert" className="m-0 text-sm text-danger">
            {t(`desktop.signIn.error.${error}`)}
          </p>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <button
            type="button"
            onClick={switchMode}
            className="text-sm text-accent hover:underline"
          >
            {password
              ? t('desktop.signIn.useCode')
              : t('desktop.signIn.usePassword')}
          </button>
          <Button type="submit" variant="primary" disabled={busy}>
            {busy ? t('desktop.signIn.busy') : t('desktop.signIn.submit')}
          </Button>
        </div>
      </form>
    </main>
  )
}
