package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Use this test binary as a tiny JSONL peer. Ordinary Go tests need no
// installed Node.js or prebuilt assets.
func TestMain(m *testing.M) {
	if os.Getenv("WL_UPSTREAM_TEST_PEER") == "1" {
		in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
		for {
			var req struct {
				ID     uint64
				Method string
				Args   json.RawMessage
			}
			if err := in.Decode(&req); err != nil {
				os.Exit(0)
			}
			switch req.Method {
			case "fail":
				os.Exit(7)
			case "bad":
				fmt.Println("not json")
				os.Exit(0)
			case "pause":
				time.Sleep(100 * time.Millisecond)
			case "ignoreEOF":
				_ = out.Encode(response{ID: req.ID, Result: req.Args})
				time.Sleep(time.Minute)
				os.Exit(1)
			case "reject":
				_ = out.Encode(response{ID: req.ID, Error: "rejected"})
				continue
			}
			_ = out.Encode(response{ID: req.ID, Result: req.Args})
		}
	}
	os.Exit(m.Run())
}

func testPeer(t *testing.T) *Host {
	t.Helper()
	t.Setenv("WL_UPSTREAM_TEST_PEER", "1")
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	peer, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	host, err := Start(peer, peer, filepath.Join(t.TempDir(), "private"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	return host
}

func TestConcurrentCalls(t *testing.T) {
	h := testPeer(t)
	var calls sync.WaitGroup
	for i := range 20 {
		calls.Go(func() {
			payload := json.RawMessage(fmt.Sprintf(`{"i":%d,"body":"%s"}`, i, strings.Repeat("a", 69000)))
			got, err := h.Call(t.Context(), Request{Method: "echo", Args: payload})
			if err != nil || string(got) != string(payload) {
				t.Errorf("reply mismatch %d: %v", i, err)
			}
		})
	}
	calls.Wait()
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Call(t.Context(), Request{Method: "echo"}); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func TestLateReplyDoesNotInterfere(t *testing.T) {
	h := testPeer(t)
	if _, err := h.Call(t.Context(), Request{Method: "reject"}); err == nil || err.Error() != "rejected" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := h.Call(ctx, Request{Method: "pause", Args: json.RawMessage("1")}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	got, err := h.Call(t.Context(), Request{Method: "echo", Args: json.RawMessage("2")})
	if err != nil || string(got) != "2" {
		t.Fatal(string(got), err)
	}
}

func TestBrokenPeer(t *testing.T) {
	for _, method := range []string{"fail", "bad"} {
		t.Run(method, func(t *testing.T) {
			h := testPeer(t)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			if _, err := h.Call(ctx, Request{Method: method}); err == nil || ctx.Err() != nil {
				t.Fatal("caller was not notified", err)
			}
			if err := h.Close(); err == nil {
				t.Fatal("missing service error")
			}
		})
	}
}

func TestMissingService(t *testing.T) {
	dir := t.TempDir()
	if _, err := Start("node", filepath.Join(dir, "missing.mjs"), dir); err == nil {
		t.Fatal("missing service")
	}
}

func TestShutdownTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("uses the real shutdown timeout")
	}
	h := testPeer(t)
	if _, err := h.Call(t.Context(), Request{Method: "ignoreEOF"}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- h.Close() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("hung peer reported clean shutdown")
		}
	case <-time.After(shutdownTimeout + 3*time.Second):
		_ = h.cmd.Process.Kill()
		t.Fatal("hung peer was not terminated")
	}
}
