import type en from '../en/errors'
import type { PartialTranslation } from '../types'

export default {
  'errors.held_same_dialog':
    '回答已发送，但又出现了一个完全相同的对话框：可能是第二条消息，也可能是第一个还没有关闭。请先查看，再决定是否回答。',
  'errors.unknown': '服务器无法完成此操作，请重试',
  'errors.agent_blocked': '智能体正在等待回应对话框',
  'errors.agent_no_turn':
    '智能体的屏幕上没有显示正在工作：它可能只是在等待后台工作，也可能是此版本 Claude Code 的显示方式不同。请查看窗格',
  'errors.agent_not_working': '智能体没有在工作，无需停止',
  'errors.agent_unavailable': '智能体的服务没有响应，请重试',
  'errors.ambiguous': '有多个 worktree 使用此分支',
  'errors.answer_always_refused':
    '会始终允许某项操作或放行待处理消息的选项，只能由你在对话框中亲自选择',
  'errors.answer_dialog_cut':
    '对话框没有完整显示，因此不能从命令行同意，请在终端中回应',
  'errors.answer_not_allowed': '不能通过通知发送此回答，请在窗格中回答',
  'errors.answer_not_confirmed': '回答已发送，但对话框仍未关闭',
  'errors.agents_moving': '此智能体正在迁移到另一个终端后端，请稍后重试',
  'errors.not_switching': '当前没有运行 termote backend switch',
  'errors.ask_browser_only':
    '从另一个 Termote 回答或忽略问题，只能通过浏览器，不能通过命令行',
  'errors.ask_busy': '此问题的回答正在发送，请重试',
  'errors.ask_closed': '此问题已回答或已忽略',
  'errors.ask_conflict': '此问题已在别处更改',
  'errors.ask_invalid': '此问题不接受这个回答',
  'errors.ask_no_agent': '提问的编排器已不再运行，请在它的终端中回答',
  'errors.ask_not_found': '此问题已不存在',
  'errors.review_ask_user_only': '审查只能由你在已登录的浏览器中回应',
  'errors.review_files_changed': '智能体提问后，待审查的文件有更改，请重新阅读',
  'errors.review_file_invalid':
    '无法审查该文件：它不是任务的 worktree 中的普通文件，或者属于含有密码、密钥等信息的敏感文件',
  'errors.review_no_worktree': '任务没有 worktree，没有可供审查的文件',
  'errors.base_not_found': '找不到基准分支对应的提交',
  'errors.base_required': '这是主 worktree，请指定基准分支',
  'errors.branch_exists': '此分支已存在，将直接检出，不使用基准分支',
  'errors.branch_clash':
    '分支名称与另一个分支冲突：其中一个名称是另一个的上级文件夹（test 和 test/x 不能同时存在）。请换一个名称',
  'errors.busy': '另一项更改仍在进行，请重试',
  'errors.changed': '读取后内容有变化，请重新查看',
  'errors.ci_busy': '当前对 GitHub 的读取过多，请一分钟后重试',
  'errors.ci_failed': '服务器上的 gh 无法读取拉取请求',
  'errors.ci_gh_auth': '服务器上的 gh 没有登录，请在服务器上运行 gh auth login',
  'errors.ci_gh_missing': '服务器上没有安装 GitHub CLI（gh）',
  'errors.ci_no_repo': '任务的分支不在 gh 已登录的 GitHub 仓库中',
  'errors.ci_nothing_failed': '任务的拉取请求没有未通过的检查',
  'errors.ci_unavailable': '此服务器不支持跟踪拉取请求',
  'errors.cli_only': '只有在该机器的命令行中使用 termote 命令才能执行此操作',
  'errors.conflict': '内容已在别处更改',
  'errors.create_failed': 'Git 无法创建 worktree',
  'errors.creator_gone': '此配对码已失效',
  'errors.cross_device': '新位置在另一个文件系统上',
  'errors.default_session': '默认会话不能重命名',
  'errors.delegation_out_of_scope': '没有适用于此对话框的授权，请自行回应',
  'errors.delivered_not_submitted': '文本已在输入框中，但没有提交',
  'errors.desktop_feed_busy': '连接此服务器的桌面应用过多',
  'errors.devices_not_revoked':
    '已退出登录，但由该登录配对的设备仍处于配对状态',
  'errors.dirty': 'worktree 中有未提交的更改或未跟踪的文件',
  'errors.draft_changed': '终端输入框中的内容有变化，没有发送任何内容',
  'errors.draft_cli_refused': '不能从命令行发送用户的草稿',
  'errors.draft_not_submitted': '已按下 Enter，但草稿仍在输入框中，请查看终端',
  'errors.duplicate_name': '有两项的名称相同',
  'errors.empty_match': '该模式会匹配空文本',
  'errors.encrypted': '文件受密码保护',
  'errors.exists': '此名称已存在',
  'errors.file_changed': '读取后文件有更改',
  'errors.filtered': '此文件使用了 git 过滤器，请在终端中操作',
  'errors.finish_agent_background': '智能体仍有后台工作在运行，请等它完成',
  'errors.backend_changed': 'Termote 已切换到另一个终端后端，请重试',
  'errors.finish_agent_elsewhere':
    '任务的智能体在 Termote 之前使用的终端后端中，这里看不到它。请先切换回该后端',
  'errors.finish_agent_left': '你查看后，智能体已退出。请重新查看任务，再重试',
  'errors.finish_agent_changed': '任务的窗格中现在运行的是另一个智能体',
  'errors.finish_agent_working': '智能体正在工作，请等它停下',
  'errors.finish_env_changed':
    '需要确认的标签页、.env 文件或仓库有变化，请重新查看',
  'errors.finish_env_none':
    '已没有等待确认的清理。请重新开始清理，或让编排器再次发起',
  'errors.finish_env_pwa_only':
    '只能由你在用密码登录的浏览器或已配对的设备上确认',
  'errors.finish_failed': '无法清理任务',
  'errors.finish_git_timeout': 'git 读取 worktree 的时间过长，请半分钟后重试',
  'errors.finish_job_active': '只有待审查或已结束的任务才能清理',
  'errors.finish_needs_close': '任务的标签页在此 worktree 中，需要一并关闭',
  'errors.finish_needs_remove':
    '这是该 worktree 的工作区中的最后一个标签页，需要一并移除 worktree',
  'errors.finish_no_worktree': '任务没有 worktree',
  'errors.finish_not_mine': '在这里，只有启动此任务的智能体才能清理它',
  'errors.finish_from_job_agent':
    'Termote 自动启动的任务，其智能体不能清理由定时任务或触发器创建的任务',
  'errors.finish_new_turn':
    '你查看后，智能体又有了新的回答。请先阅读最新回答，再重试',
  'errors.finish_other_job':
    '另一个任务正在使用此任务的智能体，或者可能拥有它的 worktree',
  'errors.finish_user_pwa_only':
    '只能由你在用密码登录的浏览器或已配对的设备上这样清理任务',
  'errors.finish_open_ask': '还有一个关于此任务的问题没有回答',
  'errors.finish_self': '执行清理的智能体就在此任务的标签页或 worktree 中',
  'errors.finish_self_unknown':
    'Termote 无法确定此命令在哪个窗格中运行，请在“计划”中清理',
  'errors.finish_tab_busy':
    '要关闭的标签页中有程序在运行，或提示符后可能有已输入的命令',
  'errors.finish_tabs_changed':
    'worktree 的工作区中的其他标签页，与你同意关闭的不一致',
  'errors.finish_tabs_open':
    'worktree 的工作区中还有其他标签页，请确认关闭它们',
  'errors.finish_unread': '智能体的最后一次回答还没有读取',
  'errors.finish_worktree_env':
    'worktree 中有被 git 忽略的 .env 文件或 git 仓库，移除 worktree 会删除它们',
  'errors.finish_worktree_not_made':
    '此 worktree 在任务之前就已存在，请从 worktree 列表中移除',
  'errors.finish_worktree_shared': '另一个工作区或标签页正在使用此 worktree',
  'errors.finish_worktree_unreadable':
    'Git 无法读取 worktree 中的所有文件夹，因此没有关闭或删除任何内容。请修复无法打开的文件夹的权限，或自行删除该文件夹，再重试',
  'errors.folder_reaches':
    '该文件夹内或其旁边有某些条目，可能让 Windows 访问另一台电脑。请在 Windows 中打开',
  'errors.full_needs_password': '只有用密码登录后或使用命令行才能执行此操作',
  'errors.grant_invalid': '不能授权此命令前缀',
  'errors.job_not_mine': '此任务不是由这个 Termote 创建或启动的',
  'errors.own_layout_unknown': 'Termote 保存的布局来自其他版本，无法在此更改',
  'errors.review_nothing_new': '任务的拉取请求没有可发送的审查意见',
  'errors.grant_not_found': '此授权已不存在',
  'errors.grant_outside_worktree':
    '任务的智能体不在任务的 worktree 中工作，无法授权编辑文件',
  'errors.grant_pwa_only':
    '只有用密码登录的浏览器，或拥有完整权限的已配对设备，才能添加授权',
  'errors.hardlink': '此文件有多个硬链接',
  'errors.has_worktrees': '此工作区有链接的 worktree',
  'errors.hc_config_browser_only':
    '只有在用密码登录的浏览器或已配对的设备上，才能更改 herdr-core 的设置',
  'errors.hc_config_changed':
    'herdr-core 的 config.toml 刚刚有变化，或者无法安全地修改其中的这一行。请自行编辑该文件',
  'errors.hc_config_unreadable':
    '无法读取 herdr-core 的 config.toml，请先修复该文件',
  'errors.hc_config_unsupported':
    '需要 herdr-core 0.1.23 或更高版本，且启动时使用的设置与 Termote 相同',
  'errors.head_moved': '读取后 HEAD 有变动',
  'errors.hunk_unsupported': '此更改不能按块应用',
  'errors.import_changed': '预览后内容有变化',
  'errors.in_use': '文件已在另一个程序中打开',
  'errors.index_locked': '另一个 git 命令占用着索引锁',
  'errors.input_has_draft': '终端的输入框中已有文本，请先在那里发送或清除',
  'errors.input_busy': '发往此窗格的上一条消息仍在发送，请重试',
  'errors.input_not_ready': '智能体目前无法接收输入',
  'errors.interrupt_pending': '刚刚已经停止过智能体',
  'errors.invalid_action': '无法识别此操作',
  'errors.invalid_after': '请求的位置无效',
  'errors.invalid_amount': '数值超出范围',
  'errors.invalid_base': '基准分支的名称无效',
  'errors.invalid_choice': '没有这个选项',
  'errors.invalid_cwd': '目录必须是主机上的绝对路径或 ~/… 路径',
  'errors.invalid_direction': '方向无效',
  'errors.invalid_done_mode': '智能体完成一轮后的通知选项无效',
  'errors.invalid_endpoint': '通知地址无效',
  'errors.invalid_exclude': '有一个排除的名称无效',
  'errors.invalid_glob': '文件匹配模式无效',
  'errors.invalid_group_id': '会话或工作区无效',
  'errors.invalid_index': '列表可能有变化，请重新查看',
  'errors.invalid_keys': '通知密钥无效',
  'errors.invalid_kind': '无法识别此智能体',
  'errors.invalid_lines': '行数超出范围',
  'errors.invalid_mode': '模式无效',
  'errors.invalid_name': '名称无效',
  'errors.invalid_path': '路径无效',
  'errors.invalid_regex': '正则表达式无效',
  'errors.invalid_request': '服务器无法处理此请求',
  'errors.invalid_role': '访问权限无效',
  'errors.invalid_root': '窗格所在的目录不支持运行脚本',
  'errors.invalid_settings': '建议的设置无效',
  'errors.invalid_tab_id': '标签页无效',
  'errors.invalid_task': '脚本无效，请在“设置”中修改',
  'errors.invalid_template': '模板无效',
  'errors.invalid_text': '文本为空，或包含控制字符',
  'errors.invalid_validity': '有效期无效',
  'errors.invalid_worktree_setup': 'worktree 初始化中有些内容无法保存',
  'errors.issue_bad_query':
    '搜索内容只能包含字母、数字、空格、点、连字符和下划线',
  'errors.issue_is_pr': '该编号是拉取请求，不是议题',
  'errors.issue_not_found': '工作区的仓库中没有此议题，或 gh 无权查看',
  'errors.job_after_missing': '有前置任务已不存在',
  'errors.job_conflict': '此任务已在别处更改',
  'errors.job_cycle': '这些任务会互相等待',
  'errors.job_invalid': '无法对任务做此更改',
  'errors.job_issue_bound': '此任务已有智能体或 worktree，不能更改议题',
  'errors.job_no_agent': '该窗格中没有正在运行的智能体',
  'errors.job_not_found': '此任务已不存在',
  'errors.job_open_ask': '有一个关于此任务的问题等你回答，请先回答或忽略',
  'errors.job_not_todo': '此任务已经启动过',
  'errors.job_unfinished': '只能移除已完成、失败或已放弃的任务',
  'errors.job_workspace_bound': '此任务已有智能体或 worktree，不能更改工作区',
  'errors.job_workspace_unknown': '该工作区没有打开',
  'errors.jobs_full': '计划已满，请先移除已结束的任务',
  'errors.jobs_unavailable': '此服务器不支持计划',
  'errors.last_pane': '这是标签页的最后一个窗格，要关闭它请关闭标签页',
  'errors.layout_busy': '布局刚刚有变化，请重试',
  'errors.layout_source_changed': '布局来源刚刚有变化，请重新加载页面',
  'errors.lfs_pointer': '此文件是 Git LFS 指针',
  'errors.linked_source': '来源工作区是链接的 worktree',
  'errors.linked_worktree': '链接的 worktree 会跟随其仓库的工作区一起移动',
  'errors.machine_disabled':
    '此机器已停用。要启用，请运行：termote machine enable <id|label>',
  'errors.machine_forbidden': '不能通过另一个 Termote 执行此操作',
  'errors.machine_incompatible':
    '此机器的 Termote 版本不同，请将两边更新到同一版本',
  'errors.machine_maybe_sent':
    '此机器没有响应，更改可能已经生效。请先确认，再重试',
  'errors.machine_offline':
    '此机器没有响应。要检查，请运行：termote machine status',
  'errors.machine_route_forbidden': '不能在其他机器上执行此操作',
  'errors.machine_unauthorized':
    '此机器拒绝了连接。要检查，请运行：termote machine status',
  'errors.machine_unknown': '此机器已移除',
  'errors.machines_unreadable': '无法读取机器列表文件',
  'errors.name_taken': '此名称已被使用',
  'errors.newer_format':
    '此内容由更新版本的 Termote 保存，请先更新 Termote 再更改',
  'errors.no_client':
    '请先在终端（或 Termote）中打开此 Zellij 会话，再添加标签页',
  'errors.no_layout': '请先在此机器上打开 herdr-app',
  'errors.no_merge_base': '此分支与基准分支没有共同的历史',
  'errors.no_neighbor': '那一侧没有窗格',
  'errors.no_room': '空间不足，无法再添加窗格',
  'errors.no_start': '此窗格中没有启动过智能体',
  'errors.no_version': '文件的这个版本已不存在',
  'errors.not_allowed': '不允许使用此位置',
  'errors.not_changed': '没有更改',
  'errors.not_directory': '路径中有一部分不是目录',
  'errors.not_document': '不是 PDF、.xlsx 或 .docx 文件',
  'errors.not_html': '不是 .html 或 .htm 文件',
  'errors.not_editable': '无法在此编辑该文件',
  'errors.not_empty': '目录不为空',
  'errors.not_file': '不是普通文件',
  'errors.not_found': '该内容已不存在',
  'errors.not_git': '此工作区不在 git 仓库中',
  'errors.not_image': '不是 PNG、JPEG、GIF、WebP 或 SVG 图片',
  'errors.not_in_trash': '回收站中已没有该内容',
  'errors.not_mentioned': '智能体没有提到过此文件',
  'errors.not_linked': '此工作区不是链接的 worktree',
  'errors.not_repo': '不在 git 仓库中',
  'errors.not_text': '文本不是有效的 UTF-8',
  'errors.not_tracked': '最近一次提交中没有此文件',
  'errors.open_failed': 'worktree 已创建，但无法打开它的工作区',
  'errors.pane_busy': '窗格中正在运行 shell 以外的程序',
  'errors.mode_refused':
    '会放宽智能体权限的模式，只能由你在网页版或桌面应用中选择',
  'errors.invalid_flag': '不允许使用此参数',
  'errors.flags_conflict': '参数已在别处更改，请重新加载',
  'errors.flags_unreadable': '无法读取保存的参数，请在主机上修复或删除该文件',
  'errors.flags_unavailable': '此服务器无法保存额外参数',
  'errors.flags_save_failed': '无法在主机上保存参数',
  'errors.start_mode_unreadable':
    '无法读取保存的模式，因此从命令行启动时会使用“先询问”模式。如果它由更新版本的 Termote 保存，请更新 Termote；否则请在主机上修复该文件。删除该文件后，从命令行启动时会重新使用“自动”模式',
  'errors.start_mode_unavailable': '此服务器无法保存从命令行启动时的模式',
  'errors.start_mode_save_failed': '无法在主机上保存模式',
  'errors.partial_paste': '输入框中已有此消息的一部分，请在终端中清除',
  'errors.paste_not_confirmed': '粘贴的内容没有出现在输入框中',
  'errors.permission': '服务器没有写入此文件的权限',
  'errors.place_moved': '此位置已不再指向获准访问的文件夹',
  'errors.place_not_supported': '在“位置”中不支持此操作',
  'errors.prompt_changed': '屏幕内容有变化，请重新查看对话框',
  'errors.prompt_too_long': '加上 Termote 给智能体的说明后，提示词过长',
  'errors.prompt_expired': '此对话框已回应或已过期',
  'errors.prompt_answered_elsewhere': '此问题已在终端中回答',
  'errors.prompt_unsupported_shell':
    '此 shell 不支持启动时传入提示词（支持 bash、zsh、sh、fish；Windows 上不支持）',
  'errors.proposal_gone': '该建议已被替换或已过期',
  'errors.psmux_port_taken':
    '另一个用户的程序占用了某个 psmux 会话的端口，请查看服务器日志',
  'errors.psmux_ports_unverified':
    '无法确定是谁占用了某个 psmux 会话的端口，请查看服务器日志',
  'errors.push_unavailable': '此服务器不支持推送通知',
  'errors.read_only': '文件系统为只读',
  'errors.recent_unavailable': '此服务器不支持最近使用列表',
  'errors.run_not_found': '此运行记录已不存在',
  'errors.runs_program': 'Windows 可能会把此文件作为程序运行，确认后才会运行',
  'errors.sensitive': '此文件可能包含密码、密钥等信息，请先选择显示其内容',
  'errors.session_changed': '窗格中现在运行的是另一个会话',
  'errors.resume_agent_kind':
    '此标签页中的智能体无法打开该会话，请在新标签页中恢复',
  'errors.resume_agent_dir':
    '该会话与此标签页中的智能体不在同一个文件夹中，请在新标签页中恢复',
  'errors.session_live': '该会话正在另一个标签页中运行',
  'errors.session_not_found': '此文件夹中已没有该会话',
  'errors.setup_running': '此 worktree 中仍有初始化、清理或检查在运行',
  'errors.check_missing': '仓库已没有检查命令，或检查命令有变化',
  'errors.chain_no_check': '有前置任务没有开启检查，请先为它开启',
  'errors.chain_head_unread':
    '后续任务无法基于它的分支继续：它的 worktree 必须存在、处于该分支，且没有未提交的内容',
  'errors.runs_refused': '没有批准任何任务：其中至少有一个目前不能批准',
  'errors.job_checking': 'Termote 正在检查此任务，请等检查结束',
  'errors.client_too_old':
    '此页面的版本比服务器旧，没有显示将要批准的所有命令。请重新加载页面，或更新此处的 Termote',
  'errors.shell_busy': '标签页中的 shell 正忙',
  'errors.shell_refused':
    '从命令行发送的消息不能以“!”开头，否则智能体会将其作为 shell 命令运行',
  'errors.shutting_down': '服务器正在关闭',
  'errors.signed_out': '登录已失效，请重新登录',
  'errors.socket_only': '只有此机器上的 termote agents 才能执行此操作',
  'errors.stale_hunk': '此更改与文件的当前内容已不匹配',
  'errors.start_failed': '无法启动智能体',
  'errors.start_pending': 'Herdr 仍在处理此窗格中的上一次启动',
  'errors.start_unknown': '启动没有及时响应',
  'errors.starting': '此窗格中已有智能体正在启动',
  'errors.step_not_confirmed': '对话框没有切换到该选项卡',
  'errors.storage_full': '主机的存储空间已满',
  'errors.symlink': '该路径或其中的某个文件夹是符号链接',
  'errors.tab_confirm_required':
    'Herdr 要求确认后才能关闭此标签页，请在 Herdr 中关闭',
  'errors.tab_gone': '标签页已关闭',
  'errors.target_changed': '智能体已不在此窗格中',
  'errors.task_not_found': '此脚本已不存在',
  'errors.task_running': '此脚本已在运行',
  'errors.tasks_unavailable': '此服务器不支持脚本',
  'errors.templates_unavailable': '此服务器不支持提示词模板',
  'errors.text_not_confirmed': '文本没有填入自由输入选项，请查看终端',
  'errors.text_too_long': '文本过长',
  'errors.timeout': '用时过长，请重试',
  'errors.too_large': '文件过大',
  'errors.too_many': '已达到数量上限，请先删除一个',
  'errors.too_many_asks': '等待回答的问题过多，请先回答或忽略一个',
  'errors.too_many_codes': '未使用的配对码过多，请先使用一个，或等待 5 分钟',
  'errors.too_many_devices': '配对设备过多，请先撤销一台设备的配对',
  'errors.too_many_jobs': '计划中的任务过多，请先移除一个',
  'errors.too_many_pixels': '图片超过 4000 万像素',
  'errors.trash_unavailable': '此服务器不支持回收站',
  'errors.unavailable': 'herdr-core 没有运行，请稍后重试',
  'errors.unencodable': '文件的编码无法保存此文本',
  'errors.unknown_device': '此设备已不再配对',
  'errors.unknown_group': '该会话或工作区已不存在',
  'errors.unknown_pane': '窗格已不存在',
  'errors.unknown_place': '此位置已不存在',
  'errors.unknown_recent': '最近使用列表中已没有此项',
  'errors.unknown_session': '此登录已不存在',
  'errors.unknown_tab': '标签页已不存在',
  'errors.unknown_task_kind': '无法识别此类脚本，请重新加载列表',
  'errors.unsupported': '此处不支持',
  'errors.unsupported_image': '只能添加 PNG、JPEG、GIF 和 WebP 图片',
  'errors.unsupported_shell':
    '不支持此 shell（支持 bash、zsh、sh、fish、PowerShell）',
  'errors.unsupported_type': '不能发送此类文件',
  'errors.update_unsupported': '此安装方式不支持从这里更新',
  'errors.upload_busy': '另一项上传正在进行，请稍后重试',
  'errors.upload_failed': '上传失败',
  'errors.uploads_unavailable': '此服务器不支持上传',
  'errors.view_only': '此设备仅可查看',
  'errors.windows_name':
    'Windows 对此路径的解读不同（含有 \\、逗号或类似字符）',
  'errors.worktree_failed': '无法更改 worktree',
  'errors.worktree_folder_moved':
    '此仓库的文件夹已重命名或移动。请在此工作区的第一个终端中进入新的文件夹，或关闭工作区后重新创建',
  'errors.worktree_not_pushed': 'worktree 中有既没有推送也没有合并的提交',
  'errors.worktree_occupied':
    '有终端正在此 worktree 中工作。请关闭该终端，或将它切换到其他文件夹，再重新移除',
  'errors.worktree_runs_termote':
    'Termote 正从此 worktree 运行：请先从另一个源码目录或已安装的 Termote 中运行 termote start',
  'errors.worktree_setup_conflict': 'worktree 初始化已在别处更改，请重新查看',
  'errors.worktree_setup_none': '此仓库没有可运行的 worktree 初始化',
  'errors.worktree_setup_pwa_only':
    '请在用密码登录的浏览器，或拥有完整权限的已配对设备上更改 worktree 初始化',
  'errors.worktree_setup_unavailable': '此服务器不支持保存 worktree 初始化',
  'errors.zellij_socket_dir': 'Zellij 的 socket 目录不是此用户专用的',
  'errors.zellij_version_mismatch':
    '会话运行期间 Zellij 已升级，请重新启动这些会话或 Termote',
  'errors.plan_limits_off': '“读取登录信息以获取套餐限制”未开启',
  'errors.plan_limits_throttled': '套餐限制在一分钟内刚刷新过',
  'errors.plan_limits_statusline_native_only':
    '只有直接安装在主机上的服务器才能接管状态栏',
  'errors.plan_limits_statusline_settings_unreadable':
    '无法读取 Claude Code 的 settings.json，请修复后重试',
  'errors.plan_limits_statusline_managed': '状态栏由管理员的策略设置',
  'errors.plan_limits_statusline_busy':
    'Termote 写入 settings.json 时，该文件不断变化，请重试',
  'errors.plan_limits_statusline_unstable_install':
    '只有用安装程序或 Homebrew 安装的 Termote，或从源码目录运行的 Termote，才能用作状态栏',
  'errors.plan_limits_too_large': '请求过大',
  'errors.plan_limits_failed': '无法更改套餐限制设置',
  'errors.plan_limits_browser_only':
    '只有在用密码登录的浏览器或已配对的设备上，才能开启套餐限制',
  'errors.claude_hook_native_only':
    '只有直接安装在主机上的服务器才能接收 Claude Code 的问题',
  'errors.claude_hook_settings_unreadable':
    '无法读取 Claude Code 的 settings.json，请修复后重试',
  'errors.claude_hook_managed': 'Claude Code 的 hook 由管理员的策略设置',
  'errors.claude_hook_busy':
    'Termote 写入 settings.json 时，该文件不断变化，请重试',
  'errors.claude_hook_unstable_install':
    '只有用安装程序或 Homebrew 安装的 Termote，或从源码目录运行的 Termote，才能接收 Claude Code 的问题',
  'errors.claude_hook_old_claude':
    '运行 Termote 的机器上必须安装 Claude Code 2.1.330 或更高版本（且在 Termote 的 PATH 中）',
  'errors.claude_hook_browser_only':
    '只有在用密码登录的浏览器或已配对的设备上，才能开启“在 Termote 中回答问题”',
  'errors.alerts_unavailable': '此服务器不支持向其他服务发送提醒',
  'errors.invalid_webhook': '目标地址不适用于此服务',
  'errors.webhook_not_configured': '还没有保存目标地址',
  'errors.webhook_failed': '目标没有接受测试消息',
  'errors.run_invalid': '此运行配置无效',
  'errors.run_unsupported': '此服务器无法自动启动该智能体',
  'errors.run_changed': '你查看后，任务有改动，请重新查看后再批准',
  'errors.run_unapproved': '此任务的运行还需要你批准',
  'errors.run_used': '此任务的批准只能用于启动一次，现已使用',
  'errors.run_mismatch': '请求的启动方式与你批准的运行不一致，没有启动任何内容',
  'errors.run_stopped':
    '启动失败后，Termote 已停止尝试启动此任务，请在任务中重试',
  'errors.run_approved':
    '此任务只能按你批准的内容启动，请使用 termote agents start --job',
  'errors.run_no_workspace': '此任务的仓库没有在任何工作区中打开',
  'errors.run_no_folder':
    '无法确定此任务在哪个文件夹中运行：请打开它的工作区，并让所有窗格处于同一文件夹',
  'errors.job_waits': '此任务正在等待另一个任务',
  'errors.chain_work_changed':
    '有前置任务在通过检查后，成果又有更改。需要重新检查，或由你让后续任务继续',
  'errors.chain_work_unread':
    'Termote 无法读取某个前置任务的智能体或 worktree，因此不知道它的检查是否仍然有效',
  'errors.chain_repo_unknown':
    '有前置任务通过检查的提交不在此仓库中，也没有记录它在哪个仓库',
  'errors.chain_head_unknown':
    '后续任务无法基于它通过检查的提交继续：Termote 没有记录该提交在哪个仓库。请将此任务从后续任务的前置任务中移除，或在后续任务中关闭“前一个任务通过检查后立即运行”',
  'errors.chain_unmerged':
    '没有任何一个提交包含所有前置任务的成果，请先合并它们的分支',
  'errors.run_none': '此任务没有运行配置',
  'errors.run_no_repo': '只有在 git 仓库的工作区中，任务才能自动运行',
  'errors.run_bound': '只有在任务等待第一个智能体期间，才能更改它的运行配置',
  'errors.run_user_only':
    '此操作只能由你完成，且浏览器须已登录提供此页面的 Termote',
  'errors.run_prompt':
    '自动运行的任务需要提示词：不能为空，也不能是 shell 命令',
  'errors.run_prompt_hidden': '提示词中有你看不见的字符，请去掉它们',
  'errors.run_remote':
    '此任务由另一个 Termote 的编排器创建或启动，只能由它启动',
  'errors.job_dispatching': 'Termote 正在启动此任务的智能体',
  'errors.dispatch_changed':
    '设置刚刚有变化，现在显示的是最新设置：请查看后重新更改',
  'errors.dispatch_invalid':
    '“任务智能体并行上限”须为 1 到 8，百分比须为 10 到 100',
  'errors.schedules_unavailable': '此服务器不支持定时任务',
  'errors.schedule_not_found': '此定时任务已不存在',
  'errors.too_many_schedules': '最多 50 个定时任务，请先删除一个',
  'errors.schedule_changed': '你查看后，定时任务有改动，请重新查看',
  'errors.schedule_no_missed': '此定时任务已没有错过的运行',
  'errors.schedule_run_pending': '“立即运行”正在创建这次运行，现在不能跳过',
  'errors.schedules_unreadable': '服务器无法读取定时任务',
  'errors.schedule_repo_closed':
    '没有打开可供此定时任务运行的工作区。请先打开它的仓库；如果没有设置分支，则须打开主 worktree',
  'errors.schedule_overlap': '此定时任务上一次的任务还没开始或仍在进行',
  'errors.schedule_no_repo':
    '定时任务须在 git 仓库的工作区中运行，请选择一个已打开的工作区',
  'errors.schedule_invalid': '此定时任务无效',
  'errors.pr_trigger_not_found': '此触发器已不存在',
  'errors.too_many_pr_triggers': '最多 20 个触发器，请先删除一个',
  'errors.pr_trigger_bypass':
    '触发器的智能体不能以“绕过权限”模式运行，也不能以 OpenCode 的“自动批准”模式运行：它会读取别人写的内容',
  'errors.pr_trigger_changed': '你查看后，触发器有改动，请重新查看',
  'errors.pr_trigger_base_unknown':
    '仓库在 GitHub 上没有此分支，或 gh 无权查看该仓库',
  'errors.pr_author_changed':
    '有用户名对应的 GitHub 账户与显示的不同，请核对账户后重新保存',
  'errors.schedule_proposal_hidden': '提示词中有你看不见的字符，请去掉它们',
  'errors.pr_proposal_hidden': '提示词中有你看不见的字符，请去掉它们',
  'errors.too_many_pr_proposals':
    '已有 10 个触发器草稿在等待处理，请先保存或忽略一个',
  'errors.pr_author_unknown': '有用户名在 GitHub 上没有对应的账户',
  'errors.pr_trigger_invalid': '此触发器无效',
  'errors.pr_trigger_placeholder':
    '提示词中使用了触发器没有的变量，或有单独的花括号：要输入花括号本身，请写 {{ 或 }}',
  'errors.base_fetch_failed': '无法从 GitHub 获取基准分支',
  'errors.base_fetch_config':
    '仓库自己的 git 配置设置了 http 选项或改写了 URL，或者该配置与你自己的配置加起来，http 和远程设置多到无法检查：Termote 不会在那里获取任何内容',
  'errors.client_debug_unavailable':
    '此服务器不接收 UI 调试测量数据（在容器中运行，或没有日志目录）',
  'errors.rate_limited': '请求过多，请稍后重试',
  'errors.bad_ui_debug': '服务器拒绝了一条 UI 调试测量数据',
  'errors.ui_debug_write_failed': '服务器无法写入 UI 调试日志',
  'errors.lan_networks_full': '受信任的网络过多，请先取消信任其中一个',
  'errors.unknown_network': '此网络已不再受信任',
  'errors.network_changed': '机器现在连接的是另一个网络，或者此网络已受信任',
  'errors.gate_slots_invalid': '槽位数须为 1 到 16 的整数',
  'errors.gate_settings_unreadable':
    '无法读取此机器上 gate 的设置文件，因此没有更改任何内容。请修复或删除 Termote 配置文件夹中的 gate.json',
  'errors.network_unidentified':
    '无法识别此网络（它的路由器没有响应），因此不能信任它',
  'errors.network_local_only':
    '未启用登录验证时，只有运行 Termote 的机器才能更改此项',
  'errors.network_save_failed': '服务器无法保存受信任的网络',
} satisfies PartialTranslation<typeof en>
