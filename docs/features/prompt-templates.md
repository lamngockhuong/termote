---
title: "Prompt templates"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-16
---

# Prompt templates

A prompt template is a name and a text kept on the server, shared by every device signed in to it,
and inserted into an agent's Chat draft when needed. The text can hold four variables, filled in a
dialog before the text goes into the draft. Nothing is ever sent for the user: the filled text waits
in the message box. Templates are made and changed in Settings, and exported to or imported from a
JSON file.

Related: [chat-view.md](chat-view.md), [settings.md](settings.md),
[settings-export-and-proposals.md](settings-export-and-proposals.md),
[device-pairing.md](device-pairing.md), [machines.md](machines.md),
[command-palette-and-shortcuts.md](command-palette-and-shortcuts.md).

## Where it is reached

| Entry point                                       | Who                                               | Source                                                                                                      |
| ------------------------------------------------- | ------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| Settings → Prompt templates                       | Any device; view-only lists and exports           | `pwa/src/components/settings-modal.tsx#PromptTemplatesSection`                                              |
| Templates button beside the Chat message box      | Full-access device with a Chat composer           | `pwa/src/components/chat-composer.tsx#extras`, picker `pwa/src/components/chat-composer.tsx#TemplatePicker` |
| `/` list of the Chat composer, after the commands | Full-access device, `/` at the start of the draft | `pwa/src/components/chat-composer.tsx#refreshPrompts`, `#templateMatches`                                   |
| Command palette, commands list                    | Desktop; disabled without a Chat composer         | `pwa/src/components/command-palette.tsx#CommandPalette`, `#items`                                           |
| Picker's _Manage templates_ / _Create_ button     | Where the composer can open Settings              | `pwa/src/components/template-picker.tsx#Sheet`, `pwa/src/components/chat-composer.tsx#TemplatePicker`       |

Every entry point shows only when the snapshot says the server keeps templates (`caps.templates`,
`server/mux.go#Caps.Templates`, `#registerMuxRoutes`; `pwa/src/App.tsx#SettingsModal`,
`#CommandPalette`, `#App`). The server sets it when its templates store opened
(`server/serve.go#buildServerWith`).

## Behaviour

### The shared copy in the PWA

The PWA keeps one copy of the templates for the whole app, tied to the server's `instanceId`;
another server, `caps.templates` turning off, or a sign-out (here or elsewhere) drops it
(`pwa/src/hooks/use-prompt-templates.ts#setTemplatesServer`, `#forget`,
`pwa/src/hooks/use-local-sessions.ts#applySnapshot`). Each place that shows templates reads them
again as it opens: the picker, the `/` list, the palette and Settings
(`pwa/src/components/template-picker.tsx#OpenPicker`,
`pwa/src/components/chat-composer.tsx#refreshPrompts`,
`pwa/src/components/command-palette.tsx#listTemplates`, `#refreshPrompts`,
`pwa/src/components/prompt-templates-section.tsx#PromptTemplatesSection`). Only the latest read
lands, so a read started before a write never brings back what the write changed
(`pwa/src/hooks/use-prompt-templates.ts#refreshTemplates`). After each write the list is read again
(`pwa/src/hooks/use-prompt-templates.ts#saved`).

Templates are listed by name, case-insensitive first, then as written, on the server and in the PWA
(`server/template_store.go#sortedTemplates`, `pwa/src/hooks/use-prompt-templates.ts#compare`,
`#byName`).

### Making, changing and deleting

1. **New template** opens the editor with a name field and a text area; the name field takes the
   focus (`pwa/src/components/prompt-templates-section.tsx#PromptTemplatesSection`,
   `pwa/src/components/template-editor.tsx#Sheet`).
2. Under the text, a size line shows _KiB used of 16 KiB_, red past the limit, and one button per
   variable puts `{{name}}` at the caret (`pwa/src/components/template-editor.tsx#insertVariable`,
   `#TemplateEditor`).
3. **Save** checks the name and text in the browser first (the same rules as the server) and marks
   the field at fault; then the server checks again and its answer is final
   (`pwa/src/components/template-editor.tsx#save`,
   `pwa/src/utils/prompt-templates.ts#templateProblem`).
4. **Edit** on a row opens the same editor with the template; the save sends the `updated` time read
   (`pwa/src/components/template-editor.tsx#save`,
   `server/template_routes.go#registerTemplateRoutes`).
5. **Delete** asks for confirmation, with Delete as the default action
   (`pwa/src/components/prompt-templates-section.tsx#PromptTemplatesSection`).

When another device changed the template since it was read, the server refuses with `conflict` and
returns the template as it is now (`server/template_store.go#current`). The editor then offers
**Load theirs** (their name and text replace the fields) or **Keep mine** (saves over theirs); when
it was deleted meanwhile, **Save as new** (`pwa/src/components/template-editor.tsx#TemplateEditor`).
A delete refused with `conflict` asks again with the template as it is now, Cancel as the default; a
delete of a template already gone reports it deleted
(`pwa/src/components/prompt-templates-section.tsx#remove`, `#PromptTemplatesSection`).

Every write, from any process on the same state dir, takes `templates.lock` (waiting at most 2
seconds, then `busy`) and reads the file again before changing it, so two servers never write back a
stale list (`server/template_store.go#templateStore.change`, `#templatesLockWait`). `updated` always
moves forward, even when the clock did not (`server/template_store.go#templateStore.stamp`).

### Variables

The four variables are `{{file}}`, `{{selection}}`, `{{branch}}` and `{{input}}`
(`pwa/src/utils/prompt-templates.ts#VARIABLES`, `#VARIABLE`). Each counts once, in order of first
appearance; an unknown `{{name}}` stays as typed, and a value holding `{{input}}` or `$&` is not
read again (`pwa/src/utils/prompt-templates.ts#templateVariables`, `#fillTemplate`). Starting values
(`pwa/src/utils/resolve-template-vars.ts#knownTemplateValues`):

| Variable        | Starting value                                                                                                                                                        |
| --------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `{{file}}`      | The path, relative to the Files root, of the file tab shown in the pane's Files view (`pwa/src/hooks/use-files.ts#FileTab.root`, `#FileTab.path`, `#FilesState.dirs`) |
| `{{selection}}` | What the terminal has selected now, else the selection last kept for the pane (`pwa/src/utils/resolve-template-vars.ts#knownTemplateValues`)                          |
| `{{branch}}`    | The Changes view's branch, else the Herdr worktree group's branch, else read from the server's git status; never `(detached)`                                         |
| `{{input}}`     | Empty                                                                                                                                                                 |

The server read for the branch fills the field only if the user has not typed in it
(`pwa/src/components/template-fill-dialog.tsx#TemplateFillDialog`,
`pwa/src/utils/resolve-template-vars.ts#fetchBranch`).

### Inserting

A pick from any entry point goes to one fill dialog that App mounts; a new pick replaces a waiting
one (`pwa/src/utils/template-fill-request.ts#TemplateFill`, `pwa/src/App.tsx#TemplateFillDialog`).

- The picker searches names: a word of the name starting with the query, or the name without spaces
  starting with the query without spaces, case aside; arrows and Enter pick
  (`pwa/src/utils/prompt-templates.ts#matchTemplates`,
  `pwa/src/components/template-picker.tsx#onKeyDown`).
- In the `/` list templates come after the commands. The first command is highlighted; with no
  command, no row is, so Enter does what it did. Arrows reach a template, then Enter or Tab picks it
  (`pwa/src/components/chat-composer.tsx#listKey`, `#chosen`, `#at`, `#onKeyDown`). The filled text
  replaces the typed `/name` (`pwa/src/components/chat-composer.tsx#pickTemplate`,
  `#suggestionShown`).
- The palette first shows the Chat, then asks for the fill
  (`pwa/src/components/command-palette.tsx#templateReason`, `#runTemplate`).

A template that no longer exists shows a notice and the list is read again. A template without
variables goes into the draft at once. Otherwise the dialog opens with **Your text** (`{{input}}`)
first when the template uses it, and the first field takes the focus
(`pwa/src/components/template-fill-dialog.tsx#fields`, `#TemplateFillDialog`), each other field
saying where its value came from, a live preview and a size line; **Insert** or Ctrl/Cmd+Enter puts
the text in the draft, Cancel leaves the draft unchanged
(`pwa/src/components/template-fill-dialog.tsx#TemplateFillDialog`, `#Sheet`). The dialog closes
without inserting when the pane moves, goes away, or its agent changes
(`pwa/src/components/template-fill-dialog.tsx#after`, `#now`, `#gone`); the text goes only to the
agent the pane had when picked (`pwa/src/utils/template-fill-request.ts#TemplateFill.agent`).

### Export and import

- **Export** saves `termote-templates-YYYY-MM-DD.json` holding `{v: 1, templates: [{name, text}]}`,
  unindented; disabled with no template (`pwa/src/utils/prompt-templates.ts#exportFile`,
  `pwa/src/components/prompt-templates-section.tsx#exportAll`, `#PromptTemplatesSection`).
- **Import…** reads a file of at most 4 MB, checks it in the browser (JSON, `v` 1, 1 to 100 entries,
  each valid, no two names alike), then asks the server for a dry run
  (`pwa/src/components/prompt-templates-section.tsx#onFile`,
  `pwa/src/utils/prompt-templates.ts#ParsedImport`, `#parseImport`,
  `server/template_routes.go#registerTemplateRoutes`).
- A confirmation lists the names it adds and the ones it replaces, and says an import cannot be
  undone (`pwa/src/components/prompt-templates-section.tsx#PromptTemplatesSection`).
- A name already there (case-insensitive) is replaced and keeps its id; any other is added. The
  import is one write or nothing (`server/template_store.go#templateStore.importPlan`,
  `#templateStore.preview`, `#templateStore.importAll`).
- When the replaced names differ from the preview's, the server refuses with `import_changed`; the
  PWA says so, runs the dry run again and asks again
  (`server/template_store.go#templateStore.importAll`,
  `pwa/src/components/prompt-templates-section.tsx#runImport`).

## States

| State       | When                                           | Shown                                                                                                                                                                                                                            |
| ----------- | ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Unavailable | The state dir could not hold the store         | No entry point; the routes answer 503 `templates_unavailable` (`server/serve.go#buildServerWith`, `server/template_routes.go#registerTemplateRoutes`)                                                                            |
| Loading     | First read, nothing yet                        | Skeleton lines in the picker (`pwa/src/components/template-picker.tsx#Sheet`)                                                                                                                                                    |
| Empty       | Read, no template                              | `settings.templates.none`, `chat.picker.none`                                                                                                                                                                                    |
| Read failed | The read failed, nothing loaded                | `settings.templates.readFailed`, `chat.picker.readFailed`                                                                                                                                                                        |
| Read only   | The file was written by a newer format version | Listed, no Edit/Delete/New/Import; `settings.templates.newer` (`server/template_store.go#templatesFormat`, `#templateStore.reloadLocked`, `pwa/src/components/prompt-templates-section.tsx#canWrite`, `#PromptTemplatesSection`) |

## Permissions

| Role                | May                                                | May not                                                                                                                                                                                                      |
| ------------------- | -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Full-access device  | Read, make, change, delete, import, export, insert | -                                                                                                                                                                                                            |
| View-only device    | Read and export in Settings                        | Write (403 `view_only`, `server/template_routes.go#registerTemplateRoutes`, `server/auth_role.go#requireWriteRole`); insert: palette rows disabled (`pwa/src/components/command-palette.tsx#templateReason`) |
| Another site's page | -                                                  | Read: refused (`server/template_routes.go#registerTemplateRoutes`); write: refused by `writeGuard` (same-site JSON, `server/guard.go#writeGuard`)                                                            |

Templates belong to the server, not a user or device: every device of the server sees and changes
the same list (`server/template_store.go#templateStore`). A machine's templates are reached through
its proxy (`docs/security-invariants/machines.md#security-invariants-machines`).

## Validation and messages

Server rules (`server/template_store.go#validateTemplate`, `#hiddenRune`), mirrored in the browser
(`pwa/src/utils/prompt-templates.ts#HIDDEN`):

- Name trimmed, 1 to 64 characters; text 1 byte to 16 KB, line breaks stored as `\n`.
- No control characters (the text keeps tab and newline) and no characters that show nothing: format
  characters except the zero-width joiners, tag characters, the variation selectors supplement. The
  editor names the code point and its place (`settings.templates.textHidden`).
- At most 100 templates; names unique case-insensitively (`server/template_store.go#findName`,
  `#templateStore.create`).
- Body limits: 40 KB a template, 100 × 40 KB an import, else 413 `too_large`
  (`server/template_store.go#templateBody`, `#templateImportBody`,
  `server/template_routes.go#decodeTemplateBody`).

Error codes and their messages (`server/template_store.go#errTemplatesUnavailable`,
`pwa/src/utils/prompt-templates.ts#templateErrorText`): `name_taken`, `too_many`, `invalid_template`
(with `field`), `duplicate_name` (with `index`), `conflict` (with `template`), `not_found`,
`newer_format`, `view_only`, `templates_unavailable`, `busy`, `too_large`, `import_changed`;
anything else is a logged 500 with no OS text (`server/template_routes.go#writeTemplateError`). An
import error names the entry as _Template n_
(`pwa/src/components/prompt-templates-section.tsx#importErrorText`). Message keys:
`settings.templates.*` (`pwa/src/i18n/messages/en/settings.ts#settings.templates.intro`),
`chat.fill.*`, `chat.picker.*`.

## Data touched

`<stateDir>/templates/templates.json` (`{v, templates: [{id, name, text, created, updated}]}`) and
`templates.lock` beside it; the dir must be private and not a symlink, and a file that cannot be
read is never overwritten (`server/main.go#runServe`, `server/cli.go#cli.stateDir`,
`server/template_store.go#promptTemplate`). Ids are 16 lowercase hex digits
(`server/template_store.go#newTemplateID`, `#validTemplateID`). The browser keeps the list in memory
only; selections used for `{{selection}}` are not saved by this feature. The store reads a file of
at most 16 MiB (`server/template_store.go#maxTemplatesRead`, `#templateStore.readLocked`) and
removes leftover `.templates-<16 hex>.part` files when it opens
(`server/template_store.go#templatePartRe`, `#newTemplateStore`).

## Known limits

- A template's text may fill to more than 16 KB in the dialog; the size line turns red but
  **Insert** stays enabled (`pwa/src/components/template-fill-dialog.tsx#text`, `#bytes`,
  `#tooLong`, `#TemplateFillDialog`).
- The editor's name field caps input at 128 UTF-16 units and the character count is checked on save
  (`pwa/src/components/template-editor.tsx#TemplateEditor`).
- An import cannot be undone and replaces by name without showing the old text
  (`pwa/src/components/prompt-templates-section.tsx#PromptTemplatesSection`).

## Open questions

1. The fill dialog lets **Insert** put a text over 16 KB into the draft, which the Chat then cannot
   send. Should Insert be disabled past the limit? (Lam Ngoc Khuong)
2. The browser's import check compares names with `toLowerCase`
   (`pwa/src/utils/prompt-templates.ts#parseImport`), the server with Unicode simple folding
   (`server/template_store.go#foldKey`, `#templateStore.importPlan`); `K` and the Kelvin sign are
   caught by both, but a pair that only simple folding joins, such as `ſ` (U+017F) and `s`, or `ς`
   and `σ`, passes the browser and fails on the server as `duplicate_name`
   (`server/template_store.go#foldKey`, `#templateStore.importPlan`). Accepted? (Lam Ngoc Khuong)
3. Deleting a template removes it for every device of the server and cannot be undone, yet the
   confirmation's default action is Delete
   (`pwa/src/components/prompt-templates-section.tsx#PromptTemplatesSection`). Is that the intended
   default? (Lam Ngoc Khuong)
