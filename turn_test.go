package codex

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wf_common/trace"
)

func TestStartTurn(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "codex")
	script := `#!/bin/sh
set -eu
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
IFS= read -r req
[ "$req" = '{"id":2,"method":"turn/start","params":{"threadId":"thread-a","input":[{"type":"text","text":"hello","text_elements":[]}]}}' ]
echo '{"method":"turn/started","params":{}}'
echo '{"id":2,"result":{"turn":{"id":"turn-a","status":"inProgress"}}}'
read -r req
echo '{"id":3,"result":{"turn":{}}}'
read -r req
echo '{"id":4,"error":{"code":-1,"message":"rejected"}}'
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	svc, err := newService(t.Context(), binary)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	var logs strings.Builder
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logs)
	ctx, traceID := trace.Ensure(t.Context())
	if _, err := svc.StartTurn(ctx, "thread-a", " "); err == nil {
		t.Fatal("empty message accepted")
	}
	logs.Reset()
	id, err := svc.StartTurn(ctx, "thread-a", "hello")
	if err != nil || id != "turn-a" || !strings.Contains(logs.String(), "trace_id="+traceID+" ") {
		t.Fatal(id, err, logs.String())
	}
	if _, err := svc.StartTurn(ctx, "thread-a", "next"); err == nil || !strings.Contains(err.Error(), "empty turn.id") {
		t.Fatal(err)
	}
	if _, err := svc.StartTurn(ctx, "thread-a", "next"); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatal(err)
	}
}
