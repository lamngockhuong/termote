// node --test website/src/detect-platform.test.mjs
import assert from "node:assert/strict";
import { test } from "node:test";
import { detectPlatform } from "./detect-platform.mjs";

const UA = {
  macSafari:
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15",
  macChrome:
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
  iphone:
    "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
  android:
    "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
  windows:
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
  linux: "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
  linuxArm: "Mozilla/5.0 (X11; Linux aarch64; rv:133.0) Gecko/20100101 Firefox/133.0",
  chromeos:
    "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
};

test("a Mac without client hints: Apple silicon", () => {
  assert.deepEqual(detectPlatform({ userAgent: UA.macSafari }), { os: "darwin", arch: "arm64" });
});

test("a Mac whose client hints say x86: Intel", () => {
  const got = detectPlatform({
    userAgent: UA.macChrome,
    userAgentData: { platform: "macOS", mobile: false },
    arch: { architecture: "x86", bitness: "64" },
  });
  assert.deepEqual(got, { os: "darwin", arch: "amd64" });
});

test("an iPad, which says it is a Mac, is a tablet", () => {
  assert.deepEqual(detectPlatform({ userAgent: UA.macSafari, maxTouchPoints: 5 }), { os: "mobile", arch: null });
});

test("an iPhone and an Android phone get no computer download", () => {
  assert.equal(detectPlatform({ userAgent: UA.iphone, maxTouchPoints: 5 }).os, "mobile");
  assert.equal(detectPlatform({ userAgent: UA.android, maxTouchPoints: 5 }).os, "mobile");
  assert.equal(
    detectPlatform({ userAgent: UA.linux, userAgentData: { platform: "Android", mobile: false } }).os,
    "mobile",
  );
});

test("Windows: x64, or Arm when the client hints say so", () => {
  assert.deepEqual(detectPlatform({ userAgent: UA.windows }), { os: "windows", arch: "amd64" });
  const arm = detectPlatform({
    userAgent: UA.windows,
    userAgentData: { platform: "Windows", mobile: false },
    arch: { architecture: "arm", bitness: "64" },
  });
  assert.deepEqual(arm, { os: "windows", arch: "arm64" });
});

test("Linux: x64, or arm64 from the user agent or the client hints", () => {
  assert.deepEqual(detectPlatform({ userAgent: UA.linux }), { os: "linux", arch: "amd64" });
  assert.deepEqual(detectPlatform({ userAgent: UA.linuxArm }), { os: "linux", arch: "arm64" });
  assert.deepEqual(
    detectPlatform({ userAgent: "", userAgentData: { platform: "Linux", mobile: false }, arch: { architecture: "arm" } }),
    { os: "linux", arch: "arm64" },
  );
});

test("an unknown system gets no first choice", () => {
  assert.deepEqual(detectPlatform({ userAgent: UA.chromeos }), { os: null, arch: null });
  assert.deepEqual(detectPlatform({ userAgent: "curl/8.0" }), { os: null, arch: null });
  assert.deepEqual(detectPlatform(), { os: null, arch: null });
});
