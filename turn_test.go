package codex

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	logs.Reset()
	if _, _, err := svc.StartTrackedTurnWithOptions(ctx, "thread-a", "next", TurnOptions{Model: " test-model ", Effort: " high "}); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "trace_id="+traceID+" ") || !strings.Contains(logs.String(), `model="test-model" effort="high"`) {
		t.Fatal(logs.String())
	}
}

func TestTrackedTurnCompletion(t *testing.T) {
	for _, timing := range []string{"early", "late"} {
		t.Run(timing, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), "codex")
			script := `#!/bin/sh
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r req
`
			unrelated := `echo '{"method":"turn/completed","params":{"threadId":"thread-a","turn":{"id":"old","status":"failed"}}}'` + "\n"
			event := `echo '{"method":"turn/completed","params":{"threadId":"thread-a","turn":{"id":"turn-a","status":"completed"}}}'` + "\n"
			reply := `echo '{"id":2,"result":{"turn":{"id":"turn-a","status":"inProgress"}}}'` + "\n"
			message := `echo '{"method":"item/completed","params":{"threadId":"thread-a","turnId":"turn-a","item":{"type":"agentMessage","text":"完整回复"}}}'` + "\n"
			script += unrelated + strings.Replace(message, "turn-a", "old", 1)
			if timing == "early" {
				script += message + event + reply
			} else {
				script += reply + message + event
			}
			if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			svc, err := newService(t.Context(), binary)
			if err != nil {
				t.Fatal(err)
			}
			defer svc.Close()
			id, events, err := svc.StartTrackedTurn(t.Context(), "thread-a", "hello")
			if err != nil || id != "turn-a" || events == nil {
				t.Fatal(id, err)
			}
			select {
			case got := <-events:
				if got.ThreadID != "thread-a" || got.Turn.ID != id || got.Turn.Status != "completed" || got.ReplyText != "完整回复" {
					t.Fatalf("unexpected event: %+v", got)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("missing completion")
			}
		})
	}
}

func TestTrackedTurnDelta(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "codex")
	script := `#!/bin/sh
set -eu
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r req
echo '{"id":2,"result":{"turn":{"id":"turn-a","status":"inProgress"}}}'
sleep 0.1
echo '{"method":"item/agentMessage/delta","params":{"threadId":"thread-a","turnId":"turn-a","itemId":"item-a","delta":"第一段"}}'
echo '{"method":"item/agentMessage/delta","params":{"threadId":"thread-a","turnId":"turn-a","itemId":"item-a","delta":"第二段"}}'
echo '{"method":"item/completed","params":{"threadId":"thread-a","turnId":"turn-a","item":{"id":"item-a","type":"agentMessage","text":"第一段第二段"}}}'
echo '{"method":"turn/completed","params":{"turn":{"id":"turn-a","status":"completed"}}}'
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	svc, err := newService(t.Context(), binary)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	id, completion, err := svc.StartTrackedTurn(t.Context(), "thread-a", "hello")
	if err != nil || id != "turn-a" {
		t.Fatal(id, err)
	}
	updates, ok := svc.SubscribeTurn("thread-a", id)
	if !ok {
		t.Fatal("missing turn subscription")
	}
	var text string
	for update := range updates {
		text += update.Text
	}
	event := <-completion
	if text != "第一段第二段" || event.ReplyText != text {
		t.Fatalf("delta text = %q, completion text = %q", text, event.ReplyText)
	}
}
