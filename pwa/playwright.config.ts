import { defineConfig } from '@playwright/test'

// Credentials of the server under test: TERMOTE_NO_AUTH=true for a server
// started without auth (CI), else TERMOTE_PASS. Termote keeps only a hash of
// the password, so no saved config gives it back: the specs run against a
// throwaway server started with the password in its environment.
function getCredentials(): { username: string; password: string } | null {
  if (process.env.TERMOTE_NO_AUTH === 'true') return null
  const user = process.env.TERMOTE_USER || 'admin'
  if (process.env.TERMOTE_PASS) {
    return { username: user, password: process.env.TERMOTE_PASS }
  }
  throw new Error(
    'E2E needs TERMOTE_PASS, or TERMOTE_NO_AUTH=true for a server without ' +
      'sign-in. Termote does not store the password, so it cannot be read ' +
      'back: start a throwaway server with no saved config (its own HOME and ' +
      'XDG dirs) as TERMOTE_PASS=<password> termote serve, then run the ' +
      'specs with the same TERMOTE_PASS (and TERMOTE_USER if not admin).',
  )
}

const credentials = getCredentials()

export default defineConfig({
  testDir: './e2e',
  // The demo runs without a server, under its own config
  // (playwright.demo.config.ts)
  testIgnore: ['demo.spec.ts', 'plan-limits.spec.ts'],
  timeout: 30000,
  use: {
    // 127.0.0.1, as `termote url` prints: through localhost the page shows
    // a notice, and the browser tries ::1 first on every connection
    baseURL: `http://127.0.0.1:${process.env.TERMOTE_PORT || '7680'}`,
    // The app follows the browser's language (Settings › Language on Auto):
    // every spec reads it in English unless it asks for another locale
    locale: 'en-US',
    ...(credentials ? { httpCredentials: credentials } : {}),
    // There are no retries: a trace kept on failure is the only record of
    // what the page saw when a test fails now and then on CI
    trace: 'retain-on-failure',
    video: 'on-first-retry',
  },
})
