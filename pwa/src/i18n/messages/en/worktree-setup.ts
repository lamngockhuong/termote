// The worktree setup of a repository: its form, the agent's proposal, the
// state and log of each run (components/worktree-setup-*.tsx)
export default {
  // The button in the worktree dialog that opens the form
  'worktree.open': 'Worktree setup',
  'worktree.sheet.title': 'Worktree setup',
  // {name}: the repository
  'worktree.sheet.repo': 'Repository <name></name>',
  'worktree.sheet.reading': 'Reading the worktree setup…',
  'worktree.sheet.intro':
    'Runs in each worktree Termote makes for this repository: files are copied and linked first, then the setup commands run there. The teardown commands run before Termote removes it.',
  'worktree.sheet.readOnly':
    'A newer Termote saved this setup. Update Termote on this machine to change it.',
  'worktree.sheet.noGrant':
    'Only a browser signed in with the password, or a full paired device, can change this setup.',
  'worktree.sheet.herdrPlugin':
    'The Herdr plugin lamngockhuong.worktree-setup is on: it also runs in every new worktree.',
  'worktree.sheet.herdrRepoConfig':
    'This repository has a .herdr-worktree.toml, so its commands may run twice.',
  'worktree.sheet.save': 'Save',
  'worktree.sheet.saved': 'Worktree setup saved',
  'worktree.sheet.removeSetup': 'Remove setup',
  'worktree.sheet.removeTitle': 'Remove the worktree setup of {repo}?',
  'worktree.sheet.removeBody':
    'New worktrees get no copies, links or commands. Worktrees already made keep what they have.',
  'worktree.sheet.removed': 'Worktree setup removed',
  'worktree.sheet.failed': 'Could not save the worktree setup',
  'worktree.sheet.fixFirst': 'Fix the marked items first',
  'worktree.sheet.problems':
    'The server refused some items: they are marked below',
  // A 409: another device changed the setup since it was read
  'worktree.sheet.conflict':
    'This setup was changed on another device. Compare and choose which to keep.',
  'worktree.sheet.conflictGone':
    'This setup was removed on another device. Save yours again, or keep it removed.',
  'worktree.sheet.keepMine': 'Keep mine',
  'worktree.sheet.useTheirs': 'Use the saved one',
  'worktree.sheet.theirs': 'Saved now',
  'worktree.sheet.mine': 'Yours',
  // The lists
  'worktree.field.copy': 'Files to copy',
  'worktree.field.copyHelp':
    'Copied from the main checkout when the worktree lacks them, e.g. .env.local. Paths relative to the checkout.',
  'worktree.field.symlink': 'Symlinks',
  'worktree.field.symlinkHelp':
    "Linked to the main checkout's file or folder, e.g. node_modules.",
  'worktree.field.symlinkWarning':
    "An agent working in the worktree can change the main checkout's files through a symlink.",
  // {items}: the linked node_modules folders, comma-separated
  'worktree.field.symlinkInstalled':
    "A setup command installs packages into {items}: through the symlink it changes the main checkout's dependencies to the new branch's. With pnpm's shared store an install in each worktree is cheap, so consider not linking it.",
  'worktree.field.setup': 'Setup commands',
  'worktree.field.setupHelp':
    'Run in order in the new worktree, with a shell. They must be safe to run again: Rerun setup runs them again.',
  'worktree.field.teardown': 'Teardown commands',
  'worktree.field.teardownHelp':
    'Run in the worktree before Termote removes it. Make them safe to run twice: a failed teardown never stops the remove.',
  'worktree.field.commandsWarning':
    "Commands run the branch's code with your rights. For a branch you do not know, prefer flags such as --ignore-scripts (npm ci --ignore-scripts).",
  'worktree.field.check': 'Check commands',
  'worktree.field.checkHelp':
    "Run in a job's worktree, in order, for a job you turn the check on for, once its agent says it is done, e.g. pnpm test. All must exit 0. Nothing runs them in other worktrees.",
  'worktree.field.checkWarning':
    'They run what the agent just wrote, tests and scripts included, with your rights and nobody watching.',
  'worktree.field.setupTimeout': 'Setup timeout (minutes, 1–60)',
  'worktree.field.teardownTimeout': 'Teardown timeout (minutes, 1–30)',
  'worktree.field.checkTimeout': 'Check timeout (minutes, 1–60)',
  'worktree.field.none': 'None',
  'worktree.field.addPlaceholderPath': 'A path, e.g. .env.local',
  'worktree.field.addPlaceholderCommand': 'A command, e.g. pnpm install',
  // {field}: the list's name
  'worktree.field.addLabel': 'Add to {field}',
  'worktree.field.add': 'Add',
  'worktree.field.remove': 'Remove {item}',
  'worktree.field.up': 'Move {item} up',
  'worktree.field.down': 'Move {item} down',
  'worktree.field.path': 'Commands run with this PATH',
  'worktree.field.copyPath': 'Copy PATH',
  'worktree.field.pathCopied': 'Copied',
  'worktree.field.pathCopyFailed': 'Could not copy',
  // File suggestions: names only, never contents
  'worktree.suggest.button': 'Suggest ignored files',
  'worktree.suggest.filter': 'Filter ignored files',
  'worktree.suggest.reading': 'Reading the ignored files…',
  'worktree.suggest.none': 'No ignored file found',
  'worktree.suggest.truncated':
    'There are more files than shown: filter to narrow the list',
  'worktree.suggest.failed': 'Could not read the ignored files',
  'worktree.suggest.hint': 'Tick a file to copy it into each new worktree',
  // Why an item cannot be saved
  'worktree.check.empty': 'Empty',
  'worktree.check.tooLong': 'Too long',
  'worktree.check.hidden': 'Has a control or hidden character',
  'worktree.check.badChar': 'Has \\ or :',
  'worktree.check.absolute': 'Use a path relative to the checkout',
  'worktree.check.emptyPart': 'Has an empty or . part',
  'worktree.check.outside': 'Goes outside the checkout (..)',
  'worktree.check.git': 'Is in .git',
  'worktree.check.oneLine': 'Must be one line',
  'worktree.check.spaces':
    'Has a space other than the plain one, or more than 8 in a row',
  'worktree.check.twice': 'Listed twice',
  'worktree.check.tooMany': 'Too many items',
  'worktree.check.range': 'Out of range',
  'worktree.check.overlap':
    'Inside another copied or linked item, or holds one',
  'worktree.check.server': 'The server refused it',
  // The agent's proposal
  'worktree.proposal.bar': 'An agent proposes a worktree setup for {repo}',
  // {machine}: the machine open in the page, whose agent proposed it
  'worktree.proposal.barMachine':
    'An agent on {machine} proposes a worktree setup for {repo}',
  'worktree.proposal.onMachine':
    'This setup is for {machine}: its commands run there.',
  'worktree.proposal.review': 'Review',
  'worktree.proposal.dismiss': 'Dismiss',
  'worktree.proposal.title': 'Proposed worktree setup',
  'worktree.proposal.intro':
    "What the agent proposes, beside the setup now. Nothing changes until you apply it. Read every command: they run in this repository's worktrees with your rights.",
  'worktree.proposal.stale':
    'The setup changed since the agent proposed this. Ask the agent to propose again.',
  'worktree.proposal.gone': 'This proposal was replaced or expired.',
  'worktree.proposal.noGrant':
    'Only a browser signed in with the password, or a full paired device, can apply it.',
  'worktree.proposal.apply': 'Apply',
  'worktree.proposal.applied': 'Worktree setup applied',
  'worktree.proposal.failed': 'Could not apply the proposal',
  'worktree.proposal.dismissFailed': 'Could not dismiss the proposal',
  'worktree.proposal.reading': 'Reading the proposal…',
  'worktree.diff.field': 'Field',
  'worktree.diff.before': 'Now',
  'worktree.diff.after': 'Proposed',
  'worktree.diff.added': 'added',
  'worktree.diff.removed': 'removed',
  'worktree.diff.minutes': '{n} min',
  // A run's state; {kind}: Setup or Teardown, {state}: the state
  'worktree.run.setup': 'Setup',
  'worktree.run.teardown': 'Teardown',
  'worktree.run.check': 'Check',
  'worktree.run.chip': '{kind}: {state}',
  'worktree.state.running': 'running',
  'worktree.state.ok': 'done',
  'worktree.state.okWarnings_one': 'done with warnings ({count} refused)',
  'worktree.state.okWarnings_other': 'done with warnings ({count} refused)',
  'worktree.state.failed': 'failed',
  'worktree.state.failedExit': 'failed (exit {code})',
  'worktree.state.timeout': 'timed out',
  'worktree.state.stopped': 'stopped',
  'worktree.state.interrupted': 'interrupted',
  'worktree.run.log': 'Log',
  'worktree.run.setupLogFor': 'Setup log of {name}',
  'worktree.run.teardownLogFor': 'Teardown log of {name}',
  'worktree.run.rerun': 'Rerun setup',
  'worktree.run.rerunFor': 'Rerun the setup of {name}',
  'worktree.run.rerunNote':
    'Only copies missing files; setup commands must be safe to run again.',
  'worktree.run.rerunStarted': 'Setup started again',
  'worktree.run.rerunFailed': 'Could not run the setup again',
  // After a create: the setup runs in the new worktree
  'worktree.run.started': 'Setting up worktree {name}…',
  'worktree.run.ended': 'Worktree {name}: {run}',
  // A remove with a teardown
  'worktree.remove.teardown_one':
    'Its teardown runs first (up to {count} minute). You can close this and follow it in the list.',
  'worktree.remove.teardown_other':
    'Its teardown runs first (up to {count} minutes). You can close this and follow it in the list.',
  'worktree.remove.running': 'Running the teardown, then removing {name}…',
  'worktree.remove.done': 'Worktree {name} removed. {run}',
  // The log of one run, as plain text
  'worktree.log.setup': 'Setup log',
  'worktree.log.teardown': 'Teardown log',
  'worktree.log.check': 'Check log',
  'worktree.log.reading': 'Reading the log…',
  'worktree.log.empty': 'The log is empty',
  'worktree.log.failed': 'Could not read the log',
  'worktree.log.reload': 'Reload',
}
