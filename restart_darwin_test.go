//go:build darwin

package main

import (
	"strings"
	"testing"
)

// Phase 2D, B12: the app path reaches osascript as an argument, never inside the script.
func TestQuitArgsPassThePathAsAnArgument(t *testing.T) {
	app := `/Applications/Live “Bêta” "q".app`
	args := quitArgs(app)
	if args[len(args)-1] != app {
		t.Fatalf("last argument %q, want the path", args[len(args)-1])
	}
	for _, a := range args[:len(args)-1] {
		if strings.Contains(a, "Live") {
			t.Errorf("the path is spliced into the script: %q", a)
		}
	}
}
