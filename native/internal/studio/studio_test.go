package studio

import (
	"errors"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

type testStore struct {
	data string
	full bool
}

func (s *testStore) GetItem(key string) (string, bool) {
	return s.data, key == libraryKey && s.data != ""
}
func (s *testStore) Err() error { return nil }
func (s *testStore) SetItem(key, value string) error {
	if s.full {
		return &core.StorageFullError{}
	}
	if key != libraryKey {
		return errors.New("unexpected storage key")
	}
	s.data = value
	return nil
}

func editorScreen(t *testing.T) (*app, *nsgotest.App, *testStore) {
	t.Helper()
	store := new(testStore)
	lib, err := loadLibrary(store)
	if err != nil {
		t.Fatal(err)
	}
	var a *app
	screen := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto, System: ui.SystemAuto})
		a = newApp(cx, store, lib)
		a.initRuns()
		return a.window()
	}, nsgotest.Size(1320, 820), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	return a, screen, store
}

func TestEditorLifecycle(t *testing.T) {
	a, ui, store := editorScreen(t)
	original := a.lib.Current
	if ui.Exists("text:暂无匹配的工作流") {
		t.Fatal("empty-state visible with a result")
	}
	ui.Type("search", "找不到")
	ui.Find("text:暂无匹配的工作流")
	ui.Clear("search")
	ui.Press("new")
	ui.Type("name", "需求核对")
	ui.Press("commit-name")
	if a.lib.doc().Name != "需求核对" || ui.Enabled("run") {
		t.Fatal("expected empty document")
	}
	id := a.lib.Current
	ui.Press("preset-step")
	ui.Clear("node-name")
	ui.Type("node-name", "核对范围")
	ui.Type("node-prompt", "列出涉及的文件。")
	ui.Press("pause")
	if n := a.lib.doc().Nodes[0]; n.Name != "核对范围" || n.Prompt != "列出涉及的文件。" || !n.Pause {
		t.Fatal("inspector edit lost", n)
	}
	ui.Press("undo")
	if a.lib.doc().Nodes[0].Pause {
		t.Fatal("undo")
	}
	ui.Press("redo")
	ui.Press("add")
	ui.Press("quick-report")
	if len(a.lib.doc().Nodes) != 2 {
		t.Fatal("quick insert")
	}
	ui.Press("workflow-" + original)
	if a.lib.Current != original || ui.Enabled("undo") {
		t.Fatal("shared history")
	}
	ui.Press("workflow-" + id)
	ui.Press("undo")
	if len(a.lib.doc().Nodes) != 1 {
		t.Fatal("lost undo after switching documents")
	}
	ui.WaitUntil(3*time.Second, func() bool { return !a.dirty.Get() })
	reopened, err := loadLibrary(store)
	if err != nil || reopened.Current != id || len(reopened.doc().Nodes) != 1 || !reopened.doc().Nodes[0].Pause {
		t.Fatal("autosave", err, reopened)
	}
}

func TestLibraryRejectionAndRecovery(t *testing.T) {
	a, ui, store := editorScreen(t)
	original := a.lib.Current
	store.full = true
	ui.Press("new")
	ui.Type("name", "较大的工作流")
	ui.Press("commit-name")
	if len(ui.Alerts()) == 0 || a.lib.Current != original || len(a.lib.Documents) != 1 || store.data != "" {
		t.Fatal("insertion wasn't atomic")
	}
	ui.Answer(0)
	store.full = false
	ui.Press("commit-name")
	if a.lib.doc().Name != "较大的工作流" {
		t.Fatal("retry lost title")
	}
	for _, invalid := range []string{"broken", `{"Version":2}`, `{"Version":1,"Documents":[{"id":"a","nodes":[],"edges":[{"from":"missing","to":"target"}]}]}`} {
		s := &testStore{data: invalid}
		if _, err := loadLibrary(s); err == nil || s.data != invalid {
			t.Fatal("corrupt store was accepted or overwritten")
		}
	}
}

func TestDeleteLastAndRecreate(t *testing.T) {
	a, screen, store := editorScreen(t)
	screen.Press("document-menu")
	screen.Press("text:删除工作流")
	screen.Answer(1)
	screen.Find("text:还没有工作流")
	if a.lib.doc() != nil || screen.Enabled("run") {
		t.Fatal("removed document still active")
	}
	l, err := loadLibrary(store)
	if err != nil || len(l.Documents) != 0 {
		t.Fatal("deleting the example restored it", err)
	}
	screen.Press("new")
	screen.Press("commit-name")
	if a.lib.doc() == nil || a.lib.doc().Name == "" || a.current.history.CanUndo() {
		t.Fatal("new doc invalid")
	}
}

func TestCompactEditing(t *testing.T) {
	a, ui, _ := editorScreen(t)
	ui.Resize(390, 844)
	ui.Press("add")
	ui.Press("preset-input")
	ui.Clear("node-name")
	ui.Type("node-name", "检查什么？")
	ui.Press("dismiss-panel")
	if a.modal.Get() != "" || a.lib.doc().Node(a.selected.Get()).Name != "检查什么？" {
		t.Fatal("sheet edit lost")
	}
	ui.Press("browse")
	ui.Press("history")
	if a.page.Get() != "runs" || a.modal.Get() != "" {
		t.Fatal("compact navigation failed")
	}
}

func TestRenameUndoAvoidsDuplicate(t *testing.T) {
	a, _, _ := editorScreen(t)
	oldName, original := a.lib.doc().Name, a.lib.Current
	a.rename("改名后")
	a.insert(workflow.New(oldName))
	a.open(original)
	a.restore(false)
	if a.lib.doc().Name != oldName+" 2" {
		t.Fatal(a.lib.doc().Name)
	}
}

func TestAppendConnectedStep(t *testing.T) {
	a, screen, _ := editorScreen(t)
	screen.Press("new")
	screen.Press("commit-name")
	screen.Press("preset-scan")
	first := a.selected.Get()
	screen.Press("add-next")
	screen.Press("next-report")
	second := a.selected.Get()
	d := a.lib.doc()
	if len(d.Nodes) != 2 || len(d.Edges) != 1 || d.Edges[0] != (workflow.Edge{From: first, To: second}) || d.Node(second).X <= d.Node(first).X {
		t.Fatal("step wasn't appended", d)
	}
	if _, err := d.Plan(); err != nil {
		t.Fatal(err)
	}
	screen.Press("undo")
	if len(d.Nodes) != 1 || len(d.Edges) != 0 {
		t.Fatal("one undo should clear both node and edge")
	}
}

func TestInspectorExcludesCycles(t *testing.T) {
	a, ui, _ := editorScreen(t)
	d := a.lib.doc()
	ui.Press("node-" + d.Nodes[3].ID)
	if ui.Exists("id:connect") {
		t.Fatal("terminal join should not route back to its ancestors")
	}
	ui.Press("node-" + d.Nodes[1].ID)
	ui.Press("connect")
	ui.Press("link-" + d.Nodes[2].ID)
	if len(d.Edges) != 5 {
		t.Fatal("expected link between independent branches")
	}
	ui.Press("remove-edge-" + d.Nodes[2].ID)
	if len(d.Edges) != 4 {
		t.Fatal("disconnect didn't remove the chosen wire")
	}
}
