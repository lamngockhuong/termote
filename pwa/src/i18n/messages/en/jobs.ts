// The overview's Plan: the jobs an orchestrator agent handed out, their
// editor and their grants (components/overview-jobs.tsx, job-card.tsx,
// job-edit-sheet.tsx, job-grant-sheet.tsx)
export default {
  'jobs.title': 'Plan',
  'jobs.new': 'New job',
  'jobs.readFailed': 'Could not read the plan. Showing the last one read',
  // The empty plan: a title, then a line under it
  'jobs.none': 'No job yet',
  // <link> opens the sheet on setting up the orchestrator
  'jobs.noneHint':
    'Add one, or let an <link>orchestrator agent</link> plan the work',
  'jobs.noneOpen': 'Every job is finished',
  // A machine open through Machines runs a Termote from before the plan
  'jobs.outdated.title': 'Termote on this machine is too old to show the plan',
  'jobs.outdated.hint':
    'Run termote update on that machine, or brew upgrade termote && termote restart where Homebrew installed it',
  'jobs.noneOpenHint': 'The finished jobs are in the list below',
  // The groups; {count}: how many jobs are in it
  'jobs.group.waiting': 'Waiting for you · {count}',
  'jobs.group.unread': 'Done, not read · {count}',
  'jobs.group.running': 'Running · {count}',
  'jobs.group.review': 'To review · {count}',
  'jobs.group.todo': 'To do · {count}',
  'jobs.group.finished': 'Finished · {count}',
  // With the finished jobs that may be removed soon or are past their keep
  // time counted: "Finished · 16 · 2 expire soon"
  'jobs.group.finishedExpiring_one':
    'Finished · {total} · {count} expires soon',
  'jobs.group.finishedExpiring_other':
    'Finished · {total} · {count} expire soon',
  'jobs.waitingNone': 'No job waits for you',
  // Above the columns: "2 open jobs · To review 0 · To do 0", the groups
  // with no job named with their 0
  'jobs.openCount_one': '{count} open job',
  'jobs.openCount_other': '{count} open jobs',
  'jobs.groupEmpty': '{name} 0',
  'jobs.groupName.waiting': 'Waiting for you',
  'jobs.groupName.unread': 'Done, not read',
  'jobs.groupName.running': 'Running',
  'jobs.groupName.review': 'To review',
  'jobs.groupName.todo': 'To do',
  'jobs.groupName.finished': 'Finished',
  // The finished jobs' table
  'jobs.table.label': 'Finished jobs',
  'jobs.table.job': 'Job',
  'jobs.table.state': 'State',
  'jobs.table.worktree': 'Worktree',
  'jobs.table.changes': 'Changes',
  'jobs.table.updated': 'Updated',
  // The workspace filter above the columns (job-workspace-filter.tsx)
  'jobs.filter.label': 'Workspace shown',
  'jobs.filter.all': 'All workspaces',
  'jobs.filter.none': 'No workspace',
  'jobs.filter.group': 'Group by workspace',
  // The search beside it (job-search-field.tsx), and what shows when no
  // open job matches; query is the text typed
  'jobs.search.label': 'Find a job',
  'jobs.search.placeholder': 'Find a job by title, prompt, branch…',
  'jobs.search.none': 'No open job matches “{query}”',
  'jobs.search.noneHint':
    'The search looks at the title, id, prompt, note, workspace, branch, pane, agent, issue and pull requests of the jobs shown',
  // On a view-only device, which is sent no prompt, note, agent or issue
  'jobs.search.noneHintBrief':
    'The search looks at the title, id, workspace, branch, pane and pull requests of the jobs shown',
  'jobs.search.finishedHint_one': 'One finished job matches, in the list below',
  'jobs.search.finishedHint_other':
    '{count} finished jobs match, in the list below',
  // How the Plan lays its open jobs out: in columns by what they need from
  // the user, or as the graph of which job waits on which
  'jobs.layout.label': 'Plan layout',
  'jobs.layout.columns': 'Columns',
  'jobs.layout.graph': 'Graph',
  // The graph view (components/job-graph.tsx)
  'jobs.graph.label': 'Jobs that wait on other jobs',
  'jobs.graph.empty': 'No job waits on another yet',
  // {title}: a job drawn higher up the outline already
  'jobs.graph.seeAbove': '→ {title}, see above',
  // A job the workspace filter or the search leaves out, drawn because a
  // shown one is connected to it
  'jobs.graph.outside': 'Not among the jobs shown',
  // A job to do that waits on nothing (any more)
  'jobs.graph.ready': 'Ready to start',
  // Below the graph; <link> switches to the columns
  'jobs.graph.isolated_one':
    '{count} other job has no dependency: see it in <link>Columns</link>',
  'jobs.graph.isolated_other':
    '{count} other jobs have no dependency: see them in <link>Columns</link>',
  'jobs.graph.dialogWaiting_one': '{count} of them is waiting for you',
  'jobs.graph.dialogWaiting_other': '{count} of them are waiting for you',
  // A job's priority; normal is not marked on a card
  'jobs.priority.high': 'High priority',
  'jobs.priority.normal': 'Normal priority',
  'jobs.priority.low': 'Low priority',
  // Above the finished jobs' table: the server's two rules for removing
  // them, never a date (the next change to the ledger removes them)
  'jobs.finishedKeep_one':
    'A finished job not changed for {count} day is removed at the next change to the plan; changing a job keeps it.',
  'jobs.finishedKeep_other':
    'A finished job not changed for {count} days is removed at the next change to the plan; changing a job keeps it.',
  'jobs.finishedCap':
    'When the plan holds {max} jobs, the oldest finished one is removed first to make room.',
  // Under a finished job's Updated time, and in its details
  'jobs.expiry.soon_one': 'may be removed in {count} day',
  'jobs.expiry.soon_other': 'may be removed in {count} days',
  'jobs.expiry.due': 'awaiting removal',
  'jobs.expiry.soonLong_one':
    'This job may be removed in {count} day unless it changes',
  'jobs.expiry.soonLong_other':
    'This job may be removed in {count} days unless it changes',
  'jobs.expiry.dueLong':
    'Past its keep time: this job is removed at the next change to the plan, unless you change it',
  'jobs.expiry.dueLongNoEdit':
    'Past its keep time: this job is removed at the next change to the plan',
  // A job's state, as the ledger keeps it
  'jobs.state.todo': 'To do',
  'jobs.state.active': 'Active',
  'jobs.state.review': 'Review',
  'jobs.state.done': 'Done',
  'jobs.state.failed': 'Failed',
  'jobs.state.abandoned': 'Abandoned',
  // What the job's agent does now
  'jobs.live.working': 'Working',
  'jobs.live.blocked': 'Waiting for an answer',
  'jobs.live.background': 'Waiting for background work',
  'jobs.live.idle': 'Idle',
  'jobs.live.unread': 'Turn ended, not read yet',
  'jobs.live.gone': 'Agent no longer running',
  'jobs.live.unknown': 'Could not be read',
  // The card
  'jobs.card.openPane': 'Open pane {ref}',
  'jobs.card.commits_one': '{count} commit',
  'jobs.card.commits_other': '{count} commits',
  'jobs.card.files_one': '{count} file changed',
  'jobs.card.files_other': '{count} files changed',
  'jobs.card.filesShort_one': '{count} file',
  'jobs.card.filesShort_other': '{count} files',
  'jobs.card.grants': 'Grants in force',
  'jobs.card.grantCount_one': '{count} grant',
  'jobs.card.grantCount_other': '{count} grants',
  'jobs.card.grantsButton': 'Grants',
  'jobs.card.grantsFor': 'Grants of {title}',
  'jobs.card.edit': 'Edit',
  'jobs.card.editFor': 'Edit {title}',
  'jobs.card.prompt': 'Prompt',
  'jobs.card.note': 'Note',
  'jobs.card.dir': 'Worktree folder',
  'jobs.card.delegated': 'Answered under a grant',
  'jobs.card.history': 'History',
  // The jobs a job waits on (after) that are not done yet. Never "blocked"
  // nor "waiting on you": those are an agent waiting on a dialog
  'jobs.card.waitsOn_one': 'Waits on {count} job',
  'jobs.card.waitsOn_other': 'Waits on {count} jobs',
  'jobs.card.waitsOnFailed_one': '{count} failed or abandoned',
  'jobs.card.waitsOnFailed_other': '{count} failed or abandoned',
  // For a screen reader and as the chip's tooltip; {names}: "Fix login, Hidden"
  'jobs.card.waitsOnNames': 'Waits on: {names}',
  // A question about the job still open (job-card.tsx): it starts only once
  // it is answered or dismissed; {ids}: Q3 Q4
  'jobs.card.waitsOnYou': 'Waits on you',
  'jobs.card.waitsOnYouIds': 'Waits on your answer to {ids}',
  // The unfinished jobs that wait on this one, which its being done lets go on
  'jobs.card.unlocks_one': 'Unlocks {count} job',
  'jobs.card.unlocks_other': 'Unlocks {count} jobs',
  'jobs.card.unlocksNames': 'Unlocks: {names}',
  // For a screen reader, before the workspace's name the card shows
  'jobs.card.workspace': 'In workspace {name}',
  // The chip naming the orchestrator's pane that gave the job: its tooltip,
  // before shell.orchestrator.open
  'jobs.card.assignedBy': 'Assigned by {ref}',
  // The Plan shown for one orchestrator only (its mark was clicked)
  'jobs.owner.chip': 'Orchestrator: {ref}',
  'jobs.owner.clear': 'Show every orchestrator',
  // A job's details (components/job-detail.tsx); {ago}: "3 min ago"
  'jobs.detail.close': 'Close the details',
  'jobs.detail.previous': 'Previous job in the column',
  'jobs.detail.next': 'Next job in the column',
  // Where the job is in its column: "To do · 2 of 8"
  'jobs.detail.place': '{group} · {n} of {total}',
  'jobs.detail.state': 'State',
  'jobs.detail.agent': 'Agent',
  'jobs.detail.branch': 'Branch',
  'jobs.detail.changes': 'Changes',
  'jobs.detail.folder': 'Folder',
  // The job's id, and the line its copy button puts on the clipboard for an
  // agent; the command in it stays as it is in every language
  'jobs.detail.id': 'ID',
  'jobs.detail.copyId': 'Copy ID',
  'jobs.detail.copyIdFor': 'Copy the ID of {title}',
  'jobs.detail.idLine':
    'Termote job {id} ("{title}"); see: termote agents job show {id}',
  'jobs.detail.idCopied': 'Copied',
  'jobs.detail.idCopyFailed': 'Could not copy',
  'jobs.detail.grantsCount': 'Grants · {count}',
  'jobs.detail.priority': 'Priority',
  'jobs.detail.workspace': 'Workspace',
  // Who gave the job: the orchestrator's pane here (its name, else these),
  // or (a machine's job) the Termote whose orchestrator made or started it
  'jobs.detail.assignedBy': 'Assigned by',
  'jobs.detail.assignedByRunning': 'An orchestrator still running',
  'jobs.detail.assignedByGone': 'An orchestrator no longer running',
  'jobs.detail.assignedFromOther': 'An orchestrator on another Termote',
  'jobs.detail.issue': 'Issue',
  // The jobs it waits on, and those that wait on it
  'jobs.detail.waitsOn': 'Waits on',
  'jobs.detail.neededBy': 'Needed by',
  // An id in after the plan no longer has
  'jobs.detail.jobGone': 'A job no longer in the plan',
  // A history line, by its kind
  'jobs.event.created': 'Added',
  'jobs.event.started': 'Started',
  'jobs.event.continued': 'Continued',
  'jobs.event.sent': 'Message sent',
  'jobs.event.read': 'Turn read',
  'jobs.event.answered': 'Dialog answered',
  'jobs.event.delegated': 'Dialog answered under a grant',
  'jobs.event.reported': 'Dialog reported',
  'jobs.event.stopped': 'Turn stopped',
  'jobs.event.diff': 'Changes counted',
  'jobs.event.state': 'State changed',
  'jobs.event.agent': 'Given to an agent',
  'jobs.event.note': 'Note changed',
  'jobs.event.grant': 'Grant given',
  'jobs.event.revoked': 'Grant ended',
  'jobs.event.pr': 'Pull requests attached or detached',
  'jobs.event.ci': 'Checks',
  'jobs.event.ci_sent': 'Failed checks sent to the agent',
  'jobs.event.ci_failed_send': 'Failed checks not sent',
  'jobs.event.review': 'New review',
  'jobs.event.review_sent': 'Reviews sent to the agent',
  'jobs.event.review_failed_send': 'Reviews not sent',
  'jobs.event.priority': 'Priority changed',
  'jobs.event.after': 'Jobs it waits on changed',
  'jobs.event.workspace': 'Workspace changed',
  // Its text: the issue given, or after a minus the one taken away
  'jobs.event.issue': 'Issue changed',
  'jobs.event.deps': 'A job it waited on left the plan',
  // The editor
  'jobs.edit.title': 'Edit {title}',
  'jobs.edit.titleLabel': 'Title',
  'jobs.edit.promptLabel': 'Prompt',
  'jobs.edit.promptHint':
    'What the agent is asked to do. The orchestrator sends it when it starts the job',
  'jobs.edit.noteLabel': 'Note',
  'jobs.edit.stateLabel': 'State',
  'jobs.edit.paneLabel': 'Agent',
  'jobs.edit.paneKeep': 'Keep the agent it has',
  'jobs.edit.paneNone': 'No agent yet',
  'jobs.edit.paneEndsGrants':
    'Giving the job to another agent ends every grant it has',
  'jobs.edit.priorityLabel': 'Priority',
  'jobs.edit.priority.high': 'High',
  'jobs.edit.priority.normal': 'Normal',
  'jobs.edit.priority.low': 'Low',
  // The jobs it waits on: it is ready to start once they are all done
  'jobs.edit.afterLabel': 'Waits on',
  'jobs.edit.afterHint': 'The job is ready to start once each of these is done',
  'jobs.edit.afterSearch': 'Find a job by its title',
  'jobs.edit.afterNone': 'No other unfinished job',
  'jobs.edit.afterNoMatch': 'No job matches',
  'jobs.edit.afterMax': 'A job waits on {max} jobs at most',
  // Beside a job that cannot be picked: it waits on this one already
  'jobs.edit.afterDependent': 'Waits on this job',
  'jobs.edit.workspaceLabel': 'Workspace',
  'jobs.edit.workspaceNone': 'No workspace',
  // A job with an agent or a worktree keeps its workspace
  'jobs.edit.workspaceBound': 'Set when the job started',
  // A GitHub issue of the workspace's repository the job is made from
  'jobs.edit.issueLabel': 'Issue',
  'jobs.edit.issueFrom': 'From issue',
  'jobs.edit.issueChange': 'Other issue',
  'jobs.edit.issueRemove': 'Remove issue {issue}',
  'jobs.edit.issueHint': "The job's agent is told to read this issue first",
  'jobs.edit.issueBound': 'Kept once the job started',
  'jobs.issue.search': 'Search open issues',
  'jobs.issue.loading': 'Reading the issues…',
  'jobs.issue.none': 'No open issue',
  'jobs.issue.noMatch': 'No issue matches',
  'jobs.issue.failed': 'The issues could not be read',
  'jobs.issue.close': 'Close the list',
  // Its author is not an owner, member or collaborator of the repository
  'jobs.issue.stranger': 'outside the repo',
  // Another unfinished job of the workspace has this issue
  'jobs.issue.linked': 'Linked to job {title}',
  'jobs.issue.closed': 'closed',
  // prs: the pull requests that close it, "#7, #8"
  'jobs.issue.closes': 'Closed by {prs} when merged',
  'jobs.issue.missing':
    'No pull request closes issue #{number}: ask the agent to put "Closes {issue}" in its body',
  'jobs.edit.titleEmpty': 'Give the job a title',
  'jobs.edit.titleLong': 'The title is longer than {max} characters',
  'jobs.edit.conflict':
    'The job was changed elsewhere meanwhile. This is how it is now: make your change again',
  'jobs.edit.failed': 'Could not save the job',
  'jobs.edit.save': 'Save',
  'jobs.edit.add': 'Add',
  'jobs.edit.delete': 'Delete',
  'jobs.edit.deleteTitle': 'Delete {title}?',
  'jobs.edit.deleteBody':
    'The job and its history leave the plan. Its agent and worktree stay as they are',
  // The grants
  'jobs.grant.title': 'Grants of {title}',
  'jobs.grant.intro':
    "A grant lets the orchestrator answer one kind of permission dialog of this job's agent for you, until it ends",
  'jobs.grant.cannot':
    'Only a browser signed in with the password, or a fully paired device, gives or ends grants. This browser has neither (no sign-in, or Basic auth)',
  'jobs.grant.active': 'In force',
  'jobs.grant.none': 'No grant is in force',
  'jobs.grant.runLabel': 'Run: {prefix}',
  'jobs.grant.editLabel': 'Edit files in the worktree',
  'jobs.grant.pinnedPane': 'Pinned to the agent in pane {ref}',
  'jobs.grant.pinnedDir': 'Folder: {dir}',
  'jobs.grant.pinnedBoth': 'Pinned to the agent in pane {ref}, folder {dir}',
  'jobs.grant.leftMinutes': 'Ends in {n} min',
  'jobs.grant.leftHours': 'Ends in {n} h',
  'jobs.grant.uses_one': 'used {count} time',
  'jobs.grant.uses_other': 'used {count} times',
  'jobs.grant.revoke': 'End',
  'jobs.grant.revokeName': 'End the grant {label}',
  'jobs.grant.revokeTitle': 'End this grant?',
  'jobs.envConfirm.note_one':
    "The orchestrator's cleanup waits for you: removing the worktree deletes {count} .env file git ignores that the main checkout does not hold the same",
  'jobs.envConfirm.note_other':
    "The orchestrator's cleanup waits for you: removing the worktree deletes {count} .env files git ignores that the main checkout does not hold the same",
  'jobs.envConfirm.myNote_one':
    'Your cleanup waits for one more yes: removing the worktree deletes {count} .env file git ignores that the main checkout does not hold the same',
  'jobs.envConfirm.myNote_other':
    'Your cleanup waits for one more yes: removing the worktree deletes {count} .env files git ignores that the main checkout does not hold the same',
  'jobs.envConfirm.myTabsNote_one':
    'Your cleanup waits for one more yes: removing the worktree closes {count} other tab of its workspace, a shell waiting at its prompt',
  'jobs.envConfirm.myTabsNote_other':
    'Your cleanup waits for one more yes: removing the worktree closes {count} other tabs of its workspace, shells waiting at their prompt',
  'jobs.envConfirm.myBody':
    'They are deleted for good with the worktree. Save any you still need first.',
  'jobs.cleanup.button': 'Finish and clean up',
  'jobs.cleanup.running': 'Cleaning up…',
  'jobs.cleanup.title': 'Finish and clean up this job?',
  'jobs.cleanup.tab': 'Closes the tab {tab} in {workspace}',
  'jobs.cleanup.worktree':
    'Deletes the worktree {dir} for good, with every file in it git ignores (build output, installed packages, local settings)',
  'jobs.cleanup.branch':
    'Deletes the branch {branch} if its pull request is merged, else keeps it',
  'jobs.cleanup.worktreeLeft':
    'Keeps the worktree {dir} (branch {branch}) with every file in it, as this job did not make it',
  'jobs.cleanup.review': 'Marks the job done',
  'jobs.cleanup.unread':
    "The orchestrator has not read the agent's last answer ({ago}). Read it first if you have not.",
  'jobs.cleanup.unreadNoTime':
    "The orchestrator has not read the agent's last answer. Read it first if you have not.",
  'jobs.cleanup.done': 'The job was cleaned up',
  'jobs.cleanup.unanswered':
    'No answer came, and the cleanup may still be going on. Look at the job again in a moment',
  'jobs.cleanup.unsaved':
    'The cleanup went through, but the job could not be saved as done. Mark it done yourself',
  'jobs.cleanup.unsavedFinished':
    "The cleanup went through, but the job's record could not be updated. It may still count as the owner of a worktree made in the same folder later",
  'jobs.envConfirm.review': 'Review files',
  'jobs.envConfirm.dismiss': 'Dismiss',
  'jobs.envConfirm.title': 'Delete these files with the worktree?',
  'jobs.envConfirm.body':
    'They are deleted for good with the worktree, and the job is cleaned up as the orchestrator asked. Save any you still need first.',
  'jobs.envConfirm.confirm': 'Delete and clean up',
  'jobs.envConfirm.done': 'The job was cleaned up',
  'jobs.envConfirm.failed': 'Could not reach the server',
  'jobs.envConfirm.noGrant':
    'Confirm this in the app signed in with the password or a paired device',
  'jobs.envConfirm.tabsNote_one':
    "The orchestrator's cleanup waits for you: removing the worktree closes {count} other tab of its workspace, a shell waiting at its prompt",
  'jobs.envConfirm.tabsNote_other':
    "The orchestrator's cleanup waits for you: removing the worktree closes {count} other tabs of its workspace, shells waiting at their prompt",
  'jobs.envConfirm.alsoFiles_one':
    'It also deletes {count} .env file git ignores that the main checkout does not hold the same',
  'jobs.envConfirm.alsoFiles_other':
    'It also deletes {count} .env files git ignores that the main checkout does not hold the same',
  // A git repository of its own in a folder git ignores. It may be a linked
  // worktree, whose history stays in its own repository
  'jobs.envConfirm.reposNote_one':
    "The orchestrator's cleanup waits for you: removing the worktree deletes {count} git repository of its own, in a folder git ignores",
  'jobs.envConfirm.reposNote_other':
    "The orchestrator's cleanup waits for you: removing the worktree deletes {count} git repositories of their own, in folders git ignores",
  'jobs.envConfirm.myReposNote_one':
    'Your cleanup waits for one more yes: removing the worktree deletes {count} git repository of its own, in a folder git ignores',
  'jobs.envConfirm.myReposNote_other':
    'Your cleanup waits for one more yes: removing the worktree deletes {count} git repositories of their own, in folders git ignores',
  'jobs.envConfirm.alsoRepos_one':
    'It also deletes {count} git repository of its own, in a folder git ignores',
  'jobs.envConfirm.alsoRepos_other':
    'It also deletes {count} git repositories of their own, in folders git ignores',
  'jobs.envConfirm.reposBody':
    'Git repositories or linked worktrees: their files are deleted, and any git history stored inside the deleted folder, commits never pushed included. Termote does not look inside: they may hold .env files too.',
  'jobs.envConfirm.reviewRepos': 'Review details',
  'jobs.envConfirm.reposTitle': 'Delete these with the worktree?',
  'jobs.envConfirm.tabsReposTitle':
    'Close these tabs and delete the rest with the worktree?',
  'jobs.envConfirm.reviewTabs': 'Review tabs',
  'jobs.envConfirm.reviewBoth': 'Review tabs and files',
  'jobs.envConfirm.tabsTitle': 'Close these tabs with the worktree?',
  'jobs.envConfirm.bothTitle':
    'Close these tabs and delete these files with the worktree?',
  'jobs.envConfirm.tabsBody':
    'Each is a shell waiting at its prompt: closing it loses only what it printed. Each is checked again right before it closes, and the cleanup stops at one that runs a program by then.',
  'jobs.envConfirm.closeConfirm': 'Close and clean up',
  'jobs.grant.revoked': 'The grant ended',
  'jobs.grant.new': 'New grant',
  'jobs.grant.kind': 'What it lets the orchestrator answer',
  'jobs.grant.kindBash': 'Run a command',
  'jobs.grant.kindEdit': 'Edit files',
  'jobs.grant.prefix': 'Command prefix',
  'jobs.grant.prefixHint':
    "The prefix names a program and the command you allow, as you would type them: npm test, pnpm run lint, cargo build, go test -run, rg -n. A command the agent asks to run is answered when it is this prefix, or starts with it and a space followed by words that are no option (none starts with -, @, + or /name:). Type the options it needs into the prefix. rg, cat, grep and the other tools read files only inside the job's worktree, or the folder the agent works in when the grant is given",
  'jobs.grant.runsCode':
    'A test, build or script command runs code the agent can edit: pnpm test runs its test files and whatever package.json declares for test, go test the tests of the package. Grant one only when you would let the agent run that code',
  'jobs.grant.problem.empty': 'Type the command prefix',
  'jobs.grant.problem.length': 'The prefix is longer than 200 characters',
  'jobs.grant.problem.chars':
    'Use plain words with one space between them: no quotes, no ; & | $ ( ) { } * ? [ ] ~ \\ ` > < ! # and no tab',
  'jobs.grant.problem.program':
    'This program cannot be granted: only npm, pnpm, yarn, cargo, go, dotnet, pip, vitest, biome and ruff with one of their commands, and rg, grep, ls, cat, head, tail, wc, diff, eslint, jest and pytest. Type its bare name, without a path or .exe',
  'jobs.grant.problem.command':
    'Type the command you allow after the program, spelled out: npm test, cargo build, pip show. After run, the name of the script too (pnpm run lint, not pnpm lint). install and ci take no package name, and npm audit takes no fix. An option before the command is written --x=y',
  'jobs.grant.problem.path':
    'rg, cat, grep and the other tools read only inside the folder the grant keeps (the worktree, or the folder the agent works in): no path starting with / or a drive such as C:, and no ..',
  'jobs.grant.editHint':
    "A file edit under the job's worktree is answered, except for the files no grant ever covers",
  'jobs.grant.editOutsideWorktree':
    "The job's agent works outside the job's worktree now: a grant to edit files covers only the worktree",
  'jobs.grant.editNeedsWorktree':
    'This job has no worktree: a grant to edit files needs one',
  'jobs.grant.editDenied':
    'Never covered: agent settings (.claude/, .codex/, .opencode/, .agents/, .mcp.json, opencode.json, CLAUDE.md, AGENTS.md), .git, .cargo/, package.json, lockfiles, Makefile, justfile, CI pipelines, .env files, git hooks (.lefthook/, lefthook.yml, lefthook-local.yml, .husky/, .githooks/, the folder core.hooksPath names), editor settings (.vscode/, .idea/), .github/workflows/, .github/actions/ and node_modules/',
  'jobs.grant.duration': 'For',
  'jobs.grant.untilDone': 'Until the job ends (24 h at most)',
  'jobs.grant.forMinutes': '{n} minutes',
  'jobs.grant.forHours_one': '{count} hour',
  'jobs.grant.forHours_other': '{count} hours',
  'jobs.grant.give': 'Give the grant',
  'jobs.grant.given': 'The grant is in force',
  'jobs.grant.noAgent':
    'A new grant needs the job to be unfinished and given to a running agent',
  'jobs.grant.failed': 'Could not change the grants',
  'jobs.grant.kindCI': 'Send failed checks',
  'jobs.grant.ciLabel': 'Send failed checks to the agent',
  'jobs.grant.ciHint':
    'When a pull request of the job fails its checks on a new commit, the server tells the agent its number and how to read the failed checks while the agent is at rest, up to {count} times. It never sends a check’s name, which someone else may have written, and never a pull request from another repository.',
  'jobs.grant.rounds': 'sent {used} of {most} times',
  'jobs.grant.kindReview': 'Send reviews',
  'jobs.grant.reviewLabel': 'Send new reviews to the agent',
  'jobs.grant.reviewHint':
    'When a pull request of the job gets a new review on its latest commit that asks for changes or comments, the server tells the agent the pull request’s number, how many reviews it has and how to read them while the agent is at rest, up to {count} times. Only the reviews of people with a say in the repository and of the bots picked here count. The server never sends a review’s text or who wrote it, but the agent then reads every comment of the pull request, whoever wrote it. The pull request’s author answering a thread is no new review.',
  'jobs.grant.bots': 'Review bots whose reviews count',
  'jobs.grant.botsNone':
    'No review bot seen on the job’s pull requests yet: type one’s login to add it',
  'jobs.grant.botAdd': 'A review bot’s GitHub login',
  'jobs.grant.botAddButton': 'Add',
  'jobs.grant.botInvalid': 'That is not a GitHub login',
  'jobs.grant.botTooMany': 'Up to {count} bots',
  'jobs.grant.botsOf': 'Bots: {bots}',
  'jobs.review.count_one': '{count} review',
  'jobs.review.count_other': '{count} reviews',
  'jobs.review.notCounted_one': '{count} not counted',
  'jobs.review.notCounted_other': '{count} not counted',
  'jobs.review.send': 'Send the new reviews to the agent',
  'jobs.review.autoSent': 'Reviews sent on their own: {prs}',
  'jobs.ci.title': 'Pull requests',
  'jobs.ci.none': 'No pull request for the job’s branch yet',
  'jobs.ci.checked': 'Checked {ago}',
  'jobs.ci.refresh': 'Check again',
  'jobs.ci.refreshing': 'Checking…',
  'jobs.ci.send': 'Send the failed checks to the agent',
  'jobs.ci.sendAgain': 'Sent · send again',
  'jobs.ci.sending': 'Sending…',
  'jobs.ci.sent': 'Sent to the agent',
  'jobs.ci.queued': 'The agent is working: it reads them when it is done',
  'jobs.ci.failed': 'Could not do that',
  'jobs.ci.autoSent': 'Sent on their own: {prs}',
  'jobs.ci.count_one': '{count} PR',
  'jobs.ci.count_other': '{count} PRs',
  'jobs.ci.chipLabel': 'Pull requests {numbers}: {state}',
  'jobs.ci.worst.fail': 'checks failed',
  'jobs.ci.worst.pending': 'checks running',
  'jobs.ci.worst.open': 'open',
  'jobs.ci.worst.draft': 'draft',
  'jobs.ci.worst.merged': 'all merged',
  'jobs.ci.state.open': 'Open',
  'jobs.ci.state.merged': 'Merged',
  'jobs.ci.state.closed': 'Closed',
  'jobs.ci.state.draft': 'Draft',
  'jobs.ci.checks.pending': 'checks running',
  'jobs.ci.checks.pass': 'checks passed',
  'jobs.ci.checks.fail': 'checks failed',
  'jobs.ci.checks.none': 'no checks',
  'jobs.ci.attached': 'attached',
  'jobs.ci.notFound': 'attached, but no pull request of that number was found',
  'jobs.ci.foreign': 'from another repository: never sent on its own',
  'jobs.ci.open': 'Open pull request {pr}',
  'jobs.ci.detach': 'Detach',
  'jobs.ci.detachName': 'Detach pull request #{n}',
  'jobs.ci.attach': 'Attach',
  'jobs.ci.attachLabel': 'Attach a pull request by its number',
  'jobs.ci.attachInvalid': 'A pull request number is a whole number from 1',
  'jobs.ci.allMerged':
    'Every pull request is merged or closed. Set the job done when you are happy with it, then remove its worktree from the workspace’s worktrees.',
  'jobs.ci.setDone': 'Set done',
  // The orchestrators' questions above the columns (overview-asks.tsx);
  // {ref}: the pane that asked, {id}: the question's id (Q3)
  'jobs.asks.title': 'Waiting on you',
  'jobs.asks.from': 'Asked from {ref}',
  'jobs.asks.outdated':
    'Termote on this machine is too old to keep the orchestrator’s questions. Update it to answer them here',
  'jobs.asks.about': 'About',
  'jobs.asks.aboutMachine': 'About job {job} on {machine}',
  'jobs.asks.choices': 'Choices for {id}',
  'jobs.asks.answerLabel': 'Your answer to {id}',
  'jobs.asks.send': 'Send',
  'jobs.asks.sendFor': 'Send the answer to {id}',
  'jobs.asks.sent': 'Sent',
  'jobs.asks.queued': 'Sent; the agent reads it when it is ready',
  'jobs.asks.recorded':
    'Answer kept; it is typed in for the agent once it is at rest',
  'jobs.asks.failed': 'Could not send the answer',
  // Dismissing a question: confirmed on its card, nothing typed to the
  // orchestrator
  'jobs.asks.dismiss': 'Dismiss',
  'jobs.asks.dismissFor': 'Dismiss {id}',
  'jobs.asks.dismissConfirm':
    'Dismiss {id}? The agent that asked is told you chose not to answer it.',
  'jobs.asks.dismissConfirmGone':
    'Dismiss {id}? The agent that asked is no longer running; it is told if its conversation comes back.',
  'jobs.asks.dismissCancel': 'Cancel',
  'jobs.asks.dismissed': '{id} dismissed',
  'jobs.asks.dismissFailed': 'Could not dismiss the question',
  'jobs.asks.gone':
    'The agent that asked is no longer running; an answer is kept for it if its conversation comes back to that pane',
  // A review: files of a job's worktree to approve or send back with a
  // note; {path}: one of them
  'jobs.asks.review.files': 'Files to review for {id}',
  'jobs.asks.review.viewer': '{path}, read only',
  'jobs.asks.review.unpreviewable': 'This file cannot be shown here',
  'jobs.asks.review.readFailed': 'Could not read the file',
  'jobs.asks.review.note': 'A note for the agent (needed to request changes)',
  'jobs.asks.review.noteLabel': 'Your note on {id}',
  'jobs.asks.review.changed':
    'These files changed since the agent asked: {files}. Read them again; the agent asks again about the new version',
  'jobs.asks.review.approve': 'Approve',
  'jobs.asks.review.changes': 'Request changes',
  // Only a browser signed in with the password or a paired device answers
  // a review: never a server without sign-in, nor a command
  'jobs.asks.review.signIn':
    'Only a browser signed in to Termote answers a review; sign in to approve or request changes',
  // Answers and dismissals not typed in for the agent yet
  'jobs.asks.delivery.title': 'On their way to the agent',
  'jobs.asks.delivery.pending': 'answered; typed in once the agent is at rest',
  'jobs.asks.delivery.dismissedPending':
    'dismissed; the agent is told once it is at rest',
  'jobs.asks.delivery.failed':
    'answered, but it could not be typed in for the agent; tell it in its terminal',
  // A view-only device: how many, and their ids, never what they ask
  'jobs.asks.viewOnly_one':
    '{count} question waits on a device with full access',
  'jobs.asks.viewOnly_other':
    '{count} questions wait on a device with full access',
  'jobs.asks.more_one': 'Show {count} more question',
  'jobs.asks.more_other': 'Show {count} more questions',
  'jobs.asks.less': 'Show only the first',
  'jobs.asks.scrollMore': 'Scroll to the questions below',
  'jobs.asks.hide': 'Hide for now',
  'jobs.asks.show_one': 'Show {count} question',
  'jobs.asks.show_other': 'Show {count} questions',
  // The ? button of the Plan and the sheet it opens: how an agent fills the
  // Plan once the termote-orchestrator skill is installed
  'jobs.setup.open': 'How the Plan gets filled',
  'jobs.setup.title': 'Let an agent fill the Plan',
  'jobs.setup.intro':
    'New job adds a job now. With the orchestrator skill, a Claude Code or Codex agent plans the work and hands the jobs to your panes.',
  'jobs.setup.fromTermote': 'From Termote',
  'jobs.setup.asPlugin': 'As a plugin',
  'jobs.setup.claude': 'Claude Code',
  'jobs.setup.codex': 'Codex',
  'jobs.setup.oneWay':
    'Pick one way, not both: with both, the agent sees the skill twice.',
  'jobs.setup.where': 'Run the commands on the machine that runs Termote.',
  'jobs.setup.native':
    'The orchestrator needs Termote running natively (termote start). In a container, termote agents is not supported.',
  'jobs.setup.docs': 'Orchestrator guide',
  // {command}: the line the button copies
  'jobs.setup.copy': 'Copy {command}',
  // A job's run: what Termote starts for it on its own once approved
  'jobs.check.title': 'Check',
  'jobs.check.running': 'Termote checks its work',
  'jobs.check.slot': 'Its check waits for a free slot',
  'jobs.check.slotSince':
    'Waits for a free slot, asked {ago}: other heavy commands run now',
  'jobs.check.pending': 'Its turn ended: Termote checks it next',
  'jobs.check.waiting': 'Runs once its agent says the work is done',
  'jobs.check.held': 'Waits: Automation is off, or a question is open',
  'jobs.check.none': 'Did not run',
  'jobs.check.passed': 'Passed',
  'jobs.check.failed': 'Did not pass',
  'jobs.check.stopped': 'Stopped: have a look at it',
  'jobs.check.rounds': 'Its agent was told {count} of {most} times',
  'jobs.check.error.check_failed': 'The check commands failed',
  'jobs.check.error.check_timed_out':
    'The check commands ran past their timeout',
  'jobs.check.error.not_committed':
    'The agent left changes out of its commits, or made none',
  'jobs.check.error.no_mark':
    'Its agent stopped without saying that the work is done',
  'jobs.check.error.agent_stopped': 'Its agent said that it cannot go further',
  'jobs.check.error.agent_gone': 'Its agent is gone',
  'jobs.check.error.agent_interrupted': "Its agent's turn was stopped",
  'jobs.check.error.session_live':
    'Its agent was resumed by hand, so Termote left it to you',
  'jobs.check.error.prompt_not_sent': 'Its prompt was not sent',
  'jobs.check.error.nudge_failed': 'Termote could not type into its pane',
  'jobs.check.error.check_interrupted':
    'The check was cut short too many times',
  'jobs.check.error.branch_changed':
    'The worktree is on another branch or history than its job started on',
  'jobs.check.error.worktree_gone': 'Its worktree is gone',
  'jobs.check.error.check_submodules':
    'A repository with submodules, or with too many files to look for them, is not checked',
  'jobs.check.error.unapproved': 'The approval ended while it was at work',
  'jobs.check.error.check_no_room':
    'No slot was free for an hour, so the check did not run',
  'jobs.check.error.other': 'Reason: {code}',
  'jobs.run.title': 'Run on its own',
  // {kind}: the agent's name; {mode}: its permission mode
  'jobs.run.summary': '{kind}, mode {mode}',
  'jobs.run.from': 'from {base}',
  'jobs.run.noSetup': 'without the worktree setup',
  'jobs.run.starting': 'Termote is starting its agent',
  'jobs.run.dialogClosed':
    "Termote stopped: its agent's trust dialog was closed. Try again to start it once more",
  'jobs.run.tabLeft':
    'Termote stopped: the tab it opened for a failed start may still be open, and it could not tell it from another. Try again once you have looked at your tabs',
  'jobs.run.worktreeLeft':
    'Termote stopped: the worktree it made could not be removed after a failed start, so it is left for you. Try again once you have looked at it',
  'jobs.run.gaveUp_one':
    'Termote stopped after {count} failed start. Try again once the cause is fixed',
  'jobs.run.gaveUp_other':
    'Termote stopped after {count} failed starts. Try again once the cause is fixed',
  'jobs.run.promptPending':
    'Its agent started; Termote sends the prompt once the agent is at rest',
  'jobs.run.started': 'This job has an agent already',
  'jobs.run.unsupported':
    'This server cannot start this agent on its own (its terminal backend or system)',
  'jobs.run.approved':
    'Approved. Termote starts it while Automation is on and the machine has room',
  // The one start of an approval of a mode that loosens was made
  'jobs.run.used':
    'Your approval was for one start, already made. Approve it again to start it once more',
  // Said after "Your approval was for one start…" when a failed start left
  // something behind
  'jobs.run.leftTab':
    'The tab it opened may still be open, and Termote could not tell it from another: look at your tabs first',
  'jobs.run.leftWorktree':
    'The worktree it made could not be removed and is left for you: look at it first',
  // What an approval allows besides Automation; {command}: a CLI command
  'jobs.run.cliStart':
    'Approving also lets an orchestrator start this job as shown here, with {command}, even while Automation is off.',
  // Said after it for a job that goes on from checked ones
  'jobs.run.cliStartAfter':
    'It starts only once the jobs before it let it, from their work.',
  'jobs.run.once':
    'As the mode loosens permissions, each approval is good for one start, by Automation or an orchestrator.',
  'jobs.run.changed': 'Changed since you approved it. Approve it again',
  // {path}: the folder a run without a worktree works in
  'jobs.run.folder': 'Runs in {path}',
  'jobs.run.folderApproved':
    'You approved it for {path}. It starts only there, unless you approve it again',
  'jobs.run.waiting': 'Waits for your approval',
  // {reason}: a jobs.run.waits sentence
  'jobs.run.approvedWaits': 'Approved, but it cannot start yet: {reason}',
  'jobs.run.cannotYet': 'Cannot start yet: {reason}',
  // What an approved job waits for, then what to do about it, by the server's
  // code (server/job_start_wait.go)
  'jobs.run.waits.run_no_workspace':
    'No workspace of its repository is open. Open the repository in one',
  'jobs.run.waits.run_no_folder':
    'The panes of its workspace are in different folders. Put them all in the folder it is to run in',
  'jobs.run.waits.workspace_elsewhere':
    'Its workspace is no longer in its repository. Bring its first pane back there, or move the job to a workspace of the repository',
  'jobs.run.waits.checkout_closed':
    'The main checkout of its repository, where it works, is not open in a workspace. Open it in one',
  'jobs.run.waits.folder_moved':
    'Its workspace is in another folder than the one you approved. Bring it back, or approve it again',
  // {reason}: a jobs.run.error sentence
  'jobs.run.lastError': 'Last failure: {reason}',
  'jobs.card.startFailed': 'Start failed: {reason}',
  // Why a start or a resume failed, then what to do about it, by the code the
  // server recorded (server/job_failure.go); said after one of the two above
  'jobs.run.error.run_no_folder':
    'The panes of its workspace are in different folders, so Termote cannot tell where it starts. Put them all in the folder you approved, or give the run a worktree',
  'jobs.run.error.tab_open_failed':
    'The terminal backend did not open a tab. Check that it runs and the workspace is still open',
  'jobs.run.error.pane_other_folder':
    "The new terminal opened in another folder than the job's. Check that the folder is still there and that no shell startup file changes folder",
  'jobs.run.error.pane_not_shown':
    'The new terminal did not show in time. The machine may be busy: try again once it has room',
  'jobs.run.error.tab':
    "Termote could not open a tab in the workspace's folder. Check that the workspace is open and its panes are in the repository's folder",
  'jobs.run.error.snapshot':
    'Termote could not read the panes. Check that the terminal backend runs',
  'jobs.run.error.no_workspace':
    'No workspace the job can start in is open. Open its repository in one: its main checkout, for the job of a schedule or a trigger without a branch',
  'jobs.run.error.run_mismatch':
    'The job is no longer in the workspace the start asked for. Start it again in the workspace it is in now',
  'jobs.run.error.worktree':
    'Termote could not make or open its worktree. Check that its branch name is free and its base exists, and that the backend can make worktrees',
  'jobs.run.error.worktree_left':
    'The worktree it made could not be removed after a failed start. Look at it, then try again',
  'jobs.run.error.tab_left':
    'The tab it opened may still be open, and Termote cannot tell it from another. Look at your tabs, then try again',
  'jobs.run.error.mode':
    'This server cannot start that agent in that mode. Choose another mode for the run',
  'jobs.run.error.start':
    "Termote could not type the agent's command into the new terminal. Check that a shell is ready there, then try again",
  'jobs.run.error.start_exited':
    'The agent exited right after it started. Run it once in a terminal there to see why: it may not be installed or signed in',
  'jobs.run.error.start_timeout':
    'The agent did not show in time. Run it once in a terminal there to see what it waits for',
  'jobs.run.error.ended':
    'The job was ended while its agent was starting. Set it to do again to start it',
  'jobs.run.error.unapproved':
    'Its approval ended while it was starting, or its workspace went to another folder than the one approved. Bring the workspace back, or approve it again (or save its schedule or trigger again)',
  'jobs.run.error.abandoned':
    'The start was cut short, as when Termote restarts. Try again',
  'jobs.run.error.dialog_closed':
    "The agent's trust or folder dialog was closed. Try again once you can answer it",
  'jobs.run.error.chain_base_missing':
    'The commit it goes on from is no longer in the repository. Bring that commit back, or change what the job waits on',
  'jobs.run.error.chain_branch_exists':
    'A branch with its name exists already. Remove or rename that branch, or give the job another one',
  'jobs.run.error.chain_base_other':
    'Its worktree did not start at the commit of the job before. Look at the branch it made, then try again',
  'jobs.run.error.base_fetch_failed':
    'The base branch could not be fetched from GitHub. Check the network, that gh is signed in on the server, and that the branch exists there',
  'jobs.run.error.base_fetch_config':
    "The repository's own git config sets http options or rewrites the URL, or that config and your own together have too many http and remote settings to check, so Termote fetches nothing there. Remove those settings",
  'jobs.run.error.ci_gh_missing':
    'gh, the GitHub CLI, is not installed on the server. Install it there',
  'jobs.run.error.ci_gh_auth':
    'gh is not signed in on the server. Run gh auth login there',
  'jobs.run.error.ci_no_repo':
    "The job's folder is not a GitHub repository gh is signed in to. Check its remote, and gh auth status on the server",
  'jobs.run.error.session_not_found':
    'The session of its agent is no longer in its folder, so it could not be resumed. Start the work again as a new job',
  'jobs.run.error.dir':
    'The folder its agent worked in is gone or not allowed, so it could not be resumed. Bring the folder back',
  'jobs.run.error.resume':
    "Termote could not open its agent's session again. Resume it yourself from the session history",
  'jobs.run.error.bind':
    'The agent started, but Termote did not find its session. Look at its tab before you try again',
  'jobs.run.error.resume_unsupported':
    'Its agent is gone and cannot be resumed on this server. Start the job again',
  'jobs.run.error.agent_gone':
    'Its agent left before the prompt was sent. Start the job again',
  'jobs.run.error.prompt_not_approved':
    'The run changed after its approval, so the prompt was not sent. Look at the job and approve it again',
  'jobs.run.error.run_prompt_hidden':
    'The prompt has characters you would not see. Write it without them, then approve the job again',
  'jobs.run.error.prompt_too_long':
    "The prompt is too long with Termote's note in front of it. Shorten it",
  'jobs.run.error.delivered_not_submitted':
    "The prompt is in the agent's input box but was not submitted. Submit it in the terminal",
  'jobs.run.error.input_has_draft':
    "The agent's input box held other text, so the prompt was not sent. Send or clear that text in the terminal",
  'jobs.run.error.input_not_ready':
    'The agent could not take the prompt. See what its terminal shows',
  'jobs.run.error.input_busy':
    'Another message to the agent was still being sent. Send it the prompt in the terminal',
  'jobs.run.error.partial_paste':
    "Only a part of the prompt reached the agent's input box. Clear it in the terminal",
  'jobs.run.error.paste_not_confirmed':
    "The prompt did not show in the agent's input box. See what its terminal shows",
  'jobs.run.error.agent_blocked':
    'The agent waits for an answer to a dialog. Answer it in the terminal',
  'jobs.run.error.agent_unavailable':
    'The agent did not answer when the prompt was sent. See what its terminal shows',
  // A code this version does not know
  'jobs.run.error.other': 'code {code}',
  'jobs.run.loosens':
    "This mode loosens the agent's permissions. A worktree is no boundary: the agent can write outside it, read ~/.ssh, change Termote's job list or type into other panes.",
  'jobs.run.noResume':
    'If its agent exits while an answer waits for it, the job goes back to To do: this server cannot resume it',
  'jobs.run.promptStart': 'The prompt Termote sends begins with:',
  'jobs.run.hiddenChars_one':
    'The prompt has {count} character you would not see. It is marked here with its code',
  'jobs.run.hiddenChars_other':
    'The prompt has {count} characters you would not see. They are marked here with their codes',
  'jobs.run.bangLines_one':
    '{count} line starts with "!": an agent may run such a line as a shell command',
  'jobs.run.bangLines_other':
    '{count} lines start with "!": an agent may run such a line as a shell command',
  // {machine}: the label of the machine open, whose job this is
  'jobs.run.onMachine': 'Its agent starts on {machine}',
  'jobs.run.signIn':
    'To approve a run on {machine}, sign in on the Termote that opened this page',
  'jobs.run.checkSwitch': "Run the repository's check once the agent is done",
  'jobs.run.checkCommands':
    "Once the agent has committed its work, Termote runs these commands in the job's worktree, for {minutes} min at most:",
  'jobs.run.checkWarning':
    "They run with your account's rights on code the agent wrote, with nobody watching, and outside the agent's sandbox and permission mode",
  'jobs.run.approve': 'Approve',
  'jobs.run.retry': 'Try again',
  'jobs.run.failed': 'Could not reach the server',
  // Termote's own fixed note to an agent it starts on its own, read only;
  // {v}: its version
  'jobs.preamble.title': "Termote's note to the agent (version {v})",
  'jobs.preamble.why':
    'Termote adds this to every job it starts on its own: no one is at the screen, so the agent asks its questions with termote agents ask add. It is not part of what you approve.',
  'jobs.preamble.system':
    'It goes to the agent as instructions of its own, beside the prompt',
  'jobs.preamble.prefix': 'It goes before the prompt',
  'jobs.preamble.skippedSlash':
    'Not sent: the prompt starts with a "/" command, which must come first',
  'jobs.event.run': 'Run',
  'jobs.event.check': 'Check',
  // A save without an answer, once the list was read again
  'jobs.save.missing':
    'No answer, and the change is not there. Try again: nothing is saved twice',
  'jobs.save.unknown':
    'No answer: it is not known whether this was saved. Try again: nothing is saved twice',
  'jobs.save.savedBefore':
    'An earlier try was saved. Saving now changes it to what is here',
  // The schedules: a job added at the times a cron expression names
  'jobs.schedules.title': 'Schedules',
  'jobs.schedules.withTriggers': 'Schedules and pull request triggers',
  'jobs.schedules.new': 'New schedule',
  'jobs.schedules.none':
    'No schedule yet. A schedule adds a job at the times you set, and Termote starts its agent while Automation is on.',
  'jobs.schedules.readFailed': 'Could not read the schedules again',
  'jobs.schedules.readOnly':
    'A newer Termote saved the schedules: update it to change them',
  'jobs.schedules.userOnly':
    'Only a browser signed in to the Termote that opened this page saves a schedule or runs a missed one',
  // {repo}: the repository's folder; {cron}: its expression; {timezone}: its zone
  'jobs.schedules.when': '{repo} · {cron} · {timezone}',
  'jobs.schedules.next': 'Next run: {time}',
  'jobs.schedules.off': 'Off: no run is added',
  'jobs.schedules.last': 'Last run: {time}',
  'jobs.schedules.latest': 'Latest job:',
  // {title}: the schedule's title
  'jobs.schedules.switch': 'Run {title} on schedule',
  'jobs.schedules.editLabel': 'Edit {title}',
  'jobs.schedules.deleteLabel': 'Delete {title}',
  'jobs.schedules.busy':
    'A run is still to do or under way: the next one is skipped',
  'jobs.schedules.unapproved':
    'Not approved as it is now: open it and save it to approve it again',
  'jobs.schedules.unsupported':
    'This server cannot start this agent on its own',
  'jobs.schedules.repoClosed':
    'No workspace of {repo} is open: its runs are missed until one is',
  // Only other worktrees of its repository are open
  'jobs.schedules.checkoutClosed':
    'Its runs work in {path}, and no workspace is open there: they are missed until one is',
  'jobs.schedules.loosens': "Its mode loosens the agent's permissions",
  'jobs.schedules.stale_one':
    '{count} finished job of this schedule is past the {keep} it keeps. Open it to remove it:',
  'jobs.schedules.stale_other':
    '{count} finished jobs of this schedule are past the {keep} it keeps. Open them to remove them:',
  'jobs.schedules.missed.late_one':
    '{count} run did not start ({time}): the machine slept or Termote was off',
  'jobs.schedules.missed.late_other':
    '{count} runs did not start, the last at {time}: the machine slept or Termote was off',
  'jobs.schedules.missed.repoClosed_one':
    '{count} run did not start ({time}): no workspace it can run in was open',
  'jobs.schedules.missed.repoClosed_other':
    '{count} runs did not start, the last at {time}: no workspace they can run in was open',
  'jobs.schedules.missed.failed_one':
    '{count} run did not start ({time}): its job could not be made',
  'jobs.schedules.missed.failed_other':
    '{count} runs did not start, the last at {time}: their job could not be made',
  'jobs.schedules.missed.title_one': 'A scheduled run was missed',
  'jobs.schedules.missed.title_other': '{count} schedules missed runs',
  'jobs.schedules.missed.run': 'Run now',
  'jobs.schedules.missed.skip': 'Skip',
  'jobs.schedules.deleteTitle': 'Delete the schedule {title}?',
  'jobs.schedules.deleteBody':
    'No more runs are added. The jobs it made stay in the plan.',
  'jobs.schedules.delete': 'Delete',
  'jobs.schedules.failed': 'Could not reach the server',
  'jobs.schedules.proposals': 'Proposed by an agent',
  'jobs.schedules.proposal.expires': 'Expires {time}',
  'jobs.schedules.proposal.from': 'Proposed from another Termote',
  'jobs.schedules.proposal.open': 'Review',
  'jobs.schedules.proposal.dismiss': 'Dismiss',
  'jobs.schedules.proposal.openLabel': 'Review the proposed schedule {title}',
  'jobs.schedules.proposal.dismissLabel':
    'Dismiss the proposed schedule {title}',
  'jobs.schedules.form.newTitle': 'New schedule',
  'jobs.schedules.form.editTitle': 'Edit {title}',
  'jobs.schedules.form.proposalTitle': 'Proposed schedule',
  'jobs.schedules.form.turnOn':
    'This schedule is not approved as it is now. Check it: saving approves it and turns it on. Until then nothing changes.',
  'jobs.schedules.form.turnOff':
    'This schedule is not approved as it is now. Check it: saving approves it and turns it off. Until then nothing changes.',
  'jobs.schedules.form.proposalHint':
    'An agent proposed this schedule. Nothing runs until you save it.',
  // {machine}: the label of the machine open
  'jobs.schedules.form.onMachine':
    '{machine} keeps this schedule and runs its agent',
  'jobs.schedules.form.titleLabel': 'Title',
  'jobs.schedules.form.workspaceLabel': 'Workspace',
  'jobs.schedules.form.workspacePick': 'Pick an open workspace',
  // {repo}: the folder of the schedule's repository, open nowhere now
  'jobs.schedules.form.workspaceKeep': 'Keep {repo} (not open now)',
  'jobs.schedules.form.workspaceHint':
    'A git repository. The schedule keeps the repository, and runs in a workspace of it open then: one in its main checkout, for a schedule without a branch.',
  'jobs.schedules.form.cronLabel': 'When (cron)',
  'jobs.schedules.form.cronHint':
    'Five fields: minute, hour, day of month, month, day of week. 0 9 * * 1-5 is 9:00 on weekdays.',
  'jobs.schedules.form.timezoneLabel': 'Time zone',
  'jobs.schedules.form.timezoneDevice': 'This device',
  'jobs.schedules.form.preview': 'Next runs',
  'jobs.schedules.form.previewLoading': 'Reading the next runs…',
  // {reason}: the server's sentence on what is wrong with the expression
  'jobs.schedules.form.invalid': 'Not valid: {reason}',
  'jobs.schedules.form.promptLabel': 'Prompt',
  'jobs.schedules.form.kindLabel': 'Agent',
  'jobs.schedules.form.modeLabel': 'Permission mode',
  'jobs.schedules.form.branchLabel': 'Worktree branch (optional)',
  // Above the prompt's lines that have them, each one marked as ⟨U+XXXX⟩
  'jobs.schedules.form.hiddenChars_one':
    'The prompt has {count} character you cannot see in the field. The agent would get it too; it is marked here:',
  'jobs.schedules.form.hiddenChars_other':
    'The prompt has {count} characters you cannot see in the field. The agent would get them too; they are marked here:',
  'jobs.schedules.form.branchHint':
    "Each run makes a worktree on this name with the run's time added. Empty: runs in the repository's main checkout, never in another worktree.",
  'jobs.schedules.form.baseLabel': 'From (optional)',
  'jobs.schedules.form.setupLabel': 'Run the worktree setup',
  'jobs.schedules.form.keepLabel': 'Jobs to keep',
  'jobs.schedules.form.keepHint':
    'Finished jobs beyond this many are offered for cleanup (1 to 50)',
  'jobs.schedules.form.keepInvalid':
    'Jobs to keep is a whole number from 1 to 50',
  'jobs.schedules.form.approves':
    'Saving approves it: at each time Termote adds a job and starts its agent with this prompt and mode, while Automation is on.',
  'jobs.schedules.form.save': 'Save and approve',
  'jobs.schedules.form.changed':
    'This schedule changed while you edited it. Your changes are kept; this is how it is now:',
  'jobs.schedules.form.changedOn': 'on',
  'jobs.schedules.form.changedOff': 'off',
  'jobs.schedules.form.changedReplace': 'Save mine over it next',
  // The Plan's pull request triggers (components/overview-pr-triggers.tsx,
  // pr-trigger-edit-sheet.tsx)
  'jobs.prTriggers.title': 'Pull request triggers',
  'jobs.prTriggers.new': 'New trigger',
  'jobs.prTriggers.none':
    'No trigger yet. A trigger adds a job for each new pull request of the authors you name, into the branch you name',
  'jobs.prTriggers.readFailed': 'Could not read the triggers again',
  'jobs.prTriggers.readOnly':
    'A newer Termote saved the triggers: they can be read here, not changed',
  'jobs.prTriggers.userOnly':
    'Only a browser signed in to the Termote that opened this page saves or turns on a trigger',
  'jobs.prTriggers.failed': 'Could not reach the server',
  'jobs.prTriggers.authors': 'Authors: {logins}',
  'jobs.prTriggers.reviewers': 'Reviewers: {logins}',
  'jobs.prTriggers.base': 'Into {base}',
  'jobs.prTriggers.switch': 'Add jobs for the pull requests of {title}',
  'jobs.prTriggers.editLabel': 'Edit {title}',
  'jobs.prTriggers.deleteLabel': 'Delete {title}',
  'jobs.prTriggers.off': 'Off: no job is added',
  'jobs.prTriggers.lastPoll': 'Pull requests read: {time}',
  'jobs.prTriggers.notPolled': 'Pull requests not read yet',
  'jobs.prTriggers.error': 'The last read failed: {reason}',
  'jobs.prTriggers.prs': 'Pull requests {title} added jobs for',
  'jobs.prTriggers.pr': '#{number}',
  'jobs.prTriggers.prRound': '#{number}, round {round}',
  'jobs.prTriggers.waiting': 'its job waits for a workspace of the repository',
  'jobs.prTriggers.jobGone': 'its job was removed',
  'jobs.prTriggers.repoClosed':
    'No workspace of {repo} is open: its jobs wait until one is',
  'jobs.prTriggers.checkoutClosed':
    'Its jobs run in {path}, and no workspace is open there: they wait until one is',
  'jobs.prTriggers.unapproved':
    'Not approved as it is: save it again to approve it',
  'jobs.prTriggers.unsupported':
    'This server cannot start its agent on its own',
  'jobs.prTriggers.loosens': "Its mode loosens the agent's permissions",
  'jobs.prTriggers.deleteTitle': 'Delete the trigger {title}?',
  'jobs.prTriggers.deleteBody':
    'No new job is added. The jobs it added stay in the Plan.',
  'jobs.prTriggers.delete': 'Delete',
  'jobs.prTriggers.legacyDropped':
    'Triggers of the older review kind were removed by this Termote: create them again here, with a prompt of your own',
  'jobs.prTriggers.legacyDismiss': 'Dismiss',
  'jobs.prTriggers.proposals': 'Draft triggers',
  'jobs.prTriggers.proposalsOn': 'Draft triggers on {machine}',
  'jobs.prTriggers.proposal.from': 'Proposed from another Termote',
  'jobs.prTriggers.proposal.pane': 'Proposed from pane {pane}',
  'jobs.prTriggers.proposal.cli': 'Proposed with the termote command',
  'jobs.prTriggers.proposal.expires': 'expires {time}',
  'jobs.prTriggers.proposal.open': 'Review',
  'jobs.prTriggers.proposal.openLabel': 'Review the draft trigger {title}',
  'jobs.prTriggers.proposal.dismiss': 'Dismiss',
  'jobs.prTriggers.proposal.dismissLabel': 'Dismiss the draft trigger {title}',
  'jobs.prTriggers.matches.show': 'See matching pull requests',
  'jobs.prTriggers.matches.showLabel': 'See the pull requests {title} matches',
  'jobs.prTriggers.matches.reading': 'Reading GitHub…',
  'jobs.prTriggers.matches.title': 'Matching pull requests',
  'jobs.prTriggers.matches.none': 'No open pull request matches',
  'jobs.prTriggers.matches.opened': 'opened {time}',
  'jobs.prTriggers.matches.draft': 'draft',
  'jobs.prTriggers.matches.more':
    'Only the 100 newest open pull requests were read',
  'jobs.prTriggers.matches.note':
    'This is to check the conditions: a trigger only takes pull requests opened after you save it, and nothing was added.',
  'jobs.prTriggers.matches.noteSaved':
    'This is to check the conditions, and nothing was added. Saving can add jobs for some of these: a saved trigger takes pull requests opened since it was made, last turned on, or given another base or repository.',
  'jobs.prTriggers.form.proposalGone':
    'The draft was dismissed or expired. Save again to make the trigger from what is here.',
  'jobs.prTriggers.form.tooOld':
    'This Termote is older and cannot check the accounts shown. Update it, then reload this page.',
  'jobs.prTriggers.form.reviewersTooOld':
    'This Termote is older and does not know reviewers: it would add jobs for pull requests that ask nobody you named. Nothing was saved. Update it, then reload this page.',
  'jobs.prTriggers.form.proposalTitle': 'Draft trigger',
  'jobs.prTriggers.form.turnOn':
    'This trigger is not approved as it is now. Check it: saving approves it and turns it on. Until then nothing changes.',
  'jobs.prTriggers.form.turnOff':
    'This trigger is not approved as it is now. Check it: saving approves it and turns it off. Until then nothing changes.',
  'jobs.prTriggers.form.proposalHint':
    'An agent proposed this trigger for {repo}. Nothing runs until you save it.',
  'jobs.prTriggers.form.accounts': 'Accounts on GitHub',
  'jobs.prTriggers.form.account': '@{login} is account {id}',
  'jobs.prTriggers.form.accountNone': '@{login}: no such GitHub account',
  'jobs.prTriggers.form.accountBot': 'bot',
  'jobs.prTriggers.form.reviewerAccounts': 'Reviewers on GitHub',
  'jobs.prTriggers.form.reviewersFirst':
    'See which account each login is before saving a trigger with reviewers',
  'jobs.prTriggers.form.accountsReading': 'Reading the accounts from GitHub…',
  'jobs.prTriggers.form.accountsCheck': 'Check the accounts',
  'jobs.prTriggers.form.accountsFirst':
    'An agent wrote these logins: see which account each one is before saving',
  'jobs.prTriggers.form.newTitle': 'New pull request trigger',
  'jobs.prTriggers.form.editTitle': 'Edit {title}',
  'jobs.prTriggers.form.onMachine':
    '{machine} keeps this trigger, reads GitHub with its own gh and runs the agent',
  'jobs.prTriggers.form.titleLabel': 'Title',
  'jobs.prTriggers.form.workspaceLabel': 'Workspace',
  'jobs.prTriggers.form.workspacePick': 'Pick an open workspace',
  'jobs.prTriggers.form.workspaceKeep': 'Keep {repo} (not open now)',
  'jobs.prTriggers.form.workspaceHint':
    'A git repository on GitHub. Its new pull requests are read with gh.',
  'jobs.prTriggers.form.authorsLabel': 'Authors',
  'jobs.prTriggers.form.authorsHint':
    'GitHub logins, separated by commas or spaces. Each is kept by its account id: a login someone takes later is not matched.',
  'jobs.prTriggers.form.reviewersLabel': 'Reviewers (optional)',
  'jobs.prTriggers.form.reviewersHint':
    'GitHub logins. When you name some, a pull request gets its first job only while at least one of them is asked to review it. Only people asked directly count, not teams. Later rounds do not check it again: GitHub drops a reviewer from the request once their review is in.',
  'jobs.prTriggers.form.reviewersInvalid': 'Name at most 50 reviewers',
  'jobs.prTriggers.form.baseLabel': 'Base branch',
  'jobs.prTriggers.form.baseHint':
    'Only pull requests into this branch add a job. A job with a worktree starts it from this branch, fetched from GitHub.',
  'jobs.prTriggers.form.baseMissing':
    'Name the branch the pull requests go into',
  'jobs.prTriggers.form.drafts': 'Take draft pull requests too',
  'jobs.prTriggers.form.rereview':
    'Add a job again when new commits are pushed',
  'jobs.prTriggers.form.quietLabel': 'Quiet minutes',
  'jobs.prTriggers.form.roundsLabel': 'Rounds at most',
  'jobs.prTriggers.form.roundsHint':
    'A new round starts once no commit came for this many minutes (1 to 1440) and the round before is over, up to this many rounds (1 to 20)',
  'jobs.prTriggers.form.promptLabel': 'Prompt',
  'jobs.prTriggers.form.promptHint':
    'Termote puts the pull request in place of each variable below. {{ and }} write a brace.',
  'jobs.prTriggers.form.vars': 'Variables',
  'jobs.prTriggers.form.insertVar': 'Insert {name}',
  'jobs.prTriggers.form.var.pr': 'the number of the pull request',
  'jobs.prTriggers.form.var.head': 'its latest commit (40 characters)',
  'jobs.prTriggers.form.var.head7': 'its latest commit, short',
  'jobs.prTriggers.form.var.repo': 'its repository, owner/name',
  'jobs.prTriggers.form.var.base': 'the branch it goes into',
  'jobs.prTriggers.form.var.author': "its author's login",
  'jobs.prTriggers.form.var.round': 'the round: 1, then 2 after new commits',
  'jobs.prTriggers.form.var.url': 'its link on GitHub',
  'jobs.prTriggers.form.preview': 'Preview, for pull request #42',
  'jobs.prTriggers.form.branchHint':
    'Each job makes a worktree from {base}, on this name with the pull request, the round and the job added: {example}',
  'jobs.prTriggers.form.branchNone':
    "Empty: each job runs in the repository's main checkout, never in another worktree",
  'jobs.prTriggers.form.setupRisk':
    'The setup may copy secrets, such as .env files, into the worktree, where the agent reads text of other people',
  'jobs.prTriggers.form.riskReads':
    'The agent reads the pull request, its comments too, and people outside your team can write those',
  'jobs.prTriggers.form.riskRuns':
    "When what it runs checks out the pull request, or runs its tests or a build, it runs the author's code",
  'jobs.prTriggers.form.riskSecrets':
    'The worktree setup may copy secrets, such as .env files, where the agent reads that text',
  'jobs.prTriggers.form.riskAuthors': 'Name only authors you trust',
  'jobs.prTriggers.form.approves':
    'Saving approves it: for each new pull request of these authors into this branch, Termote adds a job and starts its agent with this prompt and mode, while Automation is on.',
  'jobs.prTriggers.form.approvesReviewers':
    'Saving approves it: for each new pull request of these authors into this branch that asks one of these reviewers, Termote adds a job and starts its agent with this prompt and mode, while Automation is on.',
  'jobs.prTriggers.form.invalid': 'Not valid: {reason}',
  'jobs.prTriggers.form.noRepo':
    'A trigger reads the pull requests of a git repository: pick an open workspace',
  'jobs.prTriggers.form.authorsInvalid': 'Name 1 to 50 GitHub logins',
  'jobs.prTriggers.form.roundsInvalid':
    'Quiet minutes is a whole number from 1 to 1440, rounds from 1 to 20',
  'jobs.prTriggers.form.changed':
    'This trigger changed while you edited it. Your changes are kept; this is how it is now:',
  'jobs.prTriggers.form.changedOn': 'on',
  'jobs.prTriggers.form.changedOff': 'off',
  'jobs.prTriggers.form.changedReplace': 'Save mine over it next',
  'jobs.prTriggers.form.save': 'Save and approve',
  // Jobs that go on from one another once their check passed, and their
  // approval in one go
  'jobs.chain.switch': 'Run right after the job before passes its check',
  'jobs.chain.switchHint':
    'It starts from the commit that passed, without waiting for you to mark that job done',
  'jobs.chain.open': 'Approve the chain',
  // For a screen reader; {title}: the first job of the chain
  'jobs.chain.openFor': 'Approve the chain of {title}',
  'jobs.chain.count_one': '{count} job',
  'jobs.chain.count_other': '{count} jobs',
  'jobs.chain.title': 'Approve the chain',
  'jobs.chain.intro':
    'These jobs wait on one another and start in this order. Approving covers what each one shows here',
  'jobs.chain.repo': 'Repository: {path}',
  'jobs.chain.allSwitch': 'Go on once the check passes',
  'jobs.chain.allSwitchHint':
    'Each job is checked, and the next one starts from the commit that passed. Nobody reads the work in between. Off: a job starts once you mark those before it done',
  'jobs.chain.noCheck':
    'The repository has no check commands, so no job can go on from a check',
  'jobs.chain.noCheckOpen': 'Set up check commands',
  'jobs.chain.noWorktree':
    'It has no worktree, so it cannot go on from a check: it waits until the jobs before it are done',
  // {names}: the jobs it waits on
  'jobs.chain.afterCheck': 'Starts once these pass their check: {names}',
  'jobs.chain.afterDone':
    'Starts once these are done: {names}. An orchestrator can change this order without asking you again',
  'jobs.chain.checked': 'Its work is checked once its agent is done',
  // {count} jobs approved in one go; risky: those with a mode that loosens
  // permissions or with check commands
  'jobs.chain.approve_one': 'Approve {count} job',
  'jobs.chain.approve_other': 'Approve {count} jobs',
  'jobs.chain.risky_one': '{count} with looser permissions or check commands',
  'jobs.chain.risky_other': '{count} with looser permissions or check commands',
  'jobs.chain.blocked':
    'The chain is approved all at once, and these jobs cannot be approved yet:',
  // {title}: a job; {reason}: a sentence on what keeps it from its approval
  'jobs.chain.blockedJob': '{title}: {reason}',
  'jobs.chain.derived':
    'A schedule or a trigger made it, so it is approved with that one, not here',
  // Another job, prompt or setting than when the sheet opened
  'jobs.chain.changed':
    'The chain changed while you were reading it. Read the jobs above again before you approve them',
  'jobs.chain.changedRead': 'I have read it',
  // {shas}: commits
  'jobs.chain.keptFrom':
    'Also starts from the work of jobs removed since: {shas}',
  'jobs.chain.tooMany': 'At most {most} jobs are approved at once',
  'jobs.chain.allApproved': 'Every job here is approved or has started',
  'jobs.chain.none': 'No job of this chain is left to do',
  'jobs.chain.onMachine': 'Their agents start on {machine}',
  // {sha}: a commit; {title}: the job whose work it is
  'jobs.chain.startedFrom': 'Started from {sha}, the work of {title}',
  // A job the others wait on whose work was not found good
  'jobs.chain.let': 'Let the next jobs go on',
  'jobs.chain.letWhy_one':
    '{count} job waits for you: no check passed on the work of this one as it is now',
  'jobs.chain.letWhy_other':
    '{count} jobs wait for you: no check passed on the work of this one as it is now',
  // Termote cannot tell whether the check that passed still counts
  'jobs.chain.letWhyUnread_one':
    '{count} job waits for you: Termote cannot tell whether the check of this one still counts',
  'jobs.chain.letWhyUnread_other':
    '{count} jobs wait for you: Termote cannot tell whether the check of this one still counts',
  'jobs.chain.letTitle': 'Let the next jobs go on?',
  'jobs.chain.letText':
    'This marks the job done, though no check passed. These jobs go on from its branch as it is now, each once it is approved and waits for nothing else:',
  // Its check passed, but it has other work since
  'jobs.chain.letTextPassed':
    'This marks the job done, though its check does not cover its work as it is now. These jobs go on from its branch as it is now, or, when its worktree is gone, from the commit that passed, each once it is approved and waits for nothing else:',
  'jobs.chain.letTextUnread':
    'This marks the job done, though Termote cannot tell whether its check still counts. These jobs go on from its branch as it is now, or, when its worktree is gone, from the commit that passed, each once it is approved and waits for nothing else:',
  // It has no worktree
  'jobs.chain.letTextNoTree':
    'This marks the job done. It has no worktree, so Termote does not know which commit its work is at: each of these jobs starts from its own base, and may lack work of this one that is not merged there yet. Each starts once it is approved and waits for nothing else:',
  'jobs.wait.done': 'Waits until {title} is done',
  'jobs.wait.failed': '{title} failed or was abandoned: decide what comes next',
  'jobs.wait.check': 'Waits for the check of {title}',
  'jobs.wait.check_failed':
    'The check of {title} did not pass: read its work, then let the next jobs go on',
  'jobs.wait.user': 'Nobody checked {title}: let the next jobs go on yourself',
  'jobs.wait.merge':
    'Waits for you to merge {title}: no single commit holds all the work it goes on from. After a squash merge, turn off “Run right after the job before passes its check”',
  'jobs.wait.changed':
    'The work of {title} changed since its check passed: it has to be checked again, or let the next jobs go on from it as it is now',
  'jobs.wait.unread':
    'Termote cannot read the agent or the worktree of {title} now, so it does not know whether its check still counts',
  'jobs.wait.repo':
    'The commit of {title} that passed is not in this job’s repository, and Termote did not keep which one it is in: take {title} off what this job waits on, or turn off “Run right after the job before passes its check”',
  'jobs.wait.removed': 'a job removed since',
  'jobs.card.checkPassed': 'Check passed',
  'jobs.card.checkFailed': 'Check did not pass',
  'jobs.card.checkStopped': 'Check stopped',
  'jobs.run.baseMissing':
    'Termote stopped: the commit it goes on from is no longer in the repository',
  'jobs.run.branchExists':
    'Termote stopped: a branch with its name exists already. Remove or rename that branch, or give the job another one, then try again',
  'jobs.run.baseOther':
    'Termote stopped: its worktree did not start at the commit of the job before. Look at the branch it made, then try again',
}
