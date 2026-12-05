// Package installer carries copies of Termote's release installers,
// scripts/install.sh and scripts/install.ps1, which the app runs to install
// Termote on a target that has none. The app never downloads an installer:
// these copies come with the app, as its own binary does, and a test keeps
// them equal, byte for byte, to the ones in scripts/. The scripts still
// download the release themselves and check its sha256 and signature.
package installer

import _ "embed"

//go:embed install.sh
var sh []byte

//go:embed install.ps1
var ps1 []byte

// Shell is install.sh, for Linux, macOS and WSL.
func Shell() []byte { return append([]byte(nil), sh...) }

// PowerShell is install.ps1, for Windows.
func PowerShell() []byte { return append([]byte(nil), ps1...) }
