//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Exercise both log formats through the bundled workflow host. A replacement
// task in the same project must not inherit even one frame of dialogue.
func TestLauncherDialogueThroughWorkflowHost(t *testing.T) {
	for _, skin := range []launcher.Skin{launcher.SkinRing, launcher.SkinDesktop} {
		t.Run(string(skin), func(t *testing.T) { checkLauncherDialogueThroughWorkflowHost(t, skin) })
	}
}

func checkLauncherDialogueThroughWorkflowHost(t *testing.T, skin launcher.Skin) {
	c, _, _, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.LivePreview = skin, true, skin == launcher.SkinDesktop
	l.state.Set(s)
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	host, err := upstream.Start("node", script, w.data)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	w.host = host
	preview := func(p launcher.Project, i int, client, want string) {
		t.Helper()
		if skin != launcher.SkinDesktop {
			return
		}
		read := w.previewVisit(w.cx, p, i)
		c.WaitUntil(5*time.Second, func() bool { return !read().Loading })
		d := read()
		if d.Host != client || d.At != p.RecentAt[i] || len(d.Messages) != 1 || d.Messages[0].Text != want || l.dialogue.reader != nil {
			t.Fatalf("%s preview %d: wrong or selected dialogue %+v", client, i, d)
		}
	}
	dsh := s.Current()
	dsh.Recent, dsh.RecentAt = dsh.Steps, []int64{at}
	preview(dsh, 0, "dsh", "审查中")
	check := func(host, command, arg string, round int, message string) {
		t.Helper()
		w.launcherAction(command, arg)
		if d := l.state.GetUntracked().Dialogue; !d.Loading || len(d.Messages) > 0 {
			t.Fatal("old messages remained visible during a switch", d)
		}
		c.WaitUntil(5*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
		d := l.state.GetUntracked().Dialogue
		if d.Host != host || d.Round != round || d.At <= 0 || len(d.Messages) != 1 || d.Messages[0].Text != message {
			t.Fatalf("%s %s: unexpected dialogue %+v", command, arg, d)
		}
	}
	check("dsh", "step", "2.2", 1, "审查中")
	p := l.state.GetUntracked().Current()
	old := p
	p.Generation = "replacement"
	l.publish([]launcher.Project{p}, "", nil)
	if s := l.state.GetUntracked(); s.Page != "list" || len(s.Dialogue.Messages) > 0 || l.dialogue.reader != nil {
		t.Fatal("new task inherited old conversation")
	}
	root := old.Root
	bindingFile(t, filepath.Join(root, ".specrune/.runtime/sessions/dsh_worker.json"), "{}")
	bindingFile(t, filepath.Join(root, ".specrune/.runtime/sessions/codex_s.json"), `{"current_task":"demo"}`)
	start := time.Now().UTC().Add(-time.Second)
	rows := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s","cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"one"}}
`, root, start.Format(time.RFC3339Nano))
	for i, id := range []string{"2.2", "2.3", "2.2"} {
		when := start.Add(time.Duration(i+1) * 10 * time.Millisecond)
		rows += fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"item_completed","thread_id":"s","turn_id":"one","item":{"type":"CommandExecution","status":"completed","exit_code":0,"cwd":%q,"command":["/bin/zsh","-lc","specrune context --mode phase --step %s"]}}}
{"type":"event_msg","payload":{"type":"item_completed","thread_id":"s","turn_id":"one","completed_at_ms":%d,"item":{"type":"AgentMessage","phase":"commentary","content":[{"type":"Text","text":"reply %d"}]}}}
`, when.Format(time.RFC3339Nano), root, id, when.UnixMilli()+1, i+1)
	}
	bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/s.jsonl"), rows)
	r := launcherReader{root: root, runs: w.data, sessions: []string{"codex_s"}, host: host}
	active := r.read(t.Context())
	active.Temporary, active.Host = true, "codex"
	l.publish([]launcher.Project{active}, "", nil)
	preview(active, 0, "codex", "reply 1")
	preview(active, 2, "codex", "reply 3")
	check("codex", "step", "2.2", 2, "reply 3")
	check("codex", "round", "1", 1, "reply 1")
	check("codex", "visit", "1", 1, "reply 2")
	w.launcherAction("list", "")
}
