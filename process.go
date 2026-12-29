package codex

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"os/exec"
)

type process struct {
	watches completionWatches
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	replies chan rpcResponse
	done    chan struct{}
	stopped chan struct{}
	seq     int
	err     error
}

func launch(binary string) (*process, error) {
	cmd := exec.Command(binary, "app-server", "--stdio")
	cmd.Stderr = log.Writer()
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	p := &process{cmd: cmd, stdin: in, replies: make(chan rpcResponse), done: make(chan struct{}), stopped: make(chan struct{})}
	go func() {
		defer close(p.done)
		defer func() {
			p.watches.mu.Lock()
			defer p.watches.mu.Unlock()
			p.watches.exited = true
			for threadID, w := range p.watches.byThread {
				if w.id != "" {
					close(w.result)
					delete(p.watches.byThread, threadID)
				}
			}
		}()
		defer cmd.Wait()
		dec := json.NewDecoder(out)
		for {
			var msg rpcResponse
			if err := dec.Decode(&msg); err != nil {
				p.err = err
				if !errors.Is(err, io.EOF) {
					_ = cmd.Process.Kill()
				}
				return
			}
			if msg.ID == 0 {
				switch msg.Method {
				// Codex 的文本增量不走 RPC response，需要直接分发给当前轮次 watch。
				case "item/agentMessage/delta", "item/plan/delta":
					p.receiveDelta(msg.Params)
				case "item/completed":
					p.receiveItemCompleted(msg.Params)
				case "turn/completed":
					p.receiveCompletion(msg.Params)
				}
			}
			if msg.Method != "" || msg.ID == 0 {
				continue
			}
			select {
			case p.replies <- msg:
			case <-p.stopped:
				return
			}
		}
	}()
	return p, nil
}

func (p *process) close() {
	close(p.stopped)
	_ = p.stdin.Close()
	_ = p.cmd.Process.Kill()
	<-p.done
}
