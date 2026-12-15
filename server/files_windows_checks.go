package main

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// The checks of a path Windows opens, shared by files/open-windows (a server
// under WSL, which hands the path to explorer.exe) and files/open-local (a
// server on Windows itself, whose path the desktop app hands to Explorer):
// which files Windows runs as a program, which names it reads as another
// path, and which folders Explorer reaches out of while it shows them.

// openViews: the extensions, lowercase, of a file the system opens to show
// it (text, code, a PDF or a picture) with the program installed for it, on
// Windows (files/open-windows, files/open-local) as on macOS and Linux
// (files/open-local, openMayRun). Any other extension may run: a deny list
// kept missing types Windows or a common program runs on open (.sh with Git
// for Windows, .py with the py launcher, .wsb, a theme, a disk image; .command
// and .tool in Terminal, .fileloc and .webloc on macOS; .desktop on Linux), so
// an extension not listed here asks first. Left out too: a type whose program
// acts on what the file says as it opens it (Office and RTF fetch a remote
// template or picture, Excel opens a .csv, an .xml names the Office program to
// open it with, a browser opens .html, .svg and .epub, an interpreter may be
// the default program for .lua or .jl, Photoshop and ExtendScript run a .jsx,
// WinGHCi a .hs, and a media player such as VLC reads a sound or a video by
// its content, a playlist naming another computer's share among them; .ts and
// .mts are MPEG transport streams as well as TypeScript), and .zip, which
// Explorer shows as a folder without the folder check and other systems
// unpack.
var openViews = map[string]bool{}

func init() {
	for _, ext := range strings.Fields(`
		.txt .text .md .markdown .rst .adoc .log .json .jsonc .json5 .ndjson .yaml .yml .toml
		.css .scss .less .diff .patch .sql .graphql .proto .tex .bib
		.c .h .cc .cpp .cxx .hpp .hh .cs .go .rs .java .kt .kts .scala .swift .m .mm .dart .zig .nim
		.tsx .cts .mjs .cjs .vue .svelte .astro .ex .exs .erl .ml .clj .r
		.png .jpg .jpeg .gif .webp .bmp .ico .tif .tiff .heic .heif .avif
		.pdf`) {
		openViews[ext] = true
	}
}

// extViewed: ext (with its dot) is one openViews lists. One holding a byte
// beyond ASCII is not, whatever it looks like: Windows folds case its own way
// (U+017F, a long s, is an S to it, not to strings.ToLower), and macOS
// matches a type by a name folded and normalized its own way.
func extViewed(ext string) bool {
	for i := 0; i < len(ext); i++ {
		if ext[i] >= 0x80 {
			return false
		}
	}
	return openViews[strings.ToLower(ext)]
}

// windowsMayRun: Windows may run the file name when it opens it, unless its
// extension is one it opens to show (extViewed). A name with no extension
// makes Windows ask which program to open it with.
func windowsMayRun(name string) bool {
	ext := filepath.Ext(name)
	if ext == "" {
		return false
	}
	return !extViewed(ext)
}

// openMayRun: opening name, a file or a folder of mode, may make the system
// run it as a program, so files/open-local asks first (run). Windows keeps
// the rules of files/open-windows (windowsMayRun, windowsFolderMayRun).
// macOS and Linux are stricter, since they run what Windows asks about: a
// name with no extension (macOS opens a Unix program in Terminal, which runs
// it), a file with any execute bit, whatever its extension, and an extension
// not in openViews (.desktop, .command, .webloc...). On macOS every folder
// with an extension asks too: LaunchServices takes many such folders for a
// bundle (an app, a plug-in) and runs it, and a list of bundle extensions
// would miss some.
func openMayRun(goos, name string, mode fs.FileMode) bool {
	if goos == "windows" {
		if mode.IsDir() {
			return windowsFolderMayRun(name)
		}
		return windowsMayRun(name)
	}
	ext := filepath.Ext(name)
	if mode.IsDir() {
		return goos == "darwin" && ext != ""
	}
	return ext == "" || mode&0o111 != 0 || !extViewed(ext)
}

// windowsRootReadsAsIs: root, a pane root on Windows itself, is a full drive
// path (C:\x) or a share (\\host\share\x) whose names Windows reads as
// they are (windowsReadsAsIs, a backslash separating): never a device or
// \\?\ path, a drive-relative one (C:x), a stream, or a name losing a
// trailing dot or space.
func windowsRootReadsAsIs(root string) bool {
	var rest string
	switch {
	case len(root) >= 3 && (root[0]|0x20) >= 'a' && (root[0]|0x20) <= 'z' && root[1] == ':' && root[2] == '\\':
		rest = root[3:]
	case strings.HasPrefix(root, `\\`):
		rest = root[2:]
		// A host and a share at least
		if host, share, ok := strings.Cut(rest, `\`); !ok || host == "" || strings.SplitN(share, `\`, 2)[0] == "" {
			return false
		}
	default:
		return false
	}
	if rest == "" {
		return true
	}
	if strings.Contains(rest, "/") {
		return false
	}
	for _, c := range strings.Split(rest, `\`) {
		if c == "" || c == "." || c == ".." {
			return false
		}
	}
	return windowsReadsAsIs(strings.ReplaceAll(rest, `\`, "/"))
}

// windowsShowReaches reports whether Explorer reaches out of the folders it
// shows (folderReaches) when it opens rel under the pane root root, a folder
// when dir, or with sel shows rel selected in the folder holding it: a shell
// object on the way that holds a shortcut (shellsOnWayReach), the folder
// Explorer lists (rel itself, or the one holding it), and the folders its
// navigation pane shows on the way there (ancestorsReach). Selecting the
// root lists the folder above it, read as a root of its own. thumbs: see
// folderReaches.
func windowsShowReaches(root, rel string, dir, sel, thumbs bool) (bool, error) {
	rt, err := os.OpenRoot(root)
	if err != nil {
		return false, err
	}
	defer rt.Close()
	if reaches, err := shellsOnWayReach(rt, root, rel); reaches || err != nil {
		return reaches, err
	}
	switch {
	case sel && rel == ".":
		above, err := os.OpenRoot(filepath.Dir(root))
		if err != nil {
			return false, err
		}
		defer above.Close()
		seen := 0
		return folderShows(above, ".", filepath.Base(root), &seen, windowsReaches, thumbs)
	case sel:
		// The item itself, a shell object, is left to run
		parent, seen := filepath.Dir(rel), 0
		if reaches, err := folderShows(rt, parent, filepath.Base(rel), &seen, windowsReaches, thumbs); reaches || err != nil || parent == "." {
			return reaches, err
		}
		return ancestorsReach(rt, parent)
	case dir && rel == ".":
		return folderReaches(rt, ".", thumbs)
	case dir:
		if reaches, err := folderReaches(rt, rel, thumbs); reaches || err != nil {
			return reaches, err
		}
		return ancestorsReach(rt, rel)
	}
	return false, nil
}

// checkReaches refuses a folder Explorer would reach out of while it shows
// it (folderReaches, ancestorsReach); an error reading it refuses it too.
func checkReaches(reaches bool, err error) error {
	if err != nil {
		log.Printf("files open: %v", err)
		return errWSLReaches
	}
	if reaches {
		return errWSLReaches
	}
	return nil
}

// windowsFolderMayRun: a folder named like x.{CLSID} is a shell object to
// Explorer, not a folder, a trailing dot or space included (windowsTrim).
func windowsFolderMayRun(name string) bool {
	return strings.HasPrefix(filepath.Ext(windowsTrim(name)), ".{")
}

// windowsTrim is name as Win32 reads it: a name ending in dots or spaces,
// which Linux can write under /mnt/c, loses them (`x.{CLSID}.`, `a.lnk `).
func windowsTrim(name string) string {
	return strings.TrimRight(name, ". ")
}

// shellFoldersOnWay lists, as absolute paths from the top down, the folders
// on the way to rel under root that are shell objects, whose handler
// Explorer runs to reach what is below them: the root and the folders above
// it included (a pane root can sit in an unpacked archive), rel itself not.
func shellFoldersOnWay(root, rel string) []string {
	var shells []string
	for dir := filepath.Join(root, filepath.Dir(rel)); ; dir = filepath.Dir(dir) {
		if windowsFolderMayRun(filepath.Base(dir)) {
			shells = append([]string{dir}, shells...)
		}
		if filepath.Dir(dir) == dir {
			return shells
		}
	}
}

// shellsOnWayReach reports whether a shell object on the way to rel holds
// an entry windowsReaches names (a Folder Shortcut's target.lnk), or whether
// there are two: run or not, the handler follows it. One under root is read through rt; one above
// it, which only the server's own path names, is opened as a root of its own.
func shellsOnWayReach(rt *os.Root, root, rel string) (bool, error) {
	shells := shellFoldersOnWay(root, rel)
	// Two shell objects on the way, nested at any depth: the inner one's
	// handler runs through the outer one's, which run did not name.
	if len(shells) > 1 {
		return true, nil
	}
	for _, dir := range shells {
		var reaches bool
		var err error
		if under, rerr := filepath.Rel(root, dir); rerr == nil && under != ".." && !strings.HasPrefix(under, ".."+string(filepath.Separator)) {
			reaches, err = folderReaches(rt, under, false)
		} else {
			var above *os.Root
			if above, err = os.OpenRoot(dir); err == nil {
				reaches, err = folderReaches(above, ".", false)
				above.Close()
			}
		}
		if reaches || err != nil {
			return reaches, err
		}
	}
	return false, nil
}

// windowsReaches: names of files that make Explorer reach a location they
// name (another computer's share among them) while it only shows the folder
// holding them: their icon, their thumbnail (a theme's wallpaper) or the
// folder's settings come from there. An extension holding a byte beyond
// ASCII counts as one, as for windowsMayRun: `.ſcf` is a .scf to Windows.
// A trailing dot or space is read as Win32 reads it (windowsTrim).
func windowsReaches(name string) bool {
	name = windowsTrim(name)
	ext := filepath.Ext(name)
	for i := 0; i < len(ext); i++ {
		if ext[i] >= 0x80 {
			return true
		}
	}
	switch strings.ToLower(ext) {
	case ".url", ".lnk", ".scf", ".library-ms", ".searchconnector-ms", ".search-ms", ".website",
		".theme", ".themepack", ".deskthemepack", ".pif", ".settingcontent-ms":
		return true
	}
	return windowsNamesDesktopINI(name)
}

// windowsNamesDesktopINI: Windows may read name as desktop.ini, in any case;
// a letter beyond ASCII stands for any letter, since Windows folds case its
// own way (`desktop.ıni` with a dotless i), and a trailing dot or space is
// dropped (windowsTrim).
func windowsNamesDesktopINI(name string) bool {
	const want = "desktop.ini"
	i := 0
	for _, r := range windowsTrim(name) {
		if i == len(want) {
			return false
		}
		if r < 0x80 && !strings.EqualFold(string(r), want[i:i+1]) || r >= 0x80 && want[i] == '.' {
			return false
		}
		i++
	}
	return i == len(want)
}

// windowsFolderEntriesMost bounds the entries read to look for one that
// windowsReaches: a folder holding more, its subfolders' entries counted
// too, is refused, as if it held one.
const windowsFolderEntriesMost = 10000

// folderReaches reports whether the folder dir (under rt) directly holds an
// entry windowsReaches names, or a subfolder holding a desktop.ini (Explorer
// reads a subfolder's own settings and icon to show it) or an entry
// entryReaches names (its thumbnail is drawn from the pictures in it) when
// thumbs is set, or more entries than can be looked at. A shortcut deeper
// down is not shown, so not read.
func folderReaches(rt *os.Root, dir string, thumbs bool) (bool, error) {
	seen := 0
	return folderShows(rt, dir, "", &seen, windowsReaches, thumbs)
}

// ancestorsReach reports whether a folder Explorer's navigation pane shows
// on the way to the folder rel (under rt) reaches: expanded to it, the pane
// shows each folder from the root down and the folders beside each, and
// reads their desktop.ini to draw them. Folders above the root are the
// user's own, not a repository's.
func ancestorsReach(rt *os.Root, rel string) (bool, error) {
	seen := 0
	for way, dir := rel, filepath.Dir(rel); ; way, dir = dir, filepath.Dir(dir) {
		if reaches, err := folderShows(rt, dir, filepath.Base(way), &seen, windowsNamesDesktopINI, false); reaches || err != nil {
			return reaches, err
		}
		if dir == "." {
			return false, nil
		}
	}
}

// folderShows reports whether dir directly holds an entry match names, a
// shell object (x.{CLSID}, whose handler Explorer runs to show it), or a
// subfolder holding a desktop.ini, or more entries than can be looked at.
// A shell object named way, the one on the way to the folder opened, is
// left to the question checkOpenWindows asks (run).
// A link to a folder counts as a subfolder, since Windows may follow it. An
// entry entryReaches names refuses dir; with thumbs, so does one in a
// subfolder: Explorer draws a subfolder's thumbnail from the pictures in it.
func folderShows(rt *os.Root, dir, way string, seen *int, match func(string) bool, thumbs bool) (bool, error) {
	var subdirs []string
	reaches, err := readFolderNames(rt, dir, seen, func(e fs.DirEntry) bool {
		if match(e.Name()) || e.Name() != way && windowsFolderMayRun(e.Name()) {
			return true
		}
		folder, reaches := entryReaches(rt, dir, e)
		if folder {
			subdirs = append(subdirs, e.Name())
		}
		return reaches
	})
	if reaches || err != nil {
		return reaches, err
	}
	for _, sub := range subdirs {
		sd := filepath.Join(dir, sub)
		reaches, err := readFolderNames(rt, sd, seen, func(e fs.DirEntry) bool {
			if windowsNamesDesktopINI(e.Name()) {
				return true
			}
			if !thumbs {
				return false
			}
			_, reaches := entryReaches(rt, sd, e)
			return reaches
		})
		if reaches || err != nil {
			return reaches, err
		}
	}
	return false, nil
}

// entryReaches reads the entry e of dir (under rt) as Windows may: folder
// for a folder or a link to one (Windows may follow it), reaches for a link
// that cannot be followed inside the root, one to nothing included (an NT
// link to another computer's share under /mnt/c may show so to Linux), or
// an entry neither a file nor a folder.
func entryReaches(rt *os.Root, dir string, e fs.DirEntry) (folder, reaches bool) {
	switch {
	case e.IsDir():
		return true, false
	case e.Type()&fs.ModeSymlink != 0:
		fi, err := rt.Stat(filepath.Join(dir, e.Name()))
		if err != nil {
			return false, true
		}
		return fi.IsDir(), !fi.IsDir() && !fi.Mode().IsRegular()
	case !e.Type().IsRegular():
		return false, true
	}
	return false, false
}

// readFolderNames calls match on each entry of dir until it answers true,
// counting the entries in seen; past windowsFolderEntriesMost it answers
// true as well.
func readFolderNames(rt *os.Root, dir string, seen *int, match func(fs.DirEntry) bool) (bool, error) {
	d, err := rt.Open(dir)
	if err != nil {
		return false, err
	}
	defer d.Close()
	for {
		entries, err := d.ReadDir(256)
		for _, e := range entries {
			if match(e) {
				return true, nil
			}
		}
		*seen += len(entries)
		if *seen > windowsFolderEntriesMost {
			return true, nil
		}
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
}

// windowsReadsAsIs: Windows names the Linux path p as the same file. A `\`
// in a Linux name is a separator to Windows (`..\x` climbs out of the
// root), explorer.exe splits its argument at a comma, `:` names a stream, a
// component ending in a dot or a space loses it (`a.cmd.` is `a.cmd`), and
// `* ? " < > |` and control characters are not allowed in a Windows name.
func windowsReadsAsIs(p string) bool {
	if strings.ContainsAny(p, `\:*?"<>|,`) {
		return false
	}
	for _, r := range p {
		// U+F000 to U+F0FF: WSL shows a Linux name holding one of the
		// characters above to Windows with that character moved there, and
		// moves it back on access, so `d\uF03A` opens the Linux `d:`.
		if r < 0x20 || r >= 0xf000 && r <= 0xf0ff {
			return false
		}
	}
	for _, c := range strings.Split(p, "/") {
		if strings.HasSuffix(c, ".") || strings.HasSuffix(c, " ") {
			return false
		}
	}
	return true
}
