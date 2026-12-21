package runner

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

var active sync.Map

func save(dir string, r Run) error {
	if err := writeRecord(dir, r); err != nil {
		return fmt.Errorf("无法保存运行记录，%w", err)
	}
	return nil
}

// Stage in the same directory. A concurrent reader sees a complete snapshot.
// Neither CLI paths, original prompts nor separate input fields are persisted.
func writeRecord(dir string, r Run) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(r)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, r.ID+".json"))
}

// History returns newest first. Only this process can own a resumable Job.
// An interrupted record is displayed as such without rewriting its file.
func History(dir string) ([]Run, error) {
	return listRecords(dir, "", false)
}

// WorkspaceHistory excludes transcripts and steps from the listing. Only a
// detail request for a run in this workspace should retain the client output.
func WorkspaceHistory(dir, workspace string) ([]Run, error) {
	if !filepath.IsAbs(workspace) {
		return nil, errors.New("请先选择项目。")
	}
	return listRecords(dir, workspace, false)
}

// SessionHistory returns only the metadata needed by the canvas session picker.
func SessionHistory(dir, workspace string) ([]Run, error) {
	if !filepath.IsAbs(workspace) {
		return nil, errors.New("请先选择项目。")
	}
	return listRecords(dir, workspace, true)
}

func listRecords(dir, workspace string, sessions bool) ([]Run, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var runs []Run
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasPrefix(name, "run-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		r, err := readRecord(root, name)
		if err != nil {
			return nil, err
		}
		if r.ID == "" || workspace != "" && r.Workspace != workspace {
			continue
		}
		if workspace == "" {
			r.Output = transcript(r.Steps)
		} else if sessions {
			for i := range r.Steps {
				r.Steps[i].Output = ""
				r.Steps[i].Activities = nil
			}
		} else {
			r.Steps = nil
		}
		runs = append(runs, r)
	}
	slices.SortFunc(runs, func(a, b Run) int { return cmp.Compare(b.Started, a.Started) })
	return runs, nil
}

func readRecord(root *os.Root, name string) (Run, error) {
	data, err := root.ReadFile(name)
	if err != nil {
		return Run{}, err
	}
	var r Run
	if json.Unmarshal(data, &r) != nil || r.ID+".json" != name || r.Index < 0 || r.Index >= len(r.Steps) {
		return Run{}, nil
	}
	if _, ok := active.Load(r.ID); !ok && r.Active() {
		r.Status = "interrupted"
		if r.Managed {
			r.Paused, r.PauseRequested, r.Returning = false, false, false
			r.Summary = "托管已中断，未自动重试。"
		}
		if r.Steps[r.Index].Status != "finished" {
			r.Steps[r.Index].Status = "interrupted"
		}
	}
	return r, nil
}

var recordID = regexp.MustCompile(`^run-[a-zA-Z0-9_-]{1,128}$`)

// WorkspaceRun never accepts a path from the caller. Use the same response for
// missing and unrelated records to avoid exposing activity in another project.
func WorkspaceRun(dir, workspace, id string) (Run, error) {
	missing := errors.New("当前项目没有这条运行记录。")
	if !filepath.IsAbs(workspace) || !recordID.MatchString(id) {
		return Run{}, missing
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Run{}, missing
	}
	defer root.Close()
	name := id + ".json"
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return Run{}, missing
	}
	r, err := readRecord(root, name)
	if err != nil || r.Workspace != workspace {
		return Run{}, missing
	}
	r.Output = transcript(r.Steps)
	return r, nil
}
