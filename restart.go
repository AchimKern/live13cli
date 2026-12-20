package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Replaced in tests. The default ways to find, quit and start Live come from the
// platform's file: restart_darwin.go, restart_windows.go, restart_other.go.
var (
	// liveApp returns the app of a running Live ("" when none runs): its .app on macOS,
	// its .exe on Windows. With want set (LIVE13CLI_APP), only that app counts:
	// another Live version may be running.
	liveApp = platformLiveApp
	// quitLive asks Live to quit as the player would; a dirty set shows its Save dialog.
	quitLive          = platformQuitLive
	openLive          = platformOpenLive
	liveRequest       = func(req map[string]any) (map[string]any, error) { return send(sockPath(), req) }
	restartQuitWait   = 60 * time.Second
	restartLaunchWait = 120 * time.Second
	restartPoll       = 500 * time.Millisecond
	restartSupported  = platformCanRestart
)

// pollTimeout bounds each status request while restart polls Live.
const pollTimeout = 2.0

func liveResult(req map[string]any) (any, bool) {
	out, err := liveRequest(req)
	if err != nil {
		return nil, false
	}
	ok, _ := out["ok"].(bool)
	return out["result"], ok
}

func runRestart(argv []string, stdout, stderr io.Writer) int {
	if !restartSupported {
		fmt.Fprintln(stderr, "live13cli: restart works on macOS and Windows only; quit Live and start it again yourself")
		return exitUsage
	}
	force, discard := false, false
	for _, a := range argv[1:] {
		switch a {
		case "--force":
			force = true
		case "--discard":
			discard = true
		default:
			fmt.Fprintln(stderr, "live13cli: restart takes only --force and --discard")
			return exitUsage
		}
	}
	want := os.Getenv("LIVE13CLI_APP")
	app := liveApp(want)
	running := app != ""
	if want != "" {
		app = want
	} else if app == "" {
		fmt.Fprintln(stderr, "live13cli: Live is not running, so there is no app to start; set LIVE13CLI_APP to its app (.app on macOS, .exe on Windows)")
		return exitUsage
	}
	start := time.Now()
	if running {
		if !force {
			w, ok := liveResult(map[string]any{"cmd": "watching"})
			if !ok {
				fmt.Fprintln(stderr, "live13cli: refused: Live runs but the script does not answer, so other clients cannot be checked; --force skips the check")
				return exitUsage
			}
			if l, _ := w.([]any); len(l) > 0 {
				fmt.Fprintf(stderr, "live13cli: refused: %d watch(es) from other live13cli clients are open, and a quit would end them:\n", len(l))
				for _, s := range l {
					m, _ := s.(map[string]any)
					fmt.Fprintf(stderr, "  %v %v\n", m["path"], m["prop"])
				}
				fmt.Fprintln(stderr, "ask before --force")
				return exitUsage
			}
		}
		if err := quitLive(app); err != nil {
			fmt.Fprintln(stderr, "live13cli: quit not sent:", err)
			return exitTransport
		}
		deadline := time.Now().Add(restartQuitWait)
		pressed := false // the dialog was answered; it may still show while it closes
		for liveApp(want) != "" {
			if time.Now().After(deadline) {
				fmt.Fprintln(stderr, "live13cli: Live did not quit within 60 s; left as it is")
				return exitTransport
			}
			if msg, ok := liveResult(map[string]any{"cmd": "get", "timeout": pollTimeout, "args": map[string]any{"path": "live_app", "prop": "current_dialog_message"}}); ok && !pressed {
				if s, _ := msg.(string); s != "" {
					if !strings.HasPrefix(s, "Save changes") {
						fmt.Fprintf(stderr, "live13cli: Live shows a dialog this command does not answer: %q; left as it is\n", s)
						return exitTransport
					}
					button := 1 // Cancel; buttons count from the left: 0 Don't Save, 1 Cancel, 2 Save
					if discard {
						button = 0
					}
					out, err := liveRequest(map[string]any{"cmd": "call", "key": newKey(), "timeout": pollTimeout,
						"args": map[string]any{"path": "live_app", "fn": "press_current_dialog_button", "args": []any{button}}})
					if err == nil {
						if ok, _ := out["ok"].(bool); !ok {
							err = fmt.Errorf("%v: %v", out["error"], out["message"])
						}
					}
					if err != nil {
						fmt.Fprintf(stderr, "live13cli: could not answer the Save dialog (%v); left as it is\n", err)
						return exitTransport
					}
					pressed = true
					if !discard {
						fmt.Fprintln(stderr, "live13cli: refused: the set has unsaved changes; quit cancelled. Save it, or pass --discard to drop them")
						return exitUsage
					}
				}
			}
			time.Sleep(restartPoll)
		}
	}
	quit := time.Since(start)
	if err := openLive(app); err != nil {
		fmt.Fprintln(stderr, "live13cli: relaunch failed:", err)
		return exitTransport
	}
	deadline := time.Now().Add(restartLaunchWait)
	for {
		if _, ok := liveResult(map[string]any{"cmd": "ping", "timeout": pollTimeout}); ok {
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(stderr, "live13cli: Live relaunched but the script did not answer within 120 s (a dialog at start, or no Live13CLI control surface)")
			return exitTransport
		}
		time.Sleep(restartPoll)
	}
	fmt.Fprintf(stdout, "restarted: quit %.1f s, relaunch to script %.1f s\n", quit.Seconds(), (time.Since(start) - quit).Seconds())
	return exitOK
}
