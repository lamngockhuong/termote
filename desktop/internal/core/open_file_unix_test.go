//go:build darwin || linux

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// itemOf is the server's answer for path: its id as fileID writes it.
func itemOf(t *testing.T, path string) openItem {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		t.Fatal(err)
	}
	kind := "file"
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		kind = "dir"
	}
	return openItem{Abs: path, Kind: kind, ID: strconv.FormatUint(uint64(st.Dev), 10) + ":" + strconv.FormatUint(st.Ino, 10)}
}

// recordOpeners stubs startOpener: each command's argv and directory is
// recorded, err answered.
func recordOpeners(t *testing.T, err error) *[][]string {
	t.Helper()
	var argv [][]string
	saved := startOpener
	startOpener = func(cmd *exec.Cmd, checkExit bool) error {
		argv = append(argv, append([]string{cmd.Dir}, cmd.Args...))
		if !checkExit {
			t.Error("exit status not checked")
		}
		return err
	}
	t.Cleanup(func() { startOpener = saved })
	return &argv
}

func writeFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}

// openChecked opens the item the server checked, and refuses a path that
// is now a link, another item, another kind, or gone.
func TestOpenChecked(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	writeFile(t, file, "hi", 0o644)
	item := itemOf(t, file)
	fd, err := openChecked(item, unix.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	unix.Close(fd)
	if fd, err := openChecked(itemOf(t, dir), unix.O_RDONLY); err != nil {
		t.Fatal(err)
	} else {
		unix.Close(fd)
	}

	other := filepath.Join(dir, "b.txt")
	writeFile(t, other, "other", 0o644)
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	fifoItem := itemOf(t, fifo)
	fifoItem.Kind = "file"
	dirAsFile := itemOf(t, dir)
	dirAsFile.Kind = "file"
	fileAsDir := item
	fileAsDir.Kind = "dir"
	for name, bad := range map[string]openItem{
		"link":        {Abs: link, Kind: "file", ID: item.ID},
		"other item":  {Abs: other, Kind: "file", ID: item.ID},
		"gone":        {Abs: filepath.Join(dir, "gone"), Kind: "file", ID: item.ID},
		"fifo":        fifoItem,
		"dir as file": dirAsFile,
		"file as dir": fileAsDir,
	} {
		if _, err := openChecked(bad, unix.O_RDONLY); err != errOpenChanged {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
