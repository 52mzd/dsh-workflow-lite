//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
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

type flowSelection struct {
	flowCursor
	position int
	at       int64
	reading  bool
}

// The host clears Current between actions. Keep the last observed arrival
// unless the user picked an exact visit, including a return to a review.
func selectedFlow(p Project, d Dialogue) flowSelection {
	id, at := d.StepID, d.At
	if id == "" {
		id = focusStep(p).ID
	}
	s := flowSelection{flowCursor: flowCursor{to: id}, position: -1, reading: d.StepID != ""}
	pos := -1
	if d.StepID == "" {
		last := len(p.Recent) - 1
		if last < 0 || p.Recent[last].ID != id {
			return s
		}
		if len(p.RecentAt) == 0 {
			pos = last // Older hosts supply only the ordered live trail.
		} else if len(p.RecentAt) == len(p.Recent) {
			at = p.RecentAt[last]
		}
	}
	if at > 0 && len(p.RecentAt) == len(p.Recent) {
		for i, t := range p.RecentAt {
			if t == at && p.Recent[i].ID == id {
				if pos >= 0 {
					return s
				}
				pos = i
			}
		}
		if pos >= 0 {
			s.at = at
		}
	}
	s.position = pos
	if pos > 0 {
		s.from = p.Recent[pos-1].ID
	}
	return s
}

func flowPosition(p Project, d Dialogue) flowCursor { return selectedFlow(p, d).flowCursor }

func replayMargin(w core.Points) core.Points { return min(88, max(24, w*.0365)) }

// Align both columns with the disc even on ultrawide desktops. The reader
// starts just below the breadcrumb, along the map controls.
func folioBounds(size core.Size, f orbitFrame, margin core.Points) (left, right, top, width, height core.Points) {
	width = min(max(232, size.Width*.215), 360, f.x-f.d/2-margin-30)
	left = max(margin, f.x-f.d/2-width-60)
	height = min(size.Height-144, size.Height*.69, 710)
	top = size.Height*.55 - height/2
	right = size.Width - left - width
	return
}

// Navigation, title, actions and the map share one origin, even on a desktop
// much wider than the orbit. The reader survives step and tab changes.
func (o observatory) replayPanels(size core.Size, f orbitFrame, margin core.Points) core.Node {
	return core.Show{When: func() bool {
		page := o.menu.shown.Get()
		return page == "list" || page == "dialogue" || (page == "graph" && o.Canvas == nil)
	}, Then: func(cx *core.Scope) core.Node {
		panel := o.panelInk(cx)
		x, right, top, w, h := folioBounds(size, f, margin)
		if panel.onPanel {
			// Match the map and reader origins without moving the ring or
			// changing the available width used by Workflow Lite's paths.
			h = panel.mapHeight(size)
			top = (size.Height - h) / 2
		}
		left := core.Show{When: func() bool { return o.menu.shown.Get() != "graph" }, Then: func(cx *core.Scope) core.Node {
			// A new project gets an entrance. Refreshing the same project or
			// inspecting an earlier visit doesn't replay the entire workflow.
			type subject struct {
				root, ref, generation    string
				temporary, bound, paused bool
			}
			identity := core.NewMemo(cx, func() subject {
				p := o.State().Current()
				return subject{p.Root, p.Ref, p.Generation, p.Temporary, canPreview(p) && (!p.Temporary || p.Generation != ""), p.Paused || p.Status == "offline"}
			})
			return core.Dynamic(func(cx *core.Scope) core.Node {
				key := identity.Get()
				entry := intro(cx, 290*time.Millisecond)
				offset := core.NewSignal(cx, core.Points(0))
				var motion *flowMotion
				if key.bound {
					p := core.Untracked(cx, o.State).Current()
					motion = newFlowMotion(cx, len(p.Steps), len(p.Edges), key.paused)
				}
				content := workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
					return core.Dynamic(func(cx *core.Scope) core.Node {
						return panel.projectFolio(cx, p, size, f, x, w, right, top, motion, offset)
					})
				})
				layer := instrumentLayer(content)
				layer.StyleFunc = func() core.Style {
					t := entry()
					return core.Style{Opacity: core.Alpha(float32(t)), Transform: core.Transform{TranslateX: core.Points(-13 * (1 - t))}}
				}
				return layer
			})
		}}
		return instrumentLayer(left, panel.replayReader(cx, size, right, top, w, h))
	}}
}

func (o observatory) mapHeight(size core.Size) core.Points {
	margin := core.Points(67)
	if o.onPanel {
		margin = 84 // Leave the header and mode controls clear of the inset.
	}
	return min(size.Height-2*margin, 820)
}

// Keep the return target compact. The rest of the title line must pass
// pointer events through to the desktop.
func (o observatory) folioTitle(p Project, size core.Size) core.View {
	serial := o.lettering("", 11, ui.Medium, o.muted)
	serial.ContentFunc = func() string {
		s := o.State()
		if p.Root == "" || s.Selected < 0 {
			return ""
		}
		return fmt.Sprintf("/  %02d", s.Selected+1)
	}
	back := o.button("directory", "所有项目", o.command("directory"), glyph(lucide.ArrowLeft, 14, o.muted), o.lettering("所有项目", 12, ui.Medium, o.muted), serial)
	back.Class = "self-start h-[26px] rounded-[5px]"
	back.Style.JustifyContent = core.JustifyStart
	title := o.names.Get()[p.Root]
	if p.Root == "" {
		title = "等待活跃会话"
	}
	name := o.lettering(title, min(25, max(19, size.Width*.0155)), ui.Semibold, o.ink)
	name.TestID = "launcher-name"
	name.AdjustsFontSizeToFit, name.MinimumFontScale = true, .72
	name.Style.LetterSpacingEm = -.018
	name.Style.LineHeight = 32
	header := core.Box("gap-[11px]", back, name)
	header.PointerEvents = core.PointerEventsBoxNone
	return header
}

func (o observatory) projectFolio(cx *core.Scope, p Project, size core.Size, f orbitFrame, x, w, right, top core.Points, motion *flowMotion, offset *core.Signal[core.Points]) core.Node {
	const heading = 69 // 26pt link, 11pt gap, 32pt name
	const flowHeading = heading + 5 + 38 + 10
	root := instrumentLayer()
	footer := core.Points(0)
	if p.Root != "" && !p.Temporary {
		footer = 58
	}
	height := o.mapHeight(size)
	title := o.folioTitle(p, size)
	if motion == nil || !canPreview(p) {
		status := o.lettering(activityLabel(p, statusLabel(p), ""), 12, ui.Medium, o.muted)
		status.TestID = "launcher-status"
		if p.Temporary {
			status.Content += "  ·  临时项目 · 只读"
		}
		body := o.lettering(hint(p), 14, ui.Medium, o.muted)
		if p.Root == "" {
			body.Content = "开始 Codex 或 DSH 对话后自动显示"
		}
		body.TestID, body.MaxLines = "launcher-hint", 2
		body.Style.LineHeight = 21
		column := core.Box("gap-[14px]", title, status, body)
		column.PointerEvents = core.PointerEventsBoxNone
		if footer > 0 {
			column.Children = append(column.Children, o.projectTools())
		}
		return place(core.Box("flex-1 justify-center", o.folio(column, "flow")), x, size.Height/2-135, w, 270)
	}
	m := layoutFlow(p, w, size.Height)
	visible := min(m.height, height-flowHeading-footer)
	y := (size.Height - height) / 2
	if o.onPanel {
		// The map is a single material, including controls but excluding the
		// projected leader. Short tasks stop at their last actual row.
		back := place(nil, x, y, w, flowHeading+visible+footer)
		root.Children = append(root.Children, o.folio(back, "flow"))
	}
	root.Children = append(root.Children, place(title, x, y, w, heading), place(o.flowTools(p, motion), x, y+heading+5, w, 38))
	if footer > 0 {
		root.Children = append(root.Children, place(o.projectTools(), x, y+flowHeading+visible+8, w, 50))
	}
	selected := core.NewMemo(cx, func() flowSelection {
		var d Dialogue
		if o.menu.shown.Get() == "dialogue" {
			d = o.State().Dialogue
		}
		return selectedFlow(p, d)
	})
	root.Children = append(root.Children, core.Dynamic(func(cx *core.Scope) core.Node {
		sel := selected.Get()
		return o.flowChart(p, m, sel, motion, offset, f, x, y+flowHeading, right, top, visible)
	}))
	return root
}

func (o observatory) projectTools() core.View {
	tools := core.Box("h-[50px]", o.footer())
	tools.TestID = "launcher-project-tools"
	tools.PointerEvents = core.PointerEventsBoxNone
	return tools
}

func (o observatory) flowTools(p Project, motion *flowMotion) core.View {
	count := o.lettering(completion(p).label(), 11, ui.Medium, o.muted)
	count.TestID = "launcher-arc-count"
	count.Hint = fmt.Sprintf("共 %d 步", len(p.Steps))
	redraw := o.button("flow-redraw", "重画流程连线", motion.redraw, glyph(lucide.RotateCw, 13, o.muted))
	redraw.Class = "h-[30px] w-[30px] rounded-[6px]"
	redraw.Hint = "重画流程连线"
	redraw.Disabled = func() bool { return motion.still }
	target := "展开画布"
	if o.Canvas != nil {
		target = "原版画布"
		count.Content, count.Hint = fmt.Sprintf("%d 步", len(p.Steps)), "已完成 "+completion(p).label()
	}
	expand := o.button("graph", "查看流程图", o.command("graph"), glyph(lucide.Maximize2, 13, o.tint), o.lettering(target, 12, ui.Medium, o.tint))
	expand.Class = "h-[30px] rounded-[6px]"
	if o.onPanel {
		expand.Class = "h-[28px] px-[8px] rounded-full"
		expand.Style.Background = o.tint.Faded(.10)
		count.Style.FontFeatures = map[string]int{"tnum": 1}
	}
	tools := core.Box("flex-1 flex-row items-center gap-[6px]", o.lettering("流程图", 13, ui.Semibold, o.ink), count, core.Box("flex-1"), redraw, expand)
	tools.Style.Borders, tools.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
	tools.PointerEvents = core.PointerEventsBoxNone
	return tools
}
