// Tests for scripts/i18n-status.mjs, which says what is left to translate and
// holds a release for it: a small repository with a third language, broken in
// each way the release must refuse, then this repository's own texts.
// Usage: make test-i18n-status
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { desktopFileProblem, desktopTextProblems, messageProblems, siteTextProblems } from '../scripts/i18n-rules.mjs'

const ROOT = dirname(dirname(fileURLToPath(import.meta.url)))
const SCRIPT = join(ROOT, 'scripts/i18n-status.mjs')
const WORK = mkdtempSync(join(tmpdir(), 'i18n-status-'))
after(() => rmSync(WORK, { recursive: true, force: true }))

const MESSAGES = 'pwa/src/i18n/messages'
const TEXTS = 'desktop/internal/core/texts'
const json = (value) => JSON.stringify(value, null, 2)

const INDEX = `import chat from './chat'
import dialogs from './dialogs'

export default {
  ...chat,
  ...dialogs,
}
`
const area = (texts, locale) =>
  locale === 'en'
    ? `export default ${json(texts)} as const\n`
    : `import type en from '../en/chat'\n\nexport default ${json(texts)} satisfies Record<string, string>\n`

// Every text of the small repository, by language
const CHAT = {
  en: {
    'chat.hello': 'Hello {name}',
    'chat.keys': 'Press <kbd>Esc</kbd>',
    'chat.n_one': 'One file',
    'chat.n_other': '{count} files',
  },
  vi: { 'chat.hello': 'Chào {name}', 'chat.keys': 'Nhấn <kbd>Esc</kbd>', 'chat.n_other': '{count} tệp' },
  ja: { 'chat.hello': '{name}さん', 'chat.keys': '<kbd>Esc</kbd>を押す', 'chat.n_other': '{count}件' },
}
const DONE = { en: 'Done', vi: 'Xong', ja: '完了' }
const DESKTOP = {
  en: { native: { quit: 'Quit %s', page: 'Run <code>termote</code>' }, notify: { done: 'Done' } },
  vi: { native: { quit: 'Thoát %s', page: 'Chạy <code>termote</code>' }, notify: { done: 'Xong' } },
  ja: { native: { quit: '%sを終了', page: '<code>termote</code>を実行' }, notify: { done: '完了' } },
}
const FOOTER = {
  en: { by: 'By {author}', card: { dark: 'Dark' } },
  vi: { by: 'Của {author}', card: { dark: 'Tối' } },
  ja: { by: '作者: {author}', card: { dark: 'ダーク' } },
}
const PAGES = [
  ['content/docs', 'index.mdx', '#'],
  ['pages', 'download.astro', '//'],
  ['pages', 'themes.astro', '//'],
]

let count = 0

// A repository with every text of Japanese there and stamped, which offers it
// in the app and on the website unless said otherwise
function makeRepo({ app = true, site = true } = {}) {
  const root = join(WORK, `repo-${++count}`)
  const write = (file, text) => {
    mkdirSync(dirname(join(root, file)), { recursive: true })
    writeFileSync(join(root, file), text)
  }
  const read = (file) => readFileSync(join(root, file), 'utf8')
  const edit = (file, from, to) => {
    assert.ok(read(file).includes(from), `${file} has no ${from}`)
    write(file, read(file).replace(from, () => to))
  }
  const run = (...args) => {
    const { status, stdout, stderr } = spawnSync(process.execPath, [SCRIPT, '--root', root, ...args], {
      encoding: 'utf8',
    })
    return { status, stdout, stderr, all: stdout + stderr }
  }

  const offered = app ? ['en', 'vi', 'ja'] : ['en', 'vi']
  write(
    'pwa/src/i18n/languages.ts',
    `export const LANGUAGES = { en: {}, vi: {}, ja: {} } as const
export type Locale = keyof typeof LANGUAGES
export const LOCALES: readonly Locale[] = ${json(offered)}
`,
  )
  const words = {}
  for (const locale of ['en', 'vi', 'ja']) {
    write(`${MESSAGES}/${locale}/index.ts`, INDEX)
    write(`${MESSAGES}/${locale}/chat.ts`, area(CHAT[locale], locale))
    write(`${MESSAGES}/${locale}/dialogs.ts`, area({ 'dialogs.notify.done': DONE[locale] }, locale))
    write(`${TEXTS}/${locale}.json`, json(DESKTOP[locale]))
    words[locale] = { done: DONE[locale] }
  }
  const table = json(words).replace(/\n/g, '\n  ')
  write('pwa/public/notify-sw.js', `;(() => {\n  const TEXT = ${table}\n  self.x = TEXT\n})()\n`)
  const rows = [
    { prefix: '', lang: 'en' },
    { prefix: 'vi', lang: 'vi' },
    ...(site ? [{ prefix: 'ja', lang: 'ja' }] : []),
  ]
  write('website/src/locales.mjs', `export const LOCALES = ${json(rows)};\n`)
  write('website/src/site-pages.mjs', readFileSync(join(ROOT, 'website/src/site-pages.mjs'), 'utf8'))
  write('website/src/texts/footer.mjs', `export const FOOTER = ${json(FOOTER)};\n`)
  write('website/src/texts/texts.mjs', 'export const fill = (text) => text;\n')
  write('website/src/texts/texts.test.mjs', 'throw new Error("a test was run");\n')
  for (const [folder, page, comment] of PAGES) {
    write(`website/src/${folder}/${page}`, `---\ntitle: ${page}\n---\n`)
    const hash = createHash('sha256').update(read(`website/src/${folder}/${page}`)).digest('hex')
    const mark = `${comment} translation-source: ../${page} sha256:${hash}`
    for (const { prefix } of rows.slice(1))
      write(`website/src/${folder}/${prefix}/${page}`, `---\n${mark}\ntitle: x\n---\n`)
  }
  for (const locale of ['vi', 'ja']) assert.equal(run('--stamp', locale, '--all').status, 0)
  return { root, write, read, edit, run }
}

// The release refuses the repository, for exactly these: [language, id, why]
function refuses(repo, ...wanted) {
  const { status, stderr } = repo.run('--release')
  assert.equal(status, 1, stderr)
  const held = stderr.split('\n').filter((line) => line.startsWith('  '))
  assert.equal(held.length, wanted.length, stderr)
  for (const [locale, id, why] of wanted) {
    const line = held.find((l) => l.startsWith(`  ${locale} ${id} (`))
    assert.ok(line?.includes(why), `${locale} ${id} ${why}\n${stderr}`)
  }
}
function passes(repo) {
  const { status, all } = repo.run('--release')
  assert.equal(status, 0, all)
}

// The report's lines of a language
function linesOf(repo, locale) {
  const { status, stdout, stderr } = repo.run()
  assert.equal(status, 0, stderr)
  const lines = stdout.split('\n')
  const start = lines.indexOf(locale)
  assert.ok(start >= 0, stdout)
  const end = lines.findIndex((line, i) => i > start && !line.startsWith(' '))
  return lines.slice(start + 1, end).map((line) => line.trim().replace(/ +/g, ' '))
}
const says = (repo, locale, line) => {
  const lines = linesOf(repo, locale)
  assert.ok(lines.includes(line), `${line}\n${lines.join('\n')}`)
}

test('a complete language holds no release', () => {
  const repo = makeRepo()
  passes(repo)
  says(repo, 'ja', 'app 4 texts: 0 missing, 0 outdated, 0 unstamped, 0 broken')
  says(repo, 'ja', 'pages 3 texts: 0 missing, 0 outdated, 0 unstamped, 0 broken')
})

test('a missing text of an offered language holds the release, wherever it is', () => {
  const cases = [
    [`${MESSAGES}/ja/chat.ts`, '"chat.hello"', '// "chat.hello"', 'app/chat.hello'],
    [`${MESSAGES}/ja/chat.ts`, '"chat.n_other"', '// "chat.n_other"', 'app/chat.n_other'],
    ['pwa/public/notify-sw.js', '"done": "完了"', '', 'worker/done'],
    [`${TEXTS}/ja.json`, '"quit": "%sを終了",', '', 'desktop/native.quit'],
    ['website/src/texts/footer.mjs', '"dark": "ダーク"', '', 'website/FOOTER.card.dark'],
  ]
  for (const [file, from, to, id] of cases) {
    const repo = makeRepo()
    repo.edit(file, from, to)
    refuses(repo, ['ja', id, 'missing'])
  }
  const repo = makeRepo()
  rmSync(join(repo.root, 'website/src/pages/ja/themes.astro'))
  rmSync(join(repo.root, `${TEXTS}/ja.json`))
  refuses(
    repo,
    ['ja', 'pages/pages/themes.astro', 'missing'],
    ['ja', 'desktop/native.quit', 'missing'],
    ['ja', 'desktop/native.page', 'missing'],
    ['ja', 'desktop/notify.done', 'missing'],
  )
})

test('an area the catalog does not put together is missing', () => {
  const repo = makeRepo()
  repo.edit(`${MESSAGES}/ja/index.ts`, '  ...dialogs,\n', '')
  refuses(repo, ['ja', 'app/dialogs.notify.done', 'missing'])
})

test('a changed English text holds the release until its translation is stamped', () => {
  const cases = [
    [`${MESSAGES}/en/chat.ts`, 'Hello {name}', 'Hi {name}', 'app/chat.hello'],
    [`${TEXTS}/en.json`, 'Quit %s', 'Close %s', 'desktop/native.quit'],
    ['website/src/texts/footer.mjs', '"Dark"', '"Dark theme"', 'website/FOOTER.card.dark'],
    ['website/src/content/docs/index.mdx', 'title', 'heading', 'pages/content/docs/index.mdx'],
  ]
  for (const [file, from, to, id] of cases) {
    const repo = makeRepo()
    repo.edit(file, from, to)
    refuses(repo, ['ja', id, 'outdated'])
    assert.equal(repo.run('--stamp', 'ja', id).status, 0)
    passes(repo)
    // Vietnamese is as late, and only named
    says(repo, 'vi', `outdated ${id}`)
  }
})

test('a text nobody stamped holds the release', () => {
  const repo = makeRepo()
  repo.edit(`${MESSAGES}/ja/source.json`, '"chat.hello"', '"chat.other"')
  repo.edit('website/src/pages/ja/themes.astro', 'translation-source', 'source')
  refuses(repo, ['ja', 'app/chat.hello', 'unstamped'], ['ja', 'pages/pages/themes.astro', 'unstamped'])
})

test("a worker word that is not the app's holds the release", () => {
  const repo = makeRepo()
  repo.edit('pwa/public/notify-sw.js', '完了', '終了')
  refuses(repo, ['ja', 'worker/done', 'outdated'])
  const { status, stderr } = repo.run('--stamp', 'ja', 'worker/done')
  assert.equal(status, 1)
  assert.ok(stderr.includes("differs from the app's dialogs.notify.done"), stderr)
})

test('late Vietnamese is named and holds no release', () => {
  const repo = makeRepo()
  repo.edit(`${MESSAGES}/en/chat.ts`, 'Hello {name}', 'Hi {name}')
  repo.run('--stamp', 'ja', 'app/chat.hello')
  repo.edit(`${MESSAGES}/vi/source.json`, '"chat.keys"', '"chat.other"')
  repo.edit(`${MESSAGES}/vi/chat.ts`, '"chat.n_other"', '// "chat.n_other"')
  passes(repo)
  says(repo, 'vi', 'app 4 texts: 1 missing, 1 outdated, 1 unstamped, 0 broken')
})

test('a new text with English and Vietnamese alone holds only the other languages', () => {
  const add = (repo) => {
    repo.edit(`${MESSAGES}/en/chat.ts`, '{\n', '{\n  "chat.new": "New",\n')
    repo.edit(`${MESSAGES}/vi/chat.ts`, '{\n', '{\n  "chat.new": "Mới",\n')
  }
  const three = makeRepo()
  add(three)
  refuses(three, ['ja', 'app/chat.new', 'missing'])
  const two = makeRepo({ app: false, site: false })
  add(two)
  passes(two)
  says(two, 'vi', 'unstamped app/chat.new')
})

test('a language not offered yet is named and holds no release', () => {
  const repo = makeRepo({ app: false, site: false })
  repo.edit(`${MESSAGES}/ja/chat.ts`, '"chat.hello"', '// "chat.hello"')
  repo.edit(`${TEXTS}/en.json`, 'Quit %s', 'Close %s')
  passes(repo)
  says(repo, 'ja', 'app 4 texts: 1 missing, 0 outdated, 0 unstamped, 0 broken (not offered)')
  says(repo, 'ja', 'desktop 3 texts: 0 missing, 1 outdated, 0 unstamped, 0 broken (not offered)')
  // Offered on the website alone: only the website's texts hold
  const site = makeRepo({ app: false })
  site.edit(`${MESSAGES}/ja/chat.ts`, '"chat.hello"', '// "chat.hello"')
  passes(site)
  site.edit('website/src/texts/footer.mjs', '"Dark"', '"Dark theme"')
  refuses(site, ['ja', 'website/FOOTER.card.dark', 'outdated'])
})

test('a broken text holds the release in every language, offered or not', () => {
  const chat = (locale) => `${MESSAGES}/${locale}/chat.ts`
  const footer = 'website/src/texts/footer.mjs'
  const worker = 'pwa/public/notify-sw.js'
  const cases = [
    // A lost placeholder, an added tag, tags turned around
    [chat('vi'), '{name}', 'bạn', 'vi', 'app/chat.hello', 'placeholders: none, English: {name}'],
    [chat('ja'), '{name}', '<b>{name}</b>', 'ja', 'app/chat.hello', 'tags: </b> <b>, English: none'],
    [chat('ja'), '<kbd>Esc</kbd>', '</kbd>Esc<kbd>', 'ja', 'app/chat.keys', 'closes no open tag'],
    [chat('vi'), '"chat.hello"', '"chat.nope": "x", "chat.hello"', 'vi', 'app/chat.nope', 'not an English key'],
    [chat('vi'), 'Chào {name}', ' ', 'vi', 'app/chat.hello', 'empty'],
    [chat('en'), 'Hello {name}', '', 'en', 'app/chat.hello', 'empty'],
    [worker, '"done": "Xong"', '"done": "Xong", "nope": "x"', 'vi', 'worker/nope', 'not an English key'],
    // A verb too many, a tag in a page, a key twice
    [`${TEXTS}/vi.json`, 'Thoát %s', 'Thoát %s %s', 'vi', 'desktop/native.quit', 'verbs'],
    [`${TEXTS}/ja.json`, 'を実行', 'を<b>実行</b>', 'ja', 'desktop/native.page', 'tags'],
    [`${TEXTS}/ja.json`, '"quit"', '"quit": "%s", "quit"', 'ja', 'desktop/ja.json', '"quit" twice'],
    [footer, 'Của {author}', 'Của <b>{author}</b>', 'vi', 'website/FOOTER.by', 'HTML'],
    [footer, 'Của {author}', 'Của {autor}', 'vi', 'website/FOOTER.by', 'placeholders'],
  ]
  for (const [file, from, to, locale, id, why] of cases) {
    const repo = makeRepo({ app: false, site: false })
    repo.edit(file, from, to)
    const { status, stderr } = repo.run('--release')
    assert.equal(status, 1, `${id}: ${to}`)
    const line = stderr.split('\n').find((l) => l.startsWith(`  ${locale} ${id} (`))
    assert.ok(line?.includes(why), `${id}: ${why}\n${stderr}`)
  }
})

test('a plural form is asked for where the language has it', () => {
  const repo = makeRepo()
  // Spanish has "one", Japanese and Vietnamese do not
  repo.write(`${MESSAGES}/es/index.ts`, INDEX)
  repo.write(`${MESSAGES}/es/chat.ts`, area({ 'chat.n_other': '{count} archivos' }, 'es'))
  repo.write(`${MESSAGES}/es/dialogs.ts`, area({}, 'es'))
  says(repo, 'es', 'missing app/chat.n_one')
  passes(repo)
})

test('a file that cannot be read never passes', () => {
  for (const [file, text] of [
    [`${MESSAGES}/ja/source.json`, '<<<<<<< HEAD'],
    [`${MESSAGES}/ja/chat.ts`, 'export default {'],
    [`${TEXTS}/ja.json`, '{'],
    ['pwa/public/notify-sw.js', 'const TEXT = {}'],
    ['website/src/texts/new.mjs', 'export const NEW = { vi: {} }'],
  ]) {
    const repo = makeRepo()
    repo.write(file, text)
    assert.equal(repo.run('--release').status, 2, file)
  }
})

test('export, translate, stamp', () => {
  const repo = makeRepo()
  repo.edit(`${MESSAGES}/en/chat.ts`, 'Hello {name}', 'Hi {name}')
  repo.edit(`${MESSAGES}/en/chat.ts`, '{\n', '{\n  "chat.new": "New",\n')
  repo.edit(`${TEXTS}/en.json`, 'Quit %s', 'Close %s')
  repo.edit('website/src/pages/themes.astro', 'title', 'heading')
  const { status, stdout } = repo.run('--export', 'ja')
  assert.equal(status, 0)
  const pending = JSON.parse(stdout)
  assert.equal(pending.locale, 'ja')
  assert.deepEqual(
    pending.texts.map(({ id, state, file, english, translation }) => [id, state, file, english, translation]),
    [
      ['app/chat.new', 'missing', `${MESSAGES}/ja/chat.ts`, 'New', null],
      ['app/chat.hello', 'outdated', `${MESSAGES}/ja/chat.ts`, 'Hi {name}', '{name}さん'],
      ['desktop/native.quit', 'outdated', `${TEXTS}/ja.json`, 'Close %s', '%sを終了'],
      ['pages/pages/themes.astro', 'outdated', 'website/src/pages/ja/themes.astro', undefined, null],
    ],
  )
  const file = join(repo.root, 'ja.pending.json')
  writeFileSync(file, stdout)
  // Translated but for the new text; another English changes meanwhile
  repo.edit(`${MESSAGES}/ja/chat.ts`, '{name}さん', 'やあ、{name}さん')
  repo.edit(`${TEXTS}/en.json`, 'Close %s', 'Exit %s')
  const first = repo.run('--stamp', 'ja', '--from', file)
  assert.equal(first.status, 1)
  assert.ok(first.stdout.startsWith('2 texts of ja stamped'), first.stdout)
  assert.ok(first.stderr.includes('app/chat.new: no translation'), first.stderr)
  assert.ok(first.stderr.includes('desktop/native.quit: its English changed after the export'), first.stderr)
  refuses(repo, ['ja', 'app/chat.new', 'missing'], ['ja', 'desktop/native.quit', 'outdated'])
  repo.edit(`${MESSAGES}/ja/chat.ts`, '{\n', '{\n  "chat.new": "新規",\n')
  assert.equal(repo.run('--stamp', 'ja', 'app/chat.new', 'desktop/native.quit').status, 0)
  passes(repo)
})

test('an old translation kept for a new English is said', () => {
  const repo = makeRepo()
  repo.edit(`${MESSAGES}/en/chat.ts`, 'Hello {name}', 'Hi {name}')
  const file = join(repo.root, 'ja.pending.json')
  writeFileSync(file, repo.run('--export', 'ja').stdout)
  const { status, stdout } = repo.run('--stamp', 'ja', '--from', file)
  assert.equal(status, 0)
  assert.ok(stdout.includes('1 of them keep the translation of the older English'), stdout)
})

test('a stamp is refused for a text that is broken, missing or unknown', () => {
  const repo = makeRepo()
  const before = repo.read(`${MESSAGES}/ja/source.json`)
  repo.edit(`${MESSAGES}/ja/chat.ts`, '{name}', '')
  repo.edit(`${MESSAGES}/ja/chat.ts`, '"chat.keys"', '// "chat.keys"')
  const { status, stderr } = repo.run('--stamp', 'ja', 'app/chat.hello', 'app/chat.keys', 'app/chat.nope')
  assert.equal(status, 1)
  assert.ok(stderr.includes('app/chat.hello: placeholders'), stderr)
  assert.ok(stderr.includes('app/chat.keys: no translation'), stderr)
  assert.ok(stderr.includes('app/chat.nope: no such text'), stderr)
  assert.equal(repo.read(`${MESSAGES}/ja/source.json`), before)
})

test('the stamps are a sorted line each, without what English dropped', () => {
  const repo = makeRepo()
  repo.edit(`${MESSAGES}/ja/source.json`, '{\n', '{\n  "chat.gone": "00000000",\n')
  repo.run('--stamp', 'ja', 'app/chat.hello')
  const lines = repo.read(`${MESSAGES}/ja/source.json`).trimEnd().split('\n').slice(1, -1)
  assert.deepEqual(lines, [...lines].sort())
  assert.equal(lines.length, 4)
  for (const line of lines) assert.match(line, /^ {2}"[\w.]+": "[0-9a-f]{8}",?$/)
  // The desktop app would take a stamp file beside its texts for a language
  assert.ok(existsSync(join(repo.root, `${TEXTS}/source/ja.json`)))
})

test('usage', () => {
  const repo = makeRepo()
  for (const args of [
    ['--nope'],
    ['--export'],
    ['--export', 'en'],
    ['--export', '../vi'],
    ['--export', ''],
    ['--stamp', 'ja'],
    ['--stamp', 'ja', '--all', 'app/chat.hello'],
    ['--release', '--all'],
    ['--release', 'app/chat.hello'],
    ['--release', '--export', 'ja'],
  ])
    assert.equal(repo.run(...args).status, 2, args.join(' '))
})

test("the desktop app's texts are refused as its own test refuses them", () => {
  const cases = JSON.parse(readFileSync(join(ROOT, 'desktop/internal/core/testdata/text-cases.json'), 'utf8'))
  assert.ok(cases.texts.length > 0 && cases.files.length > 0)
  for (const { name, key, english, text, ok } of cases.texts)
    assert.equal(desktopTextProblems(key, english, text).length === 0, ok, `${name}: ${text}`)
  for (const { name, source, ok } of cases.files) assert.equal(desktopFileProblem(source) === undefined, ok, name)
})

test('what the messages and the website words may hold', () => {
  assert.deepEqual(messageProblems('a < b, <id|label>', 'b > a, <id|nhãn>'), [])
  assert.deepEqual(messageProblems('{a} {b}', '{b} {a}'), [])
  assert.notDeepEqual(messageProblems('{a}', '{a} {a}'), [])
  assert.notDeepEqual(messageProblems('x', 1), [])
  assert.deepEqual(siteTextProblems('1 < 2', '2 > 1'), [])
  assert.notDeepEqual(siteTextProblems('a', 'a &amp; b'), [])
})

// Late texts are for the release to refuse; a broken one is wrong today
test("no text of this repository's own is broken", () => {
  const { status, stdout, stderr } = spawnSync(process.execPath, [SCRIPT], { encoding: 'utf8' })
  assert.equal(status, 0, stderr)
  assert.match(stdout, /^ {2}app /m)
  assert.doesNotMatch(stdout, /[1-9]\d* broken/, stdout)
})
