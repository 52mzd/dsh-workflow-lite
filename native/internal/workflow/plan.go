package workflow

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Connect validates the proposed edge without mutating the original graph.
// Incomplete prompts and disconnected components are allowed while editing.
func (d *Document) Connect(from, to string) error {
	candidate := *d
	candidate.Edges = append(slices.Clip(d.Edges), Edge{From: from, To: to})
	if _, err := candidate.order(); err != nil {
		return err
	}
	d.Edges = candidate.Edges
	return nil
}

// Ancestors returns the sources which already reach id. The inspector
// excludes them before offering a new outgoing connection.
func (d Document) Ancestors(id string) map[string]bool {
	parents := make(map[string][]string)
	for _, e := range d.Edges {
		parents[e.To] = append(parents[e.To], e.From)
	}
	seen := make(map[string]bool)
	queue := []string{id}
	for len(queue) > 0 {
		for _, parent := range parents[queue[0]] {
			if !seen[parent] {
				seen[parent] = true
				queue = append(queue, parent)
			}
		}
		queue = queue[1:]
	}
	return seen
}

func title(n Node) string {
	return cmp.Or(strings.TrimSpace(n.Name), n.ID)
}

// Validate checks a stored document without requiring a runnable plan.
// Empty canvases, disconnected drafts and incomplete text are editable.
func (d Document) Validate() error {
	if strings.TrimSpace(d.ID) == "" {
		return errors.New("工作流缺少编号。")
	}
	if d.Nodes == nil || d.Edges == nil {
		return errors.New("工作流必须包含节点和连线列表。")
	}
	if v := d.Viewport; v != nil {
		if !finite(v.X) || !finite(v.Y) {
			return errors.New("画布视口坐标无效。")
		}
		if !finite(v.Zoom) || v.Zoom <= 0 {
			return errors.New("画布缩放比例必须大于零。")
		}
	}
	_, err := d.order()
	return err
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// order checks structural integrity and uses Kahn's algorithm. Independent
// roots enter the queue in document order and branches in connection order.
// A join becomes ready only when all of its incoming edges have been visited.
func (d Document) order() ([]Node, error) {
	byID := make(map[string]Node, len(d.Nodes))
	count := 0
	for _, n := range d.Nodes {
		if strings.TrimSpace(n.ID) == "" {
			return nil, errors.New("节点缺少编号。")
		}
		if _, ok := byID[n.ID]; ok {
			return nil, fmt.Errorf("节点编号「%s」重复。", n.ID)
		}
		if !finite(n.X) || !finite(n.Y) {
			return nil, fmt.Errorf("节点「%s」的坐标无效。", title(n))
		}
		switch n.Kind {
		case Step, Input:
			count++
		case Note:
		default:
			return nil, fmt.Errorf("节点「%s」的类型「%s」不受支持。", title(n), n.Kind)
		}
		byID[n.ID] = n
	}

	next := make(map[string][]string)
	incoming := make(map[string]int)
	seen := make(map[Edge]bool, len(d.Edges))
	for _, e := range d.Edges {
		a, ok := byID[e.From]
		if !ok {
			return nil, fmt.Errorf("连线起点「%s」不存在。", e.From)
		}
		b, ok := byID[e.To]
		if !ok {
			return nil, fmt.Errorf("连线终点「%s」不存在。", e.To)
		}
		switch {
		case e.From == e.To:
			return nil, fmt.Errorf("节点「%s」不能连接自身，会形成循环。", title(a))
		case a.Kind == Note || b.Kind == Note:
			return nil, errors.New("便笺不参与执行，不能添加连线。")
		case b.Kind == Input:
			return nil, fmt.Errorf("输入「%s」只能作为起点。", title(b))
		case seen[e]:
			return nil, fmt.Errorf("「%s」到「%s」的连线重复。", title(a), title(b))
		}
		seen[e] = true
		next[e.From] = append(next[e.From], e.To)
		incoming[e.To]++
	}

	ordered := make([]Node, 0, count)
	for _, n := range d.Nodes {
		if n.Kind != Note && incoming[n.ID] == 0 {
			ordered = append(ordered, n)
		}
	}
	for i := 0; i < len(ordered); i++ {
		for _, child := range next[ordered[i].ID] {
			incoming[child]--
			if incoming[child] == 0 {
				ordered = append(ordered, byID[child])
			}
		}
	}
	if len(ordered) != count {
		return nil, errors.New("工作流存在循环依赖，请断开形成环路的连线。")
	}
	return ordered, nil
}

// Plan returns a snapshot of input and step nodes in dependency order. Notes
// are canvas-only. Several roots may feed a join, but an unrelated chain
// must not be executed alongside the selected workflow.
func (d Document) Plan() ([]Node, error) {
	nodes, err := d.order()
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(nodes, func(n Node) bool { return n.Kind == Step }) {
		return nil, errors.New("请至少添加一个可执行步骤。")
	}
	if err := d.connected(nodes); err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.Kind == Step && strings.TrimSpace(n.Prompt) == "" {
			return nil, fmt.Errorf("步骤「%s」缺少提示词。", title(n))
		}
		// An input's Prompt is only the default answer.
		if n.Kind == Input && strings.TrimSpace(n.Name) == "" {
			return nil, errors.New("请为输入节点填写问题。")
		}
	}
	return nodes, nil
}

// Connectivity is undirected: independent inputs can share a downstream step.
func (d Document) connected(nodes []Node) error {
	if len(nodes) < 2 {
		return nil
	}
	adj := make(map[string][]string)
	for _, e := range d.Edges {
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}
	for _, n := range nodes {
		if len(adj[n.ID]) == 0 {
			return fmt.Errorf("节点「%s」是孤立节点，请连接后再执行。", title(n))
		}
	}
	root := nodes[0].ID
	queue := []string{root}
	seen := map[string]bool{root: true}
	for i := 0; i < len(queue); i++ {
		for _, id := range adj[queue[i]] {
			if !seen[id] {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	for _, n := range nodes {
		if !seen[n.ID] {
			return fmt.Errorf("「%s」所在的分支与「%s」没有连接，请连接后再执行。", title(n), title(nodes[0]))
		}
	}
	return nil
}
