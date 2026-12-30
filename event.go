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

// TurnDelta is one incremental piece of assistant output.
type TurnDelta struct {
	ThreadID string
	TurnID   string
	Text     string
}

type completionWatch struct {
	id      string
	replies map[string][]string
	early   map[string]TurnCompleted
	result  chan TurnCompleted
	// updates 保留当前轮次的增量，供回复 SSE 订阅。
	updates    chan TurnDelta
	deltaItems map[string]bool
	deltaText  map[string]string
	lastItem   map[string]string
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
	// turn/completed 通知在部分 Codex 版本中不带 threadId，按活动轮次 ID 回查。
	threadID := event.ThreadID
	w := p.watches.byThread[threadID]
	if w == nil && threadID == "" {
		for id, candidate := range p.watches.byThread {
			if candidate.id == event.Turn.ID {
				threadID, w = id, candidate
				break
			}
		}
	}
	if w == nil {
		return
	}
	event.ThreadID = threadID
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
	if w.deltaText[event.Turn.ID] != "" {
		event.ReplyText = w.deltaText[event.Turn.ID]
	}
	delete(p.watches.byThread, event.ThreadID)
	close(w.updates)
	w.result <- event
	close(w.result)
}

type completedItem struct {
	ID   string `json:"id"`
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
	if w.deltaItems != nil && w.deltaItems[event.Item.ID] {
		return
	}
	w.replies[event.TurnID] = append(w.replies[event.TurnID], event.Item.Text)
}

func (p *process) receiveDelta(raw json.RawMessage) {
	var event struct {
		ThreadID string `json:"threadId"`
		TurnID   string `json:"turnId"`
		ItemID   string `json:"itemId"`
		Delta    string `json:"delta"`
		Text     string `json:"text"`
	}
	if json.Unmarshal(raw, &event) != nil || event.ThreadID == "" {
		return
	}
	if event.Delta == "" {
		event.Delta = event.Text
	}
	if event.Delta == "" {
		return
	}
	p.watches.mu.Lock()
	defer p.watches.mu.Unlock()
	w := p.watches.byThread[event.ThreadID]
	if w == nil {
		return
	}
	if event.TurnID == "" {
		event.TurnID = w.id
	}
	if event.TurnID == "" || (w.id != "" && w.id != event.TurnID) {
		return
	}
	if w.replies == nil {
		w.replies = make(map[string][]string)
	}
	w.replies[event.TurnID] = append(w.replies[event.TurnID], event.Delta)
	if w.deltaItems == nil {
		w.deltaItems = make(map[string]bool)
	}
	if w.deltaText == nil {
		w.deltaText = make(map[string]string)
	}
	if w.lastItem == nil {
		w.lastItem = make(map[string]string)
	}
	if event.ItemID != "" {
		if previous := w.lastItem[event.TurnID]; previous != "" && previous != event.ItemID {
			w.deltaText[event.TurnID] += "\n\n"
		}
		w.deltaItems[event.ItemID] = true
		w.lastItem[event.TurnID] = event.ItemID
	}
	w.deltaText[event.TurnID] += event.Delta
	// 增量先进入 watch，再由 HTTP 层发送 reply_delta，最终正文仍由 turn/completed 触发。
	w.updates <- TurnDelta{ThreadID: event.ThreadID, TurnID: event.TurnID, Text: event.Delta}
}
