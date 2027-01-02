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
