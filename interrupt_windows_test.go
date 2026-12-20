//go:build windows

package main

import "testing"

// needSelfInterrupt skips: a Windows process cannot send Ctrl-C to itself alone.
func needSelfInterrupt(t *testing.T) { t.Skip("Windows cannot send Ctrl-C to its own process") }

func interruptSelf() { panic("interruptSelf on Windows: call needSelfInterrupt first") }
