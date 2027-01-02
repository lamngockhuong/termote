// node --test website/src/locales.test.mjs
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { ARCHIVED, MOVED } from "./archived.mjs";
import { anyLocale, ENGLISH, englishPath, LOCALES, localeOfPath, pathPrefix } from "./locales.mjs";
import { sitePages } from "./site-pages.mjs";

const WEBSITE = resolve(dirname(fileURLToPath(import.meta.url)), "..");
// With a language whose folder is not its tag
const MORE = [...LOCALES, { prefix: "xx-yy", lang: "xx-YY", label: "Xx", docs: false }];

test("English comes first and has no folder; no prefix, tag or label twice", () => {
  assert.deepEqual([ENGLISH.prefix, ENGLISH.lang], ["", "en"]);
  for (const key of ["prefix", "lang", "label"]) assert.equal(new Set(LOCALES.map((l) => l[key])).size, LOCALES.length);
  for (const { prefix } of LOCALES.slice(1)) assert.match(prefix, /^[a-z]{2,3}(-[a-z0-9]+)*$/);
});

test("a path's language, and the same page in English", () => {
  const cases = [
    ["/", "en", "/"],
    ["/usage/files/", "en", "/usage/files/"],
    ["/vi/", "vi", "/"],
    ["/vi/usage/files/", "vi", "/usage/files/"],
    ["/xx-yy/download/", "xx-YY", "/download/"],
    // Only the whole folder counts
    ["/video/", "en", "/video/"],
  ];
  for (const [path, lang, english] of cases) {
    assert.equal(localeOfPath(path, MORE).lang, lang, path);
    assert.equal(englishPath(path, MORE), english, path);
  }
});

test("a language's prefix; a language the site does not have stops the build", () => {
  assert.equal(pathPrefix("en"), "");
  assert.equal(pathPrefix("vi"), "/vi");
  assert.throws(() => pathPrefix("xx"), /not a language/);
});

test("archived and moved pages are found in every language", () => {
  for (const path of ["/0.x/", "/0.x/usage/gestures/", "/vi/0.x/"]) assert.match(path, ARCHIVED);
  for (const path of ["/", "/vi/", "/usage/0.x/", "/0-x/", "/xx-yy/0.x/"]) assert.doesNotMatch(path, ARCHIVED);
  for (const path of ["/usage/files-changes/", "/vi/usage/files-changes/"]) assert.match(path, MOVED);
  for (const path of ["/usage/files/", "/usage/files-changes/more/"]) assert.doesNotMatch(path, MOVED);
  for (const path of ["/0.x/", "/vi/0.x/", "/xx-yy/0.x/"]) assert.match(path, anyLocale("0\\.x/", MORE));
});

test("the pages with a source file, from the docs and from src/pages", () => {
  const pages = sitePages(WEBSITE);
  for (const path of ["/", "/vi/", "/usage/files/", "/0.x/", "/vi/0.x/", "/download/", "/vi/usage/files-changes/"])
    assert.ok(pages.has(path), path);
  for (const path of pages) assert.match(path, /^\/(?:[^/]+\/)*$/);
});

// A page translated as a whole file names the English one it was made from
// and that file's SHA-256 then, so that a later change of it can be told
const WHOLE_PAGES = [
  ["content/docs", "index.mdx"],
  ["pages", "download.astro"],
  ["pages", "themes.astro"],
];

test("a page translated as a whole names its English source and hash", () => {
  for (const { prefix } of LOCALES.slice(1)) {
    for (const [folder, page] of WHOLE_PAGES) {
      const file = resolve(WEBSITE, "src", folder, prefix, page);
      const mark = /^(?:#|\/\/) translation-source: (\S+) sha256:[0-9a-f]{64}$/m.exec(readFileSync(file, "utf8"));
      assert.ok(mark, `${file} has no translation-source line`);
      const source = resolve(dirname(file), mark[1]);
      assert.equal(source, resolve(WEBSITE, "src", folder, page));
      assert.ok(existsSync(source));
    }
  }
});
