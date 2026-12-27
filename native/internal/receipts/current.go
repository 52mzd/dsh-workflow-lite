//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

// ConfirmSessions is used only while a multi-session update is pending.
// Let the CLI decide which exact pointers are still current. One deadline,
// one verified executable and one observation apply to the entire batch.
func (r *Reader) ConfirmSessions(ctx context.Context, root string, w Window, refs map[string]string) map[string]bool {
	if ctx.Err() != nil || r.resolve == nil || len(refs) == 0 || len(refs) > maxEvents {
		return nil
	}
	r.mu.Lock()
	p := r.current(root) // Never create or resume a forgotten observation.
	attached := p != nil && p.observation != nil
	r.mu.Unlock()
	if !attached {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	select {
	case p.gate <- struct{}{}:
		defer func() { <-p.gate }()
	case <-ctx.Done():
		return nil
	case <-p.life.Done():
		return nil
	}
	stop := context.AfterFunc(p.life, cancel)
	defer stop()
	current := p.window
	if p.life.Err() != nil || p.failure != nil || current.Schema != 1 || w.Schema != current.Schema ||
		current.Epoch != w.Epoch || current.First != w.First || current.Seq != w.Seq ||
		current.Worktree != w.Worktree || current.Repo != w.Repo || !p.signalCurrent(root) {
		return nil
	}
	cli, err := r.resolve(ctx)
	if err != nil || !filepath.IsAbs(cli) {
		return nil
	}
	if info, err := os.Lstat(cli); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	live := map[string]Stream{}
	for _, s := range Streams(current, time.Now()) {
		if s.Active {
			live[s.Session] = s
		}
	}
	confirmed := map[string]bool{}
	for key, ref := range refs {
		host, id, ok := strings.Cut(key, "_")
		s, active := live[evidence.WorkflowHash(key)]
		if !ok || !active || s.Host != host || len(key) > 160 || !namePattern.MatchString(id) ||
			strings.HasPrefix(key, "pi_process_") || !strings.EqualFold(s.TaskRef, ref) {
			continue
		}
		if ctx.Err() != nil || p.life.Err() != nil || !p.signalCurrent(root) {
			return nil
		}
		if taskCurrent(ctx, cli, root, key, ref) {
			confirmed[key] = true
		}
	}
	if ctx.Err() != nil || p.life.Err() != nil || !p.signalCurrent(root) {
		return nil
	}
	return confirmed
}

func (p *grant) signalCurrent(root string) bool {
	s, err := p.watchSignal(root)
	if err != nil || !s.sameFile(p.last) {
		p.invalidate()
		return false
	}
	return true
}

func taskCurrent(ctx context.Context, cli, root, key, ref string) bool {
	var out replyBytes
	cmd := exec.CommandContext(ctx, cli, "task", "current", "--json")
	runner.PrepareCommand(cmd)
	cmd.Dir = root
	cmd.Env = []string{"SPECRUNE_AUTO_UPDATE=0", "SPECRUNE_CONTEXT_ID=" + key}
	cmd.Stdout = &out
	cmd.WaitDelay = 250 * time.Millisecond
	return cmd.Run() == nil && ctx.Err() == nil && matchesCurrent(out, key, ref)
}

func matchesCurrent(out []byte, key, ref string) bool {
	var answer struct {
		Ref    string `json:"taskRef"`
		Key    string `json:"contextKey"`
		Source string `json:"source"`
		Stale  bool   `json:"stale"`
	}
	return json.Unmarshal(out, &answer) == nil &&
		!answer.Stale && answer.Key == key && answer.Source == "session:"+key && answer.Ref == ref
}
