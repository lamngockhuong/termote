import { LANGUAGES, type Locale } from './languages'

// Values put into a message's {name} placeholders. count also picks the
// plural form: the key with _one or _other, as i18next names them.
export type Vars = Record<string, string | number>

export type Translate<K extends string> = (key: K, vars?: Vars) => string

// A Chinese character beside a Latin letter or a digit
const SCRIPTS_MEET =
  /^(?:\p{Script=Han}[\p{Script=Latin}\d]|[\p{Script=Latin}\d]\p{Script=Han})$/u

const last = (s: string) => Array.from(s.slice(-2)).pop() ?? ''
const first = (s: string) => Array.from(s.slice(0, 2))[0] ?? ''
const gap = (before: string, after: string) =>
  SCRIPTS_MEET.test(last(before) + first(after)) ? ' ' : ''

// {name} replaced by vars.name; a placeholder without a value stays as it is.
// spacesLatin: a space where a value's edge meets the other script
// (LANGUAGES); the value and the text keep their own.
export function interpolate(
  text: string,
  vars?: Vars,
  spacesLatin = false,
): string {
  if (!vars) return text
  const fill = (whole: string, name: string) =>
    name in vars ? String(vars[name]) : whole
  if (!spacesLatin) return text.replace(/\{(\w+)\}/g, fill)
  // Split by the placeholders: every odd part is a name
  return text.split(/\{(\w+)\}/).reduce((out, part, i) => {
    const next = i % 2 ? fill(`{${part}}`, part) : part
    return out + gap(out, next) + next
  }, '')
}

// The message for key in messages: its plural form for vars.count when it
// has one (the locale's category, else _other), else the key itself
function lookup(
  messages: Record<string, string>,
  locale: Locale,
  key: string,
  vars?: Vars,
): string | undefined {
  if (typeof vars?.count === 'number') {
    const category = new Intl.PluralRules(locale).select(vars.count)
    const plural = messages[`${key}_${category}`] ?? messages[`${key}_other`]
    if (plural !== undefined) return plural
  }
  return messages[key]
}

// t(key, vars) for locale: a key this locale lacks is read in English, and
// one English lacks too is shown as the key (a warning in development)
export function createT<K extends string>(
  messages: Record<string, string>,
  fallback: Record<string, string>,
  locale: Locale,
): Translate<K> {
  return (key, vars) => {
    const text =
      lookup(messages, locale, key, vars) ?? lookup(fallback, 'en', key, vars)
    if (text === undefined) {
      if (import.meta.env.DEV) console.warn(`i18n: no message for "${key}"`)
      return key
    }
    return interpolate(text, vars, LANGUAGES[locale].spacesLatin)
  }
}
