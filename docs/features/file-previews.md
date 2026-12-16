---
title: "File previews"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-16
---

# File previews

Besides text, the Files view shows some kinds of file as what they are: Markdown as a page with
Mermaid diagrams and an outline, CSV and TSV as a table that can be searched and edited, images as
pictures (and, in Changes, before and after), PDF, Excel and Word documents read only, HTML pages in a
sandboxed frame, and Excalidraw files as a drawing that can be changed. For example, opening
`docs/README.md` shows it rendered with an outline of its headings; opening `data/users.csv` shows a
table with a fixed header row, and **Edit** lets the user change one cell and save only that cell's
characters back to the file.

> Browsing, reading, saving and the Changes list are in [files-and-changes.md](files-and-changes.md).
> This document covers only how a file is previewed.

## Where it is reached

| Entry point                                     | Who                  | Note                                                                                                                                                                                                               |
| ----------------------------------------------- | -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| A file opened in Files, eye or Preview button   | Any signed-in client | Kind picked by name (`pwa/src/utils/markdown-links.ts:6-7`, `pwa/src/utils/csv-parse.ts:227-231`, `pwa/src/utils/document-path.ts:6-9`, `pwa/src/utils/html-preview.ts:11`, `pwa/src/utils/drawing-path.ts:16-19`) |
| A changed image or Markdown/CSV file in Changes | Any signed-in client | Before/after sides (`pwa/src/components/image-compare.tsx:8-31`)                                                                                                                                                   |
| `GET /api/mux/panes/{id}/files/raw`             | Any signed-in client | One image (`server/files.go:198`, `server/files_raw.go:194-236`)                                                                                                                                                   |
| `GET /api/mux/panes/{id}/files/download`        | Full-access client   | Any regular file as an attachment (`server/files.go:199`, `server/files_download.go:54-96`)                                                                                                                        |
| `GET /api/mux/panes/{id}/files/document`        | Any signed-in client | A PDF, .xlsx or .docx to parse in the browser (`server/files.go:200`, `server/files_document.go:82-105`)                                                                                                           |
| `GET /api/mux/panes/{id}/files/html`            | Any signed-in client | An .html/.htm for a sandboxed frame (`server/files.go:201`, `server/files_html.go:127-187`)                                                                                                                        |

## Behaviour

### Markdown

- `.md`, `.markdown` and `.mdx` open rendered (`pwa/src/utils/markdown-links.ts:6-7`); a file over
  256 KiB opens as its source (`pwa/src/components/file-viewer.tsx:369`,
  `pwa/src/components/file-viewer.tsx:900`, `pwa/src/utils/highlight.ts:16`).
- Rendered with GitHub-flavoured Markdown; the file's HTML is parsed and only a GitHub-like allow list
  of tags and attributes is kept, every URL checked again, never set as `innerHTML`
  (`pwa/src/components/markdown-preview.tsx:376-388`, `pwa/src/utils/markdown-html.ts:1-7`,
  `pwa/src/utils/markdown-html.ts:22-25`).
- Outline: listed when the file has two headings or more; beside the preview when the preview is at
  least 768 px wide, else over it (`pwa/src/components/markdown-preview.tsx:100-102`,
  `pwa/src/components/markdown-preview.tsx:492-502`).
- Images under the root are read as they near the view; an image on another host is a link and never
  loads, except an https one in the desktop app once the user asks for that file
  (`pwa/src/components/markdown-preview.tsx:233-260`).

### Mermaid diagrams

- A `` ```mermaid `` block is drawn once it nears the screen, in a hidden frame
  `sandbox="allow-scripts"` (an opaque origin) that runs the renderer in a worker
  (`pwa/src/components/mermaid-block.tsx:59-64`, `pwa/src/utils/mermaid-render.ts:3-10`,
  `pwa/src/utils/mermaid-sandbox.ts:1-5`). The sandbox page gets its own policy, `default-src 'none'`,
  `worker-src blob:`, `frame-ancestors 'self'`, `sandbox allow-scripts`
  (`server/security_headers.go:89-103`, `server/security_headers.go:119-121`).
- The source shows instead, with the reason, when it is over 50,000 bytes or 500 links, not valid,
  of an unknown kind, takes over 10 seconds, or the renderer cannot load (30 seconds to load it)
  (`pwa/src/components/mermaid-block.tsx:27-35`, `pwa/src/utils/mermaid-render.ts:30-37`,
  `pwa/src/utils/mermaid-worker.ts:38-39`).

### CSV and TSV tables

- `.csv`, `.tsv` and `.tab` open as a table; `.tsv`/`.tab` are tab-separated, a `.csv`'s delimiter
  (comma, semicolon, tab or pipe) is guessed from its first 20 lines or 64 KiB
  (`pwa/src/utils/csv-parse.ts:8-10`, `pwa/src/utils/csv-parse.ts:171-172`,
  `pwa/src/utils/csv-parse.ts:227-236`).
- A text over 256 KiB is parsed in a worker (`pwa/src/hooks/use-csv-table.ts:33-56`,
  `pwa/src/utils/csv-parse-client.ts:12`). An unclosed quote shows the file as source with its line
  (`pwa/src/components/table-preview.tsx:678-682`).
- At most 200 columns are shown; a cell shows at most 1024 characters
  (`pwa/src/components/table-preview.tsx:82-83`, `pwa/src/components/table-grid.tsx:44`).
- Column widths open between 4 and 32 characters; a drag, key or fit sets 4 to 120, a fit reads up
  to 1000 rows; wrapped columns show 3, 6 or 10 lines (`pwa/src/utils/table-columns.ts:5-30`).
- Copy, paste and clear take at most 100,000 cells (`pwa/src/components/table-preview.tsx:84-85`).

### Editing a table

- With a fine pointer a cell is edited in place: Enter sets it, Shift+Enter or Alt+Enter breaks the
  line, Escape drops what was typed, Tab moves on, leaving it any other way sets it; the field grows to
  20 lines (`pwa/src/components/inline-cell-editor.tsx:14-16`,
  `pwa/src/components/inline-cell-editor.tsx:37-44`).
- The cell sheet holds the whole value with **Apply**, **Insert row above**, **Add row below** and
  **Delete row**; for the header row no row is added or deleted around it
  (`pwa/src/components/cell-edit-sheet.tsx:10-25`, `pwa/src/components/cell-edit-sheet.tsx:104-115`).
- An edit is a patch of the cell's own characters, so every other byte stays as it was; each edit
  keeps the values of its row, so after the file changed on the host it finds the row by content
  (`pwa/src/utils/csv-patch.ts:1-3`, `pwa/src/utils/csv-edits.ts:1-6`).

### Images

- `files/raw` serves a PNG, JPEG, GIF or WebP checked by its bytes, at most 10 MiB and 40 million
  pixels (a GIF's largest frame); an `.svg`'s first element, after a BOM, the XML declaration, processing instructions, comments
  and a DOCTYPE, must be `<svg` (`server/files_raw.go:22-27`,
  `server/files_raw.go:86-122`, `server/files_raw.go:124-159`). A Git LFS pointer is refused
  (`server/files_raw.go:73-75`).
- At most 4 reads run at once server-wide, shared by `raw`, `document`, `html` and `download`; a
  view-only client never takes the last one, and `html`'s `check=1` takes no slot but is refused when
  none is free (one, for a view-only client) (`server/files_raw.go:28-30`, `server/files_raw.go:210-216`,
  `server/files_document.go:90-94`, `server/files_html.go:141-155`, `server/files_download.go:66-79`).
- An SVG is sent as an attachment with a second policy `sandbox; default-src 'none'; style-src
  'unsafe-inline'; img-src data:`; every image gets `no-store` and CORP `same-origin`
  (`server/files_raw.go:38-41`, `server/files_raw.go:171-192`).
- In Changes, `side=old|new` picks the version from the git status entry, never a revision the client
  names: unstaged old is the index, staged old is `HEAD`, new is the working tree or the index; a
  renamed file's old side is read from its old path (`server/files_raw.go:273-312`,
  `server/files_raw.go:335-363`). The PWA shows only the sides that exist, and a conflict only the
  working tree (`pwa/src/components/image-compare.tsx:11-31`).

### PDF, Excel and Word

- `files/document` sends a `.pdf`, `.xlsx` or `.docx` up to 30 MiB, checked on its first 1024 bytes
  (`%PDF-` for a PDF, a zip for Office, an OLE file is `encrypted`); `side` is refused
  (`server/files_document.go:13-28`, `server/files_document.go:57-76`,
  `server/files_document.go:110-113`). A view-only client reads it too, as it reads `files/raw`; it
  is limited to git-tracked files (`server/files_document.go:78-81`).
- Every answer of `files/document`, a refusal included, gets an added policy `sandbox; default-src
  'none'`; the bytes go out as `application/octet-stream` with `Content-Disposition: attachment`,
  `no-store` and CORP (`server/files_document.go:83-84`, `:104`, `server/files_download.go:20-22`,
  `:155-167`).
- Each document is parsed in a worker of its own, ended on close, failure or timeout: 30 seconds to
  load the worker, 20 seconds a request, 20 seconds to open a PDF
  (`pwa/src/utils/document-worker-client.ts:1-10`, `pwa/src/utils/pdf-options.ts:10-16`).
- PDF: no XFA, no WebAssembly, no PDF JavaScript, nothing fetched but pdf.js's own files; links open
  in a new tab with `noopener noreferrer nofollow` (`pwa/src/utils/pdf-options.ts:18-40`,
  `pwa/src/components/pdf-preview.tsx:137-152`).
- Excel: a tab per visible sheet, hidden sheets counted; a sheet is cut at 1 MiB of text, 200 columns
  or 100,000 rows (`pwa/src/components/xlsx-preview.tsx:38-41`,
  `pwa/src/components/xlsx-preview.tsx:140`, `pwa/src/utils/sheet-tsv.ts:8-10`,
  `pwa/src/utils/xlsx-worker.ts:11-13`). A zip with more than 2000 entries, an entry over 100 MiB or a total past
  200 MiB unpacked is refused (`pwa/src/utils/zip-guard.ts:5-10`).
- Word: tags and attributes checked again, links to http(s) or mailto open in a new tab, images only
  from raster `data:` URLs (`pwa/src/components/docx-preview.tsx:46-64`).

### HTML pages

- Opened as source; the eye button shows the page in an `<iframe>` whose `sandbox` is empty, or
  `allow-scripts` once the user runs scripts, with `referrerPolicy="no-referrer"` and `allow=""`, a new
  frame for each address (`pwa/src/components/html-preview.tsx:53-58`,
  `pwa/src/components/html-preview.tsx:199-213`). It never gets `allow-same-origin`, top navigation,
  popups, forms or modals.
- The PWA calls `check=1` first and shows the refusal's reason; a second load of the frame (the page
  went elsewhere) replaces it with a message and **Reload**
  (`pwa/src/components/html-preview.tsx:113-140`, `pwa/src/components/html-preview.tsx:190-212`).
- Termote draws the label, the scripts' state and Run/Stop scripts above the frame, outside it; the
  border turns to the warning colour while scripts run (`pwa/src/components/html-preview.tsx:147-173`).
- In the desktop app the frame's address is the app's `/desktop/html-frame?key=<k>`, a one-time key the
  page asks the app for, so the frame never holds the launch's token (`pwa/src/utils/html-preview.ts:54-76`).
- The preview is offered only when the server (or the open machine) reports `caps.htmlPreview`
  (`docs/security-invariants/files-read.md:848-850`). Whether it shows and whether scripts run is kept
  per tab and file in memory only, never saved: a reload or another tab starts on the source without
  scripts (`pwa/src/utils/html-preview.ts:78-99`).

Server rules for `files/html` (`server/files_html.go:120-255`):

- A path the router matched but `isHTMLPreviewPath` does not is 404 before anything is read
  (`server/files_html.go:23-31`, `server/files_html.go:132-135`).
- `.html`/`.htm` only, at most 4 MiB, not a Git LFS pointer, `side` refused
  (`server/files_html.go:110-118`, `server/files_html.go:193-255`, `server/files.go:31`).
- Every answer of the route, a refusal included, gets one policy in place of the app's: `sandbox;
  default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none';
  frame-ancestors 'self'`, and with exactly `scripts=1`, `sandbox allow-scripts` and `script-src
  'unsafe-inline'` instead of `sandbox` (`server/files_html.go:33-58`,
  `server/security_headers.go:122-123`). A machine's page through the proxy gets the policy this
  server picks from the browser's query, for a 2xx of the preview path only; a refusal keeps
  `svgPolicy`, and the type is reset to `text/html` (`server/machine_proxy.go:491-516`).
- With scripts and valid UTF-8, a fixed storage script is put in first, so `localStorage` and
  `sessionStorage` work in memory only (`server/files_html.go:60-108`, `server/files_html.go:176-180`).
- `no-store`, CORP `same-origin`, `Referrer-Policy: no-referrer`; `text/html; charset=utf-8` only for
  valid UTF-8 (`server/files_html.go:169-186`).

### Excalidraw drawings

- `.excalidraw`, `.excalidrawlib`, `.excalidraw.svg`, `.excalidraw.png` and `.excalidraw.md` open in
  Excalidraw (`pwa/src/utils/drawing-path.ts:1-19`). A change is written into the draft 250 ms after
  the drawing rests (`pwa/src/components/drawing-preview.tsx:68-70`).
- Excalidraw's open, save-to-file, export, save-as-image and theme actions are off; an embedded web
  page shows as its link (`pwa/src/components/drawing-preview.tsx:72-87`).
- A PNG drawing is shown only; a library save writes the library only
  (`pwa/src/components/drawing-preview.tsx:220`, `pwa/src/components/drawing-preview.tsx:289`).
  Without a change handler (view-only) the drawing opens in view mode
  (`pwa/src/components/drawing-preview.tsx:283-293`).

### Find in a file

- A Markdown preview, a Word document and code shown read only have their own find; the page's text is
  indexed again 150 ms after it changes (`pwa/src/components/preview-find.tsx:22-34`,
  `pwa/src/components/preview-find.tsx:199`, `pwa/src/components/preview-find.tsx:300`).
- A regular expression, or a text over 256 KiB, is searched in a worker, stopped after 10 seconds (30
  while the worker loads) (`pwa/src/hooks/use-text-find.ts:34`,
  `pwa/src/utils/text-find-client.ts:46-49`, `pwa/src/utils/csv-parse-client.ts:14-16`). At most
  100,000 matches are counted (`pwa/src/utils/csv-find.ts:15`, `pwa/src/utils/text-find.ts:37`).
- Code shows and searches its first 400,000 lines (`pwa/src/components/code-block.tsx:71-73`).

### Download

- `files/download` sends any regular file under the root up to 100 MiB as
  `application/octet-stream` with `Content-Disposition: attachment`, the name without control or
  format characters (`server/files_download.go:15-23`, `server/files_download.go:155-167`,
  `server/files_download.go:194-202`).
- No link or junction on the way, the file opened is the one checked, `check=1` answers
  `{root, path, size}` without bytes (`server/files_download.go:98-153`,
  `server/files_download.go:87-91`).
- The write role is checked before anything else, and every answer, a refusal included, gets the
  added policy `sandbox; default-src 'none'` (`server/files_download.go:55-59`). The path is checked
  against the create deny list (`server/files_download.go:111-113`). Each 256 KiB chunk gets 2 minutes
  and the whole download at most 30 minutes (`server/files_download.go:19`, `:26-31`, `:172-185`).

## Permissions

| Role             | May                                                                                                                                                                                              | May not                                                                |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------- |
| Full access      | Every preview, download, edit a table or drawing                                                                                                                                                 | Read a denied path or a sensitive name without confirming (`reveal=1`) |
| View-only device | Previews of files git tracks, through `raw`, `document`, `html`; no Place, no root that is not a repo or that holds the home dir (`server/files.go:260-264`, `:291-304`, `:326-330`, `:359-377`) | Download (`server/files_download.go:57-59`); edit a table or drawing   |
| Another site     | Nothing                                                                                                                                                                                          | Read a preview route (`crossSiteRejection`, `server/files.go:244`)     |

A sensitive name answers 403 `sensitive` until `reveal=1`, checked on the open file so a missing one is
still 404 (`server/files_raw.go:238-257`, `server/files_document.go:143-148`,
`server/files_html.go:225-232`, `server/files_download.go:134-136`). A view-only client that sends
`reveal=1` gets 403 `view_only`, so it never sees a sensitive file (`server/auth_role.go:108-118`,
`server/files.go:227-229`).

## Validation and messages

| Code                                    | Status | Routes                        | When                                                                                                                                                                                    |
| --------------------------------------- | ------ | ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `too_large`                             | 413    | raw, document, html, download | Over 10 MiB, 30 MiB, 4 MiB, 100 MiB; document and html carry `size` (`server/files_raw.go:46`, `server/files_document.go:23`, `server/files_html.go:18`, `server/files_download.go:38`) |
| `too_many_pixels`                       | 413    | raw                           | Over 40 megapixels (`server/files_raw.go:47`)                                                                                                                                           |
| `not_image`, `not_document`, `not_html` | 415    | raw, document, html           | Contents or name not of the kind (`server/files_raw.go:48`, `server/files_document.go:24`, `server/files_html.go:17`)                                                                   |
| `encrypted`                             | 415    | document                      | Password-protected Office file (`server/files_document.go:25`)                                                                                                                          |
| `lfs_pointer`                           | 415    | raw, document, html           | A Git LFS pointer (`server/files_raw.go:49`)                                                                                                                                            |
| `busy`                                  | 429    | all four                      | No free slot (`server/files_raw.go:50`, `server/files_document.go:26`, `server/files_html.go:19`, `server/files_download.go:39`)                                                        |
| `sensitive`                             | 403    | all four                      | Sensitive name without `reveal=1` (`server/files_raw.go:52`, `server/files_download.go:40`, `server/files_document.go:146-147`, `server/files_html.go:230-231`)                         |
| `no_version`                            | 404    | raw                           | No such side of the change (`server/files_raw.go:51`)                                                                                                                                   |
| `not_file`                              | 400    | download                      | Not a regular file (`server/files_download.go:37`)                                                                                                                                      |

## Data touched

- Reads files under the pane's root or a Place; reads git blobs for Changes images
  (`server/files_raw.go:365-372`).
- Writes only when a table or drawing is saved, through the save of
  [files-and-changes.md](files-and-changes.md).
- The server log: `audit: download`, `audit: document`, `audit: html` (with `scripts`) before the bytes
  (`server/files_download.go:92-93`, `server/files_document.go:102-103`, `server/files_html.go:167-168`).

## Known limits

- An HTML page loads nothing beside it (styles, scripts, images in its folder); with scripts it can
  still navigate its own frame and carry the file's content out (`server/files_html.go:39-45`,
  `docs/security-invariants/files-read.md:860-866`).
- Changes shows documents as binary: `side` is refused on `files/document`
  (`server/files_document.go:111-113`).

## Open questions

- The user doc's HTML table says a busy server shows "Another change is still running. Try again",
  but the preview maps `busy` to `files.document.busy`, "Busy, try again"
  (`website/src/content/docs/usage/file-previews.mdx:448`,
  `pwa/src/components/html-preview.tsx:22-27`, `pwa/src/i18n/messages/en/files.ts:473`). Which text is
  meant? (Lam Ngoc Khuong)
- The user doc says an over-50 KB diagram shows its source; the limit is 50,000 bytes of UTF-8
  (`pwa/src/utils/mermaid-render.ts:30-31`). Should the doc say "50,000 bytes"? (Lam Ngoc Khuong)
