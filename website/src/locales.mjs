// The website's languages, English first: every other list and pattern of
// languages here is made from this one (astro.config.mjs, route-data.ts,
// archived.mjs, the components), and scripts/check-site-locales.mjs reads it
// to check the built site. Imported by plain Node, so it reads nothing of
// the build.
//
// prefix: the first folder of the language's URLs ("" for English, which has
// none). lang: its BCP 47 tag, the key of its words in src/texts/. docs:
// whether the docs pages are translated; where they are not, Starlight shows
// the English page under the prefix, which search engines are sent past
// (route-data.ts, the sitemap filter). The home, download and theme library
// pages exist in every language.
export const LOCALES = [
  { prefix: "", lang: "en", label: "English", docs: true },
  { prefix: "vi", lang: "vi", label: "Tiếng Việt", docs: true },
];

export const ENGLISH = LOCALES[0];

// The language of a page, by its path
export function localeOfPath(path, locales = LOCALES) {
  const folder = path.split("/")[1];
  return locales.find((l) => l.prefix !== "" && l.prefix === folder) ?? locales[0];
}

// The same page in English
export function englishPath(path, locales = LOCALES) {
  const { prefix } = localeOfPath(path, locales);
  return prefix === "" ? path : path.slice(prefix.length + 1) || "/";
}

// What goes before a path for a page in this language: "" or "/vi"
export function pathPrefix(lang) {
  const locale = LOCALES.find((l) => l.lang === lang);
  if (!locale) throw new Error(`not a language of the website: ${lang}`);
  return locale.prefix === "" ? "" : `/${locale.prefix}`;
}

// A pattern for a path in any language; rest is a regular expression's source,
// after the language's folder
export function anyLocale(rest, locales = LOCALES) {
  const prefixes = locales.filter((l) => l.prefix !== "").map((l) => `${l.prefix}/`);
  return new RegExp(`^/(?:${prefixes.join("|")})?${rest}`);
}
