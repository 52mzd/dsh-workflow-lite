//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestProjectCommandsKeepShortcutsSeparateFromOpenedWorkspaces(t *testing.T) {
	previous, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	group, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(group, "app")
	spec := filepath.Join(project, ".specrune")
	if err := os.MkdirAll(spec, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spec, "workflow.md"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	w := &Window{data: t.TempDir(), ws: previous}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		return core.Text{}
	}, nsgotest.Storage(map[string]string{"studio.root": previous.path}))
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory {
		return []core.Directory{{Path: group}}
	}
	call := func(cmd, root string, succeeds bool) any {
		t.Helper()
		data, err := json.Marshal(map[string]string{"root": root})
		if err != nil {
			t.Fatal(err)
		}
		var result any
		var done bool
		app.Post(func() {
			w.handle(web.Request{Cmd: cmd, Args: data}, func(v any, problem error) {
				result, err, done = v, problem, true
			})
		})
		app.WaitUntil(3*time.Second, func() bool { return done })
		if succeeds != (err == nil) {
			t.Fatal(cmd, root, result, err)
		}
		return result
	}
	if w.lastProject() != previous.path {
		t.Fatal("legacy project missing")
	}
	call("open_project", "", false)
	call("refresh_project_folder", group, false)
	row := call("add_project_folder", previous.path, true).(projects.Folder)
	if row.Root != group || !slices.Equal(row.Projects, []string{project}) {
		t.Fatal("scan did not use native picker", row)
	}
	// Renderer arguments must not turn an indexed metadata lookup into a path grant.
	times := call("project_times", group, true).(map[string]projects.DirectoryTimes)
	if len(times) != 2 || times[project].Modified == 0 || times[previous.path].Modified == 0 {
		t.Fatal("expected times for only the recent and scanned projects", times)
	}
	call("open_project", group, false)
	if w.ws != previous || !slices.Equal(call("recent_projects", "", true).([]string), []string{previous.path}) {
		t.Fatal("scanning authorized unopened paths")
	}
	w.launching = true
	call("open_project", project, false)
	w.launching = false
	if path := call("open_project", project, true); path != project || w.ws.path != project {
		t.Fatal("member not selected", path)
	}
	current := w.ws
	call("open_project", project, true)
	if w.ws != current {
		t.Fatal("reselecting the same workspace discarded its live follow context")
	}
	call("remove_project_folder", group, true)
	if w.ws.path != project || len(call("project_folders", "", true).([]projects.Folder)) != 0 {
		t.Fatal("removing a group closed the project")
	}
	call("open_project", previous.path, true)
	call("open_project", project, true)
	if w.lastProject() != project || !slices.Equal(w.recentProjects(), []string{project, previous.path}) {
		t.Fatal(w.recentProjects())
	}
	if path := call("choose_project", project, true); path != group {
		t.Fatal("workspace selection did not use native picker", path)
	}
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return nil }
	if path := call("choose_project", "", true); path != nil || w.ws.path != group || w.openingProject {
		t.Fatal("picker cancellation changed the workspace or kept it locked", path)
	}
}
