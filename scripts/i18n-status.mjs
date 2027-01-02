#!/usr/bin/env node
// Which texts of a language are missing or were written for an English text
// that has changed since, over everything Termote translates:
//
//   app      the PWA's messages (pwa/src/i18n/messages/<locale>/<area>.ts)
//   worker   the push words of pwa/public/notify-sw.js, which must equal the
//            app's dialogs.notify.*
//   desktop  the desktop app's texts (desktop/internal/core/texts/<locale>.json)
//   website  the words of its components (website/src/texts/)
//   pages    its pages translated as a whole file (WHOLE_PAGES)
//
// The installer's texts and those the system shows of the desktop app are held
// by its own tests (desktop/internal/core/metadata_languages_test.go).
//
// A translation is stamped with a hash of the English it was made from: app,
// desktop and website in a JSON file per language, a page in its own
// translation-source line. A text is
//
//   missing    there is none: the English one shows
//   outdated   its English changed after the stamp (for the worker: it differs
//              from the app's)
//   unstamped  nobody said yet which English it was made from
//   broken     a placeholder, tag, verb or address other than its English has,
//              no text at all, or a key English does not have
//
// Usage: node scripts/i18n-status.mjs [--root <dir>] [<mode>]
//   (no mode)            print the counts and the keys of every language
//   --release            the same, and exit 1 when a text is broken in any
//                        language, or missing, outdated or unstamped in an
//                        offered one other than English and Vietnamese
//   --export <locale>    print as JSON what there is to translate
//   --stamp <locale> <id>... | --from <export> | --all
//                        record that these texts are right for the English of
//                        today (--from: of the export), by the ids the other
//                        modes print; --all is every text there is
// Exit: 0 fine, 1 what --release or --stamp refuses, 2 usage or a file that
// cannot be read.
//
// Node 24 alone, no package: CI's check-website and the release run it, where
// no dependency may run. It imports the message files, this repository's own,
// which import nothing but types: keep it so.
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { basename, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { desktopFileProblem, desktopTextProblems, messageProblems, siteTextProblems } from "./i18n-rules.mjs";

// Complete in every pull request by other tests, so never what holds a release
const NEVER_LATE = ["en", "vi"];
// Keys printed of one kind; --export has them all
const SHOWN = 20;

class Usage extends Error {}

function readArgs(argv) {
  const opts = { mode: "report", root: dirname(dirname(fileURLToPath(import.meta.url))), ids: [] };
  const args = [...argv];
  const value = (flag) => {
    const next = args.shift();
    if (next === undefined || next === "" || next.startsWith("--")) throw new Usage(`${flag} needs a value`);
    return next;
  };
  const mode = (name) => {
    if (opts.mode !== "report") throw new Usage("one mode at a time");
    opts.mode = name;
  };
  while (args.length > 0) {
    const arg = args.shift();
    if (arg === "--root") opts.root = resolve(value(arg));
    else if (arg === "--release") mode("release");
    else if (arg === "--export" || arg === "--stamp") {
      mode(arg.slice(2));
      opts.locale = value(arg);
    } else if (arg === "--from") opts.from = value(arg);
    else if (arg === "--all") opts.all = true;
    else if (arg.startsWith("-")) throw new Usage(`unknown option ${arg}`);
    else opts.ids.push(arg);
  }
  if (opts.locale !== undefined && (!/^[a-z]{2,3}(-[A-Za-z0-9]+)*$/.test(opts.locale) || opts.locale === "en"))
    throw new Usage(`not a language to translate into: ${opts.locale}`);
  const given = [opts.ids.length > 0, opts.from !== undefined, opts.all === true].filter(Boolean).length;
  if (given !== (opts.mode === "stamp" ? 1 : 0))
    throw new Usage("--stamp takes ids, --from <export> or --all, one of them; no other mode takes any");
  return opts;
}

const opts = (() => {
  try {
    return readArgs(process.argv.slice(2));
  } catch (err) {
    if (!(err instanceof Usage)) throw err;
    console.error(`${err.message}\nUsage: node scripts/i18n-status.mjs [--root <dir>] [--release | --export <locale> |`);
    console.error("  --stamp <locale> (<id>... | --from <export> | --all)]");
    process.exit(2);
  }
})();

const at = (...path) => join(opts.root, ...path);
const load = (...path) => import(pathToFileURL(at(...path)).href);
const sha256 = (data) => createHash("sha256").update(data).digest("hex");
// Enough to tell a changed text, and too short for a secret scanner to take
// it for a key beside a name like settings.token
const hashOf = (text) => sha256(text).slice(0, 8);

const readStamps = (file) => (existsSync(at(file)) ? JSON.parse(readFileSync(at(file), "utf8")) : {});

// A key a line in order, so that two branches that stamp meet only where they
// stamp neighbours. What English no longer has is dropped.
function writeStamps(file, stamps, english) {
  const keys = Object.keys(stamps).filter((key) => english.has(key));
  mkdirSync(dirname(at(file)), { recursive: true });
  const kept = Object.fromEntries(keys.sort().map((key) => [key, stamps[key]]));
  writeFileSync(at(file), `${JSON.stringify(kept, null, 2)}\n`);
}

// A surface is one of the lists above: name, offered (the languages people can
// pick there), locales (those it has anything of), items(locale), each
//   { id, key, file, english, translation, hash, state, problems }
// (state: current, missing, outdated or unstamped), and stamp(locale, items).

// One whose texts are strings by key. catalogs: a Map of the texts
// ({ text, file }) by key for each language. needs: whether a language has to
// have a key at all. fileFor: where a missing text goes.
function textSurface({ name, offered, catalogs, problemsOf, needs = () => true, fileFor, stampFile }) {
  const english = catalogs.get("en");
  if (!english?.size) throw new Error(`${name}: no English texts`);
  const items = (locale) => {
    const own = catalogs.get(locale) ?? new Map();
    const stamps = locale === "en" ? {} : readStamps(stampFile(locale));
    const list = [];
    for (const [key, { text, file }] of english) {
      const item = { id: `${name}/${key}`, key, english: text, hash: hashOf(String(text)), problems: [] };
      const mine = own.get(key);
      if (mine) {
        const stamp = Object.hasOwn(stamps, key) ? stamps[key] : undefined;
        const stamped = stamp === undefined ? "unstamped" : stamp === item.hash ? "current" : "outdated";
        item.state = locale === "en" ? "current" : stamped;
        Object.assign(item, { file: mine.file, translation: mine.text, problems: problemsOf(key, text, mine.text) });
      } else if (needs(locale, key)) Object.assign(item, { state: "missing", file: fileFor(locale, file) });
      else continue;
      list.push(item);
    }
    for (const [key, { text, file }] of own) {
      if (!english.has(key))
        list.push({ id: `${name}/${key}`, key, file, translation: text, state: "current", problems: ["not an English key"] });
    }
    return list;
  };
  const stamp = (locale, stamped) => {
    const stamps = readStamps(stampFile(locale));
    for (const { key, hash } of stamped) stamps[key] = hash;
    writeStamps(stampFile(locale), stamps, english);
  };
  return { name, offered, locales: [...catalogs.keys()], items, stamp };
}

// The areas a catalog's index.ts puts together: those it imports and spreads.
// A file it leaves out is not in the app, whatever it holds. The index itself
// is not imported: Node does not find './chat' without its extension.
function areasOf(locale) {
  const index = readFileSync(at(MESSAGES, locale, "index.ts"), "utf8");
  const areas = [...index.matchAll(/^import (\w+) from ['"]\.\/([\w-]+)['"]/gm)];
  return areas.filter(([, name]) => new RegExp(`^\\s*\\.\\.\\.${name},`, "m").test(index)).map(([, , area]) => area);
}

const MESSAGES = "pwa/src/i18n/messages";

const PLURAL = /_(zero|one|two|few|many|other)$/;

async function appSurface() {
  const { LANGUAGES, LOCALES } = await load("pwa/src/i18n/languages.ts");
  if (!LOCALES?.includes("en")) throw new Error("languages.ts: no English among LOCALES");
  const catalogs = new Map();
  for (const locale of new Set([...LOCALES, ...Object.keys(LANGUAGES), ...readdirSync(at(MESSAGES))])) {
    if (!existsSync(at(MESSAGES, locale, "index.ts"))) continue;
    const texts = new Map();
    for (const area of areasOf(locale)) {
      const file = `${MESSAGES}/${locale}/${area}.ts`;
      for (const [key, text] of Object.entries((await load(file)).default)) texts.set(key, { text, file });
    }
    catalogs.set(locale, texts);
  }
  const english = catalogs.get("en");
  // A plural form its language has no use for (Vietnamese and "one")
  const needs = (locale, key) => {
    const form = PLURAL.exec(key)?.[1];
    if (form === undefined || !english.has(key.replace(PLURAL, "_other"))) return true;
    return new Intl.PluralRules(locale).resolvedOptions().pluralCategories.includes(form);
  };
  const surface = textSurface({
    name: "app",
    offered: LOCALES,
    catalogs,
    problemsOf: (_, en, text) => messageProblems(en, text),
    needs,
    fileFor: (locale, file) => file.replace(`${MESSAGES}/en/`, `${MESSAGES}/${locale}/`),
    stampFile: (locale) => `${MESSAGES}/${locale}/source.json`,
  });
  return { ...surface, catalogs };
}

// A worker word has no stamp: it is the app's word, copied
function workerSurface(app) {
  const file = "pwa/public/notify-sw.js";
  const table = /\n {2}const TEXT = (\{\n[\s\S]*?\n {2}\})\n/.exec(readFileSync(at(file), "utf8"))?.[1];
  if (!table) throw new Error(`${file}: no TEXT table`);
  const words = new Function(`return ${table}`)();
  const english = words.en;
  if (!english || Object.keys(english).length === 0) throw new Error(`${file}: no English words`);
  const items = (locale) => {
    const own = words[locale] ?? {};
    const keys = new Set([...Object.keys(english), ...Object.keys(own)]);
    return [...keys].map((key) => {
      const item = { id: `worker/${key}`, key, file, english: english[key], state: "current", problems: [] };
      if (!Object.hasOwn(english, key)) item.problems = ["not an English key"];
      if (!Object.hasOwn(own, key)) return { ...item, state: "missing" };
      item.translation = own[key];
      if (item.problems.length === 0) item.problems = messageProblems(english[key], own[key]);
      // Where the app has no such word, that one is missing there
      const words = app.catalogs.get(locale)?.get(`dialogs.notify.${key}`);
      if (words && words.text !== own[key]) item.state = "outdated";
      return item;
    });
  };
  return { name: "worker", offered: app.offered, locales: Object.keys(words), items, stamp() {} };
}

function desktopSurface(app) {
  const folder = "desktop/internal/core/texts";
  const catalogs = new Map();
  const whole = [];
  for (const name of readdirSync(at(folder)).filter((f) => f.endsWith(".json"))) {
    const file = `${folder}/${name}`;
    const locale = basename(name, ".json");
    const source = readFileSync(at(file), "utf8");
    const problem = desktopFileProblem(source);
    if (problem) whole.push({ locale, file, problem });
    const texts = new Map();
    for (const [section, own] of Object.entries(JSON.parse(source)))
      for (const [key, text] of Object.entries(own ?? {})) texts.set(`${section}.${key}`, { text, file });
    catalogs.set(locale, texts);
  }
  const surface = textSurface({
    name: "desktop",
    offered: app.offered,
    catalogs,
    problemsOf: (key, en, text) => desktopTextProblems(key.slice(key.indexOf(".") + 1), en, text),
    fileFor: (locale) => `${folder}/${locale}.json`,
    // Not beside the texts: the app embeds texts/*.json, each as a language
    stampFile: (locale) => `${folder}/source/${locale}.json`,
  });
  const items = (locale) => [
    ...surface.items(locale),
    ...whole
      .filter((w) => w.locale === locale)
      .map(({ file, problem }) => ({ id: `desktop/${basename(file)}`, file, state: "current", problems: [problem] })),
  ];
  return { ...surface, items };
}

// [["card.by", "{mode} by {author}"], ...]
const flat = (words, prefix = "") =>
  Object.entries(words).flatMap(([key, value]) =>
    value !== null && typeof value === "object" ? flat(value, `${prefix}${key}.`) : [[prefix + key, value]],
  );

async function websiteSurface(locales) {
  const folder = "website/src/texts";
  const catalogs = new Map(locales.map(({ lang }) => [lang, new Map()]));
  for (const name of readdirSync(at(folder)).filter((f) => f.endsWith(".mjs"))) {
    // How the tables are read, and the tests, which import runs
    if (name === "texts.mjs" || name.endsWith(".test.mjs")) continue;
    const file = `${folder}/${name}`;
    const tables = Object.entries(await load(file)).filter(([, table]) => table?.en);
    if (tables.length === 0) throw new Error(`${file}: no table with English words`);
    for (const [table, languages] of tables) {
      for (const [lang, words] of Object.entries(languages)) {
        if (!catalogs.has(lang)) catalogs.set(lang, new Map());
        for (const [key, text] of flat(words)) catalogs.get(lang).set(`${table}.${key}`, { text, file });
      }
    }
  }
  return textSurface({
    name: "website",
    offered: locales.map(({ lang }) => lang),
    catalogs,
    problemsOf: (_, en, text) => siteTextProblems(en, text),
    fileFor: (_, file) => file,
    stampFile: (locale) => `${folder}/source/${locale}.json`,
  });
}

async function pagesSurface(locales) {
  const { SOURCE_MARK, WHOLE_PAGES } = await load("website/src/site-pages.mjs");
  const src = "website/src";
  const items = (locale) => {
    const row = locales.find(({ lang, prefix }) => lang === locale && prefix !== "");
    // A language the website does not have: nothing says its pages' folder
    if (!row) return [];
    return WHOLE_PAGES.map(([folder, page]) => {
      const english = `${src}/${folder}/${page}`;
      const file = `${src}/${folder}/${row.prefix}/${page}`;
      const item = { id: `pages/${folder}/${page}`, file, source: english, problems: [] };
      item.hash = sha256(readFileSync(at(english)));
      if (!existsSync(at(file))) return { ...item, state: "missing" };
      const mark = SOURCE_MARK.exec(readFileSync(at(file), "utf8"));
      const named = mark && relative(opts.root, resolve(dirname(at(file)), mark[2])).split("\\").join("/");
      if (named !== english) return { ...item, state: "unstamped", unmarked: true };
      return { ...item, state: mark[3] === item.hash ? "current" : "outdated" };
    });
  };
  const stamp = (_, stamped) => {
    for (const { file, hash } of stamped)
      writeFileSync(at(file), readFileSync(at(file), "utf8").replace(SOURCE_MARK, (_, mark) => mark + hash));
  };
  const offered = locales.map(({ lang }) => lang);
  return { name: "pages", offered, locales: offered, items, stamp };
}

const STATES = ["missing", "outdated", "unstamped"];
const isBroken = (item) => item.problems.length > 0;
const isPending = (item) => item.state !== "current" || isBroken(item);

// Prints what each language lacks, and returns what holds a release
function report(surfaces) {
  const blocking = [];
  const locales = new Set(surfaces.flatMap((s) => [...s.offered, ...s.locales]));
  for (const locale of [...locales].sort()) {
    const lines = [];
    for (const surface of surfaces) {
      const items = surface.items(locale);
      const offered = surface.offered.includes(locale);
      const late = offered && !NEVER_LATE.includes(locale);
      blocking.push(...items.filter((i) => isBroken(i) || (late && i.state !== "current")).map((i) => ({ locale, ...i })));
      if (locale === "en" && !items.some(isPending)) continue;
      const kinds = STATES.map((state) => [state, items.filter((i) => i.state === state)]);
      kinds.push(["broken", items.filter(isBroken)]);
      const counts = kinds.map(([kind, list]) => `${list.length} ${kind}`).join(", ");
      lines.push(`  ${surface.name.padEnd(8)} ${items.length} texts: ${counts}${offered ? "" : " (not offered)"}`);
      for (const [kind, list] of kinds) {
        for (const item of list.slice(0, SHOWN))
          lines.push(`    ${kind} ${item.id}${kind === "broken" ? `: ${item.problems.join("; ")}` : ""}`);
        if (list.length > SHOWN) lines.push(`    ${kind}: ${list.length - SHOWN} more`);
      }
    }
    if (lines.length > 0) console.log([locale, ...lines].join("\n"));
  }
  return blocking;
}

function release(surfaces) {
  const blocking = report(surfaces);
  if (blocking.length === 0) return console.log("\nThe translations hold no release.");
  console.error(`\n${blocking.length} texts hold the release:`);
  for (const { locale, id, file, state, problems } of blocking)
    console.error(`  ${locale} ${id} (${file}): ${problems.length > 0 ? problems.join("; ") : state}`);
  console.error("Fill them on main, never on the release branch: docs/translation-glossary.md");
  process.exitCode = 1;
}

function exportPending(surfaces, locale) {
  const texts = surfaces.flatMap((surface) =>
    surface
      .items(locale)
      .filter(isPending)
      .map(({ id, file, source, state, english, translation, hash, problems }) => ({
        ...{ id, file, source, state, english, translation: translation ?? null, hash },
        problems: problems.length > 0 ? problems : undefined,
      })),
  );
  console.log(JSON.stringify({ locale, texts }, null, 2));
  console.error(`${texts.length} texts to translate into ${locale}`);
}

// Stamps what it can and names the rest
function stamp(surfaces, { locale, ids, from, all }) {
  // What was asked for: id -> the export's entry, or nothing
  let wanted = new Map(ids.map((id) => [id, undefined]));
  if (from !== undefined) {
    const file = JSON.parse(readFileSync(from, "utf8"));
    if (file?.locale !== locale || !Array.isArray(file.texts)) throw new Error(`${from} is no export of ${locale}`);
    wanted = new Map(file.texts.map((entry) => [entry.id, entry]));
  }
  const refused = [];
  let stamped = 0;
  let same = 0;
  for (const surface of surfaces) {
    const chosen = surface.items(locale).filter((item) => {
      if (all ? item.state === "missing" : !wanted.has(item.id)) return false;
      const entry = wanted.get(item.id);
      wanted.delete(item.id);
      const why = isBroken(item)
        ? item.problems.join("; ")
        : item.state === "missing"
          ? "no translation"
          : item.unmarked
            ? `${item.file} has no translation-source line naming ${item.source}`
            : surface.name === "worker" && item.state === "outdated"
              ? `differs from the app's dialogs.notify.${item.key}`
              : entry && entry.hash !== item.hash
                ? "its English changed after the export"
                : undefined;
      if (why) refused.push(`${item.id}: ${why}`);
      else if (entry?.state === "outdated" && typeof entry.translation === "string" && entry.translation === item.translation)
        same++;
      return !why;
    });
    if (chosen.length > 0) surface.stamp(locale, chosen);
    stamped += chosen.length;
  }
  refused.push(...[...wanted.keys()].map((id) => `${id}: no such text`));
  console.log(`${stamped} texts of ${locale} stamped`);
  if (same > 0) console.log(`${same} of them keep the translation of the older English`);
  if (refused.length === 0) return;
  console.error(`${refused.length} not stamped:\n  ${refused.join("\n  ")}`);
  process.exitCode = 1;
}

try {
  const app = await appSurface();
  const { LOCALES } = await load("website/src/locales.mjs");
  const surfaces = [
    app,
    workerSurface(app),
    desktopSurface(app),
    await websiteSurface(LOCALES),
    await pagesSurface(LOCALES),
  ];
  if (opts.mode === "report") report(surfaces);
  else if (opts.mode === "release") release(surfaces);
  else if (opts.mode === "export") exportPending(surfaces, opts.locale);
  else stamp(surfaces, opts);
} catch (err) {
  console.error(err);
  process.exitCode = 2;
}
