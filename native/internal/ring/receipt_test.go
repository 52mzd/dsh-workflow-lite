//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type rejectReceiptChat struct{ t *testing.T }

func (r rejectReceiptChat) ReadVisitAt(context.Context, *evidence.LogVersion, string, string, string, int64, int64, bool) ([]evidence.Message, bool) {
	r.t.Error("attempted to read a conversation for a workflow receipt")
	return nil, false
}

func TestReceiptVisitHasHostButNoConversation(t *testing.T) {
	h := &mockHost{result: []byte(`{"steps":[{"id":"2.1"}],"owners":["pi_redacted","opencode_redacted","codex_redacted"],"visits":[{"id":"2.1","at":100},{"id":"2.1","at":200},{"id":"2.1","at":300}],"canvas":{}}`)}
	db, scope := fixture(t, h)
	_, item := documentFixture(t, db, &scope)
	entry := db.known[item.ID].entry
	var rows []upstream.Session
	for _, host := range []string{"pi", "opencode"} {
		rows = append(rows, upstream.Session{
			ID: "external:" + host + "_redacted", Cwd: scope.Current, Host: host,
			Task: entry.ID, External: json.RawMessage(`{"steps":[{"id":"2.1","at":100,"via":"main"}]}`),
		})
	}
	g, err := db.projectGraph(t.Context(), scope.Current, entry, rows, true)
	if err != nil || len(g.Visits) != 3 || g.Visits[0].Key != "pi_redacted" || g.Visits[1].Key != "opencode_redacted" || g.Visits[2].Key != "" {
		t.Error("missed or fabricated the source of a receipt", g.Visits, err)
	}
	var hostNames clients
	for _, host := range []string{"pi", "opencode"} {
		hostNames.add(host)
		s := snapshot{Visits: []visit{{Visit: Visit{ID: "2.1", At: 100, Key: host + "_redacted"}, Host: host, Token: "visit"}}}
		chat := s.conversation(t.Context(), rejectReceiptChat{t}, "visit")
		raw, _ := json.Marshal(s)
		if chat.Note == "" || len(chat.Messages) != 0 || strings.Contains(string(raw), "redacted") {
			t.Error("invalid conversation response or exposed a receipt identifier")
		}
	}
	if strings.Join(hostNames, ",") != "opencode,pi" {
		t.Fatal("missing host labels", hostNames)
	}
}
