import type en from '../en/jobs'
import type { PartialTranslation } from '../types'

export default {
  'jobs.title': '计划',
  'jobs.new': '新建任务',
  'jobs.readFailed': '无法读取计划，当前显示上次读取的内容',
  'jobs.none': '还没有任务',
  'jobs.noneHint': '自己添加，或让<link>编排器</link>来规划',
  'jobs.noneOpen': '所有任务都已结束',
  'jobs.outdated.title': '此机器上的 Termote 版本过旧，无法显示计划',
  'jobs.outdated.hint':
    '请在该机器上运行 termote update；如果是用 Homebrew 安装的，请运行 brew upgrade termote && termote restart',
  'jobs.noneOpenHint': '已结束的任务在下方列表中',
  'jobs.group.waiting': '等你处理 · {count}',
  'jobs.group.unread': '结果未读 · {count}',
  'jobs.group.running': '运行中 · {count}',
  'jobs.group.review': '待审查 · {count}',
  'jobs.group.todo': '待办 · {count}',
  'jobs.group.finished': '已结束 · {count}',
  'jobs.group.finishedExpiring_other': '已结束 · {total} · {count} 个即将移除',
  'jobs.waitingNone': '没有任务等你处理',
  'jobs.openCount_other': '{count} 个未完成的任务',
  'jobs.groupEmpty': '{name} 0',
  'jobs.groupName.waiting': '等你处理',
  'jobs.groupName.unread': '结果未读',
  'jobs.groupName.running': '运行中',
  'jobs.groupName.review': '待审查',
  'jobs.groupName.todo': '待办',
  'jobs.groupName.finished': '已结束',
  'jobs.table.label': '已结束的任务',
  'jobs.table.job': '任务',
  'jobs.table.state': '状态',
  'jobs.table.worktree': 'worktree',
  'jobs.table.changes': '更改',
  'jobs.table.updated': '更新时间',
  'jobs.filter.label': '显示的工作区',
  'jobs.filter.all': '所有工作区',
  'jobs.filter.none': '无工作区',
  'jobs.filter.group': '按工作区分组',
  'jobs.search.label': '查找任务',
  'jobs.search.placeholder': '按标题、分支等查找…',
  'jobs.search.none': '没有与“{query}”匹配的未完成任务',
  'jobs.search.noneHint':
    '搜索范围为所显示任务的标题、ID、提示词、备注、工作区、分支、窗格、智能体、议题和拉取请求',
  'jobs.search.noneHintBrief':
    '搜索范围为所显示任务的标题、ID、工作区、分支、窗格和拉取请求',
  'jobs.search.finishedHint_other': '有 {count} 个已结束的任务匹配，见下方列表',
  'jobs.layout.label': '计划的布局',
  'jobs.layout.columns': '分栏',
  'jobs.layout.graph': '关系图',
  'jobs.graph.label': '有前置任务的任务',
  'jobs.graph.empty': '还没有任务需要等待其他任务',
  'jobs.graph.seeAbove': '→ {title}，见上方',
  'jobs.graph.outside': '不在当前显示的任务中',
  'jobs.graph.ready': '可以开始',
  'jobs.graph.isolated_other':
    '另有 {count} 个任务没有依赖关系，请在<link>分栏</link>中查看',
  'jobs.graph.dialogWaiting_other': '其中 {count} 个等你处理',
  'jobs.priority.high': '高优先级',
  'jobs.priority.normal': '普通优先级',
  'jobs.priority.low': '低优先级',
  'jobs.finishedKeep_other':
    '已结束的任务如果 {count} 天没有改动，会在计划下一次变动时移除；改动过的任务会继续保留。',
  'jobs.finishedCap':
    '计划达到 {max} 个任务时，会先移除最早结束的任务来腾出位置。',
  'jobs.expiry.soon_other': '{count} 天后可能移除',
  'jobs.expiry.due': '等待移除',
  'jobs.expiry.soonLong_other': '如果没有改动，此任务可能在 {count} 天后移除',
  'jobs.expiry.dueLong':
    '已过保留期：除非你改动它，否则此任务会在计划下一次变动时移除',
  'jobs.expiry.dueLongNoEdit': '已过保留期：此任务会在计划下一次变动时移除',
  'jobs.state.todo': '待办',
  'jobs.state.active': '进行中',
  'jobs.state.review': '待审查',
  'jobs.state.done': '已完成',
  'jobs.state.failed': '失败',
  'jobs.state.abandoned': '已放弃',
  'jobs.live.working': '工作中',
  'jobs.live.blocked': '等你处理',
  'jobs.live.background': '等待后台工作',
  'jobs.live.idle': '空闲',
  'jobs.live.unread': '本轮已结束，结果未读',
  'jobs.live.gone': '智能体已不再运行',
  'jobs.live.unknown': '无法读取',
  'jobs.card.openPane': '打开窗格{ref}',
  'jobs.card.commits_other': '{count} 个提交',
  'jobs.card.files_other': '{count} 个文件有更改',
  'jobs.card.filesShort_other': '{count} 个文件',
  'jobs.card.grants': '生效中的授权',
  'jobs.card.grantCount_other': '{count} 项授权',
  'jobs.card.grantsButton': '授权',
  'jobs.card.grantsFor': '“{title}”的授权',
  'jobs.card.edit': '编辑',
  'jobs.card.editFor': '编辑“{title}”',
  'jobs.card.prompt': '提示词',
  'jobs.card.note': '备注',
  'jobs.card.dir': 'worktree 文件夹',
  'jobs.card.delegated': '按授权代答',
  'jobs.card.history': '历史记录',
  'jobs.card.waitsOn_other': '等待 {count} 个任务',
  'jobs.card.waitsOnFailed_other': '{count} 个失败或已放弃',
  'jobs.card.waitsOnNames': '等待：{names}',
  'jobs.card.waitsOnYou': '等你回答',
  'jobs.card.waitsOnYouIds': '等你回答 {ids}',
  'jobs.card.unlocks_other': '{count} 个任务在等它',
  'jobs.card.unlocksNames': '在等它的任务：{names}',
  'jobs.card.workspace': '所在工作区：{name}',
  'jobs.card.assignedBy': '由{ref}分配',
  'jobs.owner.chip': '编排器：{ref}',
  'jobs.owner.clear': '显示所有编排器的任务',
  'jobs.detail.close': '关闭详情',
  'jobs.detail.previous': '本栏的上一个任务',
  'jobs.detail.next': '本栏的下一个任务',
  'jobs.detail.place': '{group} · 第 {n} 个，共 {total} 个',
  'jobs.detail.state': '状态',
  'jobs.detail.agent': '智能体',
  'jobs.detail.branch': '分支',
  'jobs.detail.changes': '更改',
  'jobs.detail.folder': '文件夹',
  'jobs.detail.id': 'ID',
  'jobs.detail.copyId': '复制 ID',
  'jobs.detail.copyIdFor': '复制“{title}”的 ID',
  'jobs.detail.idLine':
    'Termote 任务 {id}（“{title}”），查看命令：termote agents job show {id}',
  'jobs.detail.idCopied': '已复制',
  'jobs.detail.idCopyFailed': '复制失败',
  'jobs.detail.grantsCount': '授权 · {count}',
  'jobs.detail.priority': '优先级',
  'jobs.detail.workspace': '工作区',
  'jobs.detail.assignedBy': '分配者',
  'jobs.detail.assignedByRunning': '仍在运行的编排器',
  'jobs.detail.assignedByGone': '已不再运行的编排器',
  'jobs.detail.assignedFromOther': '另一个 Termote 上的编排器',
  'jobs.detail.issue': '议题',
  'jobs.detail.waitsOn': '前置任务',
  'jobs.detail.neededBy': '后续任务',
  'jobs.detail.jobGone': '计划中已没有此任务',
  'jobs.event.created': '已添加',
  'jobs.event.started': '已启动',
  'jobs.event.continued': '已继续',
  'jobs.event.sent': '已发送消息',
  'jobs.event.read': '已读取本轮结果',
  'jobs.event.answered': '已回应请求',
  'jobs.event.delegated': '已按授权回应请求',
  'jobs.event.reported': '已将请求告知编排器',
  'jobs.event.stopped': '已停止本轮',
  'jobs.event.diff': '已统计更改',
  'jobs.event.state': '状态已更改',
  'jobs.event.agent': '已交给智能体',
  'jobs.event.note': '备注已更改',
  'jobs.event.grant': '已授权',
  'jobs.event.revoked': '授权已结束',
  'jobs.event.pr': '关联的拉取请求有增减',
  'jobs.event.ci': '检查',
  'jobs.event.ci_sent': '已将未通过的检查发给智能体',
  'jobs.event.ci_failed_send': '未能发送未通过的检查',
  'jobs.event.review': '有新的审查意见',
  'jobs.event.review_sent': '已将审查意见发给智能体',
  'jobs.event.review_failed_send': '未能发送审查意见',
  'jobs.event.priority': '优先级已更改',
  'jobs.event.after': '前置任务已更改',
  'jobs.event.workspace': '工作区已更改',
  'jobs.event.issue': '议题已更改',
  'jobs.event.deps': '有前置任务已从计划中移除',
  'jobs.edit.title': '编辑“{title}”',
  'jobs.edit.titleLabel': '标题',
  'jobs.edit.promptLabel': '提示词',
  'jobs.edit.promptHint': '要智能体做什么。编排器启动任务时会发送这段内容',
  'jobs.edit.noteLabel': '备注',
  'jobs.edit.stateLabel': '状态',
  'jobs.edit.paneLabel': '智能体',
  'jobs.edit.paneKeep': '保留当前智能体',
  'jobs.edit.paneNone': '还没有智能体',
  'jobs.edit.paneEndsGrants': '把任务交给另一个智能体后，它的所有授权都会结束',
  'jobs.edit.priorityLabel': '优先级',
  'jobs.edit.priority.high': '高',
  'jobs.edit.priority.normal': '普通',
  'jobs.edit.priority.low': '低',
  'jobs.edit.afterLabel': '前置任务',
  'jobs.edit.afterHint': '这些任务全部完成后，此任务才可以开始',
  'jobs.edit.afterSearch': '按标题查找任务',
  'jobs.edit.afterNone': '没有其他未完成的任务',
  'jobs.edit.afterNoMatch': '没有匹配的任务',
  'jobs.edit.afterMax': '最多可设置 {max} 个前置任务',
  'jobs.edit.afterDependent': '在等此任务',
  'jobs.edit.workspaceLabel': '工作区',
  'jobs.edit.workspaceNone': '无工作区',
  'jobs.edit.workspaceBound': '任务启动时已确定',
  'jobs.edit.issueLabel': '议题',
  'jobs.edit.issueFrom': '从议题创建',
  'jobs.edit.issueChange': '更换议题',
  'jobs.edit.issueRemove': '移除议题 {issue}',
  'jobs.edit.issueHint': '会要求任务的智能体先阅读此议题',
  'jobs.edit.issueBound': '任务启动后不可更改',
  'jobs.issue.search': '搜索未关闭的议题',
  'jobs.issue.loading': '正在读取议题…',
  'jobs.issue.none': '没有未关闭的议题',
  'jobs.issue.noMatch': '没有匹配的议题',
  'jobs.issue.failed': '无法读取议题',
  'jobs.issue.close': '关闭列表',
  'jobs.issue.stranger': '非仓库成员',
  'jobs.issue.linked': '已关联任务“{title}”',
  'jobs.issue.closed': '已关闭',
  'jobs.issue.closes': '{prs} 合并后关闭',
  'jobs.issue.missing':
    '没有拉取请求会关闭议题 #{number}：请让智能体在拉取请求的正文中写上“Closes {issue}”',
  'jobs.edit.titleEmpty': '请填写任务标题',
  'jobs.edit.titleLong': '标题不能超过 {max} 个字符',
  'jobs.edit.conflict':
    '编辑期间，此任务在别处有改动。现在显示的是最新内容，请重新修改',
  'jobs.edit.failed': '无法保存任务',
  'jobs.edit.save': '保存',
  'jobs.edit.add': '添加',
  'jobs.edit.delete': '删除',
  'jobs.edit.deleteTitle': '删除“{title}”？',
  'jobs.edit.deleteBody':
    '任务及其历史记录会从计划中删除，它的智能体和 worktree 保持不变。',
  'jobs.grant.title': '“{title}”的授权',
  'jobs.grant.intro':
    '授权后，编排器可以代你回应此任务的智能体发出的某一类权限请求，直到授权结束',
  'jobs.grant.cannot':
    '只有用密码登录的浏览器，或拥有完整权限的已配对设备，才能添加或结束授权。此浏览器两者都不是（未登录，或使用的是 Basic 认证）',
  'jobs.grant.active': '生效中',
  'jobs.grant.none': '没有生效中的授权',
  'jobs.grant.runLabel': '运行：{prefix}',
  'jobs.grant.editLabel': '编辑 worktree 中的文件',
  'jobs.grant.pinnedPane': '仅限窗格{ref}中的智能体',
  'jobs.grant.pinnedDir': '文件夹：{dir}',
  'jobs.grant.pinnedBoth': '仅限窗格{ref}中的智能体，文件夹 {dir}',
  'jobs.grant.leftMinutes': '{n} 分钟后结束',
  'jobs.grant.leftHours': '{n} 小时后结束',
  'jobs.grant.uses_other': '已使用 {count} 次',
  'jobs.grant.revoke': '结束',
  'jobs.grant.revokeName': '结束授权“{label}”',
  'jobs.grant.revokeTitle': '结束此授权？',
  'jobs.envConfirm.note_other':
    '编排器要清理此任务，等你确认：移除 worktree 会删除 {count} 个被 git 忽略的 .env 文件，主 worktree 中没有内容相同的副本',
  'jobs.envConfirm.myNote_other':
    '清理还需要你再确认一次：移除 worktree 会删除 {count} 个被 git 忽略的 .env 文件，主 worktree 中没有内容相同的副本',
  'jobs.envConfirm.myTabsNote_other':
    '清理还需要你再确认一次：移除 worktree 会关闭其工作区中的另外 {count} 个标签页，里面都是停在提示符处的 shell',
  'jobs.envConfirm.myBody':
    '它们会随 worktree 一起永久删除。如有需要，请先另外保存。',
  'jobs.cleanup.button': '结束并清理',
  'jobs.cleanup.running': '正在清理…',
  'jobs.cleanup.title': '结束并清理此任务？',
  'jobs.cleanup.tab': '关闭“{workspace}”中的标签页“{tab}”',
  'jobs.cleanup.worktree':
    '永久删除 worktree {dir}，包括其中所有被 git 忽略的文件（构建产物、已安装的依赖包、本地设置）',
  'jobs.cleanup.branch':
    '如果拉取请求已合并，则删除分支{branch}；否则保留该分支',
  'jobs.cleanup.worktreeLeft':
    '保留 worktree {dir}（分支{branch}）及其中的所有文件，因为它不是此任务创建的',
  'jobs.cleanup.review': '将任务标记为已完成',
  'jobs.cleanup.unread':
    '编排器还没有读取智能体的最后一次回答（{ago}）。如果你也没看过，请先查看。',
  'jobs.cleanup.unreadNoTime':
    '编排器还没有读取智能体的最后一次回答。如果你也没看过，请先查看。',
  'jobs.cleanup.done': '任务已清理',
  'jobs.cleanup.unanswered':
    '没有收到响应，清理可能仍在进行，请稍后再查看此任务',
  'jobs.cleanup.unsaved': '清理已完成，但无法将任务保存为已完成，请自行标记',
  'jobs.cleanup.unsavedFinished':
    '清理已完成，但无法更新任务记录。以后如果在同一文件夹中创建 worktree，它可能仍被视为属于此任务',
  'jobs.envConfirm.review': '查看文件',
  'jobs.envConfirm.dismiss': '忽略',
  'jobs.envConfirm.title': '随 worktree 一起删除这些文件？',
  'jobs.envConfirm.body':
    '它们会随 worktree 一起永久删除，任务也会按编排器的要求清理。如有需要，请先另外保存。',
  'jobs.envConfirm.confirm': '删除并清理',
  'jobs.envConfirm.done': '任务已清理',
  'jobs.envConfirm.failed': '无法连接服务器',
  'jobs.envConfirm.noGrant': '请在用密码登录的浏览器或已配对的设备上确认',
  'jobs.envConfirm.tabsNote_other':
    '编排器要清理此任务，等你确认：移除 worktree 会关闭其工作区中的另外 {count} 个标签页，里面都是停在提示符处的 shell',
  'jobs.envConfirm.alsoFiles_other':
    '还会删除 {count} 个被 git 忽略的 .env 文件，主 worktree 中没有内容相同的副本',
  'jobs.envConfirm.reposNote_other':
    '编排器要清理此任务，等你确认：移除 worktree 会删除 {count} 个独立的 git 仓库，它们位于被 git 忽略的文件夹中',
  'jobs.envConfirm.myReposNote_other':
    '清理还需要你再确认一次：移除 worktree 会删除 {count} 个独立的 git 仓库，它们位于被 git 忽略的文件夹中',
  'jobs.envConfirm.alsoRepos_other':
    '还会删除 {count} 个独立的 git 仓库，它们位于被 git 忽略的文件夹中',
  'jobs.envConfirm.reposBody':
    '这些是 git 仓库或链接的 worktree：其中的文件会被删除，保存在这些文件夹内的 git 历史也会一并删除，包括从未推送的提交。Termote 不会查看其中的内容，里面也可能有 .env 文件。',
  'jobs.envConfirm.reviewRepos': '查看详情',
  'jobs.envConfirm.reposTitle': '随 worktree 一起删除这些内容？',
  'jobs.envConfirm.tabsReposTitle':
    '关闭这些标签页，并随 worktree 一起删除其余内容？',
  'jobs.envConfirm.reviewTabs': '查看标签页',
  'jobs.envConfirm.reviewBoth': '查看标签页和文件',
  'jobs.envConfirm.tabsTitle': '移除 worktree 时关闭这些标签页？',
  'jobs.envConfirm.bothTitle':
    '关闭这些标签页，并随 worktree 一起删除这些文件？',
  'jobs.envConfirm.tabsBody':
    '每个标签页中都是停在提示符处的 shell，关闭后只会丢失已有的输出。关闭前会逐个再检查一次，如果其中有程序在运行，清理就会停止。',
  'jobs.envConfirm.closeConfirm': '关闭并清理',
  'jobs.grant.revoked': '授权已结束',
  'jobs.grant.new': '新建授权',
  'jobs.grant.kind': '允许编排器代答的内容',
  'jobs.grant.kindBash': '运行命令',
  'jobs.grant.kindEdit': '编辑文件',
  'jobs.grant.prefix': '命令前缀',
  'jobs.grant.prefixHint':
    '前缀由程序名和你允许的命令组成，写法与平时输入时相同：npm test、pnpm run lint、cargo build、go test -run、rg -n。只有两种命令会被代答：与前缀完全相同的命令，以及在前缀和一个空格之后只跟着非选项词的命令（这些词都不以 -、@、+ 或 /name: 开头）。需要的选项请写进前缀。rg、cat、grep 等工具只能读取任务的 worktree 中的文件；如果授权时智能体不在该 worktree 中工作，则只能读取它当时所在文件夹中的文件',
  'jobs.grant.runsCode':
    '测试、构建或脚本命令会运行智能体可以修改的代码：pnpm test 会运行它的测试文件，以及 package.json 中 test 声明的任何内容；go test 会运行包中的测试。只有在你愿意让智能体运行这些代码时，才授权此类命令',
  'jobs.grant.problem.empty': '请输入命令前缀',
  'jobs.grant.problem.length': '前缀不能超过 200 个字符',
  'jobs.grant.problem.chars':
    '只能使用普通的词，词之间用一个空格分隔：不能有引号、制表符，也不能有 ; & | $ ( ) { } * ? [ ] ~ \\ ` > < ! #',
  'jobs.grant.problem.program':
    '不能授权此程序。可以授权的有：npm、pnpm、yarn、cargo、go、dotnet、pip、vitest、biome 和 ruff（须带上它们的某个命令），以及 rg、grep、ls、cat、head、tail、wc、diff、eslint、jest 和 pytest。只写程序名，不要带路径或 .exe',
  'jobs.grant.problem.command':
    '请在程序名后写出你允许的完整命令：npm test、cargo build、pip show。run 后面还要写脚本名（写 pnpm run lint，不要写 pnpm lint）。install 和 ci 后面不能带包名，npm audit 后面不能带 fix。命令前的选项要写成 --x=y',
  'jobs.grant.problem.path':
    'rg、cat、grep 等工具只能读取授权所限文件夹中的文件（worktree，或智能体所在的文件夹）：路径不能以 / 或 C: 这样的盘符开头，也不能包含 ..',
  'jobs.grant.editHint':
    '智能体请求编辑任务的 worktree 中的文件时，会被代答；下列始终不涵盖的文件除外',
  'jobs.grant.editOutsideWorktree':
    '任务的智能体现在不在任务的 worktree 中工作，而编辑文件的授权只涵盖 worktree',
  'jobs.grant.editNeedsWorktree': '此任务没有 worktree，无法授权编辑文件',
  'jobs.grant.editDenied':
    '始终不涵盖：智能体的设置（.claude/、.codex/、.opencode/、.agents/、.mcp.json、opencode.json、CLAUDE.md、AGENTS.md）、.git、.cargo/、package.json、锁文件、Makefile、justfile、CI 流水线、.env 文件、git 钩子（.lefthook/、lefthook.yml、lefthook-local.yml、.husky/、.githooks/、core.hooksPath 指定的文件夹）、编辑器设置（.vscode/、.idea/）、.github/workflows/、.github/actions/ 和 node_modules/',
  'jobs.grant.duration': '有效期',
  'jobs.grant.untilDone': '直到任务结束（最长 24 小时）',
  'jobs.grant.forMinutes': '{n} 分钟',
  'jobs.grant.forHours_other': '{count} 小时',
  'jobs.grant.give': '添加授权',
  'jobs.grant.given': '授权已生效',
  'jobs.grant.noAgent': '任务未完成，且已交给正在运行的智能体时，才能新建授权',
  'jobs.grant.failed': '无法更改授权',
  'jobs.grant.kindCI': '发送检查',
  'jobs.grant.ciLabel': '将未通过的检查发给智能体',
  'jobs.grant.ciHint':
    '任务的拉取请求有新提交且检查未通过时，服务器会在智能体空闲时告诉它拉取请求的编号，以及如何读取未通过的检查，最多 {count} 次。服务器不会发送检查的名称（可能是别人写的），也不会发送来自其他仓库的拉取请求。',
  'jobs.grant.rounds': '已发送 {used} 次，最多 {most} 次',
  'jobs.grant.kindReview': '发送审查意见',
  'jobs.grant.reviewLabel': '将新的审查意见发给智能体',
  'jobs.grant.reviewHint':
    '任务的拉取请求在最新提交上收到新的审查意见（要求更改或留有评论）时，服务器会在智能体空闲时告诉它拉取请求的编号、审查意见的数量和读取方法，最多 {count} 次。只计入对仓库有权限的人，以及在此选择的机器人的审查意见。服务器不会发送审查意见的内容和作者，但智能体随后会读取该拉取请求的所有评论，不论是谁写的。拉取请求的作者回复讨论，不算新的审查意见。',
  'jobs.grant.bots': '计入哪些审查机器人的意见',
  'jobs.grant.botsNone':
    '任务的拉取请求中还没有出现过审查机器人，可输入用户名来添加',
  'jobs.grant.botAdd': '审查机器人的 GitHub 用户名',
  'jobs.grant.botAddButton': '添加',
  'jobs.grant.botInvalid': '这不是有效的 GitHub 用户名',
  'jobs.grant.botTooMany': '最多 {count} 个机器人',
  'jobs.grant.botsOf': '机器人：{bots}',
  'jobs.review.count_other': '{count} 条审查意见',
  'jobs.review.notCounted_other': '{count} 条未计入',
  'jobs.review.send': '将新的审查意见发给智能体',
  'jobs.review.autoSent': '已自动发送审查意见：{prs}',
  'jobs.ci.title': '拉取请求',
  'jobs.ci.none': '任务的分支还没有拉取请求',
  'jobs.ci.checked': '{ago}检查过',
  'jobs.ci.refresh': '重新检查',
  'jobs.ci.refreshing': '正在检查…',
  'jobs.ci.send': '将未通过的检查发给智能体',
  'jobs.ci.sendAgain': '已发送 · 再次发送',
  'jobs.ci.sending': '正在发送…',
  'jobs.ci.sent': '已发给智能体',
  'jobs.ci.queued': '智能体正在工作，完成后会读取',
  'jobs.ci.failed': '操作失败',
  'jobs.ci.autoSent': '已自动发送：{prs}',
  'jobs.ci.count_other': '{count} 个 PR',
  'jobs.ci.chipLabel': '拉取请求 {numbers}：{state}',
  'jobs.ci.worst.fail': '检查未通过',
  'jobs.ci.worst.pending': '检查运行中',
  'jobs.ci.worst.open': '未合并',
  'jobs.ci.worst.draft': '草稿',
  'jobs.ci.worst.merged': '全部已合并',
  'jobs.ci.state.open': '未合并',
  'jobs.ci.state.merged': '已合并',
  'jobs.ci.state.closed': '已关闭',
  'jobs.ci.state.draft': '草稿',
  'jobs.ci.checks.pending': '检查运行中',
  'jobs.ci.checks.pass': '检查已通过',
  'jobs.ci.checks.fail': '检查未通过',
  'jobs.ci.checks.none': '无检查',
  'jobs.ci.attached': '手动关联',
  'jobs.ci.notFound': '已关联，但找不到此编号的拉取请求',
  'jobs.ci.foreign': '来自其他仓库：不会自动发送',
  'jobs.ci.open': '打开拉取请求 {pr}',
  'jobs.ci.detach': '取消关联',
  'jobs.ci.detachName': '取消关联拉取请求 #{n}',
  'jobs.ci.attach': '关联',
  'jobs.ci.attachLabel': '按编号关联拉取请求',
  'jobs.ci.attachInvalid': '拉取请求的编号是从 1 开始的整数',
  'jobs.ci.allMerged':
    '所有拉取请求都已合并或关闭。确认结果没有问题后，请将任务设为已完成，再从工作区的 worktree 列表中移除它的 worktree。',
  'jobs.ci.setDone': '设为已完成',
  'jobs.asks.title': '等你回答',
  'jobs.asks.from': '来自{ref}',
  'jobs.asks.outdated':
    '此机器上的 Termote 版本过旧，无法保存编排器的问题。更新后即可在此回答',
  'jobs.asks.about': '相关任务：',
  'jobs.asks.aboutMachine': '相关任务：“{machine}”上的 {job}',
  'jobs.asks.choices': '{id} 的选项',
  'jobs.asks.answerLabel': '你对 {id} 的回答',
  'jobs.asks.send': '发送',
  'jobs.asks.sendFor': '发送对 {id} 的回答',
  'jobs.asks.sent': '已发送',
  'jobs.asks.queued': '已发送，智能体就绪后会读取',
  'jobs.asks.recorded': '回答已保存，等智能体空闲后自动输入',
  'jobs.asks.failed': '无法发送回答',
  'jobs.asks.dismiss': '忽略',
  'jobs.asks.dismissFor': '忽略 {id}',
  'jobs.asks.dismissConfirm': '忽略 {id}？提问的智能体会得知你选择不回答。',
  'jobs.asks.dismissConfirmGone':
    '忽略 {id}？提问的智能体已不再运行；如果它的对话恢复，会得知此事。',
  'jobs.asks.dismissCancel': '取消',
  'jobs.asks.dismissed': '已忽略 {id}',
  'jobs.asks.dismissFailed': '无法忽略此问题',
  'jobs.asks.gone':
    '提问的智能体已不再运行；你的回答会保存下来，等它的对话在该窗格中恢复后再转达',
  'jobs.asks.review.files': '{id} 中待审查的文件',
  'jobs.asks.review.viewer': '{path}，只读',
  'jobs.asks.review.unpreviewable': '无法在此显示该文件',
  'jobs.asks.review.readFailed': '无法读取文件',
  'jobs.asks.review.note': '给智能体的备注（要求更改时必填）',
  'jobs.asks.review.noteLabel': '你对 {id} 的备注',
  'jobs.asks.review.changed':
    '智能体提问后，这些文件有更改：{files}。请重新阅读；智能体会就新版本再次询问',
  'jobs.asks.review.approve': '批准',
  'jobs.asks.review.changes': '要求更改',
  'jobs.asks.review.signIn':
    '只有已登录 Termote 的浏览器才能回应审查，请登录后再批准或要求更改',
  'jobs.asks.delivery.title': '等待转达给智能体',
  'jobs.asks.delivery.pending': '已回答，等智能体空闲后自动输入',
  'jobs.asks.delivery.dismissedPending': '已忽略，智能体空闲后会得知',
  'jobs.asks.delivery.failed':
    '已回答，但无法自动输入给智能体，请在它的终端中告诉它',
  'jobs.asks.viewOnly_other': '有 {count} 个问题需要在拥有完整权限的设备上回答',
  'jobs.asks.more_other': '再显示 {count} 个问题',
  'jobs.asks.less': '只显示第一个',
  'jobs.asks.scrollMore': '滚动到下方的问题',
  'jobs.asks.hide': '暂时隐藏',
  'jobs.asks.show_other': '显示 {count} 个问题',
  'jobs.setup.open': '计划中的任务从哪里来',
  'jobs.setup.title': '让智能体规划任务',
  'jobs.setup.intro':
    '“新建任务”可以立即添加一个任务。安装编排器技能后，Claude Code 或 Codex 智能体会规划工作，并把任务分配给你的各个窗格。',
  'jobs.setup.fromTermote': '通过 Termote 安装',
  'jobs.setup.asPlugin': '作为插件安装',
  'jobs.setup.claude': 'Claude Code',
  'jobs.setup.codex': 'Codex',
  'jobs.setup.oneWay': '两种方式只选一种：如果都安装，智能体会看到重复的技能。',
  'jobs.setup.where': '请在运行 Termote 的机器上执行这些命令。',
  'jobs.setup.native':
    '编排器需要直接安装在主机上的 Termote（用 termote start 启动）。容器中不支持 termote agents。',
  'jobs.setup.docs': '编排器指南',
  'jobs.setup.copy': '复制 {command}',
  'jobs.check.title': '检查',
  'jobs.check.running': 'Termote 正在检查任务的成果',
  'jobs.check.slot': '检查正在等待空闲槽位',
  'jobs.check.slotSince': '{ago}开始等待空闲槽位：有其他高负载命令正在运行',
  'jobs.check.pending': '本轮已结束，接下来由 Termote 检查',
  'jobs.check.waiting': '智能体表示工作完成后运行',
  'jobs.check.held': '等待中：“自动化”已关闭，或还有问题没有回答',
  'jobs.check.none': '未运行',
  'jobs.check.passed': '已通过',
  'jobs.check.failed': '未通过',
  'jobs.check.stopped': '已中止，请查看',
  'jobs.check.rounds': '已提醒智能体 {count} 次，最多 {most} 次',
  'jobs.check.error.check_failed': '检查命令运行失败',
  'jobs.check.error.check_timed_out': '检查命令运行超时',
  'jobs.check.error.not_committed': '智能体有更改没有提交，或没有做任何提交',
  'jobs.check.error.no_mark': '智能体停下了，但没有表示工作已完成',
  'jobs.check.error.agent_stopped': '智能体表示无法继续',
  'jobs.check.error.agent_gone': '智能体已不再运行',
  'jobs.check.error.agent_interrupted': '智能体的这一轮被停止',
  'jobs.check.error.session_live':
    '智能体已被手动恢复，Termote 不再处理，由你接手',
  'jobs.check.error.prompt_not_sent': '提示词没有发送',
  'jobs.check.error.nudge_failed': 'Termote 无法在它的窗格中输入',
  'jobs.check.error.check_interrupted': '检查被中断的次数过多',
  'jobs.check.error.branch_changed':
    'worktree 所在的分支或提交历史与任务开始时不同',
  'jobs.check.error.worktree_gone': '任务的 worktree 已不存在',
  'jobs.check.error.check_submodules':
    '仓库含有子模块，或文件太多而无法确认有无子模块，因此不做检查',
  'jobs.check.error.unapproved': '任务运行期间，批准已失效',
  'jobs.check.error.check_no_room': '一小时内没有空闲槽位，检查没有运行',
  'jobs.check.error.other': '原因：{code}',
  'jobs.run.title': '自动运行',
  'jobs.run.summary': '{kind}，权限模式：{mode}',
  'jobs.run.from': '基于{base}',
  'jobs.run.noSetup': '不运行 worktree 初始化',
  'jobs.run.starting': 'Termote 正在启动它的智能体',
  'jobs.run.dialogClosed':
    'Termote 已停止尝试：智能体的信任对话框被关闭。点击“重试”可再启动一次',
  'jobs.run.tabLeft':
    'Termote 已停止尝试：启动失败后，它打开的标签页可能还在，但 Termote 无法分辨是哪一个。请先查看你的标签页，再重试',
  'jobs.run.worktreeLeft':
    'Termote 已停止尝试：启动失败后，它创建的 worktree 无法移除，留给你处理。请先查看，再重试',
  'jobs.run.gaveUp_other':
    '启动失败 {count} 次后，Termote 已停止尝试。请先解决问题，再重试',
  'jobs.run.promptPending': '智能体已启动，等它空闲后 Termote 会发送提示词',
  'jobs.run.started': '此任务已有智能体',
  'jobs.run.unsupported':
    '此服务器无法自动启动该智能体（受终端后端或系统限制）',
  'jobs.run.approved':
    '已批准。只要“自动化”已开启，机器有余力时 Termote 就会启动它',
  'jobs.run.used':
    '你的批准只能用于启动一次，现已使用。要再启动一次，请重新批准',
  'jobs.run.leftTab':
    '它打开的标签页可能还在，但 Termote 无法分辨是哪一个：请先查看你的标签页',
  'jobs.run.leftWorktree': '它创建的 worktree 无法移除，留给你处理：请先查看',
  'jobs.run.cliStart':
    '批准后，即使“自动化”已关闭，编排器也可以用 {command} 按此处显示的内容启动此任务。',
  'jobs.run.cliStartAfter':
    '要等前置任务通过检查或由你放行后，它才会启动，并基于前置任务的成果继续。',
  'jobs.run.once':
    '由于该模式会放宽权限，每次批准只能启动一次，不论由“自动化”还是编排器启动。',
  'jobs.run.changed': '批准后内容有变化，请重新批准',
  'jobs.run.folder': '运行位置：{path}',
  'jobs.run.folderApproved':
    '你批准的运行位置是 {path}。除非重新批准，否则它只会在那里启动',
  'jobs.run.waiting': '等你批准',
  'jobs.run.approvedWaits': '已批准，但还不能启动：{reason}',
  'jobs.run.cannotYet': '还不能启动：{reason}',
  'jobs.run.waits.run_no_workspace':
    '它的仓库没有在任何工作区中打开。请在工作区中打开该仓库',
  'jobs.run.waits.run_no_folder':
    '工作区的各个窗格在不同的文件夹中。请把它们都切换到任务要运行的文件夹',
  'jobs.run.waits.workspace_elsewhere':
    '它的工作区已不在原来的仓库中。请把工作区的第一个窗格切换回该仓库，或将任务移到该仓库的工作区',
  'jobs.run.waits.checkout_closed':
    '任务要在仓库的主 worktree 中运行，但没有工作区打开它。请在工作区中打开主 worktree',
  'jobs.run.waits.folder_moved':
    '它的工作区所在的文件夹与你批准时不同。请切换回原来的文件夹，或重新批准',
  'jobs.run.lastError': '上次失败：{reason}',
  'jobs.card.startFailed': '启动失败：{reason}',
  'jobs.run.error.run_no_folder':
    '工作区的各个窗格在不同的文件夹中，Termote 无法确定在哪里启动。请把它们都切换到你批准的文件夹，或为这次运行指定 worktree',
  'jobs.run.error.tab_open_failed':
    '终端后端没有打开标签页。请确认后端正在运行，且工作区仍处于打开状态',
  'jobs.run.error.pane_other_folder':
    '新终端打开的文件夹与任务的文件夹不同。请确认该文件夹仍然存在，且 shell 的启动文件不会切换文件夹',
  'jobs.run.error.pane_not_shown':
    '新终端没有及时出现，可能是机器繁忙。请等机器空闲后重试',
  'jobs.run.error.tab':
    'Termote 无法在工作区的文件夹中打开标签页。请确认工作区已打开，且它的窗格位于仓库的文件夹中',
  'jobs.run.error.snapshot': 'Termote 无法读取窗格。请确认终端后端正在运行',
  'jobs.run.error.no_workspace':
    '没有打开可供任务启动的工作区。请在工作区中打开它的仓库；如果任务由未设置分支的定时任务或触发器创建，则需要打开主 worktree',
  'jobs.run.error.run_mismatch':
    '任务已不在启动时指定的工作区中。请在它现在所在的工作区中重新启动',
  'jobs.run.error.worktree':
    'Termote 无法创建或打开它的 worktree。请确认分支名称未被占用、基准分支存在，且后端支持创建 worktree',
  'jobs.run.error.worktree_left':
    '启动失败后，它创建的 worktree 无法移除。请先查看，再重试',
  'jobs.run.error.tab_left':
    '它打开的标签页可能还在，但 Termote 无法分辨是哪一个。请先查看你的标签页，再重试',
  'jobs.run.error.mode':
    '此服务器无法以该模式启动该智能体。请为这次运行选择其他模式',
  'jobs.run.error.start':
    'Termote 无法在新终端中输入智能体的启动命令。请确认那里的 shell 已就绪，再重试',
  'jobs.run.error.start_exited':
    '智能体启动后立即退出。请在那里的终端中手动运行一次，查看原因：可能没有安装，或没有登录',
  'jobs.run.error.start_timeout':
    '智能体没有及时出现。请在那里的终端中手动运行一次，看看它在等什么',
  'jobs.run.error.ended':
    '智能体启动期间，任务被结束。要启动任务，请将其状态改回“待办”',
  'jobs.run.error.unapproved':
    '启动期间批准失效，或工作区切换到了与批准时不同的文件夹。请将工作区切换回来，或重新批准（由定时任务或触发器创建的，则重新保存该定时任务或触发器）',
  'jobs.run.error.abandoned': '启动过程被中断，例如 Termote 重新启动了。请重试',
  'jobs.run.error.dialog_closed':
    '智能体的信任对话框或文件夹对话框被关闭。请在方便回应时重试',
  'jobs.run.error.chain_base_missing':
    '仓库中已没有此任务的起始提交。请找回该提交，或更改它的前置任务',
  'jobs.run.error.chain_branch_exists':
    '已存在同名分支。请移除或重命名该分支，或为任务换一个分支名',
  'jobs.run.error.chain_base_other':
    '它的 worktree 没有从前一个任务的提交开始。请先查看它创建的分支，再重试',
  'jobs.run.error.base_fetch_failed':
    '无法从 GitHub 获取基准分支。请检查网络，并确认服务器上的 gh 已登录、GitHub 上存在该分支',
  'jobs.run.error.base_fetch_config':
    '仓库自己的 git 配置设置了 http 选项或改写了 URL，或者该配置与你自己的配置加起来，http 和远程设置多到无法检查，因此 Termote 不会在那里获取任何内容。请移除这些设置',
  'jobs.run.error.ci_gh_missing':
    '服务器上没有安装 GitHub CLI（gh）。请在服务器上安装',
  'jobs.run.error.ci_gh_auth':
    '服务器上的 gh 没有登录。请在服务器上运行 gh auth login',
  'jobs.run.error.ci_no_repo':
    '任务的文件夹不是 gh 已登录的 GitHub 仓库。请检查它的远程仓库，并在服务器上运行 gh auth status 查看登录状态',
  'jobs.run.error.session_not_found':
    '文件夹中已没有该智能体的会话，无法恢复。请新建任务，重新开始这项工作',
  'jobs.run.error.dir':
    '智能体所在的文件夹已不存在或不允许访问，无法恢复。请还原该文件夹',
  'jobs.run.error.resume':
    'Termote 无法重新打开智能体的会话。请从会话历史记录中自行恢复',
  'jobs.run.error.bind':
    '智能体已启动，但 Termote 没有找到它的会话。请先查看它的标签页，再重试',
  'jobs.run.error.resume_unsupported':
    '智能体已不再运行，此服务器也无法恢复它。请重新启动任务',
  'jobs.run.error.agent_gone': '智能体在提示词发送前就已退出。请重新启动任务',
  'jobs.run.error.prompt_not_approved':
    '批准后运行配置有变化，因此没有发送提示词。请查看任务并重新批准',
  'jobs.run.error.run_prompt_hidden':
    '提示词中有你看不见的字符。请去掉这些字符，再重新批准任务',
  'jobs.run.error.prompt_too_long':
    '加上 Termote 的说明后，提示词过长。请缩短提示词',
  'jobs.run.error.delivered_not_submitted':
    '提示词已在智能体的输入框中，但没有提交。请在终端中提交',
  'jobs.run.error.input_has_draft':
    '智能体的输入框中有其他文字，因此没有发送提示词。请在终端中发送或清除这些文字',
  'jobs.run.error.input_not_ready': '智能体无法接收提示词。请查看它的终端',
  'jobs.run.error.input_busy':
    '当时正在向智能体发送另一条消息。请在终端中把提示词发给它',
  'jobs.run.error.partial_paste':
    '只有一部分提示词进入了智能体的输入框。请在终端中清除',
  'jobs.run.error.paste_not_confirmed':
    '提示词没有出现在智能体的输入框中。请查看它的终端',
  'jobs.run.error.agent_blocked': '智能体正在等待回应对话框。请在终端中回应',
  'jobs.run.error.agent_unavailable':
    '发送提示词时，智能体没有响应。请查看它的终端',
  'jobs.run.error.other': '代码 {code}',
  'jobs.run.loosens':
    '此模式会放宽智能体的权限。worktree 并不能限制它：智能体可以写入 worktree 之外的文件、读取 ~/.ssh、更改 Termote 的任务列表，或在其他窗格中输入内容。',
  'jobs.run.noResume':
    '如果智能体退出时还有回答等着转达给它，任务会回到“待办”：此服务器无法恢复该智能体',
  'jobs.run.promptStart': 'Termote 发送的提示词以此开头：',
  'jobs.run.hiddenChars_other':
    '提示词中有 {count} 个你看不见的字符，此处以字符代码标出',
  'jobs.run.bangLines_other':
    '有 {count} 行以“!”开头，智能体可能会将其作为 shell 命令运行',
  'jobs.run.onMachine': '智能体将在“{machine}”上启动',
  'jobs.run.signIn': '要批准在“{machine}”上运行，请先登录提供此页面的 Termote',
  'jobs.run.checkSwitch': '智能体完成后运行仓库的检查',
  'jobs.run.checkCommands':
    '智能体提交成果后，Termote 会在任务的 worktree 中运行以下命令，最长 {minutes} 分钟：',
  'jobs.run.checkWarning':
    '这些命令会以你账户的权限运行智能体编写的代码，无人看管，也不受智能体的沙箱和权限模式限制',
  'jobs.run.approve': '批准',
  'jobs.run.retry': '重试',
  'jobs.run.failed': '无法连接服务器',
  'jobs.preamble.title': 'Termote 给智能体的说明（版本 {v}）',
  'jobs.preamble.why':
    'Termote 自动启动的每个任务都会附上这段说明：屏幕前没有人，所以智能体要用 termote agents ask add 来提问。它不属于你批准的内容。',
  'jobs.preamble.system': '它会作为单独的指令，与提示词一起交给智能体',
  'jobs.preamble.prefix': '它会放在提示词前面',
  'jobs.preamble.skippedSlash':
    '不会发送：提示词以“/”命令开头，而命令必须放在最前面',
  'jobs.event.run': '运行',
  'jobs.event.check': '检查',
  'jobs.save.missing': '没有收到响应，更改也没有保存。请重试，不会重复保存',
  'jobs.save.unknown': '没有收到响应，无法确定是否已保存。请重试，不会重复保存',
  'jobs.save.savedBefore':
    '之前的一次尝试已经保存。现在保存会将其改为此处的内容',
  'jobs.schedules.title': '定时任务',
  'jobs.schedules.withTriggers': '定时任务和拉取请求触发器',
  'jobs.schedules.new': '新建定时任务',
  'jobs.schedules.none':
    '还没有定时任务。定时任务会在你设定的时间添加任务；“自动化”开启时，Termote 会启动它的智能体。',
  'jobs.schedules.readFailed': '无法重新读取定时任务',
  'jobs.schedules.readOnly':
    '这些定时任务由更新版本的 Termote 保存，请先更新 Termote 再更改',
  'jobs.schedules.userOnly':
    '浏览器要先登录提供此页面的 Termote，才能保存定时任务或补上错过的运行',
  'jobs.schedules.when': '{repo} · {cron} · {timezone}',
  'jobs.schedules.next': '下次运行：{time}',
  'jobs.schedules.off': '已关闭：不会添加任务',
  'jobs.schedules.last': '上次运行：{time}',
  'jobs.schedules.latest': '最近的任务：',
  'jobs.schedules.switch': '按时运行“{title}”',
  'jobs.schedules.editLabel': '编辑“{title}”',
  'jobs.schedules.deleteLabel': '删除“{title}”',
  'jobs.schedules.busy': '上一次的任务还没开始或仍在进行，下一次会跳过',
  'jobs.schedules.unapproved': '当前内容尚未批准：打开并保存即可重新批准',
  'jobs.schedules.unsupported': '此服务器无法自动启动该智能体',
  'jobs.schedules.repoClosed':
    '{repo}没有在任何工作区中打开：打开之前，到时间也不会运行',
  'jobs.schedules.checkoutClosed':
    '它要在 {path} 中运行，但没有工作区打开此文件夹：打开之前，到时间也不会运行',
  'jobs.schedules.loosens': '它的模式会放宽智能体的权限',
  'jobs.schedules.stale_other':
    '此定时任务最多保留 {keep} 个已结束的任务，现在多出 {count} 个。请打开后移除：',
  'jobs.schedules.missed.late_other':
    '有 {count} 次没有运行，最近一次是 {time}：当时机器处于睡眠状态，或 Termote 没有运行',
  'jobs.schedules.missed.repoClosed_other':
    '有 {count} 次没有运行，最近一次是 {time}：当时没有打开可供运行的工作区',
  'jobs.schedules.missed.failed_other':
    '有 {count} 次没有运行，最近一次是 {time}：无法创建任务',
  'jobs.schedules.missed.title_other': '{count} 个定时任务错过了运行时间',
  'jobs.schedules.missed.run': '立即运行',
  'jobs.schedules.missed.skip': '跳过',
  'jobs.schedules.deleteTitle': '删除定时任务“{title}”？',
  'jobs.schedules.deleteBody':
    '删除后不再添加新任务。它已创建的任务会留在计划中。',
  'jobs.schedules.delete': '删除',
  'jobs.schedules.failed': '无法连接服务器',
  'jobs.schedules.proposals': '智能体的建议',
  'jobs.schedules.proposal.expires': '{time} 过期',
  'jobs.schedules.proposal.from': '该建议来自另一个 Termote',
  'jobs.schedules.proposal.open': '查看',
  'jobs.schedules.proposal.dismiss': '忽略',
  'jobs.schedules.proposal.openLabel': '查看建议的定时任务“{title}”',
  'jobs.schedules.proposal.dismissLabel': '忽略建议的定时任务“{title}”',
  'jobs.schedules.form.newTitle': '新建定时任务',
  'jobs.schedules.form.editTitle': '编辑“{title}”',
  'jobs.schedules.form.proposalTitle': '建议的定时任务',
  'jobs.schedules.form.turnOn':
    '此定时任务的当前内容尚未批准。请检查：保存即表示批准，并会开启它。在此之前不会有任何变化。',
  'jobs.schedules.form.turnOff':
    '此定时任务的当前内容尚未批准。请检查：保存即表示批准，并会关闭它。在此之前不会有任何变化。',
  'jobs.schedules.form.proposalHint':
    '此定时任务由智能体建议。在你保存之前，不会运行任何内容。',
  'jobs.schedules.form.onMachine':
    '此定时任务保存在“{machine}”上，智能体也在那里运行',
  'jobs.schedules.form.titleLabel': '标题',
  'jobs.schedules.form.workspaceLabel': '工作区',
  'jobs.schedules.form.workspacePick': '选择已打开的工作区',
  'jobs.schedules.form.workspaceKeep': '保留{repo}（当前未打开）',
  'jobs.schedules.form.workspaceHint':
    '需要是 git 仓库。定时任务记住的是仓库，到时会在打开该仓库的工作区中运行；没有设置分支时，该工作区打开的必须是主 worktree。',
  'jobs.schedules.form.cronLabel': '时间（cron）',
  'jobs.schedules.form.cronHint':
    '五个字段：分钟、小时、日、月、星期。0 9 * * 1-5 表示工作日 9:00。',
  'jobs.schedules.form.timezoneLabel': '时区',
  'jobs.schedules.form.timezoneDevice': '此设备',
  'jobs.schedules.form.preview': '接下来的运行时间',
  'jobs.schedules.form.previewLoading': '正在读取接下来的运行时间…',
  'jobs.schedules.form.invalid': '无效：{reason}',
  'jobs.schedules.form.promptLabel': '提示词',
  'jobs.schedules.form.kindLabel': '智能体',
  'jobs.schedules.form.modeLabel': '权限模式',
  'jobs.schedules.form.branchLabel': 'worktree 分支（可选）',
  'jobs.schedules.form.hiddenChars_other':
    '提示词中有 {count} 个在输入框中看不见的字符，智能体也会收到它们。位置如下：',
  'jobs.schedules.form.branchHint':
    '每次运行都会创建一个 worktree，名称为此分支名加上运行时间。留空则在仓库的主 worktree 中运行，不会使用其他 worktree。',
  'jobs.schedules.form.baseLabel': '基准分支（可选）',
  'jobs.schedules.form.setupLabel': '运行 worktree 初始化',
  'jobs.schedules.form.keepLabel': '保留的任务数',
  'jobs.schedules.form.keepHint':
    '已结束的任务超出此数量时，会提示你清理（1 到 50）',
  'jobs.schedules.form.keepInvalid': '保留的任务数须为 1 到 50 的整数',
  'jobs.schedules.form.approves':
    '保存即表示批准：“自动化”开启期间，每到设定的时间，Termote 就会添加一个任务，并以此提示词和模式启动智能体。',
  'jobs.schedules.form.save': '保存并批准',
  'jobs.schedules.form.changed':
    '编辑期间，此定时任务有改动。你的修改已保留，它现在的内容如下：',
  'jobs.schedules.form.changedOn': '已开启',
  'jobs.schedules.form.changedOff': '已关闭',
  'jobs.schedules.form.changedReplace': '下次保存时用我的内容覆盖',
  'jobs.prTriggers.title': '拉取请求触发器',
  'jobs.prTriggers.new': '新建触发器',
  'jobs.prTriggers.none':
    '还没有触发器。指定的作者每创建一个要合并到指定分支的拉取请求，触发器就会添加一个任务',
  'jobs.prTriggers.readFailed': '无法重新读取触发器',
  'jobs.prTriggers.readOnly':
    '这些触发器由更新版本的 Termote 保存，在这里只能查看，不能更改',
  'jobs.prTriggers.userOnly':
    '浏览器要先登录提供此页面的 Termote，才能保存或开启触发器',
  'jobs.prTriggers.failed': '无法连接服务器',
  'jobs.prTriggers.authors': '作者：{logins}',
  'jobs.prTriggers.reviewers': '审查者：{logins}',
  'jobs.prTriggers.base': '合并到{base}',
  'jobs.prTriggers.switch': '为“{title}”的拉取请求添加任务',
  'jobs.prTriggers.editLabel': '编辑“{title}”',
  'jobs.prTriggers.deleteLabel': '删除“{title}”',
  'jobs.prTriggers.off': '已关闭：不会添加任务',
  'jobs.prTriggers.lastPoll': '上次读取拉取请求：{time}',
  'jobs.prTriggers.notPolled': '还没有读取拉取请求',
  'jobs.prTriggers.error': '上次读取失败：{reason}',
  'jobs.prTriggers.prs': '“{title}”已为其添加任务的拉取请求',
  'jobs.prTriggers.pr': '#{number}',
  'jobs.prTriggers.prRound': '#{number}，第 {round} 轮',
  'jobs.prTriggers.waiting': '任务在等待打开该仓库的工作区',
  'jobs.prTriggers.jobGone': '任务已移除',
  'jobs.prTriggers.repoClosed':
    '{repo}没有在任何工作区中打开：打开之前，它的任务会一直等待',
  'jobs.prTriggers.checkoutClosed':
    '它的任务要在 {path} 中运行，但没有工作区打开此文件夹：打开之前，任务会一直等待',
  'jobs.prTriggers.unapproved': '当前内容尚未批准：重新保存即可批准',
  'jobs.prTriggers.unsupported': '此服务器无法自动启动它的智能体',
  'jobs.prTriggers.loosens': '它的模式会放宽智能体的权限',
  'jobs.prTriggers.deleteTitle': '删除触发器“{title}”？',
  'jobs.prTriggers.deleteBody':
    '删除后不再添加新任务。它已添加的任务会留在计划中。',
  'jobs.prTriggers.delete': '删除',
  'jobs.prTriggers.legacyDropped':
    '此版本的 Termote 已移除旧的审查类触发器。请在此重新创建，并填写自己的提示词',
  'jobs.prTriggers.legacyDismiss': '关闭',
  'jobs.prTriggers.proposals': '触发器草稿',
  'jobs.prTriggers.proposalsOn': '“{machine}”上的触发器草稿',
  'jobs.prTriggers.proposal.from': '来自另一个 Termote 的建议',
  'jobs.prTriggers.proposal.pane': '来自窗格{pane}的建议',
  'jobs.prTriggers.proposal.cli': '通过 termote 命令提出的建议',
  'jobs.prTriggers.proposal.expires': '{time} 过期',
  'jobs.prTriggers.proposal.open': '查看',
  'jobs.prTriggers.proposal.openLabel': '查看触发器草稿“{title}”',
  'jobs.prTriggers.proposal.dismiss': '忽略',
  'jobs.prTriggers.proposal.dismissLabel': '忽略触发器草稿“{title}”',
  'jobs.prTriggers.matches.show': '查看匹配的拉取请求',
  'jobs.prTriggers.matches.showLabel': '查看与“{title}”匹配的拉取请求',
  'jobs.prTriggers.matches.reading': '正在读取 GitHub…',
  'jobs.prTriggers.matches.title': '匹配的拉取请求',
  'jobs.prTriggers.matches.none': '没有匹配的未合并拉取请求',
  'jobs.prTriggers.matches.opened': '{time}创建',
  'jobs.prTriggers.matches.draft': '草稿',
  'jobs.prTriggers.matches.more': '只读取了最新的 100 个未合并拉取请求',
  'jobs.prTriggers.matches.note':
    '这里只用于核对条件，没有添加任何任务：触发器只处理你保存之后创建的拉取请求。',
  'jobs.prTriggers.matches.noteSaved':
    '这里只用于核对条件，没有添加任何任务。保存后可能会为其中一些添加任务：已保存的触发器会处理在它创建、上次开启，或更换基准分支或仓库之后创建的拉取请求。',
  'jobs.prTriggers.form.proposalGone':
    '该草稿已被忽略或已过期。再次保存会用此处的内容创建触发器。',
  'jobs.prTriggers.form.tooOld':
    '此 Termote 版本较旧，无法核对显示的账户。请更新后重新加载此页面。',
  'jobs.prTriggers.form.reviewersTooOld':
    '此 Termote 版本较旧，不支持审查者：即使拉取请求没有请求你指定的任何人审查，它也会添加任务。没有保存任何内容。请更新后重新加载此页面。',
  'jobs.prTriggers.form.proposalTitle': '触发器草稿',
  'jobs.prTriggers.form.turnOn':
    '此触发器的当前内容尚未批准。请检查：保存即表示批准，并会开启它。在此之前不会有任何变化。',
  'jobs.prTriggers.form.turnOff':
    '此触发器的当前内容尚未批准。请检查：保存即表示批准，并会关闭它。在此之前不会有任何变化。',
  'jobs.prTriggers.form.proposalHint':
    '此触发器由智能体为{repo}建议。在你保存之前，不会运行任何内容。',
  'jobs.prTriggers.form.accounts': 'GitHub 上的账户',
  'jobs.prTriggers.form.account': '@{login} 的账户 ID 为 {id}',
  'jobs.prTriggers.form.accountNone': '@{login}：GitHub 上没有此账户',
  'jobs.prTriggers.form.accountBot': '机器人',
  'jobs.prTriggers.form.reviewerAccounts': 'GitHub 上的审查者',
  'jobs.prTriggers.form.reviewersFirst':
    '触发器设置了审查者：请先核对每个用户名对应的账户，再保存',
  'jobs.prTriggers.form.accountsReading': '正在从 GitHub 读取账户…',
  'jobs.prTriggers.form.accountsCheck': '核对账户',
  'jobs.prTriggers.form.accountsFirst':
    '这些用户名由智能体填写：请先核对每个用户名对应的账户，再保存',
  'jobs.prTriggers.form.newTitle': '新建拉取请求触发器',
  'jobs.prTriggers.form.editTitle': '编辑“{title}”',
  'jobs.prTriggers.form.onMachine':
    '此触发器保存在“{machine}”上，由它用自己的 gh 读取 GitHub 并运行智能体',
  'jobs.prTriggers.form.titleLabel': '标题',
  'jobs.prTriggers.form.workspaceLabel': '工作区',
  'jobs.prTriggers.form.workspacePick': '选择已打开的工作区',
  'jobs.prTriggers.form.workspaceKeep': '保留{repo}（当前未打开）',
  'jobs.prTriggers.form.workspaceHint':
    '需要是 GitHub 上的 git 仓库。它的新拉取请求通过 gh 读取。',
  'jobs.prTriggers.form.authorsLabel': '作者',
  'jobs.prTriggers.form.authorsHint':
    'GitHub 用户名，用英文逗号或空格分隔。每个用户名都按账户 ID 记录：日后即使被别人使用，也不会匹配。',
  'jobs.prTriggers.form.reviewersLabel': '审查者（可选）',
  'jobs.prTriggers.form.reviewersHint':
    'GitHub 用户名。填写后，只有当拉取请求正在请求其中至少一人审查时，才会为它添加第一个任务。只计入直接请求的个人，不计入团队。之后的轮次不再核对：审查者提交审查后，GitHub 会将其从请求中移除。',
  'jobs.prTriggers.form.reviewersInvalid': '最多填写 50 个审查者',
  'jobs.prTriggers.form.baseLabel': '基准分支',
  'jobs.prTriggers.form.baseHint':
    '只为要合并到此分支的拉取请求添加任务。使用 worktree 的任务会从 GitHub 获取此分支，并基于它创建 worktree。',
  'jobs.prTriggers.form.baseMissing': '请填写拉取请求要合并到的分支',
  'jobs.prTriggers.form.drafts': '也处理草稿状态的拉取请求',
  'jobs.prTriggers.form.rereview': '推送新提交后再次添加任务',
  'jobs.prTriggers.form.quietLabel': '静默时间（分钟）',
  'jobs.prTriggers.form.roundsLabel': '最多轮数',
  'jobs.prTriggers.form.roundsHint':
    '静默时间（1 到 1440 分钟）内没有新提交，且上一轮已结束时，开始新一轮，直到达到最多轮数（1 到 20）',
  'jobs.prTriggers.form.promptLabel': '提示词',
  'jobs.prTriggers.form.promptHint':
    'Termote 会将下方的变量替换为拉取请求的对应内容。要输入花括号本身，请写 {{ 和 }}。',
  'jobs.prTriggers.form.vars': '变量',
  'jobs.prTriggers.form.insertVar': '插入 {name}',
  'jobs.prTriggers.form.var.pr': '拉取请求的编号',
  'jobs.prTriggers.form.var.head': '最新提交（40 个字符）',
  'jobs.prTriggers.form.var.head7': '最新提交（缩写）',
  'jobs.prTriggers.form.var.repo': '所在仓库，owner/name',
  'jobs.prTriggers.form.var.base': '要合并到的分支',
  'jobs.prTriggers.form.var.author': '作者的用户名',
  'jobs.prTriggers.form.var.round': '轮次：从 1 开始，有新提交后为 2',
  'jobs.prTriggers.form.var.url': 'GitHub 上的链接',
  'jobs.prTriggers.form.preview': '预览（以拉取请求 #42 为例）',
  'jobs.prTriggers.form.branchHint':
    '每个任务都会基于{base}创建一个 worktree，名称为此分支名加上拉取请求、轮次和任务：{example}',
  'jobs.prTriggers.form.branchNone':
    '留空：每个任务都在仓库的主 worktree 中运行，不会使用其他 worktree',
  'jobs.prTriggers.form.setupRisk':
    '初始化可能会把 .env 等含有密码、密钥的文件复制到 worktree 中，而智能体会在那里读取别人写的内容',
  'jobs.prTriggers.form.riskReads':
    '智能体会读取拉取请求及其评论，而团队以外的人也可以写这些内容',
  'jobs.prTriggers.form.riskRuns':
    '如果智能体运行的内容会检出该拉取请求，或运行其中的测试或构建，就会运行作者的代码',
  'jobs.prTriggers.form.riskSecrets':
    'worktree 初始化可能会把 .env 等含有密码、密钥的文件复制到智能体读取这些内容的地方',
  'jobs.prTriggers.form.riskAuthors': '请只填写你信任的作者',
  'jobs.prTriggers.form.approves':
    '保存即表示批准：“自动化”开启期间，这些作者每创建一个要合并到此分支的拉取请求，Termote 就会添加一个任务，并以此提示词和模式启动智能体。',
  'jobs.prTriggers.form.approvesReviewers':
    '保存即表示批准：“自动化”开启期间，这些作者每创建一个要合并到此分支、并请求其中至少一位审查者审查的拉取请求，Termote 就会添加一个任务，并以此提示词和模式启动智能体。',
  'jobs.prTriggers.form.invalid': '无效：{reason}',
  'jobs.prTriggers.form.noRepo':
    '触发器读取的是 git 仓库的拉取请求，请选择已打开的工作区',
  'jobs.prTriggers.form.authorsInvalid': '请填写 1 到 50 个 GitHub 用户名',
  'jobs.prTriggers.form.roundsInvalid':
    '静默时间须为 1 到 1440 的整数，最多轮数须为 1 到 20 的整数',
  'jobs.prTriggers.form.changed':
    '编辑期间，此触发器有改动。你的修改已保留，它现在的内容如下：',
  'jobs.prTriggers.form.changedOn': '已开启',
  'jobs.prTriggers.form.changedOff': '已关闭',
  'jobs.prTriggers.form.changedReplace': '下次保存时用我的内容覆盖',
  'jobs.prTriggers.form.save': '保存并批准',
  'jobs.chain.switch': '前一个任务通过检查后立即运行',
  'jobs.chain.switchHint':
    '从通过检查的提交开始，不等你将前一个任务标记为已完成',
  'jobs.chain.open': '批准任务链',
  'jobs.chain.openFor': '批准“{title}”的任务链',
  'jobs.chain.count_other': '{count} 个任务',
  'jobs.chain.title': '批准任务链',
  'jobs.chain.intro':
    '这些任务前后相连，按此顺序启动。批准的范围是每个任务在此处显示的内容',
  'jobs.chain.repo': '仓库：{path}',
  'jobs.chain.allSwitch': '检查通过后继续',
  'jobs.chain.allSwitchHint':
    '每个任务都会检查，下一个任务从通过检查的提交开始，中间的成果没有人看。关闭后，你将前置任务标记为已完成，后面的任务才会启动',
  'jobs.chain.noCheck': '仓库没有检查命令，因此任务无法在检查通过后继续',
  'jobs.chain.noCheckOpen': '设置检查命令',
  'jobs.chain.noWorktree':
    '此任务没有 worktree，无法在检查通过后继续：它会等到前置任务都已完成',
  'jobs.chain.afterCheck': '这些任务通过检查后启动：{names}',
  'jobs.chain.afterDone':
    '这些任务完成后启动：{names}。编排器可以更改此顺序，且不会再次询问你',
  'jobs.chain.checked': '智能体完成后会检查任务的成果',
  'jobs.chain.approve_other': '批准 {count} 个任务',
  'jobs.chain.risky_other': '{count} 个放宽了权限或带有检查命令',
  'jobs.chain.blocked': '任务链只能一次全部批准，以下任务还不能批准：',
  'jobs.chain.blockedJob': '{title}：{reason}',
  'jobs.chain.derived':
    '它由定时任务或触发器创建，随该定时任务或触发器一起批准，不在此处批准',
  'jobs.chain.changed':
    '你阅读期间，任务链有改动。请重新阅读上方的任务，再批准',
  'jobs.chain.changedRead': '我已阅读',
  'jobs.chain.keptFrom': '还会基于已移除任务的成果：{shas}',
  'jobs.chain.tooMany': '一次最多批准 {most} 个任务',
  'jobs.chain.allApproved': '此处的任务都已批准或已启动',
  'jobs.chain.none': '此任务链中已没有待办的任务',
  'jobs.chain.onMachine': '智能体将在“{machine}”上启动',
  'jobs.chain.startedFrom': '从“{title}”的成果 {sha} 开始',
  'jobs.chain.let': '让后续任务继续',
  'jobs.chain.letWhy_other':
    '{count} 个任务等你处理：此任务当前的成果没有通过检查',
  'jobs.chain.letWhyUnread_other':
    '{count} 个任务等你处理：Termote 无法判断此任务的检查是否仍然有效',
  'jobs.chain.letTitle': '让后续任务继续？',
  'jobs.chain.letText':
    '尽管没有通过检查，此任务仍会标记为已完成。以下任务会基于它的分支的当前状态继续，各自在获得批准且不再等待其他事项后启动：',
  'jobs.chain.letTextPassed':
    '尽管检查没有覆盖当前的成果，此任务仍会标记为已完成。以下任务会基于它的分支的当前状态继续；如果它的 worktree 已不存在，则基于通过检查的提交继续。各自在获得批准且不再等待其他事项后启动：',
  'jobs.chain.letTextUnread':
    '尽管 Termote 无法判断检查是否仍然有效，此任务仍会标记为已完成。以下任务会基于它的分支的当前状态继续；如果它的 worktree 已不存在，则基于通过检查的提交继续。各自在获得批准且不再等待其他事项后启动：',
  'jobs.chain.letTextNoTree':
    '此任务会标记为已完成。它没有 worktree，Termote 不知道它的成果在哪个提交中：以下任务会从各自的基准分支开始，此任务尚未合并到那里的成果可能会缺失。各自在获得批准且不再等待其他事项后启动：',
  'jobs.wait.done': '等待“{title}”完成',
  'jobs.wait.failed': '“{title}”失败或已放弃，请决定接下来怎么做',
  'jobs.wait.check': '等待“{title}”的检查',
  'jobs.wait.check_failed':
    '“{title}”的检查未通过：请先查看它的成果，再让后续任务继续',
  'jobs.wait.user': '“{title}”没有经过检查：请自行让后续任务继续',
  'jobs.wait.merge':
    '等你合并“{title}”：没有任何一个提交包含此任务所需的全部成果。如果使用了压缩合并，请关闭“前一个任务通过检查后立即运行”',
  'jobs.wait.changed':
    '“{title}”通过检查后，成果又有更改：需要重新检查，或由你让后续任务基于当前状态继续',
  'jobs.wait.unread':
    'Termote 目前无法读取“{title}”的智能体或 worktree，因此不知道它的检查是否仍然有效',
  'jobs.wait.repo':
    '“{title}”通过检查的提交不在此任务的仓库中，Termote 也没有记录它在哪个仓库：请将“{title}”从此任务的前置任务中移除，或关闭“前一个任务通过检查后立即运行”',
  'jobs.wait.removed': '已移除的任务',
  'jobs.card.checkPassed': '检查已通过',
  'jobs.card.checkFailed': '检查未通过',
  'jobs.card.checkStopped': '检查已中止',
  'jobs.run.baseMissing': 'Termote 已停止尝试：仓库中已没有此任务的起始提交',
  'jobs.run.branchExists':
    'Termote 已停止尝试：已存在同名分支。请移除或重命名该分支，或为任务换一个分支名，再重试',
  'jobs.run.baseOther':
    'Termote 已停止尝试：它的 worktree 没有从前一个任务的提交开始。请先查看它创建的分支，再重试',
} satisfies PartialTranslation<typeof en>
