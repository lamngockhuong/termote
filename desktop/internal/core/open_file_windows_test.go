package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// winItemOf is the server's answer for path: its id as fileID writes it.
func winItemOf(t *testing.T, path string) openItem {
	t.Helper()
	name, _ := windows.UTF16PtrFromString(path)
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	var d windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &d); err != nil {
		t.Fatal(err)
	}
	kind := "file"
	if d.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		kind = "dir"
	}
	index := uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)
	return openItem{Abs: path, Kind: kind, ID: strconv.FormatUint(uint64(d.VolumeSerialNumber), 10) + ":" + strconv.FormatUint(index, 10)}
}

// Explorer's command line: its path quoted, "/select, " then the quoted
// path as an argument of its own.
func TestExplorerLine(t *testing.T) {
	if got := explorerLine(`C:\Windows\explorer.exe`, `C:\a b\c.txt`, false); got != `"C:\Windows\explorer.exe" "C:\a b\c.txt"` {
		t.Fatal(got)
	}
	if got := explorerLine(`C:\Windows\explorer.exe`, `C:\a b\c.txt`, true); got != `"C:\Windows\explorer.exe" /select, "C:\a b\c.txt"` {
		t.Fatal(got)
	}
}

// Explorer from the Windows directory opens the item the server checked,
// its exit status not read; another item, kind, a link or a quote in the
// path is refused before it runs.
func TestWindowsOpen(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "my notes.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var lines []string
	saved := startOpener
	startOpener = func(cmd *exec.Cmd, checkExit bool) error {
		if checkExit || !strings.EqualFold(filepath.Base(cmd.Path), "explorer.exe") || cmd.Dir == "" {
			t.Errorf("%s %v %q", cmd.Path, checkExit, cmd.Dir)
		}
		lines = append(lines, cmd.SysProcAttr.CmdLine)
		return nil
	}
	defer func() { startOpener = saved }()
	item := winItemOf(t, file)
	if err := systemOpen(context.Background(), item, false, false); err != nil {
		t.Fatal(err)
	}
	if err := systemOpen(context.Background(), winItemOf(t, dir), true, false); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || !strings.HasSuffix(lines[0], `" "`+file+`"`) || !strings.HasSuffix(lines[1], `" /select, "`+dir+`"`) {
		t.Fatalf("%q", lines)
	}
	other := item
	other.ID = "0:0"
	asDir := item
	asDir.Kind = "dir"
	for name, bad := range map[string]openItem{
		"other": other, "kind": asDir, "gone": {Abs: filepath.Join(dir, "gone"), Kind: "file", ID: item.ID},
		"nul": {Abs: file + "\x00", Kind: "file", ID: item.ID},
	} {
		if err := systemOpen(context.Background(), bad, false, false); err != errOpenChanged {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := systemOpen(context.Background(), openItem{Abs: `C:\a"b`, Kind: "file", ID: "1:2"}, false, false); err != errOpenQuote {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(file, link); err == nil {
		linked := item
		linked.Abs = link
		if err := systemOpen(context.Background(), linked, false, false); err != errOpenChanged {
			t.Fatalf("link: %v", err)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("%q", lines)
	}
}
