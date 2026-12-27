package workflow

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const canvasExample = `{
	"workflowId":"wf-test",
	"nodes":[
		{"id":"scope","type":"wfInput","position":{"x":-10,"y":220},"data":{"question":"审查范围","hint":"分支名","default":"main"}},
		{"id":"write","type":"wfNode","position":{"x":320.5,"y":220},"data":{"label":"写报告","description":"按严重程度排序","prompt":"保留换行\n和缩进","pauseAfter":true,"icon":"report","color":"blue"}}
	],
	"edges":[{"id":"scope->write","source":"scope","target":"write","sourceHandle":null,"targetHandle":null}],
	"viewport":{"x":12,"y":24,"zoom":0.8}
}`

func TestCanvasRoundTrip(t *testing.T) {
	d, err := Import([]byte(canvasExample))
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := d.Plan()
	if err != nil || len(nodes) != 2 || nodes[0].Kind != Input || nodes[0].Name != "审查范围" || nodes[0].Prompt != "main" || !nodes[1].Pause {
		t.Fatal(nodes, err)
	}
	out, err := d.Export()
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if json.Unmarshal([]byte(canvasExample), &want) != nil || json.Unmarshal(out, &got) != nil || !reflect.DeepEqual(want, got) {
		t.Fatalf("canvas changed during round trip: %s", out)
	}
}

func TestImportNamedUsesFilenameOnlyForLegacyCanvas(t *testing.T) {
	const defaultName = "导入的工作流"
	data, err := json.Marshal(New(defaultName))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		raw            []byte
		filename, want string
	}{
		{data, "文件名", defaultName},
		{[]byte(canvasExample), " 文件名 ", "文件名"},
		{[]byte(canvasExample), "  ", defaultName},
	} {
		d, err := ImportNamed(tc.raw, tc.filename)
		if err != nil || d.Name != tc.want {
			t.Errorf("got %q and %v, want %q", d.Name, err, tc.want)
		}
	}
}

func TestNativeRoundTripIncludesNotes(t *testing.T) {
	d := New("带备注的工作流")
	id := d.Add(Step, "审查", 1, 20)
	d.Node(id).Prompt = "提交审查结果"
	d.Add(Note, "给读者的说明", 22, 40)
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := Import(data)
	if err != nil || copy.ID == d.ID || copy.ID == "" {
		t.Fatal("expected a new copy", copy, err)
	}
	copy.ID = d.ID
	if !reflect.DeepEqual(copy, d) {
		t.Fatal(copy)
	}
	if plan, err := copy.Plan(); err != nil || len(plan) != 1 {
		t.Fatal(plan, err)
	}
	if out, err := copy.Export(); !errors.Is(err, ErrUnsupported) || out != nil {
		t.Fatal("lost note in legacy export")
	}
}

func TestRefuseLossyImport(t *testing.T) {
	for _, replacement := range [][2]string{
		{`"wfNode"`, `"wfResource"`},
		{`"wfNode"`, `"wfTrigger"`},
		{`"default":"main"`, `"kind":"choice","options":["main","dev"]`},
		{`"pauseAfter":true`, `"model":{"provider":"a","model":"b"}`},
		{`"targetHandle":null`, `"data":{"when":"通过"}`},
		{`"targetHandle":null`, `"data":{"handoff":false}`},
		{`"workflowId":"wf-test"`, `"settings":{"mode":"serial"}`},
	} {
		raw := strings.Replace(canvasExample, replacement[0], replacement[1], 1)
		d, err := Import([]byte(raw))
		if !errors.Is(err, ErrUnsupported) || d.ID != "" || len(d.Nodes) > 0 {
			t.Errorf("accepted %s: %v", replacement[1], err)
		}
	}
	for _, bad := range []string{`{}`, `{"nodes":null,"edges":[]}`, canvasExample + ` {}`, `{"nodes":[]`} {
		if _, err := Import([]byte(bad)); err == nil {
			t.Fatalf("accepted malformed JSON %q", bad)
		}
	}
}
