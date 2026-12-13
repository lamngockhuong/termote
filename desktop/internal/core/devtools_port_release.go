//go:build production

package core

// devtoolsArgs: a release build (-tags production) never opens remote
// debugging, whatever DevtoolsPortEnv says.
func devtoolsArgs() []string { return nil }
