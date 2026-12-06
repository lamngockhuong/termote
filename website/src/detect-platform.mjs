// Which desktop app the download page offers first, from what the browser
// tells: its user agent, navigator.userAgentData ({ platform, mobile }), the
// touch points (an iPad says it is a Mac) and the architecture its client
// hints give ({ architecture, bitness } from getHighEntropyValues), when it
// gives them. Returns { os, arch }: os is "darwin", "windows" or "linux" for
// a computer, "mobile" for a phone or tablet (the app is for computers; the
// phone uses the PWA), or null when it cannot tell; arch is "arm64" or
// "amd64" for a computer.
export function detectPlatform({ userAgent = "", userAgentData, maxTouchPoints = 0, arch } = {}) {
  const platform = userAgentData?.platform ?? "";
  const mac = platform === "macOS" || /Macintosh|Mac OS X/.test(userAgent);
  if (
    userAgentData?.mobile === true ||
    /^(?:Android|iOS)$/.test(platform) ||
    /Android|iPhone|iPad|iPod/.test(userAgent) ||
    (mac && maxTouchPoints > 1)
  ) {
    return { os: "mobile", arch: null };
  }
  let os = null;
  if (platform === "Windows" || /Windows/.test(userAgent)) os = "windows";
  else if (mac) os = "darwin";
  // not ChromeOS (CrOS also says Linux in the user agent)
  else if (platform === "Linux" || (/Linux|X11/.test(userAgent) && !/CrOS/.test(userAgent))) os = "linux";
  if (os === null) return { os: null, arch: null };

  let cpu;
  if (arch?.architecture === "arm") cpu = "arm64";
  else if (arch?.architecture === "x86") cpu = "amd64";
  else if (/aarch64|arm64/i.test(userAgent)) cpu = "arm64";
  // a Mac without client hints (Safari, Firefox): Apple silicon, what Macs
  // have sold with since 2020
  else cpu = os === "darwin" ? "arm64" : "amd64";
  return { os, arch: cpu };
}
