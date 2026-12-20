//go:build !windows

package main

import (
	"os"
	"syscall"
	"testing"
)

// needSelfInterrupt: a test that presses Ctrl-C on its own process can run here.
func needSelfInterrupt(t *testing.T) {}

// interruptSelf sends this process the signal Ctrl-C sends.
func interruptSelf() { syscall.Kill(os.Getpid(), syscall.SIGINT) }
