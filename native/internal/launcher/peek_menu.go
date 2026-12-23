//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) peek(cx *core.Scope, size core.Size, f orbitFrame) core.Node {
	// A session log can grow without a step change. Keep hover timers, scroll
	// positions and the open message subscription intact on those ticks.
	rows := core.NewMemoFunc(cx, func() []Project { return o.State().Projects }, func(a, b []Project) bool {
		return slices.EqualFunc(a, b, func(a, b Project) bool {
			a.Updated, b.Updated = 0, 0
			return reflect.DeepEqual(a, b)
		})
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		projects := rows.Get()
		layout := placePeek(size, f, len(projects), 0, 0)
		list := core.Box("flex-1 min-h-0", o.peekHeader(len(projects)))
		layout.shade(&list, layout.list, "projects")
		o.hover.bind(&list)
		body := core.Scroll{Style: ui.FillRest, TestID: "launcher-peek-projects"}
		for i, p := range projects {
			body.Children = append(body.Children, o.peekProject(cx, p, i))
		}
		if len(projects) == 0 {
			button := o.button("standby", "添加项目", o.command("add"), glyph(lucide.Plus, 15, o.muted), o.lettering("暂无活跃项目 · 添加项目", 13, ui.Medium, o.muted))
			button.Class = "h-[55px]"
			body.Children = append(body.Children, button)
		}
		list.Children = append(list.Children, body)
		// Keep the list mounted while a sibling column opens. In particular
		// moving off a row clears the colour without cancelling its preview.
		children := core.Dynamic(func(cx *core.Scope) core.Node {
			key := o.peekChoice.Get()
			i := slices.IndexFunc(projects, func(p Project) bool { return p.Root == key })
			if i < 0 {
				return nil
			}
			return o.peekTrail(cx, size, f, len(projects), projects[i])
		})
		return instrumentLayer(insidePeek(list, layout.list), children)
	})
}

func (o observatory) peekHeader(count int) core.View {
	header := o.peekTitle("监控项目", strconv.Itoa(count))
	expand := o.desktopIcon("anchor", "进入全桌面", lucide.Maximize2, "list")
	if o.mode.Get() == replay {
		expand = o.desktopIcon("anchor", "所有项目", lucide.Maximize2, "directory")
	}
	toggle := o.button("pin", "固定预览", func() {
		if o.pinned.GetUntracked() {
			o.pinned.Set(false)
			o.hover.peek = true
			return
		}
		o.pinPreview()
	}, core.Dynamic(func(*core.Scope) core.Node {
		if o.pinned.Get() {
			return glyph(lucide.PinOff, 14, o.tint)
		}
		return glyph(lucide.Pin, 14, o.ink)
	}))
	toggle.Label = ""
	toggle.LabelFunc = func() string {
		if o.pinned.Get() {
			return "取消固定"
		}
		return "固定预览"
	}
	for _, b := range []core.View{
		toggle,
		expand,
		o.desktopIcon("settings", "监控设置", lucide.Settings2, "settings"),
		o.desktopIcon("compact", "收起", lucide.X, "compact"),
	} {
		b.Class = "w-[26px] h-[26px] rounded-full"
		header.Children = append(header.Children, b)
	}
	return header
}

func (o observatory) peekTitle(title, meta string) core.View {
	row := core.Box("h-[36px] flex-row items-center gap-[3px]", o.lettering(title, 13, ui.Semibold, o.ink), o.lettering(meta, 11, ui.Medium, o.muted), core.Box("flex-1"))
	row.Style.Borders = core.Edges{Bottom: 1}
	row.Style.BorderColor = o.muted.Faded(.34)
	return row
}

func bindPreviewDelay(cx *core.Scope, b *core.View, delay time.Duration, show func()) {
	var stop func() bool
	cancel := func() {
		if stop != nil {
			stop()
			stop = nil
		}
	}
	cx.Cleanup(cancel)
	b.OnMouseEnter = func(core.MouseEvent) { cancel(); stop = cx.AfterFunc(delay, show) }
	b.OnMouseLeave = func(core.MouseEvent) { cancel() }
}

func (o observatory) peekProject(cx *core.Scope, p Project, i int) core.View {
	name := o.names.Get()[p.Root]
	task, stage := p.Task, p.Current
	if task == "" || p.Status == "offline" || (p.Temporary && p.Generation == "") {
		task = detail(p)
		stage = ""
	}
	if p.Status == "waiting" || stage == "" {
		stage = statusLabel(p)
	}
	label := o.orbitText(p, p.Root, name, 15, ui.Semibold, o.ink)
	label.MaxLines = 1
	summary := o.lettering(task, 12, ui.Medium, o.muted)
	summary.MaxLines = 1
	b := o.button("tag-"+strconv.Itoa(i), name+"，"+task, func() { o.enter(p.Root) },
		o.beacon(o.projectInk(p)),
		core.Box("flex-1 min-w-0 gap-[4px]", label, summary),
		o.lettering(stage, 11, ui.Medium, o.muted), glyph(lucide.ChevronRight, 12, o.muted))
	b.Class = "h-[60px] flex-row items-center px-[3px]"
	b.Style.Hover = nil
	b.Style.Borders = core.Edges{Bottom: 1}
	b.StyleFunc = func() core.Style {
		color := o.muted.Faded(.15)
		if o.orbitLit(p.Root) {
			color = o.projectInk(p)
		}
		return core.Style{BorderColor: color}
	}
	bindPreviewDelay(cx, &b, 135*time.Millisecond, func() { o.choosePeek(p.Root) })
	o.bindOrbitFocus(&b, p.Root, -1)
	return b
}

func (o observatory) peekColumn(cx *core.Scope, column core.View, box core.Bounds) core.Node {
	o.hover.bind(&column)
	phase := intro(cx, 180*time.Millisecond)
	column.StyleFunc = func() core.Style {
		t := phase()
		return core.Style{Opacity: core.Alpha(float32(t)), Transform: core.Transform{TranslateY: core.Points((1 - t) * 6)}}
	}
	return insidePeek(column, box)
}

func (o observatory) peekTrail(cx *core.Scope, size core.Size, f orbitFrame, count int, p Project) core.Node {
	visits := activityVisits([]Project{p})
	ranks := visitRanks(visits, []Project{p}, false)
	slices.SortStableFunc(visits, func(a, b orbitVisit) int { return a.position - b.position })
	n := len(visits)
	layout := placePeek(size, f, count, n, 0)
	trail := core.Box("flex-1 min-h-0", o.peekTitle("执行轨迹", fmt.Sprintf("%d 条", n)))
	layout.shade(&trail, layout.trail, "trail")
	if n == 0 {
		trail.Children = append(trail.Children, core.Box("flex-1 justify-center", o.lettering(hint(p), 12, ui.Medium, o.muted)))
		return o.peekColumn(cx, trail, layout.trail)
	}
	scroll := core.Scroll{Style: ui.FillRest, TestID: "launcher-peek-trail", ContentOffset: core.Point{Y: max(0, core.Points(n*32)+36-layout.trail.Size.Height)}}
	for _, v := range visits {
		step := p.Recent[v.position]
		rank := ranks[v]
		num := o.lettering(step.ID, 12, ui.Medium, o.muted)
		num.StyleFunc = func() core.Style {
			if o.menuFocus.Get() == (orbitTarget{p.Root, rank}) {
				return core.Style{Color: o.projectInk(p)}
			}
			return core.Style{}
		}
		title := stepTitle(step)
		b := o.button("peek-visit-"+strconv.Itoa(v.position), "查看"+title+"对话", func() { o.openVisit(p, v) }, num,
			core.Box("flex-1 min-w-0", o.lettering(title, 13, ui.Medium, o.ink)), o.lettering(visitTime(p, v.position), 11, ui.Medium, o.muted), glyph(lucide.ChevronRight, 12, o.muted))
		b.Class = "h-[32px] flex-row items-center px-[4px]"
		b.Style.Hover = nil
		b.Style.Borders, b.Style.BorderColor = core.Edges{Bottom: 1}, o.muted.Faded(.15)
		bindPreviewDelay(cx, &b, 105*time.Millisecond, func() { o.peekVisit.Set(sourceOf(p, v)) })
		o.bindOrbitFocus(&b, p.Root, rank)
		scroll.Children = append(scroll.Children, b)
	}
	trail.Children = append(trail.Children, scroll)
	detail := core.Dynamic(func(cx *core.Scope) core.Node {
		selected := o.peekVisit.Get()
		k := slices.IndexFunc(visits, func(v orbitVisit) bool { return sourceOf(p, v) == selected })
		if k < 0 {
			return nil
		}
		visit := visits[k]
		box := placePeek(size, f, count, n, k).detail
		return o.peekColumn(cx, o.peekDialogue(cx, p, visit), box)
	})
	return instrumentLayer(o.peekColumn(cx, trail, layout.trail), detail)
}

func (o observatory) peekDialogue(cx *core.Scope, p Project, v orbitVisit) core.View {
	step := p.Recent[v.position]
	header := o.peekTitle(step.ID+" "+stepTitle(step), visitTime(p, v.position))
	b := o.button("peek-open", "查看对话", func() { o.openVisit(p, v) }, o.lettering("查看对话", 12, ui.Medium, o.tint), glyph(lucide.ArrowUpRight, 13, o.tint))
	b.Class = "h-[30px] flex-row items-center"
	b.Style.JustifyContent = core.JustifyStart
	read := func() Dialogue { return Dialogue{} }
	if o.PreviewVisit != nil {
		read = o.PreviewVisit(cx, p, v.position)
	}
	messages := core.Dynamic(func(*core.Scope) core.Node {
		d := read()
		thread := core.Box("gap-[6px] pt-[6px]")
		for _, msg := range d.Messages[max(0, len(d.Messages)-2):] {
			role := activityLabel(Project{Host: d.Host}, "", "")
			if msg.Role == "user" {
				role = "用户"
			}
			line := o.lettering(msg.Text, 12, ui.Medium, o.ink)
			line.MaxLines = 3
			thread.Children = append(thread.Children, o.lettering(role, 11, ui.Semibold, o.muted), line)
		}
		if len(thread.Children) == 0 {
			note := d.Issue
			if d.Loading {
				note = "正在读取步骤对话…"
			} else if note == "" {
				note = "本轮没有可显示的对话。"
			}
			text := o.lettering(note, 12, ui.Medium, o.muted)
			text.MaxLines = 3
			thread.Children = append(thread.Children, text)
		}
		return thread
	})
	return core.Box("flex-1 min-h-0", header, core.Scroll{Style: ui.FillRest, Children: []core.Node{messages}}, b)
}
