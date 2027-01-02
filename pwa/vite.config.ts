/// <reference types="vitest" />
import { createHash } from 'node:crypto'
import { cpSync, createReadStream, existsSync, readFileSync, rmSync, statSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, normalize, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build, defineConfig, type Plugin, type Rolldown } from 'vite'
import react from '@vitejs/plugin-react'
import { VitePWA } from 'vite-plugin-pwa'
import pkg from './package.json'
import { LOCALES, offeredLocales } from './src/i18n/languages.ts'

// The packages of the editor's languages and of Vim mode, each imported the
// first time it is needed (@lezer/lr runs only their grammars). The syntax
// tree and its tags (@lezer/common, highlight) are the editor's own and stay
// with it.
const EDITOR_EXTRA =
  /\/node_modules\/(@codemirror\/(lang-[^/]+|legacy-modes|autocomplete|lint)|@replit\/codemirror-vim(-core)?|@lezer\/(?!common\/|highlight\/)[^/]+)\//

// The document viewers (PDF, .xlsx, .docx) and what only they use: pdf.js
// on the main thread, the viewers themselves. SheetJS and mammoth run in
// workers (assets/shiki/).
const DOC_EXTRA =
  /(\/node_modules\/pdfjs-dist\/|\/src\/components\/(document|pdf|xlsx|docx)-[^/]+$|\/src\/utils\/(document-worker-client|pdf-[^/]+|sheet-tsv|docx-sanitize)\.ts$)/

// The lazy chunk FileViewer imports for a document
const DOC_ENTRY = /\/src\/components\/document-preview\.tsx$/

// The lazy module FileViewer imports for an Excalidraw file's drawing
const DRAW_ENTRY = /\/src\/components\/drawing-preview\.tsx$/

// A message catalog other than the app's own two (src/i18n/catalogs.ts), by
// its language: a chunk of its own, fetched when its language is picked
const CATALOG = /\/src\/i18n\/messages\/(?!en\/|vi\/)([^/]+)\/[^/]+\.ts$/

// The modules the app reaches without going through DRAW_ENTRY (statically
// or by import()), known once the build has read them all: any other is
// the Excalidraw editor's alone (its packages, Mermaid for its text to
// diagram, its languages), set apart like the document viewers'
let appModules: Set<string> | undefined

function drawingModules(): Plugin {
  return {
    name: 'termote-drawing-modules',
    apply: 'build',
    buildEnd() {
      const seen = new Set<string>()
      const todo = [...this.getModuleIds()].filter(
        (id) => this.getModuleInfo(id)?.isEntry,
      )
      for (let id = todo.pop(); id !== undefined; id = todo.pop()) {
        if (seen.has(id) || DRAW_ENTRY.test(id)) continue
        seen.add(id)
        const info = this.getModuleInfo(id)
        if (info) todo.push(...info.importedIds, ...info.dynamicallyImportedIds)
      }
      appModules = seen
    },
  }
}

// Where a chunk goes: one made only of the editor's packages under
// assets/cm/, of the document viewers' under assets/doc/, a message catalog
// under assets/i18n/, none installed upfront by the service worker; any other
// where Vite puts it
function chunkFileName({ moduleIds }: { moduleIds: string[] }) {
  const only = (re: RegExp) =>
    moduleIds.length > 0 && moduleIds.every((id) => re.test(id))
  if (only(EDITOR_EXTRA)) return 'assets/cm/[name]-[hash].js'
  // Every catalog's entry is an index.ts: named by its language instead
  if (only(CATALOG))
    return `assets/i18n/${CATALOG.exec(moduleIds[0])![1]}-[hash].js`
  // The viewers' own chunk carries what only they import with it
  if (only(DOC_EXTRA) || moduleIds.some((id) => DOC_ENTRY.test(id)))
    return 'assets/doc/[name]-[hash].js'
  // The Excalidraw editor's chunks: nothing the app needs without it
  const app = appModules
  if (app && moduleIds.length > 0 && moduleIds.every((id) => !app.has(id)))
    return 'assets/drawing/[name]-[hash].js'
  return 'assets/[name]-[hash].js'
}

// pdf.js's own stylesheet goes with the viewer, Excalidraw's with the editor
function assetFileName({
  names,
  originalFileNames,
}: {
  names: string[]
  originalFileNames: string[]
}) {
  if (originalFileNames.some((f) => f.includes('pdfjs-dist/')))
    return 'assets/doc/[name]-[hash][extname]'
  // The editor's stylesheet is named after its chunk
  if (
    names.some((n) => n.startsWith('drawing-preview.')) ||
    originalFileNames.some((f) => f.includes('@excalidraw/'))
  )
    return 'assets/drawing/[name]-[hash][extname]'
  return 'assets/[name]-[hash][extname]'
}

// What pdf.js fetches by URL at run time: character maps (CJK text), the
// standard fonts, and the JS decoders of JPEG 2000 and JBIG2 it imports with
// useWasm off. Served from a directory named by its version, since /assets
// is cached for a year as immutable (server/serve.go).
const require = createRequire(import.meta.url)
const PDFJS_DIR = dirname(require.resolve('pdfjs-dist/package.json'))
const PDFJS_VERSION: string = require('pdfjs-dist/package.json').version
const PDFJS_ASSETS = `assets/doc/pdfjs-${PDFJS_VERSION}`
const PDFJS_FILES = [
  'cmaps',
  'standard_fonts',
  'wasm/openjpeg_nowasm_fallback.js',
  'wasm/jbig2_nowasm_fallback.js',
]

function pdfjsAssets(base: string): Plugin {
  let outDir = 'dist'
  return {
    name: 'termote-pdfjs-assets',
    configResolved(c) {
      outDir = c.build.outDir
    },
    // Dev: served from the package, at the paths of the build
    configureServer(server) {
      server.middlewares.use(`${base}${PDFJS_ASSETS}/`, (req, res, next) => {
        let rel: string
        try {
          rel = normalize(decodeURIComponent((req.url ?? '').split('?')[0]))
        } catch {
          return next()
        }
        const file = join(PDFJS_DIR, rel)
        const allowed = PDFJS_FILES.some((f) => {
          const top = join(PDFJS_DIR, f)
          return file === top || file.startsWith(top + sep)
        })
        if (!allowed || !existsSync(file) || !statSync(file).isFile())
          return next()
        if (file.endsWith('.js'))
          res.setHeader('Content-Type', 'text/javascript')
        createReadStream(file).pipe(res)
      })
    },
    writeBundle() {
      for (const f of PDFJS_FILES)
        cpSync(join(PDFJS_DIR, f), join(outDir, PDFJS_ASSETS, f), {
          recursive: true,
        })
    },
  }
}

// Excalidraw's fonts, which it fetches from window.EXCALIDRAW_ASSET_PATH
// (src/utils/drawing-assets.ts), served from a directory named by its
// version, like pdf.js's. Every one of them, Xiaolai (its Chinese, Japanese
// and Korean faces, 13 MB) too: a face missing here is asked of its CDN
// next, which the page's policy refuses. Each face is fetched only when
// text needs it.
// The package exports no package.json: found from its entry (dist/prod/index.js)
const EXCALIDRAW_DIR = dirname(require.resolve('@excalidraw/excalidraw'))
const EXCALIDRAW_VERSION: string = JSON.parse(
  readFileSync(join(EXCALIDRAW_DIR, '..', '..', 'package.json'), 'utf8'),
).version
const EXCALIDRAW_ASSETS = `assets/drawing/excalidraw-${EXCALIDRAW_VERSION}`

function excalidrawAssets(base: string): Plugin {
  let outDir = 'dist'
  const fonts = join(EXCALIDRAW_DIR, 'fonts')
  return {
    name: 'termote-excalidraw-assets',
    configResolved(c) {
      outDir = c.build.outDir
    },
    // Dev: served from the package, at the paths of the build
    configureServer(server) {
      server.middlewares.use(`${base}${EXCALIDRAW_ASSETS}/fonts/`, (req, res, next) => {
        let rel: string
        try {
          rel = normalize(decodeURIComponent((req.url ?? '').split('?')[0]))
        } catch {
          return next()
        }
        const file = join(fonts, rel)
        if (!file.startsWith(fonts + sep)) return next()
        if (!existsSync(file) || !statSync(file).isFile()) return next()
        res.setHeader('Content-Type', 'font/woff2')
        createReadStream(file).pipe(res)
      })
    },
    writeBundle() {
      cpSync(fonts, join(outDir, EXCALIDRAW_ASSETS, 'fonts'), { recursive: true })
    },
  }
}

// The Mermaid sandbox page, the page mermaid-render.ts frames with
// sandbox="allow-scripts". Its origin is opaque, so it can load nothing from
// the server (no cookie goes with its requests, and a module or import()
// would need CORS): it is one inline script, the sandbox's code with the
// worker's bundle (mermaid-worker.ts, every diagram type of Pele) as a
// string it starts from a blob: URL. The server allows that script by its
// hash (server/security_headers.go). Built as assets/mermaid-sandbox-<hash>
// .html, named by its content, so it is cached like every asset (a year,
// and by the service worker once fetched); in dev it is SANDBOX_DEV.
const SANDBOX_DEV = 'assets/mermaid-sandbox-dev.html'
const PWA_ROOT = dirname(fileURLToPath(import.meta.url))

// The demo's Content-Security-Policy: the server's (server/security_headers.go)
// less what a meta policy cannot hold (frame-ancestors, sandbox), as
// directives with {scripts} standing for the page's inline script hashes. A
// Go test (TestDemoPolicyMatchesServer) keeps the two equal.
const DEMO_CSP: { app: string[]; sandbox: string[] } = JSON.parse(
  readFileSync(join(PWA_ROOT, 'demo-csp.json'), 'utf8'),
)

// The CSP source of an inline script, hashed as the browser does
function scriptHash(script: string): string {
  return `'sha256-${createHash('sha256').update(script).digest('base64')}'`
}

function cspMeta(directives: string[], scripts: string[]): string {
  const policy = directives
    .map((d) => d.replace('{scripts}', scripts.join(' ')).trim())
    .join('; ')
  return `<meta http-equiv="Content-Security-Policy" content="${policy}">`
}

// What search engines show for the demo page (termote.ohnice.app/demo/, in
// the site's sitemap). The installed app keeps the bare title: it is not on
// the web, and a canonical there would point at the demo.
const DEMO_HEAD = [
  '<title>Termote Demo: Try the Terminal Remote Control in Your Browser</title>',
  '<meta name="description" content="Try Termote in your browser with sample sessions, Agent Chat and git changes, without installing anything. Termote controls Claude Code and your terminal from your phone." />',
  '<link rel="canonical" href="https://termote.ohnice.app/demo/" />',
  '<meta property="og:title" content="Termote Demo" />',
  '<meta property="og:description" content="Try Termote in your browser, without installing anything." />',
  '<meta property="og:type" content="website" />',
  '<meta property="og:url" content="https://termote.ohnice.app/demo/" />',
  '<meta property="og:image" content="https://termote.ohnice.app/og-image.png" />',
  '<meta name="twitter:card" content="summary_large_image" />',
].join('\n    ')

// The app's entry blocks the first paint until it has run: main.tsx renders
// the app at once (flushSync), so a page opened on another machine shows the
// app from its first frame (cross-faded with the page before it, the
// @view-transition rule in index.css) instead of a blank screen. Vite drops
// the attribute from index.html, so it goes back on here.
function renderBlockingEntry(): Plugin {
  return {
    name: 'termote-render-blocking-entry',
    apply: 'build',
    transformIndexHtml: {
      order: 'post',
      handler(html) {
        const entry = /<script type="module" crossorigin src=/
        if (!entry.test(html)) throw new Error('no module entry script in index.html')
        return html.replace(entry, '<script type="module" crossorigin blocking="render" src=')
      },
    },
  }
}

// Preloads the catalog of the language saved in Settings while the entry is
// still on its way: a script in the page, where the chunks' names are known.
// It leaves the names to the app, which needs them to ask for a catalog again
// (window.termoteCatalogs, src/i18n/catalogs.ts).
// Nothing with no such catalog among the offered languages.
function catalogPreload(base: string): Plugin {
  let offered: readonly string[] = LOCALES
  return {
    name: 'termote-catalog-preload',
    apply: 'build',
    configResolved(c) {
      offered = offeredLocales(c.env.VITE_I18N_PREVIEW, LOCALES)
    },
    transformIndexHtml: {
      order: 'post',
      handler(html, { bundle }) {
        const urls: Record<string, string> = {}
        for (const file of Object.keys(bundle ?? {})) {
          const locale = /^assets\/i18n\/(.+)-[\w-]{8}\.js$/.exec(file)?.[1]
          if (locale && offered.includes(locale)) urls[locale] = `${base}${file}`
        }
        if (Object.keys(urls).length === 0) return html
        const script = `(function() {
      try {
        var urls = window.termoteCatalogs = ${JSON.stringify(urls)};
        var saved = JSON.parse(localStorage.getItem('termote-settings') || '{}').language;
        if (!Object.prototype.hasOwnProperty.call(urls, saved)) return;
        var link = document.createElement('link');
        link.rel = 'modulepreload';
        link.href = urls[saved];
        document.head.appendChild(link);
      } catch (e) {}
    })();`
        const charset = '<meta charset="UTF-8" />'
        if (!html.includes(charset)) throw new Error('no <meta charset> to put the catalog preload after')
        return html.replace(charset, () => `${charset}\n    <script>${script}</script>`)
      },
    },
  }
}

// Marks the page of a build that offers a language before it is ready
// (VITE_I18N_PREVIEW): CI refuses a release build that holds it
function previewMark(): Plugin {
  let preview: string | undefined
  return {
    name: 'termote-i18n-preview-mark',
    configResolved(c) {
      preview = c.env.VITE_I18N_PREVIEW
    },
    transformIndexHtml: () =>
      preview
        ? [{ tag: 'meta', attrs: { name: 'termote-i18n-preview', content: preview } }]
        : undefined,
  }
}

// The demo page's head: its policy, after its last change (one hash per
// inline script without attributes, the theme script, as the server allows
// them), and DEMO_HEAD in place of the bare title
function demoHead(): Plugin {
  return {
    name: 'termote-demo-head',
    transformIndexHtml: {
      order: 'post',
      handler(html) {
        const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(
          (m) => scriptHash(m[1]),
        )
        const charset = /(<meta charset="UTF-8" \/>)/
        // Without its policy the demo would run with none, and no test of
        // violations would notice
        if (!charset.test(html)) throw new Error('demo: no <meta charset> to put the CSP after')
        const title = /<title>Termote<\/title>/
        if (!title.test(html)) throw new Error('demo: no <title>Termote</title> to replace')
        return html
          .replace(charset, `$1\n    ${cspMeta(DEMO_CSP.app, scripts)}`)
          .replace(title, DEMO_HEAD)
      },
    },
  }
}

// One classic script of entry and all it imports
async function iife(entry: string, define: Record<string, string>) {
  const out = (await build({
    configFile: false,
    root: PWA_ROOT,
    logLevel: 'warn',
    define: { 'process.env.NODE_ENV': '"production"', ...define },
    build: {
      write: false,
      lib: { entry: join(PWA_ROOT, entry), formats: ['iife'], name: 'termote' },
    },
  })) as Rolldown.RolldownOutput[]
  const chunk = out[0].output.find((o) => o.type === 'chunk')
  if (!chunk) throw new Error(`no script built from ${entry}`)
  return chunk.code
}

// csp: the page's own policy as a meta element (the demo: GitHub Pages
// sends no header; the desktop app keeps it beside the app's headers),
// {scripts} standing for its script's hash
async function sandboxPage(csp?: string[]): Promise<string> {
  const worker = await iife('src/utils/mermaid-worker.ts', {})
  const code = await iife('src/mermaid-sandbox-main.ts', {
    __MERMAID_WORKER__: JSON.stringify(worker),
  })
  // Never let the HTML parser end or reopen the script early: both only
  // occur inside the worker's string, where \/ and \! read as / and !.
  const safe = code.replace(/<\/(script)/gi, '<\\/$1').replace(/<!--/g, '<\\!--')
  const meta = csp ? cspMeta(csp, [scriptHash(safe)]) : ''
  return `<!doctype html><meta charset="utf-8">${meta}<title>Mermaid</title><script>${safe}</script>\n`
}

function mermaidSandbox(base: string, csp?: string[]): Plugin {
  let built: { fileName: string; html: string } | undefined
  let dev: Promise<string> | undefined
  return {
    name: 'termote-mermaid-sandbox',
    // Built before the app, which names its URL (__MERMAID_SANDBOX_URL__)
    async config(_, { command }) {
      let fileName = SANDBOX_DEV
      if (command === 'build') {
        const html = await sandboxPage(csp)
        const hash = createHash('sha256').update(html).digest('hex').slice(0, 10)
        fileName = `assets/mermaid-sandbox-${hash}.html`
        built = { fileName, html }
      }
      return { define: { __MERMAID_SANDBOX_URL__: JSON.stringify(`${base}${fileName}`) } }
    },
    // Dev: built on the first request, and again after a failed build
    configureServer(server) {
      server.middlewares.use(`${base}${SANDBOX_DEV}`, (_req, res, next) => {
        dev ??= sandboxPage(csp)
        dev.then(
          (html) => {
            res.setHeader('Content-Type', 'text/html; charset=utf-8')
            res.end(html)
          },
          (err) => {
            dev = undefined
            next(err)
          },
        )
      })
    },
    generateBundle() {
      if (built) this.emitFile({ type: 'asset', fileName: built.fileName, source: built.html })
    },
  }
}

// What the desktop app's build (--mode desktop) leaves out: the
// notification worker, which only a registered service worker runs
function desktopOutput(): Plugin {
  let outDir = 'dist'
  return {
    name: 'termote-desktop-output',
    apply: 'build',
    configResolved(c) {
      outDir = c.build.outDir
    },
    writeBundle() {
      rmSync(join(outDir, 'notify-sw.js'), { force: true })
    },
  }
}

// Markdown's named characters (&copy;) are read by the page through the DOM,
// which a worker does not have: the package's table of them, in the workers
// (utils/markdown-text-worker.ts) and in dev, where a worker is served the
// page's own dependencies. The app's build keeps the small one.
function namedCharactersTable(): Plugin {
  return {
    name: 'termote-named-characters-table',
    enforce: 'pre',
    async resolveId(source, importer) {
      if (source !== 'decode-named-character-reference') return null
      const found = await this.resolve(source, importer, { skipSelf: true })
      return found && { ...found, id: found.id.replace(/index\.dom\.js$/, 'index.js') }
    },
  }
}

// The demo (--mode demo) is served at /demo/ and installs nothing: no
// manifest, no service worker (virtual:pwa-register is a no-op). Nor does
// the desktop app's page (--mode desktop, the Wails app in desktop/), whose
// Mermaid sandbox page also carries its policy, as the demo's does.
export default defineConfig(({ mode }) => {
  const demo = mode === 'demo'
  const desktop = mode === 'desktop'
  const base = demo ? '/demo/' : '/'
  return {
    base,
    define: {
      __APP_NAME__: JSON.stringify(pkg.name),
      __APP_VERSION__: JSON.stringify(pkg.version),
      __PDFJS_ASSETS__: JSON.stringify(`${base}${PDFJS_ASSETS}/`),
      __EXCALIDRAW_ASSETS__: JSON.stringify(`${base}${EXCALIDRAW_ASSETS}/`),
    },
    plugins: [
      react(),
      pdfjsAssets(base),
      excalidrawAssets(base),
      drawingModules(),
      renderBlockingEntry(),
      // Before demoHead, which hashes the page's scripts
      catalogPreload(base),
      previewMark(),
      mermaidSandbox(base, demo || desktop ? DEMO_CSP.sandbox : undefined),
      ...(demo ? [demoHead()] : []),
      ...(desktop ? [desktopOutput()] : []),
      VitePWA({
        disable: demo || desktop,
        // Disable SW in development
        selfDestroying: process.env.NODE_ENV !== 'production',
        // A new worker waits until the user reloads (the update banner): taking
        // over on its own would reload the page and lose an unsaved edit.
        registerType: 'prompt',
        // main.tsx registers through virtual:pwa-register.
        injectRegister: false,
        includeAssets: ['favicon.ico', 'favicon.svg', 'robots.txt', 'apple-touch-icon.png'],
        manifest: {
          name: 'Termote',
          short_name: 'Termote',
          description: 'Remote control CLI tools from mobile',
          // --tm-bg of the default (neutral) style in dark; a static manifest
          // cannot follow the chosen style.
          theme_color: '#1a1a1d',
          background_color: '#1a1a1d',
          display: 'standalone',
          // Desktop Chrome and Edge: the installed app gets a chevron beside
          // the window controls that folds the title bar into the page (the
          // wco: variant in index.css); others keep standalone
          display_override: ['window-controls-overlay'],
          orientation: 'any',
          start_url: '/',
          scope: '/',
          icons: [
            { src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
            { src: 'pwa-512x512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
            // Full bleed, the mark inside the safe circle: Android crops it to its own shape
            {
              src: 'pwa-maskable-512x512.png',
              sizes: '512x512',
              type: 'image/png',
              purpose: 'maskable',
            },
            // Alpha only: Android's themed icons tint it
            {
              src: 'pwa-monochrome-512x512.png',
              sizes: '512x512',
              type: 'image/png',
              purpose: 'monochrome',
            },
          ],
        },
        workbox: {
          globPatterns: ['**/*.{js,css,html,ico,png,svg,woff2}'],
          // Every module worker and the chunks it imports (the highlighter, its
          // themes and grammars; the CSV workers):
          // fetched (then cached) the first time they are needed, never
          // installed upfront.
          // Likewise the editor's languages and Vim mode (assets/cm/), and the
          // document viewers with pdf.js's maps, fonts and decoders
          // (assets/doc/), and the Excalidraw editor with its fonts
          // (assets/drawing/), and the catalogs of the languages other than
          // English and Vietnamese (assets/i18n/).
          // The Mermaid sandbox page (Pele inline) likewise.
          globIgnores: [
            '**/assets/mermaid-sandbox-*.html',
            '**/assets/shiki/**',
            '**/assets/cm/**',
            '**/assets/doc/**',
            '**/assets/drawing/**',
            '**/assets/i18n/**',
          ],
          // Notification click (and push) handlers: public/notify-sw.js
          importScripts: ['notify-sw.js'],
          runtimeCaching: [
            {
              urlPattern: ({ url }) => url.pathname.startsWith('/assets/shiki/'),
              handler: 'CacheFirst',
              options: {
                cacheName: 'shiki',
                // Hashed names: a new build adds entries, so old ones expire
                // Grammars and themes: about 100 files; the document workers
                // (pdf.js, SheetJS, mammoth)
                expiration: { maxEntries: 300, maxAgeSeconds: 30 * 24 * 3600 },
              },
            },
            {
              urlPattern: ({ url }) => url.pathname.startsWith('/assets/mermaid-sandbox-'),
              handler: 'CacheFirst',
              options: {
                cacheName: 'mermaid',
                // One page per build
                expiration: { maxEntries: 2, maxAgeSeconds: 30 * 24 * 3600 },
              },
            },
            {
              urlPattern: ({ url }) => url.pathname.startsWith('/assets/cm/'),
              handler: 'CacheFirst',
              options: {
                cacheName: 'cm',
                // About 50 language chunks and Vim mode
                expiration: { maxEntries: 150, maxAgeSeconds: 30 * 24 * 3600 },
              },
            },
            {
              urlPattern: ({ url }) => url.pathname.startsWith('/assets/i18n/'),
              handler: 'CacheFirst',
              options: {
                cacheName: 'i18n',
                // One catalog a language and build. No age: the picked
                // language must still be there after a month offline.
                expiration: { maxEntries: 10 },
                // One that came at another try has a query (catalogs.ts): kept
                // without it, as the next start asks for it. Runs in the
                // worker, so it uses nothing from here.
                plugins: [
                  {
                    cacheKeyWillBeUsed: async ({ request }) =>
                      request.url.split('?')[0],
                  },
                ],
              },
            },
            {
              urlPattern: ({ url }) => url.pathname.startsWith('/assets/drawing/'),
              handler: 'CacheFirst',
              options: {
                cacheName: 'drawing',
                // The editor's chunks, its languages and its fonts
                expiration: { maxEntries: 300, maxAgeSeconds: 30 * 24 * 3600 },
              },
            },
            {
              urlPattern: ({ url }) => url.pathname.startsWith('/assets/doc/'),
              handler: 'CacheFirst',
              options: {
                cacheName: 'doc',
                // The viewers, and the character maps and fonts a PDF asks
                // for (about 190 files in all)
                expiration: { maxEntries: 300, maxAgeSeconds: 30 * 24 * 3600 },
              },
            },
          ],
          // /login and /pair are the server's sign-in and pairing forms: the
          // cached app shell in their place would leave a signed-out device
          // with no way to sign in. /login/link takes the CLI's sign-in link
          // (a POST); a GET that lands there gets the server's page too.
          // The Mermaid sandbox page (its iframe is a navigation), like any
          // asset, is never the app shell.
          navigateFallbackDenylist: [
            /^\/api\//,
            /^\/assets\//,
            /^\/login(\?|$)/,
            /^\/pair(\?|$)/,
            /^\/login\/link(\?|$)/,
            // Cloudflare's own pages, in front of a tunnel: Access sets its
            // cookie here on the way back from its sign-in, and signs out here
            /^\/cdn-cgi\//,
            // The credits of the color themes, a text file Settings links to
            /^\/theme-licenses\.txt(\?|$)/,
          ],
        },
      }),
    ],
    build: {
      rolldownOptions: {
        // Merging common chunks into the entry (on by default since Rolldown
        // 1.3) loads at startup what only the lazy views share
        experimental: { chunkOptimization: { avoidRedundantChunkLoads: false } },
        output: { chunkFileNames: chunkFileName, assetFileNames: assetFileName },
      },
    },
    optimizeDeps: { rolldownOptions: { plugins: [namedCharactersTable()] } },
    worker: {
      plugins: () => [namedCharactersTable()],
      // A module worker, so each grammar it imports is a chunk of its own
      format: 'es',
      rolldownOptions: {
        output: {
          entryFileNames: 'assets/shiki/[name]-[hash].js',
          chunkFileNames: 'assets/shiki/[name]-[hash].js',
        },
      },
    },
    test: {
      environment: 'jsdom',
      globals: true,
      setupFiles: './src/test-setup.ts',
      // On a loaded machine (the Go suite or another worktree's run beside
      // this one) a test that loads a grammar, a workbook or a lazy view
      // takes several times its usual time. A passing test never waits for
      // these limits; only a failing one is reported later. The waits of
      // Testing Library are raised to match in test-setup.ts.
      testTimeout: 20_000,
      hookTimeout: 20_000,
      // Vitest blanks CSS imports; theme-tokens.test.ts reads index.css as text,
      // chat-cards.test.ts chat-cards.css.
      css: { include: [/src\/(index|chat-cards)\.css/] },
      exclude: ['e2e/**', 'node_modules/**'],
      coverage: {
        provider: 'v8',
        reporter: ['text', 'lcov'],
        include: ['src/**/*.{ts,tsx}'],
        exclude: [
          'src/test-setup.ts',
          'src/**/*.test.{ts,tsx}',
          'src/**/*.d.ts',
          'src/vite-env.d.ts',
          'src/main.tsx',
          'src/mermaid-sandbox-main.ts',
          // The demo layer, never in the release build: its routes are held
          // to the app's by src/demo/router.test.ts, its pages by
          // e2e/demo.spec.ts
          'src/demo/**',
        ],
        thresholds: {
          lines: 100,
          functions: 100,
          branches: 100,
          statements: 100,
        },
      },
    },
    server: {
      proxy: {
        // Dev: proxy to termote serve mode (no rewrite, routes are /api/mux/*)
        '/api/mux': {
          target: 'http://127.0.0.1:7680',
          ws: true,
        },
        // A machine's routes, forwarded by the server (streams included)
        '/api/machines': {
          target: 'http://127.0.0.1:7680',
          ws: true,
        },
      },
    },
  }
})
