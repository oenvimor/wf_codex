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
	ctx, traceID := trace.Ensure(ctx)
	start := time.Now()
	defer func() {
		log.Printf("trace_id=%s Codex turn/start thread_id=%q turn_id=%q duration=%s error=%v", traceID, threadID, id, time.Since(start), err)
	}()
	if strings.TrimSpace(threadID) == "" || strings.TrimSpace(text) == "" {
		return "", errors.New("会话 ID 和消息正文不能为空")
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req := turnStartRequest{ThreadID: threadID, Input: []textInput{{Type: "text", Text: text, TextElements: []struct{}{}}}}
	var result turnStartResponse
	if err = c.call(ctx, "turn/start", req, &result); err != nil {
		return "", err
	}
	id = strings.TrimSpace(result.Turn.ID)
	if id == "" {
		return "", errors.New("turn/start returned empty turn.id")
	}
	if result.Turn.Status == "failed" || result.Turn.Status == "interrupted" {
		return id, errors.New("turn/start: " + result.Turn.Status)
	}
	return id, nil
}
