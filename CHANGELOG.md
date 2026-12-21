# Changelog

## Unreleased

Added:

- Windows: the Remote Script listens on `127.0.0.1` (a free port at each start, named in the key file) and admits only requests that carry the key from its key file, `%APPDATA%\live13cli\key`; the command finds Live's log under `%APPDATA%`, and `install.sh` the User Library under `Documents`. [`test_tcp_transport.py`]
- Windows: `restart` closes Live as its X button does and starts the same `.exe` again; the platform parts of `restart` live in `restart_darwin.go`, `restart_windows.go` and `restart_other.go`. [`TestPowershellPassesThePathOutsideTheScript`]
- Push 3 standalone: with a `network.json` (port and key) beside it, the Remote Script listens on the network on that port and admits only requests with that key; `install.sh --push <folder>` writes the script folder for the Push and this computer's `push-key`, which the command reads through `LIVE13CLI_SOCK`. A key file may now name any host. [`NetworkTransportTest`, `NetworkConfigTest`, `TestReadKeyFileAcceptsOnlyTheScriptsFormat`]
- A key file naming a host by name is reached over IPv4: the name is looked up for IPv4 only, up to four times a second apart while it does not resolve (on Windows `push.local` also named an IPv6 address that timed out, and now and then did not resolve for a few seconds). [`TestAKeyFileNamingAHostConnectsOverIPv4`, `TestAHostThatDoesNotResolveIsAskedForAgainThenReported`]
- A key file's host is remembered: each IPv4 address found is written beside the key file (`push-key.address`), and when the name does not resolve at all, that address is dialled (on Windows `push.local` stopped resolving for minutes while the Push answered). [`TestAHostThatDoesNotResolveIsReachedAtItsRememberedAddress`, `TestTheMemoryIsWrittenWhenTheNameResolvesAndHeldOnlyForItsHost`]
- `install.sh --link` links the Remote Scripts folder to the checkout instead of copying, so Live reads the current files; a plain `install.sh` over a link copies nothing.

## 0.8.0 (2026-12-16)

`check-device` finds Push bank slots that stay empty. The Remote Script changed only its version number: after installing, run `live13cli reload` or restart Live. Tested on the current Live 13 beta with Python 3.14.5. Each item has a test that fails on 0.7.0, named in brackets.

Added:

- `check-device` names each saved bank slot whose parameter has the Parameter Visibility Stored Only or Hidden, in the push banks step and as `empty_slots` in the report. Push shows nothing in such a slot. Parameters inside a `bpatcher` are read with their overrides. The step still passes. [`TestSavedBanksReportsSlotsPushLeavesEmpty`]

Fixed:

- `check-device` reads the saved banks of every frozen device. When the size written in the file's header held the byte 0x7b, the step failed with "cannot read the saved banks". [`TestSavedBanksReadsAFrozenDeviceWhoseSizeHoldsABrace`]
- `check-device` leaves no extra track behind. An instrument tried on an audio track first (an item from your own folders without `--kind`) makes Live add a MIDI track of its own, and that track stayed in the set. [`TestCheckDeviceRemovesTheTrackLiveMadeForTheInstrument`]

Documentation:

- `restart` relaunches Live too soon for Live's own updater: to install a downloaded update, quit Live and wait.

## 0.7.0 (2026-12-09)

Restart Live after installing: the Remote Script's `__init__.py` changed. Tested on Live 13.0.0 (beta) with Python 3.14.5.

Added:

- `restart [--discard] [--force]`: quits Live and relaunches it (the running app, or the `.app` in `LIVE13CLI_APP` when Live is not running), then waits for the script. Refused while another client has a watch open; a Save dialog is cancelled unless `--discard`. Measured on a Live 13 beta: quit 2.3 s, relaunch to script 7.1 s.

Fixed (Remote Script):

- A peer that accepts no bytes can no longer hang Live's main thread; the per-tick budget and `watch --every` use a monotonic clock, so a clock change cannot stall or unbound them.
- A request line over 4 MB is answered `too-long` also when it ends in a newline. One busy client no longer starves the others.
- A JSON request that is not an object is answered `bad-json`. Malformed arguments (non-object `args`, the path step `--1`, non-string names, non-integer ids, bad `every`/`limit`/`depth`) are answered `bad-arg` or `bad-path`, not `exception`.
- `batch` checks every step before running any of them, keeps the warnings of every step, and with `continue` records an unexpected exception as a failed step.
- A watch registers one cleanup per connection, so ended subscriptions are freed. The id registry forgets the least recently used id first.

Fixed (command):

- `send` retries a request that was never sent, fails at once on a path that is not your socket, and keeps fractional `--timeout` values. `batch -` works with flags; `search` continuations keep `--timeout` and print warnings.
- Number flags refuse NaN, Inf and trailing text; `watch --prop` refuses an empty name.
- `watch` ends its Ctrl-C handler on return, reports `resubscribed` only after a real subscription, and its reconnect pause respects `--for` and `--timeout`. `wait` writes its timeout message to stderr.
- `log` no longer panics when a `Log.txt` vanishes during the lookup.
- `check-device` leaves an unreadable main volume alone, fails a step when `Log.txt` cannot be read, runs its Ctrl-C cleanup between steps (never during track creation), reads saved Push banks after the `.amxd` `ptch` header, and reports failed `add_new_notes`/`fire`.
- `restart` passes the app path to `osascript` as an argument, presses the Save dialog once (with an idempotency key) and reports a failed press, and with `LIVE13CLI_APP` watches only that app.

Performance (stress cases from the test suite, on an Apple silicon Mac; everyday sessions are far smaller and gain less):

| Case | 0.6.0 | 0.7.0 |
|---|---|---|
| 200,000 pipelined requests split by the Remote Script | 16.2 s | 0.3 s |
| 12 MB reply sent to a client reading 512 bytes at a time | 4.7 s | 0.006 s |
| `search` over 300,000 browser items | 7.6 s | 0.16 s |
| Memory per request in the command | 1.06 MB | 24 KB |
| `log mark` on a 150,000-line `Log.txt` | 25.3 MB, 10.7 ms | 0.2 MB, 2.5 ms |
| `check-device` reads for a device with 300 parameters | 1,200 requests | 2 batches |

The Remote Script buffers now grow and drain in place, `search` walks with a deque, and `log` and `check-device` stream `Log.txt` instead of keeping it whole.

## 0.6.0 (2026-12-08)

First public release (MIT).

Security:

- The delete guard checks the object the call deletes. `--expect` must name that exact track, return track, scene, device or clip with its current name; before, any matching entry unlocked the call. `delete_*` and `remove_*` functions without a single target need `--force`.
- `call` works on Live objects only. Calling a method of a plain value (a string's `format`) could read Python internals; it is now refused (`bad-fn`).
- Functions and methods are never registered as ids, and are refused as arguments, so a client cannot install an arbitrary method as a Live listener.
- Functions known to crash Live or to block it behind a dialog are refused (`unsafe`) unless `call --unsafe` is given: `store_chosen_bank`, `show_on_the_fly_message`, `set_notes`, `remove_notes`, `replace_selected_notes`.
- `reload` is off unless Live starts with `LIVE13CLI_DEV=1`, since it re-runs code from a folder any of the user's programs can write. `ping` reports the setting.
- Socket: the folder is forced to 0700 and refused when it is a symlink or another user's; the socket is bound under umask 077; only a stale socket is removed at the path; each connection's user id is checked; the logs are opened without following symlinks and set to 0600, also when an older version made them. The command refuses a socket it does not own.
- Limits: 16 connections (then `busy`), idle connections closed after 300 s unless they hold a watch, 16 MB of buffered data per connection, 1 MB read per connection per tick, 1,000 steps per batch, 100,000 ids.
- Teardown no longer waits on each open connection (100 idle connections held Live's main thread for 20 s).

Changed:

- `check-device` sends no `--force`: it deletes its test device and track with `--expect`, never sends a negative index, and on Ctrl-C restores the main volume and removes the test track.
- `install.sh` honours `LIVE_USER_LIBRARY` and removes stale script files in the destination.
- Module path `github.com/cardamien/live13cli`.
- Python tests for the Remote Script against a stand-in for Live's modules (`remote_script/tests`).

Earlier development happened in a private repository; this public history starts at 0.6.0.
