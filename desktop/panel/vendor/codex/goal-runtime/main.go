// Command specrune-goal coordinates one Codex request. It is a plugin helper,
// independent of the SpecRune CLI and its private packages.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

type doc = map[string]any

var (
	root, spec, tasks, runtimeDir, stateDir string
	thread, key, sr                         string
	lock                                    *os.File
	version                                 = "dev"
	threadID                                = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,160}$`)
)

// Failures unwind through transition (persist uncertainty) and request
// (return an error receipt). No write is automatically retried.
func check(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool, message string) {
	if !ok {
		panic(errors.New(message))
	}
}
func must[T any](value T, err error) T { check(err); return value }
func str(value any) string             { s, _ := value.(string); return s }
func sha(data []byte) string           { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func equal(a, b any) bool {
	return bytes.Equal(must(json.Marshal(a)), must(json.Marshal(b)))
}
func empty(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case bool:
		return !v
	case []any:
		return len(v) == 0
	case doc:
		return len(v) == 0
	}
	return false
}

// encoding/json silently takes the last duplicate key. Receipts and task
// references must be unambiguous, including keys in nested tracker objects.
func readValue(dec *json.Decoder, depth int) any {
	require(depth <= 128, "JSON nesting too deep")
	token := must(dec.Token())
	switch token {
	case json.Delim('{'):
		obj := doc{}
		for dec.More() {
			name := must(dec.Token()).(string)
			_, present := obj[name]
			require(!present, "duplicate JSON keys")
			obj[name] = readValue(dec, depth+1)
		}
		require(must(dec.Token()) == json.Delim('}'), "unterminated object")
		return obj
	case json.Delim('['):
		values := []any{}
		for dec.More() {
			values = append(values, readValue(dec, depth+1))
		}
		require(must(dec.Token()) == json.Delim(']'), "unterminated array")
		return values
	}
	return token
}
func decode(raw []byte) doc {
	require(utf8.Valid(raw), "invalid JSON encoding")
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	data, ok := readValue(dec, 0).(doc)
	require(ok, "expected JSON object")
	_, err := dec.Token()
	require(err == io.EOF, "trailing JSON data")
	return data
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false
	}
	check(err)
	return true
}

func safe(path string) string {
	relative := must(filepath.Rel(root, path))
	require(filepath.IsLocal(relative) && filepath.Clean(path) == path, "invalid relative path")
	current := root
	for part := range strings.SplitSeq(relative, string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		stat, err := os.Lstat(current)
		if os.IsNotExist(err) {
			break
		}
		check(err)
		require(stat.Mode()&os.ModeSymlink == 0, "unsafe path: "+part)
	}
	return path
}

func read(path string) []byte {
	info, err := os.Lstat(safe(path))
	require(err == nil && info.Mode().IsRegular(), "missing file: "+filepath.Base(path))
	file := must(os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0))
	defer file.Close()
	require(os.SameFile(info, must(file.Stat())), "file replaced during read")
	return must(io.ReadAll(file))
}

func run(cwd string, expected int, name string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = cwd
	cmd.WaitDelay = 2 * time.Second
	// A live child must keep the flock after the parent dies. Closing the
	// final reference releases it; explicitly unlocking would race the child.
	if lock != nil {
		cmd.ExtraFiles = []*os.File{lock}
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	check(ctx.Err())
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			check(err)
		}
	}
	if cmd.ProcessState.ExitCode() != expected {
		panic(fmt.Errorf("%s %s exited %d %.400s", filepath.Base(name), args[0], cmd.ProcessState.ExitCode(), strings.TrimSpace(stderr.String())))
	}
	return out
}
func git(args ...string) string {
	return strings.TrimRight(string(run(root, 0, "git", append([]string{"--literal-pathspecs"}, args...)...)), "\n")
}
func taskAt(cwd string, expected int, args ...string) doc {
	argv := append([]string{"task"}, args...)
	return decode(run(cwd, expected, sr, append(argv, "--json")...))
}
func branch() string           { return git("symbolic-ref", "--quiet", "--short", "HEAD") }
func receipt(id string) string { return filepath.Join(stateDir, sha([]byte(id))+".json") }
func save(s doc) {
	require(os.SameFile(must(lock.Stat()), must(os.Stat(safe(stateDir)))), "guard directory replaced")
	target := safe(receipt(thread))
	file := must(os.CreateTemp(stateDir, ".state-*"))
	defer os.Remove(file.Name())
	defer file.Close()
	check(json.NewEncoder(file).Encode(s))
	check(file.Sync())
	check(file.Close())
	check(os.Rename(file.Name(), target))
	check(lock.Sync())
}

func prepare(action string) {
	root = must(filepath.EvalSymlinks(must(os.Getwd())))
	spec = filepath.Join(root, ".specrune")
	tasks = filepath.Join(spec, "tasks")
	runtimeDir = filepath.Join(spec, ".runtime")
	stateDir = filepath.Join(runtimeDir, "codex-goal")
	thread = os.Getenv("CODEX_THREAD_ID")
	key = "codex_" + thread
	require(threadID.MatchString(thread), "missing or invalid CODEX_THREAD_ID")
	sr = os.Getenv("SPECRUNE_BIN")
	if sr == "" {
		sr = must(exec.LookPath("specrune"))
	}
	info, err := os.Stat(sr)
	require(filepath.IsAbs(sr) && err == nil && info.Mode().IsRegular() && info.Mode()&0111 != 0,
		"need a trusted absolute SpecRune executable")
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "SPECRUNE_CONTEXT_ID", "SPECRUNE_REPO"} {
		require(os.Getenv(name) == "", "unexpected override: "+name)
	}
	require(!exists(filepath.Join(root, ".specrune-disabled")), "SpecRune disabled")
	require(len(bytes.TrimSpace(read(filepath.Join(spec, "workflow.md")))) > 0, "empty workflow")
	require(must(filepath.EvalSymlinks(git("rev-parse", "--show-toplevel"))) == root, "run from Git worktree root")
	safe(sessionPointer())
	safe(stateDir)
	run(root, 0, "git", "check-ignore", "-q", "--", must(filepath.Rel(root, receipt(thread))))
	if action == "pin" {
		check(os.MkdirAll(stateDir, 0700))
	}
	require(exists(stateDir), "no guard state in this worktree")
	if action == "stage" {
		lock = os.NewFile(3, "inherited goal lock")
		require(lock != nil && os.SameFile(must(lock.Stat()), must(os.Stat(safe(stateDir)))), "expected inherited worktree lock")
		check(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
	} else {
		lock = must(os.OpenFile(safe(stateDir), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0))
		waitLock(lock, 90*time.Second)
	}
	require(os.SameFile(must(lock.Stat()), must(os.Stat(safe(stateDir)))), "guard directory replaced while waiting")
}

func prepareStage() { prepare("stage") }

// Never remove the lock or supersede an owner when a subprocess is stuck.
func waitLock(file *os.File, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			check(err)
			return
		}
		require(time.Now().Before(deadline), "worktree busy: timed out waiting for Goal lock")
		time.Sleep(25 * time.Millisecond)
	}
}

func request(args []string) (output doc) {
	defer func() {
		if lock != nil {
			lock.Close()
			lock = nil
		}
		if err := recover(); err != nil {
			output = doc{"ok": false, "reason": fmt.Sprint(err)}
			if stateDir != "" {
				output["receipt"] = receipt(thread)
			}
		}
	}()
	require(len(args) == 1 || len(args) == 3 && args[1] == "--ref" && args[2] != "", "expected ACTION [--ref FULL_TASK_REF]")
	action := args[0]
	switch action {
	case "pin", "status", "release", "finish", "archive", "recover":
	default:
		panic(errors.New("unknown guard action"))
	}
	ref := ""
	if len(args) == 3 {
		ref = args[2]
	}
	prepare(action)
	state := execute(action, ref)
	output = doc{"ok": true}
	for _, k := range []string{"phase", "taskRef", "completedAt", "archivedRef", "commit"} {
		if value, ok := state[k]; ok {
			output[k] = value
		}
	}
	return output
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "_stage" {
		stageMain()
		return
	}
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "hook":
			runHook(os.Stdin, os.Stdout)
			return
		case "--version":
			fmt.Println("specrune-goal", version)
			return
		case "--help", "-h":
			fmt.Println("specrune-goal pin|status|finish|archive|recover|release --ref FULL_TASK_REF | hook")
			return
		}
	}
	output := request(os.Args[1:])
	if json.NewEncoder(os.Stdout).Encode(output) != nil || output["ok"] != true {
		os.Exit(1)
	}
}
