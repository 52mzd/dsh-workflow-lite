//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func receiptFrame(body string) string {
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
}

// Reuse the test binary as a one-shot hook peer on all supported platforms.
// It checks both the process boundary and that no other method is called.
func TestMain(m *testing.M) {
	if len(os.Args) != 2 || os.Args[1] != "hook-serve" {
		os.Exit(m.Run())
	}
	raw, err := io.ReadAll(os.Stdin)
	if err != nil || os.Getenv("SPECRUNE_CONTEXT_ID") != "" {
		os.Exit(21)
	}
	_, body, _ := strings.Cut(string(raw), "\r\n\r\n")
	var request struct {
		ID     int    `json:"id"`
		Method string `json:"method"`
		Params struct {
			Root  string `json:"repoRoot"`
			Epoch string `json:"epoch"`
			After uint64 `json:"after"`
		} `json:"params"`
	}
	if string(raw) != receiptFrame(body) || json.Unmarshal([]byte(body), &request, json.RejectUnknownMembers(true)) != nil ||
		request.Method != "workflow.read" || request.ID != 1 {
		os.Exit(22)
	}
	here, e1 := os.Stat(".")
	supplied, e2 := os.Stat(request.Params.Root)
	if e1 != nil || e2 != nil || !filepath.IsAbs(request.Params.Root) || !os.SameFile(here, supplied) {
		os.Exit(23)
	}
	cursor := fmt.Sprintf("%s %d", request.Params.Epoch, request.Params.After)
	if err := os.WriteFile("cursor", []byte(cursor), 0600); err != nil {
		os.Exit(24)
	}
	response, err := os.ReadFile("response")
	if err != nil {
		os.Exit(25)
	}
	if request.Params.Epoch != "" {
		if delta, err := os.ReadFile("delta"); err == nil {
			response = delta
		}
	}
	fmt.Fprintln(os.Stderr, "private-error-not-for-users")
	switch string(response) {
	case "wait":
		time.Sleep(time.Minute)
	case "fail":
		os.Exit(26)
	case "large":
		fmt.Print(strings.Repeat("x", 2<<20))
	default:
		_, _ = os.Stdout.Write(response)
	}
	os.Exit(0)
}

func frameFor(t *testing.T, w Window) string {
	t.Helper()
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	return receiptFrame(`{"id":1,"protocol":1,"window":` + string(raw) + "}")
}

func TestWorkflowReadStrictFrame(t *testing.T) {
	first, delta, _ := contractWindows(t)
	valid := frameFor(t, first)
	if w, err := decodeFrame([]byte(valid)); err != nil || w.Seq != 5 || !w.Reset {
		t.Fatalf("snapshot: %v", err)
	}
	if w, err := decodeFrame([]byte(frameFor(t, delta))); err != nil || w.Seq != 22 || w.Reset {
		t.Fatalf("delta: %v", err)
	}
	_, body, _ := strings.Cut(valid, "\r\n\r\n")
	invalid := []string{"", valid + "\n", valid[:len(valid)-1], valid + valid, "Content-Length: 1\r\n\r\n" + body,
		"Content-Length: 0\r\n" + valid, strings.Replace(valid, "\r\n\r\n", "\n\n", 1),
		receiptFrame(`{"id":1,"protocol":1,"error":"very private user prompt"}`),
		receiptFrame(`{"id":1,"protocol":1,"window":null}`),
	}
	for _, pair := range [][2]string{
		{`"protocol":1`, `"protocol":2`}, {`"id":1`, `"id":2`}, {`"id":1`, `"id":1,"id":1`},
		{`"seq":5,`, ""}, {`"reset":true,`, ""}, {`"reset":true`, `"reset":null`}, {`"source"`, `"Source"`},
		{`"id":1`, `"error":null,"id":1`}, {`"id":1`, `"text":"private","id":1`},
		{`"seq":1,`, `"s\u0065q":0,"seq":1,`},
	} {
		updated := strings.Replace(body, pair[0], pair[1], 1)
		if updated == body {
			t.Fatal("missing replacement", pair)
		}
		invalid = append(invalid, receiptFrame(updated))
	}
	for i, frame := range invalid {
		if _, err := decodeFrame([]byte(frame)); err != ErrInvalid {
			t.Errorf("bad frame %d returned %v", i, err)
		}
	}
	legacy := receiptFrame(`{"id":1,"protocol":1,"error":"未知的 hook 方法 \"workflow.read\""}`)
	if _, err := decodeFrame([]byte(legacy)); !errors.Is(err, ErrUnavailable) {
		t.Fatal("legacy CLI", err)
	}
}

// Exercise the optional production CLI without a real model or user profile.
// The fixture does not need user tasks or an installed host plugin.
func TestWorkflowReadCLI(t *testing.T) {
	cli := os.Getenv("WL_TEST_RECEIPTS_CLI")
	if cli == "" {
		t.Skip("set WL_TEST_RECEIPTS_CLI to an absolute v1-capable SpecRune CLI")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("CLI fixture must be absolute")
	}
	root, _, _ := projectFixture(t)
	home := t.TempDir()
	r := New(func(context.Context) (string, error) { return cli, nil })
	defer r.Close()
	// Populate the producer in batches. The consumer still reads exactly
	// one frame at a time and must advance its cursor across retention.
	record := func(kind string, count int) {
		t.Helper()
		params := map[string]string{"repoRoot": root, "contextKey": "pi_receipt_fixture", "kind": kind}
		body, err := json.Marshal(map[string]any{"id": 2, "method": "workflow.record", "params": params})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), cli, "hook-serve")
		cmd.Dir = root
		cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "SPECRUNE_AUTO_UPDATE=0"}
		cmd.Stdin = strings.NewReader(strings.Repeat(receiptFrame(string(body)), count))
		if err := cmd.Run(); err != nil {
			t.Fatal("record", err)
		}
	}
	for index, kind := range []string{"active", "stop"} {
		record(kind, 1)
		got, err := r.Read(t.Context(), root)
		if err != nil || int(got.Seq) != index+1 || len(got.Events) != index+1 || got.Reset != (index == 0) || got.Events[index].Kind != kind ||
			got.Events[index].Host != "pi" {
			t.Fatalf("%s: seq=%d reset=%v err=%v", kind, got.Seq, got.Reset, err)
		}
	}
	record("active", maxEvents-2)
	first, err := r.Read(t.Context(), root)
	if err != nil || first.First != 1 || first.Seq != maxEvents || len(first.Events) != maxEvents {
		t.Fatal("full window", first.First, first.Seq, err)
	}
	path := filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	record("active", 34)
	// The original high-water cursor still yields a genuine short delta.
	delta, err := fetch(t.Context(), cli, root, first)
	if err != nil || delta.Reset || len(delta.Events) != 34 || delta.Events[0].Seq != first.Seq+1 {
		t.Fatal("clipped increment", delta.First, delta.Seq, err)
	}
	joined, err := merge(first, delta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// The reader also requests the overlap. Clipping moved its cursor
	// out of range, so the producer now returns a complete reset.
	next, err := r.Read(t.Context(), root)
	if err != nil || len(next.Events) != maxEvents || next.First != 35 || !slices.Equal(next.Events, joined.Events) ||
		next.Seq != maxEvents+34 || next.Events[0] != first.Events[34] || next.Events[maxEvents-1].Seq != next.Seq {
		t.Fatal("clipped overlap", next.First, next.Seq, err)
	}
	if !next.Reset {
		t.Error("clipped cursor did not request the overlap")
	}
	// Restore an earlier producer snapshot between polls. A stop replaces
	// one of the pulses, with many more pulses and a newer sequence after it.
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, saved, 0600); err != nil {
		t.Fatal(err)
	}
	record("stop", 1)
	record("active", 34)
	if w, err := r.Read(t.Context(), root); err != ErrInvalid || w.Seq != 0 || len(w.Events) != 0 {
		t.Errorf("conflicting stop returned seq=%d events=%d err=%v", w.Seq, len(w.Events), err)
	}
	if err := os.WriteFile(path, good, 0600); err != nil {
		t.Fatal(err)
	}
	if w, err := r.Read(t.Context(), root); err != nil || !slices.Equal(w.Events, next.Events) {
		t.Fatal("matching window did not recover", err)
	}
	// Corrupt only this disposable producer's tail. Never return its cached
	// prefix or include the writer's data in an error.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString("fixture-private-tail")
	if closeErr := file.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if w, err := r.Read(t.Context(), root); err == nil || len(w.Events) != 0 || strings.Contains(err.Error(), "fixture-private-tail") {
		t.Fatal("invalid suffix did not revoke the window")
	}
}

func TestWorkflowReadChildFailure(t *testing.T) {
	root, first, _ := projectFixture(t)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	first.Worktree = strings.Repeat("c", 24)
	for _, reply := range []string{"large", "fail", frameFor(t, first)} {
		simulateCLI(t, root, reply)
		if w, err := r.Read(t.Context(), root); err != ErrInvalid || len(w.Events) != 0 {
			t.Fatal("unsafe result", err)
		}
	}
	simulateCLI(t, root, "wait")
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	if _, err := r.Read(ctx, root); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stalled read: %v", err)
	}
}
