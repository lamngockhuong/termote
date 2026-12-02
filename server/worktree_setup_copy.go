package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// Copying files and making symlinks from the main checkout into a new
// worktree, both through os.Root: a path never leaves either checkout,
// nothing on the way is a symlink, only a regular file of at most
// maxEnvCompare bytes is copied (so job finish knows it for the main
// checkout's own, job_finish_env.go), and nothing that is there already is
// ever overwritten. A file's content never goes to a log.

// setupItemResult is what happened to one copied or linked item: state is
// copied, linked, exists or refused, reason why it was refused.
type setupItemResult struct {
	Item   string `json:"item"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

func refusedItem(item, reason string) setupItemResult {
	return setupItemResult{Item: item, State: "refused", Reason: reason}
}

// copySetupFiles copies items from main into wt, writing one line per item
// to log (its name and what happened, never its content).
func copySetupFiles(main, wt string, items []string, log io.Writer) []setupItemResult {
	if len(items) == 0 {
		return nil
	}
	out := make([]setupItemResult, 0, len(items))
	src, err := os.OpenRoot(main)
	if err != nil {
		for _, it := range items {
			out = append(out, logItem(log, "copy", refusedItem(it, "the main checkout cannot be opened")))
		}
		return out
	}
	defer src.Close()
	dst, err := os.OpenRoot(wt)
	if err != nil {
		for _, it := range items {
			out = append(out, logItem(log, "copy", refusedItem(it, "the worktree cannot be opened")))
		}
		return out
	}
	defer dst.Close()
	for _, it := range items {
		out = append(out, logItem(log, "copy", copySetupFile(src, dst, it)))
	}
	return out
}

func logItem(w io.Writer, verb string, r setupItemResult) setupItemResult {
	if r.Reason != "" {
		fmt.Fprintf(w, "%s %s: %s (%s)\n", verb, plainText(r.Item), r.State, r.Reason)
	} else {
		fmt.Fprintf(w, "%s %s: %s\n", verb, plainText(r.Item), r.State)
	}
	return r
}

func copySetupFile(src, dst *os.Root, item string) setupItemResult {
	if reason := setupItemProblem(item); reason != "" {
		return refusedItem(item, reason)
	}
	rel := filepath.FromSlash(item)
	fi, reason := setupSource(src, rel)
	if reason != "" {
		return refusedItem(item, reason)
	}
	if fi.Size() > maxEnvCompare {
		return refusedItem(item, fmt.Sprintf("larger than %d MiB", maxEnvCompare>>20))
	}
	if r, ok := setupTargetFree(dst, item); !ok {
		return r
	}
	in, err := envOpen(src, rel, fi)
	if err != nil {
		return refusedItem(item, "changed while copied")
	}
	defer in.Close()
	if dir := filepath.Dir(rel); dir != "." {
		if err := dst.MkdirAll(dir, 0o700); err != nil {
			return refusedItem(item, "its folder cannot be made in the worktree")
		}
		// MkdirAll follows a symlink made meanwhile; the check again
		// refuses one.
		if r, ok := setupTargetFree(dst, item); !ok {
			return r
		}
	}
	f, err := dst.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if errors.Is(err, fs.ErrExist) {
		return setupItemResult{Item: item, State: "exists"}
	}
	if err != nil {
		return refusedItem(item, "cannot be written in the worktree")
	}
	// The mode as the source has it, the umask aside.
	_ = f.Chmod(fi.Mode().Perm())
	n, err := io.CopyN(f, in, fi.Size()+1)
	cerr := f.Close()
	if err == io.EOF {
		err = nil
	}
	if err != nil || cerr != nil || n != fi.Size() {
		dst.Remove(rel)
		if err == nil && cerr == nil {
			return refusedItem(item, "changed while copied")
		}
		return refusedItem(item, "could not be copied")
	}
	return setupItemResult{Item: item, State: "copied"}
}

// setupSource is rel's info in the main checkout when every folder on its
// way is a real folder and rel a regular file; otherwise why not.
func setupSource(r *os.Root, rel string) (fs.FileInfo, string) {
	parts := strings.Split(rel, string(filepath.Separator))
	for i := range parts {
		p := filepath.Join(parts[:i+1]...)
		fi, err := r.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, "not in the main checkout"
		case err != nil:
			return nil, "cannot be read in the main checkout"
		case fi.Mode()&fs.ModeSymlink != 0:
			return nil, "a symlink is on its way"
		case i < len(parts)-1 && !fi.IsDir():
			return nil, "a part of its path is not a folder"
		case i == len(parts)-1:
			switch {
			case fi.IsDir():
				return nil, "a folder, not a file"
			case !fi.Mode().IsRegular():
				return nil, "not a regular file"
			}
			return fi, ""
		}
	}
	return nil, "not in the main checkout"
}

// setupTargetFree checks item's place in the worktree: nothing is there,
// and every folder on its way that is there is a real folder. ok false
// carries the result to report (exists, or refused).
func setupTargetFree(r *os.Root, item string) (setupItemResult, bool) {
	parts := strings.Split(filepath.FromSlash(item), string(filepath.Separator))
	for i := range parts {
		p := filepath.Join(parts[:i+1]...)
		fi, err := r.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return setupItemResult{}, true
		case err != nil:
			return refusedItem(item, "cannot be read in the worktree"), false
		case i == len(parts)-1:
			return setupItemResult{Item: item, State: "exists"}, false
		case fi.Mode()&fs.ModeSymlink != 0 || !fi.IsDir():
			return refusedItem(item, "a part of its path in the worktree is not a folder"), false
		}
	}
	return setupItemResult{}, true
}

// linkSetupItems makes, for each item, a symlink at <wt>/<item> to
// <main>/<item> (an absolute target that must stay inside the main
// checkout), never over anything there. A Windows folder gets a junction;
// a Windows file symlink the system refuses is reported, not copied
// instead.
func linkSetupItems(main, wt string, items []string, log io.Writer) []setupItemResult {
	if len(items) == 0 {
		return nil
	}
	out := make([]setupItemResult, 0, len(items))
	realMain, err := filepath.EvalSymlinks(main)
	if err != nil {
		for _, it := range items {
			out = append(out, logItem(log, "link", refusedItem(it, "the main checkout cannot be opened")))
		}
		return out
	}
	dst, err := os.OpenRoot(wt)
	if err != nil {
		for _, it := range items {
			out = append(out, logItem(log, "link", refusedItem(it, "the worktree cannot be opened")))
		}
		return out
	}
	defer dst.Close()
	for _, it := range items {
		out = append(out, logItem(log, "link", linkSetupItem(realMain, wt, dst, it)))
	}
	return out
}

func linkSetupItem(realMain, wt string, dst *os.Root, item string) setupItemResult {
	if reason := setupItemProblem(item); reason != "" {
		return refusedItem(item, reason)
	}
	rel := filepath.FromSlash(item)
	target := filepath.Join(realMain, rel)
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		return refusedItem(item, "not in the main checkout")
	}
	if !underDir(realMain, real) {
		return refusedItem(item, "leads outside the main checkout")
	}
	fi, err := os.Stat(real)
	if err != nil {
		return refusedItem(item, "not in the main checkout")
	}
	if !fi.IsDir() && !fi.Mode().IsRegular() {
		return refusedItem(item, "not a regular file or a folder")
	}
	if r, ok := setupTargetFree(dst, item); !ok {
		return r
	}
	if dir := filepath.Dir(rel); dir != "." {
		if err := dst.MkdirAll(dir, 0o700); err != nil {
			return refusedItem(item, "its folder cannot be made in the worktree")
		}
		if r, ok := setupTargetFree(dst, item); !ok {
			return r
		}
	}
	if reason := makeSetupLink(dst, wt, rel, real, fi.IsDir()); reason != "" {
		if reason == "exists" {
			return setupItemResult{Item: item, State: "exists"}
		}
		return refusedItem(item, reason)
	}
	return setupItemResult{Item: item, State: "linked"}
}

// heldSetupLinks is the items of a setup's symlink list that are, in the
// worktree at wt, still the link the setup makes: every folder on the way
// a real folder, the item itself a symlink (a junction on Windows) leading
// to the main checkout's own item, which stays inside the main checkout.
// A remove of the worktree loses nothing with such a link (git never
// follows it), so job finish leaves it out of the dirty check and unlinks
// it before the remove.
func heldSetupLinks(main, wt string, items []string) []string {
	if len(items) == 0 {
		return nil
	}
	realMain, err := filepath.EvalSymlinks(main)
	if err != nil {
		return nil
	}
	root, err := os.OpenRoot(wt)
	if err != nil {
		return nil
	}
	defer root.Close()
	var out []string
	for _, it := range items {
		if setupLinkHeld(realMain, wt, root, it) {
			out = append(out, it)
		}
	}
	return out
}

func setupLinkHeld(realMain, wt string, root *os.Root, item string) bool {
	if setupItemProblem(item) != "" {
		return false
	}
	rel := filepath.FromSlash(item)
	parts := strings.Split(rel, string(filepath.Separator))
	for i := range parts {
		fi, err := root.Lstat(filepath.Join(parts[:i+1]...))
		switch {
		case err != nil:
			return false
		case i < len(parts)-1 && (!fi.IsDir() || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0):
			return false
		case i == len(parts)-1 && fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0:
			return false
		}
	}
	real, err := filepath.EvalSymlinks(filepath.Join(realMain, rel))
	if err != nil || !underDir(realMain, real) {
		return false
	}
	want, err := os.Stat(real)
	if err != nil {
		return false
	}
	got, err := os.Stat(filepath.Join(wt, rel))
	return err == nil && os.SameFile(got, want)
}

// unlinkSetupLinks removes from the worktree at wt each of items that is
// still the setup's link (heldSetupLinks), the link only, never what it
// leads to. A link it cannot remove stays, for the remove's own dirty
// check to refuse.
func unlinkSetupLinks(main, wt string, items []string) {
	held := heldSetupLinks(main, wt, items)
	if len(held) == 0 {
		return
	}
	root, err := os.OpenRoot(wt)
	if err != nil {
		return
	}
	defer root.Close()
	for _, it := range held {
		if err := root.Remove(filepath.FromSlash(it)); err != nil {
			log.Printf("worktree setup: unlink %s in %s: %v", plainText(it), filepath.Base(wt), err)
		}
	}
}
