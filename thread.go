package codex

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"wf_common/trace"
)

type threadStartRequest struct {
	CWD string `json:"cwd"`
}

type thread struct {
	ID string `json:"id"`
}

type threadStartResponse struct {
	Thread thread `json:"thread"`
}

// StartThread 在指定工作目录创建会话并返回会话 ID。
func (c *Service) StartThread(ctx context.Context, cwd string) (id string, err error) {
	ctx, traceID := trace.Ensure(ctx)
	start := time.Now()
	defer func() {
		log.Printf("trace_id=%s Codex thread/start thread_id=%s duration=%s error=%v", traceID, id, time.Since(start), err)
	}()
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var result threadStartResponse
	if err = c.call(ctx, "thread/start", threadStartRequest{CWD: cwd}, &result); err != nil {
		return "", err
	}
	id = strings.TrimSpace(result.Thread.ID)
	if id == "" {
		return "", errors.New("thread/start returned empty thread.id")
	}
	return id, nil
}

type threadReadRequest struct {
	ThreadID     string `json:"threadId"`
	IncludeTurns bool   `json:"includeTurns"`
}

type ThreadReadResponse struct {
	Thread json.RawMessage `json:"thread"`
}

// ReadThread 从 Codex 查询会话及其轮次和消息。
func (c *Service) ReadThread(ctx context.Context, threadID string) (result ThreadReadResponse, err error) {
	ctx, traceID := trace.Ensure(ctx)
	start := time.Now()
	defer func() {
		log.Printf("trace_id=%s Codex thread/read thread_id=%q duration=%s error=%v", traceID, threadID, time.Since(start), err)
	}()
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return result, errors.New("会话 ID 不能为空")
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	err = c.call(ctx, "thread/read", threadReadRequest{ThreadID: threadID, IncludeTurns: true}, &result)
	return result, err
}
