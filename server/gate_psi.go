package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// gatePSI is Linux's pressure stall information over the last 10 seconds, in
// percent of that time. Memory and IO are the share in which no task could go
// on (the kernel's "full" line): "some" already climbs when one task of many
// waits. CPU has no such line for the whole machine, so it is the share in
// which at least one task waited for a core.
type gatePSI struct {
	CPU    *float64 `json:"cpu"`
	Memory *float64 `json:"memory"`
	IO     *float64 `json:"io"`
}

const psiDir = "/proc/pressure"

// readGatePSI is nil without an error where the kernel has no PSI. With an error
// it holds the shares that could be read, if any.
func readGatePSI() (*gatePSI, error) { return readPSIDir(psiDir) }

func readPSIDir(dir string) (*gatePSI, error) {
	var p gatePSI
	var failed error
	for _, x := range []struct {
		name, line string
		into       **float64
	}{{"cpu", "some", &p.CPU}, {"memory", "full", &p.Memory}, {"io", "full", &p.IO}} {
		b, err := os.ReadFile(filepath.Join(dir, x.name))
		if err == nil {
			*x.into, err = parsePSI(b, x.line)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = err
		}
	}
	if p == (gatePSI{}) {
		return nil, failed
	}
	return &p, failed
}

// parsePSI reads avg10 of the line named kind:
// "some avg10=0.12 avg60=0.60 avg300=0.21 total=39116098".
func parsePSI(b []byte, kind string) (*float64, error) {
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != kind {
			continue
		}
		v, ok := strings.CutPrefix(f[1], "avg10=")
		if !ok {
			break
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || n < 0 || n > 100 {
			break
		}
		return &n, nil
	}
	return nil, errSysFormat
}
