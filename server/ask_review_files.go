package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// The files a review ask names: paths in its job's worktree, checked when
// the ask is added (each one a regular file under the worktree through
// os.Root, outside the files deny lists and a git dir, its name and where
// its links lead not sensitive) and again at each read. The PWA reads them
// through /api/mux/asks/{id}/files/content and /raw, read only: only the
// paths the ask holds, in the job's worktree as the ledger names it now. A
// view-only client reads none, and another Termote's browser none either
// (the machine proxy does not forward these routes): it answers the review
// without reading its files there.

var errReviewFile = &codedError{"review_file_invalid", "a review names regular files in the job's worktree, never a sensitive or denied one", http.StatusBadRequest}

// maxReviewHashBytes bounds a file of a review: its whole content is
// hashed when the ask is added and again at the answer. A variable so
// tests can shorten it.
var maxReviewHashBytes int64 = 64 << 20

// reviewFilesChanged refuses an answer to a review whose files are not
// the ones the ask was added with: changed, gone or unreadable since. It
// names those files ("/"-separated, as the ask holds them).
type reviewFilesChanged struct {
	codedError
	files []string
}

func newReviewFilesChanged(files []string) *reviewFilesChanged {
	return &reviewFilesChanged{codedError{"review_files_changed", "files of this review changed since it was asked: read them again; the agent asks again about the new version", http.StatusConflict}, files}
}

// checkReviewFiles checks paths for a review of job id and returns them
// cleaned ("/"-separated, each once), the SHA-256 of each as read now (the
// answer approves that content only) and the worktree's dir they were
// checked in, which addAsk checks again under the ledger's lock.
func (a *agentAPI) checkReviewFiles(id string, paths []string) (files, hashes []string, dir string, err error) {
	if len(paths) == 0 {
		return nil, nil, "", invalidAsk("a review names at least one file")
	}
	if len(paths) > maxReviewFiles {
		return nil, nil, "", invalidAsk(fmt.Sprintf("a review names up to %d files", maxReviewFiles))
	}
	j, ok := a.jobs.job(id)
	if !ok || jobFinished(j.State) {
		return nil, nil, "", invalidAsk("no unfinished job of this pane has that id")
	}
	if j.Worktree == nil || j.Worktree.Dir == "" {
		return nil, nil, "", errReviewNoWorktree
	}
	if a.files == nil {
		return nil, nil, "", errJobsUnavailable
	}
	dir = j.Worktree.Dir
	for _, p := range paths {
		rel, err := a.reviewFileOK(dir, p)
		if err != nil {
			return nil, nil, "", err
		}
		slash := filepath.ToSlash(rel)
		if slices.Contains(files, slash) {
			continue
		}
		sum, err := reviewFileHash(dir, rel)
		if err != nil {
			return nil, nil, "", errReviewFile
		}
		files, hashes = append(files, slash), append(hashes, sum)
	}
	return files, hashes, dir, nil
}

// reviewFileHash is the SHA-256 (hex) of the regular file rel under dir,
// read through os.Root; a file larger than maxReviewHashBytes is an error.
func reviewFileHash(dir, rel string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	// Non-blocking: a file swapped for a FIFO since its check must not hold
	// the ask's lock until a writer comes.
	f, err := root.OpenFile(rel, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return "", errReviewFile
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxReviewHashBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxReviewHashBytes {
		return "", errReviewFile
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// changedReviewFiles are the files of review q whose content is not the
// one hashed when it was asked: changed, gone, unreadable, no longer a file
// the review may name, or the job without its worktree now (every file
// then). An ask without hashes (added by a version before them) has none.
func (a *agentAPI) changedReviewFiles(q ask) []string {
	if len(q.Hashes) != len(q.Files) {
		return nil
	}
	j, ok := a.jobs.job(q.Job)
	if !ok || j.Worktree == nil || j.Worktree.Dir == "" || a.files == nil {
		return slices.Clone(q.Files)
	}
	var changed []string
	for i, p := range q.Files {
		rel, err := a.reviewFileOK(j.Worktree.Dir, p)
		if err != nil {
			changed = append(changed, p)
			continue
		}
		if sum, err := reviewFileHash(j.Worktree.Dir, rel); err != nil || sum != q.Hashes[i] {
			changed = append(changed, p)
		}
	}
	return changed
}

// reviewFileOK checks one path of a review in the worktree at dir and
// returns it local and clean: never the root itself, a path that climbs or
// is absolute, one under a deny dir or a git dir, a sensitive name (by
// itself or where it leads), or anything but a regular file reached
// without leaving the worktree.
func (a *agentAPI) reviewFileOK(dir, p string) (string, error) {
	rel, err := cleanRelPath(p)
	if err != nil || rel == "." {
		return "", errReviewFile
	}
	if a.files.denied(dir, rel) || sensitivePath(dir, rel) {
		return "", errReviewFile
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", errReviewFile
	}
	defer root.Close()
	fi, err := root.Stat(rel)
	if err != nil || !fi.Mode().IsRegular() {
		return "", errReviewFile
	}
	return rel, nil
}

func (a *agentAPI) registerAskFileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/mux/asks/{id}/files/content", a.handleAskFileContent)
	mux.HandleFunc("/api/mux/asks/{id}/files/raw", a.handleAskFileRaw)
}

// askFileRead checks a read of one of a review ask's files: a GET, same
// site, by a full client; the ask a review, the path one it holds, still a
// file the review may name in its job's worktree now. It returns the
// worktree's root and the path.
func (a *agentAPI) askFileRead(w http.ResponseWriter, r *http.Request) (filesRoot, string, bool) {
	if !requireMethod(w, r, http.MethodGet) {
		return filesRoot{}, "", false
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return filesRoot{}, "", false
	}
	if !requireWriteRole(w, r) {
		return filesRoot{}, "", false
	}
	if a.jobs == nil || a.files == nil {
		writeJobError(w, errJobsUnavailable)
		return filesRoot{}, "", false
	}
	id := r.PathValue("id")
	q, ok := a.jobs.askByID(id)
	if !validAskID(id) || !ok || q.Kind != askReview || q.Machine != "" {
		writeJobError(w, errAskNotFound)
		return filesRoot{}, "", false
	}
	p := r.URL.Query().Get("path")
	if !slices.Contains(q.Files, p) {
		writeJobError(w, errReviewFile)
		return filesRoot{}, "", false
	}
	j, ok := a.jobs.job(q.Job)
	if !ok || j.Worktree == nil || j.Worktree.Dir == "" {
		writeJobError(w, errReviewNoWorktree)
		return filesRoot{}, "", false
	}
	// Checked again at each read: a file may have become a link to a
	// sensitive one, or into a git dir, since the ask was added.
	if _, err := a.reviewFileOK(j.Worktree.Dir, p); err != nil {
		writeJobError(w, err)
		return filesRoot{}, "", false
	}
	return filesRoot{Root: j.Worktree.Dir}, p, true
}

// handleAskFileContent: GET /api/mux/asks/{id}/files/content?path=, the text
// of one file of a review, as files/content answers it, never editable.
func (a *agentAPI) handleAskFileContent(w http.ResponseWriter, r *http.Request) {
	root, p, ok := a.askFileRead(w, r)
	if !ok {
		return
	}
	enc, ok := parseEncoding(r.URL.Query().Get("encoding"))
	if !ok {
		a.files.error(w, "ask file", errBadEncoding)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), filesTimeout)
	defer cancel()
	res, release, err := a.files.content(ctx, root, p, false, enc, false)
	if release != nil {
		defer release()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(rawWriteTimeout))
	}
	if err != nil {
		a.askFileError(w, err)
		return
	}
	switch c := res.(type) {
	case contentResponse:
		c.Editable, c.NotEditable = false, "review"
		res = c
	case sensitiveResponse:
		// reviewFileOK refuses one; a race with a rename answers nothing.
		writeJobError(w, errReviewFile)
		return
	}
	jsonOKGzip(w, r, res)
}

// handleAskFileRaw: GET /api/mux/asks/{id}/files/raw?path=, one image of a
// review, as files/raw serves a worktree image.
func (a *agentAPI) handleAskFileRaw(w http.ResponseWriter, r *http.Request) {
	root, p, ok := a.askFileRead(w, r)
	if !ok {
		return
	}
	if !a.files.takeRawSlot(r) {
		a.files.error(w, "ask file raw", errRawBusy)
		return
	}
	defer func() { <-a.files.rawSlots }()
	ctx, cancel := context.WithTimeout(r.Context(), filesTimeout)
	defer cancel()
	if err := a.files.serveWorktreeImage(ctx, w, root, p, false, false); err != nil {
		a.askFileError(w, err)
	}
}

// askFileError answers a failed read: a missing file as a path the review
// cannot read (400 review_file_invalid), anything else as the files routes
// do, never the OS's text.
func (a *agentAPI) askFileError(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		writeJobError(w, errReviewFile)
		return
	}
	a.files.error(w, "ask file", err)
}
