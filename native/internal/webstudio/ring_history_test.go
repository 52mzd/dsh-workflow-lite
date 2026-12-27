//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

func TestRingHistorySurvivesProjectSwitch(t *testing.T) {
	ws, entry := bindingProject(t)
	other, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	screen := clientHarness(t)
	w := screen.window
	defer w.Close()
	host := &capture{result: []byte(`{"steps":[{"id":"2.1"}],"canvas":{}}`)}
	w.host = host
	recent := func(roots ...string) {
		t.Helper()
		data, _ := json.Marshal(roots)
		if err := w.cx.Storage().SetItem(recentKey, string(data)); err != nil {
			t.Fatal(err)
		}
	}
	selectProject := func(root string) {
		t.Helper()
		var done bool
		w.selectProject(projects.New(w.data), root, func(_ any, err error) {
			done = true
			if err != nil {
				t.Error(err)
			}
		})
		screen.WaitUntil(3*time.Second, func() bool { return done })
	}
	query := func(raw string, want bool) []byte {
		t.Helper()
		var done bool
		var result any
		var failure error
		w.readRing([]byte(raw), func(v any, err error) { result, failure, done = v, err, true })
		screen.WaitUntil(3*time.Second, func() bool { return done })
		if (failure == nil) != want || !want && result != nil {
			t.Fatalf("read %s after switch: result=%v error=%v", raw, result, failure)
		}
		data, _ := json.Marshal(result)
		return data
	}
	firstID := func(req string) string {
		t.Helper()
		var rows []struct{ ID string }
		if json.Unmarshal(query(req, true), &rows) != nil || len(rows) == 0 || rows[0].ID == "" {
			t.Fatal("no issued ID for", req)
		}
		return rows[0].ID
	}
	recent(ws.path, other.path)
	selectProject(ws.path)
	root := firstID(`{"route":"roots"}`)
	id := firstID(fmt.Sprintf(`{"route":"list","root":%q}`, root))
	task := fmt.Sprintf(`{"route":"task","id":%q}`, id)
	query(task, true)
	selectProject(other.path)
	selectProject(ws.path)
	// The scene asks for live activity first, then revalidates the selected
	// historical task directly. It does not request a fresh directory list.
	query(`{"route":"live"}`, true)
	host.last = upstream.Request{}
	var snapshot struct {
		ID    string
		Live  bool
		Steps []struct{ ID string }
	}
	if json.Unmarshal(query(task, true), &snapshot) != nil || snapshot.ID != id || snapshot.Live ||
		len(snapshot.Steps) != 1 || snapshot.Steps[0].ID != "2.1" || host.last.Root != ws.path {
		t.Fatalf("selected history was lost or not refreshed: %+v", snapshot)
	}
	recent(other.path)
	selectProject(other.path)
	query(task, false)
	recent(other.path, ws.path)
	selectProject(ws.path)
	// A revoked ID cannot bypass a new inventory after permission returns.
	query(task, false)
	root = firstID(`{"route":"roots"}`)
	if got := firstID(fmt.Sprintf(`{"route":"list","root":%q}`, root)); got != id {
		t.Fatal("inventory changed the same task's identity")
	}
	query(task, true)
	selectProject(other.path)
	dir := filepath.Join(ws.path, entry.Ref)
	if err := os.Rename(dir, filepath.Join(ws.path, "old")); err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(dir, "task.json"), bindingTask)
	selectProject(ws.path)
	query(task, false)
}
