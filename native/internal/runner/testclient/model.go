// Package testclient provides a loopback model for installed-client tests.
// It never selects an executable, workspace, user profile, or real model.
package testclient

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

const ModelID = "relay/mock"

// BaseURL is for the disposable DSH SDK profile, which also uses chat completions.
func (m *Model) BaseURL() string { return m.url }

type Model struct {
	url      string
	mu       sync.Mutex
	queue    []response
	requests []string
	holdAt   int
	hold     chan struct{}
	waiting  chan struct{}
}

type response struct{ text, tool, command string }

func New(t testing.TB) *Model {
	t.Helper()
	m := &Model{}
	s := httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(s.Close)
	m.url = s.URL + "/v1"
	return m
}

// Configure requires a disposable HOME and client data directories, shared
// across every stage that is expected to see the same session history.
func (m *Model) Configure(t testing.TB, host string) {
	t.Helper()
	switch host {
	case "opencode":
		t.Setenv("OPENCODE_DISABLE_AUTOUPDATE", "true")
		t.Setenv("OPENCODE_DISABLE_MODELS_FETCH", "true")
		t.Setenv("OPENCODE_CONFIG_CONTENT", fmt.Sprintf(`{
			"enabled_providers":["relay"], "model":"%s", "small_model":"%s",
			"permission":{"*":"ask"},
			"provider":{"relay":{"name":"Relay", "npm":"@ai-sdk/openai-compatible",
				"options":{"baseURL":"%s", "apiKey":"mock"}, "models":{"mock":{"name":"Mock"}}}}
		}`, ModelID, ModelID, m.url))
	case "pi":
		t.Setenv("PI_OFFLINE", "1")
		root := os.Getenv("PI_CODING_AGENT_DIR")
		if !filepath.IsAbs(root) {
			t.Fatal("set an isolated PI_CODING_AGENT_DIR before configuring Pi")
		}
		if err := os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(filepath.Join(root, "models.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = fmt.Fprintf(file, `{"providers":{"relay":{"baseUrl":"%s","api":"openai-completions","apiKey":"mock","models":[{"id":"mock","name":"Mock"}]}}}`, m.url)
		closeErr := file.Close()
		if err != nil {
			t.Fatal(err)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	default:
		t.Fatal("unsupported test client", host)
	}
}

// Reply queues one turn. A nonempty command makes the model issue a bash
// tool call first, then send the final answer after receiving the result.
func (m *Model) Reply(text, command string) {
	m.ToolReply("bash", text, command)
}

// RequestOnly leaves no final answer queued for the next turn when the
// client is expected to stop at the tool permission request.
func (m *Model) RequestOnly(command string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queue = append(m.queue, response{tool: "bash", command: command})
}

// ToolReply scripts a sequence of explicit shell calls in a single turn.
func (m *Model) ToolReply(tool, text string, commands ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, command := range commands {
		if command != "" {
			m.queue = append(m.queue, response{tool: tool, command: command})
		}
	}
	m.queue = append(m.queue, response{text: text})
}

// Requests returns conversation messages, excluding title generation. A
// successful tool call results in two requests, one carrying its result.
func (m *Model) Requests() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

// Hold lets an integration test inspect the still-live client after a
// specific tool result, independent of machine speed or polling timing.
func (m *Model) Hold(t testing.TB, n int) (<-chan struct{}, func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.holdAt = n
	m.hold = make(chan struct{})
	m.waiting = make(chan struct{})
	hold := m.hold
	release := sync.OnceFunc(func() { close(hold) })
	t.Cleanup(release)
	return m.waiting, release
}

func (m *Model) next(messages json.RawMessage) (response, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, string(messages))
	if len(m.queue) == 0 {
		return response{}, len(m.requests)
	}
	item := m.queue[0]
	m.queue = m.queue[1:]
	return item, len(m.requests)
}

type record map[string]any

func (m *Model) serve(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Messages json.RawMessage
		Stream   bool
		Tools    []json.RawMessage
	}
	if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&in) != nil {
		http.Error(w, "invalid test request", http.StatusBadRequest)
		return
	}
	answer := response{text: "Relay test"}
	n := 0
	if len(in.Tools) > 0 {
		answer, n = m.next(in.Messages)
		m.mu.Lock()
		if m.holdAt == n {
			close(m.waiting)
			c := m.hold
			m.mu.Unlock()
			select {
			case <-c:
			case <-r.Context().Done():
				return
			}
		} else {
			m.mu.Unlock()
		}
		if answer == (response{}) {
			http.Error(w, "unexpected model invocation", http.StatusBadRequest)
			return
		}
	}
	reason := "stop"
	message := record{"role": "assistant", "content": answer.text}
	if answer.command != "" {
		reason = "tool_calls"
		args, _ := json.Marshal(record{"command": answer.command, "description": "Check the current step"})
		message = record{"role": "assistant", "tool_calls": []record{{"index": 0, "id": fmt.Sprintf("call_%d", n), "type": "function", "function": record{"name": answer.tool, "arguments": string(args)}}}}
	}
	chunk := func(kind string, choice record) []byte {
		data, _ := json.Marshal(record{"id": fmt.Sprintf("chatcmpl-mock-%d", n), "created": time.Now().Unix(), "object": kind, "model": "mock", "choices": []record{choice}, "usage": record{"prompt_tokens": 2, "completion_tokens": 2, "total_tokens": 4}})
		return data
	}
	if !in.Stream {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(chunk("chat.completion", record{"index": 0, "message": message, "finish_reason": reason}))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, part := range []record{{"index": 0, "delta": message, "finish_reason": nil}, {"index": 0, "delta": record{}, "finish_reason": reason}} {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", chunk("chat.completion.chunk", part))
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}
