package codex

import (
	"encoding/json"
	"errors"
	"io"
	"os/exec"
)

type process struct {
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
