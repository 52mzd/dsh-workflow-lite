//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func mockSession(t *testing.T, rows string, visits ...visit) snapshot {
	t.Helper()
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	dir := filepath.Join(home, "sessions")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s","cwd":%q}}`+"\n", root)
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(header+rows), 0600); err != nil {
		t.Fatal(err)
	}
	return snapshot{card: card{Updated: 400}, root: root, task: "12-22-a", Visits: visits}
}

func mockVisit(token, step string, at int64) visit {
	return visit{Visit: Visit{Key: "codex_s", At: at, ID: step}, Token: token}
}

func turnMarker(kind, id string, at int64) string {
	return fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":%q,"turn_id":%q}}`+"\n", time.UnixMilli(at).UTC().Format(time.RFC3339Nano), kind, id)
}

func visibleMessage(turn, text string, at int64, user bool) string {
	kind, part := "AgentMessage", "Text"
	if user {
		kind, part = "UserMessage", "text"
	}
	return fmt.Sprintf(`{"type":"event_msg","payload":{"type":"item_completed","thread_id":"s","turn_id":%q,"completed_at_ms":%d,"item":{"type":%q,"phase":"commentary","content":[{"type":%q,"text":%q}]}}}`+"\n", turn, at, kind, part, text)
}

func requireDialogue(t *testing.T, s snapshot, token string, want ...string) {
	t.Helper()
	result := s.conversation(t.Context(), new(evidence.DialogueReader), token)
	var got []string
	for _, m := range result.Messages {
		got = append(got, m.Text)
	}
	if !slices.Equal(got, want) || (len(want) == 0) != (result.Note != "") {
		t.Errorf("visit %s got %q, note %q, want %q", token, got, result.Note, want)
	}
}

func TestRelayVisitsExplainReceiptOnlyClients(t *testing.T) {
	for host, name := range map[string]string{"pi": "Pi", "opencode": "OpenCode"} {
		v := mockVisit("visit", "2.1", 100)
		v.Host, v.Key = host, host+"_external"
		s := snapshot{Visits: []visit{v}}
		result := s.conversation(t.Context(), new(evidence.DialogueReader), "visit")
		if len(result.Messages) != 0 || !strings.Contains(result.Note, name) || !strings.Contains(result.Note, "原客户端") {
			t.Errorf("%s: %q", host, result.Note)
		}
	}
}

func TestConversationRequiresUniqueTurn(t *testing.T) {
	before := turnMarker("task_started", "one", 10)
	after := turnMarker("task_started", "two", 50) +
		visibleMessage("two", "unrelated", 60, false) + turnMarker("task_complete", "two", 80)
	t.Run("missing end", func(t *testing.T) {
		s := mockSession(t, before+after, mockVisit("step", "2.1", 20))
		requireDialogue(t, s, "step")
	})
	t.Run("touching turns", func(t *testing.T) {
		s := mockSession(t, before+turnMarker("task_complete", "one", 50)+after, mockVisit("step", "2.1", 50))
		requireDialogue(t, s, "step")
	})
	t.Run("wrong turn id", func(t *testing.T) {
		s := mockSession(t, before+visibleMessage("two", "foreign question", 15, true)+
			visibleMessage("two", "foreign reply", 22, false)+visibleMessage("one", "confirmed", 23, false)+
			turnMarker("task_complete", "one", 50), mockVisit("step", "1.4", 20))
		requireDialogue(t, s, "step", "confirmed")
	})
}

func switchCommand(at int64, command string) string {
	return fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"item_completed","thread_id":"s","turn_id":"one","completed_at_ms":%d,"item":{"type":"CommandExecution","status":"completed","exit_code":0,"command":["/bin/zsh","-lc",%q]}}}`+"\n",
		time.UnixMilli(at).UTC().Format(time.RFC3339Nano), at, command)
}

func TestConversationTaskSwitch(t *testing.T) {
	// Each graph contains only that task's visits. A cannot see B's start in
	// its own graph, and B has no graph evidence of A's earlier question.
	rows := turnMarker("task_started", "one", 10) +
		visibleMessage("one", "question for A", 15, true) +
		switchCommand(20, "specrune task create 'A' --slug a") +
		switchCommand(21, "echo 'specrune task start b'") +
		switchCommand(22, "specrune task create 'C' --slug c --no-start") +
		visibleMessage("one", "reply for A", 23, false) +
		switchCommand(30, "task=b; specrune task start \"$task\"") +
		visibleMessage("one", "reply for B", 31, false) +
		switchCommand(40, "specrune task start .specrune/tasks/12-22-a") +
		visibleMessage("one", "resumed A", 41, false) +
		turnMarker("task_complete", "one", 50)
	a := mockSession(t, rows, mockVisit("a1", "1.0", 20), mockVisit("a2", "1.4", 40))
	b := a
	b.task = "12-22-b"
	b.Visits = []visit{mockVisit("b", "1.4", 30)}
	requireDialogue(t, a, "a1", "question for A", "reply for A")
	requireDialogue(t, b, "b", "reply for B")
	requireDialogue(t, a, "a2", "resumed A")
}

func TestConversationSameTimeSwitch(t *testing.T) {
	rows := turnMarker("task_started", "one", 10) +
		switchCommand(20, "specrune task start a && specrune task start b") +
		visibleMessage("one", "ambiguous", 23, false) + turnMarker("task_complete", "one", 50)
	s := mockSession(t, rows, mockVisit("a", "1.4", 20))
	requireDialogue(t, s, "a")
}

func TestConversationLegacyRequests(t *testing.T) {
	// Only literal, top-level tool invocations can establish a switch.
	request := func(at int64, input string) string {
		return fmt.Sprintf(`{"type":"response_item","timestamp":%q,"payload":{"type":"custom_tool_call","name":"functions.exec","input":%q}}`+"\n", time.UnixMilli(at).UTC().Format(time.RFC3339Nano), input)
	}
	rows := turnMarker("task_started", "one", 10) +
		request(20, `text(await tools.exec_command({cmd:"specrune task start a"}))`) +
		request(21, `const example="specrune task start b"; if (false) await tools.exec_command({cmd:"specrune task start b"})`) +
		visibleMessage("one", "for a", 22, false) +
		request(30, `const result = await tools.exec_command({cmd:"specrune task start b"})`) +
		visibleMessage("one", "for b", 33, false) +
		turnMarker("task_complete", "one", 40)
	s := mockSession(t, rows, mockVisit("a", "1.4", 20))
	requireDialogue(t, s, "a", "for a")
	s.task = "12-22-b"
	s.Visits = []visit{mockVisit("b", "1.4", 30)}
	requireDialogue(t, s, "b", "for b")

	// A modern receipt replaces the speculative boundaries for this turn.
	rows = turnMarker("task_started", "one", 10) + request(15, `await tools.exec_command({cmd:"specrune task start b"})`) +
		visibleMessage("one", "start A", 17, true) + switchCommand(20, "specrune task start a") +
		visibleMessage("one", "for A", 22, false) + turnMarker("task_complete", "one", 40)
	requireDialogue(t, mockSession(t, rows, mockVisit("a", "1.4", 20)), "a", "start A", "for A")
}

func TestConversationLimits(t *testing.T) {
	rows := turnMarker("task_started", "one", 10) + switchCommand(20, "specrune task start b") +
		visibleMessage("one", "for b", 23, false) +
		visibleMessage("one", "later step", 25, false) + visibleMessage("one", "after archive", 29, false)
	s := mockSession(t, rows, mockVisit("write", "2.1", 22))
	requireDialogue(t, s, "write") // A document write doesn't transfer B's turn to A.
	s.task = "12-22-b"
	s.Visits = []visit{mockVisit("start", "1.4", 20), mockVisit("step", "2.1", 25)}
	s.end = map[string]int64{"codex_s": 27}
	requireDialogue(t, s, "start", "for b")
	requireDialogue(t, s, "step", "later step")
}

func TestConversationEarlierBoundTask(t *testing.T) {
	// Task A was already bound before the turn began, so only its phase
	// signal and reply appear before the first local task switch.
	rows := turnMarker("task_started", "one", 10) +
		visibleMessage("one", "continue A", 12, true) +
		switchCommand(15, "specrune context --mode phase --step 2.1") +
		visibleMessage("one", "for A", 17, false) +
		switchCommand(20, "specrune task start b") +
		visibleMessage("one", "for B", 23, false)
	s := mockSession(t, rows, mockVisit("a", "2.1", 15))
	requireDialogue(t, s, "a", "for A")
	s.task = "12-22-b"
	s.Visits = []visit{mockVisit("b", "1.4", 20)}
	requireDialogue(t, s, "b", "for B")
}
