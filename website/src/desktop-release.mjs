// The desktop app's files the download page (src/pages/download.astro) links
// to, as release.yml names them: termote-desktop-<v>-<os>-<arch><ext>. No
// file or environment access here: astro.config.mjs reads the version and
// the deploy's release list and passes the result to the page.
//
// A release can ship without some of these files (release.yml ships the 8
// installers only with the 6 portable ones: 0, 6 or 14), so each file comes from
// the newest stable release that has it, never newer than the site's own
// version; a file no such release has is null, and the page sends the reader
// to the Desktop App page instead.

export const RELEASES = "https://github.com/lamngockhuong/termote/releases";

// Per target, its installers (the recommended files) and its portable file,
// which is also the one the app updates itself from
export const TARGETS = [
  { os: "darwin", arch: "arm64", installers: [".dmg"], portable: ".zip" },
  { os: "darwin", arch: "amd64", installers: [".dmg"], portable: ".zip" },
  { os: "windows", arch: "amd64", installers: ["-setup.exe"], portable: ".zip" },
  { os: "windows", arch: "arm64", installers: ["-setup.exe"], portable: ".zip" },
  { os: "linux", arch: "amd64", installers: [".deb", ".rpm"], portable: ".AppImage" },
  { os: "linux", arch: "arm64", installers: [".deb", ".rpm"], portable: ".AppImage" },
];

// The 14 files, each as the part of its name after the version
export const FILE_KEYS = TARGETS.flatMap((t) => [...t.installers, t.portable].map((ext) => `${t.os}-${t.arch}${ext}`));

const VERSION_RE = /^(\d+)\.(\d+)\.(\d+)$/;

function compareVersions(a, b) {
  const x = VERSION_RE.exec(a).slice(1).map(Number);
  const y = VERSION_RE.exec(b).slice(1).map(Number);
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i];
  return 0;
}

// The deploy's release list (TERMOTE_DESKTOP_RELEASES), or undefined when it
// is not set (local builds, pull requests). Set but not JSON is an error.
export function parseDesktopReleases(text) {
  if (text === undefined || text === "") return undefined;
  try {
    return JSON.parse(text);
  } catch {
    throw new Error("TERMOTE_DESKTOP_RELEASES is not JSON");
  }
}

// The download page's data for the site's version. releases is
// [{ version: "X.Y.Z", files: ["darwin-arm64.dmg", ...] }, ...] as the deploy
// read it, or undefined: then every file is the site's own version's. A file
// name the targets do not make is ignored, never shown; any other shape is an
// error, so a broken query fails the build rather than the page.
export function desktopDownloads(version, releases) {
  if (typeof version !== "string" || !VERSION_RE.test(version)) {
    throw new Error(`not a release version: ${JSON.stringify(version)}`);
  }
  let list = [{ version, files: FILE_KEYS }];
  if (releases !== undefined) {
    if (!Array.isArray(releases)) throw new Error("TERMOTE_DESKTOP_RELEASES is not a list");
    for (const r of releases) {
      const ok =
        r !== null &&
        typeof r === "object" &&
        typeof r.version === "string" &&
        VERSION_RE.test(r.version) &&
        Array.isArray(r.files) &&
        r.files.every((f) => typeof f === "string");
      if (!ok) throw new Error("TERMOTE_DESKTOP_RELEASES holds an entry that is not { version, files }");
    }
    // 1.0 or later, and never newer than the site's own version; newest first
    list = releases
      .filter((r) => Number(VERSION_RE.exec(r.version)[1]) >= 1 && compareVersions(r.version, version) <= 0)
      .sort((a, b) => compareVersions(b.version, a.version));
  }
  const file = (key) => {
    const r = list.find((rel) => rel.files.includes(key));
    if (!r) return null;
    const name = `termote-desktop-${r.version}-${key}`;
    return { version: r.version, name, url: `${RELEASES}/download/v${r.version}/${name}` };
  };
  return {
    version,
    notes: `${RELEASES}/tag/v${version}`,
    targets: TARGETS.map((t) => ({
      os: t.os,
      arch: t.arch,
      installers: t.installers.map((ext) => ({ ext, file: file(`${t.os}-${t.arch}${ext}`) })),
      portable: { ext: t.portable, file: file(`${t.os}-${t.arch}${t.portable}`) },
    })),
  };
}
