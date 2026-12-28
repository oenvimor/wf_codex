// Package codex manages a local Codex App Server over stdio.
package codex

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"wf_ollama/trace"
)

type Service struct {
	binary string
	busy   chan struct{}
	proc   *process
	closed bool
}

const requestTimeout = 30 * time.Second

// New 启动 App Server 并完成握手，默认使用 PATH 中的 codex。
func New() (*Service, error) {
	return newService(context.Background(), os.Getenv("WF_V2_CODEX_BIN"))
}

func newService(ctx context.Context, binary string) (*Service, error) {
	ctx, traceID := trace.Ensure(ctx)
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if binary == "" {
		binary = "codex"
	}
	svc := &Service{binary: binary, busy: make(chan struct{}, 1)}
	started := time.Now()
	err := svc.connect(ctx)
	log.Printf("trace_id=%s Codex initialize duration=%s error=%v", traceID, time.Since(started), err)
	if err != nil {
		return nil, fmt.Errorf("初始化 Codex App Server 失败：%w", err)
	}
	return svc, nil
}

type clientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type initializeRequest struct {
	ClientInfo clientInfo `json:"clientInfo"`
}

func (c *Service) connect(ctx context.Context) error {
	if c.proc != nil {
		select {
		case <-c.proc.done:
			c.proc.close()
			c.proc = nil
		default:
			return nil
		}
	}
	p, err := launch(c.binary)
	if err != nil {
		return err
	}
	init := initializeRequest{ClientInfo: clientInfo{Name: "wf_server_v2", Version: "0.1.0"}}
	if err = p.call(ctx, "initialize", init, nil); err == nil {
		err = p.write(ctx, rpcRequest{Method: "initialized"})
	}
	if err != nil {
		p.close()
		return err
	}
	c.proc = p
	return nil
}

// Close 关闭共享进程并停止接受新请求。
func (c *Service) Close() {
	c.busy <- struct{}{}
	defer func() { <-c.busy }()
	c.closed = true
	if c.proc != nil {
		c.proc.close()
		c.proc = nil
	}
}
