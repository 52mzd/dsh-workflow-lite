// Package workflow defines the native editor's document and execution order.
// It has no dependencies on a rendering toolkit or a particular runner.
package workflow

import (
	"crypto/rand"
	"slices"
	"strings"
)

const (
	Step  = "step"
	Input = "input"
	Note  = "note"
)

type Document struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	// Metadata of an imported canvas is separate from the local library ID.
	WorkflowID string    `json:"workflowId,omitempty"`
	Viewport   *Viewport `json:"viewport,omitempty"`
}

type Viewport struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type Node struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	Prompt      string  `json:"prompt,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Pause       bool    `json:"pause,omitempty"`
	Kind        string  `json:"kind"`
	Icon        string  `json:"icon,omitempty"`
	Color       string  `json:"color,omitempty"`
}

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func New(name string) Document {
	return Document{ID: "flow-" + rand.Text(), Name: strings.TrimSpace(name), Nodes: []Node{}, Edges: []Edge{}}
}

// Clone detaches all mutable state for history, saving or running a snapshot.
func (d Document) Clone() Document {
	d.Nodes = slices.Clone(d.Nodes)
	d.Edges = slices.Clone(d.Edges)
	if d.Viewport != nil {
		v := *d.Viewport
		d.Viewport = &v
	}
	return d
}

func (d *Document) Add(kind, name string, x, y float64) string {
	id := "node-" + rand.Text()
	d.Nodes = append(d.Nodes, Node{ID: id, Kind: kind, Name: name, X: x, Y: y})
	return id
}

// Node returns a pointer into the document. Look it up again after adding,
// deleting or restoring nodes.
func (d *Document) Node(id string) *Node {
	for i := range d.Nodes {
		if d.Nodes[i].ID == id {
			return &d.Nodes[i]
		}
	}
	return nil
}

func (d *Document) Remove(id string) {
	d.Nodes = slices.DeleteFunc(d.Nodes, func(n Node) bool { return n.ID == id })
	d.Edges = slices.DeleteFunc(d.Edges, func(e Edge) bool { return e.From == id || e.To == id })
}

func (d *Document) Disconnect(from, to string) {
	d.Edges = slices.DeleteFunc(d.Edges, func(e Edge) bool { return e.From == from && e.To == to })
}
