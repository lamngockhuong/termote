import {
  type FormEvent,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import { useT } from '../i18n/i18n-context'
import {
  type AutoSignInFailure,
  autoPairOffered,
  desktopAutoSignIn,
  desktopSignIn,
  isSignInError,
  PAIR_COMMAND,
  type SignInError,
  signInNext,
} from '../utils/desktop-signin'
import { Button } from './ui/button'

const INPUT =
  'h-9 w-full min-w-0 rounded-control border border-border bg-bg px-2.5 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent pointer-coarse:h-touch'

// The desktop app's sign-in screen, at /login and /pair (utils/desktop-signin.ts).
// It first has the app pair itself (Go runs the target's own CLI, on a
// target's first run only); when that fails, or the app was signed out, it
// says why and offers "Pair automatically". After a sign-out that button is
// all it shows, the manual form (a pairing code from the target, or the
// password) behind a quiet link; after any other failure the form shows too.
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
  const [pairing, setPairing] = useState(true)
  const [autoFail, setAutoFail] = useState<AutoSignInFailure | null>(null)
  // The user asked for the manual form while automatic pairing was offered
  const [manual, setManual] = useState(false)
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

  // The latest go, so pairAuto stays the same across renders (the default
  // go is a new function each time)
  const goRef = useRef(go)
  goRef.current = go
  const pairAuto = useCallback(async (user: boolean) => {
    setPairing(true)
    setError(null)
    const fail = await desktopAutoSignIn(user)
    if (!fail) {
      goRef.current(signInNext(window.location.search))
      return
    }
    setAutoFail(fail)
    setPairing(false)
  }, [])

  // Once, when the screen opens: Go decides whether it may pair now
  const started = useRef(false)
  useEffect(() => {
    if (started.current) return
    started.current = true
    void pairAuto(false)
  }, [pairAuto])

  const autoReason = (f: AutoSignInFailure) =>
    isSignInError(f.error)
      ? t(`desktop.signIn.error.${f.error}`)
      : t(`desktop.signIn.auto.error.${f.error}`, {
          target: f.target ?? '',
          message: f.message ?? '',
        })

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
        {pairing && !autoFail ? (
          <p role="status" className="m-0 text-sm text-fg-muted">
            {t('desktop.signIn.auto.running')}
          </p>
        ) : (
          <>
            {autoFail && (
              <p role="status" className="m-0 text-sm text-fg">
                {autoReason(autoFail)}
              </p>
            )}
            <Button
              type="button"
              variant="primary"
              disabled={pairing}
              onClick={() => void pairAuto(true)}
            >
              {pairing
                ? t('desktop.signIn.auto.running')
                : t('desktop.signIn.auto.button')}
            </Button>
            {manual || !autoPairOffered(autoFail) ? (
              <>
                <p className="m-0 text-sm text-fg-muted">
                  {t('desktop.signIn.auto.manual')}
                </p>
                {manualForm()}
              </>
            ) : (
              <button
                type="button"
                onClick={() => setManual(true)}
                className="self-center text-xs text-fg-muted hover:text-fg hover:underline"
              >
                {t('desktop.signIn.auto.other')}
              </button>
            )}
          </>
        )}
      </form>
    </main>
  )

  function manualForm() {
    return (
      <>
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
          <Button type="submit" disabled={busy}>
            {busy ? t('desktop.signIn.busy') : t('desktop.signIn.submit')}
          </Button>
        </div>
      </>
    )
  }
}
