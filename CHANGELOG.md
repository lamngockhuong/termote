# Changelog

## [2.55.0](https://github.com/lamngockhuong/termote/compare/v2.54.0...v2.55.0) (2027-01-02)


### Features

* **cli:** prefer herdr-core and Herdr on a first start, and start them ([#1672](https://github.com/lamngockhuong/termote/issues/1672)) ([2693e67](https://github.com/lamngockhuong/termote/commit/2693e67b8e081e03ad685cc210569ab9b1ec7d29))
* **desktop:** prepare the desktop app and push for more languages ([#1694](https://github.com/lamngockhuong/termote/issues/1694)) ([dea35d1](https://github.com/lamngockhuong/termote/commit/dea35d1e684b7dac06384a716225e73dd6b7f649))
* **desktop:** prepare the system's own texts for more languages ([#1698](https://github.com/lamngockhuong/termote/issues/1698)) ([080acb7](https://github.com/lamngockhuong/termote/commit/080acb722679dbabf7a410baa994dfcb4d84397b))
* install a terminal backend from the desktop app and the CLI ([#1675](https://github.com/lamngockhuong/termote/issues/1675)) ([5228db9](https://github.com/lamngockhuong/termote/commit/5228db932b082a14228cc101dca2d9c47e6576ce))
* move to herdr-core or Herdr and back with the same workspaces ([#1677](https://github.com/lamngockhuong/termote/issues/1677)) ([4b69b47](https://github.com/lamngockhuong/termote/commit/4b69b474e4479bc929f6bb37dfd6a3020d43ba3a))
* **pwa:** prepare the app for more languages ([#1691](https://github.com/lamngockhuong/termote/issues/1691)) ([4ba853d](https://github.com/lamngockhuong/termote/commit/4ba853d44b6d75a74c58e207b271c63d7a4e9381))
* **pwa:** translate Files, Changes and worktree setup into Simplified Chinese ([#1706](https://github.com/lamngockhuong/termote/issues/1706)) ([8c800e6](https://github.com/lamngockhuong/termote/commit/8c800e6273d227d168d043af9d2b12a8efa5fec8))
* **pwa:** translate Settings into Simplified Chinese ([#1704](https://github.com/lamngockhuong/termote/issues/1704)) ([210d879](https://github.com/lamngockhuong/termote/commit/210d87988fa1e5d2de270037a30f280231853aed))
* **pwa:** translate the Plan and the error messages into Simplified Chinese ([#1705](https://github.com/lamngockhuong/termote/issues/1705)) ([3ea39cf](https://github.com/lamngockhuong/termote/commit/3ea39cf23f571191717370434f86ec05a9b70950))
* **pwa:** translate the shell, Chat, Tasks, help and dialogs into Simplified Chinese ([#1703](https://github.com/lamngockhuong/termote/issues/1703)) ([c4cc72a](https://github.com/lamngockhuong/termote/commit/c4cc72af116058df978c90031c71bde39e209924))
* take idle agents along with a backend switch ([#1679](https://github.com/lamngockhuong/termote/issues/1679)) ([c1aa46e](https://github.com/lamngockhuong/termote/commit/c1aa46e5865de66bbac3f881d08f539d92f807c4))
* **website:** prepare the site for more languages ([#1699](https://github.com/lamngockhuong/termote/issues/1699)) ([096398c](https://github.com/lamngockhuong/termote/commit/096398c132dea79503c1b3a679b905d6bf858c5b))


### Bug Fixes

* correct app texts that were wrong or unclear ([#1710](https://github.com/lamngockhuong/termote/issues/1710)) ([66cc3f7](https://github.com/lamngockhuong/termote/commit/66cc3f7e1f2d0e3534813d4c188ad08d5df180c2))
* **desktop:** ask before a quit loses a file's unsaved changes ([#1693](https://github.com/lamngockhuong/termote/issues/1693)) ([f3a90e3](https://github.com/lamngockhuong/termote/commit/f3a90e360537e9dcdcb0306907b5c373f1bd8f4d))
* **desktop:** ask before a reload, another target or the page itself loses a file's unsaved changes ([#1697](https://github.com/lamngockhuong/termote/issues/1697)) ([e055d29](https://github.com/lamngockhuong/termote/commit/e055d291c4534d019d9cf0dc2583175e1ae6d8d3))
* **desktop:** end a cancelled app update once its copy is removed, and fix two flaky tests ([#1682](https://github.com/lamngockhuong/termote/issues/1682)) ([89d04a7](https://github.com/lamngockhuong/termote/commit/89d04a746930fd15b3e1954c785651bcf158252e))
* **desktop:** end the wait for another link start at the caller's deadline ([#1708](https://github.com/lamngockhuong/termote/issues/1708)) ([233faf8](https://github.com/lamngockhuong/termote/commit/233faf828c573cb418a17baaf10a1f774fe69460))
* **desktop:** keep a link that reaches the app while it closes for an update ([#1687](https://github.com/lamngockhuong/termote/issues/1687)) ([010f2b8](https://github.com/lamngockhuong/termote/commit/010f2b815676e9fd9b5c695352c963dedb3ce653))
* **desktop:** keep a page with unsaved changes when the server cannot be reached ([#1696](https://github.com/lamngockhuong/termote/issues/1696)) ([ede5108](https://github.com/lamngockhuong/termote/commit/ede5108ee6c1a995fc06a301e3a8ff7ccc13a5d1))
* **desktop:** keep macOS's Services and Edit items when the menu changes ([#1709](https://github.com/lamngockhuong/termote/issues/1709)) ([f940b7d](https://github.com/lamngockhuong/termote/commit/f940b7dfd9b9ee20eed5a8c4de164b0fd4f22809))
* give the pages that go on by themselves the look of the pages around them ([#1683](https://github.com/lamngockhuong/termote/issues/1683)) ([8551a96](https://github.com/lamngockhuong/termote/commit/8551a96fb556a178d62dce028254bcd5b5d2e0b5))
* make the newer Vietnamese strings and pages read naturally ([#1686](https://github.com/lamngockhuong/termote/issues/1686)) ([7cb74c0](https://github.com/lamngockhuong/termote/commit/7cb74c004664b489963276265fa081ec7ed9e807))
* **pwa:** ask before a shell line in Chat with the app's own dialog ([#1692](https://github.com/lamngockhuong/termote/issues/1692)) ([5b2a90f](https://github.com/lamngockhuong/termote/commit/5b2a90fd3033d7a39f4103c4f7632bca700684cf))
* **pwa:** correct the Simplified Chinese of Settings ([#1707](https://github.com/lamngockhuong/termote/issues/1707)) ([cb4be3c](https://github.com/lamngockhuong/termote/commit/cb4be3c541d493b596036a967d7a428c3da103be))
* **pwa:** give a new workspace's terminal the keys on a desktop ([#1676](https://github.com/lamngockhuong/termote/issues/1676)) ([fe348ff](https://github.com/lamngockhuong/termote/commit/fe348ffa6eeb9ab6398e2420c82969dd56c923ac))
* **pwa:** keep an input method's confirming Enter in Safari from sending ([#1689](https://github.com/lamngockhuong/termote/issues/1689)) ([966ec5d](https://github.com/lamngockhuong/termote/commit/966ec5d6827aed5c88074b1090d83f5eb5d53a31))
* **pwa:** load a language that failed at first, and start Simplified Chinese ([#1702](https://github.com/lamngockhuong/termote/issues/1702)) ([2f43440](https://github.com/lamngockhuong/termote/commit/2f434405a66b51739eec35f584f17f1dc5c829a7))
* **server:** say that the Cloudflare Access check is not one of the tunnel ([#1690](https://github.com/lamngockhuong/termote/issues/1690)) ([a183a40](https://github.com/lamngockhuong/termote/commit/a183a40178af2461cdc48a7822126c53b6cbc960))
* **server:** serve the app's icons without sign-in ([#1678](https://github.com/lamngockhuong/termote/issues/1678)) ([33eddcd](https://github.com/lamngockhuong/termote/commit/33eddcd408ec4bf74af56bbf4f6f22c7d44f729d))
* **server:** tell a tmux pane's folder on macOS when its job's first process has ended ([#1685](https://github.com/lamngockhuong/termote/issues/1685)) ([7aa7133](https://github.com/lamngockhuong/termote/commit/7aa71338144183aff3ba0d0ad2f529d1e8b8000d))

## [2.54.0](https://github.com/lamngockhuong/termote/compare/v2.53.0...v2.54.0) (2026-12-31)


### Features

* **worktrees:** remove worktrees from the Open worktree list ([#1669](https://github.com/lamngockhuong/termote/issues/1669)) ([93e43c8](https://github.com/lamngockhuong/termote/commit/93e43c86e40e245a95619929f9b9f082dd6da444))


### Bug Fixes

* **pwa:** keep the line breaks an agent wrote in Chat ([#1667](https://github.com/lamngockhuong/termote/issues/1667)) ([653ad12](https://github.com/lamngockhuong/termote/commit/653ad120d008fb83f0046e42659c0826b21a0926))
* **pwa:** leave Cloudflare's own pages to the network ([#1665](https://github.com/lamngockhuong/termote/issues/1665)) ([bd7a497](https://github.com/lamngockhuong/termote/commit/bd7a497760c258e6c2e2da332a40f93383487fa6))
* **worktrees:** follow a repository's renamed folder on Herdr ([#1671](https://github.com/lamngockhuong/termote/issues/1671)) ([2fe9f78](https://github.com/lamngockhuong/termote/commit/2fe9f789d30bc56492330dcbcd30dceb78eb4353))
* **worktrees:** read tmux's pane folders and dead panes in one reply ([#1670](https://github.com/lamngockhuong/termote/issues/1670)) ([098bc6c](https://github.com/lamngockhuong/termote/commit/098bc6c1888d7abc13c79ac839eef7599f703be4))

## [2.53.0](https://github.com/lamngockhuong/termote/compare/v2.52.0...v2.53.0) (2026-12-30)


### Features

* **chat:** show a skill's arguments after its name in the composer ([#1639](https://github.com/lamngockhuong/termote/issues/1639)) ([de9ccc9](https://github.com/lamngockhuong/termote/commit/de9ccc98bf119cc667c77fa9e90e5dedba988d9e))
* **desktop:** link to the Microsoft Store from About when a Store copy has an update ([#1635](https://github.com/lamngockhuong/termote/issues/1635)) ([f744d09](https://github.com/lamngockhuong/termote/commit/f744d09e48dd85be1039f8d2397d7772330fd63f))
* **pwa:** list the author's other apps in About and on the website ([#1643](https://github.com/lamngockhuong/termote/issues/1643)) ([ee2f5fc](https://github.com/lamngockhuong/termote/commit/ee2f5fc03bf88fc7a3e1b604535bb6e7a22ecd61))
* **pwa:** name the git repositories a worktree remove deletes ([#1644](https://github.com/lamngockhuong/termote/issues/1644)) ([9581e46](https://github.com/lamngockhuong/termote/commit/9581e468599b35f78dc95905fd7aa60c7bcd9b09))
* **pwa:** pick a schedule's time zone from a list ([#1659](https://github.com/lamngockhuong/termote/issues/1659)) ([e1368a9](https://github.com/lamngockhuong/termote/commit/e1368a9b58a58df491dde56bc3b7018fdb5424a1))
* **pwa:** warn on a permission card that may not show the whole dialog ([#1656](https://github.com/lamngockhuong/termote/issues/1656)) ([ae5d1be](https://github.com/lamngockhuong/termote/commit/ae5d1be8dd90fa2824a293ee86225faedf222f61))


### Bug Fixes

* **agent:** read a dialog's options from its last block only ([#1649](https://github.com/lamngockhuong/termote/issues/1649)) ([a0ca31e](https://github.com/lamngockhuong/termote/commit/a0ca31ee3a36e9163c0eab3ffb6198e897c26a5f))
* **agent:** show a permission dialog whole or take only a refusal for it ([#1653](https://github.com/lamngockhuong/termote/issues/1653)) ([149743a](https://github.com/lamngockhuong/termote/commit/149743aba5dbc12c9b67658b4864ad6d8e6c583a))
* **desktop:** show the update bar when the app downloads its new version on its own ([#1634](https://github.com/lamngockhuong/termote/issues/1634)) ([b907e38](https://github.com/lamngockhuong/termote/commit/b907e38f73b367851525708cc4bfa5a880424b6d))
* **desktop:** show Windows notifications that hold an emoji ([#1662](https://github.com/lamngockhuong/termote/issues/1662)) ([aed8fbe](https://github.com/lamngockhuong/termote/commit/aed8fbe4671e4a68d41a75d0929919ca74e5bc64))
* **gate:** give the command Ctrl-C once while it starts ([#1652](https://github.com/lamngockhuong/termote/issues/1652)) ([7abfd32](https://github.com/lamngockhuong/termote/commit/7abfd3286db76c43a77465041264f744dfc9cb40))
* **gate:** keep the slot until an orphan of the ended command is gone ([#1664](https://github.com/lamngockhuong/termote/issues/1664)) ([916f9c8](https://github.com/lamngockhuong/termote/commit/916f9c80d219b243cb5f63c300424b5f013f5e9c))
* **jobs:** approve a run for the folder it starts in and refuse hidden characters in proposed schedules ([#1637](https://github.com/lamngockhuong/termote/issues/1637)) ([d953113](https://github.com/lamngockhuong/termote/commit/d953113df68b40a910197f148e0334cd292a0f0c))
* **jobs:** name a nested git repository as one when a job finish would delete it ([#1641](https://github.com/lamngockhuong/termote/issues/1641)) ([e455095](https://github.com/lamngockhuong/termote/commit/e455095463972c0b25f6ab7b79ceb42c0de01702))
* **jobs:** refuse a job finish over a folder git cannot read ([#1646](https://github.com/lamngockhuong/termote/issues/1646)) ([8c8d52f](https://github.com/lamngockhuong/termote/commit/8c8d52f406ac1beb400d80264933e5b65227b0ea))
* **jobs:** refuse a run's prompt with characters its reader would not see ([#1647](https://github.com/lamngockhuong/termote/issues/1647)) ([d1e18f0](https://github.com/lamngockhuong/termote/commit/d1e18f079353b6d735bc800cfcabbada01503d64))
* **jobs:** say why Termote could not start a job, or what an approved one waits for ([#1640](https://github.com/lamngockhuong/termote/issues/1640)) ([c1099a2](https://github.com/lamngockhuong/termote/commit/c1099a28964837ab3024acc228801a1dfe1b3830))
* **jobs:** show an unapproved schedule or trigger before its switch saves it ([#1645](https://github.com/lamngockhuong/termote/issues/1645)) ([59b7977](https://github.com/lamngockhuong/termote/commit/59b79771baad2714a116164b2a543d46304f1982))
* make the newer Vietnamese strings and pages read naturally ([#1661](https://github.com/lamngockhuong/termote/issues/1661)) ([14b787a](https://github.com/lamngockhuong/termote/commit/14b787a5bb3f86e96b2fbbcf82f7f5d19fc4ae95))
* **network:** follow the LAN address to another network and name the subnets that can connect ([#1632](https://github.com/lamngockhuong/termote/issues/1632)) ([82a750f](https://github.com/lamngockhuong/termote/commit/82a750fa47758dbdd1ef7ee967fb9ba6e3c68982))
* **pwa:** keep the app from going blank when a pull request trigger is saved ([#1658](https://github.com/lamngockhuong/termote/issues/1658)) ([c85292f](https://github.com/lamngockhuong/termote/commit/c85292f23f173c4a9aecb2802aa4646b8b22ebdb))
* **pwa:** name panes in the Plan by the title their tab shows ([#1657](https://github.com/lamngockhuong/termote/issues/1657)) ([de76c06](https://github.com/lamngockhuong/termote/commit/de76c06ffe34ae0f712cbe6b5189288a870dbc63))
* **server:** know a new herdr-core terminal's folder before its process ([#1660](https://github.com/lamngockhuong/termote/issues/1660)) ([13294ad](https://github.com/lamngockhuong/termote/commit/13294adfd03e8e565c41d2e87879748be1454a92))
* **server:** never take a git list cut short for a whole one ([#1648](https://github.com/lamngockhuong/termote/issues/1648)) ([3647b13](https://github.com/lamngockhuong/termote/commit/3647b13b217699dc271022bb5bcf9fbd70a1b8b5))
* sign browsers in with the form only and clear command history with the device ([#1650](https://github.com/lamngockhuong/termote/issues/1650)) ([74c0b4c](https://github.com/lamngockhuong/termote/commit/74c0b4ccd1d86521f0598dc8680356f8fa24832e))

## [2.52.0](https://github.com/lamngockhuong/termote/compare/v2.51.0...v2.52.0) (2026-12-28)


### Features

* copy a link to the pane on screen in the desktop app ([#1513](https://github.com/lamngockhuong/termote/issues/1513)) ([48c4c6d](https://github.com/lamngockhuong/termote/commit/48c4c6d4da0b422789bb8e6ab475d4829a3a8caf))
* **desktop:** add a status icon to the macOS menu bar ([#1608](https://github.com/lamngockhuong/termote/issues/1608)) ([bd4dc23](https://github.com/lamngockhuong/termote/commit/bd4dc23b3a74355854fb3a6fd5ba746dc2123d96))
* **desktop:** keep the computer awake while more work is about to run ([#1548](https://github.com/lamngockhuong/termote/issues/1548)) ([3d31df4](https://github.com/lamngockhuong/termote/commit/3d31df437027453391c869dda6a54b1c3d0c5424))
* **desktop:** remember LAN, Tailscale and Cloudflare when web access is turned off ([#1617](https://github.com/lamngockhuong/termote/issues/1617)) ([4a8fd41](https://github.com/lamngockhuong/termote/commit/4a8fd41f7b6e2960f105d35ca5cc4a020441bc77))
* let a pull request trigger wait for a reviewer to be asked ([#1544](https://github.com/lamngockhuong/termote/issues/1544)) ([b9cc683](https://github.com/lamngockhuong/termote/commit/b9cc68346e721915f964ceec4b28147fbc47f7fb))
* let checked jobs go on by themselves, and approve a chain at once ([#1534](https://github.com/lamngockhuong/termote/issues/1534)) ([26d6cdd](https://github.com/lamngockhuong/termote/commit/26d6cdddf659741de824b3d048f615fb43aef47d))
* let the user finish and clean up a job, and any pane an orphaned one ([#1566](https://github.com/lamngockhuong/termote/issues/1566)) ([0059753](https://github.com/lamngockhuong/termote/commit/005975375dea6d059db35f4e73765d68397cdbde))
* **perf:** measure RAM and CPU on macOS and Linux ([#1613](https://github.com/lamngockhuong/termote/issues/1613)) ([0ca7f77](https://github.com/lamngockhuong/termote/commit/0ca7f773fa037e6e911764af1fa818e527a11a8a))
* **pwa:** change the number of gate slots in the Host sheet ([#1603](https://github.com/lamngockhuong/termote/issues/1603)) ([50a1c3e](https://github.com/lamngockhuong/termote/commit/50a1c3e99d2cfc3317f6a380cdcffd1394322d3a))
* **pwa:** derive readable colours from a theme's palette ([#1580](https://github.com/lamngockhuong/termote/issues/1580)) ([e8f8526](https://github.com/lamngockhuong/termote/commit/e8f8526fd7dbbcece490c523ff15b09b6fc22195))
* **pwa:** draw the app in a chosen color theme ([#1583](https://github.com/lamngockhuong/termote/issues/1583)) ([0eedc60](https://github.com/lamngockhuong/termote/commit/0eedc60b5c529461e92cbc23e6b32ed911fb4797))
* **pwa:** find in the agent's commands and output too ([#1584](https://github.com/lamngockhuong/termote/issues/1584)) ([a2fabad](https://github.com/lamngockhuong/termote/commit/a2fabad8ac1f7e8c0695164394ab6ad577fc8282))
* **pwa:** find jobs in the Plan by prompt, note, workspace, branch, issue and more ([#1542](https://github.com/lamngockhuong/termote/issues/1542)) ([2c09888](https://github.com/lamngockhuong/termote/commit/2c098888c5e96f125ca57284bee131f3e4077cc8))
* **pwa:** find what was said in old sessions ([#1571](https://github.com/lamngockhuong/termote/issues/1571)) ([7770ab0](https://github.com/lamngockhuong/termote/commit/7770ab06ddaeae649e2287b14fc1994b67975803))
* **pwa:** find words in a conversation ([#1569](https://github.com/lamngockhuong/termote/issues/1569)) ([0eea0b3](https://github.com/lamngockhuong/termote/commit/0eea0b3c8dc4fd57aeda3d1489339a8330c5abb7))
* **pwa:** float a job's details over the Plan, its columns of one width ([#1574](https://github.com/lamngockhuong/termote/issues/1574)) ([c2917ec](https://github.com/lamngockhuong/termote/commit/c2917ecd65dc2ea45115087dff8100e30c7c1c40))
* **pwa:** import, manage and share color themes of your own ([#1593](https://github.com/lamngockhuong/termote/issues/1593)) ([99c772a](https://github.com/lamngockhuong/termote/commit/99c772a14ef3f7782f3052bb5a34ea08c87e59d4))
* **pwa:** list the machines in Settings in a browser ([#1577](https://github.com/lamngockhuong/termote/issues/1577)) ([a8a273f](https://github.com/lamngockhuong/termote/commit/a8a273f164544016555685fd813e7767ce0a9077))
* **pwa:** pick a color theme for light and dark mode in Settings ([#1591](https://github.com/lamngockhuong/termote/issues/1591)) ([177e0e9](https://github.com/lamngockhuong/termote/commit/177e0e9bae8caea832f8d25f246a0ce314a6193a))
* **pwa:** preview a Markdown file over 256 KiB in chunks ([#1512](https://github.com/lamngockhuong/termote/issues/1512)) ([a6da85a](https://github.com/lamngockhuong/termote/commit/a6da85afd0137eb4f38807c6359684235c03f7ac))
* **pwa:** repeat a held arrow, delete or paging key on the key toolbar ([#1511](https://github.com/lamngockhuong/termote/issues/1511)) ([e03794b](https://github.com/lamngockhuong/termote/commit/e03794be14ab820a5de82d8ee260316df78591a7))
* queue heavy commands with termote gate ([#1558](https://github.com/lamngockhuong/termote/issues/1558)) ([9142d27](https://github.com/lamngockhuong/termote/commit/9142d271b52a38cddffae3f9d3df99f08a6939c1))
* record requests per API and the server's CPU profile in make perf ([#1552](https://github.com/lamngockhuong/termote/issues/1552)) ([eaf6070](https://github.com/lamngockhuong/termote/commit/eaf6070a897ef93b48402c36b4518637dc65d6c6))
* **server:** advise on the number of gate slots from the history ([#1594](https://github.com/lamngockhuong/termote/issues/1594)) ([df3e0ca](https://github.com/lamngockhuong/termote/commit/df3e0caae6e464fdb5f97bfd9af49df7c0e39edd))
* **server:** keep a history of gate commands on the machine ([#1579](https://github.com/lamngockhuong/termote/issues/1579)) ([d3088cb](https://github.com/lamngockhuong/termote/commit/d3088cb3dab986e21de29cf9f5ef9099087705d2))
* **server:** let a signed-in browser change the number of gate slots ([#1596](https://github.com/lamngockhuong/termote/issues/1596)) ([fa1f417](https://github.com/lamngockhuong/termote/commit/fa1f4175d6419b64fcc254055aef5f7aa624783a))
* **server:** search what was said in a folder's old sessions ([#1570](https://github.com/lamngockhuong/termote/issues/1570)) ([921f043](https://github.com/lamngockhuong/termote/commit/921f0431c4a037a5014b3ac747a6b2f2ac15b28f))
* **server:** size the gate's default slots by the machine ([#1590](https://github.com/lamngockhuong/termote/issues/1590)) ([2620fd3](https://github.com/lamngockhuong/termote/commit/2620fd375c16ab2dbf327bd39191a59473865837))
* show the server's download percentage while the desktop app updates it ([#1536](https://github.com/lamngockhuong/termote/issues/1536)) ([f3b163d](https://github.com/lamngockhuong/termote/commit/f3b163deed231cc553a395b5f77c5d28697288fd))
* **skills:** let Claude Code agents message each other from the orchestrator ([#1553](https://github.com/lamngockhuong/termote/issues/1553)) ([e379868](https://github.com/lamngockhuong/termote/commit/e379868940ef367a4547353722fed1ed37402fbb))
* split the orchestrator skill into references and refresh it after an update ([#1619](https://github.com/lamngockhuong/termote/issues/1619)) ([bedf49e](https://github.com/lamngockhuong/termote/commit/bedf49ee698a48471e84e4dafb8127801c25c9ad))
* start an approved job in its approved mode from the CLI ([#1531](https://github.com/lamngockhuong/termote/issues/1531)) ([cce76b3](https://github.com/lamngockhuong/termote/commit/cce76b3504aa1ec819a2309f3880fe85563672eb))
* trust networks for LAN access and block other machines elsewhere ([#1573](https://github.com/lamngockhuong/termote/issues/1573)) ([d99b6e3](https://github.com/lamngockhuong/termote/commit/d99b6e363a41a301d24d6a6627a1f4f89ee48a7f))
* warn about untrusted LAN networks in the PWA ([#1581](https://github.com/lamngockhuong/termote/issues/1581)) ([745fe56](https://github.com/lamngockhuong/termote/commit/745fe560826112f8c913a9d53e4ae372f3f3779d))
* **website:** add a theme library page ([#1602](https://github.com/lamngockhuong/termote/issues/1602)) ([b68e3d5](https://github.com/lamngockhuong/termote/commit/b68e3d5609af091ec3985f7f6634e82110b9e673))
* **website:** add ten themes made for Termote and link to the library ([#1605](https://github.com/lamngockhuong/termote/issues/1605)) ([13a510c](https://github.com/lamngockhuong/termote/commit/13a510cf7c1b54d9622018678cff366349c28a32))


### Bug Fixes

* **deps:** update module golang.org/x/sys to v0.51.0 ([#1270](https://github.com/lamngockhuong/termote/issues/1270)) ([9f667b2](https://github.com/lamngockhuong/termote/commit/9f667b2524e2f55f1cc0cd7407b3eccf665a2217))
* **deps:** update npm and Go dependencies to their latest releases ([#1568](https://github.com/lamngockhuong/termote/issues/1568)) ([0036751](https://github.com/lamngockhuong/termote/commit/003675172ee9edf144e10b39476d85134e4c45fe))
* **desktop:** keep the bare macOS build running when notifications cannot start ([#1618](https://github.com/lamngockhuong/termote/issues/1618)) ([a70918b](https://github.com/lamngockhuong/termote/commit/a70918bcaa8faa599392a774de8fe6b50ad10846))
* **desktop:** move the app to Wails 3.2.0 ([#1549](https://github.com/lamngockhuong/termote/issues/1549)) ([0894e3c](https://github.com/lamngockhuong/termote/commit/0894e3ce19fe26a3248e0dfb2c2ae58ce76a8601))
* **desktop:** name an unnamed tab by its conversation's title ([#1587](https://github.com/lamngockhuong/termote/issues/1587)) ([418cb97](https://github.com/lamngockhuong/termote/commit/418cb97d5ff49e1fc56e6f887efe5e89c0fff184))
* **desktop:** open the new build after Termote Dev was running during make desktop-dev-app ([#1611](https://github.com/lamngockhuong/termote/issues/1611)) ([6eb0d4e](https://github.com/lamngockhuong/termote/commit/6eb0d4ef33b8c5eae167623889faa96a85a37b63))
* **desktop:** register Termote Dev again after its launcher copies a new build ([#1614](https://github.com/lamngockhuong/termote/issues/1614)) ([0f71004](https://github.com/lamngockhuong/termote/commit/0f71004bddf12b3036089876e4ac547a3c7cc6a2))
* **desktop:** show the offline page on Reload after the server stopped ([#1626](https://github.com/lamngockhuong/termote/issues/1626)) ([ba6b9b4](https://github.com/lamngockhuong/termote/commit/ba6b9b465aca5fbcca6f4ca6840d19b5086cecb5))
* **desktop:** show the PowerShell install command on Windows ([#1606](https://github.com/lamngockhuong/termote/issues/1606)) ([0068487](https://github.com/lamngockhuong/termote/commit/0068487dbe35134e67e33eaab5a8e0ef9c333a00))
* **jobs:** offer to close the tab of a job in another job's worktree ([#1621](https://github.com/lamngockhuong/termote/issues/1621)) ([3bd764c](https://github.com/lamngockhuong/termote/commit/3bd764cf49035fd702d34620acf0f93f2a90c1e2)), closes [#1604](https://github.com/lamngockhuong/termote/issues/1604)
* keep a job chain from going on without all of the work before it ([#1539](https://github.com/lamngockhuong/termote/issues/1539)) ([69105d7](https://github.com/lamngockhuong/termote/commit/69105d7d5fe92c402fba0fb078397013d0feb7f4))
* make the newer Vietnamese strings and pages read naturally ([#1564](https://github.com/lamngockhuong/termote/issues/1564)) ([106f7b2](https://github.com/lamngockhuong/termote/commit/106f7b2d3982dc9332be84f90b8565326e5ec5a3))
* make the newer Vietnamese strings and pages read naturally ([#1612](https://github.com/lamngockhuong/termote/issues/1612)) ([8aa914e](https://github.com/lamngockhuong/termote/commit/8aa914ed521e8cd57d8152abd17df9fc8b284a5e))
* make the newer Vietnamese strings and pages read naturally ([#1623](https://github.com/lamngockhuong/termote/issues/1623)) ([3f6b935](https://github.com/lamngockhuong/termote/commit/3f6b935f8f8679f467c180b1ed0d1cbf9e5bd204))
* name an unnamed tab by its shown title in alerts and job cleanup ([#1582](https://github.com/lamngockhuong/termote/issues/1582)) ([860e96c](https://github.com/lamngockhuong/termote/commit/860e96cf5d7fc06a40c866fecacac99a13212eba))
* **notify:** tell of a dialog that opens right after the last one was answered ([#1627](https://github.com/lamngockhuong/termote/issues/1627)) ([8355e90](https://github.com/lamngockhuong/termote/commit/8355e900cef4a9b02a498ac53fa6d2a110de232f))
* open a job's notification on its job in the Plan ([#1540](https://github.com/lamngockhuong/termote/issues/1540)) ([21cef78](https://github.com/lamngockhuong/termote/commit/21cef7897eeb6851915e985e5ff6f32b414758ba))
* **pwa:** keep a notification's job in view as the Plan changes ([#1543](https://github.com/lamngockhuong/termote/issues/1543)) ([0aa19ca](https://github.com/lamngockhuong/termote/commit/0aa19cafcf3dc5db73f26cafce0435605fb942de))
* **pwa:** keep the app in place when a preview goes to a footnote or heading ([#1550](https://github.com/lamngockhuong/termote/issues/1550)) ([af03a41](https://github.com/lamngockhuong/termote/commit/af03a41363c2e9bc425f9a8ad73d5ac944959d58))
* **pwa:** keep the line breaks of a queued message ([#1592](https://github.com/lamngockhuong/termote/issues/1592)) ([995bc7a](https://github.com/lamngockhuong/termote/commit/995bc7a31e623c774c3f001b1312da214684e45f))
* **pwa:** keep the shield off the start mode's name in Safari and the macOS app ([#1607](https://github.com/lamngockhuong/termote/issues/1607)) ([3ab610f](https://github.com/lamngockhuong/termote/commit/3ab610fc85333022862d1fad2fdb5737ae60f76b))
* **pwa:** lay out the heavy commands in the Host sheet ([#1567](https://github.com/lamngockhuong/termote/issues/1567)) ([050119a](https://github.com/lamngockhuong/termote/commit/050119af286474ce83a8bc59ca348029ccb0fcf8))
* **pwa:** name an unnamed tab by its shown title when closing it ([#1578](https://github.com/lamngockhuong/termote/issues/1578)) ([83e785f](https://github.com/lamngockhuong/termote/commit/83e785fb27868c27ef8a7f02877ebb4cd3646ce0))
* **pwa:** search a large Markdown preview without drawing all of it ([#1547](https://github.com/lamngockhuong/termote/issues/1547)) ([52e3517](https://github.com/lamngockhuong/termote/commit/52e3517379ce790a802c991b574d70599a53b4e2))
* **pwa:** show that a row of tabs goes on past its ends ([#1576](https://github.com/lamngockhuong/termote/issues/1576)) ([e685295](https://github.com/lamngockhuong/termote/commit/e685295280f56a47363e925e86c7a71042de6eb9))
* **pwa:** wait 4 seconds before showing a lost connection as down ([#1509](https://github.com/lamngockhuong/termote/issues/1509)) ([9661c9a](https://github.com/lamngockhuong/termote/commit/9661c9a978223d67fa03bfaa583cf4706debb7f2))
* **scripts:** put the dev binary in place once it is dated ([#1588](https://github.com/lamngockhuong/termote/issues/1588)) ([178f6fd](https://github.com/lamngockhuong/termote/commit/178f6fd616f645fa45cba41fe8f26f2131aef20c))
* **scripts:** rebuild when the PWA changes during a dev build ([#1585](https://github.com/lamngockhuong/termote/issues/1585)) ([b5546d0](https://github.com/lamngockhuong/termote/commit/b5546d06db1cabf3acda5947472d14cc64c4c8fb))
* **server:** finish a job in a worktree it did not make ([#1600](https://github.com/lamngockhuong/termote/issues/1600)) ([70a2554](https://github.com/lamngockhuong/termote/commit/70a2554bb6f3b9b3800313ae8f67e4487f9a1040))
* **server:** let restart take the version of a service running another binary ([#1597](https://github.com/lamngockhuong/termote/issues/1597)) ([96a7ea8](https://github.com/lamngockhuong/termote/commit/96a7ea8047c024a75ca498a22e40902c16189190))
* **server:** move a job whose prompt is refused for good to review ([#1560](https://github.com/lamngockhuong/termote/issues/1560)) ([5e2d90d](https://github.com/lamngockhuong/termote/commit/5e2d90dd46ca74d3eace45c6541cdd53cfb1682b))
* **server:** offer a machine's update by the version its server runs ([#1598](https://github.com/lamngockhuong/termote/issues/1598)) ([2ee1407](https://github.com/lamngockhuong/termote/commit/2ee140797c7a7673455b66dd3910e4fa99f58434))
* **server:** read the network again before warning that it is unknown ([#1586](https://github.com/lamngockhuong/termote/issues/1586)) ([9ab6b59](https://github.com/lamngockhuong/termote/commit/9ab6b59e272bc2ba37cd3ef396498f8f84a322f5))
* **server:** recognise an unnamed Herdr tab by its position ([#1572](https://github.com/lamngockhuong/termote/issues/1572)) ([77ac53a](https://github.com/lamngockhuong/termote/commit/77ac53a9573994a288995345ebafb9c017a16fa3))
* **server:** retry a scheduled run held up by a locked job ledger ([#1561](https://github.com/lamngockhuong/termote/issues/1561)) ([b2ec81d](https://github.com/lamngockhuong/termote/commit/b2ec81d94089b0e5777ab9adb676a9495467ff98))
* show a Codex resumed after being killed mid-turn as idle on tmux ([#1514](https://github.com/lamngockhuong/termote/issues/1514)) ([b3d25b4](https://github.com/lamngockhuong/termote/commit/b3d25b433b870e5795348103885fbcab01de5524))
* show and answer a message Claude Code holds from another session ([#1554](https://github.com/lamngockhuong/termote/issues/1554)) ([9b5ea5d](https://github.com/lamngockhuong/termote/commit/9b5ea5d916f71096958b73a6d2cd53d00eef274a))


### Performance Improvements

* **pwa:** read the asks once a period on the overview ([#1563](https://github.com/lamngockhuong/termote/issues/1563)) ([4792adc](https://github.com/lamngockhuong/termote/commit/4792adccb706e7ede590ec379d7d8c4864517189))
* **server:** share one menu check of a resting agent for 5 seconds ([#1535](https://github.com/lamngockhuong/termote/issues/1535)) ([71ad7af](https://github.com/lamngockhuong/termote/commit/71ad7afaff179536f0556e9469ba827f842a1846))

## [2.51.0](https://github.com/lamngockhuong/termote/compare/v2.50.0...v2.51.0) (2026-12-24)


### Features

* let an agent propose a pull request trigger for the user to save ([#1526](https://github.com/lamngockhuong/termote/issues/1526)) ([db723e5](https://github.com/lamngockhuong/termote/commit/db723e56deda94c23ded1e184182acf5c05a1300))
* let the user set the mode Claude Code starts in from the CLI, auto at first ([#1518](https://github.com/lamngockhuong/termote/issues/1518)) ([b77eb8a](https://github.com/lamngockhuong/termote/commit/b77eb8aded6068c9badfe0be73df25016bffdae7))
* **machines:** disable a machine without removing it ([#1521](https://github.com/lamngockhuong/termote/issues/1521)) ([4d9d2ec](https://github.com/lamngockhuong/termote/commit/4d9d2ecc309fd4a44cf59db8fd138615ed668463))
* **pwa:** split the start modes in Settings into Chat and CLI cards ([#1522](https://github.com/lamngockhuong/termote/issues/1522)) ([a162c24](https://github.com/lamngockhuong/termote/commit/a162c24d5f879b42d2d68aeb635f0f0e85972b71))
* run a repository's check once a job's agent is done ([#1525](https://github.com/lamngockhuong/termote/issues/1525)) ([444d4fb](https://github.com/lamngockhuong/termote/commit/444d4fb75332998ef08ae3957d9869d401d69700))
* say on an agent's overview card what it waits for ([#1510](https://github.com/lamngockhuong/termote/issues/1510)) ([ca6ef58](https://github.com/lamngockhuong/termote/commit/ca6ef58f5dfdf76738b3d542986f06b1bd2cb952))


### Bug Fixes

* **herdr:** keep a joined session lookup within the cache's age ([#1527](https://github.com/lamngockhuong/termote/issues/1527)) ([fcded1b](https://github.com/lamngockhuong/termote/commit/fcded1bba0887a50d8fe9f8d3c45083cc6db42c0))
* limit job CI refreshes by the gh calls they make ([#1504](https://github.com/lamngockhuong/termote/issues/1504)) ([e8bc040](https://github.com/lamngockhuong/termote/commit/e8bc0408d350863bc701da57846aed7dcf832ab1))
* **machines:** tell a server out of reach from a stopped one when disabling ([#1524](https://github.com/lamngockhuong/termote/issues/1524)) ([17b044c](https://github.com/lamngockhuong/termote/commit/17b044cfd6b1e0a6c047f1feb15cb12d92e10501))
* **pwa:** keep the row being read in place in a Markdown table ([#1519](https://github.com/lamngockhuong/termote/issues/1519)) ([66ed57a](https://github.com/lamngockhuong/termote/commit/66ed57a98889f53ee1ec7ec397b93bc1e2905c49))
* **server:** keep pane folders in the shared snapshot after a view-only read ([#1523](https://github.com/lamngockhuong/termote/issues/1523)) ([29f7c09](https://github.com/lamngockhuong/termote/commit/29f7c096aa960fd9f27e4dc5d760367880a5004c))


### Performance Improvements

* **agents:** hold agents wait on the server while nothing changes ([#1516](https://github.com/lamngockhuong/termote/issues/1516)) ([e91dc34](https://github.com/lamngockhuong/termote/commit/e91dc34ce6712add3e6701bf856487f7d7b581d3))
* **herdr:** read every pane's agent session with one agent.list per pass ([#1507](https://github.com/lamngockhuong/termote/issues/1507)) ([d53536f](https://github.com/lamngockhuong/termote/commit/d53536f899055cedf0bf682d0b558293978b82c7))
* read the plan limits without reading every pane ([#1528](https://github.com/lamngockhuong/termote/issues/1528)) ([747103e](https://github.com/lamngockhuong/termote/commit/747103e645e081551dc703bb5a72668462f83b40))
* **server:** decode only the lines a transcript grew by ([#1505](https://github.com/lamngockhuong/termote/issues/1505)) ([b7e70d2](https://github.com/lamngockhuong/termote/commit/b7e70d202842dfb9b7759be8f420ae26bc81aa81))
* **server:** keep git's answer about a repository while stats prove it unchanged ([#1506](https://github.com/lamngockhuong/termote/issues/1506)) ([a033e4e](https://github.com/lamngockhuong/termote/commit/a033e4ea2d8bbd1c16ec4af1ab1037a60fb252ea))

## [2.50.0](https://github.com/lamngockhuong/termote/compare/v2.49.0...v2.50.0) (2026-12-23)


### Features

* **agents:** add cron schedules that make jobs for the dispatcher ([#1432](https://github.com/lamngockhuong/termote/issues/1432)) ([d583e88](https://github.com/lamngockhuong/termote/commit/d583e88dc71ccf9806a94fa6325d829dc214bed5))
* **agents:** add pull request triggers that make review jobs for the dispatcher ([#1436](https://github.com/lamngockhuong/termote/issues/1436)) ([fc42225](https://github.com/lamngockhuong/termote/commit/fc422257ffd96983ae521d2ff7191800679e9cb9))
* **agents:** give unattended agents a preamble and let the orchestrator finish server-made jobs ([#1444](https://github.com/lamngockhuong/termote/issues/1444)) ([f654200](https://github.com/lamngockhuong/termote/commit/f654200050caf7e64277a63ffab4d8ab3558ed83))
* **agents:** make pull request triggers an event source of template jobs ([#1453](https://github.com/lamngockhuong/termote/issues/1453)) ([be9ac15](https://github.com/lamngockhuong/termote/commit/be9ac15c10bd781705e838706fd4e698dfd37e3f))
* **agents:** record answers before typing them in, and add review asks ([#1422](https://github.com/lamngockhuong/termote/issues/1422)) ([277f412](https://github.com/lamngockhuong/termote/commit/277f4127d37d66d095300fb3b86a518bb4271096))
* **agents:** start approved jobs on their own ([#1425](https://github.com/lamngockhuong/termote/issues/1425)) ([5ac0ed4](https://github.com/lamngockhuong/termote/commit/5ac0ed414fa8a4668eae4984e2d791fb52fb9e31))
* also send alerts to ntfy, Slack, Discord, Telegram or JSON ([#1400](https://github.com/lamngockhuong/termote/issues/1400)) ([43c529f](https://github.com/lamngockhuong/termote/commit/43c529f61872167111e83bbfb554600cb6812a23))
* approve runs and set Automation on a machine from the main Termote ([#1489](https://github.com/lamngockhuong/termote/issues/1489)) ([b26c246](https://github.com/lamngockhuong/termote/commit/b26c246c61c2f925624f5250250ecefa4ee36d5f))
* **auth:** keep only an argon2id hash of each password ([#1434](https://github.com/lamngockhuong/termote/issues/1434)) ([391bbd7](https://github.com/lamngockhuong/termote/commit/391bbd7b161330527353e45a386a92f5a8a14090))
* check YAML, JSON and TOML keys cited in the feature specs ([#1499](https://github.com/lamngockhuong/termote/issues/1499)) ([e017490](https://github.com/lamngockhuong/termote/commit/e017490ea9a953da48ba7f4f73344677c5d58054))
* **desktop:** add a debug mode that traces the tray, the menu and the windows ([#1412](https://github.com/lamngockhuong/termote/issues/1412)) ([4ce728f](https://github.com/lamngockhuong/termote/commit/4ce728fc8beb5cfb4ec2242a6016b6143e3486db))
* **desktop:** answer a waiting agent from its notification's buttons ([#1393](https://github.com/lamngockhuong/termote/issues/1393)) ([1bf8442](https://github.com/lamngockhuong/termote/commit/1bf84429981006eb2e3efee53510722ab583cced))
* **desktop:** change the interface size and toggle full screen ([#1391](https://github.com/lamngockhuong/termote/issues/1391)) ([8974c37](https://github.com/lamngockhuong/termote/commit/8974c37198b257e77843bf0889fe33477e3eae8c))
* **desktop:** download the app's new version on its own ([#1402](https://github.com/lamngockhuong/termote/issues/1402)) ([e292c88](https://github.com/lamngockhuong/termote/commit/e292c88fd90187072854b790dbf7a57239516a77))
* **desktop:** list the waiting agents in the Termote menu ([#1392](https://github.com/lamngockhuong/termote/issues/1392)) ([eb751f7](https://github.com/lamngockhuong/termote/commit/eb751f756a6892f8526cc1ffc3b98c6e4bc8b37b))
* **desktop:** log when the app holds the computer awake and lets go ([#1424](https://github.com/lamngockhuong/termote/issues/1424)) ([3c80622](https://github.com/lamngockhuong/termote/commit/3c8062216f161c29a0cdac01098d01f157297bd7))
* **desktop:** log why the Windows tray menu does not open ([#1420](https://github.com/lamngockhuong/termote/issues/1420)) ([59463f6](https://github.com/lamngockhuong/termote/commit/59463f68648dbe173a6aa2705e23dded8307c783))
* **desktop:** open a file of Files with the system's app ([#1401](https://github.com/lamngockhuong/termote/issues/1401)) ([1b35d46](https://github.com/lamngockhuong/termote/commit/1b35d462b4dc39d51e11cede08814d825382088f))
* **desktop:** open Termote when the user logs in ([#1394](https://github.com/lamngockhuong/termote/issues/1394)) ([410104c](https://github.com/lamngockhuong/termote/commit/410104cc4ca4a885c54ee3bea0f65fa9d418b49e))
* **desktop:** open termote:// links in the app ([#1403](https://github.com/lamngockhuong/termote/issues/1403)) ([b8460ed](https://github.com/lamngockhuong/termote/commit/b8460ed33c69393f0a224f2ce379e00fd7038d37))
* **desktop:** open the Microsoft Store copy when the user logs in ([#1396](https://github.com/lamngockhuong/termote/issues/1396)) ([20112ff](https://github.com/lamngockhuong/termote/commit/20112ff573e14850925e93c457f2d05d3c296de1))
* **desktop:** open the web address in a browser and copy it from the menu ([#1421](https://github.com/lamngockhuong/termote/issues/1421)) ([536a70a](https://github.com/lamngockhuong/termote/commit/536a70a34a4898993faa7a91ab8014c88b1aa110))
* **desktop:** reload a window whose page's process ended ([#1388](https://github.com/lamngockhuong/termote/issues/1388)) ([3659b56](https://github.com/lamngockhuong/termote/commit/3659b56a2a8ceca5d36fc7d775d4a2806bff6693))
* **desktop:** reply to a finished agent from its notification ([#1397](https://github.com/lamngockhuong/termote/issues/1397)) ([8273e83](https://github.com/lamngockhuong/termote/commit/8273e83bc1567fe4ba35e17771447e84be8bbc16))
* **desktop:** say when turning web access on moves its port ([#1390](https://github.com/lamngockhuong/termote/issues/1390)) ([bb49fda](https://github.com/lamngockhuong/termote/commit/bb49fda228c4165d470b29a61469354a9ba6939e))
* **desktop:** set a password of the user's own from Settings ([#1426](https://github.com/lamngockhuong/termote/issues/1426)) ([1a9e98e](https://github.com/lamngockhuong/termote/commit/1a9e98e7f89ec469eb1c97c74a87a0a2539adf68))
* **desktop:** show a startup screen while the target takes long to reach ([#1440](https://github.com/lamngockhuong/termote/issues/1440)) ([a06306b](https://github.com/lamngockhuong/termote/commit/a06306b86b2966c351c6ad8126d4c90b758787cf))
* **desktop:** write goroutine dumps on demand and watch the main thread ([#1416](https://github.com/lamngockhuong/termote/issues/1416)) ([59ff11d](https://github.com/lamngockhuong/termote/commit/59ff11da90e53da70dc3884c6a0d053727474915))
* **desktop:** write the app's own log to a file and show it in Settings ([#1411](https://github.com/lamngockhuong/termote/issues/1411)) ([f5be11e](https://github.com/lamngockhuong/termote/commit/f5be11e4e27301d7eb8bd64b621074498c31087e))
* hidden UI debug mode that logs a device's layout measurements ([#1478](https://github.com/lamngockhuong/termote/issues/1478)) ([31085e4](https://github.com/lamngockhuong/termote/commit/31085e4cbf5b3512acb72ff881ca6aef428115e6))
* manage a machine's schedules and pull request triggers from the main Termote ([#1493](https://github.com/lamngockhuong/termote/issues/1493)) ([15f79d5](https://github.com/lamngockhuong/termote/commit/15f79d5f20a97d307a1a383b3f1dc4470061741b))
* move a port in use to a free one in start, restart and container up ([#1389](https://github.com/lamngockhuong/termote/issues/1389)) ([4083029](https://github.com/lamngockhuong/termote/commit/4083029160b0a74889bd5ea4f081468d17665821))
* move jobs to do between machines with job export and import ([#1380](https://github.com/lamngockhuong/termote/issues/1380)) ([e4b1a83](https://github.com/lamngockhuong/termote/commit/e4b1a837edbd1991d37742f875ba0c4d37830b28))
* offer the Host names of ~/.ssh/config when adding a machine in the desktop app ([#1378](https://github.com/lamngockhuong/termote/issues/1378)) ([fc171ee](https://github.com/lamngockhuong/termote/commit/fc171ee83dbb7327c18ed6f9392e0abe9fad4344))
* **pwa:** cards and bubbles layouts for the Chat view, off by default ([#1333](https://github.com/lamngockhuong/termote/issues/1333)) ([00b9f93](https://github.com/lamngockhuong/termote/commit/00b9f93d586b835f783d6befcb531602e2ba451f))
* **pwa:** go to a definition with Ctrl/Cmd+click in Files ([#1406](https://github.com/lamngockhuong/termote/issues/1406)) ([46704a9](https://github.com/lamngockhuong/termote/commit/46704a9b11b72e41c0d998b4170d86edcb582265))
* **pwa:** list every key in a Shortcuts tab of the Usage Guide ([#1415](https://github.com/lamngockhuong/termote/issues/1415)) ([bd6ff1c](https://github.com/lamngockhuong/termote/commit/bd6ff1c42d7a5085706cff06eccb272dee5fce2f))
* **pwa:** open a definition in a new tab with Ctrl/Cmd+Shift+click or a middle click in Files ([#1408](https://github.com/lamngockhuong/termote/issues/1408)) ([29a914d](https://github.com/lamngockhuong/termote/commit/29a914ddad875ecda01dd283a60564422f7ac9ef))
* **pwa:** run shell commands from Chat in a pane with no agent ([#1337](https://github.com/lamngockhuong/termote/issues/1337)) ([c569675](https://github.com/lamngockhuong/termote/commit/c569675fea54e105aebf083e3fa5c53c0abd4772))
* **pwa:** run shell commands from Chat on Herdr and herdr-core ([#1382](https://github.com/lamngockhuong/termote/issues/1382)) ([bc4fbfc](https://github.com/lamngockhuong/termote/commit/bc4fbfced9ea31df6aad6e14ad84da7ffc253a91))
* **pwa:** show a settings row's hint on hover, Tab or a tap on its name ([#1395](https://github.com/lamngockhuong/termote/issues/1395)) ([8ef2155](https://github.com/lamngockhuong/termote/commit/8ef215541b340464ec8cad491c22aa7d4bc465f8))
* read a machine's review files, setup proposals and backend update from the main Termote ([#1498](https://github.com/lamngockhuong/termote/issues/1498)) ([3fb2b96](https://github.com/lamngockhuong/termote/commit/3fb2b96460c7e5350e95b8ff508e83470cd49f1e))
* retry a machine at once, and log why it keeps failing ([#1413](https://github.com/lamngockhuong/termote/issues/1413)) ([13d5764](https://github.com/lamngockhuong/termote/commit/13d5764e906b2af8b8df811cf0388e1cc6779a48))
* **server:** check a file for the desktop app to open with the system's app ([#1398](https://github.com/lamngockhuong/termote/issues/1398)) ([d738e79](https://github.com/lamngockhuong/termote/commit/d738e795428de654f2bee531b2dec6dd730101e0))
* **server:** narrow answers and replies sent from a system notification ([#1387](https://github.com/lamngockhuong/termote/issues/1387)) ([0c8d99b](https://github.com/lamngockhuong/termote/commit/0c8d99be32d76b3c9625f966925890e7c1c375a9))
* **server:** print a termote:// link from termote url when the web port is off ([#1404](https://github.com/lamngockhuong/termote/issues/1404)) ([56f150e](https://github.com/lamngockhuong/termote/commit/56f150e6fde4c6bf68dff174839d3181ef0121ad))
* **settings:** widen the settings dialog on large screens ([#1428](https://github.com/lamngockhuong/termote/issues/1428)) ([70099fb](https://github.com/lamngockhuong/termote/commit/70099fb7df67588a13a61f373b95de008cc956ae))
* show the reply Claude Code is writing in the Chat view, off by default ([#1335](https://github.com/lamngockhuong/termote/issues/1335)) ([236fee6](https://github.com/lamngockhuong/termote/commit/236fee6bcd60e3033dc46b675ea09f5d628bbbf9))
* start agents in a permission mode, with extra flags set in the desktop app ([#1377](https://github.com/lamngockhuong/termote/issues/1377)) ([36fa1ee](https://github.com/lamngockhuong/termote/commit/36fa1ee6e4e6317248a119a07308cf1afd009adb))


### Bug Fixes

* **agents:** count a Claude Code reply as streaming only when text is added at its end ([#1472](https://github.com/lamngockhuong/termote/issues/1472)) ([898aa66](https://github.com/lamngockhuong/termote/commit/898aa664f4cb64d77c247bc5da5cd03f89b50475))
* **agents:** keep Herdr's blocked while an OpenCode subagent waits ([#1479](https://github.com/lamngockhuong/termote/issues/1479)) ([eae35e4](https://github.com/lamngockhuong/termote/commit/eae35e432d55ebd87c4baa4a6446a35436c415d4))
* **agents:** keep no typing lock for jobs not there, and re-ask a review only when told ([#1429](https://github.com/lamngockhuong/termote/issues/1429)) ([799ce0a](https://github.com/lamngockhuong/termote/commit/799ce0a83f797dad67f8b89e628c0818ea13d58b))
* **agents:** let the OpenCode service confirm Herdr's blocked for an OpenCode pane ([#1465](https://github.com/lamngockhuong/termote/issues/1465)) ([30ceaaa](https://github.com/lamngockhuong/termote/commit/30ceaaaa1d73ebc1163fe2b945b8754f9450beea))
* **agents:** open a dispatched job's tab in its workspace folder ([#1446](https://github.com/lamngockhuong/termote/issues/1446)) ([7080bba](https://github.com/lamngockhuong/termote/commit/7080bba6e761cde6538a57686b9b5f4cf17eba26))
* **agents:** read a Claude Code input box taller than the pane ([#1460](https://github.com/lamngockhuong/termote/issues/1460)) ([9d67f6b](https://github.com/lamngockhuong/termote/commit/9d67f6b5a60a940235c2fd2fc3731533e4268768))
* **agents:** read Claude Code 2.1.353 permission dialogs with a scrolled body ([#1441](https://github.com/lamngockhuong/termote/issues/1441)) ([2e49567](https://github.com/lamngockhuong/termote/commit/2e49567803ac07f200484bdce254a9488f9f32e9))
* **agents:** read Claude Code select menus and report the agent blocked ([#1418](https://github.com/lamngockhuong/termote/issues/1418)) ([ef488b4](https://github.com/lamngockhuong/termote/commit/ef488b40bfa55996a695fab720a30874a85a6cc1))
* **agents:** stop a Claude Code reply that streams with no working line under it ([#1463](https://github.com/lamngockhuong/termote/issues/1463)) ([483f00c](https://github.com/lamngockhuong/termote/commit/483f00c648718579e1b22f7644109de73874789f)), closes [#1458](https://github.com/lamngockhuong/termote/issues/1458)
* **agents:** stop a start whose tab is unknown, and order ending with typing ([#1427](https://github.com/lamngockhuong/termote/issues/1427)) ([7619619](https://github.com/lamngockhuong/termote/commit/761961904e859749b7f3fb8512105d7d67ce193a))
* **agents:** wait for a new tab's folder in agents start, open Zellij tabs where the session works ([#1459](https://github.com/lamngockhuong/termote/issues/1459)) ([5e53332](https://github.com/lamngockhuong/termote/commit/5e5333282704ca2db52749480aea12c4a04c8e95))
* **alerts:** never link alert messages to the desktop app's origin ([#1457](https://github.com/lamngockhuong/termote/issues/1457)) ([08d796e](https://github.com/lamngockhuong/termote/commit/08d796e3c3b0866d50016847bf0d49cdc2d8cd9c))
* build the dev binary once, and show why web access could not go off with LAN ([#1438](https://github.com/lamngockhuong/termote/issues/1438)) ([9a758e3](https://github.com/lamngockhuong/termote/commit/9a758e31571a3511d11c530527d710163ec4b72b))
* **chat:** read the reply being written when Claude Code draws no working line under it ([#1456](https://github.com/lamngockhuong/termote/issues/1456)) ([296719e](https://github.com/lamngockhuong/termote/commit/296719e75fd98e0a6d1cca24305054b91ae83ee3))
* close five gaps in the reply-being-written preview ([#1374](https://github.com/lamngockhuong/termote/issues/1374)) ([df07b5e](https://github.com/lamngockhuong/termote/commit/df07b5e7466dab495d174a170688a8d87d53b025))
* **deps:** build with Go 1.27.5 in server and desktop ([#1480](https://github.com/lamngockhuong/termote/issues/1480)) ([2c52bed](https://github.com/lamngockhuong/termote/commit/2c52bedef9d127cf67ed18e2bf12b4f07243e4f8))
* **deps:** lift cross-spawn 7.0 to 7.1, not 8, so video renders work again ([#1487](https://github.com/lamngockhuong/termote/issues/1487)) ([aad9030](https://github.com/lamngockhuong/termote/commit/aad9030424e5aba388a94114a7e4babf6ea79e20))
* **desktop:** follow a native server that came back on another port in desktop-link ([#1455](https://github.com/lamngockhuong/termote/issues/1455)) ([072a05f](https://github.com/lamngockhuong/termote/commit/072a05f6e48a31046bc977c336d40dfbb5890e25))
* **desktop:** go on signed in when the sign-in screen opens after pairing again ([#1430](https://github.com/lamngockhuong/termote/issues/1430)) ([d2e0145](https://github.com/lamngockhuong/termote/commit/d2e0145cc9f3b6e19d1fbe05a6293b77af3bb6ff))
* **desktop:** keep a tray menu set while the tray starts, and clearing it safe ([#1433](https://github.com/lamngockhuong/termote/issues/1433)) ([8914e18](https://github.com/lamngockhuong/termote/commit/8914e180f64cae5e0175a0eab0985640fee35aaf))
* **desktop:** link the Wails fork's contiguous menu command ID blocks ([#1474](https://github.com/lamngockhuong/termote/issues/1474)) ([ab76d8b](https://github.com/lamngockhuong/termote/commit/ab76d8bf2687e8cb95a6576225d6acb5605d6e9f))
* **desktop:** link the Wails fork's tray startup lock and menu command ID fixes ([#1435](https://github.com/lamngockhuong/termote/issues/1435)) ([019f5d0](https://github.com/lamngockhuong/termote/commit/019f5d083c62f49154063d77057fab643a6e11bc))
* **desktop:** open the Windows tray menu when it was set before the tray existed ([#1431](https://github.com/lamngockhuong/termote/issues/1431)) ([8ab18b1](https://github.com/lamngockhuong/termote/commit/8ab18b1ba7db16316af394b83cc0bfc5e8036898))
* **desktop:** register notification categories at startup without waiting on it ([#1454](https://github.com/lamngockhuong/termote/issues/1454)) ([8111430](https://github.com/lamngockhuong/termote/commit/8111430a0322a8d3423b4be01e8b23a0a31d89e4))
* **desktop:** send a deep link and a connection's menu effects under navMu ([#1442](https://github.com/lamngockhuong/termote/issues/1442)) ([2e4c515](https://github.com/lamngockhuong/termote/commit/2e4c515f76e7f50a95214ecf326ba710d538d5ce))
* **desktop:** show why wsl.exe failed instead of a blank or generic line ([#1379](https://github.com/lamngockhuong/termote/issues/1379)) ([12e1e4e](https://github.com/lamngockhuong/termote/commit/12e1e4e4527d3b62723428785d13efb11e2b92b7))
* **files:** box a preview's current find match in the render that shows the count ([#1464](https://github.com/lamngockhuong/termote/issues/1464)) ([d358c7e](https://github.com/lamngockhuong/termote/commit/d358c7eafc6306c8cdb3057bee081746c1900f4b))
* **herdr:** serve cached process names without waiting for pane.process_info ([#1447](https://github.com/lamngockhuong/termote/issues/1447)) ([5a4ee83](https://github.com/lamngockhuong/termote/commit/5a4ee83b238002c9733123bbf56c22babe568ebb))
* make the newer Vietnamese strings and pages read naturally ([#1475](https://github.com/lamngockhuong/termote/issues/1475)) ([1a2144c](https://github.com/lamngockhuong/termote/commit/1a2144c4f3ccf4db1456ad479a60eb2b08da06e5))
* **mux:** bound the version read when a child keeps stdout open, steady TestMuxLookPathAndOutput ([#1466](https://github.com/lamngockhuong/termote/issues/1466)) ([13162b7](https://github.com/lamngockhuong/termote/commit/13162b7ed377c05f755d20c889f26f4d0c529bd7))
* **mux:** keep the version read's full wait when the command exits first ([#1471](https://github.com/lamngockhuong/termote/issues/1471)) ([e2ab497](https://github.com/lamngockhuong/termote/commit/e2ab497d505874f5c52f1cfff5eb52b01d58ca43))
* **pwa:** close a header popover on a second tap on its button ([#1376](https://github.com/lamngockhuong/termote/issues/1376)) ([9d505b6](https://github.com/lamngockhuong/termote/commit/9d505b674bb2dd8d65c5ccaf71dbbfb93c8da1d3))
* **pwa:** cross-fade to another machine instead of flashing a blank page ([#1383](https://github.com/lamngockhuong/termote/issues/1383)) ([61c4dbf](https://github.com/lamngockhuong/termote/commit/61c4dbf7f77061acf6254e8c29209a3dbf7623b0))
* **pwa:** iPhone Safari landscape keyboard height and start composer send button ([#1481](https://github.com/lamngockhuong/termote/issues/1481)) ([a701414](https://github.com/lamngockhuong/termote/commit/a7014141d0246fe6e19b7ae0c54921ae47e09594))
* **pwa:** keep a shorter window with a mouse from reading as a keyboard ([#1469](https://github.com/lamngockhuong/termote/issues/1469)) ([9dd12d8](https://github.com/lamngockhuong/termote/commit/9dd12d8423eab8a3fb3dd18f76cb89f93a2cbee4))
* **pwa:** keep the Chat composer in place when the recent sessions load ([#1381](https://github.com/lamngockhuong/termote/issues/1381)) ([3817f3d](https://github.com/lamngockhuong/termote/commit/3817f3dd1236642e7b51dcadcefcf98df0d66849))
* **pwa:** let a menu item with a description grow instead of spilling over the next one ([#1384](https://github.com/lamngockhuong/termote/issues/1384)) ([c3cba9c](https://github.com/lamngockhuong/termote/commit/c3cba9c1563d704e2f19e40a358aff73171480b2))
* **pwa:** phone layout fixes in Chat and a full-height app in Chrome on iOS ([#1461](https://github.com/lamngockhuong/termote/issues/1461)) ([0fee221](https://github.com/lamngockhuong/termote/commit/0fee2213548e5d10c1e107d5518438a54e1fe0ca))
* **pwa:** place a settings row's hint card over its name and open the next row's at once ([#1399](https://github.com/lamngockhuong/termote/issues/1399)) ([f8dda6a](https://github.com/lamngockhuong/termote/commit/f8dda6aade595c47ca93dd218293d6e8eeb09392))
* **pwa:** show the pane's text full width in the terminal's font in Chat's Terminal view ([#1385](https://github.com/lamngockhuong/termote/issues/1385)) ([90fd133](https://github.com/lamngockhuong/termote/commit/90fd13384ac65076f353ce57307d0b2c46ce9ec2))
* **pwa:** take a queue dialog as answered only once two reads show it gone ([#1482](https://github.com/lamngockhuong/termote/issues/1482)) ([b69be46](https://github.com/lamngockhuong/termote/commit/b69be46a75f1c1cfc56ac522d3fe2b340da1b900))
* **pwa:** wrap the pane's text in the chat column in Chat's Terminal view ([#1386](https://github.com/lamngockhuong/termote/issues/1386)) ([05d4208](https://github.com/lamngockhuong/termote/commit/05d4208828a7fc035b2488e1c02bddc0ac996650))
* read Claude Code 2.1.355's trust dialog and light-theme suggestion ([#1496](https://github.com/lamngockhuong/termote/issues/1496)) ([3f3bfc7](https://github.com/lamngockhuong/termote/commit/3f3bfc7b48f2d8214eb1c2523b6141e74454b8b9))
* **server:** read Codex 0.175's composer between its rules ([#1372](https://github.com/lamngockhuong/termote/issues/1372)) ([20ef03a](https://github.com/lamngockhuong/termote/commit/20ef03a29635e623a519a1cb76b51f1cbc02cd14))
* **server:** refuse to restart a service whose binary was removed ([#1410](https://github.com/lamngockhuong/termote/issues/1410)) ([8dd385f](https://github.com/lamngockhuong/termote/commit/8dd385f9a66913b9742f0ca0d95f0f9cc3d38980))
* **server:** stop an idle master under its link's lock, by record ([#1417](https://github.com/lamngockhuong/termote/issues/1417)) ([7da0e93](https://github.com/lamngockhuong/termote/commit/7da0e934a3b93928aa607c6c644f9da220a7da3a))
* show approved commands whole, expire drafts after a device clear, name preview folders by id ([#1502](https://github.com/lamngockhuong/termote/issues/1502)) ([1cb3806](https://github.com/lamngockhuong/termote/commit/1cb3806a4bc3edf51f50f0f5824d13e2d7141758))
* show Claude Code's progress updates as messages in Chat ([#1494](https://github.com/lamngockhuong/termote/issues/1494)) ([af50c60](https://github.com/lamngockhuong/termote/commit/af50c60b689ef73d482165321d3e45d29321466d))
* start Claude Code in its manual mode for the default mode ([#1497](https://github.com/lamngockhuong/termote/issues/1497)) ([bb77d5b](https://github.com/lamngockhuong/termote/commit/bb77d5b9852d6db71947780817600b13cae7c8e2))
* tighten view-only command titles, edit grants and what a machine reports ([#1501](https://github.com/lamngockhuong/termote/issues/1501)) ([2a5d44e](https://github.com/lamngockhuong/termote/commit/2a5d44e02f8b0a71f62cee222a4ac6c39e4b1bf2))
* **website:** center the menu button in the header on phones ([#1375](https://github.com/lamngockhuong/termote/issues/1375)) ([e90a2df](https://github.com/lamngockhuong/termote/commit/e90a2df3f6627d664434bee5f16ccafe24b3f4e0))

## [2.49.0](https://github.com/lamngockhuong/termote/compare/v2.48.0...v2.49.0) (2026-12-14)


### Features

* **desktop:** add global shortcuts to show Termote and the next waiting agent ([#1354](https://github.com/lamngockhuong/termote/issues/1354)) ([1cc3156](https://github.com/lamngockhuong/termote/commit/1cc3156ba25db6143883f682e32bf9af898fb419))
* **desktop:** keep running in the background when the window closes ([#1342](https://github.com/lamngockhuong/termote/issues/1342)) ([5c5b8c4](https://github.com/lamngockhuong/termote/commit/5c5b8c46d480cf080ad8e6ec1ace14017306710d))
* **desktop:** keep the computer awake while agents work ([#1352](https://github.com/lamngockhuong/termote/issues/1352)) ([ae15e88](https://github.com/lamngockhuong/termote/commit/ae15e88e7e217063062e5eab18ebeb1bfe1963d3))
* **desktop:** run one copy of the app per config folder ([#1356](https://github.com/lamngockhuong/termote/issues/1356)) ([5208767](https://github.com/lamngockhuong/termote/commit/5208767614307e8f2d9535eb3441fdc4a7f4f97f))
* **perf:** measure RAM and CPU of the desktop app and the PWA before a release ([#1364](https://github.com/lamngockhuong/termote/issues/1364)) ([05f050f](https://github.com/lamngockhuong/termote/commit/05f050f7b043522459bd63bc47cf1d79e82ecab5))
* **pwa:** a setting to open new tabs on Chat ([#1330](https://github.com/lamngockhuong/termote/issues/1330)) ([2046978](https://github.com/lamngockhuong/termote/commit/20469786f3c0a74df7e913aece9a01716db6c1cd))
* **pwa:** copy a Chat table as Markdown or CSV ([#1343](https://github.com/lamngockhuong/termote/issues/1343)) ([6b1e20d](https://github.com/lamngockhuong/termote/commit/6b1e20d80645aeed656a696192a99cbf0c55a1cd))
* **pwa:** list what ended recently in the Chat running card ([#1350](https://github.com/lamngockhuong/termote/issues/1350)) ([caa1dc4](https://github.com/lamngockhuong/termote/commit/caa1dc4072aa2e7d7ab5bb749b56724291b875ae))
* **pwa:** name what runs in the background in a Chat bar, off by default ([#1331](https://github.com/lamngockhuong/termote/issues/1331)) ([c2db8bf](https://github.com/lamngockhuong/termote/commit/c2db8bfe88f270dd75af9e7e71eb484e897ca7ce))
* **pwa:** say what runs in one chip in the Chat composer, on by default ([#1347](https://github.com/lamngockhuong/termote/issues/1347)) ([2cd12e0](https://github.com/lamngockhuong/termote/commit/2cd12e0d87f6fda1668baea89dc928999ef4e608))
* **pwa:** show a Chat table's copy buttons on hover or focus ([#1345](https://github.com/lamngockhuong/termote/issues/1345)) ([ffbf4f6](https://github.com/lamngockhuong/termote/commit/ffbf4f62324fc8b6337cda2a69a277c309f7ae8d))
* **server:** give the server's Go profiles to the CLI over its local socket ([#1368](https://github.com/lamngockhuong/termote/issues/1368)) ([24a5a76](https://github.com/lamngockhuong/termote/commit/24a5a76958bb8c6dda0eec0807def732ff05142b))


### Bug Fixes

* **desktop:** show why wsl.exe failed instead of exit status 0xffffffff ([#1349](https://github.com/lamngockhuong/termote/issues/1349)) ([6cd7a2d](https://github.com/lamngockhuong/termote/commit/6cd7a2d6831567d88b642980a477dee5b6309526))
* **desktop:** stop the Windows renderer keeping every response body ([#1359](https://github.com/lamngockhuong/termote/issues/1359)) ([e5adb83](https://github.com/lamngockhuong/termote/commit/e5adb83ffb1f156c549afeabd7b6d40ab6f08f38))
* make the newer Vietnamese strings and pages read naturally ([#1370](https://github.com/lamngockhuong/termote/issues/1370)) ([3a0b50a](https://github.com/lamngockhuong/termote/commit/3a0b50a1fe404797d88a6f5293f87baf79c9631c))
* **pwa:** close the Chat running card on a tap outside it ([#1353](https://github.com/lamngockhuong/termote/issues/1353)) ([871c6c1](https://github.com/lamngockhuong/termote/commit/871c6c1c3d5911c62acfee98c3b83288d5c34331))
* **pwa:** Ctrl+Enter sends in a narrow Chat window with a mouse ([#1334](https://github.com/lamngockhuong/termote/issues/1334)) ([c290a58](https://github.com/lamngockhuong/termote/commit/c290a58478ffd90c01aa069bdf58138f40534012))
* **pwa:** keep a new tab on the terminal where Chat is not offered or the pane is split ([#1340](https://github.com/lamngockhuong/termote/issues/1340)) ([3c31088](https://github.com/lamngockhuong/termote/commit/3c310888b4d4df94c9a59b7de210264c3a3c8d62))
* **pwa:** keep the word through SwiftKey's tone mark compositions on Android ([#1362](https://github.com/lamngockhuong/termote/issues/1362)) ([5dae5b1](https://github.com/lamngockhuong/termote/commit/5dae5b11c01e44f5b38c83c7ba5e7e458cd2ee59))
* **pwa:** keep the word typed on Android so a suggestion or tone mark replaces it ([#1355](https://github.com/lamngockhuong/termote/issues/1355)) ([bb033c2](https://github.com/lamngockhuong/termote/commit/bb033c2a34f0bfcffcb8913abbf9246d10774fec))
* **pwa:** leave finished background commands out of the Chat bar ([#1344](https://github.com/lamngockhuong/termote/issues/1344)) ([29df052](https://github.com/lamngockhuong/termote/commit/29df052c362e117e5e26a873b3573aea6cd59ccd))
* **pwa:** let go of left terminals and conversations while the window is hidden ([#1348](https://github.com/lamngockhuong/termote/issues/1348)) ([0731c5b](https://github.com/lamngockhuong/termote/commit/0731c5b20c819a411400b1897b5c4b169d320bd8))
* **pwa:** show the Ctrl+Enter hint in a narrow Chat window with a mouse ([#1341](https://github.com/lamngockhuong/termote/issues/1341)) ([a964216](https://github.com/lamngockhuong/termote/commit/a96421616029a212572e4887323d416675c0d034))
* **pwa:** type and delete with an Android keyboard in the terminal ([#1332](https://github.com/lamngockhuong/termote/issues/1332)) ([00fc50b](https://github.com/lamngockhuong/termote/commit/00fc50b1ea43bd8da89253a927a4e9f5863e74e6))
* **server:** read background commands started before a long transcript's tail ([#1351](https://github.com/lamngockhuong/termote/issues/1351)) ([ebcb64f](https://github.com/lamngockhuong/termote/commit/ebcb64f17d5ab9700688f216f23efcd42b201c25))


### Performance Improvements

* **jobs:** answer only unchanged when the job list is the one the client holds ([#1357](https://github.com/lamngockhuong/termote/issues/1357)) ([c8d07a9](https://github.com/lamngockhuong/termote/commit/c8d07a9c9ed195bbe092f2bdb106ad15ea823af3))
* **pwa:** turn the working icons on the compositor, in eight steps ([#1365](https://github.com/lamngockhuong/termote/issues/1365)) ([12e3aa9](https://github.com/lamngockhuong/termote/commit/12e3aa95a8f4e5252a8bebbdf62de54e77eb7f3f))
* **server:** keep the Claude transcript path a search found ([#1369](https://github.com/lamngockhuong/termote/issues/1369)) ([98d7eaf](https://github.com/lamngockhuong/termote/commit/98d7eaf67a35954bf7bfc339df43c9102ac61410))

## [2.48.0](https://github.com/lamngockhuong/termote/compare/v2.47.0...v2.48.0) (2026-12-11)


### Features

* **desktop:** move Log out from the header menu to Settings &gt; Sign out ([#1325](https://github.com/lamngockhuong/termote/issues/1325)) ([248fa02](https://github.com/lamngockhuong/termote/commit/248fa025a8759804f6410d2b204668cdd75956c8))
* **pwa:** keep this device's data on sign-out; hide a hidden workspace's job title in pushes ([#1321](https://github.com/lamngockhuong/termote/issues/1321)) ([7dc63b5](https://github.com/lamngockhuong/termote/commit/7dc63b544acd63b7111ed30782f46aeba3dd9f48))


### Bug Fixes

* **agents:** stop counting finished jobs on other machines in the tab title ([#1319](https://github.com/lamngockhuong/termote/issues/1319)) ([25372a9](https://github.com/lamngockhuong/termote/commit/25372a98081c71ad9d2e5cdcca3d33dfaff50cd4)), closes [#1318](https://github.com/lamngockhuong/termote/issues/1318)
* **desktop:** keep the page's requests to its own origin off the network on Windows ([#1328](https://github.com/lamngockhuong/termote/issues/1328)) ([0456976](https://github.com/lamngockhuong/termote/commit/04569763034be1d29c264a8f78fb6295b3dc0020))
* **desktop:** leave a hidden workspace's job title out of a notification ([#1324](https://github.com/lamngockhuong/termote/issues/1324)) ([8c61e4d](https://github.com/lamngockhuong/termote/commit/8c61e4dd6fcf2cc174a35e587162ade1fed844ba))
* **pwa:** keep the composer's send button in a narrow pane; fit herdr pane by default on a desktop ([#1313](https://github.com/lamngockhuong/termote/issues/1313)) ([64205c9](https://github.com/lamngockhuong/termote/commit/64205c9cec1a5600dfd016dc8992e98254ba292b))
* **server:** accept a directory copied from the Files header ([#1323](https://github.com/lamngockhuong/termote/issues/1323)) ([0ec9dcc](https://github.com/lamngockhuong/termote/commit/0ec9dcc5f7b07784e8c39d0b6b1d88a41be4acbd))
* **server:** keep the overview's remembered transcript tail when the Chat view pages back ([#1322](https://github.com/lamngockhuong/termote/issues/1322)) ([e42ae03](https://github.com/lamngockhuong/termote/commit/e42ae03dd1993595adbe1c92f98cbb72b895b63d))
* **server:** let agents send give a starting Codex its first message ([#1327](https://github.com/lamngockhuong/termote/issues/1327)) ([13dc387](https://github.com/lamngockhuong/termote/commit/13dc38706021c10f053cea9410260eb790b6c99f))
* **server:** quote the ids in printed agents commands and keep a machine's ids to known forms ([#1329](https://github.com/lamngockhuong/termote/issues/1329)) ([d338831](https://github.com/lamngockhuong/termote/commit/d33883101528974b3de811498a1e09b34eb0a39a))
* **server:** read Claude Code 2.1.345 permission dialogs ([#1315](https://github.com/lamngockhuong/termote/issues/1315)) ([d53756a](https://github.com/lamngockhuong/termote/commit/d53756a0008b7bdba9b0d5baf58a363d78acbc1e))
* **server:** run Claude Code's question hook through PowerShell on Windows ([#1320](https://github.com/lamngockhuong/termote/issues/1320)) ([0c690aa](https://github.com/lamngockhuong/termote/commit/0c690aa9cb762100b8e823cf248a99de5fe3fabd))
* **server:** stop re-parsing unchanged transcripts on every overview poll ([#1316](https://github.com/lamngockhuong/termote/issues/1316)) ([fe49a10](https://github.com/lamngockhuong/termote/commit/fe49a10abd94a2bf93222ba3d923c5f6ab6bd87f))

## [2.47.0](https://github.com/lamngockhuong/termote/compare/v2.46.0...v2.47.0) (2026-12-10)


### Features

* **desktop:** ship the desktop app in the Microsoft Store ([#1294](https://github.com/lamngockhuong/termote/issues/1294)) ([27c3d5f](https://github.com/lamngockhuong/termote/commit/27c3d5f4771226e2ce308b9453ce7337469f0733))
* drop files on the terminal and the Chat composer ([#1265](https://github.com/lamngockhuong/termote/issues/1265)) ([9d7d57d](https://github.com/lamngockhuong/termote/commit/9d7d57dcd75125da7075a24d42fae63a862c8f59))
* preview an HTML file in a sandboxed frame ([#1277](https://github.com/lamngockhuong/termote/issues/1277)) ([989184b](https://github.com/lamngockhuong/termote/commit/989184b1026e053d32f03aea39e4dd966cef7111))
* **pwa:** add a rail of your own messages to jump through the chat ([#1291](https://github.com/lamngockhuong/termote/issues/1291)) ([0551659](https://github.com/lamngockhuong/termote/commit/0551659c2202ed8c6705500c851fb1913220ef70))
* **pwa:** ask Claude Code's questions one tab at a time ([#1280](https://github.com/lamngockhuong/termote/issues/1280)) ([d635bfe](https://github.com/lamngockhuong/termote/commit/d635bfed9ec4c3310a4fc71f8aa7a8121aaa5ab3))
* **pwa:** ask OpenCode's questions one tab at a time ([#1281](https://github.com/lamngockhuong/termote/issues/1281)) ([021d2a8](https://github.com/lamngockhuong/termote/commit/021d2a84e737c6e067ab3847696024f31bfaf042))
* **pwa:** find in file for Markdown, code and Word previews ([#1310](https://github.com/lamngockhuong/termote/issues/1310)) ([25bc36c](https://github.com/lamngockhuong/termote/commit/25bc36c948083161a26b934bb939c41d30b34aa2))
* **pwa:** pick how Markdown reads in chat replies and Files previews ([#1282](https://github.com/lamngockhuong/termote/issues/1282)) ([4087886](https://github.com/lamngockhuong/termote/commit/4087886a41c9c57af14a71d20bff2979d7e08c97))
* **pwa:** pick how wide the Chat column reads on a wide screen ([#1289](https://github.com/lamngockhuong/termote/issues/1289)) ([64299a7](https://github.com/lamngockhuong/termote/commit/64299a7e8b99e51d59827ca15cd9c92d43a5f6f4))
* **pwa:** redesign the question card's answers, tabs and actions ([#1284](https://github.com/lamngockhuong/termote/issues/1284)) ([923a2bf](https://github.com/lamngockhuong/termote/commit/923a2bff8b493ff432e958fca469371dc62b43ea))
* **pwa:** show the files list beside an open file ([#1268](https://github.com/lamngockhuong/termote/issues/1268)) ([9cffbe4](https://github.com/lamngockhuong/termote/commit/9cffbe47eb314576823a790f2075be0929cc57ee))
* render a previewed Markdown file's HTML and images ([#1279](https://github.com/lamngockhuong/termote/issues/1279)) ([0964802](https://github.com/lamngockhuong/termote/commit/096480293ff6f4c6d9b80b8e8e1fd2c5f12a326b))
* **server:** trust dialogs, restore_screen on Windows and OpenCode sessions on herdr-core ([#1283](https://github.com/lamngockhuong/termote/issues/1283)) ([f2bc333](https://github.com/lamngockhuong/termote/commit/f2bc33308d21cc87aa19bdaeae08f60baee25572))


### Bug Fixes

* **agents:** answer multi-question forms and read Claude Code 2.1.341 dialogs ([#1311](https://github.com/lamngockhuong/termote/issues/1311)) ([11bc380](https://github.com/lamngockhuong/termote/commit/11bc380db1cb14a37312a541c27aa6978d51c489)), closes [#1297](https://github.com/lamngockhuong/termote/issues/1297)
* **agents:** know the CLI's own herdr-core pane on Windows ([#1271](https://github.com/lamngockhuong/termote/issues/1271)) ([cbc2dc7](https://github.com/lamngockhuong/termote/commit/cbc2dc79cc4f56fd3d20708fe138b03dd0aea6a4))
* **deps:** update dependency shiki to v4.6.1 ([#1290](https://github.com/lamngockhuong/termote/issues/1290)) ([9663527](https://github.com/lamngockhuong/termote/commit/96635279f6f6ad2f07619f91dca4f8ed7fbc35f9))
* **deps:** update module github.com/coder/websocket to v1.8.16 ([#1227](https://github.com/lamngockhuong/termote/issues/1227)) ([aaec66e](https://github.com/lamngockhuong/termote/commit/aaec66e65c0b31620e1105143d56827f9a288b68))
* give a previewed HTML page with scripts a storage of its own ([#1287](https://github.com/lamngockhuong/termote/issues/1287)) ([2ca8274](https://github.com/lamngockhuong/termote/commit/2ca8274cc47f68886612f5497e0dc03eb86ce954))
* **pwa:** align the active tab's group line with its neighbours' ([#1305](https://github.com/lamngockhuong/termote/issues/1305)) ([109cb01](https://github.com/lamngockhuong/termote/commit/109cb01cc1bcbfcd36fa5d25040b3277f260b4ef))
* **pwa:** float the composer and its command list as cards in the Chat column ([#1292](https://github.com/lamngockhuong/termote/issues/1292)) ([c0d99d6](https://github.com/lamngockhuong/termote/commit/c0d99d6cc745eaf541fd7e75f9d9cf59bf090f97))
* **pwa:** send a dropped file's bytes from the Windows desktop app ([#1285](https://github.com/lamngockhuong/termote/issues/1285)) ([6c58aa1](https://github.com/lamngockhuong/termote/commit/6c58aa13ac29ffe2de72cbae21af0f554fb30a16))
* **pwa:** set quotes off with a bar in the chat view ([#1276](https://github.com/lamngockhuong/termote/issues/1276)) ([86d86aa](https://github.com/lamngockhuong/termote/commit/86d86aa925559696a1067e51271fd6949123c91b))
* **pwa:** style the editor's search panel like the rest of Files ([#1302](https://github.com/lamngockhuong/termote/issues/1302)) ([8c932a4](https://github.com/lamngockhuong/termote/commit/8c932a4599310ad9587eedbef42f684642ed9c07))
* **security:** bound Files git read answers, warn about a shared container password, hide worktree paths from view-only ([#1295](https://github.com/lamngockhuong/termote/issues/1295)) ([d1c1352](https://github.com/lamngockhuong/termote/commit/d1c1352c940a953748707e9e8be9e443eaab623f))
* **security:** check the first text of a CLI message and the first prompt of a CLI start for a shell escape ([#1293](https://github.com/lamngockhuong/termote/issues/1293)) ([99f6abf](https://github.com/lamngockhuong/termote/commit/99f6abfb1949157182eef8bf24b273da7e5d0980))
* **security:** keep web off on update rollback, hide status line paths, check job owner keys as stored ([#1306](https://github.com/lamngockhuong/termote/issues/1306)) ([fc22b35](https://github.com/lamngockhuong/termote/commit/fc22b353bcdf8ea19202980b9a29fb517baf6a3d))
* **security:** move the local pipes to another name when theirs is taken ([#1301](https://github.com/lamngockhuong/termote/issues/1301)) ([f9fcd08](https://github.com/lamngockhuong/termote/commit/f9fcd08b69cca9b02cce544e2dc74c180c5e14d0))
* **security:** quote curly quotes in dropped paths, watch the hook's parent on Windows ([#1303](https://github.com/lamngockhuong/termote/issues/1303)) ([246be0e](https://github.com/lamngockhuong/termote/commit/246be0edecb882e285cb6cdbbf4945681cb25b0e))
* **security:** tighten dialog grant checks for links, hook scripts and home ([#1296](https://github.com/lamngockhuong/termote/issues/1296)) ([2c9db89](https://github.com/lamngockhuong/termote/commit/2c9db891d2503dd02aa208387958724c3d44882c))
* **security:** tighten Windows path, repository and pipe checks ([#1300](https://github.com/lamngockhuong/termote/issues/1300)) ([99fe5f8](https://github.com/lamngockhuong/termote/commit/99fe5f8e0f53b82dd2f117ec51e86a25cf64720c))
* **server:** let a checkout take Claude Code questions and the status line ([#1278](https://github.com/lamngockhuong/termote/issues/1278)) ([030be39](https://github.com/lamngockhuong/termote/commit/030be39308c10318395833f789daf9594c917ddd))
* **server:** let a job detach a pull request found by its branch ([#1266](https://github.com/lamngockhuong/termote/issues/1266)) ([39ad004](https://github.com/lamngockhuong/termote/commit/39ad00429941356cb011ef0db23d0fb182bee172))
* update only the desktop app when the service runs another Termote ([#1269](https://github.com/lamngockhuong/termote/issues/1269)) ([7f2c7b7](https://github.com/lamngockhuong/termote/commit/7f2c7b761597cfa3b2f058e758cd3c7c13aca596))
* **website:** show the Termote icon in the macOS download pictures ([#1273](https://github.com/lamngockhuong/termote/issues/1273)) ([f2afb33](https://github.com/lamngockhuong/termote/commit/f2afb33b1baf6bd3efd342c70e92570e2fdf86d1))
* Windows-only Go test failures and website build RangeError ([#1286](https://github.com/lamngockhuong/termote/issues/1286)) ([7d619b8](https://github.com/lamngockhuong/termote/commit/7d619b82bcbb01c2d10546c09455053f555a9465))

## [2.46.0](https://github.com/lamngockhuong/termote/compare/v2.45.0...v2.46.0) (2026-12-09)


### Features

* **desktop:** update the app to the newest release, whatever its server runs ([#1259](https://github.com/lamngockhuong/termote/issues/1259)) ([475cc2a](https://github.com/lamngockhuong/termote/commit/475cc2aea7fba979c10c6e6b18db27720e081879))
* **desktop:** update the server and the app in the background ([#1262](https://github.com/lamngockhuong/termote/issues/1262)) ([0b4d0ba](https://github.com/lamngockhuong/termote/commit/0b4d0ba5e8de914aa5552734a8c0d9338aea578a))


### Bug Fixes

* **deps:** update dependency lucide-react to v1.88.0 ([#1247](https://github.com/lamngockhuong/termote/issues/1247)) ([6b954fc](https://github.com/lamngockhuong/termote/commit/6b954fc6bc6728d4a750460a050bf6f04f963516))
* **deps:** update dependency mammoth to v1.13.1 ([#1258](https://github.com/lamngockhuong/termote/issues/1258)) ([a238237](https://github.com/lamngockhuong/termote/commit/a238237247e1b03935bc40eb58f73f395b5e9910))
* **pwa:** show a message running the agent's own command or skill at once ([#1263](https://github.com/lamngockhuong/termote/issues/1263)) ([0e59ecc](https://github.com/lamngockhuong/termote/commit/0e59eccba1cf96f2295ec5740f04694d88cc46c9))
* **pwa:** tidy the job panel: buttons, field groups, times and history in words ([#1260](https://github.com/lamngockhuong/termote/issues/1260)) ([7e0ad84](https://github.com/lamngockhuong/termote/commit/7e0ad84539a52d90cc87317e4c3001be2ff0afd0))
* **pwa:** type Vietnamese with the macOS Telex input methods in Safari and the desktop app ([#1254](https://github.com/lamngockhuong/termote/issues/1254)) ([7b08150](https://github.com/lamngockhuong/termote/commit/7b08150f60e69c70cdeda53cbd36357c6fa62f0b))

## [2.45.0](https://github.com/lamngockhuong/termote/compare/v2.44.0...v2.45.0) (2026-12-08)


### Features

* **pwa:** search in Settings, in English and Vietnamese ([#1248](https://github.com/lamngockhuong/termote/issues/1248)) ([3551cec](https://github.com/lamngockhuong/termote/commit/3551cec214ae8480e5d43858ea97391191c88e2e))
* **server:** tell the CLI's own pane on herdr-core ([#1250](https://github.com/lamngockhuong/termote/issues/1250)) ([1118590](https://github.com/lamngockhuong/termote/commit/11185905c0d2bc6ac567fda0f3d910be166b1429))
* take Claude Code questions through its hook ([#1251](https://github.com/lamngockhuong/termote/issues/1251)) ([d8c4c04](https://github.com/lamngockhuong/termote/commit/d8c4c04061e9ff9db10ef106070056aed5038cf2))


### Bug Fixes

* **pwa:** remember a maximized panel and the agent overview per pane ([#1253](https://github.com/lamngockhuong/termote/issues/1253)) ([2bcd069](https://github.com/lamngockhuong/termote/commit/2bcd069d1f069fb3f6d6173bedd2a87a9e0cdd13))

## [2.44.0](https://github.com/lamngockhuong/termote/compare/v2.43.0...v2.44.0) (2026-12-08)


### Features

* **desktop:** choose the terminal backend on the first start ([#1241](https://github.com/lamngockhuong/termote/issues/1241)) ([30f4e1c](https://github.com/lamngockhuong/termote/commit/30f4e1c3feae3883c226bc65e5846bdbad700902))
* **pwa:** show an icon before each settings group ([#1245](https://github.com/lamngockhuong/termote/issues/1245)) ([6308d4e](https://github.com/lamngockhuong/termote/commit/6308d4e7f5ed40185ec745efd38deac2841299e4))
* update a machine's Termote from the CLI and the PWA ([#1240](https://github.com/lamngockhuong/termote/issues/1240)) ([4c16326](https://github.com/lamngockhuong/termote/commit/4c163268713504c5fa47c080a211cf11d4a5a9e4))


### Bug Fixes

* clearer update hints for an unknown install and a blocked app update ([#1238](https://github.com/lamngockhuong/termote/issues/1238)) ([13e7c0d](https://github.com/lamngockhuong/termote/commit/13e7c0da63553ff0c8a1bed3273ec60598f3c2e9))
* **desktop:** turn web access off with LAN and show progress ([#1243](https://github.com/lamngockhuong/termote/issues/1243)) ([3a555d9](https://github.com/lamngockhuong/termote/commit/3a555d992ad4a04f78c078d1380dca634c5573d5))
* **pwa:** show a sent image where its token was in the message ([#1242](https://github.com/lamngockhuong/termote/issues/1242)) ([e1c58db](https://github.com/lamngockhuong/termote/commit/e1c58dbfd4e6463f72c348141ed1b00a4eaebd94))
* **pwa:** show the images of a queued message, and no guessed number ([#1244](https://github.com/lamngockhuong/termote/issues/1244)) ([90dc4f0](https://github.com/lamngockhuong/termote/commit/90dc4f019a72215af4289e90eb2e3475e6629a8e))
* **server:** read the AskUserQuestion dialogs of Claude Code 2.1.339 ([#1237](https://github.com/lamngockhuong/termote/issues/1237)) ([f4a7caf](https://github.com/lamngockhuong/termote/commit/f4a7cafe396609e0723b1162512fcdc0a990751a))

## [2.43.0](https://github.com/lamngockhuong/termote/compare/v2.42.0...v2.43.0) (2026-12-07)


### Features

* **hc:** choose the layout source, Termote by default ([#1230](https://github.com/lamngockhuong/termote/issues/1230)) ([3750a86](https://github.com/lamngockhuong/termote/commit/3750a86c8d4cadde748e9122e8753b53f22404b8))
* **hc:** Termote's own layout, terminals without herdr's labels, restore_screen ([#1225](https://github.com/lamngockhuong/termote/issues/1225)) ([dbfc242](https://github.com/lamngockhuong/termote/commit/dbfc2427779fe791f820d93e2d53ab7056ae6094))
* **pwa:** show a chat message with images at once too, from the composer's previews ([#1229](https://github.com/lamngockhuong/termote/issues/1229)) ([2666a66](https://github.com/lamngockhuong/termote/commit/2666a665073fbf24844043e69b4f43e6912f7c9c))
* **pwa:** show a sent chat message at once instead of after the transcript has it ([#1228](https://github.com/lamngockhuong/termote/issues/1228)) ([b2a3efa](https://github.com/lamngockhuong/termote/commit/b2a3efa13851741ea39a18c29147c8ca4018396c))
* **pwa:** show an empty state instead of a bare terminal when a machine has no session ([#1226](https://github.com/lamngockhuong/termote/issues/1226)) ([4bb8af9](https://github.com/lamngockhuong/termote/commit/4bb8af997a3de74c6d976e3d6a38e7393e07e6ae))
* **pwa:** show the orchestrator as a chip on job cards, the Chat header and tabs ([#1223](https://github.com/lamngockhuong/termote/issues/1223)) ([e5c9396](https://github.com/lamngockhuong/termote/commit/e5c93968f7bdddffc06d39c94ada0b76123d688b))
* show which pane orchestrates, with a Plan filtered to it ([#1221](https://github.com/lamngockhuong/termote/issues/1221)) ([6558095](https://github.com/lamngockhuong/termote/commit/65580955ee6d71e5a9f9ecab79dd9fefd2d9f13f))
* **website:** add a download page for the desktop app ([#1217](https://github.com/lamngockhuong/termote/issues/1217)) ([16cda7f](https://github.com/lamngockhuong/termote/commit/16cda7f16208e0962c948508f6584474c260d3cf))


### Bug Fixes

* **hc:** open a driving stream at the client's size ([#1235](https://github.com/lamngockhuong/termote/issues/1235)) ([40b5881](https://github.com/lamngockhuong/termote/commit/40b5881afd390c039ea27a6c2c641f59c8c51fe6))
* **pwa:** remember the tab last shown on each machine ([#1234](https://github.com/lamngockhuong/termote/issues/1234)) ([8bf0790](https://github.com/lamngockhuong/termote/commit/8bf07907141f9779a7440994d280686f4280a4d6))
* **server:** measure a Claude pane's context against its auto-compact window ([#1231](https://github.com/lamngockhuong/termote/issues/1231)) ([bde733f](https://github.com/lamngockhuong/termote/commit/bde733f9779abb284d089bb83582c1994037b71c))
* **server:** read a Claude question whose option detail wraps to a number ([#1222](https://github.com/lamngockhuong/termote/issues/1222)) ([bc5d5ca](https://github.com/lamngockhuong/termote/commit/bc5d5ca5f0099776cbe5d7511f7897887a8f9eb3))

## [2.42.0](https://github.com/lamngockhuong/termote/compare/v2.41.0...v2.42.0) (2026-12-06)


### Features

* **agents:** orchestrate the agents of machines from this server ([#1205](https://github.com/lamngockhuong/termote/issues/1205)) ([196846d](https://github.com/lamngockhuong/termote/commit/196846da87f9b7336e208e3e5adb1776ea3e740d))
* **desktop:** ship a DMG, a Windows setup and deb/rpm packages ([#1204](https://github.com/lamngockhuong/termote/issues/1204)) ([d113ce1](https://github.com/lamngockhuong/termote/commit/d113ce1fd60119d6402178dfae91c689a6a451ce))


### Bug Fixes

* make the newer Vietnamese strings read naturally ([#1207](https://github.com/lamngockhuong/termote/issues/1207)) ([b65ffbb](https://github.com/lamngockhuong/termote/commit/b65ffbbbdb553d5ae7112a29ea91ceb96f0fdaee))

## [2.41.0](https://github.com/lamngockhuong/termote/compare/v2.40.0...v2.41.0) (2026-12-05)


### Features

* **desktop:** add machines, read logs and install the skill from the app ([#1199](https://github.com/lamngockhuong/termote/issues/1199)) ([42df3cb](https://github.com/lamngockhuong/termote/commit/42df3cbf4bf37a9142b542cfd703206c223bd60e))
* **desktop:** card layout for start options, pair phones from Devices ([#1202](https://github.com/lamngockhuong/termote/issues/1202)) ([436a907](https://github.com/lamngockhuong/termote/commit/436a9074ab5a658c8c313216560aa44198281e9b))
* **desktop:** change Termote's start options from the app ([#1196](https://github.com/lamngockhuong/termote/issues/1196)) ([e0af686](https://github.com/lamngockhuong/termote/commit/e0af686a4cb6fa93faa04ec3c9c00953a12a5233))
* **desktop:** open Termote on a phone from the app ([#1198](https://github.com/lamngockhuong/termote/issues/1198)) ([9022694](https://github.com/lamngockhuong/termote/commit/9022694c4f42abddc54a9f74128e8b5ed1742a32))
* **desktop:** show native dialogs, menu, pages and titles in the chosen language ([#1203](https://github.com/lamngockhuong/termote/issues/1203)) ([a8477e5](https://github.com/lamngockhuong/termote/commit/a8477e5ec006a38a49f155a8bf8778c416b7cafe))
* **desktop:** update the app itself on macOS ([#1200](https://github.com/lamngockhuong/termote/issues/1200)) ([e65d51e](https://github.com/lamngockhuong/termote/commit/e65d51eeaffd63653a6657d007e52232c0d636d0))


### Bug Fixes

* **update:** wait for launchd to unload the job before starting it again ([#1201](https://github.com/lamngockhuong/termote/issues/1201)) ([e2307ab](https://github.com/lamngockhuong/termote/commit/e2307ab0fdc5cb8f41c9671ca72793dc3f51a4dc))

## [2.40.0](https://github.com/lamngockhuong/termote/compare/v2.39.0...v2.40.0) (2026-12-05)


### Features

* **desktop:** install Termote from the app ([#1192](https://github.com/lamngockhuong/termote/issues/1192)) ([0ed0763](https://github.com/lamngockhuong/termote/commit/0ed076349aa59100821bb0736138cec17bbaa7eb))
* **desktop:** start, stop and restart Termote from the app ([#1185](https://github.com/lamngockhuong/termote/issues/1185)) ([680c32d](https://github.com/lamngockhuong/termote/commit/680c32d8edd08cec64d5104e7f7a39e3edecd326))


### Bug Fixes

* **desktop:** build release packages without DevTools ([#1190](https://github.com/lamngockhuong/termote/issues/1190)) ([05fb7f8](https://github.com/lamngockhuong/termote/commit/05fb7f8abeef127a9a67f9eb79ac813112a298c5))
* **desktop:** change only the hash when Open in main window differs by its fragment ([#1189](https://github.com/lamngockhuong/termote/issues/1189)) ([d472cb2](https://github.com/lamngockhuong/termote/commit/d472cb21a86e074234d12c475fcba10493f57801))
* **pwa:** keep the sidebar header buttons inside its narrowest width ([#1195](https://github.com/lamngockhuong/termote/issues/1195)) ([704bada](https://github.com/lamngockhuong/termote/commit/704bada7e297e3b6568f1f8b3c0bd4ccbcae5b0d))
* **pwa:** scroll the settings group list apart from the open group ([#1194](https://github.com/lamngockhuong/termote/issues/1194)) ([2e26a66](https://github.com/lamngockhuong/termote/commit/2e26a6667bd70199505f1020d0cd5f30e9017bd3))
* **statusline:** end the user's status line command when the hook ends ([#1186](https://github.com/lamngockhuong/termote/issues/1186)) ([c314348](https://github.com/lamngockhuong/termote/commit/c3143483d7e6a0b3fa33b744eddf55b53589bbef))
* **zellij:** find a pane's shell on macOS 27 by spawn order ([#1193](https://github.com/lamngockhuong/termote/issues/1193)) ([aef2ac8](https://github.com/lamngockhuong/termote/commit/aef2ac89db115332c2d562b358bc86de7f4236a0))

## [2.39.0](https://github.com/lamngockhuong/termote/compare/v2.38.0...v2.39.0) (2026-12-05)


### Features

* **desktop:** check for and run Termote updates from the app ([#1166](https://github.com/lamngockhuong/termote/issues/1166)) ([4f26552](https://github.com/lamngockhuong/termote/commit/4f26552ebefbe34cc49796091cd39ca99e0ccbf5))
* **desktop:** keep the manual sign-in behind a link while automatic pairing is offered ([#1169](https://github.com/lamngockhuong/termote/issues/1169)) ([bff996d](https://github.com/lamngockhuong/termote/commit/bff996d51a91de4c1d8df867fcec38b3194fa168))
* **desktop:** move the Termote menu to a tray icon on Windows and Linux ([#1154](https://github.com/lamngockhuong/termote/issues/1154)) ([b268e10](https://github.com/lamngockhuong/termote/commit/b268e102fd22a23b06f628e5d94e1b035b739fff))
* **desktop:** name the paired device after the computer ([#1170](https://github.com/lamngockhuong/termote/issues/1170)) ([cdb3174](https://github.com/lamngockhuong/termote/commit/cdb31748845895951ae339f96e583a53feae1f9e))
* **desktop:** open new windows of the app through Go ([#1177](https://github.com/lamngockhuong/termote/issues/1177)) ([c04b742](https://github.com/lamngockhuong/termote/commit/c04b74234c151155594199de2093802fb7cf8a0b))
* **desktop:** pair the app with its server on first run ([#1158](https://github.com/lamngockhuong/termote/issues/1158)) ([b37699a](https://github.com/lamngockhuong/termote/commit/b37699a0d4774dea708a70e7e0e3cd4990d6a13a))
* **desktop:** show the count of waiting agents on the app's icon ([#1175](https://github.com/lamngockhuong/termote/issues/1175)) ([557a1da](https://github.com/lamngockhuong/termote/commit/557a1da5ed9fb5a93671fd6abb235f2f388c09f7))
* **desktop:** update the app itself together with its server ([#1184](https://github.com/lamngockhuong/termote/issues/1184)) ([a3b2cc8](https://github.com/lamngockhuong/termote/commit/a3b2cc8dbddbd25433021a090447f43d32992768))
* **mux:** update the terminal backend from Settings ([#1176](https://github.com/lamngockhuong/termote/issues/1176)) ([15dd162](https://github.com/lamngockhuong/termote/commit/15dd162dc8d1121faa9d7981d713fea683161b63))
* **tasks:** add a row menu and manage my tasks from the Tasks view ([#1180](https://github.com/lamngockhuong/termote/issues/1180)) ([4a12e96](https://github.com/lamngockhuong/termote/commit/4a12e966a5320d78cc50fe3bdefcfe7e06aaf1be))


### Bug Fixes

* **chat:** open a pasted image full screen in the desktop app ([#1151](https://github.com/lamngockhuong/termote/issues/1151)) ([4aa21e5](https://github.com/lamngockhuong/termote/commit/4aa21e513b798b2a18c402bdac91f45e0d37ed22))
* **chat:** show AskUserQuestion questions and tell declined calls from errors ([#1171](https://github.com/lamngockhuong/termote/issues/1171)) ([8ac3d93](https://github.com/lamngockhuong/termote/commit/8ac3d93a3ac401f5e49c0eef0f6d761bbe6e1b72))
* **deps:** update module github.com/godbus/dbus/v5 to v5.2.4 ([#1156](https://github.com/lamngockhuong/termote/issues/1156)) ([c1080c0](https://github.com/lamngockhuong/termote/commit/c1080c07e237e31e73e120a1fd596af00e0e4d26))
* **desktop:** reach the update page on every webview; show hc task tabs ([#1181](https://github.com/lamngockhuong/termote/issues/1181)) ([0697ed8](https://github.com/lamngockhuong/termote/commit/0697ed822ef90a05db14b5f4466474f547083562))
* **desktop:** send Windows toasts from a thread of their own ([#1150](https://github.com/lamngockhuong/termote/issues/1150)) ([5560f7a](https://github.com/lamngockhuong/termote/commit/5560f7a9763fd8f11769e0f9cf3fbd805fa62c0f))
* **desktop:** turn web access on or off without registering the service again ([#1159](https://github.com/lamngockhuong/termote/issues/1159)) ([8e2a226](https://github.com/lamngockhuong/termote/commit/8e2a22610e59ac16188f26ab92c56d7a051da273))
* **pwa:** hide the touch gestures from help without the phone layout ([#1174](https://github.com/lamngockhuong/termote/issues/1174)) ([34fa605](https://github.com/lamngockhuong/termote/commit/34fa605e000eb1245c0991a532b8751538f7f6e8))
* **tasks:** keep Run and the section counts at the right edge ([#1182](https://github.com/lamngockhuong/termote/issues/1182)) ([07cbd42](https://github.com/lamngockhuong/termote/commit/07cbd4249042847c19c9009af0f80512ef861acf))
* **update:** act only on this install's scheduled task on Windows ([#1183](https://github.com/lamngockhuong/termote/issues/1183)) ([d1f9c28](https://github.com/lamngockhuong/termote/commit/d1f9c28304009f52b3a12d0e71ca719a8e4fb1bf))

## [2.38.0](https://github.com/lamngockhuong/termote/compare/v2.37.0...v2.38.0) (2026-12-04)


### Features

* **desktop:** add a desktop app that needs no web port ([#1138](https://github.com/lamngockhuong/termote/issues/1138)) ([274fd50](https://github.com/lamngockhuong/termote/commit/274fd5089cef1e50baa7fb3ea75aaed10ecd4458))
* **desktop:** build, test and release the desktop app ([#1139](https://github.com/lamngockhuong/termote/issues/1139)) ([f082020](https://github.com/lamngockhuong/termote/commit/f0820203ebb8f5862bc8ae84b98f84e40308dbaf))
* follow a job's pull request reviews and send them to its agent ([#1125](https://github.com/lamngockhuong/termote/issues/1125)) ([b007432](https://github.com/lamngockhuong/termote/commit/b007432131b567dd9f36dbf9908d822ddb17ba45))
* make a job from a GitHub issue of its workspace's repository ([#1136](https://github.com/lamngockhuong/termote/issues/1136)) ([ef085a2](https://github.com/lamngockhuong/termote/commit/ef085a299b24f1843c357f00aa49419ebf0bdc94))
* pick one agent's sessions in the session history from a menu ([#1142](https://github.com/lamngockhuong/termote/issues/1142)) ([e1de772](https://github.com/lamngockhuong/termote/commit/e1de772e44b02817c35b7ebc6b1b9062e53502c8))
* **pwa:** add a desktop build mode for the Wails app ([#1123](https://github.com/lamngockhuong/termote/issues/1123)) ([d466a1f](https://github.com/lamngockhuong/termote/commit/d466a1f14e6f2ab520f1ba86ab205e64583b1050))
* **pwa:** find a job in the Plan by its title or id ([#1133](https://github.com/lamngockhuong/termote/issues/1133)) ([684d27c](https://github.com/lamngockhuong/termote/commit/684d27c24d9bfdea6edc88285bd8ca7840b44c5c))
* **pwa:** fold a long user message in the Chat view behind Show more ([#1145](https://github.com/lamngockhuong/termote/issues/1145)) ([ff5b8de](https://github.com/lamngockhuong/termote/commit/ff5b8de5e8f2922e6d5004d7e7cae4869fda8223))
* **pwa:** open with the compact sidebar and the right toolbar ([#1126](https://github.com/lamngockhuong/termote/issues/1126)) ([195c82b](https://github.com/lamngockhuong/termote/commit/195c82b3348d2f118f17d5cff447f3eb1bef74b8))
* **pwa:** show the Plan's job dependencies as a graph ([#1134](https://github.com/lamngockhuong/termote/issues/1134)) ([edf9d6a](https://github.com/lamngockhuong/termote/commit/edf9d6ae45ea871625e74acae9747d8639c9c129))
* **pwa:** tab groups settings: turn them off, a row layout, and sorting by name ([#1146](https://github.com/lamngockhuong/termote/issues/1146)) ([5a655e6](https://github.com/lamngockhuong/termote/commit/5a655e6c4241ffe59598498f18330267876213c2))
* resume a Claude Code session in the tab's own Claude Code ([#1140](https://github.com/lamngockhuong/termote/issues/1140)) ([b527e34](https://github.com/lamngockhuong/termote/commit/b527e347fbe0438971424d35c2d1f7e03ade6ab3))
* resume a Codex session in the tab's own Codex ([#1144](https://github.com/lamngockhuong/termote/issues/1144)) ([0f8e871](https://github.com/lamngockhuong/termote/commit/0f8e871fafce95c1f5016705d37592cb84ed939d))
* **server:** add a desktop socket, desktop-link and an event feed ([#1122](https://github.com/lamngockhuong/termote/issues/1122)) ([b611c36](https://github.com/lamngockhuong/termote/commit/b611c363164dcb36a8ffdff9a64650a726cf3d1c))
* **server:** let the pane that started a job own it (startedBy) ([#1135](https://github.com/lamngockhuong/termote/issues/1135)) ([08c2fca](https://github.com/lamngockhuong/termote/commit/08c2fcae64d6b358e26446334716240651f5800e))
* **server:** turn the web port off with start --web=false ([#1128](https://github.com/lamngockhuong/termote/issues/1128)) ([4ade603](https://github.com/lamngockhuong/termote/commit/4ade603b9ba93981ad6ab09ddc597996e1d5d678))
* worktree setup, plan limits and usage on another machine ([#1119](https://github.com/lamngockhuong/termote/issues/1119)) ([0701809](https://github.com/lamngockhuong/termote/commit/07018097a3117d05bfd1cf31b223b0d34f342e21))


### Bug Fixes

* ask the user each question one way, and hold the chat's questions under a dialog ([#1130](https://github.com/lamngockhuong/termote/issues/1130)) ([5ba253f](https://github.com/lamngockhuong/termote/commit/5ba253ffe34a4e2003220a748d520a31bc65422a))
* **chat:** never take a suggestion Claude Code cut to fit a narrow pane ([#1148](https://github.com/lamngockhuong/termote/issues/1148)) ([58b2ab3](https://github.com/lamngockhuong/termote/commit/58b2ab398b965895a83bb8963b390e1725c01f25))
* **desktop:** rebuild the menu on the main thread ([#1141](https://github.com/lamngockhuong/termote/issues/1141)) ([3638764](https://github.com/lamngockhuong/termote/commit/36387646a0402e496bac6c768fc64bb36caa8d2e))
* let a worktree setup's symlinks pass the remove's dirty check ([#1114](https://github.com/lamngockhuong/termote/issues/1114)) ([e93f8ea](https://github.com/lamngockhuong/termote/commit/e93f8ea8a156aac5ddbd18fb3ab720b9340ff463))
* **pwa:** closing a tab group's last tab stays in its group ([#1147](https://github.com/lamngockhuong/termote/issues/1147)) ([0db59b1](https://github.com/lamngockhuong/termote/commit/0db59b1ca23b885f17f4d3c1e07a3c366cc24b2e))
* **pwa:** group each worktree's setup row with it in the open dialog ([#1118](https://github.com/lamngockhuong/termote/issues/1118)) ([b4800c2](https://github.com/lamngockhuong/termote/commit/b4800c2b8e7b58ee582f9e0ae8a85c974db267be))
* **pwa:** keep one dialog open while the worktree to remove is read ([#1124](https://github.com/lamngockhuong/termote/issues/1124)) ([c30fa30](https://github.com/lamngockhuong/termote/commit/c30fa3034cd8dda756bdc7d91936cc2e94b61f23))
* **pwa:** keep the Plan's column headings in view while the board scrolls ([#1129](https://github.com/lamngockhuong/termote/issues/1129)) ([2010ded](https://github.com/lamngockhuong/termote/commit/2010ded8f118232d9698231b8b954ce33757e582))
* **pwa:** let the phone's terminal gestures through with the GPU renderer and after a rotation ([#1137](https://github.com/lamngockhuong/termote/issues/1137)) ([6061ee7](https://github.com/lamngockhuong/termote/commit/6061ee794889570a49e678b0c6c7b82b6678cab3))
* **pwa:** make the newer Vietnamese strings read naturally ([#1116](https://github.com/lamngockhuong/termote/issues/1116)) ([c32466d](https://github.com/lamngockhuong/termote/commit/c32466d4e2326569c45ab26947743e48bc6ef893))
* **pwa:** show a worktree as being removed until it is gone ([#1121](https://github.com/lamngockhuong/termote/issues/1121)) ([74ea299](https://github.com/lamngockhuong/termote/commit/74ea29952050281cabbc5651db2770589e130465))
* **server:** stop an interrupted foreground subagent showing as running ([#1117](https://github.com/lamngockhuong/termote/issues/1117)) ([592db9b](https://github.com/lamngockhuong/termote/commit/592db9b4fe2dc4b87f898f54e1044cc46b05b940))
* **server:** take a signed-in browser to turn plan limits on ([#1120](https://github.com/lamngockhuong/termote/issues/1120)) ([dcc7ede](https://github.com/lamngockhuong/termote/commit/dcc7edeef9f269817ade3d39640bcb2c96c9c925))

## [2.37.0](https://github.com/lamngockhuong/termote/compare/v2.36.0...v2.37.0) (2026-12-01)


### Features

* **chat:** readable headings and tables, and links for file names written alone ([#1100](https://github.com/lamngockhuong/termote/issues/1100)) ([1941543](https://github.com/lamngockhuong/termote/commit/1941543c559f4529856520243f5a1ea975c1bd21))
* **pwa:** open a workspace's menu on a right click on its sidebar row ([#1099](https://github.com/lamngockhuong/termote/issues/1099)) ([37405e5](https://github.com/lamngockhuong/termote/commit/37405e5e7284107301a2f5879b7b8ed6bb2eb1a8))
* **pwa:** start the agent with the first message from the Chat on every backend ([#1105](https://github.com/lamngockhuong/termote/issues/1105)) ([98e3669](https://github.com/lamngockhuong/termote/commit/98e36699815974e360bb5c5bc95317c6323f47eb))
* **pwa:** start the agent with the first message from the Chat on Herdr ([#1101](https://github.com/lamngockhuong/termote/issues/1101)) ([0c7934f](https://github.com/lamngockhuong/termote/commit/0c7934fe30b6d56595a0387ddd5ab1810584bd12))
* show an unnamed agent tab under its conversation's title ([#1108](https://github.com/lamngockhuong/termote/issues/1108)) ([e807f0e](https://github.com/lamngockhuong/termote/commit/e807f0e2efd453054116d0f308a85622aae4ec81))


### Bug Fixes

* **deps:** lift cross-spawn to 7.1 for the Windows batch-file injection advisory ([#1110](https://github.com/lamngockhuong/termote/issues/1110)) ([32a02eb](https://github.com/lamngockhuong/termote/commit/32a02eb837c3f32bdb273a2fa1ecbf2724de98ee))
* flaky tests and the bugs behind them ([#1111](https://github.com/lamngockhuong/termote/issues/1111)) ([193523e](https://github.com/lamngockhuong/termote/commit/193523e3546bbd2879ce0557e17e66b9940b5b00))
* **pwa:** show plan limits at once, with a loading frame while they are asked ([#1109](https://github.com/lamngockhuong/termote/issues/1109)) ([513abd0](https://github.com/lamngockhuong/termote/commit/513abd08dc302edafa99dd97352977cb1b4de2bc))
* **server:** read Claude Code's box above its background agents list ([#1107](https://github.com/lamngockhuong/termote/issues/1107)) ([5f097bd](https://github.com/lamngockhuong/termote/commit/5f097bd18379c1fa101b40786822342287dd422f))

## [2.36.0](https://github.com/lamngockhuong/termote/compare/v2.35.0...v2.36.0) (2026-11-30)


### Features

* **chat:** answer the startup trust dialogs of Claude Code and Codex ([#1097](https://github.com/lamngockhuong/termote/issues/1097)) ([f6830d9](https://github.com/lamngockhuong/termote/commit/f6830d96737af3073167705a779520962a967136))
* **chat:** show the terminal's draft when a message is refused, and send it from the Chat ([#1062](https://github.com/lamngockhuong/termote/issues/1062)) ([bcade10](https://github.com/lamngockhuong/termote/commit/bcade109e8cde0d858b3820772e79abec1ca9dfc))
* **cli:** let job finish close the idle shell tabs the user confirmed ([#1048](https://github.com/lamngockhuong/termote/issues/1048)) ([1887bef](https://github.com/lamngockhuong/termote/commit/1887befeb92b786732846b15820f1c9316033dc1))
* confirm closing a worktree workspace's idle tabs in the PWA on job finish ([#1049](https://github.com/lamngockhuong/termote/issues/1049)) ([4971506](https://github.com/lamngockhuong/termote/commit/49715060df357f0bb088430f6a8cf1ef8f3258b0))
* **pwa:** add a scroll-to-bottom button to the chat view ([#1026](https://github.com/lamngockhuong/termote/issues/1026)) ([927083d](https://github.com/lamngockhuong/termote/commit/927083d3c7ea8142d31663c5ecc5de6b412d4a02))
* **pwa:** add a setting to hide the Tasks view ([#1020](https://github.com/lamngockhuong/termote/issues/1020)) ([aa25e25](https://github.com/lamngockhuong/termote/commit/aa25e25861a62aa7dcca21bf4fc5b7bfd3ec79ad))
* **pwa:** add an outline of the headings beside a Markdown preview ([#1046](https://github.com/lamngockhuong/termote/issues/1046)) ([921e980](https://github.com/lamngockhuong/termote/commit/921e980778585db39495880bc8f6bb76761a5e8e))
* **pwa:** drop the theme choice from the More menu, kept in Settings and the palette ([#1044](https://github.com/lamngockhuong/termote/issues/1044)) ([6377e3d](https://github.com/lamngockhuong/termote/commit/6377e3d92a3d6003e99b620b549c72487c2b1373))
* **pwa:** fold a run of steps once the turn ends, timed, a line per step ([#1025](https://github.com/lamngockhuong/termote/issues/1025)) ([43e0f94](https://github.com/lamngockhuong/termote/commit/43e0f94fb217cb5283acf4a8785830fefa9ae315))
* **pwa:** fold one or two steps into a run as well ([#1027](https://github.com/lamngockhuong/termote/issues/1027)) ([29b4271](https://github.com/lamngockhuong/termote/commit/29b42716d63c8dd569e1fe5ecd4d4c0bdc7cddd5))
* **pwa:** fold the title bar into the header in the installed desktop app ([#1034](https://github.com/lamngockhuong/termote/issues/1034)) ([c9299d5](https://github.com/lamngockhuong/termote/commit/c9299d5b33996fbffe97d9b70cff55e2f8b7146b))
* **pwa:** in-app banner for agents that need you, and a long-turns-only choice ([#1093](https://github.com/lamngockhuong/termote/issues/1093)) ([2f5e062](https://github.com/lamngockhuong/termote/commit/2f5e062e26e2ba128f9d9c73c6abc2411a6cb20c))
* **pwa:** let a desktop hide the key toolbar, its actions kept in the command palette ([#1043](https://github.com/lamngockhuong/termote/issues/1043)) ([d6082d4](https://github.com/lamngockhuong/termote/commit/d6082d49899ced45b4813cb721a3a174f8e85909))
* **pwa:** link URLs and show known commands as chips in the user's chat messages ([#1030](https://github.com/lamngockhuong/termote/issues/1030)) ([fa14754](https://github.com/lamngockhuong/termote/commit/fa147541399eea7dd0aa4f4c89947ce67c4e77d8))
* **pwa:** name an agent's tab in the page title by the task it set as its terminal title ([#1041](https://github.com/lamngockhuong/termote/issues/1041)) ([2586662](https://github.com/lamngockhuong/termote/commit/25866625a414c69d922a328d83b3914fd944f710))
* **pwa:** name the open tab in the page title, marked while an agent waits ([#1038](https://github.com/lamngockhuong/termote/issues/1038)) ([d059fab](https://github.com/lamngockhuong/termote/commit/d059fab3333a50056a6f2c04798e4e8dce89771d))
* **pwa:** open a chat message's images full screen and step through them ([#1033](https://github.com/lamngockhuong/termote/issues/1033)) ([d739be7](https://github.com/lamngockhuong/termote/commit/d739be7357fe04fc93c0a4b4a92ed59a24629bc4))
* **pwa:** open an ask's pane from its card and hide a chat's asks for now ([#1039](https://github.com/lamngockhuong/termote/issues/1039)) ([874c630](https://github.com/lamngockhuong/termote/commit/874c630eb2879f524dcdbd36c51600a6dad21303))
* **pwa:** show a chat message's time and copy button on hover ([#1029](https://github.com/lamngockhuong/termote/issues/1029)) ([372a5a1](https://github.com/lamngockhuong/termote/commit/372a5a1bdab1b1003c88e691ea250af86a0a9f6e))
* **pwa:** show Claude Code's suggested next message in the chat box ([#1024](https://github.com/lamngockhuong/termote/issues/1024)) ([d5e5d18](https://github.com/lamngockhuong/termote/commit/d5e5d18002febcbb2bfafa06bc41744adc477eed))
* **pwa:** show pasted images as thumbnails in Chat messages ([#1052](https://github.com/lamngockhuong/termote/issues/1052)) ([0943bdb](https://github.com/lamngockhuong/termote/commit/0943bdb368ce38955c048e286081fa9f5569bf78))
* **pwa:** show the skill Claude Code runs as a chip and make Stop stand out ([#1036](https://github.com/lamngockhuong/termote/issues/1036)) ([de3ca6a](https://github.com/lamngockhuong/termote/commit/de3ca6af0bcfc4054bee431371fc84839f11effd))
* **server:** close a worktree workspace's idle shell tabs on job finish once confirmed ([#1047](https://github.com/lamngockhuong/termote/issues/1047)) ([d96a85d](https://github.com/lamngockhuong/termote/commit/d96a85df9e33674f270fe791cac2da6f4b775818))
* set up and tear down the worktrees termote makes ([#1059](https://github.com/lamngockhuong/termote/issues/1059)) ([1ea5b1f](https://github.com/lamngockhuong/termote/commit/1ea5b1fb1deba79b6655ce10109c2fb0fb57d290))
* show Claude and Codex plan limits in the PWA ([#1050](https://github.com/lamngockhuong/termote/issues/1050)) ([a9d41f3](https://github.com/lamngockhuong/termote/commit/a9d41f39af65f75b6e51af6d429d996f4838a0e5))
* show the messages waiting in Claude Code's and Codex's queue in the Chat view ([#1045](https://github.com/lamngockhuong/termote/issues/1045)) ([9ead01b](https://github.com/lamngockhuong/termote/commit/9ead01bc67ea8b27312bd504b4abe49ff74e310a))


### Bug Fixes

* **chat:** keep a pane's question notice and folds out of other panes ([#1091](https://github.com/lamngockhuong/termote/issues/1091)) ([50a24cb](https://github.com/lamngockhuong/termote/commit/50a24cbc4d169cc7d9685b93b2003c0dcc08f6ee))
* let the PWA confirm of a job's cleanup go through an open question about it ([#1055](https://github.com/lamngockhuong/termote/issues/1055)) ([8202eaa](https://github.com/lamngockhuong/termote/commit/8202eaa2561488df032c62b351653908167ab37b))
* **plan-limits:** ask the providers only for clients that show the limits ([#1056](https://github.com/lamngockhuong/termote/issues/1056)) ([5565ab4](https://github.com/lamngockhuong/termote/commit/5565ab488df4f2e11daf408519bc68d397787c80))
* **pwa:** align a chat message's time and keep its row from adding room ([#1031](https://github.com/lamngockhuong/termote/issues/1031)) ([1b024df](https://github.com/lamngockhuong/termote/commit/1b024dfa0e9cf6035c7d1f41a15efe021820ecab))
* **pwa:** copy a chat message on an iPhone and show its hover row on the message ([#1037](https://github.com/lamngockhuong/termote/issues/1037)) ([59d6ba2](https://github.com/lamngockhuong/termote/commit/59d6ba289e74bda0700f7f8251592bdf1ee956f6))
* **pwa:** fold a run's shown tail on the first tap ([#1032](https://github.com/lamngockhuong/termote/issues/1032)) ([c0de2cb](https://github.com/lamngockhuong/termote/commit/c0de2cb369588a9cd458f362fb764be3cedcfe10))
* **pwa:** give a modal's focus to its dialog on open, not its first button ([#1035](https://github.com/lamngockhuong/termote/issues/1035)) ([90b5c9f](https://github.com/lamngockhuong/termote/commit/90b5c9f1f191d066bd9d6ab9cd4ea265d4df5f5b))
* **pwa:** keep a file header's layout while the next file is read ([#1065](https://github.com/lamngockhuong/termote/issues/1065)) ([b447b27](https://github.com/lamngockhuong/termote/commit/b447b27ad409c35e900ae46c302695688f3ca49b))
* **pwa:** keep the app in place when a job's notification opens the Plan ([#1057](https://github.com/lamngockhuong/termote/issues/1057)) ([6036f1e](https://github.com/lamngockhuong/termote/commit/6036f1ed4152472398d147df2f68726030e3000c))
* **pwa:** keep the Chat view while an agent starts or quits ([#1092](https://github.com/lamngockhuong/termote/issues/1092)) ([c74f523](https://github.com/lamngockhuong/termote/commit/c74f52330a4b67208b017a5b24752d735b453571))
* **pwa:** keep the header popovers inside a phone, behind one status button ([#1064](https://github.com/lamngockhuong/termote/issues/1064)) ([e442af8](https://github.com/lamngockhuong/termote/commit/e442af88b2a908f0adbfeca9adb291741303fd5a))
* **pwa:** never say an agent is starting while it quits ([#1095](https://github.com/lamngockhuong/termote/issues/1095)) ([ec3f0d9](https://github.com/lamngockhuong/termote/commit/ec3f0d977e6b6d60c4beb393789b272344f89a78))
* **pwa:** open a driven Herdr stream at the size the terminal fits ([#1040](https://github.com/lamngockhuong/termote/issues/1040)) ([8f56ea0](https://github.com/lamngockhuong/termote/commit/8f56ea088524ba7686b74c986e78ec82e0af5d6d))
* **pwa:** put a narrow file header's buttons in a menu ([#1060](https://github.com/lamngockhuong/termote/issues/1060)) ([37c53b2](https://github.com/lamngockhuong/termote/commit/37c53b265ae3560ac518299e23bd5f6a9571d003))
* **pwa:** reopen the chat command list as the word changes, and offer it mid-message ([#1028](https://github.com/lamngockhuong/termote/issues/1028)) ([446ca11](https://github.com/lamngockhuong/termote/commit/446ca11981332f3e0b4bf6e48e17717486ccd241))
* **pwa:** stay in the Chat when a started agent asks to trust ([#1098](https://github.com/lamngockhuong/termote/issues/1098)) ([5eb3613](https://github.com/lamngockhuong/termote/commit/5eb3613c3ab964e514557d563580d50a881c5c64))
* separate page titles with a middle dot, not an em dash ([#1042](https://github.com/lamngockhuong/termote/issues/1042)) ([2a6bee8](https://github.com/lamngockhuong/termote/commit/2a6bee8c70471b6c16a25a1b8b08cbf734e66c05))
* **server:** let job finish read a slow worktree and name a git timeout ([#1053](https://github.com/lamngockhuong/termote/issues/1053)) ([0d3dcaf](https://github.com/lamngockhuong/termote/commit/0d3dcafdb3528c4f5749f8e125cb1a76f5121da3))
* **server:** read a two-line Powerlevel10k prompt as empty when finishing a job ([#1054](https://github.com/lamngockhuong/termote/issues/1054)) ([41fec8e](https://github.com/lamngockhuong/termote/commit/41fec8e806c2dcaeca95580060a5363435641a0d))
* **server:** send a slash command while Claude Code's command popup is open ([#1094](https://github.com/lamngockhuong/termote/issues/1094)) ([c683119](https://github.com/lamngockhuong/termote/commit/c6831196c57e9de1abec79befcf4ff7cba07ba29))
* **server:** show messages queued mid-turn in the Claude Code chat ([#1023](https://github.com/lamngockhuong/termote/issues/1023)) ([74a21df](https://github.com/lamngockhuong/termote/commit/74a21dfa79e381531f8ecd70894c44edf869fa02))
* **server:** take a message that quits the agent as submitted ([#1096](https://github.com/lamngockhuong/termote/issues/1096)) ([03d4384](https://github.com/lamngockhuong/termote/commit/03d438482de401ebaa18c739bd131b1432aadc5a))


### Performance Improvements

* **asks:** let the PWA read only the open questions ([#1061](https://github.com/lamngockhuong/termote/issues/1061)) ([7248853](https://github.com/lamngockhuong/termote/commit/7248853fdc4543dc223285ab1c2e696aff9d0bfb))

## [2.35.0](https://github.com/lamngockhuong/termote/compare/v2.34.0...v2.35.0) (2026-11-27)


### Features

* **pwa:** let a maximized side panel hide the sidebar and the tabs ([#1019](https://github.com/lamngockhuong/termote/issues/1019)) ([314c694](https://github.com/lamngockhuong/termote/commit/314c6949cbfbd9b9125359c17f6b36dca9945dac))
* **pwa:** open a file searched as name:line[:col], name:start-end or name:a,b there ([#1015](https://github.com/lamngockhuong/termote/issues/1015)) ([7b9a2a5](https://github.com/lamngockhuong/termote/commit/7b9a2a519216a0344701702303b51583e69c6594))
* **pwa:** open, change and save Excalidraw files in Files ([#1018](https://github.com/lamngockhuong/termote/issues/1018)) ([aa5ff87](https://github.com/lamngockhuong/termote/commit/aa5ff87c309bc871d27ef9c4cbc268acbb63fe7f))


### Bug Fixes

* **pwa:** give a new tab's terminal the keys on a desktop ([#1016](https://github.com/lamngockhuong/termote/issues/1016)) ([5930109](https://github.com/lamngockhuong/termote/commit/59301099c54959c44a6efdc263697dcca6af21b6))
* **pwa:** show the neighbouring tab when the tab on screen is closed ([#1017](https://github.com/lamngockhuong/termote/issues/1017)) ([95f6742](https://github.com/lamngockhuong/termote/commit/95f67427adf586d6173710232ca403ad17550b72))
* **server:** end a subagent when its meta file says it finished ([#1013](https://github.com/lamngockhuong/termote/issues/1013)) ([4db8630](https://github.com/lamngockhuong/termote/commit/4db86308fcbbce25e772a69a5451bf35893d3d6d))

## [2.34.0](https://github.com/lamngockhuong/termote/compare/v2.33.0...v2.34.0) (2026-11-25)


### Features

* **server:** let job finish remove .env files that are in the main checkout or the user confirms ([#1011](https://github.com/lamngockhuong/termote/issues/1011)) ([6750d91](https://github.com/lamngockhuong/termote/commit/6750d91423a91df62418ae22ba1f27a5a0e1c38a))


### Bug Fixes

* **pwa:** align a job's pull request row and size its open link like other small icons ([#1010](https://github.com/lamngockhuong/termote/issues/1010)) ([f753061](https://github.com/lamngockhuong/termote/commit/f7530616e72eee5c322d40f0ec0680fa509b3e3e))
* security hardening of orchestrator grants, container password, view-only reads and read bounds ([#1012](https://github.com/lamngockhuong/termote/issues/1012)) ([5538601](https://github.com/lamngockhuong/termote/commit/553860133289341799416018cba4f56bc3ae066b))
* **server:** let job finish remove a worktree whose HEAD is already on the remote ([#1009](https://github.com/lamngockhuong/termote/issues/1009)) ([1df7d6c](https://github.com/lamngockhuong/termote/commit/1df7d6c50e3a3d13ca134d35219d491353c0087c))
* **server:** uninstall removes the start prompts and the orchestrator skill, names the worktrees ([#1007](https://github.com/lamngockhuong/termote/issues/1007)) ([d70a78b](https://github.com/lamngockhuong/termote/commit/d70a78bd64a35aa8c2ffc0fdadf2cc739fbd79f8))

## [2.33.0](https://github.com/lamngockhuong/termote/compare/v2.32.0...v2.33.0) (2026-11-25)


### Features

* **agents:** finish a job by closing its tab and removing its worktree ([#970](https://github.com/lamngockhuong/termote/issues/970)) ([0b07db1](https://github.com/lamngockhuong/termote/commit/0b07db167e9914cff14ee1b2955904ad1dc2868b))
* **agents:** keep the orchestrator's questions for the user and answer them in the PWA ([#960](https://github.com/lamngockhuong/termote/issues/960)) ([be98fcf](https://github.com/lamngockhuong/termote/commit/be98fcfab0ac76892d9084ae13c8a56e4d3361ee))
* dismiss an orchestrator question from the PWA ([#982](https://github.com/lamngockhuong/termote/issues/982)) ([06eb75a](https://github.com/lamngockhuong/termote/commit/06eb75a81a11d5ada3cd57fc2357d2ed75ecf824))
* **jobs:** priority, dependencies and workspace for the job ledger ([#983](https://github.com/lamngockhuong/termote/issues/983)) ([26710b5](https://github.com/lamngockhuong/termote/commit/26710b54c30000780de434b30c25e0b85e950940))
* **machines:** show a machine's Plan tab and answer its orchestrator's questions ([#969](https://github.com/lamngockhuong/termote/issues/969)) ([fd62c3d](https://github.com/lamngockhuong/termote/commit/fd62c3d12e52cca0b5fb6b9fc3bdb692a86fd203))
* **pwa:** add an accent color shared by every style ([#959](https://github.com/lamngockhuong/termote/issues/959)) ([e2a6428](https://github.com/lamngockhuong/termote/commit/e2a64289321e40cdfa683e596da078fd2bf2d8f2))
* **pwa:** copy a job's id from its details to point an agent at it ([#978](https://github.com/lamngockhuong/termote/issues/978)) ([65b226b](https://github.com/lamngockhuong/termote/commit/65b226ba3f90dc8a3e83baa8c981c8025f7857c5))
* **pwa:** count waiting orchestrator questions on the overview button and list them in its chat ([#973](https://github.com/lamngockhuong/termote/issues/973)) ([41bd303](https://github.com/lamngockhuong/termote/commit/41bd303cbb8dfb517c5d13701dfa26f31e07b3a3))
* **pwa:** hide workspaces on this browser ([#997](https://github.com/lamngockhuong/termote/issues/997)) ([9b71086](https://github.com/lamngockhuong/termote/commit/9b71086b35fcf5cd20521f88ca3798372c582fcd))
* **pwa:** show how to install the orchestrator skill from the Plan tab ([#981](https://github.com/lamngockhuong/termote/issues/981)) ([88ae7b4](https://github.com/lamngockhuong/termote/commit/88ae7b4f05694dd3869f6f1a26ec3dd528ed73b3))
* **server:** hold dialog grants to an allowlist of programs and commands ([#1002](https://github.com/lamngockhuong/termote/issues/1002)) ([7f0869d](https://github.com/lamngockhuong/termote/commit/7f0869ddeedaa6a8bee51b99221edb9eba0c53a6))
* tell when finished jobs are removed and mark the ones close to it ([#984](https://github.com/lamngockhuong/termote/issues/984)) ([5283525](https://github.com/lamngockhuong/termote/commit/528352586347a43d2c16ea393cb8b4b8102c1f97))


### Bug Fixes

* **agents:** mark a turn read on a job in review too ([#968](https://github.com/lamngockhuong/termote/issues/968)) ([f1fe66a](https://github.com/lamngockhuong/termote/commit/f1fe66a6382a2171e4b56b16c639463ada01889c))
* **agents:** read the host of an SSH remote alias with ssh -G for job ci ([#995](https://github.com/lamngockhuong/termote/issues/995)) ([df85a4a](https://github.com/lamngockhuong/termote/commit/df85a4af797c037daecd80cefd1ea52d4798eb4b))
* **deps:** update astro monorepo ([#958](https://github.com/lamngockhuong/termote/issues/958)) ([c7b6194](https://github.com/lamngockhuong/termote/commit/c7b6194914d72fa5b48a6f8ab89eb5738b56f6ef))
* **deps:** update dependency @astrojs/starlight to v0.43.1 ([#785](https://github.com/lamngockhuong/termote/issues/785)) ([410115f](https://github.com/lamngockhuong/termote/commit/410115fe9de5130841c9c3b7b65a23b4cc74b289))
* **deps:** update dependency lucide-react to v1.77.0 ([#988](https://github.com/lamngockhuong/termote/issues/988)) ([f86edbc](https://github.com/lamngockhuong/termote/commit/f86edbccdd6b054bdba1e8516cdce341c6512654))
* **deps:** update dependency pdfjs-dist to v6.5.438 ([#989](https://github.com/lamngockhuong/termote/issues/989)) ([fa04bfe](https://github.com/lamngockhuong/termote/commit/fa04bfe79ed2e5f10c2c63b5fd46010dc90ade1b))
* **deps:** update dependency pele to v1.13.0 ([#990](https://github.com/lamngockhuong/termote/issues/990)) ([450acc4](https://github.com/lamngockhuong/termote/commit/450acc4ffd13b3df63fdbbc989ce102e4fad7d7c))
* **deps:** update dependency shiki to v4.6.0 ([#991](https://github.com/lamngockhuong/termote/issues/991)) ([ba07e95](https://github.com/lamngockhuong/termote/commit/ba07e95a84df412f2a4453056eec69efc9fe18d8))
* **deps:** update dependency starlight-versions to v0.10.2 ([#966](https://github.com/lamngockhuong/termote/issues/966)) ([5abf7cd](https://github.com/lamngockhuong/termote/commit/5abf7cd5eb5d4626c1f932b2f401053289c7da69))
* **deps:** update module golang.org/x/sys to v0.50.0 ([#992](https://github.com/lamngockhuong/termote/issues/992)) ([48d438e](https://github.com/lamngockhuong/termote/commit/48d438e2062593199c89889a1f801e3491abae64))
* **deps:** update module golang.org/x/text to v0.44.0 ([#993](https://github.com/lamngockhuong/termote/issues/993)) ([9f03ae6](https://github.com/lamngockhuong/termote/commit/9f03ae6ba40827a4cbc32062f316d890f94c0d38))
* **pwa:** fold the waiting questions in a chat and stop them scrolling the whole chat ([#975](https://github.com/lamngockhuong/termote/issues/975)) ([fa4701d](https://github.com/lamngockhuong/termote/commit/fa4701db45bb4dcefc424f9990d73f7b1da0625c))
* **pwa:** give selected accent text on the tint 4.5:1 in every style ([#1006](https://github.com/lamngockhuong/termote/issues/1006)) ([2b68a76](https://github.com/lamngockhuong/termote/commit/2b68a76e35a05fb6d6ee8e8ecd305d0f3297e2d6)), closes [#963](https://github.com/lamngockhuong/termote/issues/963)
* **pwa:** keep a job's details in view beside a long Plan list ([#974](https://github.com/lamngockhuong/termote/issues/974)) ([e9e026c](https://github.com/lamngockhuong/termote/commit/e9e026c8c931e8c648132e7ff328d2bcb98cf785))
* **pwa:** leave a gap between an accent dot and its selection ring ([#964](https://github.com/lamngockhuong/termote/issues/964)) ([bb5cece](https://github.com/lamngockhuong/termote/commit/bb5cece03ce78779ca30d67153b32db8efc05823))
* **pwa:** leave a hidden workspace's questions out of the overview ([#998](https://github.com/lamngockhuong/termote/issues/998)) ([4b4e47f](https://github.com/lamngockhuong/termote/commit/4b4e47ff6b8fc8e1262cbb744c80b8d3449dcbcd))
* **pwa:** make the newer Vietnamese strings read naturally ([#1000](https://github.com/lamngockhuong/termote/issues/1000)) ([6708ece](https://github.com/lamngockhuong/termote/commit/6708ece396ef33ba15db2f06486d3e8ba0ca03de))
* **pwa:** take only jobs with a server-made id and mark control characters in Copy ID ([#1003](https://github.com/lamngockhuong/termote/issues/1003)) ([555a44a](https://github.com/lamngockhuong/termote/commit/555a44a2ac5d3295fc9d3caf3e725fe2365d0359))
* **server:** compare worktree and hooks folders without case on macOS and Windows ([#1004](https://github.com/lamngockhuong/termote/issues/1004)) ([b6e5943](https://github.com/lamngockhuong/termote/commit/b6e5943d2dc7dcb113b7510b05576f85e05c9985))
* **server:** hold grant options to the table and drop tsc from its tools ([#1005](https://github.com/lamngockhuong/termote/issues/1005)) ([35a7174](https://github.com/lamngockhuong/termote/commit/35a717476c93a76dabcfdac709396fef7a8445be))
* **server:** tighten dialog grants and job finish; align security invariants ([#999](https://github.com/lamngockhuong/termote/issues/999)) ([64214a6](https://github.com/lamngockhuong/termote/commit/64214a64a3a4a9801ac02ea46022cf0967525207))
* show jobs whose agent waits on a dialog under Waiting for you ([#961](https://github.com/lamngockhuong/termote/issues/961)) ([7302887](https://github.com/lamngockhuong/termote/commit/730288758d86aa3946f1f0a8bc418d32795c58ba))

## [2.32.0](https://github.com/lamngockhuong/termote/compare/v2.31.0...v2.32.0) (2026-11-24)


### Features

* **cli:** agents wait --mine waits on every unfinished job made from this pane ([#941](https://github.com/lamngockhuong/termote/issues/941)) ([fdb0104](https://github.com/lamngockhuong/termote/commit/fdb01044a3d37d38b018b707bc8ac4aa081bc17c))
* **cli:** wait on every unfinished job made from this pane with agents wait --mine ([fdb0104](https://github.com/lamngockhuong/termote/commit/fdb01044a3d37d38b018b707bc8ac4aa081bc17c))
* job ledger for the orchestrator, Plan section, dialog grants ([#925](https://github.com/lamngockhuong/termote/issues/925)) ([5a16e69](https://github.com/lamngockhuong/termote/commit/5a16e69203692a34906c2d7e90786c503608fa5d))
* orchestrator that coordinates the agents in other panes ([#912](https://github.com/lamngockhuong/termote/issues/912)) ([3a3c73d](https://github.com/lamngockhuong/termote/commit/3a3c73d31453b724c29c2f6ccee370d178a0254b))
* orchestrator waits on several agents, stops one, reviews its diff, starts it in a worktree ([#916](https://github.com/lamngockhuong/termote/issues/916)) ([c792d66](https://github.com/lamngockhuong/termote/commit/c792d66725b31b35de8b06bd21dc1bb586ab274f))
* pull requests and CI of the orchestrator's jobs, failed checks sent to the agent ([#944](https://github.com/lamngockhuong/termote/issues/944)) ([df6d56e](https://github.com/lamngockhuong/termote/commit/df6d56eee0d28d71536b6340cf66dcb9a3e44ae3))
* **pwa:** agent overview in Agents and Plan tabs, card figures, job details ([#932](https://github.com/lamngockhuong/termote/issues/932)) ([81aa66d](https://github.com/lamngockhuong/termote/commit/81aa66d5a1141f3c3ed64dc5e78dc4701a771510))
* **pwa:** quote text selected in the Chat into the composer ([#923](https://github.com/lamngockhuong/termote/issues/923)) ([dbbd82a](https://github.com/lamngockhuong/termote/commit/dbbd82a4ce2d920ab796da61f85738d8bfb21594))
* **pwa:** send one message to several agents from the overview ([#914](https://github.com/lamngockhuong/termote/issues/914)) ([3d176b3](https://github.com/lamngockhuong/termote/commit/3d176b3489b37d64d27114ee2b85c0e0ac5a0c2b))
* read a Claude Code subagent's conversation from its row ([#926](https://github.com/lamngockhuong/termote/issues/926)) ([77cc227](https://github.com/lamngockhuong/termote/commit/77cc2275a9d6882ef4a0f086b239f1c519e04d8e))
* remove finished jobs from the CLI; the socket removes finished jobs only ([#940](https://github.com/lamngockhuong/termote/issues/940)) ([edd0c13](https://github.com/lamngockhuong/termote/commit/edd0c1320cea730b9d447a84b61833e36966720a))
* **server:** hand an agent its first message as it starts ([#913](https://github.com/lamngockhuong/termote/issues/913)) ([a4b7a8f](https://github.com/lamngockhuong/termote/commit/a4b7a8f174d333ddbbe06d65659997e7e2df8362))
* **server:** start an agent from the Chat view on tmux, Zellij and hc ([#911](https://github.com/lamngockhuong/termote/issues/911)) ([37f1c12](https://github.com/lamngockhuong/termote/commit/37f1c121ba4f9d3555c6c68c8d06ca7ffbfc4202))


### Bug Fixes

* agents wait follows a moved tab, start refuses a Windows prompt first, one Stop toast ([#917](https://github.com/lamngockhuong/termote/issues/917)) ([e196ad0](https://github.com/lamngockhuong/termote/commit/e196ad040636346b332c2a08d841293815a96701))
* job ledger follow-ups (wait --job idle, moved jobs, branch clash, usage, own pane) ([#927](https://github.com/lamngockhuong/termote/issues/927)) ([8fbcf45](https://github.com/lamngockhuong/termote/commit/8fbcf45bbd6ea8762cbc30df4cf4de3e710711c8))
* mark a turn that ends with a question; skills status gives the skill's SHA-256 ([#933](https://github.com/lamngockhuong/termote/issues/933)) ([ff197ad](https://github.com/lamngockhuong/termote/commit/ff197adc99c236bb20e5b95ec4d1c2d3adbde869))
* orchestrator waits per pane, stop only stops a running turn ([#922](https://github.com/lamngockhuong/termote/issues/922)) ([f4312c1](https://github.com/lamngockhuong/termote/commit/f4312c19a166b321579e28099f691cfc05920a62))
* **pwa:** border the active tab, and no focus ring on a renamed tab ([#952](https://github.com/lamngockhuong/termote/issues/952)) ([b621801](https://github.com/lamngockhuong/termote/commit/b6218015dc18bd8c52c396d7b3e67f6bc51fb0a8))
* **pwa:** keep a job's status line clear of the sheet header on a phone ([#936](https://github.com/lamngockhuong/termote/issues/936)) ([c4b5dc5](https://github.com/lamngockhuong/termote/commit/c4b5dc51b03eac517b16a690406978e8499da7e8))
* **pwa:** keep the queue's card on a dialog's next tab and after the last wait ([#947](https://github.com/lamngockhuong/termote/issues/947)) ([d0b6e49](https://github.com/lamngockhuong/termote/commit/d0b6e49550e48adb3c927b45d1c3cf4bac7219ca)), closes [#935](https://github.com/lamngockhuong/termote/issues/935)
* **pwa:** keep the wifi icon whole while a stream opens ([#908](https://github.com/lamngockhuong/termote/issues/908)) ([6353783](https://github.com/lamngockhuong/termote/commit/63537837aacc7ca426daa8c783b091f41b7b8bbb))
* **pwa:** list the agents used last first, blocked ones by longest wait ([#929](https://github.com/lamngockhuong/termote/issues/929)) ([ce9edc1](https://github.com/lamngockhuong/termote/commit/ce9edc150aa298e9d7c32f8e28c8f8c92db9c8d3))
* **pwa:** show the plan's empty state as a panel with an icon and a hint ([#951](https://github.com/lamngockhuong/termote/issues/951)) ([f6b3825](https://github.com/lamngockhuong/termote/commit/f6b3825a3860e71e511d6763118fcbe77feeda9e))
* **pwa:** stop the Herdr terminal view scrolling into a stale screen; Unicode 11 widths ([#946](https://github.com/lamngockhuong/termote/issues/946)) ([3a44424](https://github.com/lamngockhuong/termote/commit/3a444244824ad6630910c1e478718c01d6f602af))
* read the line that ends a Claude Code turn over blank rows ([#930](https://github.com/lamngockhuong/termote/issues/930)) ([25e7f1c](https://github.com/lamngockhuong/termote/commit/25e7f1c385b3af4cac2741f8444085308b49c721))
* **server:** agents diff prints status labels without control characters ([#920](https://github.com/lamngockhuong/termote/issues/920)) ([951fce4](https://github.com/lamngockhuong/termote/commit/951fce495d1131e5fd69c20dd8d03bf21c823f18))
* **server:** agents start --worktree names what stays on every failure ([#918](https://github.com/lamngockhuong/termote/issues/918)) ([5026d90](https://github.com/lamngockhuong/termote/commit/5026d90e36021b1f14147b6a9cb2f6d0c585448b))
* **server:** agents wait reports the next question of a dialog as a dialog ([#921](https://github.com/lamngockhuong/termote/issues/921)) ([a4b051f](https://github.com/lamngockhuong/termote/commit/a4b051f57c4029e7b07c8fe91987badd110ff6fb))
* **server:** close the remaining low-severity delegation, ledger and audit gaps ([#949](https://github.com/lamngockhuong/termote/issues/949)) ([afc34a7](https://github.com/lamngockhuong/termote/commit/afc34a7a85859e6f13947712216507bfaae2faa6))
* **server:** hold delegated commands to their grant's options and log every sent answer ([#942](https://github.com/lamngockhuong/termote/issues/942)) ([acd1995](https://github.com/lamngockhuong/termote/commit/acd19950670efae3480e2cfa6a82a6ffb07aa6ef))
* **server:** let the binary the service runs answer machine whereami ([#910](https://github.com/lamngockhuong/termote/issues/910)) ([2b1c7f4](https://github.com/lamngockhuong/termote/commit/2b1c7f4992a59a666a1e83387d6702a7784dd580))
* **server:** no C-c into a new tab when termote agents start starts an agent ([#915](https://github.com/lamngockhuong/termote/issues/915)) ([2e395ae](https://github.com/lamngockhuong/termote/commit/2e395aec7ecf28695347b402086cde9f0db1ce7b))
* **server:** read background work off Claude Code's mode row ([#945](https://github.com/lamngockhuong/termote/issues/945)) ([b7b0356](https://github.com/lamngockhuong/termote/commit/b7b0356a45aa298d26fcf94c642dc5730ef9e140))
* **server:** refuse container engines and cargo commands beyond build and test in dialog grants ([#953](https://github.com/lamngockhuong/termote/issues/953)) ([22bf101](https://github.com/lamngockhuong/termote/commit/22bf101b5510dc9f2e5adf71829cd939cebe6d6d))
* **server:** refuse edits of files git hooks run, more configs, and gawk, mawk, gmake ([#950](https://github.com/lamngockhuong/termote/issues/950)) ([b2f00d5](https://github.com/lamngockhuong/termote/commit/b2f00d57e0477e3f3ce02c81c3a635cab7d222d7))
* **server:** tighten dialog grants and take only a branch as a branch diff's base ([#948](https://github.com/lamngockhuong/termote/issues/948)) ([b61dfad](https://github.com/lamngockhuong/termote/commit/b61dfadd37f1056e2330528641063f2c526b018e))
* wait keeps waiting on a pane whose ended turn left background work ([#928](https://github.com/lamngockhuong/termote/issues/928)) ([83cd55c](https://github.com/lamngockhuong/termote/commit/83cd55c43560680feb6cfaa1408735b613835f64))

## [2.31.0](https://github.com/lamngockhuong/termote/compare/v2.30.0...v2.31.0) (2026-11-21)


### Features

* **pwa:** add a tab without typing a name ([#900](https://github.com/lamngockhuong/termote/issues/900)) ([db33df2](https://github.com/lamngockhuong/termote/commit/db33df28599e60bf6c183198b1e03628d4e7409f))
* **pwa:** close a bottom sheet by pulling it down ([#907](https://github.com/lamngockhuong/termote/issues/907)) ([6673395](https://github.com/lamngockhuong/termote/commit/6673395b22fcfa4f4eb56e5a39075094fad53221))
* **pwa:** run the termote update in a new tab from Settings ([#903](https://github.com/lamngockhuong/termote/issues/903)) ([319a363](https://github.com/lamngockhuong/termote/commit/319a3636b01d2b623b73cfdbae219fc22e1ab6b0))


### Bug Fixes

* **pwa:** draw resize handles as a thin line ([#902](https://github.com/lamngockhuong/termote/issues/902)) ([8ac009b](https://github.com/lamngockhuong/termote/commit/8ac009ba0762c5a87c42aedb9b860910cdf94847))
* **pwa:** keep the Chat view's place across tabs and views ([#904](https://github.com/lamngockhuong/termote/issues/904)) ([bd8bbc1](https://github.com/lamngockhuong/termote/commit/bd8bbc10c9140ea291d1983c27fc24d143921a1d))
* **pwa:** make the Vietnamese wording read naturally ([#906](https://github.com/lamngockhuong/termote/issues/906)) ([737fd26](https://github.com/lamngockhuong/termote/commit/737fd26ce064dfdcc2c18505aa5b8646e3820c66))

## [2.30.0](https://github.com/lamngockhuong/termote/compare/v2.29.1...v2.30.0) (2026-11-20)


### Features

* **chat:** link the Artifact a call published on its card ([#892](https://github.com/lamngockhuong/termote/issues/892)) ([3610b2b](https://github.com/lamngockhuong/termote/commit/3610b2ba19f2c3a58ef6a49e57e7f28be2c19d30))


### Bug Fixes

* drop a charset designation whole when reading an agent's screen ([#891](https://github.com/lamngockhuong/termote/issues/891)) ([0c8402e](https://github.com/lamngockhuong/termote/commit/0c8402e25bef7c5866a31f65949bc6ebe948420f))
* **hooks:** skip the hooks on a branch that changes any workspace manifest or the lockfile ([#886](https://github.com/lamngockhuong/termote/issues/886)) ([5ca3174](https://github.com/lamngockhuong/termote/commit/5ca31742b0b4e70dbb130e57f46cccdf8fa2a7c9))
* keep a cut write dialog's file name from view-only devices and trust only remote-tracking refs in the hooks ([#889](https://github.com/lamngockhuong/termote/issues/889)) ([e96b6d4](https://github.com/lamngockhuong/termote/commit/e96b6d460ca7f23b101e6fc34a048c23d296d466))
* keep a dialog's command and file content from view-only devices ([#888](https://github.com/lamngockhuong/termote/issues/888)) ([b1e811a](https://github.com/lamngockhuong/termote/commit/b1e811a84afae9edf54b57fba9318f703000db34))
* name a new hc tab once herdr-app takes it into its layout ([#896](https://github.com/lamngockhuong/termote/issues/896)) ([b999125](https://github.com/lamngockhuong/termote/commit/b99912529716078329f01b0eb29f6edf619eb31a))
* read a command's argument hint as not typed, so images after a bare command send ([#893](https://github.com/lamngockhuong/termote/issues/893)) ([5f10557](https://github.com/lamngockhuong/termote/commit/5f1055709f02ef4fb9c0006fbb0e62cc6b1d7f96))
* refuse an hc connection when no core answers after hello, and try every device cookie copy ([#890](https://github.com/lamngockhuong/termote/issues/890)) ([11fc36a](https://github.com/lamngockhuong/termote/commit/11fc36abcd8f8e818f9f41caec9d40ef0cbb8b14))
* **security:** close seven gaps from a whole-repo review ([5169569](https://github.com/lamngockhuong/termote/commit/5169569f583f2321ee01230dc7f9ce13bf668af4))
* **security:** close seven gaps from a whole-repo review ([#897](https://github.com/lamngockhuong/termote/issues/897)) ([5169569](https://github.com/lamngockhuong/termote/commit/5169569f583f2321ee01230dc7f9ce13bf668af4))

## [2.29.1](https://github.com/lamngockhuong/termote/compare/v2.29.0...v2.29.1) (2026-11-18)


### Bug Fixes

* keep SVG images off blob: URLs and the last Files slots from view-only devices ([#883](https://github.com/lamngockhuong/termote/issues/883)) ([7518862](https://github.com/lamngockhuong/termote/commit/7518862e2b8c81fea9bf527f4c590eab8389eb2f))
* refuse a herdr-core socket another user serves ([#885](https://github.com/lamngockhuong/termote/issues/885)) ([5bb83cf](https://github.com/lamngockhuong/termote/commit/5bb83cfdbf87882111e371a14b99673cf22ac81d))
* **server:** refuse a herdr-core socket another user serves ([5bb83cf](https://github.com/lamngockhuong/termote/commit/5bb83cfdbf87882111e371a14b99673cf22ac81d))

## [2.29.0](https://github.com/lamngockhuong/termote/compare/v2.28.0...v2.29.0) (2026-11-18)


### Features

* expand, full screen, resize, hide columns and clamp tall cells in Markdown tables ([#876](https://github.com/lamngockhuong/termote/issues/876)) ([b5dbf43](https://github.com/lamngockhuong/termote/commit/b5dbf4315b646a491966f8192478e626ba086141))
* open a machine in a new window from its sidebar menu ([#874](https://github.com/lamngockhuong/termote/issues/874)) ([b493a8b](https://github.com/lamngockhuong/termote/commit/b493a8b4820023bfc37065260926f1150b8ecac9))
* show line breaks, lists and disclosures in Markdown table cells ([#877](https://github.com/lamngockhuong/termote/issues/877)) ([6f9faf4](https://github.com/lamngockhuong/termote/commit/6f9faf47ab4f338ae70d5d3f303367d65c035433))


### Bug Fixes

* close eleven Low findings of the 12a9c92 security review ([#882](https://github.com/lamngockhuong/termote/issues/882)) ([ec7b525](https://github.com/lamngockhuong/termote/commit/ec7b525f3d5803a311134c21ba1be27c07526b55))
* forget Markdown table set-ups at sign-out and after 14 days ([#879](https://github.com/lamngockhuong/termote/issues/879)) ([12a9c92](https://github.com/lamngockhuong/termote/commit/12a9c9239f2c760f334526f77463e25661620305))
* refuse unchecked unpinned installs and patch vulnerable dependencies ([#880](https://github.com/lamngockhuong/termote/issues/880)) ([0d0357d](https://github.com/lamngockhuong/termote/commit/0d0357de20dd803af0b8a9c42e91a4f41359bdae))

## [2.28.0](https://github.com/lamngockhuong/termote/compare/v2.27.0...v2.28.0) (2026-11-17)


### Features

* browser-like tab groups in the tab bar in place of FatherTabs ([#866](https://github.com/lamngockhuong/termote/issues/866)) ([d9fe0bc](https://github.com/lamngockhuong/termote/commit/d9fe0bc82c76e93b63bea79118356ba5d85ff1bc))
* group a workspace's tabs under FatherTabs ([#863](https://github.com/lamngockhuong/termote/issues/863)) ([604427b](https://github.com/lamngockhuong/termote/commit/604427b5b1f45437199e7f5abd3f0b5155c89409))
* open a file the agent named outside the pane's folder, read only in Files ([#864](https://github.com/lamngockhuong/termote/issues/864)) ([e01ab35](https://github.com/lamngockhuong/termote/commit/e01ab35f79f5ea6989abc895954329a57f3a0a85))
* style the tab bar like a browser's ([#867](https://github.com/lamngockhuong/termote/issues/867)) ([eac9ca3](https://github.com/lamngockhuong/termote/commit/eac9ca301229c5499d21235f074410d409cd9894))


### Bug Fixes

* check the worktrees link on Windows and try every session cookie ([#873](https://github.com/lamngockhuong/termote/issues/873)) ([a2e05d3](https://github.com/lamngockhuong/termote/commit/a2e05d306697711a7f5a74209d5b7ab38ea5758c))
* close the LAN peer check, OpenCode view-only Chat and Windows repository check gaps of the last security reviews ([#868](https://github.com/lamngockhuong/termote/issues/868)) ([ad29195](https://github.com/lamngockhuong/termote/commit/ad291954054e153a846d840b295dbf5eca40e13b))
* keep the --allow-host command out of the host refusal page ([#869](https://github.com/lamngockhuong/termote/issues/869)) ([737194c](https://github.com/lamngockhuong/termote/commit/737194cb3a459831d94d5f7edd8831856b7d7979))

## [2.27.0](https://github.com/lamngockhuong/termote/compare/v2.26.4...v2.27.0) (2026-11-16)


### Features

* draw the terminal with WebGL2 and reconnect streams faster ([#815](https://github.com/lamngockhuong/termote/issues/815)) ([b1f80fb](https://github.com/lamngockhuong/termote/commit/b1f80fbe7eac7dfe1f8d8cda6c3c353590694e69))
* fork a running Codex session from the session history ([#840](https://github.com/lamngockhuong/termote/issues/840)) ([de17eda](https://github.com/lamngockhuong/termote/commit/de17eda457f0b1b1644a13c27cdc4d9da064fbc5))
* list a pane's past Claude Code and Codex sessions and resume one ([#828](https://github.com/lamngockhuong/termote/issues/828)) ([5e8fa42](https://github.com/lamngockhuong/termote/commit/5e8fa42e462cf9f31b6fca5c0adf82cb704cbe89))
* list the files an OpenCode session changed ([#851](https://github.com/lamngockhuong/termote/issues/851)) ([4f76ae4](https://github.com/lamngockhuong/termote/commit/4f76ae41f9048f74bf12528377b23ec80768abbc))
* list, read, resume, fork and start OpenCode sessions ([#847](https://github.com/lamngockhuong/termote/issues/847)) ([ffda29c](https://github.com/lamngockhuong/termote/commit/ffda29c5dc0345cd0627858c3e73a12faea2a902))
* manage git worktrees on Windows with psmux and herdr-core ([#819](https://github.com/lamngockhuong/termote/issues/819)) ([c3b44f4](https://github.com/lamngockhuong/termote/commit/c3b44f4c0f5bce4b280c77a3a128ba7761ffb63d))
* run / commands and @ skills in an OpenCode pane ([#846](https://github.com/lamngockhuong/termote/issues/846)) ([03dfb49](https://github.com/lamngockhuong/termote/commit/03dfb49c5311a17de11bd28fa4574aff481bf0ea))
* send messages and answer permissions and forms in an OpenCode pane ([#843](https://github.com/lamngockhuong/termote/issues/843)) ([4e6db53](https://github.com/lamngockhuong/termote/commit/4e6db537bf7dd82b16e1a36fcfd6a7328815d874))
* show agent session tokens and estimated cost ([#833](https://github.com/lamngockhuong/termote/issues/833)) ([76c6897](https://github.com/lamngockhuong/termote/commit/76c689748444e70b1014ffb447d2d1f0fb7921be))
* show an OpenCode pane's status and a read-only Chat view ([#838](https://github.com/lamngockhuong/termote/issues/838)) ([2e45ec5](https://github.com/lamngockhuong/termote/commit/2e45ec59cfebf9825771e7f319fdca320471d310))
* show images pasted into Claude Code again from the Chat view ([#823](https://github.com/lamngockhuong/termote/issues/823)) ([f32b3e0](https://github.com/lamngockhuong/termote/commit/f32b3e0b1b6b0613c2c9f450558ebe3ae8a20ae0))
* show images pasted into Codex again from the Chat view ([#822](https://github.com/lamngockhuong/termote/issues/822)) ([dc8ecdb](https://github.com/lamngockhuong/termote/commit/dc8ecdb61fc4aa525269581153ff8b46bbf6e064))
* show images pasted into Codex again from the Chat view ([#830](https://github.com/lamngockhuong/termote/issues/830)) ([dc8ecdb](https://github.com/lamngockhuong/termote/commit/dc8ecdb61fc4aa525269581153ff8b46bbf6e064))
* show OpenCode subagents, pasted images and context use ([#849](https://github.com/lamngockhuong/termote/issues/849)) ([e40014f](https://github.com/lamngockhuong/termote/commit/e40014f8f5078a74543cb65d213aa8ba5a6517b9))
* show the files an agent session changed in Changes and the session history ([#839](https://github.com/lamngockhuong/termote/issues/839)) ([215d098](https://github.com/lamngockhuong/termote/commit/215d0984041839a7ee0b148435fae1e8787b042b))
* show the owl beside the name in the interactive menu ([#844](https://github.com/lamngockhuong/termote/issues/844)) ([c7806d5](https://github.com/lamngockhuong/termote/commit/c7806d5ee45ac81227031b725704969ff0eaa70e))
* show tokens and cost of OpenCode sessions ([#850](https://github.com/lamngockhuong/termote/issues/850)) ([b54b97f](https://github.com/lamngockhuong/termote/commit/b54b97f14e91580d75be11e16e0ab74266e48223))


### Bug Fixes

* close small gaps in OpenCode reads, session history, the repository check and the Herdr socket ([#858](https://github.com/lamngockhuong/termote/issues/858)) ([e41b17a](https://github.com/lamngockhuong/termote/commit/e41b17a28bcac2607d55863e56f983afb33b257f))
* close the image slot, repository check and view-only Chat gaps left by the last security review ([#848](https://github.com/lamngockhuong/termote/issues/848)) ([684e516](https://github.com/lamngockhuong/termote/commit/684e51625461066789531215fea19da96f6938cf))
* close the ways a repository still names a network share past the Windows repository check ([#835](https://github.com/lamngockhuong/termote/issues/835)) ([df318da](https://github.com/lamngockhuong/termote/commit/df318da3241121d575fdd73cc94eddd7237c41b4))
* find a herdr-core listening on the socket set in its config.toml ([#842](https://github.com/lamngockhuong/termote/issues/842)) ([5f75b9d](https://github.com/lamngockhuong/termote/commit/5f75b9db8fae2c64c5014fbcc9cc8faa685af1be))
* find a running herdr-core on Windows when core.lock is locked ([#841](https://github.com/lamngockhuong/termote/issues/841)) ([87c3dea](https://github.com/lamngockhuong/termote/commit/87c3deae0b6dd51579035f15b31b2ea151724061))
* harden the view-only Chat and commit diff, the psmux pane list and repositories naming a FIFO ([#826](https://github.com/lamngockhuong/termote/issues/826)) ([a767a58](https://github.com/lamngockhuong/termote/commit/a767a58ff838b0597325fe404ae7785d40a1d244))
* harden transcript views, release dispatch, Windows links and session limits ([#818](https://github.com/lamngockhuong/termote/issues/818)) ([4075775](https://github.com/lamngockhuong/termote/commit/4075775f539d3820b192d701de7094ecd32b459b))
* harden view-only transcripts, Windows repository config reads and psmux pane parsing ([#824](https://github.com/lamngockhuong/termote/issues/824)) ([18dfa18](https://github.com/lamngockhuong/termote/commit/18dfa1875b27a00dbba040207fc83090154f7350))
* harden Windows repository lookups, the psmux port check, the malware scan and hand-started website deploys ([#821](https://github.com/lamngockhuong/termote/issues/821)) ([9c422f8](https://github.com/lamngockhuong/termote/commit/9c422f821aa491019487c3f5a2105aefb5bd1714))
* keep the bottom padding of the session history and prompt card action bars ([#829](https://github.com/lamngockhuong/termote/issues/829)) ([320e3b4](https://github.com/lamngockhuong/termote/commit/320e3b48fc03febd1afb0ed5c4d2c25acd579bc4))
* number Chat image chips and keep a slash command's images in place ([#837](https://github.com/lamngockhuong/termote/issues/837)) ([d6dc1d1](https://github.com/lamngockhuong/termote/commit/d6dc1d13668607e86f122e2438b220a97cf41408))
* offer and drop the Chat view as soon as an agent starts or ends ([#825](https://github.com/lamngockhuong/termote/issues/825)) ([8b7169f](https://github.com/lamngockhuong/termote/commit/8b7169f7e813d9c4ffc47a44ac3648955ed79e14))
* OpenCode follow-ups: restarted service, large messages, a11y, model in History, Vietnamese docs ([#853](https://github.com/lamngockhuong/termote/issues/853)) ([9fce543](https://github.com/lamngockhuong/termote/commit/9fce5430f79067e842b2aa65d3ca64f50d39d5bb))
* resume and fork sessions in a Windows PowerShell 5.1 pane ([#855](https://github.com/lamngockhuong/termote/issues/855)) ([993188c](https://github.com/lamngockhuong/termote/commit/993188c2818bbd96847ccdb89567a263f2975730))
* show a view-only client only that the context was compacted ([#827](https://github.com/lamngockhuong/termote/issues/827)) ([fc088f3](https://github.com/lamngockhuong/termote/commit/fc088f303f64b94b82a087966f58d691faf79fdf))
* show the Chat view of a Codex resumed in a Herdr pane ([#834](https://github.com/lamngockhuong/termote/issues/834)) ([84e5e36](https://github.com/lamngockhuong/termote/commit/84e5e36bcd44f9f7ac02896414711e91750034b2))
* show the right conversation in the Chat view after an agent switch or a fork ([#836](https://github.com/lamngockhuong/termote/issues/836)) ([2ee3997](https://github.com/lamngockhuong/termote/commit/2ee39973d427402c86732683d56385727540c9ca))
* show what a Claude Code turn left running when a recap sits under it ([#845](https://github.com/lamngockhuong/termote/issues/845)) ([23f0b4f](https://github.com/lamngockhuong/termote/commit/23f0b4f8779621078f4533a87fe345050f61c770))

## [2.26.4](https://github.com/lamngockhuong/termote/compare/v2.26.3...v2.26.4) (2026-11-13)


### Bug Fixes

* check links in a subfolder before Open in Windows shows a folder ([#813](https://github.com/lamngockhuong/termote/issues/813)) ([dfb0d1b](https://github.com/lamngockhuong/termote/commit/dfb0d1bb404260c7b10faf4b9053ffa631862ef8))
* **files:** check links in a subfolder before Open in Windows shows a folder ([dfb0d1b](https://github.com/lamngockhuong/termote/commit/dfb0d1bb404260c7b10faf4b9053ffa631862ef8))
* read the Claude Code config dir of the Herdr pane's own process ([#810](https://github.com/lamngockhuong/termote/issues/810)) ([d276eec](https://github.com/lamngockhuong/termote/commit/d276eec52bcf22c9895e6cc45302f37ea534b200)), closes [#796](https://github.com/lamngockhuong/termote/issues/796)
* **website:** serve llms-full.txt and llms-small.txt from the tag ([#814](https://github.com/lamngockhuong/termote/issues/814)) ([dfb15d9](https://github.com/lamngockhuong/termote/commit/dfb15d9efc6544292641dd3b8e7873d9e1e100c5))

## [2.26.3](https://github.com/lamngockhuong/termote/compare/v2.26.2...v2.26.3) (2026-11-13)


### Bug Fixes

* end subagents the user stops in Claude Code as stopped ([#803](https://github.com/lamngockhuong/termote/issues/803)) ([c9b9ab2](https://github.com/lamngockhuong/termote/commit/c9b9ab28c9d98cc31f4f37faf058b9ccce216393))
* harden Open in Windows, the website's install check and the Go toolchain ([#807](https://github.com/lamngockhuong/termote/issues/807)) ([3e7d0dd](https://github.com/lamngockhuong/termote/commit/3e7d0ddf77482651e0f06455a44744e82a9176b8))
* name the path itself in the symbolic link refusal ([#809](https://github.com/lamngockhuong/termote/issues/809)) ([06e3049](https://github.com/lamngockhuong/termote/commit/06e30490564fe6768e2850ef6543de3f5deb4689))
* read the open file again on Refresh in Files ([#808](https://github.com/lamngockhuong/termote/issues/808)) ([60db48d](https://github.com/lamngockhuong/termote/commit/60db48d34d249e0a089436e4c92959a43f1949e9))
* say which key selects when a pane takes the mouse with Copy on select ([#806](https://github.com/lamngockhuong/termote/issues/806)) ([36a95b9](https://github.com/lamngockhuong/termote/commit/36a95b94aa2f9e1ef384256cf66e4fa025b3d188)), closes [#801](https://github.com/lamngockhuong/termote/issues/801)
* scroll a fullscreen agent on the hc backend with wheel reports ([#805](https://github.com/lamngockhuong/termote/issues/805)) ([5c71142](https://github.com/lamngockhuong/termote/commit/5c71142b213cc0971ad44a7e9f9603bb3539124f))

## [2.26.2](https://github.com/lamngockhuong/termote/compare/v2.26.1...v2.26.2) (2026-11-13)


### Bug Fixes

* harden machine answers, Open in Windows, the release workflow and the website's install commands ([#799](https://github.com/lamngockhuong/termote/issues/799)) ([fa88ee6](https://github.com/lamngockhuong/termote/commit/fa88ee684dcb5937b46a6eafa0e428726a384770))
* harden Open in Windows and the website's install check ([#802](https://github.com/lamngockhuong/termote/issues/802)) ([b77e2f9](https://github.com/lamngockhuong/termote/commit/b77e2f934502bc4f2d92b17c12456d6b08605699))

## [2.26.1](https://github.com/lamngockhuong/termote/compare/v2.26.0...v2.26.1) (2026-11-10)


### Bug Fixes

* harden worktree checkout, Open in Windows, the website installers, machine answers and Places ([#792](https://github.com/lamngockhuong/termote/issues/792)) ([052c280](https://github.com/lamngockhuong/termote/commit/052c2802c64f0410442ea9f27dd32dbd705550de))
* harden worktree filters, Open in Windows, machine answers and the release artifacts ([#797](https://github.com/lamngockhuong/termote/issues/797)) ([255d24d](https://github.com/lamngockhuong/termote/commit/255d24df9996a4a5fc8c2e4014a288e0458b28f5))
* **server:** follow CLAUDE_CONFIG_DIR and CODEX_HOME set in a Windows pane ([#795](https://github.com/lamngockhuong/termote/issues/795)) ([cdcbb3e](https://github.com/lamngockhuong/termote/commit/cdcbb3e8deb2c1a1eb2f05472fd060a8cdd5733b)), closes [#791](https://github.com/lamngockhuong/termote/issues/791)

## [2.26.0](https://github.com/lamngockhuong/termote/compare/v2.25.1...v2.26.0) (2026-11-10)


### Features

* copy a file's Windows path and open it in Windows under WSL ([#783](https://github.com/lamngockhuong/termote/issues/783)) ([1e1dc66](https://github.com/lamngockhuong/termote/commit/1e1dc6669e2b56680a5af99e5ff3bbb6d539d5b0))
* let an agent propose PWA settings, and export and import them ([#782](https://github.com/lamngockhuong/termote/issues/782)) ([779acbb](https://github.com/lamngockhuong/termote/commit/779acbb2ebedec31916c3d0f1eb2d0b8512de0d3))


### Bug Fixes

* **deps:** update astro monorepo ([#551](https://github.com/lamngockhuong/termote/issues/551)) ([e964fb3](https://github.com/lamngockhuong/termote/commit/e964fb3adbab497bbbaec970c64f3cff3ad23029))
* keep a dialog card answerable while Claude Code counts down to block it ([#788](https://github.com/lamngockhuong/termote/issues/788)) ([8f88567](https://github.com/lamngockhuong/termote/commit/8f885673ef6d7ebe23bcfc8323cd3304045d541f))
* **pwa:** keep a machine row in the sidebar as tall as This machine ([#777](https://github.com/lamngockhuong/termote/issues/777)) ([7350cf8](https://github.com/lamngockhuong/termote/commit/7350cf851a83cdc69e76e22cd7c20b39e5a5ea46))
* **pwa:** keep the Files tree scrolled as it was left when back from a file ([#784](https://github.com/lamngockhuong/termote/issues/784)) ([4fd79df](https://github.com/lamngockhuong/termote/commit/4fd79df9e50c94b83984b383d21ffeb6dfa563da))
* **pwa:** sign-in for a chunk refused after a revoke, and grid focus on key moves ([#781](https://github.com/lamngockhuong/termote/issues/781)) ([7fb8258](https://github.com/lamngockhuong/termote/commit/7fb8258ff3a42d898e3c9e1ddf406a8ab91c8259))
* refuse paths Windows reads differently and confirm before running programs in Open in Windows ([#787](https://github.com/lamngockhuong/termote/issues/787)) ([a61519b](https://github.com/lamngockhuong/termote/commit/a61519b360f001d6af4816993dcafb3bcd1616bc))
* **server:** ask before Open in Windows opens more file types that run ([#790](https://github.com/lamngockhuong/termote/issues/790)) ([9d1134f](https://github.com/lamngockhuong/termote/commit/9d1134f7bc1280f812d1a01180d5a2ebc9bf2cc4))
* **server:** keep the worktree dirty check out of submodules ([#786](https://github.com/lamngockhuong/termote/issues/786)) ([d229c0c](https://github.com/lamngockhuong/termote/commit/d229c0c8f33896b4e7ffd6ddf1ca68a4fb0d6e73))
* **server:** show a permission dialog taller than the pane as a card ([#779](https://github.com/lamngockhuong/termote/issues/779)) ([9d8d968](https://github.com/lamngockhuong/termote/commit/9d8d968206f743af8729c5185e914cb01cffa542))

## [2.25.1](https://github.com/lamngockhuong/termote/compare/v2.25.0...v2.25.1) (2026-11-09)


### Bug Fixes

* **server:** stop a server that has not bound its port yet ([#773](https://github.com/lamngockhuong/termote/issues/773)) ([ce741b1](https://github.com/lamngockhuong/termote/commit/ce741b17b0606609fdf4e5156768b296e3709c90))
* **server:** stop pushes to a paired device past its expiry after the host slept ([#768](https://github.com/lamngockhuong/termote/issues/768)) ([8e15c75](https://github.com/lamngockhuong/termote/commit/8e15c759efa4e856a3fcd229693c1c82c41557c5))
* **server:** stop the push watcher reading panes and polling machines for ended sign-ins ([#770](https://github.com/lamngockhuong/termote/issues/770)) ([c15fe34](https://github.com/lamngockhuong/termote/commit/c15fe34c08d101d31b883a865462910b6e241b03)), closes [#767](https://github.com/lamngockhuong/termote/issues/767)

## [2.25.0](https://github.com/lamngockhuong/termote/compare/v2.24.0...v2.25.0) (2026-11-09)


### Features

* worktrees for tmux, Zellij and herdr-core ([#762](https://github.com/lamngockhuong/termote/issues/762)) ([5c2e9df](https://github.com/lamngockhuong/termote/commit/5c2e9df3fc12f24b7c1a0d5176c9e108b74c2bea))


### Bug Fixes

* bound installer version parts, keep push endpoints out of logs, refuse psmux UNC pane roots and stop pushes to expired sign-ins ([#765](https://github.com/lamngockhuong/termote/issues/765)) ([441c0bf](https://github.com/lamngockhuong/termote/commit/441c0bf34c00afb6634a945cb962a509cf46cb18))
* mark hidden characters in the Chat approval card and run Files' git with an owned empty hooks directory ([#764](https://github.com/lamngockhuong/termote/issues/764)) ([c3ed71b](https://github.com/lamngockhuong/termote/commit/c3ed71b3247fb6007feff324ea916fd04b3fecb5))
* **pwa:** draw running subagents with icons that are not spinners ([#763](https://github.com/lamngockhuong/termote/issues/763)) ([47aab10](https://github.com/lamngockhuong/termote/commit/47aab10ad3b6744f2a2a49da4899b7d79629757e))
* **pwa:** list machines level with this machine, without their agents ([#760](https://github.com/lamngockhuong/termote/issues/760)) ([f2e7e5c](https://github.com/lamngockhuong/termote/commit/f2e7e5c17c35a4b1b4892172ff82fe46208bd204))

## [2.24.0](https://github.com/lamngockhuong/termote/compare/v2.23.0...v2.24.0) (2026-11-08)


### Features

* a guide for coding agents (termote help agent, /agents.md, llms.txt) ([#738](https://github.com/lamngockhuong/termote/issues/738)) ([b036eec](https://github.com/lamngockhuong/termote/commit/b036eec4d825e62c4c287d69c7978a8be45972dd))
* git blame in the file viewer ([#740](https://github.com/lamngockhuong/termote/issues/740)) ([a992b7a](https://github.com/lamngockhuong/termote/commit/a992b7a1eefee323c191a0eae29f2743f041bfe8))
* **pwa:** name the machine the sidebar list belongs to ([#743](https://github.com/lamngockhuong/termote/issues/743)) ([48a4c13](https://github.com/lamngockhuong/termote/commit/48a4c136af669944c1b55d074b39f50027082384))
* right-click menus for Files, file tabs and Changes ([#737](https://github.com/lamngockhuong/termote/issues/737)) ([99393e5](https://github.com/lamngockhuong/termote/commit/99393e50a4109f4482dd46890ef7f50bdeba0150))
* running subagents and their tokens in the Chat view ([#744](https://github.com/lamngockhuong/termote/issues/744)) ([9b9708f](https://github.com/lamngockhuong/termote/commit/9b9708fcf3b3b06abadbb6c74a69f6d15b71c977))
* **server:** follow Codex /new and /resume in the Chat view ([#752](https://github.com/lamngockhuong/termote/issues/752)) ([8c5c83b](https://github.com/lamngockhuong/termote/commit/8c5c83b6c7f5d51967a5dea70a367ce077b875b5)), closes [#289](https://github.com/lamngockhuong/termote/issues/289)
* **server:** offer Files and Changes on Windows with psmux ([#755](https://github.com/lamngockhuong/termote/issues/755)) ([5351a70](https://github.com/lamngockhuong/termote/commit/5351a708326e334e3cb3303c4549de0963eb168a)), closes [#552](https://github.com/lamngockhuong/termote/issues/552)
* **website:** keyword titles, guides, docs JSON-LD, a lighter home page and a split Files page ([#749](https://github.com/lamngockhuong/termote/issues/749)) ([2025685](https://github.com/lamngockhuong/termote/commit/2025685db46566a1dc1c5446bf39ea2f98d26034))
* **website:** search titles, JSON-LD, sitemap dates and a robots.txt for the site ([#745](https://github.com/lamngockhuong/termote/issues/745)) ([4cc72dd](https://github.com/lamngockhuong/termote/commit/4cc72ddb202faa29947445be0e3691c979c7cd99))


### Bug Fixes

* bound the wait for a pane's lock so machine writes end before the hub gives up ([#753](https://github.com/lamngockhuong/termote/issues/753)) ([5bca315](https://github.com/lamngockhuong/termote/commit/5bca315f713453832209a4502ccb3edcc30cdc2c))
* harden the agent guide, linked work trees, sign-in rate limits and machines ([#750](https://github.com/lamngockhuong/termote/issues/750)) ([7f31e20](https://github.com/lamngockhuong/termote/commit/7f31e208ae5af57cdbc7bcf54577a32014a2c268))
* harden the container password, push sign-ins, machine bodies and image tagging ([#758](https://github.com/lamngockhuong/termote/issues/758)) ([0962e4a](https://github.com/lamngockhuong/termote/commit/0962e4a689e9fc6d2d1a02814e7a11dc0e4f1a27))
* **install:** refuse a signed release no local tool can verify ([#756](https://github.com/lamngockhuong/termote/issues/756)) ([639a377](https://github.com/lamngockhuong/termote/commit/639a377b81de4d2e476777a4dff93cbf9f0c2dd7))
* **machine:** start termote after installing it, even with a leftover config ([#742](https://github.com/lamngockhuong/termote/issues/742)) ([06dac2d](https://github.com/lamngockhuong/termote/commit/06dac2dd1fcbbc6d8d1937f8bbd541bd0065bdcd))
* **server:** show Codex dialogs on Herdr as a read-only card by their shape ([#754](https://github.com/lamngockhuong/termote/issues/754)) ([f4b9d9d](https://github.com/lamngockhuong/termote/commit/f4b9d9da42d72af4b45968947863154ebafd39c2)), closes [#293](https://github.com/lamngockhuong/termote/issues/293)
* **server:** turn off hooks defined in git config for Files' git ([#757](https://github.com/lamngockhuong/termote/issues/757)) ([7fe180c](https://github.com/lamngockhuong/termote/commit/7fe180cf4d86f69394cf85239fe82ccd9b83ea88))
* **website:** one primary hero action, balanced tagline and a hero background ([#741](https://github.com/lamngockhuong/termote/issues/741)) ([8691764](https://github.com/lamngockhuong/termote/commit/86917645e52b87a635b7db43c7d9e53a3e176890))

## [2.23.0](https://github.com/lamngockhuong/termote/compare/v2.22.0...v2.23.0) (2026-11-07)


### Features

* **pwa:** block the browser's context menu over the app's chrome ([#727](https://github.com/lamngockhuong/termote/issues/727)) ([dd0a901](https://github.com/lamngockhuong/termote/commit/dd0a9018817ac17dba65b9d951412dc7a7505d3b))
* **pwa:** drag a file tab to reorder it ([#736](https://github.com/lamngockhuong/termote/issues/736)) ([e15bfab](https://github.com/lamngockhuong/termote/commit/e15bfab062464a8e0c49282feeab8f13b4428d99))
* **pwa:** drag the desktop sidebar's edge to resize it ([#731](https://github.com/lamngockhuong/termote/issues/731)) ([d8ebcc6](https://github.com/lamngockhuong/termote/commit/d8ebcc644819771492612f9f871583ceac25560e))
* **pwa:** give the desktop header's room to the tabs, with an optional right toolbar ([#723](https://github.com/lamngockhuong/termote/issues/723)) ([54bda06](https://github.com/lamngockhuong/termote/commit/54bda06b50fe5881751a77515c6133b16cfdc0d9))
* **pwa:** show the agent's logo as a tab's icon until one is picked ([#732](https://github.com/lamngockhuong/termote/issues/732)) ([c86ac79](https://github.com/lamngockhuong/termote/commit/c86ac7987109a0e5522f837a5cd11971ff398af8))
* reach other computers' Termote over SSH (machines) ([#721](https://github.com/lamngockhuong/termote/issues/721)) ([570510e](https://github.com/lamngockhuong/termote/commit/570510e470e673d0b3dadd7e1afbb4e5042518cd))
* **server:** machine add installs or updates termote on the machine ([#724](https://github.com/lamngockhuong/termote/issues/724)) ([d44e1f2](https://github.com/lamngockhuong/termote/commit/d44e1f265f74393e24ef859f77ec0e9a48098fef))


### Bug Fixes

* **chat:** send a message the terminal's box already holds, and offer to replace another draft ([#729](https://github.com/lamngockhuong/termote/issues/729)) ([e8f9e2f](https://github.com/lamngockhuong/termote/commit/e8f9e2f159f67e16adec1a24e41ff3bee0ff4085))
* **deps:** update dependency lucide-react to v1.68.0 ([#553](https://github.com/lamngockhuong/termote/issues/553)) ([44cf2e2](https://github.com/lamngockhuong/termote/commit/44cf2e2dd27127af6660f3e788ac8272f49b6c71))
* **pwa:** draw the timeline's idle time as a fill inside a framed track ([#728](https://github.com/lamngockhuong/termote/issues/728)) ([855934b](https://github.com/lamngockhuong/termote/commit/855934b346b34d83717e58a0949ed2cdae942975))
* **pwa:** keep a dragged header tab inside the tab bar ([#730](https://github.com/lamngockhuong/termote/issues/730)) ([289fcfd](https://github.com/lamngockhuong/termote/commit/289fcfdfbeb1168fd35cdd450c1e6afca4c90c19))
* **pwa:** line an inactive header tab up with the active one ([#733](https://github.com/lamngockhuong/termote/issues/733)) ([5fe95a8](https://github.com/lamngockhuong/termote/commit/5fe95a8f8adaba168ac4cd5ebbfa2eb5060e6dbc))
* **pwa:** no focus ring on a tab renamed with a pointer ([#735](https://github.com/lamngockhuong/termote/issues/735)) ([0b8ef10](https://github.com/lamngockhuong/termote/commit/0b8ef10be347b0add8fcb4866340644f87e37d71))
* **pwa:** thin the terminal's scrollbar to 8px ([#725](https://github.com/lamngockhuong/termote/issues/725)) ([117e389](https://github.com/lamngockhuong/termote/commit/117e389a9221cdb0bcd77e84a11452f866c7f986))
* **server:** accept ~ and ~/dir as a new group's directory ([#726](https://github.com/lamngockhuong/termote/issues/726)) ([55e21a2](https://github.com/lamngockhuong/termote/commit/55e21a21064ba1777acb2d149c9e77d93dc2393b))

## [2.22.0](https://github.com/lamngockhuong/termote/compare/v2.21.1...v2.22.0) (2026-11-06)


### Features

* **chat:** list plugin bundles placed in the user's skills dir ([#711](https://github.com/lamngockhuong/termote/issues/711)) ([96b0577](https://github.com/lamngockhuong/termote/commit/96b05770c76de4c75e78c74ddc8ad1e4f8dec880))
* **files:** follow symlinks into another worktree of the repository ([#709](https://github.com/lamngockhuong/termote/issues/709)) ([46bcc14](https://github.com/lamngockhuong/termote/commit/46bcc140b77c1909a8dc9c71d482547f7c11a142))
* **herdr:** offer worktree workspaces on Windows ([#717](https://github.com/lamngockhuong/termote/issues/717)) ([383084c](https://github.com/lamngockhuong/termote/commit/383084ce0b58e713883fb2220fd8a8ca1f1946c4)), closes [#395](https://github.com/lamngockhuong/termote/issues/395)
* **pwa:** let Enter alone send a chat message or a review comment ([#713](https://github.com/lamngockhuong/termote/issues/713)) ([e18bb1a](https://github.com/lamngockhuong/termote/commit/e18bb1a9d9e9d9b513514ecec869926267c49b34))
* serve behind a Cloudflare Tunnel and count failed sign-ins per proxied client ([#712](https://github.com/lamngockhuong/termote/issues/712)) ([2ee3486](https://github.com/lamngockhuong/termote/commit/2ee3486c46882182793a50178adb62f5217f00e3))


### Performance Improvements

* **server:** find duplicate names in a template import in linear time ([#716](https://github.com/lamngockhuong/termote/issues/716)) ([cfca2ae](https://github.com/lamngockhuong/termote/commit/cfca2aec76a2c8af32931e584bf18923a2ced35c)), closes [#684](https://github.com/lamngockhuong/termote/issues/684)
* **server:** stop a files search right after a late glob filter ([#719](https://github.com/lamngockhuong/termote/issues/719)) ([fe65a01](https://github.com/lamngockhuong/termote/commit/fe65a0119696c15e76db739b7a5a9cc772b9b7fa))

## [2.21.1](https://github.com/lamngockhuong/termote/compare/v2.21.0...v2.21.1) (2026-11-05)


### Bug Fixes

* a port race in the update tests, and when serve reads HC_SESSION ([#708](https://github.com/lamngockhuong/termote/issues/708)) ([f4d6ad7](https://github.com/lamngockhuong/termote/commit/f4d6ad7143863028bd21996e92ceb703f58c8d5f))
* close three findings of the 9702242..8b941c2 security review ([#705](https://github.com/lamngockhuong/termote/issues/705)) ([5f5fc74](https://github.com/lamngockhuong/termote/commit/5f5fc7453450c9154b91734988d76d63eb5fc511))
* **pwa:** fit the compact workspace row's menu button inside the row ([#706](https://github.com/lamngockhuong/termote/issues/706)) ([6350e3b](https://github.com/lamngockhuong/termote/commit/6350e3b40e72de507d0238cd6053cc21105d1ac6))

## [2.21.0](https://github.com/lamngockhuong/termote/compare/v2.20.0...v2.21.0) (2026-11-05)


### Features

* **pwa:** compact sidebar layout, one line per workspace with an Agents section ([#702](https://github.com/lamngockhuong/termote/issues/702)) ([1277b1b](https://github.com/lamngockhuong/termote/commit/1277b1bead17b78c5c9911c6b8993fa90ca811a2))
* **pwa:** give the header's session tabs a menu, so the compact sidebar loses nothing ([#704](https://github.com/lamngockhuong/termote/issues/704)) ([dc30375](https://github.com/lamngockhuong/termote/commit/dc303751fa04c6bbe9e2056f84c7aab6f0576a8b))

## [2.20.0](https://github.com/lamngockhuong/termote/compare/v2.19.2...v2.20.0) (2026-11-05)


### Features

* count waiting agents on the installed app's icon ([#701](https://github.com/lamngockhuong/termote/issues/701)) ([9919ee1](https://github.com/lamngockhuong/termote/commit/9919ee11b97d8cdbd69ca6bbff2e7f847343ceba))
* interactive demo page at termote.ohnice.app/demo/ ([#699](https://github.com/lamngockhuong/termote/issues/699)) ([ce62675](https://github.com/lamngockhuong/termote/commit/ce62675810a49091b9c7251cdc8afb98f541559b))

## [2.19.2](https://github.com/lamngockhuong/termote/compare/v2.19.1...v2.19.2) (2026-11-04)


### Bug Fixes

* **pwa:** keep the command palette's picked row when a list reset lags ([#697](https://github.com/lamngockhuong/termote/issues/697)) ([6990d67](https://github.com/lamngockhuong/termote/commit/6990d673e3e9a293d82490361430c1cef5a98a1b))
* **start:** keep a saved Tailscale mapping while Tailscale is stopped ([#696](https://github.com/lamngockhuong/termote/issues/696)) ([03c5ddf](https://github.com/lamngockhuong/termote/commit/03c5ddf8270dd8f97404d67caa085ad51798551a))

## [2.19.1](https://github.com/lamngockhuong/termote/compare/v2.19.0...v2.19.1) (2026-11-03)


### Bug Fixes

* task state and pane roots after a tmux restart, and a view-only link's view ([#694](https://github.com/lamngockhuong/termote/issues/694)) ([9104252](https://github.com/lamngockhuong/termote/commit/91042522212a4ea1027a91b9f0766a48a2ec3a42))

## [2.19.0](https://github.com/lamngockhuong/termote/compare/v2.18.0...v2.19.0) (2026-11-03)


### Features

* **sidebar:** set workspaces apart with a bold header and indented rows ([#690](https://github.com/lamngockhuong/termote/issues/690)) ([d4bf9a9](https://github.com/lamngockhuong/termote/commit/d4bf9a9e25dc7deda61316433dd05970e61db2f0))

## [2.18.0](https://github.com/lamngockhuong/termote/compare/v2.17.1...v2.18.0) (2026-11-03)


### Features

* --mux hc, termote as a client of herdr-core ([#685](https://github.com/lamngockhuong/termote/issues/685)) ([1ae58d4](https://github.com/lamngockhuong/termote/commit/1ae58d4bfb7102072bc3719a904fc7c4b68d5f7f))
* **hc:** rename and reorder tabs and spaces through herdr-app's document ([#689](https://github.com/lamngockhuong/termote/issues/689)) ([9625abd](https://github.com/lamngockhuong/termote/commit/9625abd04c589b0825a9031d576a468ac1db6bd2))

## [2.17.1](https://github.com/lamngockhuong/termote/compare/v2.17.0...v2.17.1) (2026-11-03)


### Bug Fixes

* close five findings of the 1d46d3e..9702242 security review ([#680](https://github.com/lamngockhuong/termote/issues/680)) ([e1564a1](https://github.com/lamngockhuong/termote/commit/e1564a15b6203013a977f70aa5cd8682a2fdc60e))
* **files:** show a cd in the pane on one Refresh ([#678](https://github.com/lamngockhuong/termote/issues/678)) ([9702242](https://github.com/lamngockhuong/termote/commit/970224226cfddf95d399851c496cb26882b040ca))

## [2.17.0](https://github.com/lamngockhuong/termote/compare/v2.16.0...v2.17.0) (2026-11-01)


### Features

* host system stats (CPU, load, RAM, swap, disk, battery) ([#675](https://github.com/lamngockhuong/termote/issues/675)) ([6b48a7e](https://github.com/lamngockhuong/termote/commit/6b48a7e46320d8a38918798504e8d2fbc2931a93))


### Bug Fixes

* **pwa:** keep the session tabs visible in a narrow desktop header ([#677](https://github.com/lamngockhuong/termote/issues/677)) ([ba38cce](https://github.com/lamngockhuong/termote/commit/ba38cce461dfc5e28a31565ec40eaac3b6a283a5))

## [2.16.0](https://github.com/lamngockhuong/termote/compare/v2.15.0...v2.16.0) (2026-10-31)


### Features

* **pwa:** exit motion, view crossfade, list enter/exit, press feedback, skeletons ([#665](https://github.com/lamngockhuong/termote/issues/665)) ([7abb306](https://github.com/lamngockhuong/termote/commit/7abb30626a442c47578ee8c57e0956f6107ac46a))
* rename panes and show Herdr metadata ([#362](https://github.com/lamngockhuong/termote/issues/362)) ([#670](https://github.com/lamngockhuong/termote/issues/670)) ([093a735](https://github.com/lamngockhuong/termote/commit/093a7354a1ab2c8bc1358e409e64bb271809bd1a))
* show text files up to 4 MiB in Files, edits stay at 1 MiB ([#669](https://github.com/lamngockhuong/termote/issues/669)) ([ff85e7c](https://github.com/lamngockhuong/termote/commit/ff85e7c95abeef864459b08d63c8c6dce1c62b13))
* **video:** re-render the intro on the current UI, add pane, file and task scenes ([#673](https://github.com/lamngockhuong/termote/issues/673)) ([5fac962](https://github.com/lamngockhuong/termote/commit/5fac96229ff7ea1616583ec7cc6df6df56431c7b))


### Bug Fixes

* Files search sees files made outside Termote at once ([#610](https://github.com/lamngockhuong/termote/issues/610)) ([#668](https://github.com/lamngockhuong/termote/issues/668)) ([95df179](https://github.com/lamngockhuong/termote/commit/95df179307c84b16de762f85aba15e348ad7c1cd))
* **pwa:** no focus ring on a button after a tap moves focus to it ([#663](https://github.com/lamngockhuong/termote/issues/663)) ([a6abca5](https://github.com/lamngockhuong/termote/commit/a6abca5d41a2ec560cd13787ebcbd83f15a7731d))
* **pwa:** swipe a sidebar tab to edit or remove it on an iPad ([#671](https://github.com/lamngockhuong/termote/issues/671)) ([c5cdaf0](https://github.com/lamngockhuong/termote/commit/c5cdaf0222f31dbdc9450fb99007a0f365d6beb5))

## [2.15.0](https://github.com/lamngockhuong/termote/compare/v2.14.0...v2.15.0) (2026-10-30)


### Features

* **herdr:** list linked worktrees under their repository's workspace ([#643](https://github.com/lamngockhuong/termote/issues/643)) ([a4226f1](https://github.com/lamngockhuong/termote/commit/a4226f1f955368780de42079f27fdefb81b09089))
* **herdr:** show a tab's panes side by side on desktop ([#646](https://github.com/lamngockhuong/termote/issues/646)) ([98ce049](https://github.com/lamngockhuong/termote/commit/98ce049ab40930d38c1c9efa098682972bf52665))
* **pwa:** drag to reorder the session tabs in the header row ([#661](https://github.com/lamngockhuong/termote/issues/661)) ([59b67ce](https://github.com/lamngockhuong/termote/commit/59b67ceff0ab4ee105068f9b47e4b0b0c8a9d24f))
* **pwa:** draw a line between panes shown side by side ([#653](https://github.com/lamngockhuong/termote/issues/653)) ([3133a99](https://github.com/lamngockhuong/termote/commit/3133a9905a968fcea68ad6c44b0c429035207fa3))
* **pwa:** name each group above its icons in the collapsed sidebar ([#648](https://github.com/lamngockhuong/termote/issues/648)) ([065855d](https://github.com/lamngockhuong/termote/commit/065855da0b879edad067473e9ecd3eb383b6f376))
* **pwa:** open Settings at a list of groups on a phone ([#657](https://github.com/lamngockhuong/termote/issues/657)) ([1198036](https://github.com/lamngockhuong/termote/commit/1198036926791f4aededb624f738c06071450e3a))
* **pwa:** open the Language setting to the whole app (EN/VI) ([#650](https://github.com/lamngockhuong/termote/issues/650)) ([ac39183](https://github.com/lamngockhuong/termote/commit/ac39183a0156e2618cb35d631084ee8680a4bf18))
* **pwa:** say why a Herdr tab past 4 panes shows one pane at a time ([#649](https://github.com/lamngockhuong/termote/issues/649)) ([26efb42](https://github.com/lamngockhuong/termote/commit/26efb42982ab53f5f341dd9dfae45268cccbcbc7))
* **pwa:** translate Changes, review and git dialogs (EN/VI) ([#638](https://github.com/lamngockhuong/termote/issues/638)) ([36912cc](https://github.com/lamngockhuong/termote/commit/36912cc52ae11b9c2f8e6ef02e9133e9f892dbbe))
* **pwa:** translate Files and document previews (EN/VI) ([#633](https://github.com/lamngockhuong/termote/issues/633)) ([55c5cc6](https://github.com/lamngockhuong/termote/commit/55c5cc63fe6266b5799e94ed96d8a29c151613c7))
* **pwa:** translate shared dialogs, server errors and push notifications (EN/VI) ([#645](https://github.com/lamngockhuong/termote/issues/645)) ([416403b](https://github.com/lamngockhuong/termote/commit/416403b841c624558f86eb3be3405fb649201993))
* **pwa:** translate Tasks, the agent overview and the command palette (EN/VI) ([#642](https://github.com/lamngockhuong/termote/issues/642)) ([0d02a5a](https://github.com/lamngockhuong/termote/commit/0d02a5aef0a0ab6cfb6cb6e9b59c6d5a25d68d7c))
* **pwa:** translate the Chat view (EN/VI) ([#640](https://github.com/lamngockhuong/termote/issues/640)) ([3e31f3e](https://github.com/lamngockhuong/termote/commit/3e31f3e22f00c0a66d1e16e469b7e1ef38c2aac0))
* **pwa:** translate the Usage Guide (EN/VI) ([#647](https://github.com/lamngockhuong/termote/issues/647)) ([e7caa1f](https://github.com/lamngockhuong/termote/commit/e7caa1f664fc671ecf4438cefce57500264bebd2))
* recent group directories in the new group dialog ([#637](https://github.com/lamngockhuong/termote/issues/637)) ([7689ebe](https://github.com/lamngockhuong/termote/commit/7689ebedafda83ef12afa83bb81e34a803d8e333))


### Bug Fixes

* **chat:** keep an AskUserQuestion card while vim mode edits its free-text row ([#656](https://github.com/lamngockhuong/termote/issues/656)) ([4b7aaa5](https://github.com/lamngockhuong/termote/commit/4b7aaa5364dde4226959bc9d2eaadb70d91990a0))
* **chat:** say what a done turn left running ([#641](https://github.com/lamngockhuong/termote/issues/641)) ([dfb3520](https://github.com/lamngockhuong/termote/commit/dfb3520d2f3195607a8ff3a7e461b3b0e3d75798))
* **pwa:** collapse a checkout's worktrees with it and draw the drop line where a group lands ([#644](https://github.com/lamngockhuong/termote/issues/644)) ([34cf264](https://github.com/lamngockhuong/termote/commit/34cf2640023b90e4b71f78fa23ab1a4639fe71c3))
* **pwa:** keep a deep-linked tmux window instead of jumping back to the previous one ([#659](https://github.com/lamngockhuong/termote/issues/659)) ([a2f5720](https://github.com/lamngockhuong/termote/commit/a2f5720f57758d11a8b720e5c02347404554f904)), closes [#398](https://github.com/lamngockhuong/termote/issues/398)
* **pwa:** keep a line picked right after a file shows in the code view ([#662](https://github.com/lamngockhuong/termote/issues/662)) ([7ccf3d1](https://github.com/lamngockhuong/termote/commit/7ccf3d161b34caf1b4b4aaf8e0b39fdaeddec5e5))
* **pwa:** keep a pane picked in Herdr's layout view on the terminal ([#651](https://github.com/lamngockhuong/termote/issues/651)) ([893c1fa](https://github.com/lamngockhuong/termote/commit/893c1fa1658d0cde98fd116f1a12470cbd0c21ab))
* **server:** show the agent name for a pane titled with its version ([#639](https://github.com/lamngockhuong/termote/issues/639)) ([b8846ca](https://github.com/lamngockhuong/termote/commit/b8846ca8b173886070281aadbbcb4f93840f7ccc))
* two flaky E2E failures (stray paste marker, overview not opening) ([#658](https://github.com/lamngockhuong/termote/issues/658)) ([e7d6032](https://github.com/lamngockhuong/termote/commit/e7d60323f1e08c7409889b6c315e04fa8f87b05e))
* **zellij:** keep zoom and swap reliable while clients attach ([#635](https://github.com/lamngockhuong/termote/issues/635)) ([86d4875](https://github.com/lamngockhuong/termote/commit/86d4875ab6b54cea1dd8ee12d33de78673e71650)), closes [#625](https://github.com/lamngockhuong/termote/issues/625)

## [2.14.0](https://github.com/lamngockhuong/termote/compare/v2.13.0...v2.14.0) (2026-10-29)


### Features

* **chat:** show the agent's working line while a turn runs ([#628](https://github.com/lamngockhuong/termote/issues/628)) ([6abbbf9](https://github.com/lamngockhuong/termote/commit/6abbbf9f6075053e4fa4fa91d9e63813bf37568c))
* **files:** browse the root's trash to restore or delete for good ([#627](https://github.com/lamngockhuong/termote/issues/627)) ([3889962](https://github.com/lamngockhuong/termote/commit/3889962fe89c00c1fb6e52c551415357102bebf4))
* Homebrew tap for termote ([#632](https://github.com/lamngockhuong/termote/issues/632)) ([85a8d0d](https://github.com/lamngockhuong/termote/commit/85a8d0db3798c205ce007efc3a851a427afabd43))
* **pwa:** translate Settings and its sections (EN/VI) ([#631](https://github.com/lamngockhuong/termote/issues/631)) ([7431cbe](https://github.com/lamngockhuong/termote/commit/7431cbebd62d7a3e97df4f201dc2ec58bd380e49))
* **pwa:** translate the app shell and navigation (EN/VI) ([#629](https://github.com/lamngockhuong/termote/issues/629)) ([d820183](https://github.com/lamngockhuong/termote/commit/d8201838f98fb28b4d532b89e7a1df357512beed))
* **pwa:** welcome screen, spotlight tour and EN/VI i18n infrastructure ([#626](https://github.com/lamngockhuong/termote/issues/626)) ([623dce3](https://github.com/lamngockhuong/termote/commit/623dce3866ab7c42896b19e03157e01e42d80376))


### Bug Fixes

* close seven findings of the full-repo security review (SF1, SF6, SF7, SF8, SF10, SF12, SF14) ([#621](https://github.com/lamngockhuong/termote/issues/621)) ([74c7b10](https://github.com/lamngockhuong/termote/commit/74c7b10bb8d4e2621b8e0b1fd564628483883041))
* close the seven deferred Low findings of the 1d46d3e security review ([#623](https://github.com/lamngockhuong/termote/issues/623)) ([ef1882b](https://github.com/lamngockhuong/termote/commit/ef1882be87d073ef6b156770291e9741e2eb8ee7))
* mark more invisible characters, and keep the Windows password off a shared port unless the container runs ([#630](https://github.com/lamngockhuong/termote/issues/630)) ([a4ae065](https://github.com/lamngockhuong/termote/commit/a4ae065685cd68f1a9482d6f2bd1a6a2efdcea1a))
* **pwa:** soften dark-mode text so it stops glaring on a bright screen ([#624](https://github.com/lamngockhuong/termote/issues/624)) ([88edbf0](https://github.com/lamngockhuong/termote/commit/88edbf019db58e62e2755cb3ac2898c99a8dd39d))

## [2.13.0](https://github.com/lamngockhuong/termote/compare/v2.12.0...v2.13.0) (2026-10-28)


### Features

* **files:** upload files from the device with a button, a drop or a paste ([#618](https://github.com/lamngockhuong/termote/issues/618)) ([e17219d](https://github.com/lamngockhuong/termote/commit/e17219df68613011e0c49f50d0107ad6116c4000))
* invite a GitHub star after an update, and in the README, site and About ([#612](https://github.com/lamngockhuong/termote/issues/612)) ([e41469c](https://github.com/lamngockhuong/termote/commit/e41469cdb85b88c6bd669b291eb0a7adda72b217))
* **panes:** offer split and close alone on Herdr, and place the Pane menu after the font size ([#620](https://github.com/lamngockhuong/termote/issues/620)) ([18633bb](https://github.com/lamngockhuong/termote/commit/18633bb59a081a4ee0ceed0d2e27af0d160adaca))
* **panes:** split, zoom, swap and resize panes from the PWA on tmux, Herdr and Zellij ([#617](https://github.com/lamngockhuong/termote/issues/617)) ([44b988a](https://github.com/lamngockhuong/termote/commit/44b988a18e06d6459bfb0458cb31fd6be626b26e))
* **tasks:** list and run Gradle, Maven, Python, Cargo, Go, just, Task, Composer and Deno tasks ([#615](https://github.com/lamngockhuong/termote/issues/615)) ([6bd5268](https://github.com/lamngockhuong/termote/commit/6bd5268beec2c1ae28723e91c59dd62f9c4969ba))
* **tmux:** list every pane of a window and pick or close it in the pane strip ([#613](https://github.com/lamngockhuong/termote/issues/613)) ([f094df8](https://github.com/lamngockhuong/termote/commit/f094df85051ae3f97a6b66a444af2de4c91a6b9d))


### Bug Fixes

* **pwa:** open the notified pane on iOS when the app was in the background ([#616](https://github.com/lamngockhuong/termote/issues/616)) ([8a89a3f](https://github.com/lamngockhuong/termote/commit/8a89a3fa41671e8f105847d778fb24c4cd9293e4))

## [2.12.0](https://github.com/lamngockhuong/termote/compare/v2.11.0...v2.12.0) (2026-10-27)


### Features

* desktop layout polish: full-height sidebar, thin scrollbars, menus above scroll areas ([#607](https://github.com/lamngockhuong/termote/issues/607)) ([dda74eb](https://github.com/lamngockhuong/termote/commit/dda74eb9c7a09b17a91fae6318e977dd2a5a64c0))
* fold command output and runs of steps in the Chat view ([#603](https://github.com/lamngockhuong/termote/issues/603)) ([8a2aa16](https://github.com/lamngockhuong/termote/commit/8a2aa16b8e348f6dc1f7ccacdf58fba1d28c573c))
* link the documentation from About, the Usage Guide and the palette ([#608](https://github.com/lamngockhuong/termote/issues/608)) ([060c7bc](https://github.com/lamngockhuong/termote/commit/060c7bcc64544c6cb4ed81a6f0297cf6fc7079de))
* open file paths from the Chat view in Files ([#604](https://github.com/lamngockhuong/termote/issues/604)) ([6fad328](https://github.com/lamngockhuong/termote/commit/6fad3289f6e55cbaca84ed087fdddfa9c69021c7))
* open folders outside the pane in Files as Places ([#580](https://github.com/lamngockhuong/termote/issues/580)) ([#605](https://github.com/lamngockhuong/termote/issues/605)) ([c4c50ef](https://github.com/lamngockhuong/termote/commit/c4c50efdad21beb2322102cc1aa976c2409e0d96))
* **pwa:** link the documentation from About, the Usage Guide and the palette ([060c7bc](https://github.com/lamngockhuong/termote/commit/060c7bcc64544c6cb4ed81a6f0297cf6fc7079de))
* show the last commit from an empty Changes list ([#601](https://github.com/lamngockhuong/termote/issues/601)) ([49a768c](https://github.com/lamngockhuong/termote/commit/49a768cd399729f1e8a9e708a71bc97d667ff37c))
* warn a page opened through localhost and open termote at 127.0.0.1 ([#606](https://github.com/lamngockhuong/termote/issues/606)) ([b8ef028](https://github.com/lamngockhuong/termote/commit/b8ef028190f2ecb2e9b45d9e4f61f9607b3780e2))

## [2.11.0](https://github.com/lamngockhuong/termote/compare/v2.10.0...v2.11.0) (2026-10-27)


### Features

* comment on lines in Changes and Files, send the review to an agent ([#575](https://github.com/lamngockhuong/termote/issues/575)) ([#596](https://github.com/lamngockhuong/termote/issues/596)) ([edee4e4](https://github.com/lamngockhuong/termote/commit/edee4e404b9d6e142b1e6e04daf95d1884e84c0b))
* edit Markdown beside a live preview, paste images next to it ([#579](https://github.com/lamngockhuong/termote/issues/579)) ([#599](https://github.com/lamngockhuong/termote/issues/599)) ([e1bddc5](https://github.com/lamngockhuong/termote/commit/e1bddc57c732819439347207f19a12a23d3aa3b2))
* open and save Shift-JIS, EUC-JP and UTF-16 files in Files ([#578](https://github.com/lamngockhuong/termote/issues/578)) ([#598](https://github.com/lamngockhuong/termote/issues/598)) ([4820fa9](https://github.com/lamngockhuong/termote/commit/4820fa98c303d38801383caf9602427363e23b51))
* preview PDF, xlsx and docx files read-only in Files ([#577](https://github.com/lamngockhuong/termote/issues/577)) ([#593](https://github.com/lamngockhuong/termote/issues/593)) ([8ebf504](https://github.com/lamngockhuong/termote/commit/8ebf504564d474e59375e19653e9fc56d3a6811c))
* **pwa:** open a file, diff, tab, pane or the overview in its own window ([#587](https://github.com/lamngockhuong/termote/issues/587)) ([#590](https://github.com/lamngockhuong/termote/issues/590)) ([755505b](https://github.com/lamngockhuong/termote/commit/755505b9247bffedb998ecb443162a4d796f3592))
* queue a chat message while the agent works ([#594](https://github.com/lamngockhuong/termote/issues/594)) ([427b502](https://github.com/lamngockhuong/termote/commit/427b502b486368ce8f1907de5b4c0d7aec219734))
* run a pane's scripts and make targets, send a failed run to an agent ([#576](https://github.com/lamngockhuong/termote/issues/576)) ([#595](https://github.com/lamngockhuong/termote/issues/595)) ([9e77be3](https://github.com/lamngockhuong/termote/commit/9e77be3323884c0cce7c64ae0d8b42d59d7085d2))
* stage, unstage and discard a change by file or by hunk ([#574](https://github.com/lamngockhuong/termote/issues/574)) ([#592](https://github.com/lamngockhuong/termote/issues/592)) ([3be0d44](https://github.com/lamngockhuong/termote/commit/3be0d442294c5e55979348e766305d8465a4a282))


### Bug Fixes

* **pwa:** move a diff's extra header buttons into a menu on a phone ([#597](https://github.com/lamngockhuong/termote/issues/597)) ([c97aa74](https://github.com/lamngockhuong/termote/commit/c97aa74a67f6032d5b249726028e53f1081c1053))
* send a chat message's images where they were pasted ([#600](https://github.com/lamngockhuong/termote/issues/600)) ([dcd0e2e](https://github.com/lamngockhuong/termote/commit/dcd0e2ea26c5a24e5066b3e590de0a3270a571d4))

## [2.10.0](https://github.com/lamngockhuong/termote/compare/v2.9.0...v2.10.0) (2026-10-26)


### Features

* prompt templates with variables, shared by every device ([#573](https://github.com/lamngockhuong/termote/issues/573)) ([#586](https://github.com/lamngockhuong/termote/issues/586)) ([770fa0f](https://github.com/lamngockhuong/termote/commit/770fa0f2343af8fbabe46d2bc06d2b35a056cb02))
* **pwa:** command palette and custom shortcuts on desktop ([#572](https://github.com/lamngockhuong/termote/issues/572)) ([#585](https://github.com/lamngockhuong/termote/issues/585)) ([ad06ba6](https://github.com/lamngockhuong/termote/commit/ad06ba614b88731250fec07a1c171840e1b74357))
* **pwa:** edit files in CodeMirror on desktop ([#571](https://github.com/lamngockhuong/termote/issues/571)) ([#584](https://github.com/lamngockhuong/termote/issues/584)) ([6369644](https://github.com/lamngockhuong/termote/commit/63696445fe1aa2f18c8a808b80359e7446b5fc5a))
* search file contents from the Files view ([#582](https://github.com/lamngockhuong/termote/issues/582)) ([ca74483](https://github.com/lamngockhuong/termote/commit/ca74483a9e63e424db48ed309e141f959186aed3))


### Bug Fixes

* **pwa:** put the chat box and its buttons in one card ([#588](https://github.com/lamngockhuong/termote/issues/588)) ([deb7f2d](https://github.com/lamngockhuong/termote/commit/deb7f2d28f7f09aa619541a3e2c00f24cd3c4eef))

## [2.9.0](https://github.com/lamngockhuong/termote/compare/v2.8.0...v2.9.0) (2026-10-25)


### Features

* **pwa:** confirm a dialog with Enter on desktop ([#568](https://github.com/lamngockhuong/termote/issues/568)) ([8738426](https://github.com/lamngockhuong/termote/commit/8738426b7d86126dfbe3b26c4e2d4eec67a76bbc))
* **pwa:** draw Mermaid diagrams and framed code blocks in the chat view ([#563](https://github.com/lamngockhuong/termote/issues/563)) ([204e19a](https://github.com/lamngockhuong/termote/commit/204e19abacbf16f2cc250812d1edecb983bce154))
* **pwa:** swipe a toast up or sideways to dismiss it ([#566](https://github.com/lamngockhuong/termote/issues/566)) ([de02b5a](https://github.com/lamngockhuong/termote/commit/de02b5a14f06c72db78dabec0e4319343bb38f85))
* **server:** list Codex skills as Codex 0.164.0 loads them ([#565](https://github.com/lamngockhuong/termote/issues/565)) ([747c6d4](https://github.com/lamngockhuong/termote/commit/747c6d40e07c0283ee3f370f097af37517afab68))
* **server:** list the skills of enabled Codex plugins in the $ suggestions ([#564](https://github.com/lamngockhuong/termote/issues/564)) ([d3cd3e5](https://github.com/lamngockhuong/termote/commit/d3cd3e52b370e1c1c5e0d9f4105bfb6576ea52e4))


### Bug Fixes

* **ci:** move Docker image tags after the release approval ([#556](https://github.com/lamngockhuong/termote/issues/556)) ([7228a8d](https://github.com/lamngockhuong/termote/commit/7228a8d5bf7d1d2c8086f3dd7dad65657621bb78))
* **pwa:** keep the app usable when a lazy chunk fails to load ([#569](https://github.com/lamngockhuong/termote/issues/569)) ([0f93e33](https://github.com/lamngockhuong/termote/commit/0f93e33ef1320aa400e0b33f81d1ff63bf007c14))
* **server:** keep failed Codex MCP calls and Claude replies in the chat ([#562](https://github.com/lamngockhuong/termote/issues/562)) ([51a314f](https://github.com/lamngockhuong/termote/commit/51a314faf176e6aff381f3d2e56bd3c852299002))
* **server:** show ! commands and their output in the chat view ([#558](https://github.com/lamngockhuong/termote/issues/558)) ([9e4609a](https://github.com/lamngockhuong/termote/commit/9e4609a574631fea2ea98f3cd7806c275fc92c44))
* **server:** show every Claude Code envelope in the chat view ([#560](https://github.com/lamngockhuong/termote/issues/560)) ([56197a9](https://github.com/lamngockhuong/termote/commit/56197a97cf5759e4033c03e872513700bca72626))
* **server:** show every Codex rollout item in the chat view ([#561](https://github.com/lamngockhuong/termote/issues/561)) ([3d2c20f](https://github.com/lamngockhuong/termote/commit/3d2c20fc422eb8fc8f6dd51ba69a32e073701e46))

## [2.8.0](https://github.com/lamngockhuong/termote/compare/v2.7.0...v2.8.0) (2026-10-23)


### Features

* **pwa:** draw Mermaid diagrams with Pele in a worker ([#547](https://github.com/lamngockhuong/termote/issues/547)) ([49c7d1d](https://github.com/lamngockhuong/termote/commit/49c7d1d900cca5d4cf2a9f7b5272c43433140090))
* **pwa:** share, copy and download a Mermaid diagram ([#555](https://github.com/lamngockhuong/termote/issues/555)) ([cc5b608](https://github.com/lamngockhuong/termote/commit/cc5b6083eee5b3f76454b10416ad87867084bf62))


### Bug Fixes

* **server:** require Go 1.26.10 for checkout builds ([#554](https://github.com/lamngockhuong/termote/issues/554)) ([1d46d3e](https://github.com/lamngockhuong/termote/commit/1d46d3e3f04b8ad0f5356d095c23ff0f1105ff30))

## [2.7.0](https://github.com/lamngockhuong/termote/compare/v2.6.0...v2.7.0) (2026-10-22)


### Features

* **pwa:** pin any CSV column, and hide or pin it from its ⋯ menu ([#532](https://github.com/lamngockhuong/termote/issues/532)) ([1d7e09e](https://github.com/lamngockhuong/termote/commit/1d7e09ee2ec3d5524443e3f9c8d29e2907d1280d))


### Bug Fixes

* **deps:** update dependency @astrojs/starlight to v0.42.6 ([#537](https://github.com/lamngockhuong/termote/issues/537)) ([ab775a6](https://github.com/lamngockhuong/termote/commit/ab775a67b3d1bd138ec507dbb72d5605fe98f095))
* **deps:** update dependency astro to v7.4.0 ([#539](https://github.com/lamngockhuong/termote/issues/539)) ([1dc722e](https://github.com/lamngockhuong/termote/commit/1dc722eb600e20b4c4ef96cd0d53ecd8354c649a))
* **deps:** update dependency mermaid to v12.2.0 ([#540](https://github.com/lamngockhuong/termote/issues/540)) ([95f8814](https://github.com/lamngockhuong/termote/commit/95f881411a56d84ec4688646a54647c92c75a79b))
* **deps:** update react monorepo ([#541](https://github.com/lamngockhuong/termote/issues/541)) ([f2c7a4f](https://github.com/lamngockhuong/termote/commit/f2c7a4f2b3b504ce797eea3c63e33af2b09fcd87))

## [2.6.0](https://github.com/lamngockhuong/termote/compare/v2.5.0...v2.6.0) (2026-10-22)


### Features

* **pwa:** a newer release marks the header's menu, not only Settings ([#527](https://github.com/lamngockhuong/termote/issues/527)) ([8b8a693](https://github.com/lamngockhuong/termote/commit/8b8a693b896cc0ce1dcfd3efb02c0ced443803ac))
* **pwa:** Delete on a CSV range clears every cell of it, as one edit ([#528](https://github.com/lamngockhuong/termote/issues/528)) ([9a87b53](https://github.com/lamngockhuong/termote/commit/9a87b5357dffe263678173de83ae7a7e7d4ed5b9))

## [2.5.0](https://github.com/lamngockhuong/termote/compare/v2.4.0...v2.5.0) (2026-10-22)


### Features

* **pwa:** a click selects a CSV cell, a double click opens it ([#520](https://github.com/lamngockhuong/termote/issues/520)) ([0ab1af1](https://github.com/lamngockhuong/termote/commit/0ab1af1dfeab7f3b17de720ec3042b26d3388239)), closes [#482](https://github.com/lamngockhuong/termote/issues/482)
* **pwa:** a paste onto a CSV range fills it with the block, as a spreadsheet does ([#525](https://github.com/lamngockhuong/termote/issues/525)) ([dcb4e0a](https://github.com/lamngockhuong/termote/commit/dcb4e0a87b45d58f2bbb07e20fbeee9dc550ac9b))
* **pwa:** find in the CSV table ([#516](https://github.com/lamngockhuong/termote/issues/516)) ([f33a95e](https://github.com/lamngockhuong/termote/commit/f33a95e95fca5232fe25a3d40eeb30fbfc5e1ad1)), closes [#482](https://github.com/lamngockhuong/termote/issues/482)
* **pwa:** hide columns of the CSV table ([#515](https://github.com/lamngockhuong/termote/issues/515)) ([736b27d](https://github.com/lamngockhuong/termote/commit/736b27d75fe2d55d419df4e97ccad0c883a31f38)), closes [#482](https://github.com/lamngockhuong/termote/issues/482)
* **pwa:** insert, delete and rename columns of the CSV table ([#517](https://github.com/lamngockhuong/termote/issues/517)) ([2d0f203](https://github.com/lamngockhuong/termote/commit/2d0f20335122ac5ae2a115eb7a811232842fbff8)), closes [#482](https://github.com/lamngockhuong/termote/issues/482)
* **pwa:** pin the first column of the CSV table ([#514](https://github.com/lamngockhuong/termote/issues/514)) ([4e7b354](https://github.com/lamngockhuong/termote/commit/4e7b354f87783a6fe1fbcf6d72a84d6aa91dd415)), closes [#482](https://github.com/lamngockhuong/termote/issues/482)
* **pwa:** select a range of the CSV table, copy it and paste a block ([#518](https://github.com/lamngockhuong/termote/issues/518)) ([362699e](https://github.com/lamngockhuong/termote/commit/362699e903772232a52629642f9811fa4bb6f8e9)), closes [#482](https://github.com/lamngockhuong/termote/issues/482)
* **pwa:** spreadsheet keys in the CSV table: Home/End, type to edit, Delete clears ([#513](https://github.com/lamngockhuong/termote/issues/513)) ([8a338e7](https://github.com/lamngockhuong/termote/commit/8a338e7f2ab23a67748d7c64d912321ea362735a)), closes [#482](https://github.com/lamngockhuong/termote/issues/482)


### Bug Fixes

* **container:** mount a workspace typed in another case by its own name ([#521](https://github.com/lamngockhuong/termote/issues/521)) ([9421526](https://github.com/lamngockhuong/termote/commit/9421526514e461135d682d7623191c81530a9b44))
* harden the git hooks, the overview's names and the Zellij socket dir ([#504](https://github.com/lamngockhuong/termote/issues/504)) ([64e5c9c](https://github.com/lamngockhuong/termote/commit/64e5c9cb5f939c622aeafe15dfa42fb9d45445ce))
* **hooks:** stop a manual lefthook run from replacing the guarded hooks ([#509](https://github.com/lamngockhuong/termote/issues/509)) ([639a4e4](https://github.com/lamngockhuong/termote/commit/639a4e420c3919c63a0a14fa2692b318d61d6dab))
* **pwa:** Cmd+C and Cmd+V on the CSV table work on macOS ([#522](https://github.com/lamngockhuong/termote/issues/522)) ([c6304bc](https://github.com/lamngockhuong/termote/commit/c6304bccf6fc6840ebf57fe4d3980d0ca3345d35))
* run the git hooks test on macOS, and say which Zellij socket dir can be group-writable ([#519](https://github.com/lamngockhuong/termote/issues/519)) ([b7cd13b](https://github.com/lamngockhuong/termote/commit/b7cd13b9542fb046d0e6660ee221daaead5532cc))
* send the saved password to the native Windows server over its pipe only, and harden the Windows checks and hooks ([#507](https://github.com/lamngockhuong/termote/issues/507)) ([34daf64](https://github.com/lamngockhuong/termote/commit/34daf6498b1233a3e480cd5c857485f9f486a26a))
* show hidden characters in group, tab and session names, and confirm the Zellij socket dir chmod ([#510](https://github.com/lamngockhuong/termote/issues/510)) ([027c36d](https://github.com/lamngockhuong/termote/commit/027c36d37c1c769075350d6fc2921a3c951afccf))
* tell the container's port from the native server's on Windows, refuse ( ) in hook file names, and document the Windows sign-in link and --no-auth ([#511](https://github.com/lamngockhuong/termote/issues/511)) ([5f2f1d1](https://github.com/lamngockhuong/termote/commit/5f2f1d1eb61ad8c21f954fb9f4bd0d145ba86b97))
* three flaky tests, one of them a queue card that lost its answer ([#526](https://github.com/lamngockhuong/termote/issues/526)) ([d42b5a7](https://github.com/lamngockhuong/termote/commit/d42b5a7ac120585cc81fc9ef184b2bc86cb66904))

## [2.4.0](https://github.com/lamngockhuong/termote/compare/v2.3.0...v2.4.0) (2026-10-19)


### Features

* pin the agent filter under a one-line current session in the phone's sessions sheet ([#493](https://github.com/lamngockhuong/termote/issues/493)) ([ccff514](https://github.com/lamngockhuong/termote/commit/ccff51454ef295c7734b17bcbe9dc1a7f777c914))
* search sessions in the sidebar, sessions sheet and agent overview ([#492](https://github.com/lamngockhuong/termote/issues/492)) ([172ebcf](https://github.com/lamngockhuong/termote/commit/172ebcf5154fde6ce8b47aea116a8ca4125b43c0))


### Bug Fixes

* **herdr:** strip .exe from pane process names on Windows ([#468](https://github.com/lamngockhuong/termote/issues/468)) ([#494](https://github.com/lamngockhuong/termote/issues/494)) ([9807e86](https://github.com/lamngockhuong/termote/commit/9807e8665204fcab91c9bddb0a036fbb91e3a233))
* keep the home dir's place when --workspace differs from it only in case ([#495](https://github.com/lamngockhuong/termote/issues/495)) ([c6a9fea](https://github.com/lamngockhuong/termote/commit/c6a9fea6fb315c5f2850f889e0126f6da973fede))
* **pwa:** image viewer keeps its place on resize and returns focus on a new URL ([#498](https://github.com/lamngockhuong/termote/issues/498)) ([caebe23](https://github.com/lamngockhuong/termote/commit/caebe234873410d2f45082baae488f3b19209399)), closes [#422](https://github.com/lamngockhuong/termote/issues/422)
* **pwa:** keep focus in a Mermaid block when its diagram can no longer show ([#502](https://github.com/lamngockhuong/termote/issues/502)) ([9b782ec](https://github.com/lamngockhuong/termote/commit/9b782ec43744f869857418183e61636024b5213d)), closes [#501](https://github.com/lamngockhuong/termote/issues/501)
* **pwa:** keep focus in the image preview when a new image fails to decode ([#500](https://github.com/lamngockhuong/termote/issues/500)) ([66a0af7](https://github.com/lamngockhuong/termote/commit/66a0af7fd00979f8ac515d8b1319954e8d4eca8b)), closes [#422](https://github.com/lamngockhuong/termote/issues/422)
* **server:** keep waiting for a Codex paste while it is still arriving ([#410](https://github.com/lamngockhuong/termote/issues/410)) ([#503](https://github.com/lamngockhuong/termote/issues/503)) ([4aa1c46](https://github.com/lamngockhuong/termote/commit/4aa1c46f3647ca28a696cc024ebb28635105e89d))
* trust Windows local peers and the CLI pipe by identity, not by a PID or session ([#484](https://github.com/lamngockhuong/termote/issues/484)) ([f731729](https://github.com/lamngockhuong/termote/commit/f7317299468ef774fddad8a462533e8705c660ff))

## [2.3.0](https://github.com/lamngockhuong/termote/compare/v2.2.0...v2.3.0) (2026-10-17)


### Features

* fold &lt;details&gt; and &lt;summary&gt; blocks in the Markdown preview ([#485](https://github.com/lamngockhuong/termote/issues/485)) ([5b9e785](https://github.com/lamngockhuong/termote/commit/5b9e7857c7e7807666acaa5889aec631e55a1b7b))
* make the owl logo blink like the intro video's ([#487](https://github.com/lamngockhuong/termote/issues/487)) ([a971bb3](https://github.com/lamngockhuong/termote/commit/a971bb39151421d44c7617a3e65cc9aa62d8ebe4))

## [2.2.0](https://github.com/lamngockhuong/termote/compare/v2.1.0...v2.2.0) (2026-10-16)


### Features

* choose the lines a wrapped table cell shows and edit cells in place ([#481](https://github.com/lamngockhuong/termote/issues/481)) ([735d402](https://github.com/lamngockhuong/termote/commit/735d4027025cdf780c6cbc947677a5b47173f687))
* show each agent's context share and its Codex account's rate limits ([#478](https://github.com/lamngockhuong/termote/issues/478)) ([8c4538d](https://github.com/lamngockhuong/termote/commit/8c4538d5d32b5449877e2468c4184ac90f410523))
* start the Herdr server when a page opens and nothing answers its socket ([#480](https://github.com/lamngockhuong/termote/issues/480)) ([f3a0334](https://github.com/lamngockhuong/termote/commit/f3a03347f4fc1d611943652bd588c558c7f8ca80))


### Bug Fixes

* close nine security gaps in Zellij, the peer check, git hooks and the PWA ([#483](https://github.com/lamngockhuong/termote/issues/483)) ([432d5c5](https://github.com/lamngockhuong/termote/commit/432d5c5fa7bd53577217b04d663c3b333bcbafe9))

## [2.1.0](https://github.com/lamngockhuong/termote/compare/v2.0.1...v2.1.0) (2026-10-15)


### Features

* add a Zellij backend (--mux zellij) ([#472](https://github.com/lamngockhuong/termote/issues/472)) ([ebfc000](https://github.com/lamngockhuong/termote/commit/ebfc0002dc56dbafd38ce25ea590dfe3d97d696e))
* add an agent overview with a queue of waiting dialogs ([#475](https://github.com/lamngockhuong/termote/issues/475)) ([fb69f1a](https://github.com/lamngockhuong/termote/commit/fb69f1abbf2361f75808ba1cd7a72e15bcdede34))
* keep Files and Changes tabs and unsaved drafts when the app closes ([#477](https://github.com/lamngockhuong/termote/issues/477)) ([186b27b](https://github.com/lamngockhuong/termote/commit/186b27beb37a2490421e5dc386a0844131d9c2e5))
* show each agent's history, its subagents and a log of status changes in the overview ([#476](https://github.com/lamngockhuong/termote/issues/476)) ([d6ef508](https://github.com/lamngockhuong/termote/commit/d6ef5081ffb32e560d99ee6d73505abbcda26231))

## [2.0.1](https://github.com/lamngockhuong/termote/compare/v2.0.0...v2.0.1) (2026-10-13)


### Bug Fixes

* harden view-only Files, session pairing, the devices store and the local-user check ([#473](https://github.com/lamngockhuong/termote/issues/473)) ([bf9f870](https://github.com/lamngockhuong/termote/commit/bf9f8706294fdd6b967a1746d59ebf6a1fdc94b5))
* hide sensitive files' tool results from view-only clients, and three smaller security fixes ([#470](https://github.com/lamngockhuong/termote/issues/470)) ([4e0e539](https://github.com/lamngockhuong/termote/commit/4e0e5395145d5938bf05290d882e2399a0b7dfbe))

## [2.0.0](https://github.com/lamngockhuong/termote/compare/v1.20.0...v2.0.0) (2026-10-12)


### ⚠ BREAKING CHANGES

* **server:** isolation headers, refuse local connections of other OS users ([#440](https://github.com/lamngockhuong/termote/issues/440))

### Features

* CLI over a local socket, and sign the browser in from `termote url --open` ([#446](https://github.com/lamngockhuong/termote/issues/446)) ([3134064](https://github.com/lamngockhuong/termote/commit/31340644146cceffadde40501cd537a8fffaf71f))
* Codex built-ins after / and skills after $ in the Chat view ([#291](https://github.com/lamngockhuong/termote/issues/291)) ([#451](https://github.com/lamngockhuong/termote/issues/451)) ([4f5df25](https://github.com/lamngockhuong/termote/commit/4f5df25f517231cd5b93f438ef2e8cb03948a34b))
* download a file from the Files view ([#457](https://github.com/lamngockhuong/termote/issues/457)) ([#463](https://github.com/lamngockhuong/termote/issues/463)) ([eb73658](https://github.com/lamngockhuong/termote/commit/eb736584f62b5ce8f6a01dd4573d0bc88a98370e))
* list and sign out the browsers signed in with the password ([#443](https://github.com/lamngockhuong/termote/issues/443)) ([c90aaee](https://github.com/lamngockhuong/termote/commit/c90aaeee0b363dc160d35a50cb069b5155b11751))
* **pwa:** redesign the About sheet, with a shortcut to Updates ([#449](https://github.com/lamngockhuong/termote/issues/449)) ([58b6bb0](https://github.com/lamngockhuong/termote/commit/58b6bb053ab4be662c24cf56fa630c21c505a904))
* rename or move a file in the Files view ([#456](https://github.com/lamngockhuong/termote/issues/456)) ([#458](https://github.com/lamngockhuong/termote/issues/458)) ([17d3f5f](https://github.com/lamngockhuong/termote/commit/17d3f5ffe8d3f19276c5ece83f911bd1d7424455))
* run lint, format and vet in git hooks before commit and push ([#459](https://github.com/lamngockhuong/termote/issues/459)) ([#460](https://github.com/lamngockhuong/termote/issues/460)) ([55b2b67](https://github.com/lamngockhuong/termote/commit/55b2b67890e4c5ac1536a2d71a0080ba59363f65))
* **server:** isolation headers, refuse local connections of other OS users ([#440](https://github.com/lamngockhuong/termote/issues/440)) ([fb3f16d](https://github.com/lamngockhuong/termote/commit/fb3f16d855d4616288e53e69a2455730f3263f32))
* **video:** feature intro video, on the homepage and in the READMEs ([#461](https://github.com/lamngockhuong/termote/issues/461)) ([b4e64bf](https://github.com/lamngockhuong/termote/commit/b4e64bf14d8744e8b4a11f8e535ea1e22c65012b))


### Bug Fixes

* E2E tests that fail now and then on CI (rename, $skill, deep link reload) ([#462](https://github.com/lamngockhuong/termote/issues/462)) ([046d4be](https://github.com/lamngockhuong/termote/commit/046d4bec1f687a137e0ac49524d672c24f9f94a8))
* hide paste tags in a Chat message sent with images ([#464](https://github.com/lamngockhuong/termote/issues/464)) ([882e32b](https://github.com/lamngockhuong/termote/commit/882e32b0d9270209f540e6b012836605f04e3c4d))
* **pwa:** keep a long workspace name from scrolling the sidebar sideways ([#445](https://github.com/lamngockhuong/termote/issues/445)) ([821f69a](https://github.com/lamngockhuong/termote/commit/821f69a263a5bdb1d978cce483430723b66aeafd))
* **pwa:** keep the Chat view's copy button inside a one-line code block on touch screens ([#450](https://github.com/lamngockhuong/termote/issues/450)) ([bba9808](https://github.com/lamngockhuong/termote/commit/bba9808b4e46e44ca88ba9e5d99ebdfc33871366))
* **pwa:** show the fullscreen button only where the browser can go fullscreen ([#444](https://github.com/lamngockhuong/termote/issues/444)) ([9798401](https://github.com/lamngockhuong/termote/commit/97984012286b360afa33f15671a6cbf6eb1f4ca8))
* show a Chat message sent with many images ([#466](https://github.com/lamngockhuong/termote/issues/466)) ([3724341](https://github.com/lamngockhuong/termote/commit/3724341267fd65f265d8d33c919c7725da57ced2))
* Windows test findings (psmux names and Chat paste, Codex /model and long pastes, junction skills, --no-auth warning) ([#465](https://github.com/lamngockhuong/termote/issues/465)) ([85691d1](https://github.com/lamngockhuong/termote/commit/85691d1a6d0c1886520c8235dbb90c6a999367a0)), closes [#448](https://github.com/lamngockhuong/termote/issues/448)

## [1.20.0](https://github.com/lamngockhuong/termote/compare/v1.19.0...v1.20.0) (2026-10-10)


### Features

* **cli:** pair devices and list or revoke them from the terminal ([#236](https://github.com/lamngockhuong/termote/issues/236)) ([#430](https://github.com/lamngockhuong/termote/issues/430)) ([ca19d8b](https://github.com/lamngockhuong/termote/commit/ca19d8b4d2b68ba00df83cdea8c52add25eee05a))
* copy terminal text (Select text sheet, Ctrl+Shift+C, copy on select) ([#434](https://github.com/lamngockhuong/termote/issues/434)) ([0ce9268](https://github.com/lamngockhuong/termote/commit/0ce92689d5176ebed09d5e5d54d56ac0ba431c64))
* Prompt Owl brand across the app, sign-in pages, website and READMEs ([#439](https://github.com/lamngockhuong/termote/issues/439)) ([2e4d78c](https://github.com/lamngockhuong/termote/commit/2e4d78cc67602a09ef113ed173e1214d1d3dcdc3))
* **pwa:** compact keyboard toolbar with a pinned Extra keys button ([#435](https://github.com/lamngockhuong/termote/issues/435)) ([2018fc2](https://github.com/lamngockhuong/termote/commit/2018fc2adbbc3131c440c264bc8deb2e88a30fc9))
* **pwa:** remember each pane's view and side panel across tab switches ([#437](https://github.com/lamngockhuong/termote/issues/437)) ([6386f65](https://github.com/lamngockhuong/termote/commit/6386f650b5a1943f50fc3ca175deb93a516068c8))
* **pwa:** view-only role and Settings &gt; Devices ([#236](https://github.com/lamngockhuong/termote/issues/236)) ([#431](https://github.com/lamngockhuong/termote/issues/431)) ([f3eec78](https://github.com/lamngockhuong/termote/commit/f3eec7815026a2ab81ae40bf38c6796c0da144d1))
* **server:** pair devices and enforce a view-only role ([#236](https://github.com/lamngockhuong/termote/issues/236)) ([#428](https://github.com/lamngockhuong/termote/issues/428)) ([d8130bc](https://github.com/lamngockhuong/termote/commit/d8130bc65ff0d512e6aad2ed6801667da9b99d2f))
* time-limited paired devices, cascade revoke, audit log and security model docs ([#436](https://github.com/lamngockhuong/termote/issues/436)) ([706effd](https://github.com/lamngockhuong/termote/commit/706effddb133392beaa3d8c72c62cd3f785998ca))


### Bug Fixes

* hardening from a security review (Go stdlib, action pins, secret scan, bidi names, katex) ([#427](https://github.com/lamngockhuong/termote/issues/427)) ([f4c82c0](https://github.com/lamngockhuong/termote/commit/f4c82c07221dab87406c3f22033564a7d3958e20))
* **pwa:** spin the Working filter icon, centred ([#433](https://github.com/lamngockhuong/termote/issues/433)) ([dc2570a](https://github.com/lamngockhuong/termote/commit/dc2570aee4326085d6061eb457d1c58e041d9c2f))
* **server:** wait for the agent's redraw before refusing a Chat message ([#414](https://github.com/lamngockhuong/termote/issues/414)) ([#438](https://github.com/lamngockhuong/termote/issues/438)) ([17d27b8](https://github.com/lamngockhuong/termote/commit/17d27b830266c65fc8caf765e46565eacfadf2f5))
* **server:** wait for the prompt's git after the start's C-c on Windows ([#409](https://github.com/lamngockhuong/termote/issues/409)) ([#426](https://github.com/lamngockhuong/termote/issues/426)) ([d493348](https://github.com/lamngockhuong/termote/commit/d493348995c74da2ea98762648ec928e32338232))

## [1.19.0](https://github.com/lamngockhuong/termote/compare/v1.18.0...v1.19.0) (2026-10-09)


### Features

* **pwa:** draw Mermaid diagrams in the Markdown preview ([#352](https://github.com/lamngockhuong/termote/issues/352)) ([#417](https://github.com/lamngockhuong/termote/issues/417)) ([39a9aa3](https://github.com/lamngockhuong/termote/commit/39a9aa38e45a05634da464804c28ba7b999cbc6a))
* **pwa:** open images and diagrams full screen with zoom ([#353](https://github.com/lamngockhuong/termote/issues/353)) ([#420](https://github.com/lamngockhuong/termote/issues/420)) ([faff841](https://github.com/lamngockhuong/termote/commit/faff841fcb8549c3221546bc32c57c4fcc272558))
* **server:** Codex Chat view on Windows (psmux, Herdr) ([#295](https://github.com/lamngockhuong/termote/issues/295)) ([#415](https://github.com/lamngockhuong/termote/issues/415)) ([49a970d](https://github.com/lamngockhuong/termote/commit/49a970d204e6751e8d896fcb58795c5e22665524))


### Bug Fixes

* **pwa:** say why reordering is off while the list is sorted or filtered ([#419](https://github.com/lamngockhuong/termote/issues/419)) ([f35167a](https://github.com/lamngockhuong/termote/commit/f35167afde42b7f04988c16f6e28d89acb8636bf))
* **server:** start succeeds while the backend is down, Windows service logs ([#418](https://github.com/lamngockhuong/termote/issues/418)) ([797d748](https://github.com/lamngockhuong/termote/commit/797d748a6e67fa71042873222822361a24fc810f))

## [1.18.0](https://github.com/lamngockhuong/termote/compare/v1.17.0...v1.18.0) (2026-10-09)


### Features

* reorder tabs and Herdr workspaces ([#360](https://github.com/lamngockhuong/termote/issues/360)) ([#402](https://github.com/lamngockhuong/termote/issues/402)) ([493cd03](https://github.com/lamngockhuong/termote/commit/493cd032fe91690ab203c0ae7922df63b2db59dd))


### Bug Fixes

* **install:** accept the trash and uploads dirs uninstall leaves on Windows ([#403](https://github.com/lamngockhuong/termote/issues/403)) ([fc5f67b](https://github.com/lamngockhuong/termote/commit/fc5f67b205d5d06cd61f7e1235e53ebf52b314e7))
* **pwa:** CSV preview and Copy path over a diff in Changes ([#412](https://github.com/lamngockhuong/termote/issues/412)) ([dd49651](https://github.com/lamngockhuong/termote/commit/dd496511d1639e036d8e52e9148e3149c74a5bd8))
* **pwa:** phone layout fixes for menus, the sessions sheet and iOS home-screen apps ([#405](https://github.com/lamngockhuong/termote/issues/405)) ([a981205](https://github.com/lamngockhuong/termote/commit/a98120534bc96fac77d3c2ea538ae9bd59735125))
* **pwa:** reload into the new version when the new worker never takes over ([#407](https://github.com/lamngockhuong/termote/issues/407)) ([b20ba3b](https://github.com/lamngockhuong/termote/commit/b20ba3bb9647d5dc02a97f4a42ce278b4e8b38b0))

## [1.17.0](https://github.com/lamngockhuong/termote/compare/v1.16.0...v1.17.0) (2026-10-08)


### Features

* create, open and remove Herdr git worktree workspaces ([#355](https://github.com/lamngockhuong/termote/issues/355)) ([#392](https://github.com/lamngockhuong/termote/issues/392)) ([0ac4943](https://github.com/lamngockhuong/termote/commit/0ac4943e18a8890da76a9bf362bb79d518ac71dc))
* **pwa:** open diffs in tabs in the Changes view ([#385](https://github.com/lamngockhuong/termote/issues/385)) ([#397](https://github.com/lamngockhuong/termote/issues/397)) ([aeff4d6](https://github.com/lamngockhuong/termote/commit/aeff4d657e3247bc674b05b7cfecf94d8e877ccd))
* **pwa:** open files in tabs in the Files view ([#385](https://github.com/lamngockhuong/termote/issues/385)) ([#396](https://github.com/lamngockhuong/termote/issues/396)) ([e92c566](https://github.com/lamngockhuong/termote/commit/e92c5660e0bf75387ca9ca567bddd70f4334c277))
* **pwa:** resize and wrap table columns, open a row as a record ([#386](https://github.com/lamngockhuong/termote/issues/386)) ([#400](https://github.com/lamngockhuong/termote/issues/400)) ([a69beb3](https://github.com/lamngockhuong/termote/commit/a69beb3763ee689677d6892a53d041f87c1dbc23))
* show tool calls in the Chat view as cards on a timeline ([#387](https://github.com/lamngockhuong/termote/issues/387)) ([aee02c3](https://github.com/lamngockhuong/termote/commit/aee02c32d910462dd1dc59aad5d0796453d0b3e0))
* start Claude Code in an idle Herdr pane on Windows ([#357](https://github.com/lamngockhuong/termote/issues/357)) ([#391](https://github.com/lamngockhuong/termote/issues/391)) ([2a93268](https://github.com/lamngockhuong/termote/commit/2a93268edb2404a91cb0c8d23ef71d15c0bfde2b))


### Bug Fixes

* **pwa:** keep the group menu visible next to a long group name ([#394](https://github.com/lamngockhuong/termote/issues/394)) ([5ed54e8](https://github.com/lamngockhuong/termote/commit/5ed54e8c895ea5ec8292608f5faaef73a9372096))
* **pwa:** soften text and background contrast in every UI style ([#389](https://github.com/lamngockhuong/termote/issues/389)) ([5eb6ec2](https://github.com/lamngockhuong/termote/commit/5eb6ec2b1acfdfa5d95e49e569c7ae0fae554c00))
* **server:** report a Chat message unsent when Enter leaves a draft ([#399](https://github.com/lamngockhuong/termote/issues/399)) ([94ee888](https://github.com/lamngockhuong/termote/commit/94ee8884829a8fcaa681e7261ca1fde636a863ff))

## [1.16.0](https://github.com/lamngockhuong/termote/compare/v1.15.0...v1.16.0) (2026-10-08)


### Features

* edit CSV and TSV cells in the table, reapplied after a conflict ([#373](https://github.com/lamngockhuong/termote/issues/373), part 2) ([#383](https://github.com/lamngockhuong/termote/issues/383)) ([247e647](https://github.com/lamngockhuong/termote/commit/247e6471c28ce6c14baa491957183530ea716252))
* notify when an agent needs the user, with Web Push ([#358](https://github.com/lamngockhuong/termote/issues/358)) ([#379](https://github.com/lamngockhuong/termote/issues/379)) ([6c6d338](https://github.com/lamngockhuong/termote/commit/6c6d338bb5aad99570f7e00c318cfe659f7cd8ec))
* show CSV and TSV files as a table in Files ([#373](https://github.com/lamngockhuong/termote/issues/373), part 1) ([#381](https://github.com/lamngockhuong/termote/issues/381)) ([08d432d](https://github.com/lamngockhuong/termote/commit/08d432d7c78351f6378a174457198411d4304dcf))
* show each pane's foreground process and name it when closing ([#363](https://github.com/lamngockhuong/termote/issues/363)) ([#375](https://github.com/lamngockhuong/termote/issues/375)) ([d937a90](https://github.com/lamngockhuong/termote/commit/d937a904f35c0fd4ec104ff00216e6ff9e22b06c))
* start Claude Code or Codex in an idle Herdr pane ([#357](https://github.com/lamngockhuong/termote/issues/357)) ([#384](https://github.com/lamngockhuong/termote/issues/384)) ([2d0c087](https://github.com/lamngockhuong/termote/commit/2d0c08772ed6e14738a02f750a75653f71d2fb3b))

## [1.15.0](https://github.com/lamngockhuong/termote/compare/v1.14.0...v1.15.0) (2026-10-07)


### Features

* create, rename and close tmux sessions and Herdr workspaces ([#354](https://github.com/lamngockhuong/termote/issues/354), part 2) ([#374](https://github.com/lamngockhuong/termote/issues/374)) ([cbf7cdb](https://github.com/lamngockhuong/termote/commit/cbf7cdb4c83e6fa450923490cb5e105a7036eee1))
* list every tmux session as a group ([#354](https://github.com/lamngockhuong/termote/issues/354), part 1) ([#370](https://github.com/lamngockhuong/termote/issues/370)) ([48c85cc](https://github.com/lamngockhuong/termote/commit/48c85ccc7df2ab6f17d521a024f40eef0c1c8abc))


### Bug Fixes

* stop a Windows dev server whose binary go build moved aside ([#372](https://github.com/lamngockhuong/termote/issues/372)) ([458a607](https://github.com/lamngockhuong/termote/commit/458a607432251d6852c2663ae58cf55d7ccf7a87))

## [1.14.0](https://github.com/lamngockhuong/termote/compare/v1.13.0...v1.14.0) (2026-10-06)


### Features

* reload banner after an update, Settings &gt; Updates for the server ([#367](https://github.com/lamngockhuong/termote/issues/367)) ([140d627](https://github.com/lamngockhuong/termote/commit/140d6275ab5df01ef65036cf32ccd1f982cd57ac))

## [1.13.0](https://github.com/lamngockhuong/termote/compare/v1.12.3...v1.13.0) (2026-10-06)


### Features

* find a file, filter Changes, delete into a trash with Undo ([#364](https://github.com/lamngockhuong/termote/issues/364)) ([a4ca8fe](https://github.com/lamngockhuong/termote/commit/a4ca8fe964261a4ee8bc9d19d3979647528b63ab))

## [1.12.3](https://github.com/lamngockhuong/termote/compare/v1.12.2...v1.12.3) (2026-10-06)


### Bug Fixes

* clean up fully on uninstall and add --purge ([#346](https://github.com/lamngockhuong/termote/issues/346)) ([a52c6f1](https://github.com/lamngockhuong/termote/commit/a52c6f1259947ea350b441f92685e2beb93f630e))
* New file and save follow-ups (errors, Open it, write slots, late replies, junctions) ([#349](https://github.com/lamngockhuong/termote/issues/349)) ([5216a30](https://github.com/lamngockhuong/termote/commit/5216a30fd2ab1a64e90d83640e267233be1e0793))

## [1.12.2](https://github.com/lamngockhuong/termote/compare/v1.12.1...v1.12.2) (2026-10-06)


### Bug Fixes

* report a failed snapshot read instead of crashing on its error body ([#344](https://github.com/lamngockhuong/termote/issues/344)) ([e98ec49](https://github.com/lamngockhuong/termote/commit/e98ec496be11f605f6cfe65f13bad1ef872ad720))

## [1.12.1](https://github.com/lamngockhuong/termote/compare/v1.12.0...v1.12.1) (2026-10-05)


### Bug Fixes

* install and update the newest published release, not the newest tag ([#341](https://github.com/lamngockhuong/termote/issues/341)) ([937cdaf](https://github.com/lamngockhuong/termote/commit/937cdaf203f79b70eac1b783d09110ca5ed7b328))

## [1.12.0](https://github.com/lamngockhuong/termote/compare/v1.11.0...v1.12.0) (2026-10-05)


### Features

* create a text file from the Files view ([#333](https://github.com/lamngockhuong/termote/issues/333)) ([ef03fbf](https://github.com/lamngockhuong/termote/commit/ef03fbfcc459d78ac92bd055ab59abe2261c583e))

## [1.11.0](https://github.com/lamngockhuong/termote/compare/v1.10.0...v1.11.0) (2026-10-05)


### Features

* edit a text file in the Files and Changes views ([#328](https://github.com/lamngockhuong/termote/issues/328)) ([bf9e6ed](https://github.com/lamngockhuong/termote/commit/bf9e6ede8f17d2e1e10d3abe79961c4273563a78))


### Bug Fixes

* compare the update check with the running version, and refuse to update a service running another binary ([#332](https://github.com/lamngockhuong/termote/issues/332)) ([9a58bd1](https://github.com/lamngockhuong/termote/commit/9a58bd1de1a9e914c0f43a0e97efd88c0f7ecc59))

## [1.10.0](https://github.com/lamngockhuong/termote/compare/v1.9.0...v1.10.0) (2026-10-05)


### Features

* sign releases and remove the Tailscale mapping when the server stops ([#327](https://github.com/lamngockhuong/termote/issues/327)) ([add0d3a](https://github.com/lamngockhuong/termote/commit/add0d3a3bbecb1d209f779e4aff02ffdef7528f7))

## [1.9.0](https://github.com/lamngockhuong/termote/compare/v1.8.1...v1.9.0) (2026-10-05)


### Features

* show images in the Files and Changes views ([#319](https://github.com/lamngockhuong/termote/issues/319)) ([701fad3](https://github.com/lamngockhuong/termote/commit/701fad3934f6a8bf30698a2a5212bc561222c394))


### Bug Fixes

* clean every terminal paste, add logout, and harden image limits, file reads and the CLI password check ([#325](https://github.com/lamngockhuong/termote/issues/325)) ([604101f](https://github.com/lamngockhuong/termote/commit/604101f0023c55e454400772385b0e469b5f6dc5))
* harden the stream deadline, git transports, tmux tab names and CI tokens ([#322](https://github.com/lamngockhuong/termote/issues/322)) ([9fb9c4e](https://github.com/lamngockhuong/termote/commit/9fb9c4e920eaf7b57bd0ea67256c1f581138dcaa))
* **pwa:** keep the caret where typing left it after picking a slash command ([#323](https://github.com/lamngockhuong/termote/issues/323)) ([22ee2de](https://github.com/lamngockhuong/termote/commit/22ee2de581dfd26a374f36eea1e74b3f7a0c6a90))
* **pwa:** stop waiting forever when the network drops large replies ([#321](https://github.com/lamngockhuong/termote/issues/321)) ([505b089](https://github.com/lamngockhuong/termote/commit/505b0890431620302720864c0b61ef1c88bbd4bd))
* re-check the agent before a text paste, refuse foreign login origins, keep container passwords out of logs, harden CI ([#324](https://github.com/lamngockhuong/termote/issues/324)) ([467db4c](https://github.com/lamngockhuong/termote/commit/467db4ce4332786cd944cafe44d5f30c1316b47d))

## [1.8.1](https://github.com/lamngockhuong/termote/compare/v1.8.0...v1.8.1) (2026-10-04)


### Bug Fixes

* **pwa:** fit the desktop header and sidebar to the iPad status bar and window ([#314](https://github.com/lamngockhuong/termote/issues/314)) ([d2e300f](https://github.com/lamngockhuong/termote/commit/d2e300fd3f26e1758a5eea2573ba3e218af7f446))
* sign in from an iOS home-screen app with a login form ([#318](https://github.com/lamngockhuong/termote/issues/318)) ([4b37124](https://github.com/lamngockhuong/termote/commit/4b37124bfadba4934539599153bda2c5aa93fe74))

## [1.8.0](https://github.com/lamngockhuong/termote/compare/v1.7.1...v1.8.0) (2026-10-03)


### Features

* attach images from the PWA to the terminal ([#241](https://github.com/lamngockhuong/termote/issues/241), part 1) ([#310](https://github.com/lamngockhuong/termote/issues/310)) ([043031f](https://github.com/lamngockhuong/termote/commit/043031fe4b49520b2f47f1003aa9156ebfc0776b))
* attach images to a Chat view message ([#241](https://github.com/lamngockhuong/termote/issues/241), part 2) ([#312](https://github.com/lamngockhuong/termote/issues/312)) ([1534caf](https://github.com/lamngockhuong/termote/commit/1534caf6fafe8af4691d30d76719639116276349))


### Bug Fixes

* **pwa:** keep the Settings header below the iOS status bar ([#313](https://github.com/lamngockhuong/termote/issues/313)) ([248ee4a](https://github.com/lamngockhuong/termote/commit/248ee4aaed112df0ad3d8d34504da817d868f0ce))

## [1.7.1](https://github.com/lamngockhuong/termote/compare/v1.7.0...v1.7.1) (2026-10-03)


### Bug Fixes

* harden the server, CLI, PWA and release pipeline found by a security review ([#306](https://github.com/lamngockhuong/termote/issues/306)) ([ac3fd35](https://github.com/lamngockhuong/termote/commit/ac3fd35f890955626676bc22c463bb3a17d552db))
* **server:** log failed logins and rate-limit each IPv6 /64 ([#309](https://github.com/lamngockhuong/termote/issues/309)) ([daf0551](https://github.com/lamngockhuong/termote/commit/daf0551c79a26203fbff797bbea7ba3f64c5856a))

## [1.7.0](https://github.com/lamngockhuong/termote/compare/v1.6.0...v1.7.0) (2026-10-03)


### Features

* send a Content-Security-Policy and other security headers ([#303](https://github.com/lamngockhuong/termote/issues/303)) ([1ee6560](https://github.com/lamngockhuong/termote/commit/1ee656075eaf597bb458a7ab340990aa1c883120)), closes [#247](https://github.com/lamngockhuong/termote/issues/247)


### Bug Fixes

* read a permission dialog's No drawn over a wrapped row ([#302](https://github.com/lamngockhuong/termote/issues/302)) ([8c5582d](https://github.com/lamngockhuong/termote/commit/8c5582d832ddc55932af0e17217511cb773a616e))
* **server:** read a permission dialog's No drawn over a wrapped row ([8c5582d](https://github.com/lamngockhuong/termote/commit/8c5582d832ddc55932af0e17217511cb773a616e)), closes [#300](https://github.com/lamngockhuong/termote/issues/300) [#299](https://github.com/lamngockhuong/termote/issues/299)
* show a long dialog whole on its card instead of cutting it ([#298](https://github.com/lamngockhuong/termote/issues/298)) ([e6ebe3b](https://github.com/lamngockhuong/termote/commit/e6ebe3b173b7c15dcd5f1981644932b147447b82))

## [1.6.0](https://github.com/lamngockhuong/termote/compare/v1.5.1...v1.6.0) (2026-10-02)


### Features

* configurable Basic auth username ([3fddb81](https://github.com/lamngockhuong/termote/commit/3fddb814cc5298647632c5c90cccec90dbbfacc0))
* configurable Basic auth username ([#236](https://github.com/lamngockhuong/termote/issues/236)) ([#283](https://github.com/lamngockhuong/termote/issues/283)) ([3fddb81](https://github.com/lamngockhuong/termote/commit/3fddb814cc5298647632c5c90cccec90dbbfacc0))
* read-only Chat view for Codex panes ([#286](https://github.com/lamngockhuong/termote/issues/286)) ([7e5e5e5](https://github.com/lamngockhuong/termote/commit/7e5e5e51ceca2f5d168d2a316ac28b3026980149))
* send messages and answer approval dialogs in Codex panes ([#287](https://github.com/lamngockhuong/termote/issues/287)) ([cfee36b](https://github.com/lamngockhuong/termote/commit/cfee36bbe2de11be0f1ce2137affda6528f59a89))

## [1.5.1](https://github.com/lamngockhuong/termote/compare/v1.5.0...v1.5.1) (2026-10-02)


### Bug Fixes

* **herdr-plugin:** find termote outside Herdr's PATH and show why it fails ([#281](https://github.com/lamngockhuong/termote/issues/281)) ([eb4005b](https://github.com/lamngockhuong/termote/commit/eb4005b067e1257a2aa6ac66ba566796e07b9bb1))

## [1.5.0](https://github.com/lamngockhuong/termote/compare/v1.4.0...v1.5.0) (2026-10-02)


### Features

* Herdr plugin for Termote ([#235](https://github.com/lamngockhuong/termote/issues/235)) ([#279](https://github.com/lamngockhuong/termote/issues/279)) ([257247f](https://github.com/lamngockhuong/termote/commit/257247fa53ae82199e360de2b0a746b8da41e0f0))

## [1.4.0](https://github.com/lamngockhuong/termote/compare/v1.3.0...v1.4.0) (2026-10-02)


### Features

* answer AskUserQuestion options with previews and keep the terminal size under the Chat view ([#257](https://github.com/lamngockhuong/termote/issues/257)) ([8517548](https://github.com/lamngockhuong/termote/commit/851754808c1a12a7ecd80a197132d401a5cc4aac))
* answer AskUserQuestion with free text from the Chat view ([#267](https://github.com/lamngockhuong/termote/issues/267)) ([5c4ccb1](https://github.com/lamngockhuong/termote/commit/5c4ccb1e16ef2e72ecce0da0790cc72f65e98c02))
* answer multi-question AskUserQuestion wizards from the Chat view ([#254](https://github.com/lamngockhuong/termote/issues/254)) ([89521b2](https://github.com/lamngockhuong/termote/commit/89521b2e4a81386746df92e368d75a6638c664eb))
* **pwa:** Files and Changes views of a pane's directory ([#261](https://github.com/lamngockhuong/termote/issues/261)) ([2924cd7](https://github.com/lamngockhuong/termote/commit/2924cd776c05b34b1b8c31c09ebc845cc0637168))
* **pwa:** Markdown preview in the Files and Changes views ([adc6772](https://github.com/lamngockhuong/termote/commit/adc67728d345adaa8262417643bcefce1e49c794)), closes [#265](https://github.com/lamngockhuong/termote/issues/265)
* **pwa:** Markdown preview in the Files and Changes views ([#265](https://github.com/lamngockhuong/termote/issues/265)) ([#273](https://github.com/lamngockhuong/termote/issues/273)) ([adc6772](https://github.com/lamngockhuong/termote/commit/adc67728d345adaa8262417643bcefce1e49c794))
* **pwa:** one view menu button in the mobile header ([#269](https://github.com/lamngockhuong/termote/issues/269)) ([470c587](https://github.com/lamngockhuong/termote/commit/470c587e441232944126f393ef8d4d038cd28e2e))
* **pwa:** resize the desktop side panel, or maximize it over the main view ([dec2b27](https://github.com/lamngockhuong/termote/commit/dec2b27368965061d16ce087e27964a36fefdbe7)), closes [#272](https://github.com/lamngockhuong/termote/issues/272)
* **pwa:** resize the desktop side panel, or maximize it over the main view ([#272](https://github.com/lamngockhuong/termote/issues/272)) ([#277](https://github.com/lamngockhuong/termote/issues/277)) ([dec2b27](https://github.com/lamngockhuong/termote/commit/dec2b27368965061d16ce087e27964a36fefdbe7))
* **server:** list plugin commands and symlinked skills in slash suggestions ([4fde30d](https://github.com/lamngockhuong/termote/commit/4fde30d786cb69a944e6af27d478e3395a53c131)), closes [#271](https://github.com/lamngockhuong/termote/issues/271)
* **server:** list plugin commands and symlinked skills in slash suggestions ([#271](https://github.com/lamngockhuong/termote/issues/271)) ([#278](https://github.com/lamngockhuong/termote/issues/278)) ([4fde30d](https://github.com/lamngockhuong/termote/commit/4fde30d786cb69a944e6af27d478e3395a53c131))
* **server:** read-only files and git changes API for a pane's directory ([#260](https://github.com/lamngockhuong/termote/issues/260)) ([3b39893](https://github.com/lamngockhuong/termote/commit/3b39893ad654bc5324ea7e32071b0c14dc5400b0))
* slash command suggestions in the Chat composer ([#266](https://github.com/lamngockhuong/termote/issues/266)) ([#270](https://github.com/lamngockhuong/termote/issues/270)) ([2730577](https://github.com/lamngockhuong/termote/commit/27305774c667c5565f05ef36f43f4b7dab6d4aa2))


### Bug Fixes

* **pwa:** Markdown preview keeps its place, drops highlights no longer needed ([#276](https://github.com/lamngockhuong/termote/issues/276)) ([845ec8e](https://github.com/lamngockhuong/termote/commit/845ec8eed879cb394a9acdd8995999d8fa420aea)), closes [#274](https://github.com/lamngockhuong/termote/issues/274)
* **pwa:** Markdown preview keeps its place, drops highlights no longer needed ([#276](https://github.com/lamngockhuong/termote/issues/276)) ([4ed6ec5](https://github.com/lamngockhuong/termote/commit/4ed6ec5164a81cf98f24f27fbba9f5094912aab2)), closes [#274](https://github.com/lamngockhuong/termote/issues/274)
* **pwa:** sessions sheet, More menu toggle, font size only in the terminal ([#268](https://github.com/lamngockhuong/termote/issues/268)) ([5112498](https://github.com/lamngockhuong/termote/commit/51124986a3f02608006d42cd0c74346d8d0dbee0))

## [1.3.0](https://github.com/lamngockhuong/termote/compare/v1.2.0...v1.3.0) (2026-10-01)


### Features

* close a pane from the pane strip ([#253](https://github.com/lamngockhuong/termote/issues/253)) ([053a72d](https://github.com/lamngockhuong/termote/commit/053a72dd76e601aed6cab32c72a1a309a1d90b25))
* **pwa:** ask for confirmation before closing a session ([#251](https://github.com/lamngockhuong/termote/issues/251)) ([f58dad8](https://github.com/lamngockhuong/termote/commit/f58dad87daea7419f7c6f870c12bfb570587156e))
* **pwa:** filter the session sidebar by agent status ([#248](https://github.com/lamngockhuong/termote/issues/248)) ([e66eb4d](https://github.com/lamngockhuong/termote/commit/e66eb4da5cc8368a0131178f5e9d710940d623b1))


### Bug Fixes

* **pwa:** make the desktop sidebar open and close smoothly ([#250](https://github.com/lamngockhuong/termote/issues/250)) ([9f9bb56](https://github.com/lamngockhuong/termote/commit/9f9bb56ce968faf46e82a9821019e9135ade138d))

## [1.2.0](https://github.com/lamngockhuong/termote/compare/v1.1.0...v1.2.0) (2026-10-01)


### Features

* add a Chat view for panes running Claude Code ([#245](https://github.com/lamngockhuong/termote/issues/245)) ([d0247c7](https://github.com/lamngockhuong/termote/commit/d0247c732f3ed3d9c633b79f9b4de9eeacc3a9d7)), closes [#233](https://github.com/lamngockhuong/termote/issues/233)
* **pwa:** redesign the PWA interface with three selectable styles ([#239](https://github.com/lamngockhuong/termote/issues/239)) ([6de5c72](https://github.com/lamngockhuong/termote/commit/6de5c725338c34bff661f2e059bc1da3bcef1a3e)), closes [#232](https://github.com/lamngockhuong/termote/issues/232)
* zoom the font on herdr panes and let the PWA fit them to the device ([#243](https://github.com/lamngockhuong/termote/issues/243)) ([0bae739](https://github.com/lamngockhuong/termote/commit/0bae73944e8a7447a33f334606e14fde0e4cb9be))


### Bug Fixes

* **pwa:** make sheets, menus and native keys render correctly on iOS ([#242](https://github.com/lamngockhuong/termote/issues/242)) ([c5b9a7b](https://github.com/lamngockhuong/termote/commit/c5b9a7bdb2f423870c845f6a1b0f71ebd711c973))
* **pwa:** make touch scrolling follow the finger ([#244](https://github.com/lamngockhuong/termote/issues/244)) ([78ef5dc](https://github.com/lamngockhuong/termote/commit/78ef5dcad62cdf7c22cd0098b126330030fa6582))

## [1.1.0](https://github.com/lamngockhuong/termote/compare/v1.0.1...v1.1.0) (2026-09-29)


### Features

* run the herdr backend inside the container ([#231](https://github.com/lamngockhuong/termote/issues/231)) ([9bd1250](https://github.com/lamngockhuong/termote/commit/9bd12505494db1b8e9d998c90cb3817dc7fc932c))
* **server:** support the herdr backend on native Windows ([#229](https://github.com/lamngockhuong/termote/issues/229)) ([d464343](https://github.com/lamngockhuong/termote/commit/d464343af0610afac370c2c0dac77660ef9f5875))

## [1.0.1](https://github.com/lamngockhuong/termote/compare/v1.0.0...v1.0.1) (2026-09-28)


### Bug Fixes

* **pwa:** hide tmux-only settings and help on the herdr backend ([#224](https://github.com/lamngockhuong/termote/issues/224)) ([a3daf39](https://github.com/lamngockhuong/termote/commit/a3daf393443e2bdcf81f922f71a1f08e664001bf))
* **pwa:** keep the agent status badge a round circle on the session icon ([#226](https://github.com/lamngockhuong/termote/issues/226)) ([6c1455a](https://github.com/lamngockhuong/termote/commit/6c1455a9b6500cc77ca33e8cf2da4f0eb20ec18b))
* **server:** require auth for encoded paths that only look like workbox scripts ([#228](https://github.com/lamngockhuong/termote/issues/228)) ([5045668](https://github.com/lamngockhuong/termote/commit/5045668d6a2462f2da5a2ecfce9b3a3e1e60e63c))

## [1.0.0](https://github.com/lamngockhuong/termote/compare/v0.1.0...v1.0.0) (2026-09-28)


### ⚠ BREAKING CHANGES

* config and logs move to XDG paths, release assets are renamed, the shims no longer run installed releases, and 1.0 does not upgrade a 0.x install in place.
* release assets, the log service name and the pid/log file names change, and install no longer stops a 0.x server started from tmux-api/tmux-api.
* termote streams the terminal itself over /api/mux/stream (no ttyd), install/update logic moves into the Go CLI with thin termote.sh/termote.ps1 shims, and requests pass a Host allowlist plus Origin/Content-Type and stream-token guards. Uninstall 0.x, then install 1.0 (see "Upgrading from 0.x" in the README).
* the container image no longer contains ttyd, and the interactive menu no longer uses gum.
* **api:** /terminal/ is gone; terminals stream over /api/mux/stream.
* **api:** All /api/tmux routes removed; use /api/mux instead

### Features

* **api:** add herdr backend behind the Mux interface ([6d7c8f5](https://github.com/lamngockhuong/termote/commit/6d7c8f5a48c4ba7f4928285e880cf82525d955de))
* **api:** drop the ttyd proxy; /terminal/ returns 410 ([5567adc](https://github.com/lamngockhuong/termote/commit/5567adc59eda0922b48137b5f3711345cccb143c))
* **api:** replace /api/tmux with /api/mux behind a Mux interface ([6a5fe94](https://github.com/lamngockhuong/termote/commit/6a5fe94c7580f3b174eada65f7a4a47b483a190e))
* **api:** stream terminals over /api/mux/stream WebSocket ([5e39bb9](https://github.com/lamngockhuong/termote/commit/5e39bb9db4d1534ecd0448a1d09d62b69749cac2))
* **cli:** add termote subcommands to the tmux-api binary ([83c074b](https://github.com/lamngockhuong/termote/commit/83c074b21dfc665502352e30b07e68106d876404))
* install with two commands and run the server as an OS service ([#216](https://github.com/lamngockhuong/termote/issues/216)) ([45a3126](https://github.com/lamngockhuong/termote/commit/45a3126623b54e8bcf14d8d157c677981ea52c8c))
* **pwa:** group tabs by workspace and show herdr agent status ([dfa8878](https://github.com/lamngockhuong/termote/commit/dfa88788ac1c0d110d0ad1ba8ac2c01c97952681))
* **pwa:** render Nerd Font icons in the terminal ([#221](https://github.com/lamngockhuong/termote/issues/221)) ([e28f29a](https://github.com/lamngockhuong/termote/commit/e28f29abea583e0ad4b1e9fe46105e87c58436d7))
* **pwa:** render the terminal with xterm.js over /api/mux/stream ([6ab9d10](https://github.com/lamngockhuong/termote/commit/6ab9d10bb9cef99a04075da62b0907160d13233f))
* **pwa:** use /api/mux client and update session handling ([278b467](https://github.com/lamngockhuong/termote/commit/278b467463055f84dfa4c29fe5aa44832bb1115f))
* Termote 1.0 ([#210](https://github.com/lamngockhuong/termote/issues/210)) ([bf72c10](https://github.com/lamngockhuong/termote/commit/bf72c100f548b2ab4471a0ec48806f1e215d7742))
* turn termote.sh and termote.ps1 into shims over the Go CLI and drop ttyd from the container ([05307a7](https://github.com/lamngockhuong/termote/commit/05307a782a64434a9bd85b10d961419ea4c1261d))


### Bug Fixes

* **api:** create the tmux session when it is missing ([3c17d6e](https://github.com/lamngockhuong/termote/commit/3c17d6e95bbf5d94842394dad0dff711164514e9))
* **api:** keep the password out of terminal environments ([4e55abd](https://github.com/lamngockhuong/termote/commit/4e55abdec2b4cb4d50e61be59a6eb8cef7c204ac))
* **api:** keep the Secure cookie behind a container proxy and rate-limit host rejection logs ([72abcc1](https://github.com/lamngockhuong/termote/commit/72abcc1fe0a3abef16ca2588ca81fdbd3639e80e))
* **api:** remove legacy /api/tmux handlers left after the mux migration ([7a828a2](https://github.com/lamngockhuong/termote/commit/7a828a2725d6cda5aea4aa70d694d2a6c44a9ad1))
* **cli:** print one line when relinking and match Windows 8.3 install paths ([83578c9](https://github.com/lamngockhuong/termote/commit/83578c9374904164c34cb0478436cfc680ce1d7f))
* **herdr:** scroll the pane's history with the mouse wheel ([#220](https://github.com/lamngockhuong/termote/issues/220)) ([2430aff](https://github.com/lamngockhuong/termote/commit/2430affd9f4e848b84f6e5ad0d3e0869feae24c7))
* **pwa:** scroll with swipes and keep the terminal visible with the keyboard open ([#222](https://github.com/lamngockhuong/termote/issues/222)) ([30e8180](https://github.com/lamngockhuong/termote/commit/30e8180950b64ead2dba9e18206f3f04e45e45b2))


### Code Refactoring

* rename tmux-api to server and its binary to termote ([#215](https://github.com/lamngockhuong/termote/issues/215)) ([1ed0fc9](https://github.com/lamngockhuong/termote/commit/1ed0fc94c244298afe4a363f59150c83524e7efe))

## [0.1.0](https://github.com/lamngockhuong/termote/compare/v0.0.16...v0.1.0) (2026-07-13)


### Features

* **windows:** CLI parity — update, logs follow, menu, help/docs ([#114](https://github.com/lamngockhuong/termote/issues/114)–[#117](https://github.com/lamngockhuong/termote/issues/117)) ([#194](https://github.com/lamngockhuong/termote/issues/194)) ([df909ae](https://github.com/lamngockhuong/termote/commit/df909ae7bf2181b94a3c87a2530fea170f8dbdb7))


### Bug Fixes

* **deps:** update dependency @astrojs/starlight to v0.41.3 ([#188](https://github.com/lamngockhuong/termote/issues/188)) ([3426096](https://github.com/lamngockhuong/termote/commit/3426096041577fc5ffaf688991a1aa829eb66016))
* **windows:** fix interactive menu rendering and Ctrl+C handling ([#184](https://github.com/lamngockhuong/termote/issues/184)) ([13d6855](https://github.com/lamngockhuong/termote/commit/13d6855c56670683e368088322549c89657d47f8))


### Miscellaneous Chores

* release 0.1.0 ([#196](https://github.com/lamngockhuong/termote/issues/196)) ([1a8b7af](https://github.com/lamngockhuong/termote/commit/1a8b7af5bb3ed36c0633b4bdee03aacbac023928))

## [0.0.16](https://github.com/lamngockhuong/termote/compare/v0.0.15...v0.0.16) (2026-07-12)


### Features

* **windows:** ttyd source selection (official vs fork) for native installer ([#178](https://github.com/lamngockhuong/termote/issues/178)) ([3a794fa](https://github.com/lamngockhuong/termote/commit/3a794fa56959fdba2fb2e9bd627ed0855cbad781))


### Bug Fixes

* **deps:** update astro monorepo to v6.4.8 ([ed29ec7](https://github.com/lamngockhuong/termote/commit/ed29ec76e387329f994b4928c3f89e68e39965ce))
* **deps:** update dependency astro to v6.1.7 ([#129](https://github.com/lamngockhuong/termote/issues/129)) ([170046d](https://github.com/lamngockhuong/termote/commit/170046d4006d5fa05f27658cea019bb04a05222e))
* **deps:** update dependency astro to v6.4.8 ([#161](https://github.com/lamngockhuong/termote/issues/161)) ([ed29ec7](https://github.com/lamngockhuong/termote/commit/ed29ec76e387329f994b4928c3f89e68e39965ce))
* **deps:** update dependency lucide-react to v1.24.0 ([#168](https://github.com/lamngockhuong/termote/issues/168)) ([15de057](https://github.com/lamngockhuong/termote/commit/15de057149681fe41b2e7eb1ca1e29d7857f235d))
* **deps:** update dependency sharp to v0.35.3 ([#177](https://github.com/lamngockhuong/termote/issues/177)) ([45c29b3](https://github.com/lamngockhuong/termote/commit/45c29b3c41b8e43ee03b12049ab535ef69513ec0))
* **deps:** update react monorepo ([#175](https://github.com/lamngockhuong/termote/issues/175)) ([081c267](https://github.com/lamngockhuong/termote/commit/081c267e2246c12f5174f718883bdf29a10a48e3))

## [0.0.15](https://github.com/lamngockhuong/termote/compare/v0.0.14...v0.0.15) (2026-04-11)


### Features

* **pwa:** add 5 simple features for improved UX ([#145](https://github.com/lamngockhuong/termote/issues/145)) ([bedbdde](https://github.com/lamngockhuong/termote/commit/bedbdde7f4a89204cb84a767640d93a7c05c9e07))

## [0.0.14](https://github.com/lamngockhuong/termote/compare/v0.0.13...v0.0.14) (2026-04-11)


### Features

* add sponsor buttons (MoMo, GitHub Sponsors, Buy Me a Coffee) ([#142](https://github.com/lamngockhuong/termote/issues/142)) ([209fa6f](https://github.com/lamngockhuong/termote/commit/209fa6ffbba49ee226d12ca31e1ec9a306c994f5))


### Bug Fixes

* **website:** approve pnpm v10 build scripts via pnpm-workspace.yaml ([#144](https://github.com/lamngockhuong/termote/issues/144)) ([5ad4b4a](https://github.com/lamngockhuong/termote/commit/5ad4b4aca898bc64e3bb19cdac8d5b8f4e93d13b))

## [0.0.13](https://github.com/lamngockhuong/termote/compare/v0.0.12...v0.0.13) (2026-04-10)


### Features

* **pwa:** replace emoji with lucide icons in help modal ([#139](https://github.com/lamngockhuong/termote/issues/139)) ([cf6d35e](https://github.com/lamngockhuong/termote/commit/cf6d35ee02acdb541b24c9dd8dfd8e843fb3b10d))

## [0.0.12](https://github.com/lamngockhuong/termote/compare/v0.0.11...v0.0.12) (2026-04-04)


### Features

* **cli:** add version command ([#126](https://github.com/lamngockhuong/termote/issues/126)) ([c264103](https://github.com/lamngockhuong/termote/commit/c2641030d72e2db49010ba03bd5b9464ce9ceb37))
* **cli:** add version command to show installed version ([c264103](https://github.com/lamngockhuong/termote/commit/c2641030d72e2db49010ba03bd5b9464ce9ceb37))
* **pwa:** add configurable session poll interval setting ([#123](https://github.com/lamngockhuong/termote/issues/123)) ([d3794b7](https://github.com/lamngockhuong/termote/commit/d3794b769d041fb3ffe3b0971c6cfbba2385f91c))
* **pwa:** add gesture hints overlay and configurable paste source ([#125](https://github.com/lamngockhuong/termote/issues/125)) ([2ba1a97](https://github.com/lamngockhuong/termote/commit/2ba1a97d0c4b6cf2a7366f5bfedccc8aebfc47eb))

## [0.0.11](https://github.com/lamngockhuong/termote/compare/v0.0.10...v0.0.11) (2026-04-03)


### Features

* **cli:** add termote update self-update command ([#112](https://github.com/lamngockhuong/termote/issues/112)) ([ec1e856](https://github.com/lamngockhuong/termote/commit/ec1e856f7c736b7d06e354f523cfffc6e7803400))
* **pwa:** add tmux paste button and vi mode config ([#119](https://github.com/lamngockhuong/termote/issues/119)) ([39fc559](https://github.com/lamngockhuong/termote/commit/39fc559c96932113eefcdee456b2e5b988758878))


### Bug Fixes

* **api:** allow Unicode and spaces in session/window names ([#118](https://github.com/lamngockhuong/termote/issues/118)) ([fec53ef](https://github.com/lamngockhuong/termote/commit/fec53ef3845a4c7a00190aa1b8e95144b2ae1d41))
* **deps:** update dependency astro to v6.1.3 ([#110](https://github.com/lamngockhuong/termote/issues/110)) ([f762978](https://github.com/lamngockhuong/termote/commit/f7629787131589b17991cac5d79be557d75a0eea))
* **pwa:** fix settings menu z-index overlap with terminal states ([#121](https://github.com/lamngockhuong/termote/issues/121)) ([e85b51a](https://github.com/lamngockhuong/termote/commit/e85b51ade2672e8750ecc6d327ac09605e9a070a))

## [0.0.10](https://github.com/lamngockhuong/termote/compare/v0.0.9...v0.0.10) (2026-03-31)


### Features

* commits only bump patch version while version &lt; 1.0.0. ([0223120](https://github.com/lamngockhuong/termote/commit/0223120fd3e59dc80f5493761241ee9ac178d7a0))
* **pwa:** add context menu disable setting with toggle in preferences ([#105](https://github.com/lamngockhuong/termote/issues/105)) ([db8c34e](https://github.com/lamngockhuong/termote/commit/db8c34e94cae53196645a2ab14da61de1bdf1140))


### Bug Fixes

* **deps:** update dependency astro to v6.1.2 ([#104](https://github.com/lamngockhuong/termote/issues/104)) ([d8e363a](https://github.com/lamngockhuong/termote/commit/d8e363a00b4fbe8c5e3369eb71366cee4d308046))

## [0.0.9](https://github.com/lamngockhuong/termote/compare/v0.0.8...v0.0.9) (2026-03-29)


### Features

* **pwa:** clear session cookie on Clear Cache & Reload ([#97](https://github.com/lamngockhuong/termote/issues/97)) ([0da8114](https://github.com/lamngockhuong/termote/commit/0da8114702a089775038a8e3144e518c5484f3d9))
* **website:** add custom footer with author credit ([#95](https://github.com/lamngockhuong/termote/issues/95)) ([e99258d](https://github.com/lamngockhuong/termote/commit/e99258d4068868f7d7c8d528b5762b571adc228e))


### Bug Fixes

* **auth:** add session cookie to prevent double basic auth on mobile ([#96](https://github.com/lamngockhuong/termote/issues/96)) ([a79dda5](https://github.com/lamngockhuong/termote/commit/a79dda5d4afe2df9505f0f2cf1995f49b0d664e5))
* **e2e:** auto-detect auth credentials and improve test isolation ([#99](https://github.com/lamngockhuong/termote/issues/99)) ([3de2d91](https://github.com/lamngockhuong/termote/commit/3de2d91dd896c21506ff6380b96f25b48d38e995))
* **pwa:** add safe-area-inset-top to prevent iOS status bar overlap ([#100](https://github.com/lamngockhuong/termote/issues/100)) ([a4c7f95](https://github.com/lamngockhuong/termote/commit/a4c7f95207f2731541c69e39f6f54b7149a71372))
* **pwa:** terminal theme in-place switching + unit test suite ([#98](https://github.com/lamngockhuong/termote/issues/98)) ([0f1e32f](https://github.com/lamngockhuong/termote/commit/0f1e32fb3ad92ac73c3e130c0d250b17d8ca5555))
* skip cross-compile in release mode when pre-built binary exists ([#92](https://github.com/lamngockhuong/termote/issues/92)) ([0496008](https://github.com/lamngockhuong/termote/commit/0496008d554186b7bb990940e4b61ebf07065935))

## [0.0.8](https://github.com/lamngockhuong/termote/compare/v0.0.7...v0.0.8) (2026-03-28)


### Features

* **cli:** add link/unlink commands for global termote command ([#79](https://github.com/lamngockhuong/termote/issues/79)) ([23f87f9](https://github.com/lamngockhuong/termote/commit/23f87f9a7fd278884423152b2eef6255fca407a1))
* **pwa:** add settings panel with preferences ([#73](https://github.com/lamngockhuong/termote/issues/73)) ([1f3f63e](https://github.com/lamngockhuong/termote/commit/1f3f63e667bb726fe870c08d2008061e0596811c))
* **windows:** add Windows support with psmux ([#53](https://github.com/lamngockhuong/termote/issues/53)) ([68179ee](https://github.com/lamngockhuong/termote/commit/68179eedfd039b968a04a92161a80cc80b4e419e))


### Bug Fixes

* clean up redundant pwa-dist folder after release install ([#86](https://github.com/lamngockhuong/termote/issues/86)) ([e1e720b](https://github.com/lamngockhuong/termote/commit/e1e720b9c071aa473fa5618aebaeadd390021a7a))
* **cli:** resolve symlinks for global termote command ([#80](https://github.com/lamngockhuong/termote/issues/80)) ([cf06e0c](https://github.com/lamngockhuong/termote/commit/cf06e0cf5e2b63129cf804b168022cc7f45dd231))
* **cli:** skip Tailscale reset when not configured ([#78](https://github.com/lamngockhuong/termote/issues/78)) ([d91b814](https://github.com/lamngockhuong/termote/commit/d91b81492b15194f51dd703092d405ab652aff45))
* **deps:** update dependency astro to v6.1.0 ([#72](https://github.com/lamngockhuong/termote/issues/72)) ([9ac3a34](https://github.com/lamngockhuong/termote/commit/9ac3a340ced4c0e71d1f91e22789144788013897))
* **deps:** update dependency astro to v6.1.1 ([#77](https://github.com/lamngockhuong/termote/issues/77)) ([3688b02](https://github.com/lamngockhuong/termote/commit/3688b028a655d4a4bc250b2825ba68e381852f90))
* detect release mode by checking pwa/package.json absence ([#87](https://github.com/lamngockhuong/termote/issues/87)) ([702e38d](https://github.com/lamngockhuong/termote/commit/702e38d1aabbe8d3a1957bea4ac314f9449a6970))
* **pwa:** retry button unresponsive on mobile ([#76](https://github.com/lamngockhuong/termote/issues/76)) ([acf09f5](https://github.com/lamngockhuong/termote/commit/acf09f5a15893b2ce86236f9105e8acc23fb08a6))
* **pwa:** retry button unresponsive on mobile due to gesture overlay ([acf09f5](https://github.com/lamngockhuong/termote/commit/acf09f5a15893b2ce86236f9105e8acc23fb08a6))
* **pwa:** toolbar Enter button now reconnects disconnected terminal ([#75](https://github.com/lamngockhuong/termote/issues/75)) ([1034663](https://github.com/lamngockhuong/termote/commit/103466376a2dbf515667c1bb6bf6c83be4175d05))
* **windows:** change default port to 7690 to avoid DoSvc conflict ([#85](https://github.com/lamngockhuong/termote/issues/85)) ([24cae73](https://github.com/lamngockhuong/termote/commit/24cae73d25af6be84d364720c65d0dc1c6ccdab7))
* **windows:** enable LAN access for container mode via netsh portproxy ([#90](https://github.com/lamngockhuong/termote/issues/90)) ([975d2d1](https://github.com/lamngockhuong/termote/commit/975d2d1cf1c104c1790a91dee966ad34c87aa50c))
* **windows:** fix installer warnings and add auto-versioning ([#84](https://github.com/lamngockhuong/termote/issues/84)) ([bb6c355](https://github.com/lamngockhuong/termote/commit/bb6c3559d1ce9a375029ecd2edb5a29e10e2c994))
* **windows:** fix version detection and update config forwarding in get.ps1 ([#88](https://github.com/lamngockhuong/termote/issues/88)) ([54a66c0](https://github.com/lamngockhuong/termote/commit/54a66c0d9efb7ca3cef8000b64e9d4375777bbf3))
* **windows:** prevent get.ps1 from closing PowerShell tab on exit ([#89](https://github.com/lamngockhuong/termote/issues/89)) ([d90c1f3](https://github.com/lamngockhuong/termote/commit/d90c1f3415d0d508ff25a20ee2603a23fb3208f2))
* **windows:** qualify tmux targets with session name for psmux ([#82](https://github.com/lamngockhuong/termote/issues/82)) ([cd4413a](https://github.com/lamngockhuong/termote/commit/cd4413abe22a7b07ff1d02044d5008e42e248ea3))
* **windows:** resolve container build errors on Windows ([#81](https://github.com/lamngockhuong/termote/issues/81)) ([63126c6](https://github.com/lamngockhuong/termote/commit/63126c61c812e88d74d1fc9952e610a31a33781c))
* **windows:** use pre-built binary for container mode on release installs ([#83](https://github.com/lamngockhuong/termote/issues/83)) ([70a90bf](https://github.com/lamngockhuong/termote/commit/70a90bf8818c58d19e0b992e11d3521c74a6258c))

## [0.0.7](https://github.com/lamngockhuong/termote/compare/v0.0.6...v0.0.7) (2026-03-26)


### Features

* **cli:** config persistence, version pinning, and auto-update ([#57](https://github.com/lamngockhuong/termote/issues/57)) ([fdc8896](https://github.com/lamngockhuong/termote/commit/fdc88960fc8bc9c48ac745d2c363bf5324d33171))
* **pwa:** add Clear Cache & Reload button to settings menu ([#67](https://github.com/lamngockhuong/termote/issues/67)) ([d111775](https://github.com/lamngockhuong/termote/commit/d111775b415833f95414d0ca44d9a43e7cf0b16f))


### Bug Fixes

* **cli:** display correct version for RC releases ([#61](https://github.com/lamngockhuong/termote/issues/61)) ([5359710](https://github.com/lamngockhuong/termote/commit/53597103b2654b89ed8934015600d7bf4bedc1fc))
* **cli:** pre-cache sudo credentials for uninterrupted tailscale operations ([#64](https://github.com/lamngockhuong/termote/issues/64)) ([41caa11](https://github.com/lamngockhuong/termote/commit/41caa111500df9794bdcc12476a0673e1f7623d2))
* **cli:** stop all services before binary copy to avoid "Text file busy" ([29fcc62](https://github.com/lamngockhuong/termote/commit/29fcc62ee2e1c9199c3a294f4ef9420b52eeb945))
* **cli:** stop services before binary copy on reinstall ([#60](https://github.com/lamngockhuong/termote/issues/60)) ([29fcc62](https://github.com/lamngockhuong/termote/commit/29fcc62ee2e1c9199c3a294f4ef9420b52eeb945))
* **deps:** update dependency lucide-react to v1.7.0 ([#62](https://github.com/lamngockhuong/termote/issues/62)) ([53fcc34](https://github.com/lamngockhuong/termote/commit/53fcc3497a9fb87cd70fa509e0af5e767a403996))
* **server:** allow missing Sec-Fetch-Dest for mobile browser compatibility ([#65](https://github.com/lamngockhuong/termote/issues/65)) ([1b255c2](https://github.com/lamngockhuong/termote/commit/1b255c2dc20a44c415b7ccd0c03738d9f35b70fe))
* **server:** allow missing Sec-Fetch-Dest header for mobile browser compatibility ([1b255c2](https://github.com/lamngockhuong/termote/commit/1b255c2dc20a44c415b7ccd0c03738d9f35b70fe))
* **server:** bypass auth for PWA manifest/sw.js to fix Chrome LAN 401 error ([#69](https://github.com/lamngockhuong/termote/issues/69)) ([5cd0bed](https://github.com/lamngockhuong/termote/commit/5cd0beda19513a662f5a6581e3ff7035ddd5168d))

## [0.0.6](https://github.com/lamngockhuong/termote/compare/v0.0.5...v0.0.6) (2026-03-25)


### Features

* **pwa:** collapsible sidebar and fullscreen toggle ([#56](https://github.com/lamngockhuong/termote/issues/56)) ([3115d03](https://github.com/lamngockhuong/termote/commit/3115d035c5cbd36dc1138f2eb9bb984bb7a88e9a))


### Bug Fixes

* **deps:** update dependency lucide-react to v1.6.0 ([#50](https://github.com/lamngockhuong/termote/issues/50)) ([46241b8](https://github.com/lamngockhuong/termote/commit/46241b8d23e449374a00e63ae52584726d84e9cc))
* **pwa:** add vite-env.d.ts to fix TypeScript type check ([#55](https://github.com/lamngockhuong/termote/issues/55)) ([810608d](https://github.com/lamngockhuong/termote/commit/810608dab1c870442167dd3ed3792ceef21c90fb))
* **security:** enforce auth on /terminal/ endpoint ([#49](https://github.com/lamngockhuong/termote/issues/49)) ([42b9731](https://github.com/lamngockhuong/termote/commit/42b9731ac5dff2da298be78633e7edd6d8f18f6f))
* **security:** server hardening and security audit ([#52](https://github.com/lamngockhuong/termote/issues/52)) ([1b54be5](https://github.com/lamngockhuong/termote/commit/1b54be583a141516e621ef730e731e56c1ca7493))

## [0.0.5](https://github.com/lamngockhuong/termote/compare/v0.0.4...v0.0.5) (2026-03-24)


### Features

* **keyboard:** add Shift modifier and expand/collapse mode ([#40](https://github.com/lamngockhuong/termote/issues/40)) ([4cbdf85](https://github.com/lamngockhuong/termote/commit/4cbdf85e087f087e3a25afcdb551c547721d60c0))


### Bug Fixes

* **deps:** update dependency lucide-react to v1 ([#46](https://github.com/lamngockhuong/termote/issues/46)) ([6637010](https://github.com/lamngockhuong/termote/commit/66370102232db274ac0ceb0fd977fdc7cc977013))
* **deps:** update dependency lucide-react to v1.0.1 ([#47](https://github.com/lamngockhuong/termote/issues/47)) ([7a4598a](https://github.com/lamngockhuong/termote/commit/7a4598a3942964721a45c499f6abd099ea4d5fd0))
* **gestures:** enable swipe scroll in IME input mode ([#42](https://github.com/lamngockhuong/termote/issues/42)) ([8064077](https://github.com/lamngockhuong/termote/commit/80640777fd33fbce1a66dd7af66ae0db6b11090f))

## [0.0.4](https://github.com/lamngockhuong/termote/compare/v0.0.3...v0.0.4) (2026-03-22)


### Bug Fixes

* **installer:** read from /dev/tty for piped script input ([#37](https://github.com/lamngockhuong/termote/issues/37)) ([bcc927a](https://github.com/lamngockhuong/termote/commit/bcc927a97a1424f66571e8935de96d9989aa8cc9))

## [0.0.3](https://github.com/lamngockhuong/termote/compare/v0.0.2...v0.0.3) (2026-03-22)


### Features

* add logging support for native services ([#34](https://github.com/lamngockhuong/termote/issues/34)) ([3d2a662](https://github.com/lamngockhuong/termote/commit/3d2a6627a9af1dd5d45b930b69e9e859ab1b9119))
* **installer:** add version check and update prompts ([#35](https://github.com/lamngockhuong/termote/issues/35)) ([eb97b5a](https://github.com/lamngockhuong/termote/commit/eb97b5a778c94e92529f22c0866d54b121315340))


### Bug Fixes

* format code blocks in native installation docs ([3f32ce2](https://github.com/lamngockhuong/termote/commit/3f32ce21557a71b295a9c3afc78f324465949805))

## [0.0.2](https://github.com/lamngockhuong/termote/compare/v0.0.1...v0.0.2) (2026-03-22)


### Bug Fixes

* add Darwin binaries for native mode on macOS ([#28](https://github.com/lamngockhuong/termote/issues/28)) ([b411a37](https://github.com/lamngockhuong/termote/commit/b411a37724f941444d050ba97ba02f77eb1c9df3))
* improve security and enable auto version bumping ([#25](https://github.com/lamngockhuong/termote/issues/25)) ([854c205](https://github.com/lamngockhuong/termote/commit/854c2058be573f39625631b4c8b63c1ba9385981))
* improve security and health check output ([#23](https://github.com/lamngockhuong/termote/issues/23)) ([5e8e21d](https://github.com/lamngockhuong/termote/commit/5e8e21d39b751034de26dc560729758b5835f7a1))
* resolve empty LAN IP on macOS ([#29](https://github.com/lamngockhuong/termote/issues/29)) ([d084391](https://github.com/lamngockhuong/termote/commit/d0843914cd23949f1011b4ff6c4a141f365cac5f))
* resolve empty LAN IP on macOS in container mode ([d084391](https://github.com/lamngockhuong/termote/commit/d0843914cd23949f1011b4ff6c4a141f365cac5f))
* resolve macOS shell compatibility and terminal artifacts ([#27](https://github.com/lamngockhuong/termote/issues/27)) ([ecc4062](https://github.com/lamngockhuong/termote/commit/ecc4062bf377e01998da76e07b3ba464582875e8))

## 0.0.1 (2026-03-22)


### Features

* Termote - Terminal + Remote PWA ([f373d9d](https://github.com/lamngockhuong/termote/commit/f373d9d024e51f4d473c6d103b4d388e38996a41))
