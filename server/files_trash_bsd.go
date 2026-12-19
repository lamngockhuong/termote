//go:build freebsd || openbsd || netbsd

package main

// renameatNoReplace renames through a hard link: these systems have no
// rename flag that refuses to replace the target, and a check before a
// plain rename would leave a window for a file put there in between.
func renameatNoReplace(ofd int, old string, nfd int, new string) error {
	return renameatExcl(ofd, old, nfd, new, linkUnlink)
}

// renameatExcl always takes fallback, for the same reason.
func renameatExcl(ofd int, old string, nfd int, new string, fallback func(int, string, int, string) error) error {
	return fallback(ofd, old, nfd, new)
}
