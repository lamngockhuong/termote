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
`README.md` shows it rendered with an outline of its headings; opening `data/users.csv` shows a
table with a fixed header row, and **Edit** lets the user change one cell and save only that cell's
characters back to the file.

> Browsing, reading, saving and the Changes list are in [files-and-changes.md](files-and-changes.md).
> This document covers only how a file is previewed.

## Where it is reached

| Entry point                                     | Who                  | Note                                                                                                                                                                                                                                                                       |
| ----------------------------------------------- | -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A file opened in Files, eye or Preview button   | Any signed-in client | Kind picked by name (`pwa/src/utils/markdown-links.ts#isMarkdownPath`, `pwa/src/utils/csv-parse.ts#TABLE_EXT`, `#isTablePath`, `pwa/src/utils/document-path.ts#isDocumentPath`, `pwa/src/utils/html-preview.ts#isHtmlPath`, `pwa/src/utils/drawing-path.ts#drawingKindOf`) |
| A changed image or Markdown/CSV file in Changes | Any signed-in client | Before/after sides (`pwa/src/components/image-compare.tsx#imageSides`)                                                                                                                                                                                                     |
| `GET /api/mux/panes/{id}/files/raw`             | Any signed-in client | One image (`server/files.go#registerFilesRoutes`, `server/files_raw.go#filesAPI.handleRaw`, `#filesAPI.takeRawSlot`, `#filesAPI.raw`)                                                                                                                                      |
| `GET /api/mux/panes/{id}/files/download`        | Full-access client   | Any regular file as an attachment (`server/files.go#registerFilesRoutes`, `server/files_download.go#filesAPI.handleDownload`)                                                                                                                                              |
| `GET /api/mux/panes/{id}/files/document`        | Any signed-in client | A PDF, .xlsx or .docx to parse in the browser (`server/files.go#registerFilesRoutes`, `server/files_document.go#filesAPI.handleDocument`)                                                                                                                                  |
| `GET /api/mux/panes/{id}/files/html`            | Any signed-in client | An .html/.htm for a sandboxed frame (`server/files.go#registerFilesRoutes`, `server/files_html.go#filesAPI.handleHTML`)                                                                                                                                                    |

## Behaviour

### Markdown

- `.md`, `.markdown` and `.mdx` open rendered (`pwa/src/utils/markdown-links.ts#isMarkdownPath`), in
  Files and in Changes.
- A file over 256 KiB (`pwa/src/components/file-viewer.tsx#PREVIEW_MAX_BYTES`,
  `pwa/src/utils/highlight.ts#HIGHLIGHT_MAX_BYTES`) is cut into chunks at headings, blank lines and
  between bulleted items, never inside an item, a numbered list, a table, a code block or an HTML
  element closed further down (`pwa/src/utils/markdown-chunks.ts#splitMarkdown`). Each chunk is an
  empty box of a guessed height until it comes within 800 px of the view, and once
  more than 40 are drawn the furthest from the view are empty boxes again, as tall as they were
  (`pwa/src/components/markdown-chunks.tsx#MarkdownChunks`, `#MAX_DRAWN`). One with an open row or
  disclosure, the focus or selected text stays (`pwa/src/components/markdown-chunks.tsx#inUse`), unless
  Find in file opened the disclosure. Link definitions, footnotes and their
  numbers, heading ids and diagram numbers are those of the whole file
  (`pwa/src/utils/markdown-chunks.ts#chunkSource`, `#rehypeChunkNotes`, `#rehypeChunkHeadingIds`).
- A link to a heading, a footnote or a named element, and the outline, draw the chunk they go to first
  (`pwa/src/utils/markdown-chunks.ts#anchorChunks`). Back and a switch of tab restore the offset with
  the heights the chunks had, kept in memory for the last 20 files
  (`pwa/src/components/markdown-chunks.tsx#KEPT_FILES`).
- A file that changed is cut again: only what is near the view is drawn again, and the chunks that did
  not change keep their heights (`pwa/src/components/markdown-chunks.tsx#redrawn`).
- Find in file searches the text of such a file without drawing it (see
  [Find in a file](#find-in-a-file)).
- One with a part that cannot be cut and is itself over 256 KiB (one table, one numbered list, the front matter) shows
  as its source in Files, and only a message in Changes
  (`pwa/src/utils/markdown-chunks.ts#largeMarkdown`, `pwa/src/components/file-viewer.tsx#tooLarge`). So
  does a draft over 256 KiB characters.
- Rendered with GitHub-flavoured Markdown; the file's HTML is parsed and only a GitHub-like allow
  list of tags and attributes is kept, every URL checked again, never set as `innerHTML`
  (`pwa/src/utils/markdown-html.ts#filesRemarkPlugins`, `#FILES_REMARK_REHYPE`, `#FILES_HTML_SCHEMA`,
  `pwa/src/components/markdown-preview.tsx#COMPONENTS`).
- Outline: listed when the file has two headings or more; beside the preview when the preview is at
  least 768 px wide, else over it (`pwa/src/components/markdown-preview.tsx#OUTLINE_MIN_WIDTH`,
  `#MarkdownPreview`).
- Images under the root are read as they near the view; an image on another host is a link and never
  loads, except an https one in the desktop app once the user asks for that file
  (`pwa/src/components/markdown-preview.tsx#MdImage`).

### Mermaid diagrams

- A `` ```mermaid `` block is drawn once it nears the screen, in a hidden frame
  `sandbox="allow-scripts"` (an opaque origin) that runs the renderer in a worker
  (`pwa/src/components/mermaid-block.tsx#MermaidBlock`, `pwa/src/utils/mermaid-render.ts`,
  `pwa/src/utils/mermaid-sandbox.ts`). The sandbox page gets its own policy, `default-src 'none'`,
  `worker-src blob:`, `frame-ancestors 'self'`, `sandbox allow-scripts`
  (`server/security_headers.go#sandboxPolicy`, `#securityHeaders`).
- The source shows instead, with the reason, when it is over 50,000 bytes or 500 links, not valid,
  of an unknown kind, takes over 10 seconds, or the renderer cannot load (30 seconds to load it)
  (`pwa/src/components/mermaid-block.tsx#MERMAID_REASONS`,
  `pwa/src/utils/mermaid-render.ts#MERMAID_MAX_BYTES`, `#MERMAID_TIMEOUT`, `#MERMAID_LOAD_TIMEOUT`,
  `pwa/src/utils/mermaid-worker.ts#MAX_EDGES`).

### CSV and TSV tables

- `.csv`, `.tsv` and `.tab` open as a table; `.tsv`/`.tab` are tab-separated, a `.csv`'s delimiter
  (comma, semicolon, tab or pipe) is guessed from its first 20 lines or 64 KiB
  (`pwa/src/utils/csv-parse.ts#Delimiter`, `#DELIMITERS`, `#SNIFF_CHARS`, `#TABLE_EXT`,
  `#isTablePath`, `#delimiterFor`).
- A text over 256 KiB is parsed in a worker (`pwa/src/hooks/use-csv-table.ts#useCsvTable`,
  `pwa/src/utils/csv-parse-client.ts#CSV_WORKER_MIN`). An unclosed quote shows the file as source
  with its line (`pwa/src/components/table-preview.tsx#TablePreview`).
- At most 200 columns are shown; a cell shows at most 1024 characters
  (`pwa/src/components/table-preview.tsx#MAX_COLUMNS`,
  `pwa/src/components/table-grid.tsx#MAX_CELL_CHARS`).
- Column widths open between 4 and 32 characters; a drag, key or fit sets 4 to 120, a fit reads up
  to 1000 rows; wrapped columns show 3, 6 or 10 lines (`pwa/src/utils/table-columns.ts#MIN_WIDTH`).
- Copy, paste and clear take at most 100,000 cells
  (`pwa/src/components/table-preview.tsx#MAX_COPY_CELLS`).

### Editing a table

- With a fine pointer a cell is edited in place: Enter sets it, Shift+Enter or Alt+Enter breaks the
  line, Escape drops what was typed, Tab moves on, leaving it any other way sets it; the field grows
  to 20 lines (`pwa/src/components/inline-cell-editor.tsx#MAX_HEIGHT`, `#InlineCellEditor`).
- The cell sheet holds the whole value with **Apply**, **Insert row above**, **Add row below** and
  **Delete row**; for the header row no row is added or deleted around it
  (`pwa/src/components/cell-edit-sheet.tsx#Props`, `#CellForm`).
- An edit is a patch of the cell's own characters, so every other byte stays as it was; each edit
  keeps the values of its row, so after the file changed on the host it finds the row by content
  (`pwa/src/utils/csv-patch.ts`, `pwa/src/utils/csv-edits.ts`).

### Images

- `files/raw` serves a PNG, JPEG, GIF or WebP checked by its bytes, at most 10 MiB and 40 million
  pixels (a GIF's largest frame); an `.svg`'s first element, after a BOM, the XML declaration,
  processing instructions, comments and a DOCTYPE, must be `<svg`
  (`server/files_raw.go#maxImageSize`, `#maxImagePixels`, `#imageType`, `#isSVG`). A Git LFS pointer
  is refused (`server/files_raw.go#checkImage`).
- At most 4 reads run at once server-wide, shared by `raw`, `document`, `html` and `download`; a
  view-only client never takes the last one, and `html`'s `check=1` takes no slot but is refused
  when none is free (one, for a view-only client) (`server/files_raw.go#rawMaxRunning`,
  `#filesAPI.takeRawSlot`, `server/files_document.go#filesAPI.handleDocument`,
  `server/files_html.go#filesAPI.handleHTML`, `server/files_download.go#filesAPI.handleDownload`).
- An SVG is sent as an attachment with a second policy
  `sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:`; every image gets
  `no-store` and CORP `same-origin` (`server/files_raw.go#svgType`, `#svgPolicy`, `#writeImage`).
- In Changes, `side=old|new` picks the version from the git status entry, never a revision the
  client names: unstaged old is the index, staged old is `HEAD`, new is the working tree or the
  index; a renamed file's old side is read from its old path
  (`server/files_raw.go#filesAPI.serveImageVersion`, `#imageVersion`). The PWA shows only the sides
  that exist, and a conflict only the working tree
  (`pwa/src/components/image-compare.tsx#imageSides`).

### PDF, Excel and Word

- `files/document` sends a `.pdf`, `.xlsx` or `.docx` up to 30 MiB, checked on its first 1024 bytes
  (`%PDF-` for a PDF, a zip for Office, an OLE file is `encrypted`); `side` is refused
  (`server/files_document.go#maxDocumentSize`, `#checkDocument`, `#filesAPI.openDocument`). A
  view-only client reads it too, as it reads `files/raw`; it is limited to git-tracked files
  (`server/files_document.go#filesAPI.handleDocument`).
- Every answer of `files/document`, a refusal included, gets an added policy
  `sandbox; default-src 'none'`; the bytes go out as `application/octet-stream` with
  `Content-Disposition: attachment`, `no-store` and CORP
  (`server/files_document.go#filesAPI.handleDocument`, `server/files_download.go#downloadPolicy`,
  `#writeDownload`).
- Each document is parsed in a worker of its own, ended on close, failure or timeout: 30 seconds to
  load the worker, 20 seconds a request, 20 seconds to open a PDF
  (`pwa/src/utils/document-worker-client.ts#DOC_LOAD_TIMEOUT`, `#DOC_TIMEOUT`,
  `pwa/src/utils/pdf-options.ts#PDF_OPEN_TIMEOUT`, `#PDF_MAX_CANVAS_PIXELS`, `#PDF_MAX_IMAGE_SIZE`).
- PDF: no XFA, no WebAssembly, no PDF JavaScript, nothing fetched but pdf.js's own files; links open
  in a new tab with `noopener noreferrer nofollow`
  (`pwa/src/utils/pdf-options.ts#pdfDocumentOptions`,
  `pwa/src/components/pdf-preview.tsx#PdfPreview`).
- Excel: a tab per visible sheet, hidden sheets counted; a sheet is cut at 1 MiB of text, 200
  columns or 100,000 rows (`pwa/src/components/xlsx-preview.tsx#XlsxPreview`, `#hidden`,
  `pwa/src/utils/sheet-tsv.ts#SHEET_MAX_COLUMNS`, `pwa/src/utils/xlsx-worker.ts#SHEET_ROWS`). A zip
  with more than 2000 entries, an entry over 100 MiB or a total past 200 MiB unpacked is refused
  (`pwa/src/utils/zip-guard.ts#ZIP_MAX_ENTRIES`, `#ZIP_MAX_ENTRY`, `#ZIP_MAX_TOTAL`).
- Word: tags and attributes checked again, links to http(s) or mailto open in a new tab, images only
  from raster `data:` URLs (`pwa/src/components/docx-preview.tsx#renderDocTree`).

### HTML pages

- Opened as source; the eye button shows the page in an `<iframe>` whose `sandbox` is empty, or
  `allow-scripts` once the user runs scripts, with `referrerPolicy="no-referrer"` and `allow=""`, a
  new frame for each address (`pwa/src/components/html-preview.tsx#htmlSandbox`, `#HtmlPreview`). It
  never gets `allow-same-origin`, top navigation, popups, forms or modals.
- The PWA calls `check=1` first and shows the refusal's reason; a second load of the frame (the page
  went elsewhere) replaces it with a message and **Reload**
  (`pwa/src/components/html-preview.tsx#HtmlPreview`).
- The frame's address never holds the folder's absolute path, which a page whose scripts run could
  read: the check compares the folder (409 when the pane moved), and the frame names it by the opaque
  id that check gave (`pwa/src/utils/html-preview.ts#withRootId`, `server/files_html.go#rootIDs`).
  A machine of an older version gives none and is previewed without it. The frame stays hidden until it loaded
  and the folder was compared once more (`pwa/src/components/html-preview.tsx#HtmlPreview`).
- Termote draws the label, the scripts' state and Run/Stop scripts above the frame, outside it; the
  border turns to the warning colour while scripts run
  (`pwa/src/components/html-preview.tsx#HtmlPreview`).
- In the desktop app the frame's address is the app's `/desktop/html-frame?key=<k>`, a one-time key
  the page asks the app for, so the frame never holds the launch's token
  (`pwa/src/utils/html-preview.ts#HTML_FRAME_PATH`, `#htmlFrameSrc`).
- The preview is offered only when the server (or the open machine) reports `caps.htmlPreview`
  (`docs/security-invariants/files-read.md#security-invariants-files-reading-and-previews`). Whether
  it shows and whether scripts run is kept per tab and file in memory only, never saved: a reload or
  another tab starts on the source without scripts (`pwa/src/utils/html-preview.ts#shown`,
  `#HtmlPreviewState`, `#htmlPreviewState`).

Server rules for `files/html` (`server/files_html.go#filesAPI.handleHTML`, `#filesAPI.readHTML`,
`#readHTMLFile`):

- A path the router matched but `isHTMLPreviewPath` does not is 404 before anything is read
  (`server/files_html.go#htmlPreviewPathRe`, `#isHTMLPreviewPath`, `#filesAPI.handleHTML`).
- `.html`/`.htm` only, at most 4 MiB, not a Git LFS pointer, `side` refused
  (`server/files_html.go#htmlKind`, `#filesAPI.readHTML`, `#readHTMLFile`,
  `server/files.go#maxViewSize`).
- Every answer of the route, a refusal included, gets one policy in place of the app's:
  `sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'`,
  and with exactly `scripts=1`, `sandbox allow-scripts` and `script-src 'unsafe-inline'` instead of
  `sandbox` (`server/files_html.go#htmlPreviewScripts`, `#htmlPreviewPolicy`,
  `server/security_headers.go#securityHeaders`). A machine's page through the proxy gets the policy
  this server picks from the browser's query, for a 2xx of the preview path only; a refusal keeps
  `svgPolicy`, and the type is reset to `text/html`
  (`server/machine_proxy.go#confineMachineResponse`, `#machineHTMLPreview`).
- With scripts and valid UTF-8, a fixed storage script is put in first, so `localStorage` and
  `sessionStorage` work in memory only (`server/files_html.go#htmlStorageShim`, `#withStorageShim`,
  `#filesAPI.handleHTML`).
- `no-store`, CORP `same-origin`, `Referrer-Policy: no-referrer`; `text/html; charset=utf-8` only
  for valid UTF-8 (`server/files_html.go#filesAPI.handleHTML`).

### Excalidraw drawings

- `.excalidraw`, `.excalidrawlib`, `.excalidraw.svg`, `.excalidraw.png` and `.excalidraw.md` open in
  Excalidraw (`pwa/src/utils/drawing-path.ts#DrawingKind`, `#KINDS`, `#drawingKindOf`). A change is
  written into the draft 250 ms after the drawing rests
  (`pwa/src/components/drawing-preview.tsx#WRITE_DELAY`).
- Excalidraw's open, save-to-file, export, save-as-image and theme actions are off; an embedded web
  page shows as its link (`pwa/src/components/drawing-preview.tsx#UI`, `#noEmbeds`).
- A PNG drawing is shown only; a library save writes the library only
  (`pwa/src/components/drawing-preview.tsx#onSceneChange`, `#DrawingPreview`). Without a change
  handler (view-only) the drawing opens in view mode
  (`pwa/src/components/drawing-preview.tsx#editing`).

### Find in a file

- A Markdown preview, a Word document and code shown read only have their own find; the page's text
  is indexed again 150 ms after it changes (`pwa/src/components/preview-find.tsx#PreviewFindHandle`,
  `#PREVIEW_FIND_ROOT`, `#REINDEX_DEBOUNCE`, `#PreviewFind`, `#TextPreviewFind`).
- A regular expression, or a text over 256 KiB, is searched in a worker, stopped after 10 seconds
  (30 while the worker loads) (`pwa/src/hooks/use-text-find.ts#away`,
  `pwa/src/utils/text-find-client.ts#TextFindClient.find`,
  `pwa/src/utils/csv-parse-client.ts#CSV_TIMEOUT`). At most 100,000 matches are counted
  (`pwa/src/utils/csv-find.ts#MAX_FIND`, `pwa/src/utils/text-find.ts#findRanges`).
- In a Markdown file drawn in chunks, the text of each chunk is read in a worker of its own, four chunks
  at a time from the first (`pwa/src/hooks/use-chunk-texts.ts#useChunkTexts`, `#TEXTS_AT_ONCE`), with the
  plugins that draw it, as the text its page shows (`pwa/src/utils/markdown-text.ts#chunkText`,
  `#hastText`). What is read is searched at once, and the bar says `Searching…`, with the matches so
  far, until the whole file is: only then can it say there is none
  (`pwa/src/components/markdown-chunk-find.tsx#MarkdownChunkFind`,
  `pwa/src/components/table-find-bar.tsx#statusText`). Closing find ends the worker. A file that changed
  reads only the chunks that did, unless a link definition or a footnote's number changed
  (`pwa/src/hooks/use-chunk-texts.ts#carried`), and find stays on its match
  (`pwa/src/utils/markdown-text-parts.ts#movePlace`).
- Going to a match there draws its chunk, and the view brings those around it, within the 40 of any other
  reading (`pwa/src/components/markdown-chunks.tsx#useChunkDrawing`). The matches of the chunks drawn are
  painted, at most 2,000 (`pwa/src/hooks/use-find-highlights.ts#MAX_PAINTED`).
- Code shows and searches its first 400,000 lines (`pwa/src/components/code-block.tsx#MAX_LINES`,
  `#shownCodeText`).

### Download

- `files/download` sends any regular file under the root up to 100 MiB as `application/octet-stream`
  with `Content-Disposition: attachment`, the name without control or format characters
  (`server/files_download.go#maxDownloadSize`, `#downloadChunk`, `#downloadPolicy`,
  `#writeDownload`, `#downloadName`).
- No link or junction on the way, the file opened is the one checked, `check=1` answers
  `{root, path, size}` without bytes (`server/files_download.go#filesAPI.openDownload`,
  `#filesAPI.handleDownload`).
- The write role is checked before anything else, and every answer, a refusal included, gets the
  added policy `sandbox; default-src 'none'` (`server/files_download.go#filesAPI.handleDownload`).
  The path is checked against the create deny list
  (`server/files_download.go#filesAPI.openDownload`). Each 256 KiB chunk gets 2 minutes and the
  whole download at most 30 minutes (`server/files_download.go#downloadChunk`,
  `#downloadIdleTimeout`, `#downloadMaxDuration`, `#sendChunks`).

## Permissions

| Role             | May                                                                                                                                                                                                                     | May not                                                                                |
| ---------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| Full access      | Every preview, download, edit a table or drawing                                                                                                                                                                        | Read a denied path or a sensitive name without confirming (`reveal=1`)                 |
| View-only device | Previews of files git tracks, through `raw`, `document`, `html`; no Place, no root that is not a repo or that holds the home dir (`server/files.go#filesAPI.startAt`, `#filesAPI.viewHidesRoot`, `#filesAPI.viewHides`) | Download (`server/files_download.go#filesAPI.handleDownload`); edit a table or drawing |
| Another site     | Nothing                                                                                                                                                                                                                 | Read a preview route (`crossSiteRejection`, `server/files.go#filesAPI.startAt`)        |

A sensitive name answers 403 `sensitive` until `reveal=1`, checked on the open file so a missing one
is still 404 (`server/files_raw.go#filesAPI.serveWorktreeImage`,
`server/files_document.go#checkDocumentFile`, `server/files_html.go#readHTMLFile`,
`server/files_download.go#filesAPI.openDownload`). A view-only client that sends `reveal=1` gets 403
`view_only`, so it never sees a sensitive file (`server/auth_role.go#requireFilesRead`,
`server/files.go#filesAPI.beginAt`).

## Validation and messages

| Code                                    | Status | Routes                        | When                                                                                                                                                                                                                                                 |
| --------------------------------------- | ------ | ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `too_large`                             | 413    | raw, document, html, download | Over 10 MiB, 30 MiB, 4 MiB, 100 MiB; document and html carry `size` (`server/files_raw.go#errImageTooLarge`, `server/files_document.go#errDocumentTooLarge`, `server/files_html.go#errHTMLTooLarge`, `server/files_download.go#errDownloadTooLarge`) |
| `too_many_pixels`                       | 413    | raw                           | Over 40 megapixels (`server/files_raw.go#errTooManyPixels`)                                                                                                                                                                                          |
| `not_image`, `not_document`, `not_html` | 415    | raw, document, html           | Contents or name not of the kind (`server/files_raw.go#errNotImage`, `server/files_document.go#errNotDocument`, `server/files_html.go#errNotHTML`)                                                                                                   |
| `encrypted`                             | 415    | document                      | Password-protected Office file (`server/files_document.go#errDocumentEncrypted`)                                                                                                                                                                     |
| `lfs_pointer`                           | 415    | raw, document, html           | A Git LFS pointer (`server/files_raw.go#errLFSPointer`)                                                                                                                                                                                              |
| `busy`                                  | 429    | all four                      | No free slot (`server/files_raw.go#errRawBusy`, `server/files_document.go#errDocumentBusy`, `server/files_html.go#errHTMLBusy`, `server/files_download.go#errDownloadBusy`)                                                                          |
| `sensitive`                             | 403    | all four                      | Sensitive name without `reveal=1` (`server/files_raw.go#errSensitiveImage`, `server/files_download.go#errDownloadSensitive`, `server/files_document.go#checkDocumentFile`, `server/files_html.go#readHTMLFile`)                                      |
| `no_version`                            | 404    | raw                           | No such side of the change (`server/files_raw.go#errNoVersion`)                                                                                                                                                                                      |
| `not_file`                              | 400    | download                      | Not a regular file (`server/files_download.go#errDownloadNotFile`)                                                                                                                                                                                   |

## Data touched

- Reads files under the pane's root or a Place; reads git blobs for Changes images
  (`server/files_raw.go#filesAPI.gitBlob`).
- Writes only when a table or drawing is saved, through the save of
  [files-and-changes.md](files-and-changes.md).
- The server log: `audit: download`, `audit: document`, `audit: html` (with `scripts`) before the
  bytes (`server/files_download.go#filesAPI.handleDownload`,
  `server/files_document.go#filesAPI.handleDocument`, `server/files_html.go#filesAPI.handleHTML`).

## Known limits

- In a Markdown file drawn in chunks, the browser's own find, Select all and print take only the chunks
  drawn now, Find in file takes several seconds to search all of a file of some MB, longer on a phone
  (the page answers meanwhile), and does not find the source of a diagram, shown or not, nor the name of
  a relative image that could not be read, and a
  heading written inside a footnote is not in the outline. After the app is loaded
  again, the offset restored is a guess: the heights of the chunks are kept in memory only
  (`pwa/src/components/markdown-chunks.tsx#useChunkDrawing`).
- An HTML page loads nothing beside it (styles, scripts, images in its folder); with scripts it can
  still navigate its own frame and carry the file's content out
  (`server/files_html.go#htmlPreviewPolicy`,
  `docs/security-invariants/files-read.md#security-invariants-files-reading-and-previews`).
- Changes shows documents as binary: `side` is refused on `files/document`
  (`server/files_document.go#filesAPI.openDocument`).

## Open questions

- The user doc's HTML table says a busy server shows "Another change is still running. Try again",
  but the preview maps `busy` to `files.document.busy`, "Busy, try again"
  (`website/src/content/docs/usage/file-previews.mdx#html-pages`,
  `pwa/src/components/html-preview.tsx#CODES`,
  `pwa/src/i18n/messages/en/files.ts#files.document.busy`). Which text is meant? (Lam Ngoc Khuong)
- The user doc says an over-50 KB diagram shows its source; the limit is 50,000 bytes of UTF-8
  (`pwa/src/utils/mermaid-render.ts#MERMAID_MAX_BYTES`). Should the doc say "50,000 bytes"? (Lam
  Ngoc Khuong)
