package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tcpLive is the Windows script in miniature: a TCP listener on 127.0.0.1 and a key
// file naming it. Each request it gets is passed to seen; it answers ping.
func tcpLive(t *testing.T, key string, seen func(map[string]any)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			var req map[string]any
			json.Unmarshal(line, &req)
			seen(req)
			if req["auth"] != key {
				conn.Write([]byte(`{"ok":false,"error":"bad-key","message":"no"}` + "\n"))
			} else {
				conn.Write([]byte(`{"ok":true,"result":{"live":"13"}}` + "\n"))
			}
			conn.Close()
		}
	}()
	path := filepath.Join(t.TempDir(), "key")
	os.WriteFile(path, []byte(fmt.Sprintf("%s\n%s\n", ln.Addr().String(), key)), 0o600)
	return path
}

func TestAKeyFileConnectsOverTCPAndSendsTheKey(t *testing.T) {
	var got []map[string]any
	t.Setenv("LIVE13CLI_SOCK", tcpLive(t, "k3y", func(r map[string]any) { got = append(got, r) }))
	var out, errb bytes.Buffer
	if code := run([]string{"set", "live_set", "--prop", "tempo", "--value", "120", "--key", "idem"}, &out, &errb); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
	if len(got) != 1 || got[0]["auth"] != "k3y" || got[0]["key"] != "idem" {
		t.Errorf("request %v: want auth k3y beside the idempotency key", got)
	}
}

func TestAKeyFileNamingAHostConnectsOverIPv4(t *testing.T) {
	path := tcpLive(t, "k3y", func(map[string]any) {})
	data := strings.Replace(string(must(os.ReadFile(path))), "127.0.0.1:", "localhost:", 1)
	os.WriteFile(path, []byte(data), 0o600)
	t.Setenv("LIVE13CLI_SOCK", path)
	var out, errb bytes.Buffer
	if code := run([]string{"ping"}, &out, &errb); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
}

func TestAHostThatDoesNotResolveIsAskedForAgainThenReported(t *testing.T) {
	defer func(n int, p time.Duration) { lookupTries, lookupPause = n, p }(lookupTries, lookupPause)
	lookupTries, lookupPause = 2, 10*time.Millisecond
	_, err := dialIPv4("no-such-host.invalid:47013", time.Second, "")
	if err == nil {
		t.Fatal("dialled a name that does not exist")
	}
}

func TestAWrongKeyIsReportedAsLiveRefusing(t *testing.T) {
	path := tcpLive(t, "right", func(map[string]any) {})
	os.WriteFile(path, []byte(strings.Replace(string(must(os.ReadFile(path))), "right", "wrong", 1)), 0o600)
	t.Setenv("LIVE13CLI_SOCK", path)
	var out, errb bytes.Buffer
	if code := run([]string{"ping"}, &out, &errb); code != exitLive || !strings.Contains(out.String(), "bad-key") {
		t.Errorf("exit %d, stdout %q", code, out.String())
	}
}

func TestReadKeyFileAcceptsOnlyTheScriptsFormat(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"no port":  "push.local\nk\n",
		"bad port": "push.local:http\nk\n",
		"no host":  ":9874\nk\n",
		"no key":   "127.0.0.1:9874\n",
		"extra":    "127.0.0.1:9874\nk\nmore\n",
		"plain":    "x",
	} {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_"))
		os.WriteFile(p, []byte(body), 0o600)
		if _, _, ok := readKeyFile(p); ok {
			t.Errorf("%s: read as a key file", name)
		}
	}
	push := filepath.Join(dir, "push-key")
	os.WriteFile(push, []byte("push.local:47013\nk\n"), 0o600)
	if addr, auth, ok := readKeyFile(push); !ok || addr != "push.local:47013" || auth != "k" {
		t.Errorf("the Push's key file was not read: %q %q %v", addr, auth, ok)
	}
	if _, _, ok := readKeyFile(filepath.Join(dir, "missing")); ok {
		t.Errorf("a missing file was read as a key file")
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func TestAHostThatDoesNotResolveIsReachedAtItsRememberedAddress(t *testing.T) {
	defer func(n int, p time.Duration) { lookupTries, lookupPause = n, p }(lookupTries, lookupPause)
	lookupTries, lookupPause = 1, time.Millisecond
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	memory := filepath.Join(t.TempDir(), "push-key.address")
	os.WriteFile(memory, []byte("no-such-host.invalid 127.0.0.1\n"), 0o600)
	conn, err := dialIPv4("no-such-host.invalid:"+port, time.Second, memory)
	if err != nil {
		t.Fatalf("not reached at the remembered address: %v", err)
	}
	conn.Close()
}

func TestTheMemoryIsWrittenWhenTheNameResolvesAndHeldOnlyForItsHost(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	memory := filepath.Join(t.TempDir(), "push-key.address")
	conn, err := dialIPv4("localhost:"+port, time.Second, memory)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if got := rememberedAddress(memory, "localhost"); got != "127.0.0.1" {
		t.Errorf("remembered %q", got)
	}
	if got := rememberedAddress(memory, "push.local"); got != "" {
		t.Errorf("another host's address given: %q", got)
	}
	os.WriteFile(memory, []byte("localhost not-an-ip\n"), 0o600)
	if got := rememberedAddress(memory, "localhost"); got != "" {
		t.Errorf("a broken memory gave %q", got)
	}
}
