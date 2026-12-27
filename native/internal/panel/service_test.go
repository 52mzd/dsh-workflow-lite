package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Re-exec the Go test binary as a JSONL peer for ordinary tests, independent
// of the developer's Node, npm and SpecRune installation.
func TestMain(m *testing.M) {
	if name := filepath.Base(os.Args[0]); name == "git" || name == "git.exe" {
		tree, err := filepath.Abs("../工作树")
		if err != nil || !slices.Equal(os.Args[1:], []string{"worktree", "list", "--porcelain"}) {
			os.Exit(2)
		}
		fmt.Println("worktree", tree)
		os.Exit(0)
	}
	if len(os.Args) == 2 && filepath.Base(os.Args[1]) == "peer.mjs" {
		in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
		var previous *response
		for {
			var req struct {
				ID uint64
				Request
			}
			if in.Decode(&req) != nil {
				os.Exit(0)
			}
			if req.Grants == nil || req.Roots == nil {
				os.Exit(2)
			}
			result, _ := json.Marshal(req.Active)
			r := response{ID: req.ID, Reply: Reply{Result: result}}
			switch req.Path {
			case "/specrune/exit":
				os.Exit(3)
			case "/specrune/corrupt":
				fmt.Println("not json")
				os.Exit(0)
			case "/specrune/pause":
				time.Sleep(100 * time.Millisecond)
			case "/specrune/pair":
				if previous == nil {
					previous = &r
					continue
				}
				_ = out.Encode(r)
				_ = out.Encode(previous)
				previous = nil
				continue
			}
			_ = out.Encode(r)
		}
	}
	os.Exit(m.Run())
}

func testService(t *testing.T) *Service {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	script := filepath.Join(tmp, "peer.mjs")
	if err := os.WriteFile(script, nil, 0600); err != nil {
		t.Fatal(err)
	}
	s := New(exe, script, filepath.Join(tmp, "private"))
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestLazyStartAndPermanentClose(t *testing.T) {
	s := testService(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := Request{Method: "GET", Path: "/specrune/projects"}
	if _, err := s.Request(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Request(t.Context(), Request{Method: "GET", Path: "/specrune/projects", Active: strings.Repeat("a", maxRequest)}); err == nil {
		t.Fatal("accepted oversized request")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Request(t.Context(), req); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.data); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected data directory")
	}
}

func TestOutOfOrder(t *testing.T) {
	s := testService(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var calls sync.WaitGroup
	for i := range 10 {
		calls.Go(func() {
			data := fmt.Sprint(i) + strings.Repeat("b", 70000)
			got, err := s.Request(ctx, Request{Method: "GET", Path: "/specrune/pair", Active: data})
			if err != nil || string(got.Result) != `"`+data+`"` {
				t.Errorf("reply mismatch for %d: %v", i, err)
			}
		})
	}
	calls.Wait()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLateResponseAndRestart(t *testing.T) {
	s := testService(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ok := func() {
		t.Helper()
		got, err := s.Request(ctx, Request{Method: "GET", Path: "/specrune/projects", Active: "next"})
		if err != nil || string(got.Result) != `"next"` {
			t.Fatalf("missing reply: %s %v", got.Result, err)
		}
	}
	ok()
	short, stop := context.WithTimeout(ctx, 20*time.Millisecond)
	defer stop()
	if _, err := s.Request(short, Request{Method: "GET", Path: "/specrune/pause", Active: "old"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	ok()
	for _, action := range []string{"exit", "corrupt"} {
		if _, err := s.Request(ctx, Request{Method: "GET", Path: "/specrune/" + action}); err == nil || ctx.Err() != nil {
			t.Fatalf("caller did not receive failure on %s: %v", action, err)
		}
		ok()
	}
}
