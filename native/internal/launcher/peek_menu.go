//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) peekHover(in bool) {
	if in {
		o.hover.enter(core.MouseEvent{})
	} else {
		o.hover.leave(core.MouseEvent{})
	}
}

func (o observatory) peek(cx *core.Scope, size core.Size, f orbitFrame) core.Node {
	if !o.contrast && !o.onPanel && !o.basicEffects {
		o.ink, o.muted, o.tint = core.RGB(0xf6f5f2), core.RGB(0xcedce8), core.RGB(0xffd49a)
	}
	offset := core.NewSignal(cx, core.Points(0))
	// A session log can grow without a step change. Keep hover timers and
	// scroll positions intact on those ticks.
	rows := core.NewMemoFunc(cx, func() []Project { return o.State().Projects }, func(a, b []Project) bool {
		return slices.EqualFunc(a, b, func(a, b Project) bool {
			a.Updated, b.Updated = 0, 0
			return reflect.DeepEqual(a, b)
		})
	})
	// Keep the panel under the pointer while the rows inside it change.
	listLayout := func() peekColumns { return placePeek(size, f, len(rows.Get()), 0, 0) }
	list := core.Box("flex-1 min-h-0", core.Dynamic(func(cx *core.Scope) core.Node {
		projects := rows.Get()
		layout := listLayout()
		body := core.Scroll{Style: ui.FillRest, TestID: "launcher-peek-projects"}
		for i, p := range projects {
			body.Children = append(body.Children, o.peekProject(cx, layout, p, i))
		}
		if len(projects) == 0 {
			button := o.button("standby", "添加项目", o.command("add"), o.peekGlyph(lucide.Plus, 15, o.muted), o.lettering("暂无活跃项目 · 添加项目", 13, ui.Medium, o.muted))
			button.Style.Height = core.Pt(layout.list.Size.Height - layout.head())
			body.Children = append(body.Children, button)
		}
		return core.Group{o.peekHeader(layout, len(projects)), body}
	}))
	menu := o.peekColumn(cx, "projects", list, core.Untracked(cx, listLayout), func() core.Bounds { return listLayout().list })
	// A new choice reveals the trail. A monitor refresh may update its
	// rows, but must not replay the animation or discard manual scrolling.
	trail := core.Dynamic(func(cx *core.Scope) core.Node {
		key := o.peekChoice.Get()
		if key == "" {
			return nil
		}
		position := &peekTrailPosition{offset: offset}
		reveal := peekReveal(cx, f.x > size.Width/2)
		current := core.NewMemo(cx, func() *peekTrailRows {
			projects := rows.Get()
			i := slices.IndexFunc(projects, func(p Project) bool { return p.Root == key })
			if i < 0 {
				return nil
			}
			p := projects[i]
			visits := activityVisits([]Project{p})
			ranks := visitRanks(visits, []Project{p}, false)
			slices.SortStableFunc(visits, func(a, b orbitVisit) int { return a.position - b.position })
			return &peekTrailRows{p, visits, ranks, placePeek(size, f, len(projects), len(visits), 0)}
		})
		return core.Show{When: func() bool { return current.Get() != nil }, Then: func(cx *core.Scope) core.Node {
			column := core.Box("flex-1 min-h-0", core.Dynamic(func(cx *core.Scope) core.Node {
				return o.peekTrail(cx, current.Get(), position)
			}))
			column.TestID, column.StyleFunc = "launcher-peek-trail-column", reveal
			return o.peekColumn(cx, "trail", column, current.GetUntracked().layout, func() core.Bounds { return current.Get().layout.trail })
		}}
	})
	if !o.canPreviewVisit() {
		return instrumentLayer(menu, trail)
	}
	return instrumentLayer(menu, trail, o.peekDetail(cx, size, f, offset))
}

// The orbit fixes each column's width and horizontal position. Live data
// can move or resize it vertically without replacing its hover surface.
func (o observatory) peekColumn(cx *core.Scope, id string, column core.View, layout peekColumns, bounds func() core.Bounds) core.View {
	o.hover.bindPreview(cx, &column)
	pane := o.peekPanel(id, column, layout, core.Untracked(cx, bounds))
	pane.StyleFunc = func() core.Style {
		box := bounds()
		return core.Style{Top: core.Pt(box.Origin.Y), Height: core.Pt(box.Size.Height)}
	}
	return pane
}

func (o observatory) peekGlyph(image symbol, size core.Points, tone core.Color) core.Icon {
	icon := glyph(image, size, tone)
	if !o.contrast && !o.onPanel {
		icon.Style.Filters = []core.Filter{
			core.DropShadow(core.Point{}, 1, core.RGB(0)),
			core.DropShadow(core.Point{Y: .5}, 1.5, core.RGBA(0, .9)),
		}
	}
	return icon
}

func (o observatory) peekHeader(layout peekColumns, count int) core.View {
	icon := func(id, label string, image symbol, command string) core.View {
		b := o.button(id, label, o.command(command), o.peekGlyph(image, 14, o.muted))
		b.Hint = label
		return b
	}
	toggle := o.button("pin", "", o.command("pin-preview"), core.Dynamic(func(*core.Scope) core.Node {
		if o.State().PreviewPinned {
			return o.peekGlyph(lucide.PinOff, 14, o.tint)
		}
		return o.peekGlyph(lucide.Pin, 14, o.muted)
	}))
	toggle.LabelFunc = func() string {
		if o.State().PreviewPinned {
			return "取消固定"
		}
		return "固定预览"
	}
	header := o.peekTitle(layout, "监控项目", o.tint, o.peekMeta(strconv.Itoa(count), 11), core.Box("flex-1"))
	for _, b := range []core.View{
		toggle,
		icon("anchor", "所有项目", lucide.Maximize2, "directory"),
		icon("settings", "监控设置", lucide.Settings2, "settings"),
		icon("compact", "收起", lucide.X, "compact"),
	} {
		b.Class = "w-[24px] h-[30px] rounded-full"
		header.Children = append(header.Children, b)
	}
	return header
}

func (o observatory) peekMeta(text string, size core.Points) core.Text {
	label := o.lettering(text, size, ui.Regular, o.muted)
	label.Style.FlexShrink = core.Shrink(0)
	if !o.windows || len(text) == utf8.RuneCountInString(text) {
		label.Style.FontFamily = core.FontMonospace
	}
	return label
}

func (o observatory) peekTitle(layout peekColumns, title string, tone core.Color, trailing ...core.Node) core.View {
	label := o.lettering(title, 13, ui.Semibold, o.ink)
	label.Style.LetterSpacing = .35
	rule := core.LinearGradient(90, tone, core.RGBA(0xdeedff, .30), core.Transparent)
	rule.Stops[0].At, rule.Stops[1].At = core.Pt(16), core.Pt(16)
	line := core.View{Class: "absolute left-0 right-0 bottom-0 h-[1px]", PointerEvents: core.PointerEventsNone,
		Style: core.Style{Gradients: []core.Gradient{rule}}}
	row := core.Box("flex-row items-center gap-[6px] mb-[4px] shrink-0", line, label)
	row.Style.Height = core.Pt(layout.head() - 4)
	row.Children = append(row.Children, trailing...)
	return row
}

func peekReveal(cx *core.Scope, left bool) func() core.Style {
	if cx.Env().ReduceMotion() {
		return nil
	}
	drift := core.Points(-9)
	if left {
		drift = 9
	}
	phase := core.NewSignal(cx, 0.0)
	cx.Animate(230*time.Millisecond, core.Curve{X1: .22, Y1: 1, X2: .32, Y2: 1}, phase.Set)
	return func() core.Style {
		t := phase.Get()
		return core.Style{Opacity: core.Alpha(float32(t)), Transform: core.Transform{TranslateX: drift * core.Points(1-t)}}
	}
}

// A refresh can rebuild the rows while an earlier visit is being read.
// Follow new arrivals only while the user is still at the end of this task.
type peekTrailPosition struct {
	task   visitSource
	end    core.Points
	offset *core.Signal[core.Points]
}

func (s *peekTrailPosition) scroll(p Project, end core.Points) core.Scroll {
	task := visitSource{root: p.Root, ref: p.Ref, generation: p.Generation, temporary: p.Temporary}
	start := end
	if y := s.offset.GetUntracked(); task == s.task && y < s.end {
		start = max(0, min(y, end))
	}
	s.task, s.end = task, end
	s.offset.Set(start)
	return core.Scroll{Style: ui.FillRest, TestID: "launcher-peek-trail", ContentOffset: core.Point{Y: start},
		OnScroll: func(e core.ScrollEvent) { s.offset.Set(e.Offset.Y) }}
}

type peekTrailRows struct {
	project Project
	visits  []orbitVisit
	ranks   map[orbitVisit]int
	layout  peekColumns
}

func (o observatory) peekTrail(cx *core.Scope, rows *peekTrailRows, position *peekTrailPosition) core.Node {
	p, layout, n := rows.project, rows.layout, len(rows.visits)
	header := o.peekTitle(layout, "执行轨迹", o.projectInk(p), o.peekMeta(fmt.Sprintf("%d 条", n), 11))
	if n == 0 {
		return core.Group{header, core.Box("flex-1 justify-center", o.lettering(hint(p), 12, ui.Medium, o.muted))}
	}
	scroll := position.scroll(p, max(0, core.Points(n*peekVisitRow)+layout.head()-layout.trail.Size.Height))
	for _, v := range rows.visits {
		scroll.Children = append(scroll.Children, o.peekVisitRow(cx, layout, p, v, rows.ranks[v]))
	}
	return core.Group{header, scroll}
}
