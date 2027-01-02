// First, so that every request of the desktop app carries its token
import './desktop-init'
import { registerSW } from 'virtual:pwa-register'
import type { ReactNode } from 'react'
import { flushSync } from 'react-dom'
import ReactDOM from 'react-dom/client'
import App from './App'
import { ThemeProvider } from './contexts/theme-context'
import { renderWhenReady } from './i18n/catalogs'
import { I18nProvider, wantedLocale } from './i18n/i18n-context'
import { APP_INFO } from './utils/app-info'
import { markStale, onChunkLoadError, onPreloadError } from './utils/app-update'
import { markClassicScrollbars } from './utils/classic-scrollbars'
import { guardContextMenu } from './utils/context-menu-guard'
import { isSignInPage } from './utils/desktop-signin'
import { markHiddenPage } from './utils/hidden-page'
import { registerInstallPrompt } from './utils/install-prompt'
import './index.css'
import { watchIPadWindow } from './utils/ipad-window'
import { recordVersion } from './utils/star-prompt'

window.addEventListener('vite:preloadError', onPreloadError)

// Neither an iPad's window nor an install offer in the desktop app
if (import.meta.env.MODE !== 'desktop') {
  watchIPadWindow()
  // Chromium may offer the install before the welcome screen asks for it
  registerInstallPrompt()
}
markClassicScrollbars()
markHiddenPage()
guardContextMenu()
// Before the first render, so Settings knows the page was just updated
recordVersion(APP_INFO.version)

// At once in a language that comes with the app, so the first frame has it;
// any other waits a moment for its catalog, on the page's own background
function render(app: ReactNode) {
  renderWhenReady(wantedLocale(), () => {
    const root = ReactDOM.createRoot(document.getElementById('root')!)
    flushSync(() =>
      root.render(
        <ThemeProvider>
          <I18nProvider>{app}</I18nProvider>
        </ThemeProvider>,
      ),
    )
  })
}

// The demo build (--mode demo) answers the app's requests in the browser and
// registers no service worker; nor does the desktop app's (--mode desktop),
// whose page comes with the app (virtual:pwa-register is a no-op there).
// MODE is replaced at build time, so the release build drops this branch and
// the demo's chunk with it.
if (import.meta.env.MODE === 'demo') {
  import('./demo/install-demo').then(({ installDemo, DemoShell }) => {
    installDemo()
    render(
      <DemoShell>
        <App />
      </DemoShell>,
    )
  }, onChunkLoadError)
} else if (import.meta.env.MODE === 'desktop') {
  // /login and /pair come to the app's own sign-in screen: a navigation
  // carries no token, so the server's pages could not post their form.
  if (isSignInPage(window.location.pathname)) {
    import('./components/desktop-sign-in').then(({ DesktopSignIn }) => {
      render(<DesktopSignIn />)
    }, onChunkLoadError)
  } else {
    render(<App />)
  }
} else {
  // A new service worker waits; the update banner offers the reload. When
  // another tab lets it take over, onNeedReload replaces Workbox's reload of
  // this tab, which would lose an unsaved edit here.
  registerSW({
    immediate: true,
    onNeedRefresh: markStale,
    onNeedReload: markStale,
  })
  render(<App />)
}
