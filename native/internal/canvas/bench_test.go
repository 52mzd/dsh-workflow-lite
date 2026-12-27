package canvas

import (
	"strconv"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Exercise the editable canvas with the same 400-card load used for the
// browser benchmarks. Each iteration moves the camera out and back.
func BenchmarkPan400(b *testing.B) {
	var d workflow.Document
	for i := range 400 {
		n := workflow.Node{ID: strconv.Itoa(i), Kind: workflow.Step, Name: "执行步骤", X: float64(i%20) * 288, Y: float64(i/20) * 132}
		d.Nodes = append(d.Nodes, n)
		if i%20 != 0 {
			d.Edges = append(d.Edges, workflow.Edge{From: d.Nodes[i-1].ID, To: n.ID})
		}
	}
	w := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		return View{Document: func() *workflow.Document { return &d }}
	}, nsgotest.Size(990, 720), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	w.Settle()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.DragAt("canvas", core.Point{X: 50, Y: 30}, core.Point{X: 30, Y: 10})
		w.DragAt("canvas", core.Point{X: 80, Y: 40}, core.Point{X: -30, Y: -10})
	}
}
