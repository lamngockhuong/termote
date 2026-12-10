// termote-spike-probe reports what a process sees from where it runs: inside
// the MSIX package's container (started by Invoke-CommandInDesktopPackage,
// like a child of the packaged app) or outside it. It never reads a file's
// content except the tiny current.txt, and writes only its own test files
// and registry values (mode write), which msix-spike.ps1 removes.
//
//	termote-spike-probe -mode see   -out <file.json>
//	termote-spike-probe -mode write -tag <tag> -out <file.json>
package main

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

type entry struct {
	Name string    `json:"name"`
	Size int64     `json:"size"`
	Mod  time.Time `json:"mod"`
	Dir  bool      `json:"dir"`
}

type listing struct {
	Path    string  `json:"path"`
	Error   string  `json:"error,omitempty"`
	Entries []entry `json:"entries,omitempty"`
}

type report struct {
	Mode          string            `json:"mode"`
	Tag           string            `json:"tag,omitempty"`
	Time          time.Time         `json:"time"`
	PackageName   string            `json:"packageFullName"`
	PackageError  uint32            `json:"packageError"`
	Exe           string            `json:"exe"`
	ExeError      string            `json:"exeError,omitempty"`
	EvalSymlinks  string            `json:"evalSymlinks,omitempty"`
	EvalError     string            `json:"evalSymlinksError,omitempty"`
	UserConfigDir string            `json:"userConfigDir"`
	UserCacheDir  string            `json:"userCacheDir"`
	Env           map[string]string `json:"env"`
	EnvPathHKCU   string            `json:"hkcuEnvironmentPath"`
	EnvPathError  string            `json:"hkcuEnvironmentPathError,omitempty"`
	CurrentTxt    string            `json:"currentTxt,omitempty"`
	Listings      []listing         `json:"listings,omitempty"`
	StartupVbs    bool              `json:"startupVbsExists"`
	ProbeRegSeen  []string          `json:"probeRegistryValuesSeen,omitempty"`
	Writes        map[string]string `json:"writes,omitempty"`
}

// packageName is GetCurrentPackageFullName: the name, or the error code
// (15700 APPMODEL_ERROR_NO_PACKAGE outside a package).
func packageName() (string, uint32) {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentPackageFullName")
	if proc.Find() != nil {
		return "", 0xFFFFFFFF
	}
	var n uint32
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&n)), 0)
	if r != 122 { // ERROR_INSUFFICIENT_BUFFER
		return "", uint32(r)
	}
	buf := make([]uint16, n)
	r, _, _ = proc.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return "", uint32(r)
	}
	return syscall.UTF16ToString(buf), 0
}

func list(dir string) listing {
	l := listing{Path: dir}
	ents, err := os.ReadDir(dir)
	if err != nil {
		l.Error = err.Error()
		return l
	}
	for _, e := range ents {
		en := entry{Name: e.Name(), Dir: e.IsDir()}
		if info, err := e.Info(); err == nil {
			en.Size, en.Mod = info.Size(), info.ModTime().UTC()
		}
		l.Entries = append(l.Entries, en)
	}
	return l
}

func probeDirs() (roaming, local string) {
	return filepath.Join(os.Getenv("APPDATA"), "termote-spike-probe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "termote-spike-probe")
}

const probeKey = `Software\TermoteSpikeProbe`

func errText(err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	return "ok"
}

// write makes, with tag in each name: a new file in a new folder under
// Roaming and Local AppData by temp+rename (the CLI saves its config so), a
// line appended to seed.txt the script created outside the package first, a
// new file in %TEMP%, a value in a new registry key and one in the seed key
// the script created outside first.
func write(tag string) map[string]string {
	w := map[string]string{}
	roaming, local := probeDirs()
	for name, dir := range map[string]string{"roamingNew": roaming, "localNew": local} {
		err := os.MkdirAll(dir, 0o755)
		if err == nil {
			tmp := filepath.Join(dir, "new-"+tag+".txt.tmp")
			if err = os.WriteFile(tmp, []byte(tag+"\n"), 0o644); err == nil {
				err = os.Rename(tmp, filepath.Join(dir, "new-"+tag+".txt"))
			}
		}
		w[name] = errText(err)
	}
	f, err := os.OpenFile(filepath.Join(roaming, "seed.txt"), os.O_WRONLY|os.O_APPEND, 0)
	if err == nil {
		_, err = f.WriteString(tag + "\n")
		f.Close()
	}
	w["roamingSeedAppend"] = errText(err)
	w["tempNew"] = errText(os.WriteFile(filepath.Join(os.TempDir(), "termote-spike-probe-"+tag+".txt"), []byte(tag), 0o644))
	k, _, err := registry.CreateKey(registry.CURRENT_USER, probeKey+`\New-`+tag, registry.SET_VALUE)
	if err == nil {
		err = k.SetStringValue("tag", tag)
		k.Close()
	}
	w["registryNewKey"] = errText(err)
	k, err = registry.OpenKey(registry.CURRENT_USER, probeKey+`\Seed`, registry.SET_VALUE)
	if err == nil {
		err = k.SetStringValue(tag, "1")
		k.Close()
	}
	w["registrySeedValue"] = errText(err)
	return w
}

func main() {
	mode := flag.String("mode", "see", "see or write")
	tag := flag.String("tag", "", "names the test files and values (write)")
	out := flag.String("out", "", "the JSON report's path (outside AppData)")
	flag.Parse()
	if *out == "" || (*mode == "write" && *tag == "") {
		os.Exit(2)
	}
	r := report{Mode: *mode, Tag: *tag, Time: time.Now().UTC(), Env: map[string]string{}}
	r.PackageName, r.PackageError = packageName()
	exe, err := os.Executable()
	r.Exe = exe
	if err != nil {
		r.ExeError = err.Error()
	} else if p, err := filepath.EvalSymlinks(exe); err != nil {
		r.EvalError = err.Error()
	} else {
		r.EvalSymlinks = p
	}
	r.UserConfigDir, _ = os.UserConfigDir()
	r.UserCacheDir, _ = os.UserCacheDir()
	for _, v := range []string{"APPDATA", "LOCALAPPDATA", "TEMP", "USERPROFILE", "PATH"} {
		r.Env[v] = os.Getenv(v)
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE); err == nil {
		r.EnvPathHKCU, _, err = k.GetStringValue("Path")
		if err != nil {
			r.EnvPathError = err.Error()
		}
		k.Close()
	} else {
		r.EnvPathError = err.Error()
	}
	appData, localAppData := os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
	if b, err := os.ReadFile(filepath.Join(localAppData, "termote", "current.txt")); err == nil && len(b) < 64 {
		r.CurrentTxt = strings.TrimSpace(string(b))
	}
	roaming, local := probeDirs()
	for _, d := range []string{
		filepath.Join(appData, "termote"),
		filepath.Join(localAppData, "termote"),
		filepath.Join(localAppData, "termote", "state"),
		filepath.Join(localAppData, "termote", "versions"),
		filepath.Join(localAppData, "termote-desktop"),
		filepath.Join(localAppData, "termote-desktop-store"),
		filepath.Join(appData, "termote-desktop.exe"),
		roaming, local,
	} {
		r.Listings = append(r.Listings, list(d))
	}
	_, err = os.Stat(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "Termote.vbs"))
	r.StartupVbs = err == nil
	if k, err := registry.OpenKey(registry.CURRENT_USER, probeKey+`\Seed`, registry.QUERY_VALUE); err == nil {
		r.ProbeRegSeen, _ = k.ReadValueNames(-1)
		k.Close()
	}
	if *mode == "write" {
		r.Writes = write(*tag)
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	// Written whole, then renamed: the script reads it as soon as it exists.
	if err := os.WriteFile(*out+".tmp", b, 0o644); err != nil {
		os.Exit(1)
	}
	if err := os.Rename(*out+".tmp", *out); err != nil {
		os.Exit(1)
	}
}
