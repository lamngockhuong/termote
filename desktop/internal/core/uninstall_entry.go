package core

// syncInstalledVersion brings the Windows installer's Apps & features entry
// to version when this copy is the installed one (uninstall_entry_windows.go);
// a variable so tests see when it runs.
var syncInstalledVersion = syncUninstallEntry

// ConfirmStart is called once the main window exists. A copy an update
// started (confirm not nil) tells the old copy it came up: false when the
// old copy gave up on it meanwhile, and this copy must end. Only a start
// that is final, and of a release build, syncs the installed version, so
// Apps & features never names a version that is about to be put back.
func ConfirmStart(confirm func() bool, version string) bool {
	if confirm != nil && !confirm() {
		return false
	}
	if version != DevVersion {
		syncInstalledVersion(version)
	}
	return true
}
