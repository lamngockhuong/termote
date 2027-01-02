# Translation: status, filling and glossary

English and Vietnamese are complete in every pull request. Any other language may lack texts, or hold ones
written for an older English, between two releases: it shows the English there. A release waits until they are
filled. Where the texts live and how to add a language: [code-standards.md](code-standards.md#interface-text-i18n).

## What is left

```bash
make i18n-status                 # every language: counts, and the first keys of each kind (Node 24)
make i18n-export LOCALE=ja       # the texts to translate into one, as JSON
```

`scripts/i18n-status.mjs` reads the PWA's messages, the push words of `pwa/public/notify-sw.js`, the desktop
app's texts, the website's words and its pages translated as a whole. A text is:

| State     | Meaning                                                                                                 | Holds a release                                       |
| --------- | ------------------------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| missing   | The language has none                                                                                   | In an offered language other than English, Vietnamese |
| outdated  | Its English changed after it was translated; a push word, when it is not the app's `dialogs.notify.*`   | The same                                              |
| unstamped | Nobody recorded which English it was made from                                                          | The same                                              |
| broken    | Another placeholder, tag, verb or address than its English, an empty text, or a key English has not got | In every language, offered or not                     |

The app and the website each have their own list of offered languages (`LOCALES` in
`pwa/src/i18n/languages.ts`, also for the push words and the desktop app, and in `website/src/locales.mjs`).
The setup's texts and those the system shows of the desktop app are not in the script: the desktop app's tests
ask for them in every offered language.

A **stamp** is a hash of the English a translation was made from, kept in `source.json` beside the PWA's
catalog, in `desktop/internal/core/texts/source/<locale>.json`, in `website/src/texts/source/<locale>.json`, and for
a whole page in its own `translation-source:` line.

**Adding or changing an English text needs none of this.** Write the English and the Vietnamese; do not
stamp. Vietnamese is then reported as unstamped or outdated, which holds nothing.

## Fill a language

On a branch of `main`, never on the release branch, which release-please rewrites:

1. `make i18n-export LOCALE=ja > /tmp/ja.json`. Each entry has the English, the old translation if there is one,
   the file it goes in and its state.
2. Translate with the glossary below. Keep each placeholder (`{name}`), tag (`<kbd>…</kbd>`), verb (`%s`, or
   `%[2]s` to change the order) and address. A push word is the app's `dialogs.notify.*`, copied. For a page,
   compare its English file with the one it was made from (`git log -p` of that file).
3. Check the wording with `check_translation.py --lang <locale>` of the `kai:translate` skill. It is not in this
   repository: an aid, not a condition.
4. `node scripts/i18n-status.mjs --stamp ja --from /tmp/ja.json`. It stamps what is translated and names the
   rest: a text still missing or broken, or one whose English changed after the export.
5. Run `make i18n-status` again, `pnpm --filter termote lint`, and open a pull request.

To stamp a few texts, name them as the report does: `--stamp vi app/common.ok desktop/native.cancel`. Whoever
reads the Vietnamese wording again stamps what they read, so that the report shows what is left.
`--stamp <locale> --all` says that every text there is right: only after reading all of them.

## Glossary

The product's name, commands, paths, flags and the names of other tools (Claude Code, tmux, Herdr, GitHub) stay as
they are in every language. A language's table comes with its translation.

### Vietnamese

| English                                                                                                              | Vietnamese      |
| -------------------------------------------------------------------------------------------------------------------- | --------------- |
| agent, backend, commit, file, pane, pull request, tab, terminal, theme, trigger, workspace, worktree, Chat, Terminal | kept in English |
| Changes (the view)                                                                                                   | Thay đổi        |
| Tasks (the view)                                                                                                     | Tác vụ          |
| Settings                                                                                                             | Cài đặt         |
| Agent overview                                                                                                       | Tổng quan agent |
| Command palette                                                                                                      | Bảng lệnh       |
| branch                                                                                                               | nhánh           |
| device                                                                                                               | thiết bị        |
| job (of the plan)                                                                                                    | việc            |
| machine                                                                                                              | máy             |
| password                                                                                                             | mật khẩu        |
| schedule                                                                                                             | lịch            |
| session (of an agent)                                                                                                | phiên           |
| template                                                                                                             | mẫu             |
| trash                                                                                                                | thùng rác       |
