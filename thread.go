package codex

import (
	"context"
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
