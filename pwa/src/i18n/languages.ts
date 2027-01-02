// The languages the PWA is written in: what the app needs to know of each,
// and which of them it offers. Another language is its messages
// (messages/<locale>/index.ts) and a row here; nothing else names one.
// Imported by vite.config.ts too, so it reads nothing of the build.

interface Language {
  // In the language itself, as Settings lists it
  name: string
  // The same where there is little room (the welcome screen's switch)
  shortName: string
  // Before the path of the website's own pages (the theme library)
  sitePrefix: string
  // Before the path of its docs, written in English and Vietnamese only: ''
  // (the English page) for any other language
  docsPrefix: '' | '/vi'
  // Between a name and what it is, where the code joins the two
  colon: ': ' | '：'
  // Between two sentences the code joins: none after a full-width 。
  sentenceGap: ' ' | ''
  // Ends a sentence the code goes on after
  stop: '. ' | '。'
  // Between the facts of a line
  comma: ', ' | '，'
  // Between the names of a list
  listComma: ', ' | '、'
  // Between parts that hold commas themselves
  semicolon: '; ' | '；'
  // Around what follows a name: "name (x)"
  parens: readonly [' (', ')'] | readonly ['（', '）']
  // Around a name the code puts in quotes
  quotes: readonly ['"', '"'] | readonly ['“', '”']
  // Chinese characters and Latin letters or digits stand apart: a message's
  // {name} gets a space where its value meets the other script
  spacesLatin: boolean
  // What the Excalidraw editor calls it
  drawingCode: string
  // What the server words an alert webhook in, which knows only these two
  webhookLang: 'en' | 'vi'
}

// Every language with a catalog, offered or not
export const LANGUAGES = {
  en: {
    name: 'English',
    shortName: 'EN',
    sitePrefix: '',
    docsPrefix: '',
    colon: ': ',
    sentenceGap: ' ',
    stop: '. ',
    comma: ', ',
    listComma: ', ',
    semicolon: '; ',
    parens: [' (', ')'],
    quotes: ['"', '"'],
    spacesLatin: false,
    drawingCode: 'en',
    webhookLang: 'en',
  },
  vi: {
    name: 'Tiếng Việt',
    shortName: 'VI',
    sitePrefix: '/vi',
    docsPrefix: '/vi',
    colon: ': ',
    sentenceGap: ' ',
    stop: '. ',
    comma: ', ',
    listComma: ', ',
    semicolon: '; ',
    parens: [' (', ')'],
    quotes: ['"', '"'],
    spacesLatin: false,
    drawingCode: 'vi-VN',
    webhookLang: 'vi',
  },
  'zh-CN': {
    name: '简体中文',
    shortName: '中文',
    // The website has no pages in it yet: the English ones
    sitePrefix: '',
    docsPrefix: '',
    colon: '：',
    sentenceGap: '',
    stop: '。',
    comma: '，',
    listComma: '、',
    semicolon: '；',
    parens: ['（', '）'],
    quotes: ['“', '”'],
    spacesLatin: true,
    drawingCode: 'zh-CN',
    webhookLang: 'en',
  },
} as const satisfies Record<string, Language>

export type Locale = keyof typeof LANGUAGES

// The offered ones, in the order they are listed. A catalog may exist before
// its language joins them, so a translation can land over several changes.
export const LOCALES: readonly Locale[] = ['en', 'vi']

// offered, and a language with a catalog that preview names
export function offeredLocales(
  preview: unknown,
  offered: readonly Locale[],
): readonly Locale[] {
  return typeof preview === 'string' &&
    Object.hasOwn(LANGUAGES, preview) &&
    !offered.includes(preview as Locale)
    ? [...offered, preview as Locale]
    : offered
}
