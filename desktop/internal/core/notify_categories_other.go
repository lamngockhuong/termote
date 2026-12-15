//go:build !(darwin && cgo)

package core

// RegisterNativeCategories registers nothing here: Windows' categories go
// through Wails (the registry holds their fixed words), Linux shows
// buttons through DBusNotifier, and a macOS build without cgo has none.
func RegisterNativeCategories(string) bool { return false }
