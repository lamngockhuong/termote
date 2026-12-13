//go:build !production

package core

import "os"

// devtoolsArgs: a development build opens remote debugging when
// DevtoolsPortEnv names a port.
func devtoolsArgs() []string { return devtoolsArgsFor(os.Getenv(DevtoolsPortEnv)) }
