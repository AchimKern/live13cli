//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const platformCanRestart = true

// appEnv carries Live's path into PowerShell. The path goes in as an environment
// variable, never spliced into the script, so no path can change the script's meaning.
const appEnv = "LIVE13CLI_RESTART_APP"

// liveExe matches Live's own program, not its helpers (Ableton Index, the Push driver):
// ...\Program\Ableton Live <version>.exe
const liveExe = `*\Program\Ableton Live *.exe`

// powershell runs script with app in appEnv and returns its trimmed output.
func powershell(script, app string) (string, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), appEnv+"="+app)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func platformLiveApp(want string) string {
	out, _ := powershell(`Get-Process | Where-Object { $_.Path -like '`+liveExe+`' } | ForEach-Object { $_.Path }`, "")
	for _, app := range strings.Split(out, "\n") {
		app = strings.TrimSpace(app)
		if app != "" && (want == "" || strings.EqualFold(filepath.Clean(app), filepath.Clean(want))) {
			return app
		}
	}
	return ""
}

// platformQuitLive closes Live's main window, as clicking its X does: a dirty set shows
// the Save dialog, which restart then answers through the script.
func platformQuitLive(app string) error {
	_, err := powershell(`Get-Process | Where-Object { $_.Path -eq $env:`+appEnv+` } | ForEach-Object { [void]$_.CloseMainWindow() }`, app)
	return err
}

// platformOpenLive starts Live detached, so it keeps running after this command ends.
func platformOpenLive(app string) error {
	_, err := powershell(`Start-Process -FilePath $env:`+appEnv+` -WorkingDirectory (Split-Path $env:`+appEnv+`)`, app)
	return err
}
