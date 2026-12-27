package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func decodeGraph(t *testing.T, document string) *graph {
	t.Helper()
	raw := loadedGraph{Name: "测试", Hash: "base"}
	if err := json.Unmarshal([]byte(document), &raw.Document); err != nil {
		t.Fatal(err)
	}
	g, err := raw.editable()
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestEditableGraphsOnly(t *testing.T) {
	api, reply := recordedClient(t)
	var entries []graphEntry
	api.listGraphs("", func(got []graphEntry, err error) {
		if err != nil {
			t.Fatal(err)
		}
		entries = got
	})
	reply("workflow_request", `{"ok":true,"value":{"workflows":[
	    {"name":"old","updatedAt":101.34,"nodeCount":3},
	    {"name":"derived","readonly":true},
	    {"name":"bad","invalid":true},
	    {"name":"new","updatedAt":110.27,"nodeCount":1}
	]}}`, "")
	if !slices.Equal(entries, []graphEntry{{"new", 1, 110}, {"old", 3, 101}}) {
		t.Fatal(entries)
	}

	for _, result := range []string{
		`{"readonly":true}`, `{"hash":""}`, `{"problems":[{"level":"save","message":"broken"}]}`,
	} {
		l := loadedGraph{Name: "test", Hash: "base", Document: map[string]any{"nodes": []any{}, "edges": []any{}}}
		if err := json.Unmarshal([]byte(result), &l); err != nil {
			t.Fatal(err)
		}
		if _, err := l.editable(); err == nil {
			t.Errorf("editing allowed for %s", result)
		}
	}
}

func TestUpdateComplexGraphPreservesWholeDocument(t *testing.T) {
	const document = `{
		"nodes":[
			{"id":"in","type":"wfInput","data":{"required":true}},
			{"id":"review","type":"wfNode","position":{"x":50,"y":80},"data":{"label":"评审","prompt":"旧","pauseAfter":true,"model":{"provider":"x","model":"y"}}},
			{"id":"notes","type":"wfResource","data":{"items":[{"kind":"file","value":"notes.md"}]}},
			{"id":"final","type":"wfNode","data":{}}
		],
		"edges":[{"id":"review->final","source":"review","target":"final","data":{"handoff":false}}],
		"viewport":{"x":1,"y":2,"zoom":1.25},
		"settings":{"runState":true,"mode":"team"}
	}`
	g := decodeGraph(t, document)
	if g.NodeCount != 4 || g.EdgeCount != 1 || len(g.Steps) != 2 || g.Steps[1].Title() != "final" || g.CanAppend || g.CanReorder {
		t.Fatal(g)
	}
	for _, err := range []error{g.Append("", ""), g.Move(0, 1), g.Remove(0)} {
		if err == nil || !strings.Contains(err.Error(), "完整画布") {
			t.Fatal("expected full canvas warning", err)
		}
	}
	g.Steps[0].Label, g.Steps[0].Prompt = "审核", "新\n内容"
	api, reply := recordedClient(t)
	var saveErr error
	api.saveGraph("/root", g, func(err error) { saveErr = err })
	msg := reply("workflow_request", `{"ok":false,"error":{"message":"conflict"}}`, "")
	req := msg["request"].(map[string]any)
	args := req["args"].(map[string]any)
	want := decodeGraph(t, strings.NewReplacer("评审", "审核", "旧", `新\n内容`).Replace(document))
	if req["target"] != "graph/save" || args["name"] != g.Name || args["baseHash"] != "base" || args["force"] != nil || !reflect.DeepEqual(args["document"], want.document) {
		t.Errorf("unexpected save request %v", req)
	}
	if saveErr == nil || g.Hash != "base" || g.Steps[0].Prompt != "新\n内容" {
		t.Fatal("conflict lost local edits or retried", saveErr, g)
	}
}

func TestGraphRequiresUnambiguousSequence(t *testing.T) {
	const nodes = `{"nodes":[{"type":"wfNode","id":"a","data":{}},{"type":"wfNode","id":"b","data":{}},{"type":"wfNode","id":"c","data":{}}],"edges":`
	const ab = `{"id":"a->b","source":"a","target":"b"}`
	for name, edges := range map[string]string{
		"branch":       `[` + ab + `,{"source":"a","target":"c"}]`,
		"join":         `[` + ab + `,{"source":"c","target":"b"}]`,
		"disconnected": `[` + ab + `]`,
		"cycle":        `[` + ab + `,{"source":"b","target":"a"}]`,
		"missing":      `[` + ab + `,{"source":"b","target":"x"}]`,
		"conditional":  `[` + ab + `,{"source":"b","target":"c","data":{"when":"yes"}}]`,
	} {
		g := decodeGraph(t, nodes+edges+"}")
		if g.CanAppend || g.CanReorder {
			t.Errorf("unsafe edit enabled for %s", name)
		}
	}
	g := decodeGraph(t, nodes+`[`+ab+`,{"id":"b->c","source":"b","target":"c","data":{"handoff":false}}]}`)
	if !g.CanAppend || g.CanReorder || g.Move(0, 1) == nil || g.Remove(2) == nil || g.Append("末尾", "提示词") != nil {
		t.Fatal("lost edge annotation or refused safe append")
	}
}

func TestGraphSequenceUsesLinksNotArrayOrder(t *testing.T) {
	g := decodeGraph(t, `{
		"nodes":[
			{"id":"STEP-3","type":"wfNode","data":{},"position":{"x":30,"y":40}},
			{"id":"first","type":"wfNode","data":{},"position":{"x":10,"y":20}}
		],
		"edges":[{"id":"first->STEP-3","source":"first","target":"STEP-3"}]
	}`)
	if g.Steps[0].ID != "first" || g.Append("last", "prompt") != nil || g.Steps[2].ID != "step-4" {
		t.Fatal(g)
	}
	if g.Move(0, -1) == nil || g.Move(0, 2) == nil || g.Remove(3) == nil || g.Move(1, -1) != nil || g.Remove(1) != nil {
		t.Fatal("move or remove guards failed")
	}
	if g.NodeCount != 2 || g.EdgeCount != 1 || g.Steps[0].ID != "STEP-3" || g.Steps[1].index != 1 ||
		!reflect.DeepEqual(g.document["edges"], []any{stepEdge("STEP-3", "step-4")}) {
		t.Fatal(g)
	}
	if err := g.Remove(0); err != nil {
		t.Fatal(err)
	}
	if err := g.Remove(0); err != nil {
		t.Fatal(err)
	}
	if g.EdgeCount != 0 || g.NodeCount != 0 || len(g.document["nodes"].([]any)) != 0 || g.Append("新", "新") != nil {
		t.Fatal("empty workflow cannot be reused")
	}
}

// A second editor can save between native edits. The host merges independent
// changes and rejects concurrent writes to the same field.
func TestGraphServiceRoundTrip(t *testing.T) {
	api, root, drain := workflowFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const name = "流程验收"
	var g *graph
	// The library is usable on first launch before a project is selected.
	api.createGraph("", name, func(created *graph, err error) { check(err); g = created })
	drain()
	initial := g.Hash
	check(g.Append("写稿", "拟稿"))
	check(g.Append("存档", "归档"))
	check(g.Append("校对", "核对"))
	check(g.Move(2, -1))
	check(g.Remove(2))
	api.saveGraph(root, g, check)
	drain()
	if !g.CanReorder || g.Hash == initial || len(g.Steps) != 2 || g.Steps[1].Title() != "校对" || g.EdgeCount != 1 {
		t.Fatalf("incorrect reloaded workflow %+v", g)
	}
	api.listGraphs("", func(entries []graphEntry, err error) {
		check(err)
		if len(entries) != 1 || entries[0].Name != name || entries[0].NodeCount != 2 || entries[0].UpdatedAt == 0 {
			t.Fatal(entries)
		}
	})
	drain()
	load := func() *graph {
		var other *graph
		api.loadGraph(root, name, func(fresh *graph, err error) { check(err); other = fresh })
		drain()
		return other
	}
	other := load()
	other.Steps[0].Prompt = "外部更新"
	api.saveGraph(root, other, check)
	drain()
	g.Steps[1].Prompt = "本地更新"
	api.saveGraph(root, g, check)
	drain()
	if g.Steps[0].Prompt != "外部更新" || g.Steps[1].Prompt != "本地更新" {
		t.Fatalf("merge was not adopted %+v", g.Steps)
	}
	other.Steps[1].Prompt = "并发修改"
	var conflict error
	api.saveGraph(root, other, func(err error) { conflict = err })
	drain()
	if conflict == nil || load().Steps[1].Prompt != "本地更新" {
		t.Fatal("stale write was not rejected")
	}
}
