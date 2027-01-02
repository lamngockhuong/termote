// The pages the website has a source file for, by path ("/", "/vi/themes/").
// Starlight builds every docs page in every language, with the English text
// where the language has no file (a fallback page), so a page that is built
// but not listed here is not a translation. Plain Node, no packages:
// astro.config.mjs and scripts/check-site-locales.mjs read it.
import { readdirSync } from "node:fs";
import { join, sep } from "node:path";

// What a folder's pages end in: the docs collection and Astro's own pages
const FOLDERS = [
  ["src/content/docs", /\.mdx?$/],
  ["src/pages", /\.astro$/],
];

// website: the folder of the website's sources
export function sitePages(website) {
  const pages = new Set();
  for (const [folder, ext] of FOLDERS) {
    for (const file of readdirSync(join(website, folder), { recursive: true })) {
      if (!ext.test(file)) continue;
      const slug = file.split(sep).join("/").replace(ext, "").replace(/(^|\/)index$/, "");
      pages.add(slug === "" ? "/" : `/${slug}/`);
    }
  }
  return pages;
}

// The pages a language translates as a whole file, under its folder in src/:
// each names the English file it was made from and that file's SHA-256 then
// (translation-source), so that a later change of it can be told
// (locales.test.mjs, scripts/i18n-status.mjs)
export const WHOLE_PAGES = [
  ["content/docs", "index.mdx"],
  ["pages", "download.astro"],
  ["pages", "themes.astro"],
];

// The mark's line: the English file, from the page's own folder, and the hash
export const SOURCE_MARK = /^((?:#|\/\/) translation-source: (\S+) sha256:)([0-9a-f]{64})$/m;
