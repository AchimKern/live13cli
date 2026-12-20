//go:build windows

package main

import (
	"strings"
	"testing"
)

// The app path reaches PowerShell in an environment variable, never inside the script.
func TestPowershellPassesThePathOutsideTheScript(t *testing.T) {
	app := `C:\Live "q" '; Remove-Item x; '.exe`
	out, err := powershell(`Write-Output $env:`+appEnv, app)
	if err != nil || out != app {
		t.Fatalf("got %q, %v; want the path back unchanged", out, err)
	}
}

func TestLiveAppIgnoresProgramsThatAreNotLive(t *testing.T) {
	if app := platformLiveApp(`C:\Not\Live.exe`); app != "" {
		t.Errorf("a Live that is not running was found: %q", app)
	}
	if !strings.Contains(liveExe, `\Program\Ableton Live `) {
		t.Errorf("liveExe %q would match Live's helpers too", liveExe)
	}
}
