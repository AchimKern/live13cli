//go:build !windows

package main

import (
	"os"
	"syscall"
)

// fileOwner is the user id that owns the file, when the platform says.
func fileOwner(fi os.FileInfo) (int, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}
