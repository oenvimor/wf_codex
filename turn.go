package codex

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"wf_common/trace"
)

type textInput struct {
	Type         string     `json:"type"`
	Text         string     `json:"text"`
	TextElements []struct{} `json:"text_elements"`
}

type turnStartRequest struct {
	ThreadID string      `json:"threadId"`
	Input    []textInput `json:"input"`
}

type turn struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type turnStartResponse struct {
	Turn turn `json:"turn"`
}

// StartTurn 向已有会话发送一条文本消息，只等待 App Server 确认接收。
func (c *Service) StartTurn(ctx context.Context, threadID, text string) (id string, err error) {
	id, _, err = c.startTurn(ctx, threadID, text, false)
	return
}

// StartTrackedTurn 发送消息并订阅该轮次的最终通知。进程退出时关闭通道。
func (c *Service) StartTrackedTurn(ctx context.Context, threadID, text string) (string, <-chan TurnCompleted, error) {
	return c.startTurn(ctx, threadID, text, true)
}

func (c *Service) startTurn(ctx context.Context, threadID, text string, track bool) (id string, completion <-chan TurnCompleted, err error) {
	ctx, traceID := trace.Ensure(ctx)
	start := time.Now()
	defer func() {
		log.Printf("trace_id=%s Codex turn/start thread_id=%q turn_id=%q duration=%s error=%v", traceID, threadID, id, time.Since(start), err)
	}()
	if strings.TrimSpace(threadID) == "" || strings.TrimSpace(text) == "" {
		return "", nil, errors.New("会话 ID 和消息正文不能为空")
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req := turnStartRequest{ThreadID: threadID, Input: []textInput{{Type: "text", Text: text, TextElements: []struct{}{}}}}
	var result turnStartResponse
	err = c.withProcess(ctx, func(p *process) error {
		if !track {
			return p.call(ctx, "turn/start", req, &result)
		}
		w := &completionWatch{early: make(map[string]TurnCompleted), result: make(chan TurnCompleted, 1)}
		p.watches.mu.Lock()
		if p.watches.byThread == nil {
			p.watches.byThread = make(map[string]*completionWatch)
		}
		if p.watches.exited || p.watches.byThread[threadID] != nil {
			p.watches.mu.Unlock()
			return errors.New("会话已有待完成的轮次")
		}
		p.watches.byThread[threadID] = w
		p.watches.mu.Unlock()
		err := p.call(ctx, "turn/start", req, &result)
		p.watches.mu.Lock()
		defer p.watches.mu.Unlock()
		if p.watches.byThread[threadID] != w {
			return err
		}
		w.id = strings.TrimSpace(result.Turn.ID)
		if err != nil || w.id == "" {
			delete(p.watches.byThread, threadID)
			close(w.result)
			return err
		}
		completion = w.result
		if event, ok := w.early[w.id]; ok {
			p.deliverCompletion(event, w)
		} else {
			switch result.Turn.Status {
			case "completed", "failed", "interrupted":
				p.deliverCompletion(TurnCompleted{ThreadID: threadID, Turn: result.Turn}, w)
			}
		}
		if p.watches.exited && p.watches.byThread[threadID] == w {
			delete(p.watches.byThread, threadID)
			close(w.result)
		}
		w.early = nil
		return err
	})
	if err != nil {
		return "", nil, err
	}
	id = strings.TrimSpace(result.Turn.ID)
	if id == "" {
		return "", nil, errors.New("turn/start returned empty turn.id")
	}
	if !track && (result.Turn.Status == "failed" || result.Turn.Status == "interrupted") {
		return id, completion, errors.New("turn/start: " + result.Turn.Status)
	}
	return id, completion, nil
}
