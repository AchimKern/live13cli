package main

// The connection to the Live13CLI script. On macOS it is a Unix socket. On Windows,
// where Live's Python has no Unix sockets, the script listens on a TCP port on
// 127.0.0.1 and writes a key file: its first line is the address, its second the key
// every request must carry in "auth" (see remote_script/Live13CLI/tcp_listener.py).
// sockPath names the socket or the key file; a regular file there is read as a key file.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func sockPath() string {
	if p := os.Getenv("LIVE13CLI_SOCK"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "live13cli", "key")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "live13cli", "live.sock")
}

// dialLive connects to the script at sock and returns the key requests must carry
// ("" for a Unix socket, which checks the user itself).
func dialLive(sock string, wait time.Duration) (net.Conn, string, error) {
	if addr, auth, ok := readKeyFile(sock); ok {
		conn, err := dialIPv4(addr, wait, sock+addressSuffix)
		if err != nil {
			return nil, "", &notSentError{err: fmt.Errorf("no Live13CLI script at %s, named in %s (is Live running with the Live13CLI control surface selected?): %w", addr, sock, err)}
		}
		return conn, auth, nil
	}
	if err := checkSockOwner(sock); err != nil {
		return nil, "", err
	}
	conn, err := net.DialTimeout("unix", sock, wait)
	if err != nil {
		return nil, "", &notSentError{err: fmt.Errorf("no Live13CLI socket at %s (is Live running with the Live13CLI control surface selected?): %w", sock, err)}
	}
	return conn, "", nil
}

// How often, and how far apart, dialIPv4 looks a name up again. Found on Windows with a Push 3 (2026-12-21):
// push.local now and then does not resolve for a few seconds.
var (
	lookupTries = 4
	lookupPause = time.Second
)

// addressSuffix names the file beside a key file that remembers the IPv4 address its host last had.
const addressSuffix = ".address"

// dialIPv4 connects to addr ("HOST:PORT") over IPv4. A host given by name is looked up for IPv4 only, a few
// times while it does not resolve: on Windows push.local also names an IPv6 address that sometimes does
// not answer, so a plain dial could time out although the Push is there. Each address found is written to
// memory; when the name does not resolve at all (seen on Windows for minutes, 2026-12-21, while the Push
// answered on its address), the remembered address is dialled instead.
func dialIPv4(addr string, wait time.Duration, memory string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(host) != nil {
		return net.DialTimeout("tcp", addr, wait)
	}
	var ips []net.IP
	for try := 0; try < lookupTries; try++ {
		if try > 0 {
			time.Sleep(lookupPause)
		}
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		ips, err = net.DefaultResolver.LookupIP(ctx, "ip4", host)
		cancel()
		if err == nil && len(ips) > 0 {
			rememberAddress(memory, host, ips[0].String())
			return net.DialTimeout("tcp4", net.JoinHostPort(ips[0].String(), port), wait)
		}
	}
	if ip := rememberedAddress(memory, host); ip != "" {
		return net.DialTimeout("tcp4", net.JoinHostPort(ip, port), wait)
	}
	return nil, err
}

// rememberAddress writes "HOST IP" to the memory file; a failure only loses the memory.
func rememberAddress(memory, host, ip string) {
	if memory == "" {
		return
	}
	_ = os.WriteFile(memory, []byte(host+" "+ip+"\n"), 0o600)
}

// rememberedAddress reads the IPv4 address the memory file holds for host, or "" (no file, another host,
// another user's file, not an IPv4 address).
func rememberedAddress(memory, host string) string {
	fi, err := os.Lstat(memory)
	if memory == "" || err != nil || !fi.Mode().IsRegular() || fi.Size() > 256 {
		return ""
	}
	if uid, known := fileOwner(fi); known && uid != os.Getuid() {
		return ""
	}
	data, err := os.ReadFile(memory)
	if err != nil {
		return ""
	}
	parts := strings.Fields(string(data))
	if len(parts) != 2 || parts[0] != host {
		return ""
	}
	if ip := net.ParseIP(parts[1]); ip == nil || ip.To4() == nil {
		return ""
	}
	return parts[1]
}

// readKeyFile reads a key file: "HOST:PORT\nKEY\n". The script on Windows writes one naming
// 127.0.0.1; `install.sh --push` writes one naming the Push (push.local:47013). The file
// must be the user's own (an owner check), so whoever could plant another host could already
// act as the user. ok is false for anything else, including a socket or a missing file.
func readKeyFile(path string) (addr, auth string, ok bool) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 1024 {
		return "", "", false
	}
	if uid, known := fileOwner(fi); known && uid != os.Getuid() {
		return "", "", false // another user's file: never follow it (checkSockOwner then refuses it)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", false
	}
	lines := strings.Fields(string(data))
	if len(lines) != 2 {
		return "", "", false
	}
	host, port, err := net.SplitHostPort(lines[0])
	if err != nil || host == "" {
		return "", "", false
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", "", false
	}
	return lines[0], lines[1], true
}

// encodeRequest is one request line, with the key added when the connection needs one.
func encodeRequest(req map[string]any, auth string) ([]byte, error) {
	if auth == "" {
		return json.Marshal(req)
	}
	withAuth := make(map[string]any, len(req)+1)
	for k, v := range req {
		withAuth[k] = v
	}
	withAuth["auth"] = auth
	return json.Marshal(withAuth)
}
