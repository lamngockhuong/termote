declare const __APP_NAME__: string
declare const __APP_VERSION__: string

export const APP_INFO = {
  /* v8 ignore start */
  name: __APP_NAME__ ?? 'Termote',
  version: __APP_VERSION__ ?? '0.0.0',
  /* v8 ignore stop */
  // The wordmark as people read it; `name` is the npm package name
  displayName: 'Termote',
  // i18n-ignore: package metadata; About shows settings.about.description
  description: 'Terminal + Remote — control CLI tools from anywhere',
  author: {
    name: 'Lam Ngoc Khuong',
    url: 'https://khuong.dev',
  },
  repository: 'https://github.com/lamngockhuong/termote',
  license: 'MIT',
  links: {
    docs: 'https://termote.ohnice.app/',
    usageDocs: 'https://termote.ohnice.app/usage/overview/',
    // The website's list, which can grow without a release of Termote
    otherApps: 'https://termote.ohnice.app/about/#other-projects',
    changelog: 'https://github.com/lamngockhuong/termote/releases',
    issues: 'https://github.com/lamngockhuong/termote/issues',
    // public/theme-licenses.txt, for the desktop app: it opens only pages of
    // other hosts
    themeLicenses:
      'https://github.com/lamngockhuong/termote/blob/main/pwa/public/theme-licenses.txt',
  },
  // The author's other apps, by their home pages. About shows them as plain
  // links; nothing is loaded from these sites.
  otherApps: {
    aiTeamKit: { name: 'AI Team Kit', url: 'https://atk.khuong.dev/' },
    githubFlex: {
      name: 'GitHub Flex',
      url: 'https://github-flex.ohnice.app/',
    },
    specpin: { name: 'Specpin', url: 'https://specpin.ohnice.app/' },
    tabRest: { name: 'TabRest', url: 'https://tabrest.ohnice.app/' },
  },
  sponsor: {
    momo: 'https://me.momo.vn/khuong',
    github: 'https://github.com/sponsors/lamngockhuong',
    buyMeACoffee: 'https://buymeacoffee.com/lamngockhuong',
  },
}
