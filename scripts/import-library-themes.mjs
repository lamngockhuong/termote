// Writes the website's theme library from website/src/theme-library.json: each theme's file
// (website/public/themes/<id>.json) out of the color scheme collection at the commit the list
// pins, and licenses.txt, the credits. Run by hand after a change to the list; it needs the
// network, so CI only checks its output (pwa/src/themes/theme-library.test.ts).
//
// What it downloads is data: only a name and #rrggbb colors are taken from it, and nothing is
// written before every theme was read and checked.
//
// Usage: node scripts/import-library-themes.mjs [--check]
//   --check  only compare with the files on disk; exit 1 when one differs
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const HOST = "https://raw.githubusercontent.com";
export const THEME_MAX_BYTES = 64 * 1024;
const LICENSES_MAX_BYTES = 1024 * 1024;
const TIMEOUT_MS = 30_000;
const PARALLEL = 8;

const ID = /^[a-z0-9]+(-[a-z0-9]+)*$/;
const ID_MAX = 40;
const NAME_MAX = 40;
const DARK_TEXT_CONTRAST = 3;
const LIGHT_GROUND_CONTRAST = 4.5;
const COLOR = /^#[0-9a-f]{6}$/i;
const REPO = /^[A-Za-z0-9][\w-]*\/[A-Za-z0-9][\w.-]*$/;
const COMMIT = /^[0-9a-f]{40}$/;
// What follows the repository in the link to a license file: the file as it was when it was
// read, not whatever a branch holds later
const PINNED = /^\/blob\/[0-9a-f]{40}\/(?!.*\.\.)[\w./-]+$/;

export const ALLOWED_LICENSES = ["MIT", "ISC", "0BSD", "Zlib", "Apache-2.0", "CC0-1.0", "Unlicense"];

// The colors Termote knows, in the order it writes them: SIDE_FIELDS of
// pwa/src/themes/parse-theme.ts (its test fails when a file is not what Termote would write)
const FIELDS = [
  "background",
  "foreground",
  "cursorColor",
  "selectionBackground",
  "accent",
  "surface",
  "surfaceRaised",
  "border",
  "black",
  "red",
  "green",
  "yellow",
  "blue",
  "purple",
  "cyan",
  "white",
  "brightBlack",
  "brightRed",
  "brightGreen",
  "brightYellow",
  "brightBlue",
  "brightPurple",
  "brightCyan",
  "brightWhite",
];

// The full text of each license a listed theme has. An allowed one without its text here stops
// the import: add the text, and for Apache-2.0 the NOTICE file of the theme's repository.
const LICENSE_TEXTS = {
  MIT: `Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.`,
  Zlib: `This software is provided 'as-is', without any express or implied
warranty. In no event will the authors be held liable for any damages
arising from the use of this software.

Permission is granted to anyone to use this software for any purpose,
including commercial applications, and to alter it and redistribute it
freely, subject to the following restrictions:

1. The origin of this software must not be misrepresented; you must not
   claim that you wrote the original software. If you use this software
   in a product, an acknowledgment in the product documentation would be
   appreciated but is not required.
2. Altered source versions must be plainly marked as such, and must not be
   misrepresented as being the original software.
3. This notice may not be removed or altered from any source distribution.`,
};

const isObject = (v) => !!v && typeof v === "object" && !Array.isArray(v);
// One line of text: a line break or another control character could forge a credit
const isLine = (v) => typeof v === "string" && v !== "" && v.trim() === v && !/[\p{Cc}\p{Cf}\u2028\u2029]/u.test(v);

function checkCredit(credit, where, pinned) {
  if (!isObject(credit)) throw new Error(`${where}: not an object`);
  for (const field of ["author", "license", "copyright", "source", "licenseUrl"])
    if (!isLine(credit[field])) throw new Error(`${where}: ${field} is not a line of text`);
  if (!ALLOWED_LICENSES.includes(credit.license)) throw new Error(`${where}: license ${credit.license} is not allowed`);
  if (!Object.hasOwn(LICENSE_TEXTS, credit.license))
    throw new Error(`${where}: the text of ${credit.license} is missing in LICENSE_TEXTS`);
  if (!credit.source.startsWith("https://")) throw new Error(`${where}: source is not an https:// link`);
  if (!credit.licenseUrl.startsWith("https://")) throw new Error(`${where}: licenseUrl is not an https:// link`);
  if (!pinned) return;
  const repo = credit.source.replace(/^https:\/\/github\.com\//, "");
  if (!REPO.test(repo)) throw new Error(`${where}: source is not a repository on GitHub`);
  if (!credit.licenseUrl.startsWith(credit.source) || !PINNED.test(credit.licenseUrl.slice(credit.source.length)))
    throw new Error(`${where}: licenseUrl is not a file of source at a fixed commit`);
}

// Throws on the first thing wrong with the list, before any of it names a file or a link
export function checkLibrary(library) {
  const { upstream, themes } = isObject(library) ? library : {};
  if (!isObject(upstream) || !Array.isArray(themes)) throw new Error("theme-library.json: no upstream or themes");
  if (typeof upstream.repo !== "string" || !REPO.test(upstream.repo)) throw new Error("upstream.repo is not owner/name");
  if (typeof upstream.commit !== "string" || !COMMIT.test(upstream.commit))
    throw new Error("upstream.commit is not a full commit SHA");
  const ids = new Set();
  for (const theme of themes) {
    if (!isObject(theme)) throw new Error("a theme is not an object");
    const { id, from } = theme;
    if (typeof id !== "string" || id.length > ID_MAX || !ID.test(id)) throw new Error(`bad id ${JSON.stringify(id)}`);
    if (ids.has(id)) throw new Error(`${id}: listed twice`);
    ids.add(id);
    // A theme of Termote's own has no `from`: its file is written by hand
    if (from !== undefined && (!isLine(from) || /[/\\]/.test(from))) throw new Error(`${id}: bad from`);
    checkCredit(theme, id, from !== undefined);
    if (theme.basedOn !== undefined) checkCredit(theme.basedOn, `${id}: basedOn`, true);
  }
}

// name -> license of the collection's licenses.yml. Only the shape that file has is read: a key
// at the start of a line, plain or quoted, and `license:` indented under it.
export function readLicenses(yaml) {
  const licenses = new Map();
  let name;
  for (const line of yaml.split(/\r?\n/)) {
    const key = /^(?:'((?:[^']|'')+)'|"([^"\\]+)"|([^\s#'"][^:]*)):\s*$/.exec(line);
    if (key) {
      name = key[1]?.replaceAll("''", "'") ?? key[2] ?? key[3];
      continue;
    }
    if (/^\S/.test(line)) name = undefined;
    const license = /^ {2}license:\s*(\S+)\s*$/.exec(line);
    if (license && name !== undefined) licenses.set(name, license[1].replace(/^(['"])(.*)\1$/, "$2"));
  }
  return licenses;
}

function luminance(hex) {
  const [r, g, b] = [1, 3, 5].map((at) => {
    const c = Number.parseInt(hex.slice(at, at + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

const contrast = (a, b) => {
  const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y);
  return (high + 0.05) / (low + 0.05);
};

// What Termote would refuse to import (themeProblem of pwa/src/themes/parse-theme.ts), so that
// it stops the import and not only the PWA's test after it
function checkTheme(theme) {
  if (!isObject(theme) || theme.termote !== "theme" || theme.v !== 1) throw new Error("not a Termote theme");
  if (!isLine(theme.name) || [...theme.name].length > NAME_MAX)
    throw new Error(`its name is not a line of at most ${NAME_MAX} characters`);
  const modes = ["dark", "light"].filter((mode) => Object.hasOwn(theme, mode));
  if (!modes.length) throw new Error("no dark or light side");
  for (const mode of modes) {
    const side = theme[mode];
    if (!isObject(side)) throw new Error(`${mode} is not an object`);
    for (const [field, value] of Object.entries(side)) {
      if (!FIELDS.includes(field)) throw new Error(`${mode}.${field} is not a color Termote knows`);
      if (typeof value !== "string" || !COLOR.test(value)) throw new Error(`${mode}.${field} is not #rrggbb`);
    }
    const { background, foreground } = side;
    if (!background || !foreground) throw new Error(`${mode}: no background or foreground`);
    if (modeOf(side) !== mode) throw new Error(`${mode}: its colors are those of the other mode`);
    if (mode === "dark" && contrast(foreground, background) < DARK_TEXT_CONTRAST)
      throw new Error("the text does not show on the background");
    if (mode === "light" && contrast("#000000", background) < LIGHT_GROUND_CONTRAST)
      throw new Error("the background is too dark for a light theme");
  }
}

const modeOf = ({ background, foreground }) => (luminance(background) < luminance(foreground) ? "dark" : "light");

// A Windows Terminal scheme as a Termote theme file: its name and the colors Termote knows
export function convertScheme(text) {
  const scheme = JSON.parse(text);
  if (!isObject(scheme)) throw new Error("not a color scheme");
  const side = {};
  for (const field of FIELDS) {
    if (!Object.hasOwn(scheme, field)) continue;
    if (typeof scheme[field] !== "string" || !COLOR.test(scheme[field])) throw new Error(`${field} is not #rrggbb`);
    side[field] = scheme[field].toLowerCase();
  }
  if (!side.background || !side.foreground) throw new Error("no background or foreground");
  const file = { termote: "theme", v: 1, name: scheme.name, [modeOf(side)]: side };
  checkTheme(file);
  return { name: scheme.name, text: `${JSON.stringify(file, null, 2)}\n` };
}

const RULE = "=".repeat(76);

// names: the name in each theme's file, by id
export function renderLicenses({ upstream, themes }, names) {
  const credit = ({ author, license, copyright, source, licenseUrl }) => [
    `  Author:  ${author}`,
    `  Source:  ${source}`,
    `  License: ${license}, ${copyright}`,
    `           ${licenseUrl}`,
  ];
  const collection = `https://github.com/${upstream.repo}`;
  const lines = [
    "Termote theme library: sources and licenses",
    "",
    "The themes whose author is Termote were made for it. The others were made by",
    "the people named with them. Termote changed the format of those, from the",
    "Windows Terminal color schemes of the collection named here to Termote's own",
    "theme files; the colors are the collection's. None of the other projects",
    "endorses Termote.",
    "",
    "iTerm2-Color-Schemes, the collection",
    `  Source:  ${collection}`,
    `           at commit ${upstream.commit}`,
    "  License: MIT, Copyright (c) 2011 to Present Mark Badolato",
    `           ${collection}/blob/${upstream.commit}/LICENSE`,
    "",
    RULE,
  ];
  const used = new Set(["MIT"]);
  for (const theme of themes) {
    lines.push(names.get(theme.id), `  File:    ${theme.id}.json`, ...credit(theme));
    used.add(theme.license);
    if (theme.basedOn) {
      lines.push("  Based on the palette of:", ...credit(theme.basedOn).map((line) => `  ${line}`));
      used.add(theme.basedOn.license);
    }
    lines.push("");
  }
  for (const license of ALLOWED_LICENSES.filter((l) => used.has(l)))
    lines.push(RULE, `The ${license} license, under each copyright notice marked ${license} above`, "", LICENSE_TEXTS[license], "");
  return lines.join("\n");
}

// The text at a path of the collection. No redirect is followed, and reading stops at the limit
// whatever length the server gave.
async function download(fetchFn, { repo, commit }, path, maxBytes) {
  const url = `${HOST}/${repo}/${commit}/${path.split("/").map(encodeURIComponent).join("/")}`;
  const response = await fetchFn(url, { redirect: "error", signal: AbortSignal.timeout(TIMEOUT_MS) });
  if (response.status !== 200) throw new Error(`${path}: HTTP ${response.status}`);
  const chunks = [];
  let size = 0;
  for await (const chunk of response.body) {
    size += chunk.length;
    if (size > maxBytes) throw new Error(`${path}: larger than ${maxBytes} bytes`);
    chunks.push(chunk);
  }
  return new TextDecoder("utf-8", { fatal: true }).decode(Buffer.concat(chunks));
}

// Writes what differs, or with check only tells it. Returns the files that differ, and those in
// the folder that the list does not have, which are never deleted here.
export async function importThemes({ root, check = false, fetchFn = fetch }) {
  const library = JSON.parse(readFileSync(join(root, "website/src/theme-library.json"), "utf8"));
  checkLibrary(library);
  const { upstream, themes } = library;
  const dir = join(root, "website/public/themes");

  const licenses = readLicenses(await download(fetchFn, upstream, "licenses.yml", LICENSES_MAX_BYTES));
  const imported = themes.filter((theme) => theme.from !== undefined);
  for (const { id, from, license } of imported)
    if (licenses.get(from) !== license)
      throw new Error(`${id}: listed as ${license}, but licenses.yml has ${licenses.get(from) ?? "no license"}`);

  const files = new Map();
  const names = new Map();
  for (let at = 0; at < imported.length; at += PARALLEL) {
    await Promise.all(
      imported.slice(at, at + PARALLEL).map(async ({ id, from }) => {
        const text = await download(fetchFn, upstream, `windowsterminal/${from}.json`, THEME_MAX_BYTES);
        try {
          const theme = convertScheme(text);
          files.set(`${id}.json`, theme.text);
          names.set(id, theme.name);
        } catch (error) {
          throw new Error(`${id}: ${error.message}`);
        }
      }),
    );
  }
  for (const { id, from } of themes) {
    if (from !== undefined) continue;
    try {
      const bytes = readFileSync(join(dir, `${id}.json`));
      // parseThemeFile of pwa/src/themes/parse-theme.ts refuses a larger file
      if (bytes.length > THEME_MAX_BYTES) throw new Error(`its file is larger than ${THEME_MAX_BYTES} bytes`);
      const theme = JSON.parse(bytes.toString("utf8"));
      checkTheme(theme);
      names.set(id, theme.name);
    } catch (error) {
      throw new Error(`${id}: ${error.message}`);
    }
  }
  files.set("licenses.txt", renderLicenses(library, names));

  const changed = [...files].filter(([name, text]) => {
    const path = join(dir, name);
    return !existsSync(path) || readFileSync(path, "utf8") !== text;
  });
  const listed = new Set(["licenses.txt", ...themes.map(({ id }) => `${id}.json`)]);
  const unlisted = existsSync(dir) ? readdirSync(dir).filter((name) => !listed.has(name)) : [];
  if (!check) {
    mkdirSync(dir, { recursive: true });
    for (const [name, text] of changed) writeFileSync(join(dir, name), text);
  }
  return { total: themes.length, changed: changed.map(([name]) => name).sort(), unlisted };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const args = process.argv.slice(2);
  if (args.some((arg) => arg !== "--check")) {
    console.error("usage: node scripts/import-library-themes.mjs [--check]");
    process.exit(2);
  }
  const check = args.length > 0;
  try {
    const root = fileURLToPath(new URL("..", import.meta.url));
    const { total, changed, unlisted } = await importThemes({ root, check });
    for (const name of changed) console.log(`${check ? "differs" : "wrote"}: ${name}`);
    for (const name of unlisted) console.error(`not in theme-library.json, remove it: ${name}`);
    console.log(`${total} themes, ${changed.length} files ${check ? "differ" : "written"}`);
    if (unlisted.length || (check && changed.length)) process.exitCode = 1;
  } catch (error) {
    const message = `${error.message}${error.cause ? ` (${error.cause.message})` : ""}`;
    // It may quote what was downloaded: no escape sequence of that reaches the terminal
    console.error(`import-library-themes: ${message.replace(/\p{Cc}/gu, "?")}`);
    process.exitCode = 1;
  }
}
