//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func workspace(t *testing.T, host, id string) Query {
	t.Helper()
	t.Setenv("DSH_HOME", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	root := canonical(t.TempDir())
	ref := ".specrune/tasks/12-20-canvas"
	return Query{Host: host, Session: id, Root: root, Dir: filepath.Join(root, ref), Ref: ref}
}

func appendBytes(t *testing.T, name string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func codexCall(ms int64, cmd string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":%q}}`+"\n", time.UnixMilli(ms).UTC().Format(time.RFC3339Nano), fmt.Sprintf(`{"cmd":%q}`, cmd))
}

func TestCodexIncrementalTaskSwitch(t *testing.T) {
	q := workspace(t, "codex", "demo")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/rollout-2026-12-20T01-02-03-demo.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"demo","cwd":%q}}`+"\n", q.Root)
	appendBytes(t, file, []byte(header+
		codexCall(1000, "specrune task create 'first' --slug canvas")+
		codexCall(1500, "specrune context --mode phase --step 1.1")+
		codexCall(2000, "specrune task start .specrune/tasks/12-20-canvas")+
		`{"type":"response_item","payload":{"type":"message","content":"specrune context --mode phase --step 3.3"}}`+"\n"+
		`{"type":"response_item","payload":{"type":"function_call_output","output":"specrune context --mode phase --step 3.3"}}`+"\n"))
	q.Bound = 2000
	r := New()
	out := r.Read(q)
	if out.Updated != 2000 || len(out.Events) != 3 || out.Events[1].At != 1500 {
		t.Fatalf("initial %#v", out)
	}
	part := codexCall(3000, "specrune context --mode phase --step 2.1")
	appendBytes(t, file, []byte(part[:40]))
	if out = r.Read(q); len(out.Events) != 3 {
		t.Fatalf("partial line %#v", out)
	}
	appendBytes(t, file, []byte(part[40:]+
		codexCall(4000, "specrune task start 12-20-canvas-new")+
		codexCall(5000, "specrune context --mode phase --step 3.2")))
	for range 2 {
		if out = r.Read(q); len(out.Events) != 4 || out.Updated != 3000 {
			t.Fatalf("leak to first task %#v", out)
		}
	}
	q.Dir += "-new"
	q.Bound = 4000
	if out = r.Read(q); len(out.Events) != 2 || out.Updated != 5000 {
		t.Fatalf("rebind %#v", out)
	}
	q.Dir += "-other"
	if out = r.Read(q); len(out.Events) != 0 {
		t.Fatalf("unbound task %#v", out)
	}
	// An in-place rewrite can grow the file without changing its inode.
	rewrite := header + strings.Repeat("\n", 4096) + codexCall(5500, "specrune context --mode phase --step 2.4")
	if err := os.WriteFile(file, []byte(rewrite), 0600); err != nil {
		t.Fatal(err)
	}
	if out = r.Read(q); len(out.Events) != 1 || out.Updated != 5500 {
		t.Fatalf("rewritten file %#v", out)
	}
	// A rotated file with the same ID but a foreign workspace cannot inherit
	// the old cursor, even when it has exactly the expected file name.
	if err := os.Rename(file, file+".old"); err != nil {
		t.Fatal(err)
	}
	foreign := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"demo","cwd":%q}}`+"\n", canonical(t.TempDir()))
	appendBytes(t, file, []byte(foreign+codexCall(6000, "specrune context --mode phase --step 2.3")))
	if out = r.Read(q); len(out.Events) != 0 || out.Source != "" {
		t.Fatalf("foreign header %#v", out)
	}
}

func TestDSHFramedAppendAndSeed(t *testing.T) {
	q := workspace(t, "dsh", "session-test")
	if got := DSHProjectKey(`C:\项目\a 🌱`); got != "--C-~9879~76EE-a~0020~D83C~DF31--" {
		t.Fatal(got)
	}
	cwd := filepath.Join(q.Root, "subdir")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(os.Getenv("DSH_HOME"), "sessions", DSHProjectKey(cwd), q.Session, "session.v4.jsonl.zstd")
	w, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	writeFrame := func(line string) { appendBytes(t, file, w.EncodeAll([]byte(line+"\n"), nil)) }
	writeFrame(fmt.Sprintf(`{"type":"session","id":%q,"cwd":%q,"version":4,"isSeeded":true}`, q.Session, cwd))
	writeFrame(`{"type":"tool/call","time":30,"data":{"name":"exec","arguments":{"command":"git commit"}}}`)
	writeFrame(`{"type":"session/end-seed","time":40}`)
	writeFrame(`{"type":"tool/call","time":50,"data":{"name":"bash","arguments":"{\"command\":\"specrune context --mode phase --step 2.1\"}"}}`)
	r := New()
	out := r.Read(q)
	if len(out.Events) != 1 || out.Updated != 50 {
		t.Fatalf("initial %#v", out)
	}
	next := w.EncodeAll([]byte(`{"type":"tool/call","time":60,"data":{"name":"skill","arguments":{"name":"specrune-review"}}}`+"\n"), nil)
	appendBytes(t, file, next[:len(next)-4])
	if out = r.Read(q); len(out.Events) != 1 {
		t.Fatalf("torn frame %#v", out)
	}
	appendBytes(t, file, next[len(next)-4:])
	if out = r.Read(q); len(out.Events) != 2 || out.Events[1].Skill != "specrune-review" || out.Updated != 60 {
		t.Fatalf("append %#v", out)
	}
}

func TestDSHProjectionIdentity(t *testing.T) {
	q := workspace(t, "dsh", "")
	q.Created = 100
	file := filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite/projections", slug(q.Root, q.Ref)+".json")
	project := map[string]any{
		"task":     map[string]string{"repoRoot": q.Root, "taskRef": "12-20-canvas"},
		"document": map[string]any{"nodes": []int{}, "edges": []int{}},
		"cursor":   map[string]int64{"seq": 5, "time": 500},
		"steps":    []map[string]any{{"id": "2.1", "title": "实现", "via": "subagent", "at": 400}},
		"session":  "session-test", "currentStep": "2.1", "savedAt": "2026-12-20T00:00:00Z",
	}
	write := func() {
		b, err := json.Marshal(project)
		if err != nil {
			t.Fatal(err)
		}
		appendBytes(t, file, b)
	}
	write()
	r := New()
	out := r.Read(q)
	if out.Cursor != "2.1" || out.Updated != 500 || len(out.Steps) != 1 || out.Steps[0].Via != "subagent" {
		t.Fatalf("restore %#v", out)
	}
	q.Reused = true
	if out = r.Read(q); len(out.Steps) != 0 {
		t.Fatalf("reused %#v", out)
	}
	q.Reused = false
	q.Session = "session-other"
	if out = r.Read(q); len(out.Steps) != 0 {
		t.Fatalf("foreign session %#v", out)
	}
	q.Session = ""
	q.Dir = filepath.Join(q.Root, ".specrune/tasks/archive/2026-12/12-20-canvas")
	if out = r.Read(q); out.Cursor != "2.1" {
		t.Fatalf("archive alias %#v", out)
	}
	if err := os.MkdirAll(filepath.Join(q.Root, q.Ref), 0700); err != nil {
		t.Fatal(err)
	}
	if out = r.Read(q); len(out.Steps) != 0 {
		t.Fatalf("ambiguous alias %#v", out)
	}
	q.Dir = filepath.Join(q.Root, q.Ref)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	project["task"] = map[string]string{"repoRoot": canonical(t.TempDir()), "taskRef": q.Ref}
	write()
	if out = r.Read(q); len(out.Steps) != 0 {
		t.Fatalf("foreign root %#v", out)
	}
}

func TestCodeModeDirectCallsOnly(t *testing.T) {
	root := canonical(t.TempDir())
	code := `
	// await tools.exec_command({cmd:"git commit"})
	const description = "tools.exec_command({cmd:'git commit'})"
	if (false) { await tools.exec_command({cmd:"git commit"}) }
	const a = await tools.exec_command({cmd: "specrune context --mode phase --step 1.4"})
	text((await tools.exec_command({cmd:"specrune context --mode phase --step 2.1"})).output)
	await tools.apply_patch("*** Begin Patch\n*** Update File: src/main.go\n@@\n+x\n*** End Patch")
	await tools.exec_command({cmd:dynamic})
	`
	out := appendCall(nil, root, root, call{Name: "exec", Type: "custom_tool_call", Input: code}, 1000, 0)
	if len(out) != 3 || !strings.HasSuffix(out[0].Command, "1.4") || !strings.HasSuffix(out[1].Command, "2.1") || out[2].Path != "src/main.go" {
		t.Fatalf("calls %#v", out)
	}
}

func TestProjectionGenerationSurvivesArchiveButNotPathReuse(t *testing.T) {
	q := workspace(t, "dsh", "")
	if err := os.MkdirAll(q.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	// Fixture produced by src/sources/specrune/cache.ts's JSON.stringify
	// and createHash code (UTF-8 and '&' must remain unescaped).
	if got := slug("/项目 A&B", q.Ref, "12:345:123456789"); got != "dd5194d0676a0e04ff8fcda5ce3079061c23827339d2163ab410fdcb65cbb962" {
		t.Fatal(got)
	}
	gen, _ := generation(q, q.Ref)
	if gen == "" {
		t.Fatal("missing directory identity")
	}
	file := filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite/projections", slug(q.Root, q.Ref, gen)+".json")
	write := func(g string) {
		appendBytes(t, file, []byte(fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":%q},"generation":%q,"cursor":{"time":41,"seq":3},"document":{"nodes":[],"edges":[]},"steps":[{"id":"1.4","at":40}],"currentStep":"1.4"}`, q.Root, q.Ref, g)))
	}
	r := New()
	write("foreign:" + gen)
	if out := r.Read(q); len(out.Steps) != 0 {
		t.Fatalf("wrong generation %#v", out)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	write(gen)
	if out := r.Read(q); out.Cursor != "1.4" {
		t.Fatalf("new format %#v", out)
	}
	archived := filepath.Join(q.Root, ".specrune/tasks/archive/2026-12/12-20-canvas")
	if err := os.MkdirAll(filepath.Dir(archived), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(q.Dir, archived); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(q.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	q.Reused = true
	if out := r.Read(q); len(out.Steps) != 0 {
		t.Fatalf("new task borrowed prior steps %#v", out)
	}
	q.Dir = archived
	if out := r.Read(q); out.Cursor != "1.4" {
		t.Fatalf("archive lost progress %#v", out)
	}
}

func TestLegacyProjectionRequiresRealSignals(t *testing.T) {
	p := projection{CurrentStep: "2.4", Steps: []Step{
		{ID: "2.1", Title: "实施"},
		{ID: "2.2", At: 32},
		{ID: "2.3", Inferred: true},
		{ID: "2.4"},
		{ID: "3.1", Via: "main"},
	}}
	cursor := int64(40)
	p.Cursor.Time = &cursor
	out := p.evidence()
	if out.Cursor != "2.4" || len(out.Steps) != 5 || out.Steps[0].Via != "" {
		t.Fatalf("phase fallback became progress: %#v", out)
	}
	for _, s := range out.Steps[1:] {
		if s.Via != "main" {
			t.Fatalf("lost recorded step %#v", s)
		}
	}
}

func TestLegacyProjectionPredatingDirectory(t *testing.T) {
	q := workspace(t, "dsh", "")
	if err := os.MkdirAll(q.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(q.Dir)
	if err != nil {
		t.Fatal(err)
	}
	id, birth := DirectoryIdentity(f)
	f.Close()
	if id == "" {
		t.Fatal("no directory identity")
	}
	if birth == 0 {
		t.Skip("directory has no birth time")
	}
	file := filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite/projections", slug(q.Root, q.Ref)+".json")
	save := func(at int64) {
		iso := time.UnixMilli(at).UTC().Format(time.RFC3339Nano)
		body := fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":%q},"cursor":{"time":41,"seq":3},"document":{"nodes":[],"edges":[]},"steps":[{"id":"1.4","at":40}],"savedAt":%q}`, q.Root, q.Ref, iso)
		appendBytes(t, file, []byte(body))
	}
	r := New()
	save(birth - 1)
	if out := r.Read(q); len(out.Steps) > 0 {
		t.Fatalf("old projection %#v", out)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	save(birth)
	if out := r.Read(q); len(out.Steps) != 1 {
		t.Fatalf("current projection %#v", out)
	}
}

func TestRecreatedTaskRequiresFreshBinding(t *testing.T) {
	q := workspace(t, "codex", "reuse")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/rollout-2026-12-20T01-02-03-reuse.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"reuse","cwd":%q}}`+"\n", q.Root)
	appendBytes(t, file, []byte(header+
		codexCall(1000, "specrune task create old --slug canvas")+
		codexCall(9100, "specrune context --mode phase --step 3.3")+
		codexCall(9500, "specrune task create new --slug canvas")+
		codexCall(10600, "specrune context --mode phase --step 1.1")))
	q.Birth = 10400
	q.Bound = 1000
	r := New()
	if out := r.Read(q); len(out.Events) > 0 {
		t.Fatalf("stale binding %#v", out)
	}
	q.Reused = true
	q.Bound = 10000 // SpecRune writes timestamps rounded down to whole seconds.
	if out := r.Read(q); len(out.Events) != 2 || out.Events[0].At != 9500 || out.Events[1].At != 10600 {
		t.Fatalf("wrong generation %#v", out)
	}
	q.Birth = 11000
	q.Bound = 11000
	if out := r.Read(q); len(out.Events) > 0 {
		t.Fatalf("old phase leaked %#v", out)
	}
}
