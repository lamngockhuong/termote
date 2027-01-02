// What a refusal from the server means, by its code (codedError and the
// other coded answers in server/). One sentence fits every route that sends
// the code, so an area with more to say keeps its own message. A code the
// server sends that has no line here fails utils/server-error.test.ts.
export default {
  // A code this version does not know. The server's own unknown (Herdr did
  // not answer in time) is told by the worktree dialog, which owns it.
  'errors.held_same_dialog':
    'The answer was sent. An identical dialog is showing: it may be a second message, or the first one has not closed yet. Check it before you answer again.',
  'errors.unknown': 'The server could not finish this. Try again',
  'errors.agent_blocked': 'The agent waits for an answer to a dialog',
  'errors.agent_no_turn':
    'No working line on its screen: the agent may only wait for background work, or this Claude Code version draws it differently. Look at the pane',
  'errors.agent_not_working':
    'The agent is not working, so there is nothing to stop',
  'errors.agent_unavailable': "The agent's service did not answer. Try again",
  'errors.ambiguous': 'More than one worktree uses this branch',
  'errors.answer_always_refused':
    'Only you choose an answer that always allows something or delivers a held message, in the dialog itself',
  'errors.answer_dialog_cut':
    'The dialog is not shown whole, so it is not accepted from the command line: answer it in the terminal',
  'errors.answer_not_allowed':
    'This answer is never sent from a notification: answer in the pane',
  'errors.answer_not_confirmed':
    'The answer was sent, but the dialog is still open',
  'errors.agents_moving':
    'This agent is moving to another terminal backend. Try again in a moment',
  'errors.not_switching': 'No termote backend switch is running',
  'errors.ask_browser_only':
    'Another Termote answers or dismisses a question only from a browser, never from its command line',
  'errors.ask_busy': 'An answer to this question is being sent. Try again',
  'errors.ask_closed': 'This question was answered or dismissed already',
  'errors.ask_conflict': 'The question was changed elsewhere meanwhile',
  'errors.ask_invalid': 'The question cannot take this answer',
  'errors.ask_no_agent':
    'The orchestrator that asked no longer runs. Answer it in its terminal',
  'errors.ask_not_found': 'This question no longer exists',
  'errors.review_ask_user_only':
    'Only you answer a review, signed in from a browser',
  'errors.review_files_changed':
    'Files of this review changed since the agent asked: read them again',
  'errors.review_file_invalid':
    'That file cannot be reviewed: it is not a regular file of the job’s worktree, or it is a secret',
  'errors.review_no_worktree': 'The job has no worktree to review files in',
  'errors.base_not_found': 'The base names no commit',
  'errors.base_required': 'Name a base branch: this is the main worktree',
  'errors.branch_exists':
    'The branch exists, so it is checked out without a base',
  'errors.branch_clash':
    'Another branch is named like a folder of this one, or this one of it (test and test/x cannot both exist). Pick another name',
  'errors.busy': 'Another change is still running. Try again',
  'errors.changed': 'It changed since it was read. Look again',
  'errors.ci_busy': 'Too many GitHub reads right now. Try again in a minute',
  'errors.ci_failed': 'gh on the server could not read the pull requests',
  'errors.ci_gh_auth':
    'gh is not signed in on the server: run gh auth login there',
  'errors.ci_gh_missing': 'gh, the GitHub CLI, is not installed on the server',
  'errors.ci_no_repo':
    "The job's branch is not on a GitHub repository gh is signed in to",
  'errors.ci_nothing_failed': "No check of the job's pull requests failed",
  'errors.ci_unavailable': 'This server does not follow pull requests',
  'errors.cli_only': 'Only the Termote CLI on that machine can do this',
  'errors.conflict': 'It was changed somewhere else',
  'errors.create_failed': 'Git could not create the worktree',
  'errors.creator_gone': 'This code is no longer valid',
  'errors.cross_device': 'The new place is on another file system',
  'errors.default_session': 'The default session cannot be renamed',
  'errors.delegation_out_of_scope':
    'No grant covers this dialog. Answer it yourself',
  'errors.delivered_not_submitted':
    'The text is in the input box but was not submitted',
  'errors.desktop_feed_busy': 'Too many desktop apps are following this server',
  'errors.devices_not_revoked':
    'Signed out, but the devices it paired are still paired',
  'errors.dirty': 'The worktree has uncommitted or untracked changes',
  'errors.draft_changed':
    'The input box in the terminal changed since; nothing was sent',
  'errors.draft_cli_refused': "The CLI never sends the user's draft",
  'errors.draft_not_submitted':
    'Enter was sent but the draft did not leave the input box. Check the terminal',
  'errors.duplicate_name': 'Two items have the same name',
  'errors.empty_match': 'The pattern matches empty text',
  'errors.encrypted': 'The file is protected by a password',
  'errors.exists': 'Something with this name already exists',
  'errors.file_changed': 'The file changed since it was read',
  'errors.filtered': 'The file goes through a git filter. Use a terminal',
  'errors.finish_agent_background':
    'The agent still runs work in the background. Wait for it',
  'errors.backend_changed':
    'Termote runs another terminal backend now. Try again',
  'errors.finish_agent_elsewhere':
    "The job's agent is in the terminal backend Termote used before, where it cannot be seen. Go back to that backend first",
  'errors.finish_agent_left':
    'The agent left after this was shown. Look at the job again, then try again',
  'errors.finish_agent_changed': "The job's pane runs another agent now",
  'errors.finish_agent_working': 'The agent is working. Wait until it stops',
  'errors.finish_env_changed':
    'The tabs, .env files or repositories to confirm changed. Read them again',
  'errors.finish_env_none':
    'No cleanup waits for this any more. Start it again, or ask the orchestrator to',
  'errors.finish_env_pwa_only':
    'Only you confirm this, in the app signed in with the password or a paired device',
  'errors.finish_failed': 'Could not clean up the job',
  'errors.finish_git_timeout':
    'git took too long to read the worktree. Wait half a minute and try again',
  'errors.finish_job_active':
    'Only a job in review, or finished, can be cleaned up',
  'errors.finish_needs_close': "The job's tab is in the worktree. Close it too",
  'errors.finish_needs_remove':
    "This is the last tab of the worktree's workspace. Remove the worktree too",
  'errors.finish_no_worktree': 'The job has no worktree',
  'errors.finish_not_mine':
    'Only the agent that started this job can clean it up here',
  'errors.finish_from_job_agent':
    'The agent of a job Termote started on its own cannot clean up a job a schedule or a trigger made',
  'errors.finish_new_turn':
    'The agent answered again after this was shown. Read its last answer, then try again',
  'errors.finish_other_job':
    "Another job uses this job's agent, or may own its worktree",
  'errors.finish_user_pwa_only':
    'Only you clean up a job this way, in the app signed in with the password or a paired device',
  'errors.finish_open_ask':
    'A question about this job still waits for an answer',
  'errors.finish_self':
    "The job's tab or worktree holds the agent cleaning it up",
  'errors.finish_self_unknown':
    'Termote cannot tell which pane this runs in. Clean up in the app',
  'errors.finish_tab_busy':
    'A tab to close runs a program, or may have a command typed at its prompt',
  'errors.finish_tabs_changed':
    "The worktree's workspace has other tabs than the ones you agreed to close",
  'errors.finish_tabs_open':
    "The worktree's workspace has other tabs. Confirm closing them",
  'errors.finish_unread': "The agent's last answer has not been read yet",
  'errors.finish_worktree_env':
    'The worktree holds .env files or git repositories that git ignores, which removing it would delete',
  'errors.finish_worktree_not_made':
    'The worktree was there before the job. Remove it from the worktree list',
  'errors.finish_worktree_shared':
    'Another workspace or tab works in the worktree',
  'errors.finish_worktree_unreadable':
    'Git could not read every folder in the worktree, so nothing was closed or deleted. Fix the permissions of the folder it cannot open, or delete that folder yourself, then try again',
  'errors.folder_reaches':
    'The folder holds or sits beside entries Windows may follow to another computer. Open it from Windows',
  'errors.full_needs_password':
    'Only a password sign-in or the CLI can do this',
  'errors.grant_invalid': 'This command prefix cannot be granted',
  'errors.job_not_mine': 'This job was not made or started from this Termote',
  'errors.own_layout_unknown':
    "Termote's saved layout is from another version and can't be changed here",
  'errors.review_nothing_new':
    'No pull request of the job has a review to send',
  'errors.grant_not_found': 'This grant no longer exists',
  'errors.grant_outside_worktree':
    "The job's agent works outside the job's worktree, so no grant to edit files can be given",
  'errors.grant_pwa_only':
    'Only a browser signed in with the password, or a fully paired device, gives grants',
  'errors.hardlink': 'The file has several hard links',
  'errors.has_worktrees': 'This workspace has linked worktrees',
  'errors.hc_config_browser_only':
    "herdr-core's settings are changed only from a browser signed in with the password or a paired device",
  'errors.hc_config_changed':
    "herdr-core's config.toml changed meanwhile, or this line cannot be changed in it safely. Edit the file yourself",
  'errors.hc_config_unreadable':
    "herdr-core's config.toml cannot be read. Fix it first",
  'errors.hc_config_unsupported':
    'This needs herdr-core 0.1.23 or later, started with the same settings as Termote',
  'errors.head_moved': 'HEAD moved since it was read',
  'errors.hunk_unsupported': 'This change cannot be applied by hunk',
  'errors.import_changed': 'It changed since the preview',
  'errors.in_use': 'The file is open in another program',
  'errors.index_locked': 'Another git command holds the index lock',
  'errors.input_has_draft':
    "The terminal's input box already holds text; send or clear it there",
  'errors.input_busy':
    'An earlier message to this pane is still being sent. Try again',
  'errors.input_not_ready': 'The agent cannot take input right now',
  'errors.interrupt_pending': 'The agent was just stopped',
  'errors.invalid_action': 'This action is not known',
  'errors.invalid_after': 'The position asked for is not valid',
  'errors.invalid_amount': 'The amount is out of range',
  'errors.invalid_base': 'The base is not a valid branch name',
  'errors.invalid_choice': 'That is not one of the options',
  'errors.invalid_cwd':
    'The directory must be an absolute path or ~/… on the host',
  'errors.invalid_direction': 'The direction is not valid',
  'errors.invalid_done_mode': 'The choice for finished turns is not valid',
  'errors.invalid_endpoint': 'The notification address is not valid',
  'errors.invalid_exclude': 'An excluded name is not valid',
  'errors.invalid_glob': 'The file pattern is not valid',
  'errors.invalid_group_id': 'The group is not valid',
  'errors.invalid_index': 'The list may have changed. Look again',
  'errors.invalid_keys': 'The notification keys are not valid',
  'errors.invalid_kind': 'This agent is not known',
  'errors.invalid_lines': 'The number of lines is out of range',
  'errors.invalid_mode': 'The mode is not valid',
  'errors.invalid_name': 'The name is not valid',
  'errors.invalid_path': 'The path is not valid',
  'errors.invalid_regex': 'The regular expression is not valid',
  'errors.invalid_request': 'The server could not use this request',
  'errors.invalid_role': 'The access level is not valid',
  'errors.invalid_root': "The pane's directory cannot be used for a task",
  'errors.invalid_settings': 'The proposed settings are not valid',
  'errors.invalid_tab_id': 'The tab is not valid',
  'errors.invalid_task': 'The task is not valid. Edit it in Settings',
  'errors.invalid_template': 'The template is not valid',
  'errors.invalid_text': 'The text is empty or holds a control character',
  'errors.invalid_validity': 'The time limit is not valid',
  'errors.invalid_worktree_setup':
    'Some items of the worktree setup cannot be saved',
  'errors.issue_bad_query':
    'Search with letters, digits, spaces, dots, dashes or underscores only',
  'errors.issue_is_pr': 'That number is a pull request, not an issue',
  'errors.issue_not_found':
    "No such issue in the workspace's repository, or gh cannot see it",
  'errors.job_after_missing': 'A job it waits on no longer exists',
  'errors.job_conflict': 'The job was changed elsewhere meanwhile',
  'errors.job_cycle': 'These jobs would wait on each other',
  'errors.job_invalid': 'The job cannot take this change',
  'errors.job_issue_bound':
    'This job has an agent or a worktree: its issue stays',
  'errors.job_no_agent': 'No agent runs in that pane',
  'errors.job_not_found': 'This job no longer exists',
  'errors.job_open_ask':
    'The job waits for your answer to a question about it. Answer or dismiss it first',
  'errors.job_not_todo': 'This job was started already',
  'errors.job_unfinished':
    'Only a done, failed or abandoned job can be removed',
  'errors.job_workspace_bound':
    'This job has an agent or a worktree: its workspace stays',
  'errors.job_workspace_unknown': 'No such workspace is open',
  'errors.jobs_full': 'The plan is full. Remove finished jobs first',
  'errors.jobs_unavailable': 'The plan is not available on this server',
  'errors.last_pane': "A tab's last pane is closed by closing the tab",
  'errors.layout_busy': 'The layout changed meanwhile. Try again',
  'errors.layout_source_changed':
    'The layout source changed meanwhile. Reload the page',
  'errors.lfs_pointer': 'The file is a Git LFS pointer',
  'errors.linked_source': 'The source workspace is a linked worktree',
  'errors.linked_worktree':
    "A linked worktree moves with its repository's workspace",
  'errors.machine_disabled':
    'This machine is disabled. Enable it with: termote machine enable <id|label>',
  'errors.machine_forbidden': 'Not available through another Termote',
  'errors.machine_incompatible':
    'This machine runs another Termote release. Update both to the same one',
  'errors.machine_maybe_sent':
    'This machine did not answer; the change may have gone through. Check before trying again',
  'errors.machine_offline':
    'This machine does not answer. Check it with: termote machine status',
  'errors.machine_route_forbidden': 'Not available on another machine',
  'errors.machine_unauthorized':
    'This machine refused the connection. Check it with: termote machine status',
  'errors.machine_unknown': 'This machine was removed',
  'errors.machines_unreadable': 'The machines file cannot be read',
  'errors.name_taken': 'This name is already used',
  'errors.newer_format':
    'A newer Termote saved this. Update Termote to change it',
  'errors.no_client':
    'Open this Zellij session in a terminal (or in Termote) before adding a tab',
  'errors.no_layout': 'Open herdr-app on this machine first',
  'errors.no_merge_base': 'The branch shares no history with the base',
  'errors.no_neighbor': 'No pane on that side',
  'errors.no_room': 'No room for another pane',
  'errors.no_start': 'No agent was started in this pane',
  'errors.no_version': 'This version of the file no longer exists',
  'errors.not_allowed': 'This place is not allowed',
  'errors.not_changed': 'Nothing changed',
  'errors.not_directory': 'Part of the path is not a directory',
  'errors.not_document': 'Not a PDF, .xlsx or .docx file',
  'errors.not_html': 'Not an .html or .htm file',
  'errors.not_editable': 'This file cannot be edited here',
  'errors.not_empty': 'The directory is not empty',
  'errors.not_file': 'Not a regular file',
  'errors.not_found': 'It no longer exists',
  'errors.not_git': 'This workspace is not in a git repository',
  'errors.not_image': 'Not a PNG, JPEG, GIF, WebP or SVG image',
  'errors.not_in_trash': 'It is no longer in the trash',
  'errors.not_mentioned': 'The agent has not named this file',
  'errors.not_linked': 'This is not a linked worktree',
  'errors.not_repo': 'Not in a git repository',
  'errors.not_text': 'The text is not valid UTF-8',
  'errors.not_tracked': 'Not in the last commit',
  'errors.open_failed': 'The worktree exists but its workspace did not open',
  'errors.pane_busy': 'The pane is running something other than its shell',
  'errors.mode_refused':
    "Only you pick a mode that loosens the agent's permissions, in the PWA or the desktop app",
  'errors.invalid_flag': 'This flag is not allowed',
  'errors.flags_conflict': 'The flags were changed elsewhere. Load them again',
  'errors.flags_unreadable':
    'The saved flags cannot be read. Fix or remove the file on the host',
  'errors.flags_unavailable': 'This server cannot keep extra flags',
  'errors.flags_save_failed': 'Could not save the flags on the host',
  'errors.start_mode_unreadable':
    'The saved mode cannot be read, so CLI starts ask first. If a newer Termote saved it, update Termote; else fix the file on the host. Removing it makes CLI starts use Auto again',
  'errors.start_mode_unavailable':
    'This server cannot keep the mode of CLI starts',
  'errors.start_mode_save_failed': 'Could not save the mode on the host',
  'errors.partial_paste':
    'The input box holds part of this message. Clear it in the terminal',
  'errors.paste_not_confirmed': 'What was pasted did not show in the input box',
  'errors.permission': 'The server cannot write this file',
  'errors.place_moved': 'The place no longer leads to the folder allowed',
  'errors.place_not_supported': 'Not available in a place',
  'errors.prompt_changed': 'The screen changed. Check the dialog again',
  'errors.prompt_too_long':
    "The prompt is too long with Termote's note to the agent in front of it",
  'errors.prompt_expired': 'This dialog was already answered or has expired',
  'errors.prompt_answered_elsewhere':
    'This question was already answered in the terminal',
  'errors.prompt_unsupported_shell':
    'This shell cannot take a prompt at start (bash, zsh, sh, fish; not on Windows)',
  'errors.proposal_gone': 'The proposal was replaced or expired',
  'errors.psmux_port_taken':
    "Another user's program holds a psmux session's port. See the server log",
  'errors.psmux_ports_unverified':
    "Cannot tell who holds a psmux session's port. See the server log",
  'errors.push_unavailable':
    'Push notifications are not available on this server',
  'errors.read_only': 'The file system is read-only',
  'errors.recent_unavailable': 'Recent groups are not available on this server',
  'errors.run_not_found': 'This run no longer exists',
  'errors.runs_program':
    'The system may run this file as a program. Confirm to run it',
  'errors.sensitive': 'This file may hold secrets. Reveal it first',
  'errors.session_changed': 'The pane runs another session now',
  'errors.resume_agent_kind':
    'The agent in this tab cannot open this session: resume it in a new tab',
  'errors.resume_agent_dir':
    'This session ran in another folder than the agent in this tab: resume it in a new tab',
  'errors.session_live': 'This session is running in another tab',
  'errors.session_not_found': 'This session is no longer in this folder',
  'errors.setup_running':
    'A setup, teardown or check is still running in this worktree',
  'errors.check_missing':
    'The repository has no check command any more, or it changed',
  'errors.chain_no_check':
    'A job it waits on is not checked: turn on its check first',
  'errors.chain_head_unread':
    'The next jobs cannot go on from its branch: its worktree has to be there, on that branch, with nothing left to commit',
  'errors.runs_refused':
    'No job was approved: at least one of them cannot be as it is now',
  'errors.job_checking':
    'Termote is running the check of this job: wait for it to end',
  'errors.client_too_old':
    'This page is older than the server and does not show every command it would approve. Reload it, or update Termote here',
  'errors.shell_busy': "The tab's shell is busy",
  'errors.shell_refused':
    'A message sent from the command line never starts with "!": the agent would run it as a shell command',
  'errors.shutting_down': 'The server is shutting down',
  'errors.signed_out': 'This sign-in has ended. Sign in again',
  'errors.socket_only': 'Only termote agents on this machine can do this',
  'errors.stale_hunk': 'The change no longer matches the file',
  'errors.start_failed': 'Could not start the agent',
  'errors.start_pending': 'Herdr still holds the last start in this pane',
  'errors.start_unknown': 'The start did not answer in time',
  'errors.starting': 'An agent is already starting in this pane',
  'errors.step_not_confirmed': 'The tab did not change',
  'errors.storage_full': 'The storage on the host is full',
  'errors.symlink': 'That path, or a folder on it, is a symbolic link',
  'errors.tab_confirm_required':
    'Herdr asks to confirm closing this tab. Close it in Herdr',
  'errors.tab_gone': 'The tab was closed',
  'errors.target_changed': 'The agent is no longer in this pane',
  'errors.task_not_found': 'This task no longer exists',
  'errors.task_running': 'This task is already running',
  'errors.tasks_unavailable': 'Tasks are not available on this server',
  'errors.templates_unavailable':
    'Prompt templates are not available on this server',
  'errors.text_not_confirmed':
    'The text did not reach the free-text option. Check the terminal',
  'errors.text_too_long': 'The text is too long',
  'errors.timeout': 'It took too long. Try again',
  'errors.too_large': 'The file is too large',
  'errors.too_many': 'The limit is reached. Delete one first',
  'errors.too_many_asks':
    'Too many questions wait for an answer. Answer or close one first',
  'errors.too_many_codes':
    'Too many pairing codes are waiting. Use one or wait 5 minutes',
  'errors.too_many_devices': 'Too many paired devices. Revoke one first',
  'errors.too_many_jobs': 'The plan holds too many jobs. Remove one first',
  'errors.too_many_pixels': 'The image has more than 40 megapixels',
  'errors.trash_unavailable': 'The trash is not available on this server',
  'errors.unavailable':
    'herdr-core cannot do this right now. Try again in a moment',
  'errors.unencodable': "The text cannot be saved in the file's encoding",
  'errors.unknown_device': 'This device is no longer paired',
  'errors.unknown_group': 'The group no longer exists',
  'errors.unknown_pane': 'The pane is gone',
  'errors.unknown_place': 'This place no longer exists',
  'errors.unknown_recent': 'This recent group no longer exists',
  'errors.unknown_session': 'This sign-in no longer exists',
  'errors.unknown_tab': 'The tab is gone',
  'errors.unknown_task_kind': 'This task kind is not known. Reload the list',
  'errors.unsupported': 'Not supported here',
  'errors.unsupported_image':
    'Only PNG, JPEG, GIF and WebP images can be attached',
  'errors.unsupported_shell':
    'This shell is not supported (bash, zsh, sh, fish, PowerShell)',
  'errors.unsupported_type': 'This kind of file cannot be sent',
  'errors.update_unsupported': 'This install cannot update itself from here',
  'errors.upload_busy': 'Another upload is running. Try again in a moment',
  'errors.upload_failed': 'Upload failed',
  'errors.uploads_unavailable': 'Uploads are not available on this server',
  'errors.view_only': 'This device is view-only',
  'errors.windows_name':
    'Windows reads this path differently (a \\, comma or similar character)',
  'errors.worktree_failed': 'Could not change the worktree',
  'errors.worktree_folder_moved':
    'The folder of this repository was renamed or moved. Go to it in the first terminal of this workspace, or close the workspace and create it again',
  'errors.worktree_not_pushed':
    'The worktree has commits that are neither pushed nor merged',
  'errors.worktree_occupied':
    'A terminal is working in this worktree. Close it or move it to another folder, then remove again',
  'errors.worktree_runs_termote':
    'Termote runs from this worktree: run termote start from another checkout or install first',
  'errors.worktree_setup_conflict':
    'The worktree setup was changed elsewhere. Look again',
  'errors.worktree_setup_none': 'This repository has no worktree setup to run',
  'errors.worktree_setup_pwa_only':
    'Change the worktree setup in a browser signed in with the password, or on a full paired device',
  'errors.worktree_setup_unavailable':
    'This server does not keep worktree setups',
  'errors.zellij_socket_dir':
    'The Zellij socket directory is not private to this user',
  'errors.zellij_version_mismatch':
    'Zellij was upgraded while sessions were running. Restart them or Termote',
  'errors.plan_limits_off': 'Reading the sign-ins for plan limits is off',
  'errors.plan_limits_throttled':
    'Plan limits were refreshed less than a minute ago',
  'errors.plan_limits_statusline_native_only':
    'Only a native server can take the status line',
  'errors.plan_limits_statusline_settings_unreadable':
    "Claude Code's settings.json could not be read; fix it and try again",
  'errors.plan_limits_statusline_managed':
    "An administrator's policy sets the status line",
  'errors.plan_limits_statusline_busy':
    'settings.json kept changing while Termote wrote it; try again',
  'errors.plan_limits_statusline_unstable_install':
    'Only Termote installed with the installer or Homebrew, or run from a checkout, can be the status line',
  'errors.plan_limits_too_large': 'The request is too large',
  'errors.plan_limits_failed': 'Plan limits could not be changed',
  'errors.plan_limits_browser_only':
    'Plan limits are turned on only from a browser signed in with the password or a paired device',
  'errors.claude_hook_native_only':
    'Only a native server takes Claude Code questions',
  'errors.claude_hook_settings_unreadable':
    "Claude Code's settings.json could not be read. Fix it and try again",
  'errors.claude_hook_managed':
    "Claude Code's hooks are set by an administrator's policy",
  'errors.claude_hook_busy':
    'settings.json kept changing while Termote wrote it. Try again',
  'errors.claude_hook_unstable_install':
    'Only a Termote installed with the installer or Homebrew, or run from a checkout, can take Claude Code questions',
  'errors.claude_hook_old_claude':
    'Claude Code 2.1.330 or later must be installed where Termote runs (on its PATH)',
  'errors.claude_hook_browser_only':
    'Claude Code questions are turned on only from a browser signed in with the password or a paired device',
  'errors.alerts_unavailable':
    'Sending alerts to another service is not available on this server',
  'errors.invalid_webhook': 'The destination is not valid for this service',
  'errors.webhook_not_configured': 'No destination is saved yet',
  'errors.webhook_failed': 'The destination did not take the test message',
  'errors.run_invalid': 'This run configuration is not valid',
  'errors.run_unsupported': 'This server cannot start that agent on its own',
  'errors.run_changed':
    'The job changed since you read it. Look at it again before approving',
  'errors.run_unapproved': 'This job waits for your approval of its run',
  'errors.run_used':
    'The approval of this job was good for one start, already made',
  'errors.run_mismatch':
    'The start asked for differs from the run you approved: nothing was started',
  'errors.run_stopped':
    'Termote stopped starting this job after a failure. Try again from the job',
  'errors.run_approved':
    'This job starts only as you approved it, with termote agents start --job',
  'errors.run_no_workspace': "No workspace of this job's repository is open",
  'errors.run_no_folder':
    'The folder this job runs in is not known: open its workspace, with every pane in the same folder',
  'errors.job_waits': 'This job waits on another job',
  'errors.chain_work_changed':
    'The work of a job it waits on changed since its check passed. It has to be checked again, or you let the next jobs go on',
  'errors.chain_work_unread':
    'Termote cannot read the agent or the worktree of a job it waits on, so it does not know whether that check still counts',
  'errors.chain_repo_unknown':
    'The checked commit of a job it waits on is not in this repository, and which one it is in was not kept',
  'errors.chain_head_unknown':
    'The next jobs cannot go on from its checked commit: Termote did not keep which repository it is in. Take this job off what they wait on, or turn off “Run right after the job before passes its check” in them',
  'errors.chain_unmerged':
    'No one commit has the work of every job it waits on. Merge their branches first',
  'errors.run_none': 'This job has no run configuration',
  'errors.run_no_repo':
    'A job runs on its own only in a workspace of a git repository',
  'errors.run_bound':
    'The run of a job changes only while it waits for its first agent',
  'errors.run_user_only':
    'Only you do this, from a browser signed in to the Termote that opened this page',
  'errors.run_prompt':
    'A job that runs on its own needs a prompt: not empty, and not a shell command',
  'errors.run_prompt_hidden':
    'The prompt has characters you would not see. Write it without them',
  'errors.run_remote':
    "Another Termote's orchestrator made or started this job: it starts it",
  'errors.job_dispatching': "Termote is starting this job's agent now",
  'errors.dispatch_changed':
    'The settings changed meanwhile. These are the settings now: look at them, then change them again',
  'errors.dispatch_invalid':
    'Running agents is 1 to 8; the percentages are 10 to 100',
  'errors.schedules_unavailable': 'Schedules are not available on this server',
  'errors.schedule_not_found': 'This schedule no longer exists',
  'errors.too_many_schedules': 'Up to 50 schedules. Delete one first',
  'errors.schedule_changed':
    'The schedule changed since you read it. Look at it again',
  'errors.schedule_no_missed': 'This schedule has no missed run any more',
  'errors.schedule_run_pending':
    'Run now is still making this run; it cannot be skipped now',
  'errors.schedules_unreadable':
    'The schedules could not be read on the server',
  'errors.schedule_repo_closed':
    'No workspace this schedule can run in is open. Open its repository first, in the main checkout when the schedule has no branch',
  'errors.schedule_overlap':
    'A run of this schedule is still to do or under way',
  'errors.schedule_no_repo':
    'A schedule runs in a workspace of a git repository: pick an open one',
  'errors.schedule_invalid': 'This schedule is not valid',
  'errors.pr_trigger_not_found': 'This trigger no longer exists',
  'errors.too_many_pr_triggers': 'Up to 20 triggers. Delete one first',
  'errors.pr_trigger_bypass':
    "A trigger's agent never runs in bypass, nor in OpenCode's auto: it reads other people's text",
  'errors.pr_trigger_changed':
    'The trigger changed since you read it. Look at it again',
  'errors.pr_trigger_base_unknown':
    'The repository has no such branch on GitHub, or gh cannot see the repository',
  'errors.pr_author_changed':
    'A login names another GitHub account than the one shown. Check the accounts, then save again',
  'errors.schedule_proposal_hidden':
    'The prompt has characters you would not see. Write it without them',
  'errors.pr_proposal_hidden':
    'The prompt has characters you would not see. Write it without them',
  'errors.too_many_pr_proposals':
    '10 draft triggers wait already. Save or dismiss one first',
  'errors.pr_author_unknown': 'No GitHub account has one of these logins',
  'errors.pr_trigger_invalid': 'This trigger is not valid',
  'errors.pr_trigger_placeholder':
    'The prompt names a variable a trigger does not have, or has a brace alone: write {{ or }} for one',
  'errors.base_fetch_failed':
    'The base branch could not be fetched from GitHub',
  'errors.base_fetch_config':
    "The repository's own git config sets http options or rewrites the URL, or that config and your own together have too many http and remote settings to check: Termote fetches nothing there",
  'errors.client_debug_unavailable':
    'This server does not take UI debug measurements (a container, or no log directory)',
  'errors.rate_limited': 'Too many requests. Try again shortly',
  'errors.bad_ui_debug': 'The server refused a UI debug measurement',
  'errors.ui_debug_write_failed': 'The server could not write its UI debug log',
  'errors.lan_networks_full':
    'Too many networks are trusted already. Forget one first',
  'errors.unknown_network': 'This network is not trusted any more',
  'errors.network_changed':
    'The machine is on another network now, or this one is trusted already',
  'errors.gate_slots_invalid':
    'The number of slots must be a whole number from 1 to 16',
  'errors.gate_settings_unreadable':
    "The gate's settings file on this machine cannot be read, so nothing was changed. Fix or remove gate.json in Termote's config folder",
  'errors.network_unidentified':
    'This network cannot be identified (its router does not answer), so it cannot be trusted',
  'errors.network_local_only':
    'Without sign-in, only the machine that runs Termote can change this',
  'errors.network_save_failed':
    'The server could not save the trusted networks',
} as const
