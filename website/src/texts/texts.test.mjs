// node --test website/src/texts/texts.test.mjs
import assert from "node:assert/strict";
import { test } from "node:test";
import { DOWNLOAD } from "./download.mjs";
import { FOOTER } from "./footer.mjs";
import { SITE_TEXTS } from "./site.mjs";
import { fill, parts, textsFor } from "./texts.mjs";
import { THEMES } from "./themes.mjs";

const TABLES = { DOWNLOAD, FOOTER, SITE_TEXTS, THEMES };

// [["card.by", "{mode} by {author}"], ...]
const flat = (words, at = "") =>
  Object.entries(words).flatMap(([key, value]) =>
    value !== null && typeof value === "object" ? flat(value, `${at}${key}.`) : [[at + key, value]],
  );
const placeholders = (text) => (text.match(/\{\w+\}/g) ?? []).sort();

// Every text of every table and language
function* all() {
  for (const [name, table] of Object.entries(TABLES)) {
    for (const [lang, words] of Object.entries(table)) {
      for (const [key, text] of flat(words)) yield { table, key, text, where: `${name}.${lang}.${key}` };
    }
  }
}

test("every text is a string, not empty and without HTML", () => {
  for (const { text, where } of all()) {
    assert.equal(typeof text, "string", where);
    assert.notEqual(text.trim(), "", where);
    assert.doesNotMatch(text, /<\/?[a-z]|&[a-z#]\w*;/i, where);
  }
});

test("a translation has no key English lacks, and the same placeholders", () => {
  for (const { table, key, text, where } of all()) {
    const english = new Map(flat(table.en)).get(key);
    assert.ok(english !== undefined, `${where} is not in English`);
    assert.deepEqual(placeholders(text), placeholders(english), where);
  }
});

test("Vietnamese has every text", () => {
  const keys = (words) => flat(words).map(([key]) => key).sort();
  for (const [name, table] of Object.entries(TABLES)) assert.deepEqual(keys(table.vi), keys(table.en), name);
});

test("a language without a text shows the English one", () => {
  const table = { en: { a: "A", b: { c: "C", d: "D" } }, xx: { b: { d: "Đ" } } };
  assert.deepEqual(textsFor(table, "xx"), { a: "A", b: { c: "C", d: "Đ" } });
  assert.deepEqual(textsFor(table, "yy"), table.en);
});

test("fill puts each value in once, as it is", () => {
  assert.equal(fill("{b} by {a}", { a: "$&", b: "{a}" }), "{a} by $&");
  assert.throws(() => fill("{a}", {}), /no value for \{a\}/);
});

test("parts cuts a text at its placeholders", () => {
  assert.deepEqual(parts("Made with {heart}."), [{ text: "Made with " }, { slot: "heart" }, { text: "." }]);
  assert.deepEqual(parts("None"), [{ text: "None" }]);
});
