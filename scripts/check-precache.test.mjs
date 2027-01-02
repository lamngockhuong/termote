// Run: node --test scripts/check-precache.test.mjs
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { forbiddenUrls, precacheUrls } from "./check-precache.mjs";

const SCRIPT = fileURLToPath(new URL("check-precache.mjs", import.meta.url));
const worker = (...urls) =>
  `self.x=[1];precacheAndRoute([${urls.map((u) => `{url:"${u}",revision:null}`).join(",")}],{});route("assets/i18n/")`;

test("reads the URLs of the precache manifest alone", () => {
  assert.deepEqual(precacheUrls(worker("index.html", "assets/a-12345678.js")), ["index.html", "assets/a-12345678.js"]);
  assert.throws(() => precacheUrls("self.x=1"), /no precacheAndRoute/);
  assert.throws(() => precacheUrls("precacheAndRoute([{url:"), /not closed/);
});

test("refuses a message catalog fetched when its language is picked", () => {
  const catalog = "assets/i18n/zh-CN-BcDeFgHi.js";
  assert.deepEqual(forbiddenUrls(["index.html", catalog]), [catalog]);
});

test("refuses the document viewers, never a name whose hash spells one", () => {
  const viewers = ["assets/doc/x-12345678.js", "assets/pdf-12345678.js", "assets/mammoth-12345678.js"];
  assert.deepEqual(forbiddenUrls([...viewers, "assets/index-DoCX48Fu.js"]), viewers);
});

test("exits 1 and names what is precached, 0 when nothing is refused", () => {
  const dir = mkdtempSync(join(tmpdir(), "check-precache-"));
  const run = (text) => {
    const file = join(dir, "sw.js");
    writeFileSync(file, text);
    return spawnSync(process.execPath, [SCRIPT, file], { encoding: "utf8" });
  };
  try {
    assert.equal(run(worker("index.html")).status, 0);
    const bad = run(worker("index.html", "assets/i18n/ja-12345678.js"));
    assert.equal(bad.status, 1);
    assert.match(bad.stderr, /assets\/i18n\/ja-/);
    assert.equal(run(worker()).status, 1);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
