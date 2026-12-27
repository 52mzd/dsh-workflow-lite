//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestProjectionHistoryCombinesLegacyDiagramAndRecordedSteps(t *testing.T) {
	saved := time.Date(2026, 12, 20, 9, 22, 3, 123000000, time.FixedZone("local", 8*3600))
	p := projection{SavedAt: saved.Format(time.RFC3339Nano), Steps: []Step{
		{ID: "1.0", Title: "private", At: 101},
		{ID: "1.3"},
		{ID: "1.4", At: 104},
		{ID: "1.5", Inferred: true},
		{ID: "2.2", Via: "subagent", At: 202},
		{ID: "3.3", At: 303},
		{ID: "3.4"},
		{ID: "task"},
	}}
	p.Document.Nodes = []json.RawMessage{
		[]byte(`{"id":"task","type":"wfNode"}`),
		[]byte(`{"id":"1.0","type":"wfNode","data":{"label":"private","prompt":"private"}}`),
		[]byte(`{"id":"1.1","type":"wfNode"}`),
		[]byte(`{"id":"1.1"}`),
		[]byte(`{"id":"1.2","type":"wfResource"}`),
		[]byte(`{"id":"1.3","type":"wfNode"}`),
		[]byte(`{"id":"1.4"}`),
		[]byte(`{"id":"1.5"}`),
		[]byte(`{"id":"2.1","data":{"via":"subagent","label":"private"}}`),
		[]byte(`{"id":"2.2"}`),
		[]byte(`{"id":"3.1","type":"wfInput"}`),
		[]byte(`{"id":"3.2","type":"wfTrigger"}`),
	}
	p.Document.Edges = []json.RawMessage{[]byte(`{"label":"private"}`)}
	want := []Step{
		{ID: "1.0", At: 101}, {ID: "1.1"}, {ID: "1.3"}, {ID: "1.4", At: 104},
		{ID: "1.5", Inferred: true}, {ID: "2.1", Via: "subagent"},
		{ID: "2.2", Via: "subagent", At: 202}, {ID: "3.3", At: 303}, {ID: "3.4"},
	}
	history := p.history()
	if history == nil || history.SavedAt != saved.UnixMilli() || !slices.Equal(history.Steps, want) {
		t.Fatalf("incomplete diagram: %#v", history)
	}
	if p.Document.Nodes != nil || p.Document.Edges != nil || p.history() != history {
		t.Fatal("raw diagram retained or reparsed")
	}
}

func TestProjectionHistoryDoesNotPromotePlaceholders(t *testing.T) {
	p := projection{Steps: []Step{{ID: "2.1", Title: "private"}}}
	cursor := int64(153)
	p.Cursor.Time = &cursor
	got := p.history()
	if got == nil || got.SavedAt != cursor || !slices.Equal(got.Steps, []Step{{ID: "2.1"}}) {
		t.Fatal(got)
	}
	empty := projection{}
	empty.Document.Nodes = []json.RawMessage{[]byte(`{"id":"task","type":"wfNode"}`)}
	if empty.history() != nil || empty.history() != nil {
		t.Fatal("preview created history")
	}
}
