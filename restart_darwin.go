//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

const platformCanRestart = true

func platformLiveApp(want string) string {
	out, _ := exec.Command("pgrep", "-fl", `\.app/Contents/MacOS/Live$`).Output()
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if i := strings.Index(line, "/Contents/MacOS/Live"); i > 0 {
			if j := strings.Index(line, " /"); j >= 0 && j < i {
				if app := line[j+1 : i]; want == "" || filepath.Clean(app) == filepath.Clean(want) {
					return app
				}
			}
		}
	}
	return ""
}

func platformQuitLive(app string) error {
	return exec.Command("osascript", quitArgs(app)...).Run()
}

func platformOpenLive(app string) error {
	out, err := exec.Command("open", "-g", "-a", app).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// quitArgs are osascript's arguments to quit app. The path goes in as an argument, never
// spliced into the script, so no path can change the script's meaning. ignoring
// application responses: the quit is answered only after any Save dialog closes.
func quitArgs(app string) []string {
	return []string{
		"-e", "on run argv",
		"-e", "ignoring application responses",
		"-e", "tell application (item 1 of argv) to quit",
		"-e", "end ignoring",
		"-e", "end run",
		app,
	}
}
