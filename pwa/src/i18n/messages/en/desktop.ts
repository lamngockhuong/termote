// The desktop app's own screens (components/desktop-sign-in.tsx,
// update-progress-bar.tsx)
export default {
  'desktop.signIn.title': 'Sign this app in to Termote',
  'desktop.signIn.codeHint':
    'Run this where Termote runs, then type the code it shows:',
  'desktop.signIn.code': 'Pairing code',
  'desktop.signIn.passwordHint':
    'Or sign in with the password you set. Forgot it? Termote does not store it, so set a new one in a terminal on that computer: termote restart --password-stdin.',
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
    'This Termote cannot pair devices: sign in with the password.',
  'desktop.signIn.error.unreachable': 'Termote cannot be reached right now.',
  'desktop.signIn.error.failed': 'Signing in failed. Try again.',
  'desktop.signIn.auto.running': 'Pairing this app with Termote…',
  'desktop.signIn.auto.button': 'Pair automatically',
  'desktop.signIn.auto.manual': 'Or sign in yourself:',
  'desktop.signIn.auto.other': 'Sign in another way',
  'desktop.signIn.auto.error.auto_signed_out':
    'This app was signed out of Termote on {target}.',
  'desktop.signIn.auto.error.auto_old':
    'Termote on {target} is too old to pair this app by itself. Update it (termote update), or sign in below.',
  'desktop.signIn.auto.error.auto_refused':
    'Termote on {target} could not make a pairing code: {message}',
  'desktop.signIn.auto.error.auto_container':
    'Termote on {target} would pair its container, not the server this app reaches. Sign in below.',
  'desktop.signIn.auto.error.auto_wait':
    'Pairing was tried a moment ago. Wait a little and try again, or sign in below.',
  'desktop.signIn.auto.error.auto_limit':
    'This app has paired itself as often as it may until it restarts. Restart it to try again, or sign in below.',
  'desktop.signIn.auto.error.auto_too_many_devices':
    'Termote on {target} has too many paired devices. Revoke one (termote devices), then try again.',
  'desktop.signIn.auto.error.auto_too_many_codes':
    'Too many pairing codes are waiting on {target}. Wait 5 minutes, or sign in below.',
  'desktop.update.server': 'Updating the server',
  'desktop.update.app': 'Downloading v{version}',
  'desktop.update.cancelling': 'Cancelling…',
  'desktop.update.ready': 'v{version} is ready',
  'desktop.update.restart': 'Restart',
  'desktop.update.onQuit': 'Or it installs when you quit Termote',
  'desktop.update.restarting': 'Restarting…',
  'desktop.update.failed': 'The update did not complete',
  'desktop.update.details': 'Details',
  'desktop.update.cancel': 'Cancel the download',
  'desktop.update.hide': 'Hide',
  'desktop.update.dismiss': 'Dismiss',
  'desktop.update.progress': 'Update',
  'desktop.update.label': 'Update: {summary}',
  // The next-waiting global shortcut found no agent (use-desktop-next-waiting.ts)
  'desktop.nextWaiting.none': 'No agent is waiting',
} as const
