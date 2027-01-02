// Tests for scripts/check-site-locales.mjs, CI's check of the languages of the
// built website: a small site that passes, then one broken in each way the
// check must refuse. Usage: make test-site-locales
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

const ROOT = dirname(dirname(fileURLToPath(import.meta.url)))
const SCRIPT = join(ROOT, 'scripts/check-site-locales.mjs')
const SITE = 'https://termote.ohnice.app'
const WORK = mkdtempSync(join(tmpdir(), 'check-site-locales-'))
after(() => rmSync(WORK, { recursive: true, force: true }))

function write(root, file, text) {
  mkdirSync(dirname(join(root, file)), { recursive: true })
  writeFileSync(join(root, file), text)
}

// The sources: the website's own modules with a third language, whose docs are
// not translated, and one docs page beside the pages each language has
function makeSources(name, docs) {
  const src = join(WORK, name)
  const own = (file) => readFileSync(join(ROOT, 'website/src', file), 'utf8')
  const list = /export const LOCALES = \[[^\]]*\];/
  assert.match(own('locales.mjs'), list)
  const locales = `export const LOCALES = [
  { prefix: "", lang: "en", label: "English", docs: true },
  { prefix: "vi", lang: "vi", label: "Tiếng Việt", docs: true },
  { prefix: "zh-cn", lang: "zh-CN", label: "简体中文", docs: ${docs} },
];`
  write(src, 'website/src/locales.mjs', own('locales.mjs').replace(list, locales))
  for (const file of ['archived.mjs', 'site-pages.mjs']) write(src, `website/src/${file}`, own(file))
  for (const dir of ['', 'vi/', 'zh-cn/']) {
    write(src, `website/src/content/docs/${dir}index.mdx`, '')
    for (const page of ['download', 'themes']) write(src, `website/src/pages/${dir}${page}.astro`, '')
  }
  for (const dir of ['', 'vi/']) {
    for (const page of ['usage/files', '0.x/index']) write(src, `website/src/content/docs/${dir}${page}.mdx`, '')
    write(src, `website/src/pages/${dir}usage/files-changes.astro`, '')
  }
  return src
}
const SRC = makeSources('src', false)

const PREFIX = { en: '', vi: '/vi', 'zh-CN': '/zh-cn' }
const ALL = Object.keys(PREFIX)
const TRANSLATED_DOCS = ['en', 'vi']
const NOINDEX = '<meta name="robots" content="noindex, follow"/>'

// A page as the website writes one; langs: the languages it has a file in
function page(lang, path, { langs = ALL, head = '', body = '' } = {}) {
  const url = SITE + (langs.includes(lang) ? PREFIX[lang] : '') + path
  const alternates = langs.map((l) => `<link rel="alternate" hreflang="${l}" href="${SITE}${PREFIX[l]}${path}"/>`)
  const options = ALL.map((l) => `<option value="${PREFIX[l]}${path}">${l}</option>`)
  return `<!DOCTYPE html><html lang="${lang}"><head><link rel="canonical" href="${url}"/>${alternates.join('')}
<link rel="alternate" hreflang="x-default" href="${SITE}${path}"/><meta property="og:url" content="${url}"/>${head}
<script>const a = '<a href="/not-a-link/">'</script></head>
<body><starlight-lang-select><select>${options.join('')}</select></starlight-lang-select>
<select><option value="/0.x/not-the-language-picker/">0.x</option></select>${body}</body></html>`
}

const sitemapEntry = (path, langs, page) =>
  `<url><loc>${SITE}${path}</loc>${langs
    .map((l) => `<xhtml:link rel="alternate" hreflang="${l}" href="${SITE}${PREFIX[l]}${page}"/>`)
    .join('')}</url>`

function goodSite() {
  const files = {
    '404.html': `<html lang="en"><head><link rel="canonical" href="${SITE}/404/"/></head><body>
<starlight-lang-select><option value="/vi/404/">vi</option></starlight-lang-select></body></html>`,
    'demo/index.html': '<html lang="en"><body><a href="/anything/">app</a></body></html>',
    'themes/nord.json': '{}',
  }
  const entries = [sitemapEntry('/demo/', [], '')]
  for (const [lang, prefix] of Object.entries(PREFIX)) {
    const dir = prefix && `${prefix.slice(1)}/`
    const body = `<a href="${prefix}/usage/files/#top">Files</a> <a href="/demo/">Demo</a> <a href="/themes/nord.json">Nord</a>
<a href="https://example.com/gone/">elsewhere</a> <a href="mailto:a@b.c">mail</a> <a href="#here">here</a>`
    files[`${dir}index.html`] = page(lang, '/', { body })
    for (const own of ['download', 'themes']) files[`${dir}${own}/index.html`] = page(lang, `/${own}/`)
    files[`${dir}usage/files/index.html`] = page(lang, '/usage/files/', { langs: TRANSLATED_DOCS })
    files[`${dir}0.x/index.html`] = page(lang, '/0.x/', { langs: TRANSLATED_DOCS, head: NOINDEX })
    for (const path of ['/', '/download/', '/themes/']) entries.push(sitemapEntry(prefix + path, ALL, path))
    if (!TRANSLATED_DOCS.includes(lang)) continue
    entries.push(sitemapEntry(`${prefix}/usage/files/`, TRANSLATED_DOCS, '/usage/files/'))
    files[`${dir}usage/files-changes/index.html`] = `<html lang="${lang}"><head>${NOINDEX}
<link rel="canonical" href="${SITE}${prefix}/usage/files/"><meta http-equiv="refresh" content="0; url=${prefix}/usage/files/"></head></html>`
  }
  files['sitemap-0.xml'] = `<?xml version="1.0"?><urlset>\n${entries.join('\n')}\n</urlset>`
  return files
}

let sites = 0
function run(files, src = SRC) {
  const dir = join(WORK, `site-${sites++}`)
  for (const [file, text] of Object.entries(files)) write(dir, file, text)
  return spawnSync(process.execPath, [SCRIPT, dir, src], { encoding: 'utf8' })
}

// change breaks the good site in place. Each expected problem must be
// reported and no other, so that no rule stands in for a missing one.
function refuses(name, change, ...expected) {
  test(`refuses ${name}`, () => {
    const files = goodSite()
    change(files)
    const { status, stderr } = run(files)
    assert.equal(status, 1, stderr)
    const problems = stderr.split('\n\n')[0].split('\n')
    for (const want of expected) assert.ok(problems.some((p) => want.test(p)), `no ${want} in:\n${stderr}`)
    for (const p of problems) assert.ok(expected.some((want) => want.test(p)), `unexpected: ${p}`)
  })
}

const edit = (file, from, to) => (files) => {
  const changed = files[file].replace(from, to)
  assert.notEqual(changed, files[file], `nothing to change in ${file}`)
  files[file] = changed
}
const FALLBACK = 'zh-cn/usage/files/index.html'

test('a site whose untranslated pages point to the English ones passes', () => {
  const { status, stdout, stderr } = run(goodSite())
  assert.equal(status, 0, stderr)
  assert.match(stdout, /en 7 pages; vi 6 pages; zh-CN 5 pages, 2 of them in English/)
  assert.doesNotMatch(stdout, /::warning::/)
})

test('a page missing from translated docs is a warning', () => {
  const { status, stdout, stderr } = run(goodSite(), makeSources('src-docs', true))
  assert.equal(status, 0, stderr)
  assert.match(stdout, /::warning::2 docs page\(s\) have no 简体中文 text/)
})

refuses(
  'an untranslated page that names itself as canonical',
  edit(FALLBACK, `rel="canonical" href="${SITE}/usage`, `rel="canonical" href="${SITE}/zh-cn/usage`),
  /^\/zh-cn\/usage\/files\/: is not translated: its canonical must be https:\/\/termote\.ohnice\.app\/usage\/files\//,
)
refuses(
  'an untranslated page with its own og:url',
  edit(FALLBACK, `og:url" content="${SITE}/usage`, `og:url" content="${SITE}/zh-cn/usage`),
  /^\/zh-cn\/usage\/files\/: is not translated: its og:url must be/,
)
refuses(
  'an untranslated page with a noindex',
  edit(FALLBACK, '</head>', `${NOINDEX}</head>`),
  /^\/zh-cn\/usage\/files\/: is not translated: a noindex/,
)
refuses(
  'an untranslated page in the sitemap',
  edit('sitemap-0.xml', '</urlset>', `${sitemapEntry('/zh-cn/usage/files/', [], '')}</urlset>`),
  /^\/zh-cn\/usage\/files\/: is not translated, and is in the sitemap/,
  /^the sitemap: names \S+\/zh-cn\/usage\/files\/, whose canonical is/,
)
refuses(
  'a translated page with another canonical',
  edit('vi/usage/files/index.html', `rel="canonical" href="${SITE}/vi`, `rel="canonical" href="${SITE}`),
  /^\/vi\/usage\/files\/: its canonical is/,
  /names \S+\/vi\/usage\/files\/(?: for vi)?, whose canonical is/,
)
refuses(
  'a translated page missing from the sitemap',
  (files) => edit('sitemap-0.xml', `${sitemapEntry('/vi/download/', ALL, '/download/')}\n`, '')(files),
  /^\/vi\/download\/: is not in the sitemap/,
)
for (const path of ['/', '/download/', '/themes/']) {
  refuses(
    `a language without a page of its own at ${path}`,
    (files) => {
      const url = `${SITE}/zh-cn${path}`
      delete files[`zh-cn${path}index.html`]
      for (const file of Object.keys(files)) {
        files[file] = files[file]
          .replace(sitemapEntry(`/zh-cn${path}`, ALL, path), '')
          .replaceAll(`<link rel="alternate" hreflang="zh-CN" href="${url}"/>`, '')
          .replaceAll(`<xhtml:link rel="alternate" hreflang="zh-CN" href="${url}"/>`, '')
          .replaceAll(`<option value="/zh-cn${path}">zh-CN</option>`, '')
      }
    },
    new RegExp(`^/zh-cn${path}: 简体中文 needs a page of its own here`),
    new RegExp(`^/zh-cn${path}: has a source file but is not in the site`),
  )
}
refuses(
  "a head that names an untranslated page as a page's translation",
  edit(
    'usage/files/index.html',
    '</head>',
    `<link rel="alternate" hreflang="zh-CN" href="${SITE}/zh-cn/usage/files/"/></head>`,
  ),
  /^\/usage\/files\/: names \S+\/zh-cn\/usage\/files\/ for zh-CN, whose canonical is/,
)
refuses(
  "a sitemap that names an untranslated page as a page's translation",
  edit(
    'sitemap-0.xml',
    sitemapEntry('/usage/files/', TRANSLATED_DOCS, '/usage/files/'),
    sitemapEntry('/usage/files/', ALL, '/usage/files/'),
  ),
  /^the sitemap's \S+\/usage\/files\/: names \S+\/zh-cn\/usage\/files\/ for zh-CN, whose canonical is/,
)
refuses(
  'a head that names a page the site does not have',
  edit('404.html', '</head>', `<link rel="alternate" hreflang="vi" href="${SITE}/vi/404/"/></head>`),
  /^\/404\.html: names \S+\/vi\/404\/ for vi, which is not a page/,
)
refuses(
  'a head that names a page for another language',
  edit('download/index.html', 'hreflang="vi"', 'hreflang="zh-CN"'),
  /^\/download\/: names \S+\/vi\/download\/ for zh-CN, which is in vi/,
)
refuses(
  'a sitemap with a page the site does not have',
  edit('sitemap-0.xml', '</urlset>', `${sitemapEntry('/gone/', [], '')}</urlset>`),
  /^the sitemap: names \S+\/gone\/, which is not a page/,
)
refuses(
  'a site without a sitemap',
  (files) => delete files['sitemap-0.xml'],
  /: no sitemap/,
  /: is not in the sitemap/,
)
refuses(
  'a folder of a language that is not in the list',
  (files) => {
    files['ja/themes.json'] = '{}'
  },
  /^\/ja\/: looks like a language/,
)
refuses(
  'a page without a source file',
  (files) => {
    files['usage/new/index.html'] = '<html lang="en"></html>'
  },
  /^\/usage\/new\/: has no source file/,
)
refuses(
  'a link to a page the site does not have',
  edit(FALLBACK, '</body>', '<a href="../changes/">Changes</a></body>'),
  /^\/zh-cn\/usage\/files\/: links to \/zh-cn\/usage\/changes\/, which is not in the site/,
)
refuses(
  'a link in the wrong case',
  edit('index.html', '/themes/nord.json', '/themes/Nord.json'),
  /^\/: links to \/themes\/Nord\.json/,
)
refuses(
  'a page that sends a reader to one the site does not have',
  edit('vi/usage/files-changes/index.html', 'url=/vi/usage/files/', 'url=/vi/usage/gone/'),
  /^\/vi\/usage\/files-changes\/: links to \/vi\/usage\/gone\//,
)
refuses(
  'a language picker that offers a page the site does not have',
  edit('usage/files/index.html', 'value="/zh-cn/usage/files/"', 'value="/zh-cn/usage/file/"'),
  /^\/usage\/files\/: offers \/zh-cn\/usage\/file\//,
)

test('wrong arguments and a missing folder are not a pass', () => {
  assert.equal(spawnSync(process.execPath, [SCRIPT]).status, 2)
  assert.equal(spawnSync(process.execPath, [SCRIPT, join(WORK, 'none'), SRC]).status, 2)
})
