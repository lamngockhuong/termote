// Signing the desktop app in (desktop.ts). The page reaches /login and /pair
// by navigation, which carries no token, so the app's Go side serves the
// PWA there and the page shows its own sign-in screen instead of the
// server's: it posts the pairing code or the password to SIGNIN_PATH, and
// Go posts the server's form and keeps the cookie the answer sets, which
// the page never sees.

export const SIGNIN_PATH = '/desktop/signin'

// What the user runs on the target to get a code for the app, when it
// cannot pair itself. It names no device: the app then names it as it does
// when it pairs itself, after the computer it runs on
export const PAIR_COMMAND = 'termote pair --role full --expires never'

export type SignInError =
  | 'wrong'
  | 'busy'
  | 'conflict'
  | 'unavailable'
  | 'unreachable'
  | 'failed'

const ERRORS: readonly SignInError[] = [
  'wrong',
  'busy',
  'conflict',
  'unavailable',
  'unreachable',
  'failed',
]

export type SignInRequest =
  | { code: string }
  | { username: string; password: string }

// Why the app could not pair itself: it was signed out of a target it had
// signed in to (only the user's press pairs it again), the target's Termote
// is too old or refused (message: what it said), the code would be the
// container's, a moment to wait (auto_wait) or no tries left in this launch
// (auto_limit), the server's lists are full,
// or any reason of a typed code
export type AutoSignInError =
  | 'auto_signed_out'
  | 'auto_old'
  | 'auto_refused'
  | 'auto_container'
  | 'auto_wait'
  | 'auto_limit'
  | 'auto_too_many_devices'
  | 'auto_too_many_codes'
  | SignInError

const AUTO_ERRORS: readonly AutoSignInError[] = [
  'auto_signed_out',
  'auto_old',
  'auto_refused',
  'auto_container',
  'auto_wait',
  'auto_limit',
  'auto_too_many_devices',
  'auto_too_many_codes',
  ...ERRORS,
]

// Whether e is a reason a typed code or password gets too
export function isSignInError(e: AutoSignInError): e is SignInError {
  return ERRORS.includes(e as SignInError)
}

// Whether the app may still pair itself on the user's press, so the screen
// offers that alone and keeps the manual form behind a link: only after a
// sign-out (any other reason means pairing failed or cannot run there)
export function autoPairOffered(f: AutoSignInFailure | null): boolean {
  return f?.error === 'auto_signed_out'
}

export interface AutoSignInFailure {
  error: AutoSignInError
  // What the target's Termote said (auto_refused)
  message?: string
  // The target's name
  target?: string
}

// The answer of SIGNIN_PATH, unchecked
interface SignInAnswer {
  ok?: unknown
  error?: unknown
  message?: unknown
  target?: unknown
}

async function postSignIn(body: unknown): Promise<SignInAnswer | null> {
  const res = await fetch(SIGNIN_PATH, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!res.ok) return null
  return res.json().catch(() => null)
}

// Has the app pair itself with the target: null when it is signed in, else
// why not. user marks the user's press of "Pair automatically"
export async function desktopAutoSignIn(
  user: boolean,
): Promise<AutoSignInFailure | null> {
  let data: SignInAnswer | null
  try {
    data = await postSignIn(user ? { auto: true, user: true } : { auto: true })
  } catch {
    return { error: 'unreachable' }
  }
  if (data?.ok === true) return null
  const err = data?.error as AutoSignInError
  return {
    error: AUTO_ERRORS.includes(err) ? err : 'failed',
    message: typeof data?.message === 'string' ? data.message : undefined,
    target: typeof data?.target === 'string' ? data.target : undefined,
  }
}

// Whether path is a page the app shows its sign-in screen on
export function isSignInPage(path: string): boolean {
  return path === '/login' || path === '/pair'
}

// Signs the app in: null when it is, else why not
export async function desktopSignIn(
  req: SignInRequest,
): Promise<SignInError | null> {
  let data: SignInAnswer | null
  try {
    data = await postSignIn(req)
  } catch {
    return 'unreachable'
  }
  if (data?.ok === true) return null
  const err = data?.error
  return ERRORS.includes(err as SignInError) ? (err as SignInError) : 'failed'
}

// Where to go once signed in: the page's next when it is a path of the app
// (never another host, nor a sign-in page again), else its start
export function signInNext(search: string): string {
  const next = new URLSearchParams(search).get('next') ?? ''
  // The URL parser drops tabs and line breaks, so '/\t/host' is '//host':
  // the check is on what the URL parser makes of it
  const base = 'http://app.invalid'
  if (
    !next.startsWith('/') ||
    next.startsWith('//') ||
    next.startsWith('/\\') ||
    new URL(next, base).origin !== base
  ) {
    return '/'
  }
  if (isSignInPage(next.split(/[?#]/, 1)[0])) return '/'
  return next
}
