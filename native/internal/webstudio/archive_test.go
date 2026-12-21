//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArchiveAndGuideInstalledSpecRune(t *testing.T) {
	if os.Getenv("WL_REAL_SPECRUNE") != "1" {
		t.Skip("requires a local SpecRune CLI")
	}
	for _, status := range []string{"in_progress", "completed", "canceled"} {
		t.Run(status, func(t *testing.T) {
			ws, _ := bindingProject(t)
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			write := func(path, data string) { bindingFile(t, filepath.Join(ws.path, ".specrune", path), data) }
			write("workflow.md", "# Read workflow")
			write("tasks/demo/task.json", `{"title":"Test archive","status":"`+status+`"}`)
			write("tasks/demo/prd.md", "# Read archived PRD")
			write(".runtime/sessions/codex_fixture.json", `{"current_task":".specrune/tasks/demo"}`)
			guide, err := ws.workflowGuide()
			if err != nil || guide != "# Read workflow" {
				t.Fatal(guide, err)
			}
			rows, err := ws.entries()
			if err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			entry := rows[0]
			warnings, err := ws.archive(t.Context(), entry)
			if err != nil {
				t.Fatal(warnings, err)
			}
			rows, err = ws.entries()
			if err != nil || len(rows) != 1 || !rows[0].Archived || rows[0].Generation != entry.Generation || rows[0].Active {
				t.Fatal(rows, err)
			}
			if (status == "canceled") != (rows[0].Status == "canceled") {
				t.Fatal(rows)
			}
			prd, err := os.ReadFile(filepath.Join(ws.path, rows[0].Ref, "prd.md"))
			if err != nil || string(prd) != "# Read archived PRD" {
				t.Fatal(string(prd), err)
			}
			if _, err := ws.archive(t.Context(), entry); !errors.Is(err, errTaskGone) {
				t.Fatal(err)
			}
		})
	}
}

func TestArchiveRejectsReplacedTasksAndRedirects(t *testing.T) {
	ws, row := bindingProject(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	stale := row
	stale.Generation += "."
	if _, err := ws.archive(t.Context(), stale); !errors.Is(err, errTaskGone) {
		t.Fatal(err)
	}
	stale = row
	stale.Ref = ".specrune/tasks/other"
	if _, err := ws.archive(t.Context(), stale); !errors.Is(err, errTaskGone) {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bindingFile(t, filepath.Join(dir, "guide.md"), "external")
	if err := os.Symlink(filepath.Join(dir, "guide.md"), filepath.Join(ws.path, ".specrune/workflow.md")); err != nil {
		t.Skip(err)
	}
	if _, err := ws.workflowGuide(); err == nil {
		t.Error("external guide opened")
	}
	if err := os.Symlink(dir, filepath.Join(ws.path, ".specrune/tasks/archive")); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.archive(t.Context(), row); err == nil || !strings.Contains(err.Error(), "链接") {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(ws.path, row.Ref, "task.json"))
	if err != nil || string(data) != bindingTask {
		t.Fatal("changed rejected task", err)
	}
}

func TestArchiveRequiresNativeConfirmationAndRechecksTask(t *testing.T) {
	ws, entry := bindingProject(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	c := clientHarness(t)
	w := c.window
	w.ws = ws
	args, _ := json.Marshal(map[string]string{"root": ws.path, "ref": entry.Ref, "generation": entry.Generation})
	path := filepath.Join(ws.path, entry.Ref, "task.json")
	for step := 0; step < 2; step++ {
		var replied, ok bool
		var failure error
		w.confirmArchive(args, func(result any, err error) { replied = true; ok, _ = result.(bool); failure = err })
		c.WaitUntil(3*time.Second, func() bool { return replied || len(c.Alerts()) > 0 })
		if replied || !w.launching || len(c.Alerts()) == 0 {
			t.Fatal(step, c.Alerts(), failure)
		}
		text := c.Alerts()[len(c.Alerts())-1].Message
		if !strings.Contains(text, ws.path) || !strings.Contains(text, entry.Title) || !strings.Contains(text, "不会自动提交") {
			t.Fatal(text)
		}
		if step == 1 {
			// Another client replaced the task while the prompt was on screen.
			if err := os.Rename(filepath.Dir(path), filepath.Dir(path)+"-moved"); err != nil {
				t.Fatal(err)
			}
			bindingFile(t, path, bindingTask)
		}
		c.Answer(step)
		c.WaitUntil(3*time.Second, func() bool { return replied })
		if !replied || ok || w.launching || step == 0 && failure != nil || step == 1 && !errors.Is(failure, errTaskGone) {
			t.Fatal(step, ok, failure, w.launching)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != bindingTask {
			t.Fatal(err, string(data))
		}
	}
}
