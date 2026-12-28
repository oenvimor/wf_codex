package codex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalCodex(t *testing.T) {
	if os.Getenv("WF_TEST_CODEX") != "1" {
		t.Skip("set WF_TEST_CODEX=1 to start local Codex")
	}
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	dir := t.TempDir()
	a, err := c.StartThread(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	p := c.proc
	b, err := c.StartThread(t.Context(), dir)
	if err != nil || a == b || p != c.proc {
		t.Fatalf("reuse: %s %s %v", a, b, err)
	}
}

func TestProtocol(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "codex")
	script := `#!/bin/sh
set -eu
[ "$1 $2" = "app-server --stdio" ]
expect() {
 IFS= read -r line
 case "$line" in *"$1"*) ;; *) exit 1;; esac
}
expect '"method":"initialize"'
echo '{"id":1,"result":{}}'
expect '"method":"initialized"'
expect '"method":"thread/start","params":{"cwd":"/work tree"}'
echo '{"method":"thread/started","params":{}}'
echo '{"id":2,"result":{"thread":{"id":"thread-a"}}}'
expect '"method":"thread/start"'
echo '{"id":3,"error":{"code":-1,"message":"unavailable"}}'
expect '"method":"thread/start"'
echo '{"id":4,"result":{"thread":{}}}'
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WF_V2_CODEX_BIN", binary)
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if c.proc == nil || c.proc.seq != 1 {
		t.Fatal("初始化未完成")
	}
	defer c.Close()
	ctx := t.Context()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.StartThread(cancelled, dir); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if id, err := c.StartThread(ctx, "/work tree"); err != nil || id != "thread-a" {
		t.Fatal(id, err)
	}
	if _, err := c.StartThread(ctx, "/work tree"); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatal(err)
	}
	if _, err := c.StartThread(ctx, "/work tree"); err == nil || !strings.Contains(err.Error(), "empty thread.id") {
		t.Fatal(err)
	}
}

func TestInitializationFailure(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "codex")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if c, err := newService(ctx, binary); c != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(c, err)
	}
	if c, err := newService(t.Context(), binary); c != nil || err == nil {
		t.Fatal(c, err)
	}
	script := `#!/bin/sh
read -r line
echo '{"id":1,"error":{"code":-1,"message":"handshake failed"}}'
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if c, err := newService(t.Context(), binary); c != nil || err == nil || !strings.Contains(err.Error(), "handshake failed") {
		t.Fatal(c, err)
	}
}
