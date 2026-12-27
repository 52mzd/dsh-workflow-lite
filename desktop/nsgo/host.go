package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"time"
)

// Only the private pipe carries dialog requests and their answers. The web
// page can ask for a picker, but cannot supply a picker's result.
type dialogRequest struct {
	Dialog  uint64 `json:"dialog"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Message string `json:"message"`
	Accept  string `json:"accept"`
	Cancel  string `json:"cancel"`
	Name    string `json:"name"`
}

type hostMessage struct {
	dialogRequest
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
}

type hostRequest struct {
	ID   uint64          `json:"id"`
	Cmd  string          `json:"cmd"`
	Args json.RawMessage `json:"args"`
}

type dialogReply struct {
	Dialog uint64 `json:"dialog"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

type reply func(json.RawMessage, string)
type dialogHandler func(dialogRequest, func(any, error))

// All callbacks and the pending map live on the NSGo event loop. Only pipe
// I/O runs in the background, so model output and file dialogs never block it.
type host struct {
	cmd     *exec.Cmd
	out     chan any
	done    chan struct{}
	dialog  dialogHandler
	next    uint64
	pending map[uint64]reply
}

const disconnected = "本机服务已退出，请重新打开 " + appName + "。"

func startHost(cmd *exec.Cmd, post func(func()), dialog dialogHandler) (*host, error) {
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	h := &host{
		cmd: cmd, out: make(chan any, 128), done: make(chan struct{}),
		pending: make(map[uint64]reply), dialog: dialog,
	}
	go func() {
		defer input.Close()
		writer := json.NewEncoder(input)
		for msg := range h.out {
			if err := writer.Encode(msg); err != nil {
				log.Print(err)
				return
			}
		}
	}()
	go func() {
		defer close(h.done)
		readMessages(output, func(msg hostMessage) { post(func() { h.receive(msg) }) })
		post(h.disconnect)
		if err := cmd.Wait(); err != nil {
			log.Print(err)
		}
	}()
	return h, nil
}

func readMessages(r io.Reader, receive func(hostMessage)) {
	// A workflow bundle can be much larger than bufio.Scanner's token limit.
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) != 0 {
			var msg hostMessage
			if e := json.Unmarshal(line, &msg); e != nil {
				log.Print("无效的本机服务消息 ", e)
			} else {
				receive(msg)
			}
		}
		if err != nil {
			return
		}
	}
}

func (h *host) receive(msg hostMessage) {
	if msg.Dialog != 0 {
		h.dialog(msg.dialogRequest, func(value any, err error) {
			answer := dialogReply{Dialog: msg.Dialog, Result: value}
			if err != nil {
				answer.Error = err.Error()
			}
			if h.pending != nil {
				// A dialog belongs to a pending request that has already
				// left out, so its slot is still reserved for this answer.
				h.out <- answer
			}
		})
		return
	}
	if cb := h.pending[msg.ID]; cb != nil {
		delete(h.pending, msg.ID)
		cb(msg.Result, msg.Error)
	}
}

func (h *host) request(cmd string, args json.RawMessage, cb reply) {
	if h.pending == nil {
		cb(nil, disconnected)
		return
	}
	// Limit all outstanding calls, including those waiting for a picker.
	if len(h.pending) >= cap(h.out) {
		cb(nil, "本机服务繁忙，请稍后重试。")
		return
	}
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	h.next++
	h.pending[h.next] = cb
	h.out <- hostRequest{ID: h.next, Cmd: cmd, Args: args}
}

func (h *host) disconnect() {
	pending := h.pending
	h.pending = nil
	for _, cb := range pending {
		cb(nil, disconnected)
	}
}

// Called after nsgo.Run returns. EOF lets the host stop its worker processes.
func (h *host) close() {
	close(h.out)
	select {
	case <-h.done:
	case <-time.After(20 * time.Second):
		if err := h.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			log.Print(err)
		}
		<-h.done
	}
}
