// The desktop app's screenshots: a copy of the Windows app, window and title
// bar included, showing the Chat view of the performance measurement's demo
// server (scripts/perf/demo-server.sh), in English and Vietnamese. Writes
// video/public/ui/desktop-app-chat.png (the README's, video/src/readme-shots.tsx)
// and website/src/assets/screenshots/desktop-app(.vi).webp.
//
// From WSL on Windows with mirrored networking, like the measurement
// (docs/performance-measurement.md), after `make build build-desktop-windows`
// (a development build: its DevTools port is how the page is driven):
//
//   node video/capture/desktop-app.mjs
//
// Everything it starts is its own and stopped at the end: the demo server in
// /tmp/termote-shots-<pid> (its own HOME, XDG dirs and Herdr socket), and in
// your Windows temporary folder a copy of the app named termote-shots-<pid>.exe
// with its own LOCALAPPDATA and APPDATA, so your own copy of the app can stay
// open. The copy's window shows on your screen while it runs.
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import { createRequire } from "node:module";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../..", import.meta.url));
const require = createRequire(path.join(root, "pwa/package.json"));
const { chromium } = require("@playwright/test");
const sharp = createRequire(path.join(root, "website/package.json"))("sharp");

const powershell = "/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe";
const port = 9341;
const exe = path.join(root, "desktop/termote-desktop.exe");
const demoServer = path.join(root, "scripts/perf/demo-server.sh");
const demoDir = `/tmp/termote-shots-${process.pid}`;
const name = `termote-shots-${process.pid}`;

function fail(msg) {
  console.error(msg);
  process.exit(1);
}
if (!fs.existsSync(powershell)) fail("run it from WSL on Windows");
if (execFileSync("wslinfo", ["--networking-mode"]).toString().trim() !== "mirrored") {
  fail("WSL needs mirrored networking to reach the app's DevTools port (docs/performance-measurement.md)");
}
if (!fs.existsSync(exe)) fail("no desktop/termote-desktop.exe: run make build-desktop-windows first");
const portBusy = await new Promise((resolve) => {
  const s = net.connect(port, "127.0.0.1", () => (s.destroy(), resolve(true)));
  s.on("error", () => resolve(false));
});
if (portBusy) fail(`port ${port} already answers: is another copy running?`);

// powershell.exe from a Windows folder: from a WSL one it warns about UNC paths
const ps = (args) =>
  execFileSync(powershell, ["-NoProfile", "-ExecutionPolicy", "Bypass", ...args], { cwd: "/mnt/c", stdio: ["ignore", "pipe", "inherit"] })
    .toString()
    .trim();
const winTemp = ps(["-Command", "[IO.Path]::GetTempPath()"]);
const winDir = `${winTemp}${name}`;
const winDirWsl = execFileSync("wslpath", ["-u", winDir]).toString().trim();
const distro = execFileSync("wslpath", ["-w", "/"]).toString().trim().match(/^\\\\wsl(?:\.localhost|\$)\\([^\\]+)/i)?.[1];
if (!distro) fail("cannot tell the WSL distro");

const owned = [];
function stopCopies() {
  for (const { pid, start } of owned.splice(0)) {
    ps(["-File", `${winDir}\\sample.ps1`, "-Action", "stop", "-RootPid", String(pid), "-RootStart", start]);
  }
}

try {
  fs.mkdirSync(winDirWsl, { recursive: true });
  fs.copyFileSync(exe, path.join(winDirWsl, `${name}.exe`));
  fs.copyFileSync(path.join(root, "scripts/perf/sample.ps1"), path.join(winDirWsl, "sample.ps1"));
  fs.copyFileSync(path.join(root, "video/capture/window-shot.ps1"), path.join(winDirWsl, "window-shot.ps1"));
  // The Termote the app runs (TERMOTE_DESKTOP_TERMOTE): the demo's
  const cli = `${demoDir}-cli.sh`;
  fs.writeFileSync(cli, `#!/bin/sh\nexec '${demoServer}' cli '${demoDir}' "$@"\n`, { mode: 0o700 });
  fs.writeFileSync(path.join(winDirWsl, "termote.cmd"), `@"%SystemRoot%\\System32\\wsl.exe" -d ${distro} --exec ${cli} %*\r\n`);
  console.log("starting the demo server (scripts/perf/demo-server.sh)");
  execFileSync(demoServer, ["start", demoDir], { stdio: ["ignore", "ignore", "inherit"] });

  for (const lang of ["en", "vi"]) {
    // A fresh data folder for each language: its welcome screen picks it
    const launched = JSON.parse(
      ps(["-File", `${winDir}\\sample.ps1`, "-Action", "launch-app", "-Exe", `${winDir}\\${name}.exe`, "-DataDir", `${winDir}\\data-${lang}`, "-Termote", `${winDir}\\termote.cmd`, "-Port", String(port)]),
    );
    owned.push(launched);
    let browser;
    for (let i = 0; i < 60 && !browser; i++) {
      browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`).catch(() => null);
      if (!browser) await new Promise((r) => setTimeout(r, 1000));
    }
    if (!browser) throw new Error("the app's DevTools never answered");
    // The app's page, once it has loaded (a startup screen may come first)
    let page;
    for (let i = 0; i < 60 && !page; i++) {
      page = browser.contexts().flatMap((c) => c.pages()).find((p) => p.url().startsWith("http://wails.localhost"));
      if (!page) await new Promise((r) => setTimeout(r, 1000));
    }
    if (!page) throw new Error("no page of the app");
    await page.locator("button", { hasText: new RegExp(`^${lang.toUpperCase()}$`) }).click({ timeout: 60000 });
    await page.getByRole("button", { name: /^(Open the terminal|Mở terminal)$/ }).click();
    // The demo's first pane (acme-api's Claude Code) in the Chat view
    await page.evaluate(() => {
      location.hash = `${location.hash.split("?")[0]}?view=chat`;
    });
    await page.getByText("Want me to run the tests?").waitFor({ timeout: 30000 });
    await page.waitForTimeout(1500);
    const png = path.join(winDirWsl, `chat-${lang}.png`);
    ps(["-File", `${winDir}\\window-shot.ps1`, "-RootPid", String(launched.pid), "-Out", `${winDir}\\chat-${lang}.png`]);
    await browser.close().catch(() => {});
    stopCopies();
    const site = path.join(root, `website/src/assets/screenshots/desktop-app${lang === "en" ? "" : ".vi"}.webp`);
    await sharp(png).resize({ width: 1440 }).webp({ quality: 82 }).toFile(site);
    console.log(site);
    if (lang === "en") {
      const ui = path.join(root, "video/public/ui/desktop-app-chat.png");
      fs.copyFileSync(png, ui);
      console.log(ui);
    }
  }
} finally {
  stopCopies();
  execFileSync(demoServer, ["stop", demoDir], { stdio: ["ignore", "ignore", "inherit"] });
  fs.rmSync(`${demoDir}-cli.sh`, { force: true });
  fs.rmSync(winDirWsl, { recursive: true, force: true });
}
