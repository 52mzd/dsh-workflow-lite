//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActivityCodexOperationLifetime(t *testing.T) {
	q := workspace(t, "codex", "thread")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/thread.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"thread","cwd":%q}}`+"\n", q.Root)
	now := time.Now()
	start := codexActivityLine(now, "task_started", "current")
	command := func(n int64, code int, text string) string {
		status := "completed"
		if code != 0 {
			status = "failed"
		}
		return resultItem(t, now.UnixMilli()+n, map[string]any{
			"type": "CommandExecution", "status": status, "exit_code": code, "cwd": "file://" + q.Root,
			"command": []string{"/bin/zsh", "-lc", text},
		})
	}
	want := Activity{Host: "codex", Session: q.Session, Cwd: q.Root, Updated: now.UnixMilli()}
	reader := NewActivityReader()
	poll := func(lines string) {
		t.Helper()
		appendBytes(t, file, []byte(lines))
		checkActivity(t, reader, now, want)
		checkActivity(t, NewActivityReader(), now, want)
	}
	quoted := resultItem(t, now.UnixMilli(), map[string]any{"type": "AgentMessage", "text": "CommandExecution specrune task finish"})
	other := strings.Replace(command(1, 0, "specrune task start wrong"), `"payload":{`, `"payload":{"turn_id":"older",`, 1)
	poll(header + start + quoted + other + command(0, 0, "echo 'specrune task start demo'"))
	want.SpecRune, want.SpecRuneAt, want.Updated = "查询任务", now.UnixMilli()+2, now.UnixMilli()+2
	poll(command(2, 0, "pwd; cd src && specrune task current | head -10"))
	want.Updated += 1
	poll(command(3, 0, "git status"))
	// A failed attempt is still an invocation. Its arguments must stay private.
	want.SpecRune, want.SpecRuneAt, want.Updated = "创建任务", now.UnixMilli()+5, now.UnixMilli()+5
	poll(command(5, 1, "specrune task create 'private title' --slug secret --no-start") + command(4, 0, "specrune task finish"))
	// Retain the committed operation until the receipt is complete.
	next := command(6, 0, "specrune context --mode default; specrune session record --help")
	poll(strings.TrimSuffix(next, "\n"))
	want.SpecRune, want.SpecRuneAt, want.Updated = "查阅命令帮助", now.UnixMilli()+6, now.UnixMilli()+6
	poll("\n")
	want.SpecRune, want.SpecRuneAt, want.Updated = "", 0, now.UnixMilli()+7
	poll(codexActivityLine(now.Add(7*time.Millisecond), "task_started", "new"))
	appendBytes(t, file, []byte(command(8, 0, "specrune task current")+codexActivityLine(now.Add(9*time.Millisecond), "turn_aborted", "new")))
	checkActivity(t, reader, now)
}

func TestActivityDSHOperationLifetime(t *testing.T) {
	q := workspace(t, "dsh", "session-live")
	file := filepath.Join(os.Getenv("DSH_HOME"), "sessions", DSHProjectKey(q.Root), q.Session, "session.v4.jsonl")
	header := fmt.Sprintf(`{"type":"session","id":"session-live","cwd":%q,"isSeeded":true}`+"\n", q.Root)
	now := time.Now()
	ms := now.UnixMilli()
	start := dshActivityLine(now, "turn/start", 1)
	call := dshRequest(ms, 1, "one", "specrune session record --title private") + "\n"
	reader := NewActivityReader()
	appendBytes(t, file, []byte(header+start+call+`{"type":"session/end-seed"}`+"\n"+start+strings.Replace(call, `"name":"bash"`, `"name":"read"`, 1)))
	want := Activity{Host: "dsh", Session: q.Session, Cwd: q.Root, Updated: ms}
	checkActivity(t, reader, now, want)
	appendBytes(t, file, []byte(call))
	want.SpecRune, want.SpecRuneAt = "记录会话", ms
	checkActivity(t, reader, now, want)
	appendBytes(t, file, []byte(fmt.Sprintf(`{"type":"tool/call","time":%d,"data":{"turn":1,"name":"exec","arguments":{"command":"specrune context --mode phase --step 2.1"}}}`+"\n", ms+1)))
	want.SpecRune, want.SpecRuneAt, want.Updated = "读取上下文", ms+1, ms+1
	checkActivity(t, reader, now, want)
	appendBytes(t, file, []byte(dshActivityLine(now, "turn/end", 1)+dshActivityLine(now, "turn/start", 2)+call))
	want.SpecRune, want.SpecRuneAt, want.Updated = "", 0, ms
	checkActivity(t, reader, now, want)
}

func TestActivityRecognizesDirectSpecRuneCallsOnly(t *testing.T) {
	for command, want := range map[string]string{
		"cd /path || exit 1\nspecrune context --mode default":                   "读取上下文",
		"cd \"$repo\" || exit 1\ngit status\nspecrune task current":             "查询任务",
		"cd /path || exit 0\nspecrune task current":                             "",
		"cd /path || specrune task start":                                       "",
		"specrune task create demo --no-start":                                  "创建任务",
		"specrune task --help | head":                                           "查阅命令帮助",
		"specrune task start hidden; specrune context --mode default":           "读取上下文",
		"/opt/local/bin/specrune session record --title 'specrune task finish'": "记录会话",
		"cat <<'EOF'\nspecrune task create fake\nEOF":                           "",
		"git commit -m 'specrune task finish'":                                  "",
		"echo example # specrune task current":                                  "",
		"if true; then specrune context; fi":                                    "",
		"true || specrune context":                                              "",
		"false && specrune context; true":                                       "",
		"echo $(specrune task finish)":                                          "",
		"python -c 'specrune task start'":                                       "",
		"exit 0; specrune task current":                                         "",
		"myspecrune task start":                                                 "",
		"specrune task create 'unclosed":                                        "",
	} {
		if got := shellOperation(command, true); got != want {
			t.Errorf("command %q: got %q, want %q", command, got, want)
		}
	}
	if got := shellOperation("false && specrune task start", false); got != "" {
		t.Fatal("short-circuited invocation", got)
	}
}
