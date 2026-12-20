//go:build windows

package main

import "os"

// fileOwner: Windows has no user ids on files. The key file sits in the user's own
// %APPDATA% folder, which other users cannot read.
func fileOwner(fi os.FileInfo) (int, bool) { return 0, false }
