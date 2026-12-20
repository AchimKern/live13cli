//go:build !darwin && !windows

package main

import "errors"

const platformCanRestart = false

var errNoRestart = errors.New("restart works on macOS and Windows only")

func platformLiveApp(string) string     { return "" }
func platformQuitLive(string) error     { return errNoRestart }
func platformOpenLive(app string) error { return errNoRestart }
