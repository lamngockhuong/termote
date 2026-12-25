package main

import (
	"os"
	"syscall"
)

// gateSignals are Ctrl-C and Ctrl-Break, and the closing of the console.
func gateSignals() []os.Signal { return []os.Signal{os.Interrupt, syscall.SIGTERM} }

func gateStopSignals() []os.Signal { return nil }

func stopSelf() {}

// fromTerminal: every signal here comes from the console.
func fromTerminal(os.Signal) bool { return true }
