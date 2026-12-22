---
title: "Uploads"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Uploads

Uploads move bytes from the device the user holds to the computer the server runs on. There are
three kinds, each with its own limits and its own place on the host:

1. **An image for an agent.** A picture attached in the Chat view or pasted into the terminal goes
   to Termote's private image store, and the agent gets its path. The host clipboard cannot help
   when the image is on a phone (`server/uploads.go`).
2. **An image pasted into a Markdown file** being edited in Files is saved beside that file.
3. **Any file put into a folder of Files** with Upload files, a drop or a paste is saved in that
   folder under the pane's root or a Place.

None of them takes a multipart form. Each takes the raw bytes as the request body, so another site
cannot send one without a CORS preflight, which the server never answers
(`server/guard.go#writeGuard`).

## Where it is reached

| Entry point                                           | Who                   | Note                                                                                                                              |
| ----------------------------------------------------- | --------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| Image attached in the Chat view composer              | Full-access user      | Sends the upload ids with the message; see [Chat view](chat-view.md)                                                              |
| Image pasted or picked for the terminal               | Full-access user      | Pastes the saved path and a space into the pane (`pwa/src/utils/terminal-bridge.ts#attachImageToTerminal`); see [Paste](paste.md) |
| Image pasted into a Markdown file in Files            | Full-access user      | `POST files/image` (`server/files_image.go#filesAPI.handleImage`)                                                                 |
| **Upload files**, a drop or a paste of files in Files | Full-access user      | `POST files/upload` (`server/files_upload.go#filesAPI.handleUpload`)                                                              |
| `POST /api/mux/uploads`                               | Same, through the API | `server/mux.go#registerMuxRoutes`                                                                                                 |
| Server start and each image upload                    | Nobody                | Sweeps old images from the store (`server/uploads.go#newUploadStore`, `#uploadStore.reserve`)                                     |

## Behaviour

### Images for an agent (`/api/mux/uploads`)

- Accepted: PNG, JPEG, GIF and WebP, by the declared `Content-Type` and again by the file's first
  bytes; any other type is `unsupported_image` (`server/uploads.go#uploadExts`,
  `#uploadStore.save`). The browser refuses HEIC before sending (`pwa/src/utils/upload-image.ts`,
  `imageRefusal`).
- At most 10 MiB a file; a larger declared length is refused before reading, and a body that grows
  past it is `too_large` (`server/uploads.go#uploadMaxFile`, `#handleUpload`, `#readUploadError`).
- At most two image uploads at once, server-wide; the next is `busy` at once
  (`server/uploads.go#uploadConcurrency`, `#handleUpload`). A slow link gets 5 minutes to send the
  body (`server/uploads.go#uploadReadTimeout`).
- The file is named by a random 32-hex id with the type's extension, written to a `.part` file first
  and renamed once complete. The client's file name is never read
  (`server/uploads.go#uploadStore.save`).
- The answer carries the id, the path, and the path as typed into a terminal, quoted when it holds a
  space (`server/uploads.go#upload`, `#pasteablePath`).
- A Chat view message names images by id only; the server looks each id up in the store, and a
  message with an id that is no longer there is refused, naming the missing ids
  (`server/agent_input.go#agentAPI.imagePaths`). At most 5 images a message
  (`server/agent_input.go#agentMaxImages`).
- When the upload starts on one pane and the user has moved to another by the time it ends, the path
  is not typed anywhere (`pwa/src/utils/terminal-bridge.ts#attachImageToTerminal`).

### Where images for an agent are kept

- In the user's cache dir, `termote/uploads`, created with mode 0700; a store that is a link or
  belongs to another user is refused, and image uploads then answer `uploads_unavailable`
  (`server/uploads.go#uploadDir`, `#newUploadStore`, `#handleUpload`,
  `server/serve.go#buildServerWith`).
- Kept 7 days. The store holds at most 200 MB; the oldest files go first to make room, but never a
  file younger than one hour, since a composer or an unsent terminal line may still point at it.
  When nothing can go, the upload is `storage_full` (`server/uploads.go#uploadMaxTotal`,
  `#uploadMaxAge`, `#uploadMinAge`, `#uploadStore.sweepLocked`, `#uploadStore.remove`,
  `#uploadStore.reserve`).
- Files never serves or writes in the store (`server/serve.go#buildServerWith`,
  `server/files.go#filesAPI.writeDeny`).

### An image pasted into a Markdown file (`files/image`)

- Same four image types and the same 10 MiB limit as above
  (`server/files_image.go#filesAPI.handleImage`). An image over 40 megapixels is also refused with
  413 `too_many_pixels`; the agent upload route has no such check
  (`server/files_image.go#filesAPI.writeImage`, `server/files_raw.go#maxImagePixels`,
  `#errTooManyPixels`).
- Saved in the Markdown file's folder, or in its `assets` folder when that is a real folder
  (`server/files_image.go#imageAssetsDir`, `#filesAPI.openImage`).
- Named `pasted-<date>-<time>.<ext>`, then `-2` up to `-99` when taken; past that it is refused.
  Nothing is ever replaced (`server/files_image.go#imageMaxSuffix`, `#filesAPI.openImage`).
- A folder that is gone is `not_found`; no folder is created
  (`server/files_image.go#errImageNoDir`).
- It shares the two server-wide save slots with file saves
  (`server/files_image.go#filesAPI.handleImage`).

### A file into a folder of Files (`files/upload`)

- Any file type, sent as `application/octet-stream`; any other body type is `unsupported_type`
  (`server/guard.go#writeGuard`, `server/files_upload.go#errFileUploadUnsupported`).
- At most 100 MiB, the most a download sends back (`server/files_upload.go#maxUploadFileSize`,
  `server/files_download.go#maxDownloadSize`).
- First a `check=1` request runs every check and answers the name the file would get, writing
  nothing; the browser sends the bytes only after it passes, because a refusal sent while a large
  body is still coming reaches the page as a reset connection
  (`server/files_upload.go#filesAPI.handleUpload`, `pwa/src/utils/upload-file.ts`).
- One upload at a time, server-wide, in its own slot so it never blocks a save
  (`server/files_upload.go#uploadMaxRunning`). While another holds it the answer is `upload_busy`;
  the browser tries again every 3 seconds for up to 150 seconds
  (`server/files_upload.go#filesAPI.handleUpload`,
  `pwa/src/hooks/use-file-uploads.ts#UPLOAD_BUSY_RETRY_MS`, `#UPLOAD_BUSY_WAIT_MS`).
- A sender that stops sending is dropped after 2 minutes; a whole upload may take at most 30 minutes
  (`server/files_upload.go#uploadIdleTimeout`, `#uploadMaxDuration`, `#idleReader`).
- The name must be one path component with no `/` or `\`, no Windows device name (`NUL`, `CON.txt`,
  `COM1`), no invisible or direction-changing character and no invalid UTF-8
  (`server/files_upload.go#validUploadName`, `#deviceName`).
- The folder must exist; it is never created, and a link or junction on the way is refused
  (`server/files_upload.go#filesAPI.openUploadDir`). A folder Files never writes is `not_allowed`,
  and a sensitive name or folder needs the user's confirmation (`reveal`)
  (`server/files_upload.go#filesAPI.placeUpload`).
- The bytes go to a hidden `.termote-upload-<hex>` file in the folder, which then gets the first
  free name with a hard link, so an existing file is never replaced: `report.pdf`, then
  `report (2).pdf` up to `(99)`, then `exists` (`server/files_upload.go#uploadCandidate`,
  `#filesAPI.writeUpload`). A leftover temporary file older than one hour is removed by the next
  upload to that folder (`server/files_upload.go#uploadTempMaxAge`, `#filesAPI.writeUpload`).
- The answer is 201 with the saved path, and one `audit: upload` line records the path, size and
  sender (`server/files_upload.go#filesAPI.handleUpload`).
- Works in a Place as in the pane's folder (it is not among the routes refused for a Place,
  `server/files_places.go#placeRefused`).

## Permissions

| Role                                   | May             | May not                                                                                                                                                                |
| -------------------------------------- | --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device or password sign-in | All three kinds | Write in a denied folder or through a link                                                                                                                             |
| View-only device                       | Nothing         | Every upload route needs write access (`server/uploads.go#handleUpload`, `server/files_upload.go#filesAPI.handleUpload`, `server/files_image.go#filesAPI.handleImage`) |
| Another site in the same browser       | Nothing         | Raw image or octet-stream bodies need a preflight; multipart is refused (`server/guard.go#writeGuard`)                                                                 |

## Validation and messages

| Code                                                                         | Kind              | When                                                                                                                                                                                                                                         |
| ---------------------------------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `unsupported_image`                                                          | image             | Not PNG, JPEG, GIF or WebP, by header or by bytes (`server/uploads.go#errUploadUnsupported`)                                                                                                                                                 |
| `too_large`                                                                  | all               | Over 10 MiB (images) or 100 MiB (files) (`server/uploads.go#errUploadTooLarge`, `server/files_upload.go#errFileUploadTooLarge`)                                                                                                              |
| `too_many_pixels`                                                            | files/image       | Over 40 megapixels (`server/files_raw.go#errTooManyPixels`)                                                                                                                                                                                  |
| `exists`, `not_found`, `not_allowed`, `sensitive`, `invalid_name`, `symlink` | file, files/image | 99 names taken, folder gone, denied folder, unconfirmed sensitive name, bad name, link on the way (`server/files_upload.go#filesAPI.placeUpload`, `#filesAPI.openUploadDir`, `server/files_image.go#errImageNoDir`, `#filesAPI.handleImage`) |
| `storage_full`                                                               | image             | Image store full (`server/uploads.go#errUploadStorageFull`)                                                                                                                                                                                  |
| `busy`, `upload_busy`                                                        | image, file       | No free slot (`server/uploads.go#errUploadBusy`, `server/files_upload.go#errFileUploadBusy`)                                                                                                                                                 |
| `uploads_unavailable`                                                        | image             | No usable store (`server/uploads.go#errUploadUnavailable`)                                                                                                                                                                                   |
| `timeout`                                                                    | file              | The body stalled (`server/files_upload.go#errFileUploadTimeout`)                                                                                                                                                                             |
| `unsupported_type`                                                           | file              | Body not `application/octet-stream` (`server/files_upload.go#errFileUploadUnsupported`)                                                                                                                                                      |

The browser maps each code to a message: `pwa/src/utils/upload-image.ts` for images and
`pwa/src/utils/upload-file.ts` for files (reasons listed at
`pwa/src/utils/upload-file.ts#FileUploadReason`).

## Data touched

- The image store in the user's cache dir (`server/uploads.go#uploadDir`).
- Files under the pane's root or a Place (files/upload, files/image).
- The server log: an `audit: upload` line per file upload.

## Known limits

- Folders are never uploaded, only files (`website/src/content/docs/usage/files.mdx`
  "Uploading Files").
- On a file system without hard links (FAT, exFAT) the free name is looked at and the file renamed
  under a lock, which only another program can race (`server/files_upload.go#filesAPI.writeUpload`).
- The image store is in the cache dir so the OS may clear it; an image cleared that way is refused
  when a message names it (`server/uploads.go#uploadDir`,
  `server/agent_input.go#agentAPI.imagePaths`).

## Open questions

- The user doc (`website/src/content/docs/usage/files.mdx#uploading-files`) and the PWA message
  (`pwa/src/i18n/messages/en/files.ts#files.uploadError.tooLarge`) say "100 MB" while the limit is
  100 MiB (104,857,600 bytes, `server/files_download.go#maxDownloadSize`); the server's own text
  already says MiB (`server/files_upload.go#errFileUploadTooLarge`). For images both the server text
  (`server/uploads.go#errUploadTooLarge`) and the PWA
  (`pwa/src/i18n/messages/en/dialogs.ts#dialogs.upload.tooLarge`) say "10 MB" for 10 MiB
  (`server/uploads.go#uploadMaxFile`). Should the messages say MiB? (Lam Ngoc Khuong)
- A pasted image in Markdown takes one of the two save slots and answers `busy` with the save's
  message (`server/files_image.go#filesAPI.handleImage`). Is sharing that slot with text saves
  intended? (Lam Ngoc Khuong)
