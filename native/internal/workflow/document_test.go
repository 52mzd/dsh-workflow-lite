package workflow

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestPlanBranchAndJoin(t *testing.T) {
	d := New("审查")
	add := func(name string) string {
		id := d.Add(Step, name, 0, 0)
		d.Node(id).Prompt = "执行" + name
		return id
	}
	// Storage and canvas positions do not determine the execution order.
	end := add("汇总")
	d.Node(end).Pause = true
	test := add("检查测试")
	read := add("收集")
	review := add("检查行为")
	input := d.Add(Input, "审查范围", 20, 10)
	d.Add(Note, "作者备注", 100, 100)
	for _, edge := range []Edge{{review, end}, {test, end}, {read, review}, {read, test}, {input, read}} {
		if err := d.Connect(edge.From, edge.To); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := d.Plan()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, n := range plan {
		ids = append(ids, n.ID)
	}
	if !slices.Equal(ids, []string{input, read, review, test, end}) || !plan[4].Pause {
		t.Fatal(plan)
	}
	plan[1].Prompt = "其他内容"
	if d.Node(read).Prompt != "执行收集" {
		t.Fatal("plan changed the editable document")
	}

	before := d.Clone()
	for _, edge := range []Edge{{end, read}, {end, input}, {test, test}, {input, read}, {"missing", read}} {
		if err := d.Connect(edge.From, edge.To); err == nil || !reflect.DeepEqual(before, d) {
			t.Errorf("unexpected mutation for rejected connection %+v", edge)
		}
	}
	d.Disconnect(read, test)
	d.Remove(test)
	if d.Node(test) != nil || len(d.Edges) != 3 {
		t.Fatal("dangling links", d.Edges)
	}
	if _, err := d.Plan(); err != nil {
		t.Fatal(err)
	}
}

func TestPlanRejectsBrokenGraph(t *testing.T) {
	steps := []Node{{ID: "a", Kind: Step, Prompt: "A"}, {ID: "b", Kind: Step, Prompt: "B"}, {ID: "c", Kind: Step, Prompt: "C"}, {ID: "d", Kind: Step, Prompt: "D"}}
	for _, tc := range []struct {
		want  string
		nodes []Node
		edges []Edge
	}{
		{"步骤", nil, nil},
		{"提示词", []Node{{ID: "a", Kind: Step, Prompt: "   "}}, nil},
		{"编号", []Node{{Kind: Step}}, nil},
		{"类型", []Node{{ID: "a", Kind: "custom"}}, nil},
		{"坐标", []Node{{ID: "a", Kind: Step, X: math.NaN()}}, nil},
		{"编号", []Node{steps[0], steps[0]}, nil},
		{"循环", steps[:2], []Edge{{"a", "b"}, {"b", "a"}}},
		{"重复", steps[:2], []Edge{{"a", "b"}, {"a", "b"}}},
		{"不存在", steps[:2], []Edge{{"a", "missing"}}},
		{"孤立", steps[:3], []Edge{{"a", "b"}}},
		{"没有连接", steps, []Edge{{"a", "b"}, {"c", "d"}}},
		{"便笺", []Node{steps[0], {ID: "n", Kind: Note}}, []Edge{{"n", "a"}}},
		{"问题", []Node{steps[0], {ID: "q", Kind: Input}}, []Edge{{"q", "a"}}},
		{"问题", []Node{steps[0], {ID: "q", Kind: Input, Name: "  ", Prompt: "已有默认回答"}}, []Edge{{"q", "a"}}},
	} {
		d := Document{Nodes: tc.nodes, Edges: tc.edges}
		if plan, err := d.Plan(); err == nil || !strings.Contains(err.Error(), tc.want) || plan != nil {
			t.Errorf("want %q, got plan %+v and error %v", tc.want, plan, err)
		}
	}
}

func TestValidateStoredDraft(t *testing.T) {
	d := New("草稿")
	if err := d.Validate(); err != nil {
		t.Fatal("empty canvas should reopen", err)
	}
	a := d.Add(Step, "收集", 1, 2)
	b := d.Add(Step, "汇总", 3, 4)
	d.Add(Input, "", 5, 6)
	if err := d.Validate(); err != nil {
		t.Fatal("disconnected draft should reopen", err)
	}
	if _, err := d.Plan(); err == nil {
		t.Fatal("incomplete draft must not run")
	}
	for _, corrupt := range []func(*Document){
		func(copy *Document) { copy.ID = " " },
		func(copy *Document) { copy.Nodes = nil },
		func(copy *Document) { copy.Edges = nil },
		func(copy *Document) { copy.Viewport = &Viewport{Zoom: 0} },
		func(copy *Document) { copy.Viewport = &Viewport{X: math.Inf(1), Zoom: 1} },
		func(copy *Document) { copy.Nodes[1].ID = a },
		func(copy *Document) { copy.Edges = []Edge{{a, "missing"}} },
		func(copy *Document) { copy.Edges = []Edge{{a, b}, {b, a}} },
	} {
		bad := d.Clone()
		corrupt(&bad)
		if err := bad.Validate(); err == nil {
			t.Errorf("accepted invalid document %+v", bad)
		}
	}
}

func TestHistoryIndependentSnapshots(t *testing.T) {
	var h History
	d := New("报告")
	a := d.Add(Step, "收集", 0, 1)
	b := d.Add(Step, "整理", 1, 2)
	if err := d.Connect(a, b); err != nil {
		t.Fatal(err)
	}
	d.Viewport = &Viewport{Zoom: 1}
	original := d.Clone()
	h.Push(d)
	d.Node(a).Name = "修改"
	d.Viewport.Zoom = 2
	d.Remove(b)
	if !h.CanUndo() || !h.Undo(&d) || !reflect.DeepEqual(d, original) || h.CanUndo() {
		t.Fatal("undo lost data", d)
	}
	if !h.CanRedo() || !h.Redo(&d) || d.Node(a).Name != "修改" || d.Node(b) != nil || d.Viewport.Zoom != 2 {
		t.Fatal("redo lost data", d)
	}
	h.Undo(&d)
	h.Push(d)
	d.Name = "新标题"
	if h.Redo(&d) {
		t.Fatal("old redo path survived a new edit")
	}
	h.Clear()
	if h.Undo(&d) || h.CanRedo() {
		t.Fatal("clear retained history")
	}
}
