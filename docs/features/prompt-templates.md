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

| Entry point                                       | Who                                               | Source                                                                                             |
| ------------------------------------------------- | ------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Settings → Prompt templates                       | Any device; view-only lists and exports           | `pwa/src/components/settings-modal.tsx:2209-2220`                                                  |
| Templates button beside the Chat message box      | Full-access device with a Chat composer           | `pwa/src/components/chat-composer.tsx:1093-1104`, picker `:1259-1273`                              |
| `/` list of the Chat composer, after the commands | Full-access device, `/` at the start of the draft | `pwa/src/components/chat-composer.tsx:376-386`                                                     |
| Command palette, commands list                    | Desktop; disabled without a Chat composer         | `pwa/src/components/command-palette.tsx:409-425`, `:461-469`                                       |
| Picker's _Manage templates_ / _Create_ button     | Where the composer can open Settings              | `pwa/src/components/template-picker.tsx:127-135`, `pwa/src/components/chat-composer.tsx:1265-1271` |

Every entry point shows only when the snapshot says the server keeps templates (`caps.templates`,
`server/mux.go:217-219`, `:593`; `pwa/src/App.tsx:3819`, `:3876`, `:3924`). The server sets it when
its templates store opened (`server/serve.go:672-680`).

## Behaviour

### The shared copy in the PWA

The PWA keeps one copy of the templates for the whole app, tied to the server's `instanceId`; another
server, `caps.templates` turning off, or a sign-out (here or elsewhere) drops it
(`pwa/src/hooks/use-prompt-templates.ts:72-79`, `:189-196`, `pwa/src/hooks/use-local-sessions.ts:499`).
Each place that shows templates reads them again as it opens: the picker, the `/` list, the palette
and Settings (`pwa/src/components/template-picker.tsx:38-40`,
`pwa/src/components/chat-composer.tsx:376-379`, `pwa/src/components/command-palette.tsx:412-415`,
`pwa/src/components/prompt-templates-section.tsx:55-57`). Only the latest read lands, so a read
started before a write never brings back what the write changed
(`pwa/src/hooks/use-prompt-templates.ts:81-105`). After each write the list is read again
(`pwa/src/hooks/use-prompt-templates.ts:107-160`).

Templates are listed by name, case-insensitive first, then as written, on the server and in the PWA
(`server/template_store.go:229-241`, `pwa/src/hooks/use-prompt-templates.ts:63-70`).

### Making, changing and deleting

1. **New template** opens the editor with a name field and a text area; the name field takes the
   focus (`pwa/src/components/prompt-templates-section.tsx:244-248`,
   `pwa/src/components/template-editor.tsx:121-165`).
2. Under the text, a size line shows _KB used of 16 KB_, red past the limit, and one button per
   variable puts `{{name}}` at the caret (`pwa/src/components/template-editor.tsx:108-119`,
   `:166-199`).
3. **Save** checks the name and text in the browser first (the same rules as the server) and marks the
   field at fault; then the server checks again and its answer is final
   (`pwa/src/components/template-editor.tsx:62-101`, `pwa/src/utils/prompt-templates.ts:86-127`).
4. **Edit** on a row opens the same editor with the template; the save sends the `updated` time read
   (`pwa/src/components/template-editor.tsx:75-81`, `server/template_routes.go:62-91`).
5. **Delete** asks for confirmation, with Delete as the default action
   (`pwa/src/components/prompt-templates-section.tsx:287-307`).

When another device changed the template since it was read, the server refuses with `conflict` and
returns the template as it is now (`server/template_store.go:338-348`). The editor then offers
**Load theirs** (their name and text replace the fields) or **Keep mine** (saves over theirs); when it
was deleted meanwhile, **Save as new** (`pwa/src/components/template-editor.tsx:210-257`). A delete
refused with `conflict` asks again with the template as it is now, Cancel as the default; a delete of
a template already gone reports it deleted
(`pwa/src/components/prompt-templates-section.tsx:70-99`, `:290-298`).

Every write, from any process on the same state dir, takes `templates.lock` (waiting at most 2
seconds, then `busy`) and reads the file again before changing it, so two servers never write back a
stale list (`server/template_store.go:243-283`, `:44-46`). `updated` always moves forward, even when
the clock did not (`server/template_store.go:285-293`).

### Variables

The four variables are `{{file}}`, `{{selection}}`, `{{branch}}` and `{{input}}`
(`pwa/src/utils/prompt-templates.ts:9`, `:25`). Each counts once, in order of first appearance; an
unknown `{{name}}` stays as typed, and a value holding `{{input}}` or `$&` is not read again
(`pwa/src/utils/prompt-templates.ts:27-44`). Starting values (`pwa/src/utils/resolve-template-vars.ts:24-51`):

| Variable        | Starting value                                                                                                                     |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `{{file}}`      | The path, relative to the Files root, of the file tab shown in the pane's Files view (`pwa/src/hooks/use-files.ts:98-102`, `:190`) |
| `{{selection}}` | What the terminal has selected now, else the selection last kept for the pane (`pwa/src/utils/resolve-template-vars.ts:39-43`)     |
| `{{branch}}`    | The Changes view's branch, else the Herdr worktree group's branch, else read from the server's git status; never `(detached)`      |
| `{{input}}`     | Empty                                                                                                                              |

The server read for the branch fills the field only if the user has not typed in it
(`pwa/src/components/template-fill-dialog.tsx:150-168`, `pwa/src/utils/resolve-template-vars.ts:53-62`).

### Inserting

A pick from any entry point goes to one fill dialog that App mounts; a new pick replaces a waiting one
(`pwa/src/utils/template-fill-request.ts:1-33`, `pwa/src/App.tsx:3924-3925`).

- The picker searches names: a word of the name starting with the query, or the name without spaces
  starting with the query without spaces, case aside; arrows and Enter pick
  (`pwa/src/utils/prompt-templates.ts:210-228`, `pwa/src/components/template-picker.tsx:45-55`).
- In the `/` list templates come after the commands. The first command is highlighted; with no
  command, no row is, so Enter does what it did. Arrows reach a template, then Enter or Tab picks it
  (`pwa/src/components/chat-composer.tsx:403-413`, `:965-985`). The filled text replaces the typed
  `/name` (`pwa/src/components/chat-composer.tsx:937-955`).
- The palette first shows the Chat, then asks for the fill
  (`pwa/src/components/command-palette.tsx:421-425`).

A template that no longer exists shows a notice and the list is read again. A template without
variables goes into the draft at once. Otherwise the dialog opens with **Your text** (`{{input}}`)
first when the template uses it, and the first field takes the focus
(`pwa/src/components/template-fill-dialog.tsx:215-218`, `:247`), each other field saying where its value came from, a live preview and a size line;
**Insert** or Ctrl/Cmd+Enter puts the text in the draft, Cancel leaves the draft unchanged
(`pwa/src/components/template-fill-dialog.tsx:104-123`, `:209-330`). The dialog closes without
inserting when the pane moves, goes away, or its agent changes
(`pwa/src/components/template-fill-dialog.tsx:174-207`); the text goes only to the agent the pane had
when picked (`pwa/src/utils/template-fill-request.ts:11-12`).

### Export and import

- **Export** saves `termote-templates-YYYY-MM-DD.json` holding `{v: 1, templates: [{name, text}]}`,
  unindented; disabled with no template (`pwa/src/utils/prompt-templates.ts:134-152`,
  `pwa/src/components/prompt-templates-section.tsx:101-106`, `:258-264`).
- **Import…** reads a file of at most 4 MB, checks it in the browser (JSON, `v` 1, 1 to 100 entries,
  each valid, no two names alike), then asks the server for a dry run
  (`pwa/src/components/prompt-templates-section.tsx:118-146`, `pwa/src/utils/prompt-templates.ts:154-208`,
  `server/template_routes.go:109-117`).
- A confirmation lists the names it adds and the ones it replaces, and says an import cannot be undone
  (`pwa/src/components/prompt-templates-section.tsx:308-332`).
- A name already there (case-insensitive) is replaced and keeps its id; any other is added. The import
  is one write or nothing (`server/template_store.go:398-470`).
- When the replaced names differ from the preview's, the server refuses with `import_changed`; the PWA
  says so, runs the dry run again and asks again
  (`server/template_store.go:463-465`, `pwa/src/components/prompt-templates-section.tsx:160-164`).

## States

| State       | When                                           | Shown                                                                                                                                                                      |
| ----------- | ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Unavailable | The state dir could not hold the store         | No entry point; the routes answer 503 `templates_unavailable` (`server/serve.go:675-677`, `server/template_routes.go:24-27`)                                               |
| Loading     | First read, nothing yet                        | Skeleton lines in the picker (`pwa/src/components/template-picker.tsx:81-86`)                                                                                              |
| Empty       | Read, no template                              | `settings.templates.none`, `chat.picker.none`                                                                                                                              |
| Read failed | The read failed, nothing loaded                | `settings.templates.readFailed`, `chat.picker.readFailed`                                                                                                                  |
| Read only   | The file was written by a newer format version | Listed, no Edit/Delete/New/Import; `settings.templates.newer` (`server/template_store.go:25-28`, `:188`, `pwa/src/components/prompt-templates-section.tsx:43`, `:181-185`) |

## Permissions

| Role                | May                                                | May not                                                                                                                                                                               |
| ------------------- | -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device  | Read, make, change, delete, import, export, insert | -                                                                                                                                                                                     |
| View-only device    | Read and export in Settings                        | Write (403 `view_only`, `server/template_routes.go:32`, `:59`, `:95`, `server/auth_role.go:94-100`); insert: palette rows disabled (`pwa/src/components/command-palette.tsx:416-420`) |
| Another site's page | -                                                  | Read: refused (`server/template_routes.go:18-23`); write: refused by `writeGuard` (same-site JSON, `server/guard.go:180-189`)                                                         |

Templates belong to the server, not a user or device: every device of the server sees and changes
the same list (`server/template_store.go:102-108`). A machine's templates are reached through its
proxy (`docs/security-invariants/machines.md:212`).

## Validation and messages

Server rules (`server/template_store.go:494-542`), mirrored in the browser
(`pwa/src/utils/prompt-templates.ts:46-127`):

- Name trimmed, 1 to 64 characters; text 1 byte to 16 KB, line breaks stored as `\n`.
- No control characters (the text keeps tab and newline) and no characters that show nothing: format
  characters except the zero-width joiners, tag characters, the variation selectors supplement. The
  editor names the code point and its place (`settings.templates.textHidden`).
- At most 100 templates; names unique case-insensitively (`server/template_store.go:310-336`).
- Body limits: 40 KB a template, 100 × 40 KB an import, else 413 `too_large`
  (`server/template_store.go:37-41`, `server/template_routes.go:127-140`).

Error codes and their messages (`server/template_store.go:50-59`,
`pwa/src/utils/prompt-templates.ts:239-273`): `name_taken`, `too_many`, `invalid_template` (with
`field`), `duplicate_name` (with `index`), `conflict` (with `template`), `not_found`, `newer_format`,
`view_only`, `templates_unavailable`, `busy`, `too_large`, `import_changed`; anything else is a
logged 500 with no OS text (`server/template_routes.go:142-176`). An import error names the entry as
_Template n_ (`pwa/src/components/prompt-templates-section.tsx:353-359`). Message keys:
`settings.templates.*` (`pwa/src/i18n/messages/en/settings.ts:777-842`), `chat.fill.*`,
`chat.picker.*`.

## Data touched

`<stateDir>/templates/templates.json` (`{v, templates: [{id, name, text, created, updated}]}`) and
`templates.lock` beside it; the dir must be private and not a symlink, and a file that cannot be read
is never overwritten (`server/main.go:91`, `server/cli.go:402-407`, `server/template_store.go:81-149`).
Ids are 16 lowercase hex digits (`server/template_store.go:295-308`). The browser keeps the list in
memory only; selections used for `{{selection}}` are not saved by this feature. The store reads a file
of at most 16 MiB (`server/template_store.go:34-36`, `:163-165`) and removes leftover
`.templates-<16 hex>.part` files when it opens (`:48`, `:142`).

## Known limits

- A template's text may fill to more than 16 KB in the dialog; the size line turns red but **Insert**
  stays enabled (`pwa/src/components/template-fill-dialog.tsx:211-213`, `:312-325`).
- The editor's name field caps input at 128 UTF-16 units and the character count is checked on save
  (`pwa/src/components/template-editor.tsx:141-143`).
- An import cannot be undone and replaces by name without showing the old text
  (`pwa/src/components/prompt-templates-section.tsx:328-330`).

## Open questions

1. The fill dialog lets **Insert** put a text over 16 KB into the draft, which the Chat then cannot
   send. Should Insert be disabled past the limit? (Lam Ngoc Khuong)
2. The browser's import check compares names with `toLowerCase`
   (`pwa/src/utils/prompt-templates.ts:201-203`), the server with Unicode simple folding
   (`server/template_store.go:381-422`); `K` and the Kelvin sign are caught by both, but a pair that only
   simple folding joins, such as `ſ` (U+017F) and `s`, or `ς` and `σ`, passes the browser and fails on
   the server as `duplicate_name` (`server/template_store.go:385-396`, `:418-421`). Accepted? (Lam Ngoc Khuong)
3. Deleting a template removes it for every device of the server and cannot be undone, yet the
   confirmation's default action is Delete (`pwa/src/components/prompt-templates-section.tsx:298`).
   Is that the intended default? (Lam Ngoc Khuong)
