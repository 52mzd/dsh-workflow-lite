//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package follow

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// The desktop host must see the same clock as an independent DSH signal,
// even if a different task completed at the same instant.
func TestReceiptOrderAcrossSources(t *testing.T) {
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	host, err := upstream.Start("node", script, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { host.Close() })
	for _, client := range []string{"pi", "opencode"} {
		for _, mode := range []string{"other task", "same task", "next millisecond"} {
			t.Run(client+"/"+mode, func(t *testing.T) {
				p := newReceiptProject(t)
				other := "pi"
				if client == "pi" {
					other = "opencode"
				}
				side := "alpha"
				shared := mode == "same task"
				if shared {
					side = "beta"
				}
				first := p.bind(t, other+"_side", side)
				last := p.bind(t, client+"_main", "beta")
				at := time.Now().UTC()
				first.At, last.At = at, at
				p.visit(first, "1.1", "succeeded", "", 0)
				p.visit(last, "2.1", "succeeded", "", 0)
				entries, rows, err := p.feed.Read(p.root)
				if err != nil || len(rows) != 2 {
					t.Fatal(err, rows)
				}
				var entry Entry
				for _, e := range entries {
					if e.ID == "beta" {
						entry = e
					}
				}
				rows = slices.DeleteFunc(rows, func(row upstream.Session) bool { return row.Task != entry.ID })
				ms := at.UnixMilli()
				next := mode == "next millisecond"
				if !shared {
					independent := ms
					if next {
						independent++
					}
					data, err := externalReport(entry.Generation, entry.Ref, evidence.Evidence{
						Events: []evidence.Event{{Tool: "skill", Skill: "specrune-brainstorm", At: independent}},
					})
					if err != nil {
						t.Fatal(err)
					}
					rows = append(rows, upstream.Session{ID: "external:dsh_plan", Cwd: p.root, Task: entry.ID, Host: "dsh", Updated: independent, External: data})
				}
				for _, ring := range []bool{false, true} {
					args, _ := json.Marshal(map[string]any{"ref": entry.Ref, "generation": entry.Generation, "diagram": true, "live": true, "ring": ring})
					raw, err := host.Call(t.Context(), upstream.Request{Method: "launcher", Root: p.root, Roots: []string{p.root}, Sessions: rows, Args: args})
					if err != nil {
						t.Fatal(err)
					}
					var graph struct {
						Current  string
						RecentAt []int64
						Edges    []struct{ Taken bool }
						Visits   []struct {
							ID   string
							At   int64
							Tied bool
						}
					}
					if err := json.Unmarshal(raw, &graph); err != nil {
						t.Fatal(err)
					}
					if shared {
						if graph.Current != "2.1" || !slices.Equal(graph.RecentAt, []int64{ms, ms}) || len(graph.Edges) != 1 || !graph.Edges[0].Taken {
							t.Errorf("same window lost its sequence or real timestamps: %+v", graph)
						}
					} else if !next && (graph.Current != "" || len(graph.RecentAt) != 0 || len(graph.Edges) != 1 || graph.Edges[0].Taken) {
						t.Errorf("unrelated completion ordered the DSH signal: %+v", graph)
					}
					if !ring {
						continue
					}
					if len(graph.Visits) != 2 {
						t.Fatal("lost visits", graph.Visits)
					}
					for _, v := range graph.Visits {
						want := ms
						if next && v.ID == "1.1" {
							want++
						}
						if v.At != want || v.Tied != (!shared && !next) {
							t.Errorf("visit %s at %d tied=%v, want %d tied=%v", v.ID, v.At, v.Tied, want, !shared && !next)
						}
					}
				}
			})
		}
	}
}
