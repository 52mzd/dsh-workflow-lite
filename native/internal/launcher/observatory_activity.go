//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type orbitVisit struct {
	project, position int
	at                int64
}

// Only rank observed visits, including returns. Do not synthesize times for legacy data.
func activityVisits(projects []Project) []orbitVisit {
	var visits []orbitVisit
	for i, p := range projects {
		if !canPreview(p) || p.Generation == "" || p.Ref == "" || p.Status == "offline" || len(p.Recent) != len(p.RecentAt) {
			continue
		}
		for j, at := range p.RecentAt {
			if at > 0 && inspectable(p, p.Recent[j].ID) {
				visits = append(visits, orbitVisit{i, j, at})
			}
		}
	}
	slices.SortStableFunc(visits, func(a, b orbitVisit) int { return cmp.Compare(b.at, a.at) })
	return visits
}

// A switch can publish a new task immediately. Only follow the click
// through to the original observation when identity and timestamp match.
func (o observatory) openVisit(p Project, v orbitVisit) {
	o.enter(p.Root)
	o.inspectVisit(p, v)
}

func (h hud) inspectVisit(p Project, v orbitVisit) {
	q := h.State().Current()
	id := p.Recent[v.position].ID
	if p.Root != q.Root || p.Ref != q.Ref || p.Generation != q.Generation || p.Temporary != q.Temporary ||
		!inspectable(q, id) {
		return
	}
	// Older hosts have no timestamps. Keep their positional navigation
	// only while the entire observed suffix is still identical.
	if len(p.RecentAt) == 0 && len(q.RecentAt) == 0 && slices.Equal(p.Recent, q.Recent) {
		h.Act("visit", strconv.Itoa(v.position))
		return
	}
	if v.at <= 0 || len(q.Recent) != len(q.RecentAt) {
		return
	}
	match := -1
	for i, at := range q.RecentAt {
		if at == v.at && q.Recent[i].ID == id {
			if match >= 0 {
				return
			}
			match = i
		}
	}
	if match >= 0 {
		h.Act("visit", strconv.Itoa(match))
	}
}

// The renderer groups the newest observations under each primary label.
// The directory and preview group by project, the task reader by step.
func visitRanks(visits []orbitVisit, projects []Project, byStep bool) map[orbitVisit]int {
	ranks := make(map[orbitVisit]int, len(visits))
	counts := make(map[string]int)
	for _, v := range visits {
		p := projects[v.project]
		key := p.Root
		if byStep {
			key = p.Recent[v.position].ID
		}
		ranks[v] = counts[key]
		counts[key]++
	}
	return ranks
}

// Keep the mounted label and its hit target stable on pointer movement.
func (o observatory) orbitText(p Project, key, text string, size core.Points, weight core.FontWeight, tone core.Color) core.Text {
	t := o.lettering(text, size, weight, tone)
	t.StyleFunc = func() core.Style {
		if !o.orbitLit(key) || o.contrast {
			return core.Style{}
		}
		ink := o.projectInk(p)
		if tone == ink {
			ink = o.ink
		}
		return core.Style{Color: ink}
	}
	return t
}

func (o observatory) caption(text, detail string) core.Node {
	label := o.lettering(text, 11, ui.Medium, o.muted)
	label.Style.LetterSpacingEm = .11
	return core.Box("flex-row gap-[10px] items-center h-[23px]", label,
		core.View{Class: "flex-1 h-[1px]", Style: core.Style{Background: o.muted.Faded(.28)}},
		o.lettering(detail, 11, ui.Medium, o.muted))
}
