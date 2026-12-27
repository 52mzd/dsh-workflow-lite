//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type Graph struct {
	Canvas  json.RawMessage `json:"-"` // available only via the separate read-only workflow request
	Steps   []Step          `json:"steps"`
	Edges   []Edge          `json:"edges"`
	Visits  []Visit         `json:"visits"`
	Current string          `json:"current"`
}

type Step struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Inferred bool   `json:"inferred"`
	Recorded bool   `json:"recorded"`
	Via      string `json:"via,omitempty"`
}

type Edge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Taken bool   `json:"taken"`
	When  string `json:"when,omitempty"`
}

type Visit struct {
	ID          string `json:"id"`
	ManagedHost string `json:"-"`
	Key         string `json:"-"` // local conversation lookup only
	Kind        string `json:"kind"`
	At          int64  `json:"at"`
	Tied        bool   `json:"tied,omitempty"`
}

func (db *Service) projectGraph(ctx context.Context, root string, entry follow.Entry, rows []upstream.Session, live bool) (Graph, error) {
	if !filepath.IsAbs(root) || entry.Generation == "" || entry.Ref == "" {
		return Graph{}, missing
	}
	args, _ := json.Marshal(map[string]any{"ring": true, "ref": entry.Ref, "generation": entry.Generation, "live": live && !entry.Archived && entry.Status != "completed"})
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req := upstream.Request{Method: "launcher", Root: root, Roots: []string{root}, Sessions: rows, Args: args}
	raw, err := db.host.Call(ctx, req)
	if err != nil {
		return Graph{}, unavailable
	}
	// Session keys travel only through the helper pipe. Never return an arbitrary
	// key or bind a projection-only entry to a conversation.
	var result struct {
		Graph
		Canvas json.RawMessage `json:"canvas"`
		Owners []string        `json:"owners"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Steps == nil || len(result.Owners) != len(result.Visits) || len(result.Canvas) == 0 || result.Canvas[0] != '{' {
		return Graph{}, unavailable
	}
	result.Graph.Canvas = result.Canvas
	keys := make(map[string]bool, len(rows))
	type phase struct {
		id string
		at int64
	}
	var managedKey string
	verified := map[phase]string{}
	for _, r := range rows {
		if r.Cwd != root || len(r.External) == 0 || r.Task != filepath.Base(entry.Ref) {
			continue
		}
		if r.ID == "managed:"+entry.Generation && client.SupportsRelay(r.Host) {
			// follow.ts uses host + "_" + row.id for an aggregate report.
			// Match the exact completion, not just the report's latest host.
			managedKey = r.Host + "_" + r.ID
			for _, p := range r.Managed {
				verified[phase{p.ID, p.At}] = p.Host
			}
			continue
		}
		session, ok := strings.CutPrefix(r.ID, "external:"+r.Host+"_")
		if !ok {
			continue
		}
		if key, err := follow.ObservedKey(r.Host, session); err == nil {
			keys[key] = true
		}
	}
	for i, key := range result.Owners {
		if i > 0 && result.Visits[i].At < result.Visits[i-1].At {
			return Graph{}, unavailable
		}
		v := &result.Visits[i]
		if keys[key] {
			v.Key = key
		} else if key != "" && key == managedKey && v.Kind == "phase" {
			v.ManagedHost = verified[phase{v.ID, v.At}]
		}
	}
	return result.Graph, nil
}
