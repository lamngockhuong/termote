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

### Simplified Chinese (`zh-CN`)

Not offered yet. Written as software made in mainland China is: short, with 你 or no pronoun, never 您.

| English                                                                      | Simplified Chinese              |
| ---------------------------------------------------------------------------- | ------------------------------- |
| worktree, diff, token, Esc, Ctrl, Tab, Enter and the other key names         | kept in English                 |
| gate (the command `termote gate`)                                            | kept in English                 |
| Terminal (the view)                                                          | 终端                            |
| Chat (the view), conversation, what an agent and the user wrote in a session | 对话; 对话记录 (the text of it) |
| Files (the view)                                                             | 文件                            |
| Changes (the view), changes                                                  | 更改                            |
| Tasks (the view), task (a script of the project or a command the user saved) | 脚本                            |
| Plan (the tab)                                                               | 计划                            |
| Machines, machine                                                            | 机器                            |
| Places, place (a folder offered in Files)                                    | 位置                            |
| Settings                                                                     | 设置                            |
| About (in Settings)                                                          | 关于                            |
| Agent overview                                                               | 智能体概览                      |
| Command palette                                                              | 命令面板                        |
| Usage Guide                                                                  | 使用指南                        |
| welcome screen                                                               | 欢迎页                          |
| tour                                                                         | 导览                            |
| sidebar (the sessions), side panel (Files and Changes beside the terminal)   | 侧边栏，右侧面板                |
| toolbar, pane strip                                                          | 工具栏，窗格栏                  |
| agent, subagent                                                              | 智能体，子智能体                |
| backend                                                                      | 后端                            |
| branch, commit, pull request                                                 | 分支，提交，拉取请求            |
| device, this device                                                          | 设备，此设备                    |
| gesture, swipe, pinch                                                        | 手势，滑动，双指张合            |
| heavy command, slot (of `termote gate`)                                      | 高负载命令，槽位                |
| job (of the plan)                                                            | 任务                            |
| needs you, waiting for you                                                   | 等你处理；等你回答 (a question) |
| notification                                                                 | 通知                            |
| orchestrator, orchestrator agent                                             | 编排器                          |
| pair a device, one-time code                                                 | 配对设备，一次性配对码          |
| pane                                                                         | 窗格                            |
| password, sign in, log out                                                   | 密码，登录，退出登录            |
| schedule; a job it made                                                      | 定时任务；定时任务创建的任务    |
| session (of the backend; of an agent, as what is resumed or counted)         | 会话; 智能体会话 (the agent's)  |
| tab, window                                                                  | 标签页，窗口                    |
| tap, click                                                                   | 点击                            |
| template                                                                     | 模板                            |
| trash                                                                        | 回收站                          |
| trigger                                                                      | 触发器                          |
| view only                                                                    | 仅查看                          |
| workspace                                                                    | 工作区                          |

Punctuation and spaces:

- Chinese punctuation (，。：；？！、“”（）) in Chinese text. Half-width stays inside commands, paths, versions
  and key names (`Ctrl+C`, `Home/End`). An ellipsis is one `…`, as in English.
- One space between Chinese and Latin letters, digits, a key name or a placeholder that stands for one
  (`打开 Termote`, `{count} 个会话`), and none beside Chinese punctuation. No space beside a placeholder or a tag
  that holds Chinese (`<b>{files}</b>和<b>{changes}</b>`). Where a placeholder may hold either, put punctuation beside
  it (`（主机：{host}，…）`).
- Where the code joins two texts, the colon and the gap between them come from `LANGUAGES`
  (`pwa/src/i18n/languages.ts`): `：` and none.
- A label, a title, a button and a hint of one line have no full stop. The body of a dialog, a banner, a tour
  step or an empty view ends with 。
- The name of a button or a screen in a sentence stands in “”, and a path through Settings is written
  `“设置 › 关于”`.

Chosen against the Chinese of other tools, read in January 2027:

- 智能体: [VS Code's language pack](https://github.com/microsoft/vscode-loc/tree/main/i18n/vscode-language-pack-zh-hans)
  and [Claude's platform docs](https://platform.claude.com/docs/zh-CN/managed-agents/multiagent-orchestration). Claude
  Code's docs and GitHub's mostly say 代理, which Termote needs for a proxy.
- 更改: VS Code's language pack, [GitHub Desktop's docs](https://docs.github.com/zh/desktop/making-changes-in-a-branch/committing-and-reviewing-changes-to-your-project-in-github-desktop)
  and [IntelliJ IDEA's](https://www.jetbrains.com/zh-cn/help/idea/commit-and-push-changes.html).
- 脚本: VS Code says 任务 for its tasks and 脚本 for npm's. 任务 is taken by the jobs of the plan here, so a command the
  user saved is a 脚本 too; where a text lists what can run, it says 命令 (`npm、make、cargo 等命令`).
- 对话 beside 会话: [Claude Code's docs](https://code.claude.com/docs/zh-CN/desktop) use both so. Never 会话 for what Chat
  shows: the same screen counts the backend's sessions.
- 右侧面板: 侧边面板 is easily taken for 侧边栏, and the panel is always on the right.
- 编排器: [NVIDIA's blog](https://developer.nvidia.cn/blog/train-small-orchestration-agents-to-solve-big-problems/), and
  README.zh-CN.md. 槽位: [Amazon Redshift's docs](https://docs.aws.amazon.com/zh_cn/redshift/latest/dg/r_wlm_query_slot_count.html).
- 定时任务: [Claude Code's docs](https://code.claude.com/docs/zh-CN/scheduled-tasks). 计划任务 would read as the Plan's.
- 双指张合: [Chrome's blog](https://developer.chrome.com/blog/300ms-tap-delay-gone-away?hl=zh-CN). 捏合 is only the
  closing half of the gesture.

[README.zh-CN.md](../README.zh-CN.md) differs in these, and was left as it is:

| English                         | README.zh-CN.md           | Here                   | Why                                                                                                |
| ------------------------------- | ------------------------- | ---------------------- | -------------------------------------------------------------------------------------------------- |
| agent, subagent                 | 代理, 子代理, once 智能体 | 智能体, 子智能体       | 代理 is also the word for a proxy, which Termote's settings and its README name too (反向代理)     |
| Chat, Files, Changes, Plan, ... | kept in English           | 对话, 文件, 更改, 计划 | The README was written for an app in English; the names follow the app once it speaks Chinese      |
| changes (of git)                | 变更                      | 更改                   | The word of VS Code, GitHub and JetBrains IDEs in Chinese, for the view and for what it lists      |
| Tasks (the view)                | kept in English           | 脚本                   | 任务 is the README's word for a job of the plan; two things on neighbouring screens would share it |
| tap, click                      | 点一下, 点击              | 点击                   | One word for a phone and a desktop                                                                 |
