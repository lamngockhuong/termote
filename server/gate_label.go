package main

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// gateMaxLabel is the longest label, in characters.
const gateMaxLabel = 80

// gateSubcommands are the programs whose first argument is a word of their
// own, with the words Termote knows. Any other argument may hold a password, a
// path or a repository's own text, so it never goes into a label.
var gateSubcommands = map[string][]string{
	"go":        {"build", "generate", "install", "run", "test", "vet"},
	"cargo":     {"bench", "build", "check", "clippy", "doc", "install", "nextest", "run", "test"},
	"npm":       {"ci", "install", "run", "test"},
	"pnpm":      {"build", "dlx", "exec", "install", "lint", "run", "test"},
	"yarn":      {"build", "install", "lint", "run", "test"},
	"bun":       {"build", "install", "run", "test"},
	"docker":    {"build", "buildx", "compose", "pull", "run"},
	"podman":    {"build", "pull", "run"},
	"dotnet":    {"build", "publish", "restore", "test"},
	"mvn":       {"compile", "install", "package", "test", "verify"},
	"gradle":    {"assemble", "build", "check", "test"},
	"gradlew":   {"assemble", "build", "check", "test"},
	"swift":     {"build", "test"},
	"flutter":   {"build", "test"},
	"make":      {"all", "build", "check", "install", "test"},
	"bazel":     {"build", "run", "test"},
	"uv":        {"pip", "run", "sync"},
	"terraform": {"apply", "init", "plan"},
}

// gateAutoLabel names a command by its program, with its first argument when
// that is a known word.
func gateAutoLabel(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	name := baseName(argv[0])
	for _, ext := range []string{".exe", ".cmd", ".bat", ".com"} {
		if len(name) > len(ext) && strings.EqualFold(name[len(name)-len(ext):], ext) {
			name = name[:len(name)-len(ext)]
			break
		}
	}
	name = cutLabel(name)
	if len(argv) > 1 && slices.Contains(gateSubcommands[strings.ToLower(name)], argv[1]) {
		name += " " + argv[1]
	}
	return name
}

// gateGivenLabel cleans the label a user gave: one line, no hidden
// characters, each path cut to its last name.
func gateGivenLabel(s string) string {
	words := strings.FieldsFunc(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		return r
	}, s), func(r rune) bool { return r == ' ' })
	for i, w := range words {
		words[i] = baseName(w)
	}
	return cutLabel(strings.Join(words, " "))
}

// baseName is the last name of a path written with either separator.
func baseName(p string) string {
	p = strings.TrimRight(p, `/\`)
	return p[strings.LastIndexAny(p, `/\`)+1:]
}

func cutLabel(s string) string {
	r := []rune(strings.TrimSpace(plainText(s)))
	return string(r[:min(len(r), gateMaxLabel)])
}

// gateAgent names the coding agent whose shell this process runs in, "" for a
// person's.
func gateAgent(getenv func(string) string) string {
	switch {
	case getenv("CLAUDECODE") != "":
		return "claude"
	case getenv("CODEX_SANDBOX") != "" || getenv("CODEX_THREAD_ID") != "" || getenv("CODEX_CI") != "":
		return "codex"
	case getenv("OPENCODE") != "":
		return "opencode"
	}
	return ""
}

// gateWorktree is the top directory of the work tree holding dir, else dir.
func gateWorktree(dir string) string {
	if root := gateProjectRoot(dir); root != "" {
		return root
	}
	return filepath.Clean(dir)
}

// foldGatePath is one spelling of a path, for comparing.
func foldGatePath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}
