//go:build upstream && ((darwin && !ios) || (linux && !android))

package webstudio

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Both processes are real, but the model listens only on loopback. A second
// studio profile has no local reports, just as when importing an external turn.
func TestInstalledRelayFromStudio(t *testing.T) {
	paths := map[string]string{"pi": os.Getenv("WL_TEST_PI"), "opencode": os.Getenv("WL_TEST_OPENCODE")}
	for host, exe := range paths {
		if !filepath.IsAbs(exe) {
			t.Skip("set WL_TEST_PI and WL_TEST_OPENCODE to the absolute CLI paths to test " + host)
		}
	}
	testclient.Isolate(t)
	model := testclient.New(t)
	for host := range paths {
		model.Configure(t, host)
	}
	ws, entry := bindingProject(t)
	write := func(rel, s string) { bindingFile(t, filepath.Join(ws.path, ".specrune", rel), s) }
	write(".developer", "name=relay-test\n")
	write("workflow.md", "# Workflow\n\n#### 2.1 Implement\n\nImplement.\n\n#### 2.2 Review\n\nVerify.\n\n#### 2.3 Repair\n\nFix.\n")
	write("spec/index.md", "# Disposable guidance\n")
	write("tasks/demo/prd.md", "# Relay\n\n## Goal\n\nTest a real handoff.\n")
	for _, role := range []string{"implement", "check"} {
		write("tasks/demo/"+role+".jsonl", `{"file":".specrune/spec/index.md","reason":"Fixture"}`+"\n")
	}
	screen := func() executionScreen {
		c := clientHarness(t)
		t.Cleanup(c.window.Close)
		w, err := openWorkspace(ws.path)
		if err != nil {
			t.Fatal(err)
		}
		w.setHistoryDir(filepath.Join(c.window.data, "runs"))
		c.window.ws = w
		for host, path := range paths {
			for key, value := range map[string]string{clientPathKey(host): path, clientModelKey(host): testclient.ModelID} {
				if err := c.window.cx.Storage().SetItem(key, value); err != nil {
					t.Fatal(err)
				}
			}
		}
		return executionScreen{c, t, ws.path}
	}
	c := screen()
	stages := []stage{{"opencode", "implement", "实现", "第一次实现"}, {"pi", "check", "初审", "检查结果"}, {"opencode", "implement", "修复", "根据初审修正"}, {"pi", "check", "复审", "再次检查"}}
	p := planInput{Root: ws.path, Name: "跨端审查", Task: entry.ID, Generation: entry.Generation, Auto: true, Stages: stages}
	ids := []string{"2.1", "2.2", "2.3", "2.2"}
	var markers []string
	activity := evidence.NewActivityReader()
	for i, id := range ids {
		markers = append(markers, fmt.Sprintf("reply-%d-%s", i, rand.Text()))
		model.Reply(markers[i], "specrune context --mode phase --step "+id)
	}
	if _, err := c.invoke("studio_relay", p, func(msg string) int {
		if !strings.Contains(msg, "OpenCode") || !strings.Contains(msg, "Pi") {
			t.Fatal("missing actual participants")
		}
		return 0
	}); err != nil {
		t.Fatal(err)
	}
	var answered string
	wait := func(c executionScreen, question bool) {
		t.Helper()
		w := c.window
		c.WaitUntil(40*time.Second, func() bool {
			return w.job == nil || w.run != nil && w.run.Question != nil && w.run.Question.ID != answered
		})
		if w.run == nil {
			t.Fatal("no live report")
		}
		if (w.run.Question != nil) != question || !question && w.run.State != "finished" {
			t.Fatalf("unexpected state %s at %d (%s), expected question=%v", w.run.State, w.run.Index, w.run.Failure, question)
		}
	}
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	h, err := upstream.Start("node", script, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	owners := []string{"opencode", "pi", "opencode", "pi"}
	for i, id := range ids {
		wait(c, true)
		q := c.window.run.Question
		chats := activity.Scan(t.Context(), time.Now())
		session := c.window.run.Steps[i].Session
		if len(chats) != 1 || chats[0].Cwd != ws.path || chats[0].Host != stages[i].Host || chats[0].Session != session ||
			ws.verifyBinding(entry, stages[i].Host, session) != nil {
			t.Errorf("%s: missing native turn or wrong task binding at approval", stages[i].Host)
		}
		targets := activeTargets(c.window.ringRegistry(), chats)
		if len(targets) != 1 || targets[0].root != ws.path || targets[0].generation != entry.Generation || len(targets[0].sessions) != 0 {
			t.Fatal("monitor must follow the managed run without borrowing the native turn")
		}
		assertRelayRing(t, h, c.window, ids[:i], owners[:i])
		if c.window.run.Index != i || q.Kind != "approval" || !strings.Contains(q.Message, "--step "+id) {
			t.Errorf("wrong approval %s @ %d", q.Kind, i)
		}
		requests := model.Requests()
		if len(requests) != 2*i+1 || i > 0 && !strings.Contains(requests[2*i], markers[i-1]) {
			t.Fatalf("handoff at %d, model requests=%d", i, len(requests))
		}
		answered = q.ID
		if err := c.reply(q.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	wait(c, false)
	report := c.completed("finished")
	if len(activity.Scan(t.Context(), time.Now())) != 0 {
		t.Error("idle conversation still active")
	}
	if len(report.Steps) != len(stages) {
		t.Fatal("missing report stages")
	}
	sessions := map[string]bool{}
	for i, s := range report.Steps {
		if s.Host != stages[i].Host || s.Output != markers[i] || s.Session == "" || sessions[s.Session] || len(s.Phases) != 1 || s.Phases[0].ID != ids[i] {
			t.Fatalf("stage %d: host=%s phases=%+v session=%t", i, s.Host, s.Phases, s.Session != "")
		}
		sessions[s.Session] = true
	}
	t.Log("four independently approved turns and three handoffs verified")
	r := launcherReader{root: ws.path, runs: filepath.Join(c.window.data, "runs"), generation: entry.Generation, host: h}
	graph := r.read(t.Context())
	want := []launcher.VisitMeta{{Host: "opencode"}, {Host: "pi", Review: 1}, {Host: "opencode"}, {Host: "pi", Review: 2}}
	var got []string
	for _, s := range graph.Recent {
		got = append(got, s.ID)
	}
	if !slices.Equal(got, ids) || !slices.Equal(graph.RecentMeta, want) {
		t.Errorf("got visits %v, labels %+v, issue=%s", got, graph.RecentMeta, graph.Issue)
	}
	standalone := launcherReader{root: ws.path, runs: t.TempDir(), generation: entry.Generation, host: h}
	fromStorage := standalone.read(t.Context())
	if fromStorage.Generation != entry.Generation || fromStorage.Issue != "" || len(fromStorage.Steps) != 0 ||
		len(fromStorage.Recent) != 0 || len(fromStorage.RecentMeta) != 0 || fromStorage.Current != "" {
		t.Errorf("profile without managed reports has steps=%d visits=%d current=%s issue=%s", len(fromStorage.Steps), len(fromStorage.Recent), fromStorage.Current, fromStorage.Issue)
	}
	for _, edge := range []launcher.Edge{{From: "2.2", To: "2.3", Taken: true}, {From: "2.3", To: "2.2", Taken: true}} {
		if !slices.Contains(graph.Edges, edge) || slices.Contains(fromStorage.Edges, edge) {
			t.Errorf("review transition %+v must be confined to the managed profile", edge)
		}
	}
	assertRelayRing(t, h, c.window, ids, owners)
	query := map[string]string{"root": ws.path}
	v, err := c.invoke("studio_sessions", query, nil)
	if err != nil || len(v.([]runner.Run)) != 1 || v.([]runner.Run)[0].ID != report.ID {
		t.Fatal("no saved relay", err)
	}
	resume := func(c executionScreen, i int, in continuation) {
		t.Helper()
		original := report.Steps[i]
		in.Root = c.root
		in.Prompt = "Continue the selected conversation " + rand.Text()
		before := len(model.Requests())
		model.Reply("continued", "")
		if _, err := c.invoke("studio_continue", in, func(msg string) int {
			if !strings.Contains(msg, original.Session) {
				t.Fatal("wrong confirmation target")
			}
			return 0
		}); err != nil {
			t.Fatal("resume", original.Host, err)
		}
		wait(c, false)
		continued := c.completed("finished")
		reqs := model.Requests()
		if len(continued.Steps) != 1 || continued.Steps[0].Session != original.Session || len(reqs) != before+1 || !strings.Contains(reqs[before], markers[i]) || !strings.Contains(reqs[before], in.Prompt) {
			t.Fatal("wrong history or duplicate turn", i)
		}
		t.Logf("%s: original ID and history, exactly one new prompt, external=%v", original.Host, in.External != nil)
	}
	for _, i := range []int{0, 1} {
		resume(c, i, continuation{Report: report.ID, Stage: i})
	}
	external := screen()
	assertStaticWorkflow(t, external.window.ws, h, entry)
	v, err = external.invoke("studio_sessions", query, nil)
	if err != nil || len(v.([]runner.Run)) != 0 {
		t.Fatal("non-isolated external session list", err)
	}
	v, err = external.invoke("studio_bound_sessions", query, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := v.([]boundSession)
	for _, i := range []int{2, 3} {
		j := slices.IndexFunc(rows, func(row boundSession) bool {
			return row.Host == stages[i].Host && row.Session == report.Steps[i].Session
		})
		if j < 0 {
			t.Fatalf("missing verified %s session in %d rows", stages[i].Host, len(rows))
		}
		if rows[j].Unavailable != "" {
			t.Fatal(rows[j].Unavailable)
		}
		resume(external, i, continuation{External: &rows[j]})
	}
}

// Ask the same live and historical routes used by the main ring. The
// monitor and the classic canvas must not be the only views with receipts.
func assertRelayRing(t *testing.T, h service, w *Window, ids, hosts []string) {
	t.Helper()
	live := liveRun(w.run)
	viewer := Window{ws: w.ws, host: h, data: w.data, run: w.run}
	reader := viewer.newRingReader()
	scope := reader.scope(w.ws, w.ringRegistry(), filepath.Join(w.data, "runs"))
	read := func(req map[string]string, out any) {
		t.Helper()
		b, _ := json.Marshal(req)
		response, err := reader.service.Read(t.Context(), scope, b)
		raw, _ := json.Marshal(response)
		if err != nil || json.Unmarshal(raw, out) != nil || strings.Contains(string(raw), "external:") || strings.Contains(string(raw), "managed:") {
			t.Fatalf("unexpected ring response for %s: %v", req["route"], err)
		}
	}
	type card struct {
		ID    string
		Hosts []string
	}
	var rows []card
	if live {
		var list struct{ Items []card }
		read(map[string]string{"route": "live"}, &list)
		rows = list.Items
		if len(rows) != 1 || !slices.Equal(rows[0].Hosts, []string{w.run.Steps[w.run.Index].Host}) {
			t.Fatal("live ring missing actual host")
		}
	} else {
		read(map[string]string{"route": "roots"}, &rows)
		if len(rows) != 1 {
			t.Fatal("expected current project")
		}
		read(map[string]string{"route": "list", "root": rows[0].ID}, &rows)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one task, got %d", len(rows))
	}
	var result struct {
		Current string
		Live    bool
		Visits  []struct {
			ID, Host string
			Round    int
		}
		Edges []ring.Edge
	}
	read(map[string]string{"route": "task", "id": rows[0].ID}, &result)
	if len(result.Visits) != len(ids) || result.Live != live || live && len(ids) > 0 && result.Current != ids[len(ids)-1] {
		t.Fatalf("ring visits=%+v current=%s live=%v", result.Visits, result.Current, result.Live)
	}
	rounds := map[string]int{}
	for i, v := range result.Visits {
		rounds[v.ID]++
		if v.ID != ids[i] || v.Host != hosts[i] || v.Round != rounds[v.ID] {
			t.Errorf("ring visit %d: %+v", i, v)
		}
		if i > 0 && ids[i-1] == "2.3" && !slices.ContainsFunc(result.Edges, func(e ring.Edge) bool { return e.From == "2.3" && e.To == "2.2" && e.Taken }) {
			t.Error("ring dropped the re-review transition")
		}
	}
}
