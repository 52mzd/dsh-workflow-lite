//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const activityMinutes = 16

type orbitVisit struct {
	project, position int
	at                int64
}

// Both readouts share the same time axis. Respect the host's observed
// visits only, including returns, with no synthesized times for legacy data.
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

func (o observatory) inspectVisit(p Project, v orbitVisit) {
	q := o.State().Current()
	id := p.Recent[v.position].ID
	if p.Root != q.Root || p.Ref != q.Ref || p.Generation != q.Generation || p.Temporary != q.Temporary ||
		!inspectable(q, id) {
		return
	}
	// Older hosts have no timestamps. Keep their positional navigation
	// only while the entire observed suffix is still identical.
	if len(p.RecentAt) == 0 && len(q.RecentAt) == 0 && slices.Equal(p.Recent, q.Recent) {
		o.Act("visit", strconv.Itoa(v.position))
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
		o.Act("visit", strconv.Itoa(match))
	}
}

// The renderer groups the newest observations under each primary label.
// Atlas labels name projects, while replay labels name steps within one project.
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
		return core.Style{Color: ink, TextShadowColor: o.projectInk(p).Faded(.8), TextShadowRadius: 4}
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

func (o observatory) signals(size core.Size) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		projects := o.State().Projects
		if len(projects) == 0 {
			return nil
		}
		names := o.names.Get()
		visits := activityVisits(projects)
		ranks := visitRanks(visits, projects, false)
		feed := core.Box("px-[5px]", o.caption("SIGNAL FEED", "最近执行"))
		if len(visits) == 0 {
			feed.Children = append(feed.Children, o.lettering("暂无执行记录", 12, ui.Medium, o.muted))
		}
		for i, v := range visits[:min(3, len(visits))] {
			p := projects[v.project]
			tone := o.projectInk(p)
			step := p.Recent[v.position]
			title := step.ID + " " + stepTitle(step)
			name := names[p.Root]
			at := visitTime(p, v.position)
			b := o.button("signal-"+strconv.Itoa(i), name+" · "+title+" · "+at, func() { o.openVisit(p, v) },
				core.Box("w-[62px]", o.lettering(at, 12, ui.Medium, o.muted)),
				core.Box("w-[80px]", o.orbitText(p, p.Root, name, 12, ui.Semibold, tone)),
				core.Box("flex-1 min-w-0", o.orbitText(p, p.Root, title, 12, ui.Medium, o.ink)))
			o.bindOrbitFocus(&b, p.Root, ranks[v])
			b.Class = "h-[22px] rounded-[6px]"
			b.Hint = b.Label
			feed.Children = append(feed.Children, b)
		}
		// The last column ends at the latest recorded visit. For a busy
		// minute, expose its latest visit with the exact time in the hint.
		grid := core.Box("", o.caption("ACTIVITY", "执行分布 · 16 分钟"))
		for i, p := range projects[:min(len(projects), 6)] {
			tone := o.projectInk(p)
			name := names[p.Root]
			project := o.button("activity-project-"+strconv.Itoa(i), name, func() { o.enter(p.Root) }, o.orbitText(p, p.Root, name, 11, ui.Medium, tone))
			o.bindOrbitFocus(&project, p.Root, -1)
			project.Class = "w-[79px] h-[15px] rounded-[5px]"
			project.Style.JustifyContent = core.JustifyStart
			row := core.Box("flex-row items-center", project)
			var cells [activityMinutes]orbitVisit
			for _, v := range visits {
				bin := (visits[0].at - v.at) / time.Minute.Milliseconds()
				if bin >= activityMinutes {
					break
				}
				if v.project != i {
					continue
				}
				cell := &cells[activityMinutes-bin-1]
				if cell.at == 0 {
					*cell = v
				}
			}
			for j, v := range cells {
				dot := core.View{Class: "w-[9px] h-[9px] rounded-[1px]", Style: core.Style{Background: o.muted.Faded(.24), BorderColor: o.sheet.Faded(.38), BorderWidth: .7, PointerEvents: core.PointerEventsNone}}
				if v.at == 0 {
					row.Children = append(row.Children, core.Box("w-[12px] h-[15px] items-center justify-center", dot))
					continue
				}
				dot.Style.Background = tone
				step := p.Recent[v.position]
				label := name + " · " + step.ID + " " + stepTitle(step) + " · " + visitTime(p, v.position)
				b := o.button(fmt.Sprintf("activity-%d-%d", i, j), label, func() { o.openVisit(p, v) }, dot)
				o.bindOrbitFocus(&b, p.Root, ranks[v])
				b.Class = "w-[12px] h-[15px]"
				b.Hint = b.Label
				row.Children = append(row.Children, b)
			}
			grid.Children = append(grid.Children, row)
		}
		return instrumentLayer(place(core.Box("flex-1 justify-end", feed), size.Width*.034, size.Height-120, min(330, size.Width*.25), 97),
			place(core.Box("flex-1 justify-end", grid), size.Width*.966-271, size.Height-138, 271, 115))
	})
}
