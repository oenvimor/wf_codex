package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

type rpcRequest struct {
	ID     int    `json:"id,omitempty"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	Params json.RawMessage `json:"params"`
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Error  *rpcError       `json:"error"`
	Result json.RawMessage `json:"result"`
}

// A stalled child must not block the shared client beyond the request deadline.
func (p *process) write(ctx context.Context, req rpcRequest) error {
	done := make(chan error, 1)
	go func() { done <- json.NewEncoder(p.stdin).Encode(req) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		_ = p.cmd.Process.Kill()
		<-done
		return ctx.Err()
	}
}

// Only one call is active. Ignore late replies to previously cancelled requests.
func (p *process) call(ctx context.Context, method string, params any, target any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.seq++
	req := rpcRequest{ID: p.seq, Method: method, Params: params}
	if err := p.write(ctx, req); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.done:
			return fmt.Errorf("app-server exited: %w", p.err)
		case msg := <-p.replies:
			if msg.ID != req.ID {
				continue
			}
			if msg.Error != nil {
				return fmt.Errorf("%s (%d): %s", method, msg.Error.Code, msg.Error.Message)
			}
			if target == nil {
				if len(msg.Result) == 0 || string(msg.Result) == "null" {
					return fmt.Errorf("%s: missing result", method)
				}
				return nil
			}
			return json.Unmarshal(msg.Result, target)
		}
	}
}

// 所有业务方法共用进程调度，子进程退出后在下一次调用时重连。
func (c *Service) call(ctx context.Context, method string, params, target any) error {
	return c.withProcess(ctx, func(p *process) error { return p.call(ctx, method, params, target) })
}

func (c *Service) withProcess(ctx context.Context, run func(*process) error) error {
	select {
	case c.busy <- struct{}{}:
		defer func() { <-c.busy }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.closed {
		return errors.New("app-server client closed")
	}
	if err := c.connect(ctx); err != nil {
		return err
	}
	return run(c.proc)
}
