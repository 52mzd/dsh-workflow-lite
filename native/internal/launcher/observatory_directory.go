//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	indexHeader = 90
	indexPitch  = 66
	indexTools  = 44
)

// The index is a peer of the task reader, not a sheet over it. Only a list
// longer than the available space should acquire a scroll hit region.
func (o observatory) directory(cx *core.Scope, size core.Size, f orbitFrame, margin core.Points) core.Node {
	// The index flanks the equator. Keep it narrower than the task reader
	// without changing the disc's frame.
	width := min(328, max(218, size.Width*.181), f.x-f.d/2-margin-30)
	left := max(margin, f.x-f.d/2-width-60)
	right := size.Width - left - width
	height := min(size.Height-146, 744)
	top := (size.Height - height) / 2
	count := core.NewMemo(cx, func() int { return len(o.State().Projects) })
	selected := core.NewMemo(cx, func() int { return o.State().Selected })
	dock := core.NewSignal(cx, core.Points(0))
	trail := core.NewSignal(cx, "")
	now := workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			return o.directoryNow(cx, p, width, height, dock, trail)
		})
	})
	index := core.Dynamic(func(cx *core.Scope) core.Node {
		n := count.Get()
		content := core.Points(max(n, 1) * indexPitch)
		visible := min(height-indexHeader-indexTools, content)
		h := indexHeader + visible + indexTools
		y := top + (height-h)/2
		offset := core.NewSignal(cx, core.Points(0))
		rows := core.Each(func() []Project { return o.State().Projects }, func(p Project) string { return p.Root }, o.indexRow)
		var body core.Node = rows
		if content > visible {
			body = core.Scroll{
				TestID: "launcher-projects-scroll", AnchorContent: true, Style: core.Style{Height: core.Pt(visible)},
				OnScroll: func(e core.ScrollEvent) { offset.Set(e.Offset.Y) }, Children: []core.Node{rows},
			}
		} else if n == 0 {
			body = core.Box("h-[66px] justify-center", o.lettering("暂无活跃项目", 14, ui.Medium, o.muted))
		}
		label := o.lettering("PROJECT INDEX", 11, ui.Medium, o.muted)
		label.Style.LetterSpacingEm = .12
		total := o.lettering(fmt.Sprintf("%02d", n), 12, ui.Medium, o.muted)
		header := core.Box("h-[90px] gap-[14px]",
			core.Box("flex-row items-center h-[20px]", label, core.Box("flex-1"), total),
			o.lettering("监控项目", min(25, max(19, size.Width*.0155)), ui.Semibold, o.ink))
		manage := o.button("projects", "项目管理", o.command("projects"), glyph(lucide.Folders, 14, o.muted), o.lettering("项目管理", 12, ui.Medium, o.muted))
		manage.Class = "h-[36px]"
		manage.Style.Hover = nil
		close := o.desktopIcon("list", "返回上一个视图", lucide.X, "list")
		close.Class = "w-[32px] h-[32px] rounded-full"
		tools := core.Box("h-[44px] flex-row items-center", manage, core.Box("flex-1"), close)
		column := core.Box("flex-1 min-h-0", header, body, tools)
		column.TestID, column.OnFileDrop = "launcher-directory-index", o.Drop
		if content <= visible {
			// Keep the short list transparent between its actual hit targets.
			column.PointerEvents = core.PointerEventsBoxNone
		}
		leader := core.Dynamic(func(*core.Scope) core.Node {
			i := selected.Get()
			if i < 0 || i >= n {
				return nil
			}
			p := o.State().Current()
			return o.refraction(p, p.Root, f, func() core.Point {
				center := core.Points(i*indexPitch+indexPitch/2) - offset.Get()
				if center < 0 || center > visible {
					return core.Point{}
				}
				return core.Point{X: left + width + 5, Y: y + indexHeader + center}
			}, func() core.Point {
				if dock.Get() <= 0 {
					return core.Point{}
				}
				return core.Point{X: right - 10, Y: top + dock.Get()}
			})
		})
		return instrumentLayer(place(o.folio(column, "index"), left, y, width, h), leader)
	})
	phase := intro(cx, 210*time.Millisecond)
	root := instrumentLayer(index, place(now, right, top, width, height))
	root.StyleFunc = func() core.Style {
		return core.Style{Opacity: core.Alpha(float32(phase())), Transform: core.Transform{TranslateY: core.Points(6 * (1 - phase()))}}
	}
	return root
}

// Keep each row and its hover owner keyed by root across live updates.
func (o observatory) indexRow(cx *core.Scope, item func() Project, index func() int) core.Node {
	p := core.Untracked(cx, item)
	name := o.orbitText(p, p.Root, "", 15, ui.Semibold, o.ink)
	name.ContentFunc = func() string { return o.names.Get()[p.Root] }
	name.TestIDFunc = func() string { return fmt.Sprintf("launcher-index-name-%d", index()) }
	summary := o.lettering("", 12, ui.Medium, o.muted)
	summary.ContentFunc = func() string {
		current := item()
		if current.Status == "chat" || current.Status == "uninitialized" {
			return activityLabel(current, "", detail(current))
		}
		return detail(current)
	}
	name.MaxLines, summary.MaxLines = 1, 1
	row := o.button("", "", func() { o.enter(p.Root) },
		core.Box("flex-1 min-w-0 gap-[4px]", name, summary), glyph(lucide.ChevronRight, 14, o.muted))
	row.TestID = ""
	row.TestIDFunc = func() string { return fmt.Sprintf("launcher-project-%d", index()) }
	row.LabelFunc = func() string { return name.ContentFunc() + "，" + summary.ContentFunc() }
	row.Class = "shrink-0"
	row.Style.Height, row.Style.Hover = core.Pt(indexPitch), nil
	row.Selected = func() bool { return index() == o.State().Selected }
	row.Ref = &core.Ref{}
	row.Children = append(row.Children, core.Show{When: row.Selected, Then: func(*core.Scope) core.Node {
		row.Ref.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
		return nil
	}})
	o.bindOrbitFocus(&row, p.Root, -1)
	return row
}
