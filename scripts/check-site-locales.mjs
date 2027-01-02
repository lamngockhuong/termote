#!/usr/bin/env node
// Checks the languages of a built website (a dist directory, the demo in it)
// against its sources. Starlight builds every docs page in every language,
// with the English text where a language has no file for it; such a page must
// send search engines to the English one, and no page may call it a
// translation. In each language of website/src/locales.mjs:
//
// - A page without a source file names the English page as its canonical (and
//   og:url), has no noindex (which would contradict that; the archived docs
//   have theirs in every language), and is in no sitemap.
// - A page with one names itself as canonical and is in the sitemap, but for
//   the archived docs and the pages that only send a reader on.
// - The home, download and theme library pages have a source file.
//
// And over the whole site:
//
// - Every hreflang target, in a page's head or a sitemap, is a page of the
//   site that names itself as canonical, in the language it is named for.
// - A sitemap names no page that is missing or has another canonical.
// - A folder named like a language is in locales.mjs.
// - Every link to the site itself leads to a file of it, and a language
//   picker's options to a page (but for the 404 page's, which has none).
//
// It runs no dependency code and needs no package: CI's check-website job
// runs it. The pages are read with a small tokenizer, for what Astro writes;
// check-site-installs.mjs, run before it there, refuses unusual markup.
//
// Usage: node scripts/check-site-locales.mjs <site dir> <source dir>
//   <source dir> is the repository the site was built from.
// Exit: 0 clean, 1 a broken rule, 2 usage or I/O error.
import { readdirSync, readFileSync } from "node:fs";
import { join, resolve, sep } from "node:path";
import { pathToFileURL } from "node:url";

const SITE = "https://termote.ohnice.app";
// Written for the visitor, not a translation: its own folder in the site
const DEMO = "/demo/";
const NOT_FOUND = "/404.html";
// The pages each language has of its own
const OWN_PAGES = ["/", "/download/", "/themes/"];
// "vi", "zh-cn", "pt_BR"; no other folder of the site has such a short name
const LOCALE_FOLDER = /^[a-z]{2,3}(?:[-_][a-z0-9]+)*$/i;
const LINK_ATTRS = ["href", "src", "poster"];

const [siteDir, sourceDir] = process.argv.slice(2);
if (!siteDir || !sourceDir || process.argv.length !== 4) {
  console.error("Usage: node scripts/check-site-locales.mjs <site dir> <source dir>");
  process.exit(2);
}

const problems = [];
const problem = (where, what) => problems.push(`${where}: ${what}`);

const ENTITIES = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'" };
const decode = (text) =>
  text.replace(/&(?:#(\d+)|#x([0-9a-f]+)|(amp|lt|gt|quot|apos));/gi, (_, dec, hex, name) =>
    name ? ENTITIES[name.toLowerCase()] : String.fromCodePoint(dec ? Number(dec) : Number.parseInt(hex, 16)),
  );

// The tags of a page or a sitemap, comments and the bodies of scripts and
// style sheets left out: [{ name, attrs }], an end tag as "/name"
function readTags(text) {
  const tags = [];
  const markup = text.replace(/<!--[\s\S]*?-->/g, "").replace(/(<(script|style)\b[^>]*>)[\s\S]*?<\/\2\s*>/gi, "$1");
  for (const [, name, rest] of markup.matchAll(/<(\/?[a-z][^\s/>]*)((?:"[^"]*"|'[^']*'|[^'">])*)>/gi)) {
    const attrs = {};
    for (const [, key, double, single, bare] of rest.matchAll(
      /([^\s=/"']+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"']+)))?/g,
    ))
      attrs[key.toLowerCase()] ??= decode(double ?? single ?? bare ?? "");
    tags.push({ name: name.toLowerCase(), attrs });
  }
  return tags;
}

// A URL's path on the site, or undefined for another site's or another scheme
function pathOnSite(href, base) {
  let url;
  try {
    url = new URL(href, base);
  } catch {
    return undefined;
  }
  return url.origin === SITE ? decodeURIComponent(url.pathname) : undefined;
}

function readPage(path, text) {
  const page = { path, lang: undefined, canonical: undefined, ogUrl: undefined, noindex: false, moved: false };
  Object.assign(page, { alternates: [], links: new Set(), options: new Set() });
  const base = SITE + path;
  // The language picker's options, not the version picker's, which offers the
  // archived address of every page
  let picker = false;
  for (const { name, attrs } of readTags(text)) {
    if (name.endsWith("starlight-lang-select")) picker = !name.startsWith("/");
    const rel = name === "link" ? (attrs.rel ?? "").toLowerCase() : "";
    if (name === "html") page.lang ??= attrs.lang;
    if (rel === "canonical") page.canonical = attrs.href;
    else if (rel === "alternate" && attrs.hreflang) page.alternates.push({ lang: attrs.hreflang, url: attrs.href });
    else for (const attr of LINK_ATTRS) if (attrs[attr]) page.links.add(pathOnSite(attrs[attr], base));
    if (picker && name === "option" && attrs.value) page.options.add(pathOnSite(attrs.value, base));
    if (name !== "meta") continue;
    if (attrs.property === "og:url") page.ogUrl = attrs.content;
    if (attrs.name?.toLowerCase() === "robots" && /noindex/i.test(attrs.content ?? "")) page.noindex = true;
    if (attrs["http-equiv"]?.toLowerCase() === "refresh") {
      page.moved = true;
      page.links.add(pathOnSite((attrs.content ?? "").replace(/^[^=]*=\s*/, ""), base));
    }
  }
  page.links.delete(undefined);
  page.options.delete(undefined);
  return page;
}

// The sitemaps' pages: [{ url, alternates }]
function readSitemap(text) {
  return [...text.matchAll(/<url>([\s\S]*?)<\/url>/g)].map(([, entry]) => ({
    url: decode(/<loc>([^<]*)<\/loc>/.exec(entry)?.[1] ?? ""),
    alternates: readTags(entry)
      .filter((t) => t.name === "xhtml:link" && t.attrs.hreflang)
      .map((t) => ({ lang: t.attrs.hreflang, url: t.attrs.href })),
  }));
}

async function check() {
  const website = resolve(sourceDir, "website");
  const load = (file) => import(pathToFileURL(join(website, "src", file)).href);
  const [{ LOCALES, ENGLISH, localeOfPath, englishPath }, { ARCHIVED }, { sitePages }] = await Promise.all(
    ["locales.mjs", "archived.mjs", "site-pages.mjs"].map(load),
  );
  const sources = sitePages(website);

  // By the names on disk, so that a link in the wrong case fails on every OS
  const files = new Set(
    readdirSync(siteDir, { recursive: true, withFileTypes: true })
      .filter((f) => f.isFile())
      .map((f) => `/${join(f.parentPath, f.name).slice(join(siteDir, sep).length).split(sep).join("/")}`),
  );
  const read = (file) => readFileSync(join(siteDir, file), "utf8");
  const pages = new Map();
  for (const file of files) {
    if (!file.endsWith(".html") || file.startsWith(DEMO)) continue;
    const path = file.replace(/(^|\/)index\.html$/, "$1");
    pages.set(path, readPage(path, read(file)));
  }
  const sitemap = [...files].filter((f) => /^\/sitemap-\d+\.xml$/.test(f)).flatMap((f) => readSitemap(read(f)));
  const inSitemap = new Set(sitemap.map((entry) => entry.url));
  if (pages.size === 0) problem(siteDir, "no pages");
  if (sitemap.length === 0) problem(siteDir, "no sitemap, or an empty one");

  for (const folder of new Set([...files].map((f) => f.split("/")).filter((f) => f.length > 2).map((f) => f[1]))) {
    if (LOCALE_FOLDER.test(folder) && !LOCALES.some((l) => l.prefix === folder))
      problem(`/${folder}/`, "looks like a language that website/src/locales.mjs does not have");
  }

  for (const locale of LOCALES) {
    const prefix = locale.prefix && `/${locale.prefix}`;
    for (const own of OWN_PAGES) {
      if (!sources.has(prefix + own) || !pages.has(prefix + own))
        problem(prefix + own, `${locale.label} needs a page of its own here`);
    }
  }
  for (const path of sources) if (!pages.has(path)) problem(path, "has a source file but is not in the site");

  const untranslated = new Map(LOCALES.map((l) => [l, 0]));
  for (const page of pages.values()) {
    const { path } = page;
    if (path === NOT_FOUND || page.moved) continue;
    const self = SITE + path;
    if (sources.has(path)) {
      if (page.canonical !== self) problem(path, `its canonical is ${page.canonical}, not itself`);
      if (!ARCHIVED.test(path) && !inSitemap.has(self)) problem(path, "is not in the sitemap");
      continue;
    }
    const locale = localeOfPath(path);
    if (locale === ENGLISH) {
      problem(path, "has no source file");
      continue;
    }
    untranslated.set(locale, untranslated.get(locale) + 1);
    const english = SITE + englishPath(path);
    if (page.canonical !== english)
      problem(path, `is not translated: its canonical must be ${english}, not ${page.canonical}`);
    if (page.ogUrl !== english) problem(path, `is not translated: its og:url must be ${english}, not ${page.ogUrl}`);
    if (page.noindex && !ARCHIVED.test(path)) problem(path, "is not translated: a noindex contradicts its canonical");
    if (inSitemap.has(self)) problem(path, "is not translated, and is in the sitemap");
  }

  const pageAt = (url) => (url?.startsWith(SITE) ? pages.get(url.slice(SITE.length)) : undefined);
  function checkAlternates(where, alternates) {
    for (const { lang, url } of alternates) {
      const target = pageAt(url);
      const wanted = lang === "x-default" ? ENGLISH.lang : lang;
      if (!target) problem(where, `names ${url} for ${lang}, which is not a page of the site`);
      else if (target.canonical !== url) problem(where, `names ${url} for ${lang}, whose canonical is ${target.canonical}`);
      else if (target.lang !== wanted) problem(where, `names ${url} for ${lang}, which is in ${target.lang}`);
    }
  }
  for (const page of pages.values()) checkAlternates(page.path, page.alternates);
  for (const { url, alternates } of sitemap) {
    checkAlternates(`the sitemap's ${url}`, alternates);
    if (url === SITE + DEMO && files.has(`${DEMO}index.html`)) continue;
    const page = pageAt(url);
    if (!page) problem("the sitemap", `names ${url}, which is not a page of the site`);
    else if (page.canonical !== url) problem("the sitemap", `names ${url}, whose canonical is ${page.canonical}`);
  }

  // A folder's page is its index.html, with or without the slash
  const resolves = (path) =>
    files.has(path) || files.has(`${path.replace(/\/$/, "")}/index.html`) || files.has(`${path}.html`);
  for (const page of pages.values()) {
    for (const link of page.links) if (!resolves(link)) problem(page.path, `links to ${link}, which is not in the site`);
    // The 404 page is at no address of its own, so it has no translation to
    // pick: its options lead to the 404 page again
    if (page.path === NOT_FOUND) continue;
    for (const option of page.options)
      if (!resolves(option)) problem(page.path, `offers ${option}, which is not in the site`);
  }

  if (problems.length > 0) {
    for (const p of problems) console.error(p);
    console.error(`\n${problems.length} problem(s) in the languages of ${siteDir}`);
    return 1;
  }
  const counts = LOCALES.map((l) => {
    const all = [...pages.keys()].filter((path) => localeOfPath(path) === l).length;
    return `${l.lang} ${all} pages${untranslated.get(l) ? `, ${untranslated.get(l)} of them in English` : ""}`;
  });
  console.log(`The site's languages are as its sources say: ${counts.join("; ")}`);
  // Never a failure: a docs page may be written in English first
  for (const [l, n] of untranslated) if (l.docs && n > 0) console.log(`::warning::${n} docs page(s) have no ${l.label} text`);
  return 0;
}

try {
  process.exitCode = await check();
} catch (error) {
  console.error(error);
  process.exitCode = 2;
}
