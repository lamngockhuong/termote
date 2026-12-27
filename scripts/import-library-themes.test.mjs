// Tests for scripts/import-library-themes.mjs, with a stand-in for the network.
import assert from "node:assert/strict";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import {
  checkLibrary,
  convertScheme,
  importThemes,
  readLicenses,
  renderLicenses,
  THEME_MAX_BYTES,
} from "./import-library-themes.mjs";

const COMMIT = "a".repeat(40);
const credit = (over) => ({
  author: "someone",
  license: "MIT",
  copyright: "Copyright (c) 2020 Someone",
  source: "https://github.com/someone/theme",
  licenseUrl: `https://github.com/someone/theme/blob/${"b".repeat(40)}/LICENSE`,
  ...over,
});
const listed = (over) => ({ id: "night-sky", from: "Night Sky", ...credit(), ...over });
const library = (...themes) => ({ upstream: { repo: "owner/Schemes", commit: COMMIT }, themes });
const scheme = (over) => JSON.stringify({ name: "Night Sky", background: "#101010", foreground: "#EEEEEE", ...over });

// Answers by path under the pinned commit; records what was asked
function network(answers) {
  const asked = [];
  const fetchFn = async (url, options) => {
    asked.push({ url, options });
    const body = answers[url.split(`/${COMMIT}/`)[1]];
    return body instanceof Response ? body : new Response(body ?? "", { status: body === undefined ? 404 : 200 });
  };
  return { asked, fetchFn };
}

const YAML = "Night Sky:\n  license: MIT\n  source: ''\n";
const answers = (over) => ({
  "licenses.yml": YAML,
  "windowsterminal/Night%20Sky.json": scheme(),
  ...over,
});

// A file of Termote's own
const own = (over) =>
  JSON.stringify({
    termote: "theme",
    v: 1,
    name: "Own Theme",
    dark: { background: "#101010", foreground: "#eeeeee" },
    light: { background: "#ffffff", foreground: "#111111" },
    ...over,
  });

function project(t, list) {
  const root = mkdtempSync(join(tmpdir(), "library-themes-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(join(root, "website/src"), { recursive: true });
  writeFileSync(join(root, "website/src/theme-library.json"), JSON.stringify(list));
  return { root, dir: join(root, "website/public/themes") };
}

test("writes the themes and the credits, and nothing the second time", async (t) => {
  const { root, dir } = project(t, library(listed()));
  const { asked, fetchFn } = network(answers());
  const first = await importThemes({ root, fetchFn });
  assert.deepEqual(first, { total: 1, changed: ["licenses.txt", "night-sky.json"], unlisted: [] });
  assert.deepEqual(JSON.parse(readFileSync(join(dir, "night-sky.json"), "utf8")), {
    termote: "theme",
    v: 1,
    name: "Night Sky",
    dark: { background: "#101010", foreground: "#eeeeee" },
  });
  for (const { url, options } of asked) {
    assert.ok(url.startsWith(`https://raw.githubusercontent.com/owner/Schemes/${COMMIT}/`), url);
    assert.equal(options.redirect, "error");
    assert.ok(options.signal instanceof AbortSignal);
  }
  assert.deepEqual((await importThemes({ root, fetchFn })).changed, []);
});

test("--check tells what differs and writes nothing", async (t) => {
  const { root, dir } = project(t, library(listed()));
  const { fetchFn } = network(answers());
  assert.deepEqual((await importThemes({ root, check: true, fetchFn })).changed, ["licenses.txt", "night-sky.json"]);
  assert.equal(existsSync(dir), false);
  await importThemes({ root, fetchFn });
  writeFileSync(join(dir, "night-sky.json"), "{}");
  assert.deepEqual((await importThemes({ root, check: true, fetchFn })).changed, ["night-sky.json"]);
  assert.equal(readFileSync(join(dir, "night-sky.json"), "utf8"), "{}");
});

test("tells of a file the list does not have, and leaves it", async (t) => {
  const { root, dir } = project(t, library(listed()));
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "old.json"), "{}");
  const { unlisted } = await importThemes({ root, ...network(answers()) });
  assert.deepEqual(unlisted, ["old.json"]);
  assert.ok(existsSync(join(dir, "old.json")));
});

test("keeps a theme of Termote's own, which has no from, as it is", async (t) => {
  const entry = listed({ id: "own", from: undefined, licenseUrl: "https://example.com/LICENSE" });
  const { root, dir } = project(t, library(listed(), entry));
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "own.json"), own({}));
  const { changed } = await importThemes({ root, ...network(answers()) });
  assert.deepEqual(changed, ["licenses.txt", "night-sky.json"]);
  assert.match(readFileSync(join(dir, "licenses.txt"), "utf8"), /^Own Theme\n {2}File: {4}own\.json$/m);
});

test("takes a theme of Termote's own of just the size the app takes", async (t) => {
  const { root, dir } = project(t, library(listed(), listed({ id: "own", from: undefined })));
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "own.json"), own({}).padEnd(THEME_MAX_BYTES));
  const { changed } = await importThemes({ root, ...network(answers()) });
  assert.deepEqual(changed, ["licenses.txt", "night-sky.json"]);
});

test("writes nothing at all when one theme cannot be used", async (t) => {
  const wrong = {
    "the license differs": { "licenses.yml": YAML.replace("MIT", "unknown") },
    "the collection has no license for it": { "licenses.yml": "Other:\n  license: MIT\n" },
    "it is not there": { "windowsterminal/Second.json": undefined },
    "it is too large": { "windowsterminal/Second.json": scheme({ more: "x".repeat(THEME_MAX_BYTES) }) },
    "it is not JSON": { "windowsterminal/Second.json": "<html>" },
    "a color is not one": { "windowsterminal/Second.json": scheme({ red: "red;}" }) },
    "its text does not show": { "windowsterminal/Second.json": scheme({ foreground: "#111111" }) },
    "its light ground is too dark": {
      "windowsterminal/Second.json": scheme({ background: "#606060", foreground: "#000000" }),
    },
    "its name is too long": { "windowsterminal/Second.json": scheme({ name: "x".repeat(41) }) },
    "it is not UTF-8": { "windowsterminal/Second.json": new Response(new Uint8Array([0x22, 0xff, 0x22])) },
    "the server redirects": {
      "windowsterminal/Second.json": new Response("", { status: 302, headers: { location: "https://example.com/" } }),
    },
  };
  for (const [name, over] of Object.entries(wrong)) {
    await t.test(name, async (t) => {
      const { root, dir } = project(t, library(listed(), listed({ id: "second", from: "Second" })));
      const second = { "licenses.yml": `${YAML}Second:\n  license: MIT\n`, "windowsterminal/Second.json": scheme() };
      await assert.rejects(importThemes({ root, ...network(answers({ ...second, ...over })) }));
      assert.equal(existsSync(dir), false);
    });
  }
});

test("writes nothing when a theme of Termote's own is one the app refuses", async (t) => {
  const dark = { background: "#101010", foreground: "#eeeeee" };
  const wrong = {
    "no such file": undefined,
    "not a theme": "{}",
    "another version": own({ v: 2 }),
    "a long name": own({ name: "x".repeat(41) }),
    "no side": own({ dark: undefined, light: undefined }),
    "a side that is not one": own({ light: "#ffffff" }),
    "the sides swapped": own({ light: dark }),
    "an unknown field": own({ dark: { ...dark, orange: "#ff8800" } }),
    "a color that is not one": own({ dark: { ...dark, red: "red" } }),
    "no text color": own({ dark: { background: "#101010" } }),
    "a file too large": own({}).padEnd(THEME_MAX_BYTES + 1),
  };
  for (const [name, text] of Object.entries(wrong)) {
    await t.test(name, async (t) => {
      const entry = listed({ id: "own", from: undefined });
      const { root, dir } = project(t, library(listed(), entry));
      mkdirSync(dir, { recursive: true });
      if (text) writeFileSync(join(dir, "own.json"), text);
      await assert.rejects(importThemes({ root, ...network(answers()) }), /^Error: own: /);
      assert.equal(existsSync(join(dir, "night-sky.json")), false);
      assert.equal(existsSync(join(dir, "licenses.txt")), false);
    });
  }
});

test("refuses a list whose ids, names, links or licenses are wrong", () => {
  assert.doesNotThrow(() => checkLibrary(library(listed({ basedOn: credit() }))));
  const bad = [
    ...["../night", "night/sky", "Night", "night--sky", "-night", "night.sky", "", 7, "a".repeat(41)].map((id) => ({ id })),
    ...["../LICENSE", "a\\b", "a\nb", "", 7].map((from) => ({ from })),
    { license: "GPL-3.0" },
    { license: "toString" },
    { license: "Apache-2.0" }, // allowed, but its text is not in the script yet
    { author: "a\nb" },
    { copyright: "" },
    { copyright: "a\u202eb" },
    { source: "http://github.com/someone/theme" },
    { source: "javascript:alert(1)" },
    { licenseUrl: "https://github.com/someone/theme/blob/main/LICENSE" },
    { licenseUrl: `https://example.com/someone/theme/blob/${COMMIT}/LICENSE` },
    { licenseUrl: `https://github.com/someone/theme/blob/${COMMIT}/../../other/LICENSE` },
    { licenseUrl: `https://github.com/other/theme/blob/${COMMIT}/LICENSE` },
    { source: "https://example.com/someone/theme", licenseUrl: `https://example.com/someone/theme/blob/${COMMIT}/LICENSE` },
    { basedOn: credit({ licenseUrl: "https://github.com/someone/theme/blob/main/LICENSE" }) },
    { basedOn: "someone" },
  ];
  for (const over of bad) assert.throws(() => checkLibrary(library(listed(over))), undefined, JSON.stringify(over));
  assert.throws(() => checkLibrary(library(listed(), listed())), /listed twice/);
  for (const upstream of [{ commit: "main" }, { repo: "../owner/x" }, { repo: "owner" }, { repo: "owner/.." }])
    assert.throws(() => checkLibrary({ ...library(), upstream: { ...library().upstream, ...upstream } }));
  assert.throws(() => checkLibrary([]));
});

test("asks for nothing when the list is wrong", async (t) => {
  const { root } = project(t, library(listed({ id: "../x" })));
  const { asked, fetchFn } = network(answers());
  await assert.rejects(importThemes({ root, fetchFn }), /bad id/);
  assert.deepEqual(asked, []);
});

test("reads the names licenses.yml writes, quoted or not", () => {
  const licenses = readLicenses(
    [
      "# a comment: with a colon",
      "Plain Name++:",
      "  license: MIT",
      "  note: 'license: nonfree'",
      "'0x96f':",
      "  license: 'Zlib'",
      "'Summer''s Day':",
      "  license: ISC",
      '"Shirley\'s Shop":',
      "  license: unknown",
      "stray: value",
      "  license: MIT",
    ].join("\n"),
  );
  assert.deepEqual(Object.fromEntries(licenses), {
    "Plain Name++": "MIT",
    "0x96f": "Zlib",
    "Summer's Day": "ISC",
    "Shirley's Shop": "unknown",
  });
});

test("keeps only the name and the colors, in one order and case, on the side they tell", () => {
  const { name, text } = convertScheme(
    '{"foreground":"#111111","extra":"<script>","red":"#AB0000","background":"#FFFFFF","name":"Day","__proto__":{"blue":"#000000"}}',
  );
  assert.equal(name, "Day");
  assert.equal(
    text,
    `${JSON.stringify({ termote: "theme", v: 1, name: "Day", light: { background: "#ffffff", foreground: "#111111", red: "#ab0000" } }, null, 2)}\n`,
  );
  for (const wrong of ["[]", "null", '{"name":"No colors"}', scheme({ name: "a\nb" }), scheme({ background: "#fff" })])
    assert.throws(() => convertScheme(wrong), undefined, wrong);
});

test("credits a palette a theme is based on, and gives each license used once", () => {
  const based = listed({ basedOn: credit({ author: "first", license: "Zlib", copyright: "Copyright (c) 2010 First" }) });
  const text = renderLicenses(library(based, listed({ id: "other" })), new Map([["night-sky", "Night Sky"], ["other", "Other"]]));
  assert.match(text, /Based on the palette of:\n {4}Author: {2}first\n/);
  assert.match(text, /License: Zlib, Copyright \(c\) 2010 First/);
  assert.equal(text.split("Permission is hereby granted, free of charge").length, 2);
  assert.equal(text.split("This software is provided 'as-is'").length, 2);
});
