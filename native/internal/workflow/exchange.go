package workflow

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrUnsupported means a conversion would change behavior or discard fields.
// No partially editable document is returned in that case.
var ErrUnsupported = errors.New("此工作流无法无损转换")

// Import accepts a saved native document or a workflow canvas JSON file.
// Imported copies receive a fresh library ID. Use json.Unmarshal to reopen a
// document from the library with its existing ID.
func Import(data []byte) (Document, error) {
	return ImportNamed(data, "")
}

// ImportNamed uses fallbackName for a legacy canvas whose name lives in
// the filename. A native document owns its name, even if it happens to
// equal the default label for imported canvases.
func ImportNamed(data []byte, fallbackName string) (Document, error) {
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(data, &shape); err != nil {
		return Document{}, fmt.Errorf("工作流 JSON 格式无效：%w", err)
	}
	if shape["nodes"] == nil || shape["edges"] == nil {
		return Document{}, errors.New("工作流必须包含节点和连线列表。")
	}
	var d Document
	if shape["id"] != nil || shape["name"] != nil {
		if err := decode(data, &d); err != nil {
			return Document{}, err
		}
		d.ID = New("").ID
	} else {
		var file canvasFile
		if err := decode(data, &file); err != nil {
			return Document{}, err
		}
		var err error
		d, err = file.document(cmp.Or(strings.TrimSpace(fallbackName), "导入的工作流"))
		if err != nil {
			return Document{}, err
		}
	}
	if err := d.Validate(); err != nil {
		return Document{}, err
	}
	return d, nil
}

func decode(raw []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		if key, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return fmt.Errorf("%w，暂不支持字段 %s。", ErrUnsupported, key)
		}
		return fmt.Errorf("工作流字段格式无效：%w", err)
	}
	return nil
}

// The exchange format has typed cards and unconditional edges. In particular,
// a text resource can affect execution and must never become a passive note.
type canvasFile struct {
	WorkflowID string       `json:"workflowId,omitempty"`
	Nodes      []canvasNode `json:"nodes"`
	Edges      []canvasEdge `json:"edges"`
	Viewport   *Viewport    `json:"viewport"`
}
type canvasNode struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Position *position       `json:"position"`
	Data     json.RawMessage `json:"data"`
}
type position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type canvasEdge struct {
	ID           string  `json:"id"`
	Source       string  `json:"source"`
	Target       string  `json:"target"`
	SourceHandle *string `json:"sourceHandle"`
	TargetHandle *string `json:"targetHandle"`
}
type stepData struct {
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	Pause       bool   `json:"pauseAfter,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Color       string `json:"color,omitempty"`
}
type inputData struct {
	Question string `json:"question"`
	Hint     string `json:"hint,omitempty"`
	Default  string `json:"default,omitempty"`
}

func (file canvasFile) document(name string) (Document, error) {
	if file.Nodes == nil || file.Edges == nil {
		return Document{}, errors.New("节点和连线列表不能为 null。")
	}
	d := New(name)
	d.WorkflowID, d.Viewport = file.WorkflowID, file.Viewport
	for _, c := range file.Nodes {
		if c.Position == nil || len(c.Data) == 0 || string(c.Data) == "null" {
			return Document{}, fmt.Errorf("节点「%s」缺少坐标或内容。", c.ID)
		}
		n := Node{ID: c.ID, X: c.Position.X, Y: c.Position.Y}
		switch c.Type {
		case "wfNode":
			var s stepData
			if err := decode(c.Data, &s); err != nil {
				return Document{}, fmt.Errorf("步骤「%s」：%w", c.ID, err)
			}
			n.Kind, n.Name, n.Description, n.Prompt = Step, s.Label, s.Description, s.Prompt
			n.Pause, n.Icon, n.Color = s.Pause, s.Icon, s.Color
		case "wfInput":
			var q inputData
			if err := decode(c.Data, &q); err != nil {
				return Document{}, fmt.Errorf("输入「%s」：%w", c.ID, err)
			}
			n.Kind, n.Name, n.Description, n.Prompt = Input, q.Question, q.Hint, q.Default
		default:
			return Document{}, fmt.Errorf("%w，暂不支持「%s」卡片。", ErrUnsupported, c.Type)
		}
		d.Nodes = append(d.Nodes, n)
	}
	for _, e := range file.Edges {
		if e.ID != e.Source+"->"+e.Target || e.SourceHandle != nil || e.TargetHandle != nil {
			return Document{}, fmt.Errorf("%w，连线「%s」使用了自定义端点或编号。", ErrUnsupported, e.ID)
		}
		d.Edges = append(d.Edges, Edge{From: e.Source, To: e.Target})
	}
	return d, nil
}

// Export encodes the portable canvas format. Native-only fields such as
// notes require the native JSON format, never a silently flattened canvas.
func (d Document) Export() ([]byte, error) {
	if _, err := d.order(); err != nil {
		return nil, err
	}
	file := canvasFile{WorkflowID: d.WorkflowID, Viewport: d.Viewport, Nodes: []canvasNode{}, Edges: []canvasEdge{}}
	if file.Viewport == nil {
		file.Viewport = &Viewport{Zoom: 1}
	}
	if file.Viewport.Zoom <= 0 {
		return nil, errors.New("画布缩放比例必须大于零。")
	}
	ids := map[string]bool{}
	for _, n := range d.Nodes {
		key := strings.ToLower(n.ID)
		if ids[key] || strings.ContainsAny(n.ID, "/\\:*?\"<>|\r\n") {
			return nil, fmt.Errorf("%w，节点编号「%s」在旧版中无效或重复。", ErrUnsupported, n.ID)
		}
		ids[key] = true
		c := canvasNode{ID: n.ID, Position: &position{X: n.X, Y: n.Y}}
		var value any
		switch n.Kind {
		case Step:
			if strings.ContainsAny(n.Name, "|\r\n") {
				return nil, fmt.Errorf("%w，旧版步骤标题不能含有换行或竖线。", ErrUnsupported)
			}
			c.Type = "wfNode"
			value = stepData{Label: n.Name, Description: n.Description, Prompt: n.Prompt, Pause: n.Pause, Icon: n.Icon, Color: n.Color}
		case Input:
			if n.Pause || n.Icon != "" || n.Color != "" || strings.ContainsAny(n.Name, "\r\n") {
				return nil, fmt.Errorf("%w，输入「%s」含有旧版不支持的设置。", ErrUnsupported, title(n))
			}
			c.Type = "wfInput"
			value = inputData{Question: n.Name, Hint: n.Description, Default: n.Prompt}
		case Note:
			return nil, fmt.Errorf("%w，旧版不支持便笺，请使用原生 JSON 保存。", ErrUnsupported)
		}
		var err error
		c.Data, err = json.Marshal(value)
		if err != nil {
			return nil, err
		}
		file.Nodes = append(file.Nodes, c)
	}
	for _, e := range d.Edges {
		file.Edges = append(file.Edges, canvasEdge{ID: e.From + "->" + e.To, Source: e.From, Target: e.To})
	}
	return json.MarshalIndent(file, "", "  ")
}
