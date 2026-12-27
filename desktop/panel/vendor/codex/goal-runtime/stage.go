package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// The child owns its temporary checkout and shares the parent's lock. If the
// coordinator dies while the CLI is running, this child can still clean up.
// The parent waits for cleanup before publishing anything in the live checkout.
func stageTask(s doc) (doc, []byte) {
	cmd := exec.Command(must(os.Executable()), "_stage")
	cmd.Dir = root
	cmd.ExtraFiles = []*os.File{lock}
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Each nested CLI call has its own deadline. Killing the stage worker on
	// the same deadline would cancel its deferred worktree removal.
	raw, err := cmd.Output()
	if err != nil {
		panic(fmt.Errorf("isolated operation: %w %.400s", err, stderr.String()))
	}
	reply := decode(raw)
	for _, field := range []string{"taskRef", "phase", "beforeDigest"} {
		require(reply[field] == s[field], "isolated operation mismatch")
	}
	result, ok := reply["result"].(doc)
	require(ok, "missing isolated result")
	return result, must(base64.StdEncoding.DecodeString(str(reply["metadata"])))
}

// _stage accepts no directory, executable or arbitrary command arguments.
// Read only this thread's in-flight receipt, after checking inherited fd 3.
func stageMain() {
	defer func() {
		if failure := recover(); failure != nil {
			fmt.Fprintln(os.Stderr, failure)
			os.Exit(1)
		}
	}()
	require(len(os.Args) == 2, "unexpected stage arguments")
	prepareStage()
	defer lock.Close()
	s := decode(read(receipt(thread)))
	pinned, ok := s["pin"].(doc)
	require(ok && equal(s["version"], 1) && s["contextKey"] == key && pinned["root"] == root &&
		pinned["binary"] == must(filepath.EvalSymlinks(sr)), "foreign stage receipt")
	ref, phase := str(s["taskRef"]), str(s["phase"])
	validateRef(ref)
	require(phase == "finishing" || phase == "archiving", "expected an in-flight operation")
	denyCustomHooks()
	reply := doc{"taskRef": ref, "phase": phase, "beforeDigest": s["beforeDigest"]}
	isolatedTask(ref, func(work string) {
		workRoot := must(os.OpenRoot(work))
		defer workRoot.Close()
		metadata := func(path string) []byte {
			return must(workRoot.ReadFile(filepath.Join(path, "task.json")))
		}
		require(sha(metadata(ref)) == s["beforeDigest"], "source changed while copying")
		if phase == "finishing" {
			reply["result"] = taskAt(work, 0, "finish", ref)
			reply["metadata"] = metadata(ref)
			return
		}
		result := taskAt(work, 0, "archive", ref, "--no-commit")
		dest := str(result["archivedRef"])
		validateDestination(ref, dest)
		require(!exists(filepath.Join(work, ref)), "isolated archive left active task")
		reply["result"] = result
		reply["metadata"] = metadata(dest)
	})
	// The parent's stdout pipe may have vanished. At this point the private
	// checkout and its Git registration have already been removed.
	check(json.NewEncoder(os.Stdout).Encode(reply))
}

func isolatedTask(ref string, action func(string)) {
	temp := must(os.MkdirTemp("", "specrune-goal-"))
	defer func() { check(os.RemoveAll(temp)) }()
	work := filepath.Join(must(filepath.EvalSymlinks(temp)), "work")
	// --no-checkout avoids checkout filters and keeps the operation independent
	// of project size. Never use the live task as the CLI's mutation target.
	git("worktree", "add", "--quiet", "--detach", "--no-checkout", work, "HEAD")
	defer git("worktree", "remove", "--force", work)
	copyFile := func(path string) {
		raw := read(path)
		dst := filepath.Join(work, must(filepath.Rel(root, path)))
		check(os.MkdirAll(filepath.Dir(dst), 0700))
		check(os.WriteFile(dst, raw, 0600))
	}
	copyFile(filepath.Join(spec, "workflow.md"))
	copyFile(sessionPointer())
	for _, path := range []string{safe(filepath.Join(spec, "config.yaml")), taskCache(ref)} {
		if exists(path) {
			copyFile(path)
		}
	}
	walkTask(filepath.Join(root, ref), copyFile)
	action(work)
}
