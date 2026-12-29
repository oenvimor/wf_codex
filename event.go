package codex

import (
	"encoding/json"
	"strings"
	"sync"
)

// TurnCompleted 是 App Server 报告的轮次最终状态。
type TurnCompleted struct {
	ThreadID  string `json:"threadId"`
	ReplyText string `json:"-"`
	Turn      turn   `json:"turn"`
}

type completionWatch struct {
	id      string
	replies map[string][]string
	early   map[string]TurnCompleted
	result  chan TurnCompleted
}

type completionWatches struct {
	mu       sync.Mutex
	byThread map[string]*completionWatch
	exited   bool
}

func (p *process) receiveCompletion(raw json.RawMessage) {
	var event TurnCompleted
	if json.Unmarshal(raw, &event) != nil || event.Turn.ID == "" {
		return
	}
	switch event.Turn.Status {
	case "completed", "failed", "interrupted":
	default:
		return
	}
	p.watches.mu.Lock()
	defer p.watches.mu.Unlock()
	w := p.watches.byThread[event.ThreadID]
	if w == nil {
		return
	}
	if w.id == "" {
		w.early[event.Turn.ID] = event
		return
	}
	if w.id == event.Turn.ID {
		p.deliverCompletion(event, w)
	}
}

// 调用方持有 watches.mu。
func (p *process) deliverCompletion(event TurnCompleted, w *completionWatch) {
	event.ReplyText = strings.Join(w.replies[event.Turn.ID], "\n\n")
	delete(p.watches.byThread, event.ThreadID)
	w.result <- event
	close(w.result)
}

type completedItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type itemCompletedNotification struct {
	ThreadID string        `json:"threadId"`
	TurnID   string        `json:"turnId"`
	Item     completedItem `json:"item"`
}

func (p *process) receiveItemCompleted(raw json.RawMessage) {
	var event itemCompletedNotification
	if json.Unmarshal(raw, &event) != nil || event.Item.Type != "agentMessage" || event.TurnID == "" || event.Item.Text == "" {
		return
	}
	p.watches.mu.Lock()
	defer p.watches.mu.Unlock()
	w := p.watches.byThread[event.ThreadID]
	if w == nil || (w.id != "" && w.id != event.TurnID) {
		return
	}
	if w.replies == nil {
		w.replies = make(map[string][]string)
	}
	w.replies[event.TurnID] = append(w.replies[event.TurnID], event.Item.Text)
}
