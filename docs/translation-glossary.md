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

| English                                                                                      | Simplified Chinese                                     |
| -------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| worktree, diff, token, Esc, Ctrl, Tab, Enter and the other key names                         | kept in English                                        |
| gate (the command `termote gate`)                                                            | kept in English                                        |
| Terminal (the view)                                                                          | 终端                                                   |
| Chat (the view), conversation, what an agent and the user wrote in a session                 | 对话; 对话记录 (the text of it)                        |
| Files (the view)                                                                             | 文件                                                   |
| Changes (the view), changes                                                                  | 更改                                                   |
| Tasks (the view), task (a script of the project or a command the user saved)                 | 脚本                                                   |
| Plan (the tab)                                                                               | 计划                                                   |
| Machines, machine                                                                            | 机器                                                   |
| Places, place (a folder offered in Files)                                                    | 位置                                                   |
| Settings                                                                                     | 设置                                                   |
| About (in Settings)                                                                          | 关于                                                   |
| Agent overview                                                                               | 智能体概览                                             |
| Command palette                                                                              | 命令面板                                               |
| Usage Guide                                                                                  | 使用指南                                               |
| welcome screen                                                                               | 欢迎页                                                 |
| tour                                                                                         | 导览                                                   |
| sidebar (the sessions), side panel (Files and Changes beside the terminal)                   | 侧边栏，右侧面板                                       |
| toolbar, pane strip                                                                          | 工具栏，窗格栏                                         |
| agent, subagent                                                                              | 智能体，子智能体                                       |
| backend                                                                                      | 后端                                                   |
| branch, commit, pull request                                                                 | 分支，提交，拉取请求                                   |
| device, this device                                                                          | 设备，此设备                                           |
| gesture, swipe, pinch                                                                        | 手势，滑动，双指张合                                   |
| heavy command, slot (of `termote gate`)                                                      | 高负载命令，槽位                                       |
| job (of the plan)                                                                            | 任务                                                   |
| needs you, waiting for you                                                                   | 等你处理；等你回答 (a question)                        |
| notification                                                                                 | 通知                                                   |
| orchestrator, orchestrator agent                                                             | 编排器                                                 |
| pair a device, one-time code                                                                 | 配对设备，一次性配对码                                 |
| pane                                                                                         | 窗格                                                   |
| password, sign in, log out                                                                   | 密码，登录，退出登录                                   |
| schedule; a job it made                                                                      | 定时任务；定时任务创建的任务                           |
| session (of the backend; of an agent, as what is resumed or counted)                         | 会话; 智能体会话 (the agent's)                         |
| tab, window                                                                                  | 标签页，窗口                                           |
| tap, click                                                                                   | 点击                                                   |
| template                                                                                     | 模板                                                   |
| trash                                                                                        | 回收站                                                 |
| trigger                                                                                      | 触发器                                                 |
| view only                                                                                    | 仅查看                                                 |
| workspace                                                                                    | 工作区                                                 |
| account (of an agent's provider)                                                             | 账户                                                   |
| approve, needs approval                                                                      | 批准，需要批准                                         |
| collapse, expand                                                                             | 收起，展开                                             |
| close, remove, delete (a session, a tab: all of them close it)                               | 关闭                                                   |
| color mode: light, dark, system                                                              | 颜色模式：浅色、深色、跟随系统                         |
| command history; session history (of an agent)                                               | 命令历史记录；会话历史记录                             |
| compact (a conversation)                                                                     | 压缩                                                   |
| context (of a model)                                                                         | 上下文                                                 |
| desktop app                                                                                  | 桌面应用                                               |
| directory; folder                                                                            | 目录；文件夹                                           |
| discard (changes)                                                                            | 放弃                                                   |
| dismiss (a notice, a proposal)                                                               | 忽略 (what was proposed), 关闭 (the notice itself)     |
| effort (Claude Code); reasoning effort (Codex)                                               | effort 级别；推理强度                                  |
| focus window (one pane or file in a window of its own)                                       | 独立窗口                                               |
| fork (a conversation, a session)                                                             | 分叉                                                   |
| go to (a line, a file, a tab)                                                                | 转到                                                   |
| hook (of Claude Code, of Codex)                                                              | kept in English                                        |
| host; server                                                                                 | 主机；服务器                                           |
| LAN access; web access                                                                       | 局域网访问；网页访问                                   |
| load average, swap                                                                           | 平均负载，交换空间                                     |
| maximize, restore (a pane, a panel)                                                          | 最大化，还原                                           |
| permission mode: default, ask first, plan, accept edits, auto, bypass permissions, read only | 默认、先询问、计划、自动接受编辑、自动、绕过权限、只读 |
| plan limits; a limit of them                                                                 | 套餐限制；限制                                         |
| queued                                                                                       | 已排队                                                 |
| resume (a session)                                                                           | 恢复                                                   |
| rewind                                                                                       | 回退                                                   |
| revoke (a paired device)                                                                     | 撤销配对                                               |
| sandbox                                                                                      | 沙箱                                                   |
| scrollback, history (what a terminal printed)                                                | 历史输出                                               |
| selection (in an editor); what is selected                                                   | 选区；选中内容                                         |
| skill                                                                                        | 技能                                                   |
| split right, split down                                                                      | 向右拆分，向下拆分                                     |
| status line (of Claude Code)                                                                 | 状态栏                                                 |
| step, turn (of an agent)                                                                     | 步，轮                                                 |
| tab group; group, ungroup                                                                    | 标签页分组；分组，取消分组                             |
| worktree setup                                                                               | worktree 初始化                                        |

Punctuation and spaces:

- Chinese punctuation (，。：；？！、“”（）) in Chinese text. Half-width stays inside commands, paths, versions
  and key names (`Ctrl+C`, `Home/End`). An ellipsis is one `…`, as in English.
- One space between Chinese and Latin letters, digits, a key name or a placeholder that stands for one
  (`打开 Termote`, `{count} 个会话`), and none beside Chinese punctuation. No space beside a placeholder or a tag
  that holds Chinese (`<b>{files}</b>和<b>{changes}</b>`). Where a placeholder may hold either, write no space: the
  code adds one when its value begins or ends with the other script (`新建{noun}` is 新建工作区 and 新建 tmux 会话). It
  does so for placeholders only, not for tags.
- A name the user gave stands in “” (`关闭“{name}”`); an agent's or a model's name does not (`给 {agent} 发消息`).
- Where the code joins texts, the marks between them come from `LANGUAGES` (`pwa/src/i18n/languages.ts`): `：`, `，`
  between facts, `、` between names, `；`, `。`, `（）`, and no space after them.
  Every area does so. English marks stay in the review sent to an agent, which is in English
  (`pwa/src/utils/review-message.ts`), and `·` is the same in every language.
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
- 标签页分组, 取消分组, 收起: [Chrome's help](https://support.google.com/chrome/answer/2391819?hl=zh-Hans).
- 套餐限制, 状态栏, 沙箱, 技能, and hook left in English: Claude Code's docs, for
  [commands](https://code.claude.com/docs/zh-CN/commands), the
  [status line](https://code.claude.com/docs/zh-CN/statusline) and [hooks](https://code.claude.com/docs/zh-CN/hooks).
  VS Code says 挂钩 for a hook.
- 放弃更改, 转到, 向右拆分, 分叉, 推理强度, 绕过权限, 选区: VS Code's language pack. It says 沙盒 for a sandbox, Claude Code's
  docs 沙箱. tmux's own "vertical" and "horizontal" splits are 向右拆分 and 向下拆分 too: 垂直拆分 is read both ways.
- 历史输出: 回滚, VS Code's word for scrollback, is also the word for a rollback.
- 双指张合: [Chrome's blog](https://developer.chrome.com/blog/300ms-tap-delay-gone-away?hl=zh-CN). 捏合 is only the
  closing half of the gesture.

#### Settings

| English                                              | Simplified Chinese       | Why                                                                                |
| ---------------------------------------------------- | ------------------------ | ---------------------------------------------------------------------------------- |
| accent color                                         | 强调色                   | VS Code's Chinese; 主题色 would read as a color theme                              |
| interface style                                      | 界面风格                 | Not 主题, which is the color theme                                                 |
| Editorial, Tinted, Colorful, Plain (Markdown styles) | 杂志, 淡彩, 多彩, 简约   | Names of looks, not descriptions                                                   |
| prompt template                                      | 提示词模板               | 提示词 as in the Claude Code docs                                                  |
| Automation                                           | 自动化                   | The group and the switch's feature; a name, so in “” within a sentence             |
| full, view-only (a paired device)                    | 完整权限, 仅查看         | The role is 权限                                                                   |
| paired; revoke                                       | 已配对; 撤销配对         | Signing out is 退出登录, another act                                               |
| trusted network, forget it                           | 受信任的网络, 取消信任   | What the act does; 忘记 is only the phone's word for Wi-Fi                         |
| block (other machines)                               | 拒绝                     | The server answers and refuses; 屏蔽 would read as hiding                          |
| native server                                        | 直接安装在主机上的服务器 | 原生服务器 says nothing to a reader; the contrast is with the container            |
| move to, go back to (a terminal backend)             | 切换到, 切换回           | 迁移 would promise that programs go along                                          |
| status line (Claude Code)                            | 状态栏                   | The Claude Code docs in Chinese                                                    |
| sign-in, token (of an agent)                         | 登录信息, 登录 token     | token stays, as in usage                                                           |
| host key, jump host                                  | 主机密钥, 跳板机         | The usual words of SSH                                                             |
| waiting agents (the count, the next one)             | 在等你的智能体           | Also those with a finished turn nobody has seen; 等你处理 is only the blocked ones |
| keep awake, sleep                                    | 保持唤醒, 睡眠           | Windows and macOS say 睡眠                                                         |
| tray, Dock, Login Items                              | 托盘, 程序坞, 登录项     | The names macOS and Windows show                                                   |
| right bar                                            | 右侧竖栏                 | 边栏 is the sidebar's                                                              |
| word wrap, tab size                                  | 自动换行, 制表符大小     | VS Code's Chinese; 标签页 is the other tab                                         |
| release notes, release page                          | 发行说明, 发布页面       | 发行说明 is VS Code's                                                              |
| checkout                                             | 源码目录                 | 检出 names the act                                                                 |

#### The Plan and the error messages

| English                                                       | Simplified Chinese                             |
| ------------------------------------------------------------- | ---------------------------------------------- |
| prompt (what an agent is told)                                | 提示词; 提示符 stays a shell's                 |
| grant; give, end one; in force                                | 授权; 添加授权, 结束授权; 生效中               |
| delegated answer (given under a grant)                        | 按授权代答                                     |
| loosens the agent's permissions                               | 放宽权限                                       |
| run (a job started by Termote); check, check command          | 自动运行; 检查, 检查命令                       |
| chain of jobs                                                 | 任务链                                         |
| waits on, the jobs before; needed by, the next ones           | 前置任务; 后续任务                             |
| a job's work, what the next one goes on from                  | 成果                                           |
| job states: to do, active, in review, done, failed, abandoned | 待办, 进行中, 待审查, 已完成, 失败, 已放弃     |
| finished (done, failed or abandoned); open                    | 已结束; 未完成                                 |
| Done, not read                                                | 结果未读                                       |
| columns, graph (the Plan's layouts)                           | 分栏, 关系图                                   |
| note (of a job)                                               | 备注                                           |
| issue (of GitHub)                                             | 议题                                           |
| review, reviewer, review bot; request changes                 | 审查, 审查者, 审查机器人; 要求更改             |
| review (what a reviewer wrote: sent, counted)                 | 审查意见                                       |
| secrets (in a file, in what a setup copies)                   | 密码、密钥                                     |
| login (of GitHub)                                             | GitHub 用户名                                  |
| base branch                                                   | 基准分支                                       |
| main checkout, main worktree; linked worktree                 | 主 worktree; 链接的 worktree                   |
| missed run                                                    | 错过的运行                                     |
| draft trigger (proposed by an agent)                          | 触发器草稿                                     |
| round (of a trigger); quiet minutes                           | 轮, 轮次; 静默时间                             |
| dismiss (a question, a proposal); dismiss (a notice)          | 忽略; 关闭                                     |
| git hook                                                      | git 钩子; hook stays Claude Code's and Codex's |
| paired device with full access                                | 拥有完整权限的已配对设备                       |

- 提示词, 错过: [Claude Code's docs](https://code.claude.com/docs/zh-CN/scheduled-tasks).
- 议题: [GitHub's docs](https://docs.github.com/zh/issues/tracking-your-work-with-issues/learning-about-issues/about-issues).
- 审查: [GitHub's docs](https://docs.github.com/zh/pull-requests/reference/pull-request-reviews) use 审查, 评审 and 审阅 for
  it, and 请求更改 for request changes. 请求 is an agent's request here, so a reviewer 要求更改.
- 压缩合并 for a squash merge: [GitHub's docs](https://docs.github.com/zh/pull-requests/collaborating-with-pull-requests/incorporating-changes-from-a-pull-request/about-pull-request-merges).
- A machine's name is the user's, so it stands in “” (`“{machine}”上的触发器草稿`). The name of a repository's folder, a branch
  or a pane does not, and takes no space beside it in the text (`保留{repo}`).
- 检查: [GitHub's docs](https://docs.github.com/zh/pull-requests/reference/status-checks), for its own checks; the
  repository's check commands that Termote runs take the same word.
- 基准分支: the dialogs said so first. GitHub's docs and VS Code say 基础分支.
- 主 worktree: git's own name is "main worktree"; Claude Code's docs say 主检出 for the main checkout.
- git 钩子: [Pro Git](https://git-scm.com/book/zh/v2/%E8%87%AA%E5%AE%9A%E4%B9%89-Git-Git-%E9%92%A9%E5%AD%90).

#### Files, Changes and worktree setup

| English                                                    | Simplified Chinese                     |
| ---------------------------------------------------------- | -------------------------------------- |
| stage, unstage; staged, not staged, untracked              | 暂存，取消暂存；已暂存、未暂存、未跟踪 |
| index (of git)                                             | 暂存区                                 |
| working tree, working copy                                 | 工作树                                 |
| a change of a file's diff (a hunk)                         | 第 {n} 处更改                          |
| blame                                                      | Blame (the button); blame 信息         |
| last commit                                                | 最近一次提交                           |
| check out (a branch)                                       | 检出                                   |
| base (of a new branch)                                     | 基准分支                               |
| ignored (by git)                                           | 被忽略                                 |
| review; comment (on lines)                                 | 审查；评论                             |
| sensitive file; may contain secrets                        | 敏感文件；可能包含密码、密钥等信息     |
| delete permanently; restore (from the trash)               | 永久删除；恢复                         |
| the pane's folder, the pane's directory                    | 窗格所在的文件夹                       |
| source, preview, outline (of a file)                       | 源码，预览，大纲                       |
| keep open (a tab shown as a preview)                       | 保持打开                               |
| wrap lines                                                 | 自动换行                               |
| match case, whole word, regular expression                 | 区分大小写，全字匹配，正则表达式       |
| find (in what is open); search (in files)                  | 查找；搜索                             |
| encoding, delimiter                                        | 编码，分隔符                           |
| row, column, header row, record (of a table); pin a column | 行，列，标题行，记录；固定列           |
| sheet (of a spreadsheet)                                   | 工作表                                 |
| library (of Excalidraw)                                    | 素材库                                 |
| symlink                                                    | 符号链接                               |
| setup, teardown, check (commands of a worktree)            | 初始化，清理，检查                     |
| proposal (of a worktree setup)                             | 方案                                   |
| Finder; Explorer (of Windows)                              | 访达；文件资源管理器                   |

- 暂存, 放弃更改, 全字匹配, 大纲, 访达 and 文件资源管理器:
  [VS Code's language pack](https://github.com/microsoft/vscode-loc/tree/main/i18n/vscode-language-pack-zh-hans).
- Blame stays in English: VS Code's language pack (`Git Blame`) and
  [GitHub's docs](https://docs.github.com/zh/repositories/working-with-files/using-files/viewing-and-understanding-files)
  (单击“Blame”) both show it so on the control, and say 追溯 only where they describe it. 追溯 alone on a button does not
  say what it shows.
- The main checkout is 主 worktree, as in the Plan: 检出 is only the act, and the screens say worktree for the rest. VS
  Code says 工作树 for a worktree; here that is only git's working tree, as worktree stays in English.
- 素材库: [Excalidraw's own Chinese](https://github.com/excalidraw/excalidraw/blob/master/packages/excalidraw/locales/zh-CN.json).
- 条目 for an entry of a worktree setup's lists, not 项目, which is read as a project there.
- 恢复 for what comes back from the trash, 还原 only for the size of a pane.

#### The desktop app and notifications

| English                                                | Simplified Chinese                             | Why                                                                    |
| ------------------------------------------------------ | ---------------------------------------------- | ---------------------------------------------------------------------- |
| Copy (the Edit menu of macOS)                          | 拷贝                                           | macOS's own word, in that menu alone; 复制 everywhere else             |
| View (menu)                                            | 显示                                           | macOS's word; Linux shows the same menu                                |
| Services, Hide Others, Show All, Bring All to Front    | 服务, 隐藏其他, 全部显示, 前置全部窗口         | macOS's own items                                                      |
| Zoom (the Window menu); Zoom In, Zoom Out, Actual Size | 缩放; 放大, 缩小, 实际大小                     | macOS's own items                                                      |
| Activity Monitor, Task Manager                         | 活动监视器, 任务管理器                         | The names macOS and Windows show                                       |
| Library (of Microsoft Store)                           | 库                                             | Microsoft's support pages in Chinese                                   |
| passphrase (of an SSH key)                             | 密码短语                                       | Not 密码, which is Termote's; GitHub's and Microsoft's docs use it     |
| checksum, signature (of a release)                     | 校验和, 签名                                   |                                                                        |
| installer                                              | 安装程序                                       | As in Settings                                                         |
| listen on a port; a port in use                        | 监听端口; 正被其他程序使用                     |                                                                        |
| quit, close, restart, reload … anyway                  | 仍要退出, 仍要关闭, 仍要重新启动, 仍要重新加载 | 仍要 as on the web app's buttons                                       |
| take agents along (to another backend)                 | 带上智能体                                     | They end here and go on there; 迁移 would promise that they never stop |
| out of date (a notification)                           | 已过期                                         |                                                                        |
| allow once, deny (a permission, on a notification)     | 允许一次, 拒绝                                 |                                                                        |
| reply (to an agent's finished turn)                    | 回复                                           | 回答 is for a question it asked                                        |
| Termote said:                                          | Termote 提示：                                 | Before a message in English, as the CLI wrote it                       |

- The words of the Edit, View and Window menus are those of macOS 27 in Chinese (TextEdit, Preview, Notes and
  Terminal).
- 库: [Microsoft Support](https://support.microsoft.com/zh-cn/windows/get-updates-for-apps-and-games-in-microsoft-store-a1fe19c0-532d-ec47-7035-d1c5a1dd464f).
  密码短语: [GitHub Docs](https://docs.github.com/zh/authentication/connecting-to-github-with-ssh/working-with-ssh-key-passphrases)
  and [Microsoft Learn](https://learn.microsoft.com/zh-cn/windows-server/administration/openssh/openssh_keymanagement),
  which use 密码 and 口令 beside it.
- The path to a setting is written with `>` in `shortcut.failedBody`, not the › of the web app: a desktop text keeps the
  marks of its English.
- A notification of the desktop app and a push say the same words as the page's own (`dialogs.notify.*`).

[README.zh-CN.md](../README.zh-CN.md) differs in these, and was left as it is:

| English                         | README.zh-CN.md           | Here                   | Why                                                                                                |
| ------------------------------- | ------------------------- | ---------------------- | -------------------------------------------------------------------------------------------------- |
| agent, subagent                 | 代理, 子代理, once 智能体 | 智能体, 子智能体       | 代理 is also the word for a proxy, which Termote's settings and its README name too (反向代理)     |
| Chat, Files, Changes, Plan, ... | kept in English           | 对话, 文件, 更改, 计划 | The README was written for an app in English; the names follow the app once it speaks Chinese      |
| changes (of git)                | 变更                      | 更改                   | The word of VS Code, GitHub and JetBrains IDEs in Chinese, for the view and for what it lists      |
| Tasks (the view)                | kept in English           | 脚本                   | 任务 is the README's word for a job of the plan; two things on neighbouring screens would share it |
| tap, click                      | 点一下, 点击              | 点击                   | One word for a phone and a desktop                                                                 |
