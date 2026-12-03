// Signing the desktop app in (desktop.ts). The page reaches /login and /pair
// by navigation, which carries no token, so the app's Go side serves the
// PWA there and the page shows its own sign-in screen instead of the
// server's: it posts the pairing code or the password to SIGNIN_PATH, and
// Go posts the server's form and keeps the cookie the answer sets, which
// the page never sees.

export const SIGNIN_PATH = '/desktop/signin'

// What the user runs on the target to get a code for the app
export const PAIR_COMMAND =
  'termote pair --role full --name Desktop --expires never'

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

// Whether path is a page the app shows its sign-in screen on
export function isSignInPage(path: string): boolean {
  return path === '/login' || path === '/pair'
}

// Signs the app in: null when it is, else why not
export async function desktopSignIn(
  req: SignInRequest,
): Promise<SignInError | null> {
  let res: Response
  try {
    res = await fetch(SIGNIN_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(req),
    })
  } catch {
    return 'unreachable'
  }
  if (!res.ok) return 'failed'
  const data = (await res.json().catch(() => null)) as {
    ok?: unknown
    error?: unknown
  } | null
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
