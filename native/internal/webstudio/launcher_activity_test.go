//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/nsgo-dev/nsgo/core"
)

func TestActiveTargetsTrackDialogsNotProjectHistory(t *testing.T) {
	parent := t.TempDir()
	child := filepath.Join(parent, "service")
	temp := t.TempDir()
	reg := launcherRegistry{roots: []string{parent, child, child, "relative"}}
	chats := []evidence.Activity{
		{Host: "codex", Cwd: temp, Session: "another"},
		{Host: "dsh", Cwd: filepath.Join(child, "src"), Session: "session-live"},
		{Host: "codex", Cwd: child, Session: "x"},
		{Host: "codex", Cwd: child, Session: "x"},
		{Host: "bad", Cwd: parent, Session: "x"},
	}
	if targets := activeTargets(reg, nil); len(targets) != 0 {
		t.Fatal("idle projects", targets)
	}
	targets := activeTargets(reg, chats)
	if len(targets) != 2 || targets[0].root != child || targets[0].host != "both" || !slices.Equal(targets[0].sessions, []string{"codex_x", "dsh_live"}) || !targets[1].temporary || !slices.Equal(targets[1].sessions, []string{"codex_another"}) {
		t.Fatal(targets)
	}
	slices.Reverse(chats)
	if !slices.EqualFunc(targets, activeTargets(reg, chats), launcherTarget.same) {
		t.Fatal("subscription order changed")
	}
	if only := activeTargets(launcherRegistry{}, chats[:2]); len(only) != 1 || !only[0].temporary {
		t.Fatal(only)
	}
}

func TestActiveTargetsResolveSpecRuneFromSubdirectories(t *testing.T) {
	outer, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(outer, "project")
	cwd := filepath.Join(inner, "src")
	bindingFile(t, filepath.Join(outer, ".specrune/workflow.md"), "outer")
	bindingFile(t, filepath.Join(inner, ".specrune/workflow.md"), "inner")
	reg := launcherRegistry{roots: []string{outer}}
	chats := []evidence.Activity{{Host: "codex", Cwd: cwd, Session: "x"}, {Host: "dsh", Cwd: inner, Session: "session-test"}}
	rows := activeTargets(reg, chats)
	if len(rows) != 1 || rows[0].root != inner || !rows[0].temporary || rows[0].host != "both" || !slices.Equal(rows[0].sessions, []string{"codex_x", "dsh_test"}) {
		t.Fatal(rows)
	}
	reg.registeredOnly = true
	if rows := activeTargets(reg, chats); len(rows) != 0 {
		t.Fatal(rows)
	}
	bindingFile(t, filepath.Join(cwd, ".git"), "gitdir: elsewhere")
	if root := launcherRoot(cwd, nil); root != inner {
		t.Fatal(root)
	}
	bindingFile(t, filepath.Join(inner, ".specrune-disabled"), "")
	r := launcherReader{root: inner}
	if got := r.read(t.Context()); got.Status != "uninitialized" || got.Ref != "" {
		t.Fatal(got)
	}
}

func TestActiveTargetsFollowMostRecentSpecRuneCall(t *testing.T) {
	root := t.TempDir()
	chats := []evidence.Activity{
		{Host: "codex", Cwd: root, Session: "older", SpecRune: "查询任务", SpecRuneAt: 10, Updated: 50},
		{Host: "dsh", Cwd: root, Session: "session-live", SpecRune: "读取上下文", SpecRuneAt: 20, Updated: 30},
		{Host: "codex", Cwd: root, Session: "plain", Updated: 60},
	}
	collect := func() launcherTarget {
		t.Helper()
		rows := activeTargets(launcherRegistry{}, chats)
		if len(rows) != 1 || rows[0].host != "both" {
			t.Fatal(rows)
		}
		return rows[0]
	}
	before := collect()
	slices.Reverse(chats)
	if before.activity != "读取上下文" || !before.same(collect()) {
		t.Fatal("display changed with unrelated events or scan order")
	}
	chats[0].SpecRune, chats[0].SpecRuneAt = "创建任务", 55
	after := collect()
	if before.same(after) || !before.sameSource(after) || after.activity != "创建任务" {
		t.Fatal("operation should update the row without restarting its reader")
	}
}

func TestMonitorAutomaticDiscoveryDoesNotGrantAccess(t *testing.T) {
	screen := clientHarness(t)
	w := screen.window
	l := &monitorWindow{cx: w.cx, changes: make(chan launcherRegistry, 1), state: core.NewSignalFunc(w.cx, launcher.State{Page: "list"}, func(a, b launcher.State) bool { return false })}
	w.monitor = l
	registered, temporary := t.TempDir(), t.TempDir()
	w.ws.path = registered
	l.include(w, []string{registered}, true)
	if len(l.state.GetUntracked().Projects) != 0 {
		t.Fatal("saved shortcut visible before a turn")
	}
	chat := launcher.Project{Root: temporary, Temporary: true, Status: "active", Host: "codex", Ref: "task", Generation: "auto", Steps: []launcher.Step{{ID: "2.1"}}}
	active := launcher.Project{Root: registered, Status: "active", Host: "dsh", Generation: "g", Ref: "task"}
	rows := []launcher.Project{active, chat}
	l.publish(rows, registered, nil)
	w.launcherAction("select", temporary)
	w.launcherAction("graph", "")
	if s := l.state.GetUntracked(); s.Page != "graph" || s.Current().Ref != "task" {
		t.Fatal(s)
	}
	w.launcherAction("open", temporary)
	w.launcherAction("remove", temporary)
	if s := l.state.GetUntracked(); s.Current().Root != temporary || len(s.Projects) != 2 || slices.Contains(w.grants, temporary) || !slices.Equal(l.prefs.Roots, []string{registered}) {
		t.Fatal(s)
	}
	w.launcherAction("scope", "")
	if s := l.state.GetUntracked(); !s.RegisteredOnly || len(s.Projects) != 1 || s.Current().Root != registered {
		t.Fatal(s)
	}
	if !l.requested.registeredOnly {
		t.Fatal("scope did not unsubscribe automatic readers")
	}
	raw, _ := w.cx.Storage().GetItem(launcherKey)
	var saved launcherPrefs
	if strings.Contains(string(raw), temporary) || json.Unmarshal([]byte(raw), &saved) != nil || !saved.RegisteredOnly {
		t.Fatal("temporary selection leaked into preferences", string(raw))
	}
	w.launcherAction("scope", "")
	l.setPage("graph")
	l.publish([]launcher.Project{chat}, registered, nil)
	if s := l.state.GetUntracked(); s.Page != "list" || len(s.Projects) != 1 || s.Current().Root != temporary {
		t.Fatal(s)
	}
	l.publish(nil, registered, nil)
	if s := l.state.GetUntracked(); len(s.Projects) != 0 || s.Current().Root != "" || len(l.prefs.Roots) != 1 {
		t.Fatal(s)
	}
	// In-app work must also show up while no external record is available.
	r := &output{State: "waiting", Generation: "g", Question: &runner.Question{Kind: "input"}, Steps: []runner.Result{{Host: "codex"}}}
	l.publish(nil, registered, r)
	if s := l.state.GetUntracked(); s.Waiting != "待输入" || s.Current().Status != "waiting" || s.Current().Root != registered {
		t.Fatal(s)
	}
	r.State = "done"
	l.publish([]launcher.Project{{Root: registered, Status: "managed", Generation: "g"}}, registered, r)
	if s := l.state.GetUntracked(); s.Waiting != "" || len(s.Projects) != 0 {
		t.Fatal(s)
	}
}

func TestRemovedShortcutWithPendingJob(t *testing.T) {
	root := t.TempDir()
	r := &output{State: "waiting", Generation: "g", Steps: []runner.Result{{Host: "dsh"}}}
	prefs := launcherPrefs{}
	projects := prefs.visibleProjects(nil, root, r)
	if len(projects) != 1 || !projects[0].Temporary || projects[0].Status != "waiting" || projects[0].Host != "dsh" {
		t.Fatal(projects)
	}
	external := []launcher.Project{{Root: root, Temporary: true, Host: "codex", Status: "chat"}}
	projects = prefs.visibleProjects(external, root, r)
	if len(projects) != 1 || projects[0].Status != "waiting" || projects[0].Host != "both" {
		t.Fatal(projects)
	}
	prefs.RegisteredOnly = true
	if len(prefs.visibleProjects(external, root, r)) != 0 {
		t.Fatal("registered scope ignored")
	}
}
