package main

import "errors"

// endProcess: Windows can only kill another process, so nothing is ended.
func endProcess(int, string) error { return errors.New("no clean way to end an agent on Windows") }
