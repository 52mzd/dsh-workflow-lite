//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func inspectable(p Project, id string) bool {
	return canPreview(p) && p.Ref != "" && p.Generation != "" && p.Status != "offline" && slices.ContainsFunc(p.Steps, func(s Step) bool { return s.ID == id })
}

func visitTime(p Project, i int) string {
	if i >= 0 && i < len(p.Recent) && len(p.RecentAt) == len(p.Recent) && p.RecentAt[i] > 0 {
		return time.UnixMilli(p.RecentAt[i]).Format("15:04:05")
	}
	return ""
}

func (o observatory) headline(p Project, size core.Size) core.Node {
	title := p.Task
	if title == "" {
		title = o.names.Get()[p.Root]
	}
	if title == "" {
		title = "等待活跃会话"
	}
	step := stageLabel(p, true)
	if step == "" {
		step = hint(p)
	}
	if p.Root == "" {
		step = "开始 Codex 或 DSH 对话后自动显示"
	}
	name := o.orbitText(p, p.Root, title, min(32, size.Width*.021), ui.Semibold, o.ink)
	name.TestID = "launcher-name"
	name.MaxLines = 2
	name.AdjustsFontSizeToFit, name.MinimumFontScale = true, .75
	b := o.button("now", "查看当前项目", func() {
		if p.Root == "" {
			o.Act("directory", "")
			return
		}
		o.enter(p.Root)
	}, name, glyph(lucide.ArrowUpRight, 17, o.tint))
	b.Class = "h-[62px] rounded-[12px]"
	b.Style.JustifyContent = core.JustifyStart
	o.bindOrbitFocus(&b, p.Root, -1)
	divider := core.View{Class: "flex-1 h-[1px]", Style: core.Style{Background: o.muted.Faded(.4)}}
	label := core.Box("flex-row gap-[12px] items-center", o.lettering("NOW", 12, ui.Medium, o.muted), divider, o.orbitText(p, p.Root, o.names.Get()[p.Root], 13, ui.Medium, o.muted))
	return core.Box("gap-[6px]", label, b, o.lettering(activityLabel(p, "", step), 15, ui.Medium, o.live))
}

type flowCursor struct{ from, to string }

// The host clears Current between actions. A deliberate visit selection
// takes priority over the latest real arrival, including repeated reviews.
func flowPosition(p Project, d Dialogue) flowCursor {
	id, pos := focusStep(p).ID, len(p.Recent)-1
	if d.StepID != "" {
		id, pos = d.StepID, -1
		if d.At > 0 && len(p.RecentAt) == len(p.Recent) {
			for i, at := range p.RecentAt {
				if at == d.At && p.Recent[i].ID == id {
					if pos >= 0 {
						return flowCursor{to: id}
					}
					pos = i
				}
			}
		}
	}
	if pos > 0 && p.Recent[pos].ID == id {
		return flowCursor{p.Recent[pos-1].ID, id}
	}
	return flowCursor{to: id}
}

// Both the project index and the reader flank the same disc. Clamp the gap
// on ultrawide displays so the two columns still read as part of the ring.
func folioBounds(size core.Size, f orbitFrame, margin core.Points) (left, right, top, width, height core.Points) {
	width = min(334, f.x-f.d/2-margin-26)
	left = max(margin, f.x-f.d/2-width-56)
	height = min(size.Height-146, 744)
	top = (size.Height-height)/2 + 8
	right = size.Width - left - width
	return
}

// Both columns stay mounted while opening a conversation. The graph sheet
// can replace the left overview without replacing the right-hand reader.
func (o observatory) replayPanels(size core.Size, f orbitFrame, margin core.Points) core.Node {
	margin, right, top, width, height := folioBounds(size, f, margin)
	return core.Show{When: func() bool {
		page := o.menu.shown.Get()
		return page == "list" || page == "dialogue" || page == "graph"
	}, Then: func(cx *core.Scope) core.Node {
		left := core.Show{When: func() bool { return o.menu.shown.Get() != "graph" }, Then: func(*core.Scope) core.Node {
			return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
				return core.Dynamic(func(cx *core.Scope) core.Node {
					cursor := core.NewMemo(cx, func() flowCursor {
						var selected Dialogue
						if o.menu.shown.Get() == "dialogue" {
							selected = o.State().Dialogue
						}
						return flowPosition(p, selected)
					})
					return core.Dynamic(func(*core.Scope) core.Node {
						return o.replayOverview(p, cursor.Get(), f, margin, top, width, height, right)
					})
				})
			})
		}}
		return instrumentLayer(left, place(o.replayReader(cx), right, top, width, height))
	}}
}

const (
	flowHeading = 94
	flowPitch   = 60
	flowHeight  = 34
	flowGutter  = 28
)

func (o observatory) replayOverview(p Project, cursor flowCursor, f orbitFrame, x, y, w, h, right core.Points) core.Node {
	title := o.names.Get()[p.Root]
	if p.Root == "" {
		title = "等待活跃会话"
	}
	name := o.lettering(title, min(25, w*.084), ui.Semibold, o.ink)
	name.TestID = "launcher-name"
	status := o.lettering(activityLabel(p, statusLabel(p), ""), 12, ui.Medium, o.muted)
	status.TestID = "launcher-status"
	root := instrumentLayer()
	if p.Root != "" && !p.Temporary {
		root.Children = append(root.Children, place(o.footer(), x, y+h-50, w, 50))
	} else if p.Temporary {
		status.Content += "  ·  临时项目 · 只读"
	}
	if !canPreview(p) || p.Temporary && p.Generation == "" {
		body := o.lettering(hint(p), 14, ui.Medium, o.muted)
		body.MaxLines = 0
		root.Children = append(root.Children, place(core.Box("gap-[16px]", name, status, body), x, f.y-48, w, 128))
		return root
	}
	count := o.lettering(completion(p).label(), 12, ui.Medium, o.muted)
	count.TestID = "launcher-arc-count"
	graph := o.button("graph", "查看流程图", o.command("graph"), glyph(lucide.Maximize2, 13, o.tint), o.lettering("展开画布", 12, ui.Medium, o.tint))
	graph.Class = "h-[32px] px-[4px]"
	flow := core.Box("h-[38px] flex-row items-center gap-[8px]", o.lettering("流程图", 13, ui.Semibold, o.ink), count, core.Box("flex-1"), graph)
	flow.Style.Borders, flow.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
	heading := core.Box("flex-1 justify-between", name, status, flow)
	root.Children = append(root.Children, place(heading, x, y, w, flowHeading))
	steps := previewSteps(p)
	top, height := y+flowHeading, min(h-flowHeading-54, core.Points(len(steps)*flowPitch))
	frame := core.Size{Width: w, Height: core.Points(len(steps) * flowPitch)}
	index := make(map[string]int, len(steps))
	for i, step := range steps {
		index[step.ID] = i
	}
	layer := core.View{PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Width: core.Pt(w), Height: core.Pt(frame.Height)}}
	layer.Children = append(layer.Children, o.flowLinks(p, index), o.flowStreaks(p, index, cursor, float32(w)))
	for i, step := range steps {
		tone := o.ink
		if step.ID == cursor.to {
			tone = o.projectInk(p)
		}
		text := step.ID + " " + stepTitle(step)
		label := o.orbitText(p, step.ID, text, 13, ui.Semibold, tone)
		label.TestID = "launcher-flow-title-" + step.ID
		label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .8
		state, _ := darkGraph.state(displayStep(p, step))
		b := o.button("flow-step-"+step.ID, "查看"+text+"对话", func() { o.Act("step", step.ID) },
			core.Box("flex-1 min-w-0", label), o.lettering(state, 11, ui.Medium, o.muted))
		b.Class, b.Hint = "flex-1 px-[7px] rounded-[6px]", text+" · "+state
		b.Style.Background = o.sheet.Faded(.17)
		b.Style.Borders, b.Style.BorderColor = core.All(1), o.muted.Faded(.22)
		if step.ID == cursor.to {
			b.Style.BorderColor = o.projectInk(p).Faded(.55)
		}
		b.Disabled = func() bool { return !inspectable(p, step.ID) }
		o.bindOrbitFocus(&b, step.ID, -1)
		layer.Children = append(layer.Children, place(b, flowGutter, core.Points(i*flowPitch)+(flowPitch-flowHeight)/2, w-2*flowGutter, flowHeight))
	}

	// A short guide has no scroll view over the transparent gaps. A long
	// guide initially centres the current step and tracks it while scrolling.
	root.Children = append(root.Children, core.Dynamic(func(cx *core.Scope) core.Node {
		active, found := index[cursor.to]
		center := core.Points(active*flowPitch + flowPitch/2)
		start := min(frame.Height-height, max(0, center-height/2))
		offset := core.NewSignal(cx, start)
		var diagram core.Node = layer
		if frame.Height > height {
			diagram = core.Scroll{TestID: "launcher-flow-scroll", ContentOffset: core.Point{Y: start},
				OnScroll: func(e core.ScrollEvent) { offset.Set(e.Offset.Y) },
				Style:    ui.FillRest, Children: []core.Node{layer}}
		}
		view := instrumentLayer(place(diagram, x, top, w, height))
		if found && cursor.to != "" && p.Status != "offline" {
			view.Children = append(view.Children, o.refraction(p, cursor.to, f, func() core.Point {
				visible := center - offset.Get()
				if visible < 0 || visible > height {
					return core.Point{}
				}
				return core.Point{X: x + w + 5, Y: top + visible}
			}, func() core.Point { return core.Point{X: right - 10, Y: y + 18} }))
		}
		return view
	}))
	return root
}

// Use only the host's projected edges. A backward edge needs a separate
// outer lane, including the return to an earlier review.
func flowPath(width float32, from, to int) []point {
	right := width - flowGutter
	start, end := float32(from*flowPitch+flowPitch/2), float32(to*flowPitch+flowPitch/2)
	lane, across := float32(16), end-26
	if to <= from {
		lane, across = 24, end+22
	}
	return []point{{right, start}, {right + lane, start}, {right + lane, across}, {flowGutter - lane, across}, {flowGutter - lane, end}, {flowGutter, end}}
}

func (o observatory) flowLinks(p Project, index map[string]int) core.Canvas {
	return core.Canvas{Class: "absolute inset-0", TestID: "launcher-flow-links", Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, size core.Size) {
			right := float32(size.Width) - flowGutter
			for _, edge := range p.Edges {
				from, a := index[edge.From]
				to, b := index[edge.To]
				if !a || !b {
					continue
				}
				tone := o.muted.Faded(.4)
				if edge.Taken {
					tone = o.projectInk(p).Faded(.78)
				}
				arrow(d, flowPath(float32(size.Width), from, to), tone, edge.Taken)
			}
			for i := range len(index) {
				y := float32(i*flowPitch + flowPitch/2)
				d.SetStrokeColor(o.muted).SetLineWidth(1.2).BeginPath().Ellipse(flowGutter, y, 2.5, 2.5).Stroke()
				d.SetFillColor(o.muted).BeginPath().Rect(right-2, y-2, 4, 4).Fill()
			}
		}}
}
