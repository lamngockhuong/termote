// node --test website/src/desktop-release.test.mjs
import assert from "node:assert/strict";
import { test } from "node:test";
import { desktopDownloads, FILE_KEYS, parseDesktopReleases } from "./desktop-release.mjs";

const PORTABLE = FILE_KEYS.filter((k) => /\.(zip|AppImage)$/.test(k));

// Every file of the result, by key
function files(d) {
  const out = {};
  for (const t of d.targets) {
    for (const f of [...t.installers, t.portable]) out[`${t.os}-${t.arch}${f.ext}`] = f.file;
  }
  return out;
}

test("the targets make the 14 files release.yml publishes", () => {
  assert.equal(FILE_KEYS.length, 14);
  assert.equal(PORTABLE.length, 6);
  assert.ok(FILE_KEYS.includes("windows-arm64-setup.exe"));
  assert.ok(FILE_KEYS.includes("linux-amd64.rpm"));
});

test("unset: every file of the site's own version", () => {
  const d = desktopDownloads("2.42.0", parseDesktopReleases(undefined));
  assert.equal(d.version, "2.42.0");
  assert.equal(d.notes, "https://github.com/lamngockhuong/termote/releases/tag/v2.42.0");
  const all = files(d);
  assert.equal(Object.keys(all).length, 14);
  assert.deepEqual(all["darwin-arm64.dmg"], {
    version: "2.42.0",
    name: "termote-desktop-2.42.0-darwin-arm64.dmg",
    url: "https://github.com/lamngockhuong/termote/releases/download/v2.42.0/termote-desktop-2.42.0-darwin-arm64.dmg",
  });
  assert.equal(parseDesktopReleases(""), undefined);
});

test("the tag with all 14 files", () => {
  const d = desktopDownloads("2.42.0", [
    { version: "2.42.0", files: FILE_KEYS },
    { version: "2.41.0", files: PORTABLE },
  ]);
  for (const f of Object.values(files(d))) assert.equal(f.version, "2.42.0");
});

test("the tag with the 6 portable files: installers from an older release that has them", () => {
  const d = desktopDownloads("2.43.0", [
    { version: "2.43.0", files: PORTABLE },
    { version: "2.41.0", files: PORTABLE },
    { version: "2.42.0", files: FILE_KEYS },
  ]);
  const all = files(d);
  assert.equal(all["linux-amd64.AppImage"].version, "2.43.0");
  assert.equal(all["linux-amd64.deb"].version, "2.42.0");
  assert.equal(
    all["windows-arm64-setup.exe"].url,
    "https://github.com/lamngockhuong/termote/releases/download/v2.42.0/termote-desktop-2.42.0-windows-arm64-setup.exe",
  );
});

test("the tag with 6 files and no older installers: those are absent", () => {
  const d = desktopDownloads("2.41.0", [
    { version: "2.41.0", files: PORTABLE },
    { version: "2.40.0", files: PORTABLE },
  ]);
  const all = files(d);
  assert.equal(Object.values(all).filter((f) => f?.version === "2.41.0").length, 6);
  assert.equal(Object.values(all).filter((f) => f === null).length, 8);
});

test("the tag with 0 files and none older: every file absent", () => {
  const d = desktopDownloads("2.37.0", []);
  assert.ok(Object.values(files(d)).every((f) => f === null));
  assert.equal(d.targets.length, 6);
});

test("a release newer than the site, or before 1.0, is not used", () => {
  const d = desktopDownloads("2.41.0", [
    { version: "2.42.0", files: FILE_KEYS },
    { version: "0.9.0", files: FILE_KEYS },
  ]);
  assert.ok(Object.values(files(d)).every((f) => f === null));
});

test("a name the targets do not make is ignored, never shown", () => {
  const hostile = 'darwin-arm64.dmg"><script>alert(1)</script>';
  const d = desktopDownloads("2.42.0", [{ version: "2.42.0", files: [hostile, "../../evil.dmg", "darwin-arm64.zip"] }]);
  const all = files(d);
  assert.equal(all["darwin-arm64.dmg"], null);
  assert.equal(all["darwin-arm64.zip"].version, "2.42.0");
  assert.ok(!JSON.stringify(d).includes("script"));
  assert.ok(!JSON.stringify(d).includes("evil"));
});

test("a list of another shape fails the build", () => {
  assert.throws(() => parseDesktopReleases("{not json"), /not JSON/);
  assert.throws(() => desktopDownloads("2.42.0", { "2.42.0": [] }), /not a list/);
  assert.throws(() => desktopDownloads("2.42.0", [{ version: "v2.42.0", files: [] }]), /not \{ version, files \}/);
  assert.throws(() => desktopDownloads("2.42.0", [{ version: "2.42.0", files: [1] }]), /not \{ version, files \}/);
  assert.throws(() => desktopDownloads("2.42.0", [null]), /not \{ version, files \}/);
  assert.throws(() => desktopDownloads("2.42", undefined), /not a release version/);
});
