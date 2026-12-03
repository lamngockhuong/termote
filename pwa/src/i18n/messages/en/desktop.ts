// The desktop app's own screens (components/desktop-sign-in.tsx)
export default {
  'desktop.signIn.title': 'Sign this app in to termote',
  'desktop.signIn.codeHint':
    'Run this where termote runs, then type the code it shows:',
  'desktop.signIn.code': 'Pairing code',
  'desktop.signIn.passwordHint':
    'Or sign in with the password: termote show-password prints it there.',
  'desktop.signIn.username': 'Username',
  'desktop.signIn.password': 'Password',
  'desktop.signIn.usePassword': 'Use the password instead',
  'desktop.signIn.useCode': 'Use a pairing code instead',
  'desktop.signIn.submit': 'Sign in',
  'desktop.signIn.busy': 'Signing in…',
  'desktop.signIn.error.wrong': 'That code or password is not right.',
  'desktop.signIn.error.busy': 'Too many tries. Wait a minute and try again.',
  'desktop.signIn.error.conflict':
    'That code was already used. Make a new one and try again.',
  'desktop.signIn.error.unavailable':
    'This termote cannot pair devices: sign in with the password.',
  'desktop.signIn.error.unreachable': 'termote cannot be reached right now.',
  'desktop.signIn.error.failed': 'Signing in failed. Try again.',
} as const
