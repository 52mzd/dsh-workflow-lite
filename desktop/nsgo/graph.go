package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type graphEntry struct {
	Name      string
	NodeCount int
	UpdatedAt int64
}

func (c client) listGraphs(root string, done func([]graphEntry, error)) {
	var result struct {
		Workflows []struct {
			Name              string
			NodeCount         int
			UpdatedAt         float64 // fs.Stats.mtimeMs includes fractional milliseconds.
			Readonly, Invalid bool
		}
	}
	c.rpc(root, "graph/list", map[string]string{"cwd": root}, &result, func(err error) {
		if err != nil {
			done(nil, err)
			return
		}
		var entries []graphEntry
		for _, item := range result.Workflows {
			if !item.Readonly && !item.Invalid {
				entries = append(entries, graphEntry{item.Name, item.NodeCount, int64(item.UpdatedAt)})
			}
		}
		slices.SortStableFunc(entries, func(a, b graphEntry) int { return cmp.Compare(b.UpdatedAt, a.UpdatedAt) })
		done(entries, nil)
	})
}

// The step list is a projection. Keep the document supplied by the service,
// including all node types, settings, layout and handoff metadata. Editing
// text never reconstructs a workflow from the controls on screen.
type graph struct {
	Name, Hash            string
	Steps                 []graphStep
	NodeCount, EdgeCount  int
	CanAppend, CanReorder bool
	document              map[string]any
}

type graphStep struct {
	ID, Label, Prompt string
	index             int // position in document.nodes, independent of execution order
}

func (s graphStep) Title() string { return cmp.Or(s.Label, s.ID) }

func (c client) createGraph(root, name string, done func(*graph, error)) {
	var created struct{ Name string }
	c.rpc(root, "graph/create", map[string]string{"name": name}, &created, func(err error) {
		if err != nil {
			done(nil, err)
			return
		}
		// The repository may add a suffix to avoid a collision.
		c.loadGraph(root, created.Name, done)
	})
}

type loadedGraph struct {
	Name, Hash string
	Readonly   bool
	Problems   []struct{ Level, Message string }
	Document   map[string]any
}

func (c client) loadGraph(root, name string, done func(*graph, error)) {
	var loaded loadedGraph
	c.rpc(root, "graph/load", map[string]string{"name": name}, &loaded, func(err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(loaded.editable())
	})
}

func (l loadedGraph) editable() (*graph, error) {
	if l.Readonly {
		return nil, errors.New("只读工作流请在「完整画布」中查看。")
	}
	for _, p := range l.Problems {
		if p.Level == "save" {
			return nil, errors.New(p.Message)
		}
	}
	nodes, okNodes := l.Document["nodes"].([]any)
	edges, okEdges := l.Document["edges"].([]any)
	if !okNodes || !okEdges || l.Hash == "" || l.Name == "" {
		return nil, errors.New("工作流内容不完整，请重新打开。")
	}
	g := &graph{Name: l.Name, Hash: l.Hash, NodeCount: len(nodes), EdgeCount: len(edges), document: l.Document}
	for i, raw := range nodes {
		node, _ := raw.(map[string]any)
		if node["type"] != "wfNode" {
			continue
		}
		data, _ := node["data"].(map[string]any)
		id, _ := node["id"].(string)
		if data == nil || id == "" {
			return nil, errors.New("步骤内容不完整，请在「完整画布」中检查。")
		}
		label, _ := data["label"].(string)
		prompt, _ := data["prompt"].(string)
		g.Steps = append(g.Steps, graphStep{ID: id, Label: label, Prompt: prompt, index: i})
	}
	if len(g.Steps) == len(nodes) {
		if ordered, ok := sequence(g.Steps, edges); ok {
			g.Steps = ordered
			g.CanAppend = true
			g.CanReorder = !slices.ContainsFunc(edges, hasEdgeMetadata)
		}
	}
	return g, nil
}

// Only an unconditional path visiting every step exactly once has a safe
// append point. JSON array order alone does not imply execution order.
func sequence(steps []graphStep, edges []any) ([]graphStep, bool) {
	if len(steps) == 0 {
		return nil, len(edges) == 0
	}
	if len(edges) != len(steps)-1 {
		return nil, false
	}
	byID := make(map[string]graphStep, len(steps))
	for _, s := range steps {
		byID[s.ID] = s
	}
	next := map[string]string{}
	incoming := map[string]bool{}
	for _, raw := range edges {
		e, _ := raw.(map[string]any)
		data, _ := e["data"].(map[string]any)
		a, _ := e["source"].(string)
		b, _ := e["target"].(string)
		if data["when"] != nil || byID[a].ID == "" || byID[b].ID == "" || next[a] != "" || incoming[b] {
			return nil, false
		}
		next[a] = b
		incoming[b] = true
	}
	var order []graphStep
	for _, s := range steps {
		if !incoming[s.ID] {
			for id := s.ID; id != ""; id = next[id] {
				order = append(order, byID[id])
			}
			break
		}
	}
	return order, len(order) == len(steps)
}

// Appending preserves existing links. Reordering and deletion create new
// links, so allow them only when there is no annotation to reinterpret.
func hasEdgeMetadata(raw any) bool {
	e := raw.(map[string]any)
	if e["id"] != e["source"].(string)+"->"+e["target"].(string) {
		return true
	}
	for key := range e {
		switch key {
		case "id", "source", "target", "sourceHandle", "targetHandle":
		default:
			return true
		}
	}
	return e["sourceHandle"] != nil || e["targetHandle"] != nil
}

func stepEdge(from, to string) map[string]any {
	return map[string]any{"id": from + "->" + to, "source": from, "target": to, "sourceHandle": nil, "targetHandle": nil}
}

func (g *graph) Append(label, prompt string) error {
	if !g.CanAppend {
		return errors.New("此工作流需要在「完整画布」中添加步骤。")
	}
	used := make(map[string]bool, len(g.Steps))
	x, y := 120.0, 120.0
	nodes := g.document["nodes"].([]any)
	for _, s := range g.Steps {
		used[strings.ToLower(s.ID)] = true
		pos, _ := nodes[s.index].(map[string]any)["position"].(map[string]any)
		px, _ := pos["x"].(float64)
		py, _ := pos["y"].(float64)
		x = max(x, px+320)
		y = py
	}
	n := len(nodes) + 1
	id := fmt.Sprintf("step-%d", n)
	for used[id] {
		n++
		id = fmt.Sprintf("step-%d", n)
	}
	if len(g.Steps) > 0 {
		last := g.Steps[len(g.Steps)-1].ID
		g.document["edges"] = append(g.document["edges"].([]any), stepEdge(last, id))
		g.EdgeCount++
	}
	g.document["nodes"] = append(nodes, map[string]any{
		"id": id, "type": "wfNode", "position": map[string]any{"x": x, "y": y}, "data": map[string]any{},
	})
	g.Steps = append(g.Steps, graphStep{ID: id, Label: label, Prompt: prompt, index: len(nodes)})
	g.NodeCount++
	return nil
}

func (g *graph) reconnect() {
	edges := make([]any, 0, len(g.Steps))
	for i := 1; i < len(g.Steps); i++ {
		edges = append(edges, stepEdge(g.Steps[i-1].ID, g.Steps[i].ID))
	}
	g.document["edges"] = edges
	g.EdgeCount = len(edges)
}

func (g *graph) Move(index, delta int) error {
	if !g.CanReorder {
		return errors.New("请在「完整画布」中调整步骤顺序。")
	}
	to := index + delta
	if index < 0 || index >= len(g.Steps) || to < 0 || to >= len(g.Steps) || (delta != 1 && delta != -1) {
		return errors.New("无法向这个方向移动步骤。")
	}
	// Keep the existing canvas slots while moving each step's full contents.
	nodes := g.document["nodes"].([]any)
	a := nodes[g.Steps[index].index].(map[string]any)
	b := nodes[g.Steps[to].index].(map[string]any)
	a["position"], b["position"] = b["position"], a["position"]
	g.Steps[index], g.Steps[to] = g.Steps[to], g.Steps[index]
	g.reconnect()
	return nil
}

func (g *graph) Remove(index int) error {
	if !g.CanReorder {
		return errors.New("请在「完整画布」中删除步骤。")
	}
	if index < 0 || index >= len(g.Steps) {
		return errors.New("请选择要删除的步骤。")
	}
	slot := g.Steps[index].index
	g.document["nodes"] = slices.Delete(g.document["nodes"].([]any), slot, slot+1)
	g.NodeCount--
	g.Steps = slices.Delete(g.Steps, index, index+1)
	for i := range g.Steps {
		if g.Steps[i].index > slot {
			g.Steps[i].index--
		}
	}
	g.reconnect()
	return nil
}

func (c client) saveGraph(root string, g *graph, done func(error)) {
	nodes := g.document["nodes"].([]any)
	for _, s := range g.Steps {
		data := nodes[s.index].(map[string]any)["data"].(map[string]any)
		for key, value := range map[string]string{"label": s.Label, "prompt": s.Prompt} {
			if before, _ := data[key].(string); before != value {
				data[key] = value
			}
		}
	}
	before := slices.Clone(g.Steps)
	var saved struct{ Hash string }
	c.rpc(root, "graph/save", map[string]any{"name": g.Name, "baseHash": g.Hash, "document": g.document}, &saved, func(err error) {
		if err != nil {
			done(err)
			return
		}
		// A successful write can include a merge with external edits. Adopt the
		// corresponding document before the next edit, never just its hash.
		c.loadGraph(root, g.Name, func(fresh *graph, err error) {
			if err != nil {
				done(fmt.Errorf("已保存，但无法重新读取工作流。%w", err))
				return
			}
			if fresh.Hash != saved.Hash || !slices.Equal(g.Steps, before) {
				done(errors.New("保存期间工作流又有改动，请重新核对后再执行。"))
				return
			}
			*g = *fresh
			done(nil)
		})
	})
}

// Move the selected card in document coordinates. Keep its identity and
// every incident edge unchanged, including those of a branching workflow.
func (g *graph) setStepPosition(i int, x, y float64) {
	node := g.document["nodes"].([]any)[g.Steps[i].index].(map[string]any)
	node["position"] = map[string]any{"x": x, "y": y}
}
