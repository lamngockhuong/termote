import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath, pathToFileURL } from "node:url";
import { defineConfig } from "astro/config";
import sitemap from "@astrojs/sitemap";
import starlight from "@astrojs/starlight";
import starlightLlmsTxt from "starlight-llms-txt";
import starlightVersions from "starlight-versions";
import { ARCHIVED, MOVED } from "./src/archived.mjs";
import { ENGLISH, LOCALES, localeOfPath } from "./src/locales.mjs";
import { sitePages } from "./src/site-pages.mjs";
import { SITE_TEXTS } from "./src/texts/site.mjs";
import { desktopDownloads, parseDesktopReleases } from "./src/desktop-release.mjs";

// Page views and four events (src/scripts/track-events.js), counted by
// GoatCounter: no cookie, never on localhost; what it receives is in the
// Privacy Policy (src/content/docs/privacy.mdx). Not in the demo (/demo/),
// which is the PWA's own page. The script is pinned by its hash: a new
// version of count.js is a change here.
const GOATCOUNTER = "https://termote.goatcounter.com/count";
const GOATCOUNTER_SCRIPT = "https://gc.zgo.at/count.v4.js";
const GOATCOUNTER_SRI = "sha384-nRw6qfbWyJha9LhsOtSb2YJDyZdKvvCFh0fJYlkquSFjUxp9FVNugbfy8q1jdxI+";
const trackEvents = readFileSync(new URL("./src/scripts/track-events.js", import.meta.url), "utf8");

const SITE = "https://termote.ohnice.app";

// The download page's links (src/pages/download.astro): the desktop app of
// the version the site is built from, each file from the newest stable
// release that has it. The deploy reads the releases and sets
// TERMOTE_DESKTOP_RELEASES (deploy-website.yml); unset, every file is this
// version's. Read here, not in the page: Vite bundles the page.
const cliVersion = /var cliVersion = "(\d+\.\d+\.\d+)"/.exec(
  readFileSync(new URL("../server/cli_version.go", import.meta.url), "utf8"),
)?.[1];
if (!cliVersion) throw new Error("no version in server/cli_version.go");
const DESKTOP = desktopDownloads(cliVersion, parseDesktopReleases(process.env.TERMOTE_DESKTOP_RELEASES));

// Every page with a source file, for the sitemap and, as __TERMOTE_PAGES__,
// src/route-data.ts: Vite bundles that one, so it cannot read the folders.
const PAGES = sitePages(fileURLToPath(new URL(".", import.meta.url)));

// A sidebar entry's name in every language (src/texts/site.mjs)
const label = (key) => ({
  label: SITE_TEXTS.en.sidebar[key],
  translations: Object.fromEntries(
    LOCALES.filter(({ lang }) => lang !== ENGLISH.lang && SITE_TEXTS[lang]?.sidebar?.[key]).map(({ lang }) => [
      lang,
      SITE_TEXTS[lang].sidebar[key],
    ]),
  ),
});

// The date of the last commit to a page's source, for the sitemap's lastmod:
// a build date would mark every page changed on every release. Needs the
// full history (deploy-website.yml checks out with fetch-depth 0); undefined
// for a page with no source here, such as the demo.
function lastCommitDate(pathname) {
  const slug = pathname.replace(/^\/|\/$/g, "") || "index";
  const base = fileURLToPath(new URL(`./src/content/docs/${slug}`, import.meta.url));
  const file = [".mdx", ".md", "/index.mdx", "/index.md"].map((ext) => base + ext).find(existsSync);
  if (!file) return undefined;
  const date = execFileSync("git", ["log", "-1", "--format=%cI", "--", file], { encoding: "utf8" }).trim();
  return date || undefined;
}

// Starlight's Steps, Tabs and FileTree parse their HTML with satteri, whose
// loader requires its native binding by package name. Bundled into a
// prerender chunk, that require ran from dist/ and found whichever binding
// was reachable from there (pnpm's hoisted one, through the bin shims'
// NODE_PATH): with two satteri releases installed (Starlight's, and
// @astrojs/markdown-satteri's), another release's on some installs, which
// reads its trees wrong (RangeError: Invalid typed array length). Left
// external (by file URL, which a prerender chunk imports on every OS),
// satteri loads from its own folder, next to its own binding.
const satteriExternal = {
  name: "termote:satteri-external",
  apply: "build",
  enforce: "pre",
  async resolveId(id, importer, options) {
    if (id !== "satteri") return null;
    const resolved = await this.resolve(id, importer, { ...options, skipSelf: true });
    return resolved && { id: pathToFileURL(resolved.id).href, external: true };
  },
};

export default defineConfig({
  site: SITE,
  vite: {
    define: { __TERMOTE_DESKTOP__: JSON.stringify(DESKTOP), __TERMOTE_PAGES__: JSON.stringify([...PAGES]) },
    plugins: [satteriExternal],
  },
  integrations: [
    // Starlight adds no sitemap of its own when one is here; the i18n block
    // keeps its hreflang alternates, made of the pages the filter leaves
    sitemap({
      i18n: {
        defaultLocale: ENGLISH.lang,
        locales: Object.fromEntries(LOCALES.map(({ prefix, lang }) => [prefix || lang, lang])),
      },
      // Not the archived docs, nor the pages that only send a reader on, nor
      // a page in English under another language's prefix (Starlight's
      // fallback, whose canonical is the English page: src/route-data.ts)
      filter: (page) => {
        const path = new URL(page).pathname;
        const fallback = localeOfPath(path) !== ENGLISH && !PAGES.has(path);
        return !ARCHIVED.test(path) && !MOVED.test(path) && !fallback;
      },
      // The interactive demo: the PWA's demo build, which deploy-website.yml
      // copies into the site after this build
      customPages: [`${SITE}/demo/`],
      serialize(item) {
        const lastmod = lastCommitDate(new URL(item.url).pathname);
        return lastmod ? { ...item, lastmod } : item;
      },
    }),
    starlight({
      plugins: [
        // The root docs are the current release (1.0 or later); 0.x is archived under
        // /0.x/ and kept out of search (src/route-data.ts, the sitemap filter).
        starlightVersions({
          current: { label: "Latest" },
          versions: [{ slug: "0.x" }],
        }),
        // /llms.txt, /llms-full.txt and /llms-small.txt of the current docs;
        // a coding agent that sets Termote up reads /agents.md first. The
        // site serves website/llms.txt, llms-full.txt and llms-small.txt
        // from the tag in place of the generated ones; CI checks llms.txt
        // whenever it builds the site, and llms-full.txt and llms-small.txt
        // (`make llms`) on release-please's pull request only.
        starlightLlmsTxt({
          description:
            "Termote serves a PWA that controls terminal sessions (tmux, Herdr, Zellij, herdr-core) of a machine from a phone or another computer.",
          details:
            "Coding agents asked to install, start or check Termote: follow [the agent guide](https://termote.ohnice.app/agents.md). Once installed, `termote help agent` prints the guide for the installed version.",
          // llms-full.txt cannot leave pages out (starlight-llms-txt 0.12.0):
          // the archived 0.x docs go last there, and out of llms-small.txt.
          exclude: ["0.x/**"],
          demote: ["0.x/**"],
        }),
      ],
      components: {
        Footer: "./src/components/Footer.astro",
        // The owl drawn inline, to blink on hover
        SiteTitle: "./src/components/SiteTitle.astro",
      },
      title: "Termote",
      // For a page without one of its own; in another language, route-data.ts
      description: SITE_TEXTS.en.description,
      // Prompt Owl, generated from assets/branding by `make brand-assets`.
      // The header draws it inline (src/components/SiteTitle.astro), which
      // does not read this option; kept so dropping the override brings the
      // image logo back.
      logo: {
        light: "./src/assets/brand/symbol-light.svg",
        dark: "./src/assets/brand/symbol-dark.svg",
        alt: "",
      },
      customCss: ["./src/styles/custom.css"],
      // noindex for the archived 0.x docs, JSON-LD, the links between languages
      routeMiddleware: "./src/route-data.ts",
      // The date of the page's last commit, from git (full history in CI)
      lastUpdated: true,
      // "Edit page" opens the page's source on main
      editLink: { baseUrl: "https://github.com/lamngockhuong/termote/edit/main/website/" },
      favicon: "/favicon.svg",
      head: [
        { tag: "link", attrs: { rel: "apple-touch-icon", href: "/apple-touch-icon.png" } },
        { tag: "meta", attrs: { property: "og:image", content: "https://termote.ohnice.app/og-image.png" } },
        { tag: "meta", attrs: { property: "og:image:type", content: "image/png" } },
        { tag: "meta", attrs: { property: "og:image:width", content: "1280" } },
        { tag: "meta", attrs: { property: "og:image:height", content: "640" } },
        { tag: "meta", attrs: { property: "og:image:alt", content: "Termote: Your Terminal, Anywhere." } },
        { tag: "meta", attrs: { name: "twitter:card", content: "summary_large_image" } },
        { tag: "meta", attrs: { name: "twitter:image", content: "https://termote.ohnice.app/og-image.png" } },
        {
          tag: "script",
          attrs: {
            "data-goatcounter": GOATCOUNTER,
            async: true,
            src: GOATCOUNTER_SCRIPT,
            integrity: GOATCOUNTER_SRI,
            crossorigin: "anonymous",
          },
        },
        { tag: "script", content: trackEvents },
        // Fetch an internal page when the pointer rests on its link or a
        // finger touches it, so it opens at once; not the demo, a whole app
        {
          tag: "script",
          attrs: { type: "speculationrules" },
          content: JSON.stringify({
            prefetch: [
              {
                where: { and: [{ href_matches: "/*" }, { not: { href_matches: "/demo/*" } }] },
                eagerness: "moderate",
              },
            ],
          }),
        },
      ],
      social: [
        {
          icon: "github",
          label: "GitHub",
          href: "https://github.com/lamngockhuong/termote",
        },
      ],
      defaultLocale: "root",
      locales: Object.fromEntries(LOCALES.map(({ prefix, label, lang }) => [prefix || "root", { label, lang }])),
      sidebar: [
        { ...label("gettingStarted"), link: "/getting-started/" },
        { ...label("download"), link: "/download/" },
        {
          ...label("installation"),
          items: [
            { ...label("container"), link: "/installation/docker/" },
            { ...label("native"), link: "/installation/native/" },
            { ...label("desktopApp"), link: "/installation/desktop/" },
            { ...label("installWithAnAgent"), link: "/installation/agent/" },
            { label: "Tailscale", link: "/installation/tailscale/" },
            { label: "Cloudflare Tunnel", link: "/installation/cloudflare/" },
          ],
        },
        {
          ...label("guides"),
          items: [
            { ...label("claudeCodeFromYourPhone"), link: "/guides/claude-code-from-phone/" },
            { ...label("remoteControlAlternatives"), link: "/guides/remote-control-alternatives/" },
          ],
        },
        {
          ...label("usage"),
          items: [
            { ...label("agentChat"), link: "/usage/agent-chat/" },
            { ...label("agentOverview"), link: "/usage/overview/" },
            { ...label("colorThemes"), link: "/usage/themes/" },
            { ...label("themeLibrary"), link: "/themes/" },
            { ...label("files"), link: "/usage/files/" },
            { ...label("editingFiles"), link: "/usage/file-editing/" },
            { ...label("filePreviews"), link: "/usage/file-previews/" },
            { ...label("changes"), link: "/usage/changes/" },
            { ...label("commandGate"), link: "/usage/command-gate/" },
            { ...label("gestures"), link: "/usage/gestures/" },
            { ...label("herdrPlugin"), link: "/usage/herdr-plugin/" },
            { ...label("keyboard"), link: "/usage/keyboard/" },
            { ...label("keyboardShortcuts"), link: "/usage/keyboard-shortcuts/" },
            { ...label("machines"), link: "/usage/machines/" },
            { ...label("orchestrator"), link: "/usage/orchestrator/" },
            { ...label("pairADevice"), link: "/usage/devices/" },
            { ...label("promptTemplates"), link: "/usage/prompt-templates/" },
            { ...label("securityModel"), link: "/usage/security/" },
            { ...label("sessions"), link: "/usage/sessions/" },
            { ...label("settings"), link: "/usage/settings/" },
            { ...label("tasks"), link: "/usage/tasks/" },
          ],
        },
        { ...label("about"), link: "/about/" },
        { ...label("changelog"), link: "https://github.com/lamngockhuong/termote/releases" },
      ],
    }),
  ],
});
