//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Bind the document subscription to the authorized task, independently of
// the changing step, hover and dialogue. No document goes to the WebView.
func (o observatory) replayReader(cx *core.Scope) core.Node {
	project := core.NewMemoFunc(cx, func() Project { return o.State().Current() }, func(a, b Project) bool {
		return a.Root == b.Root && a.Ref == b.Ref && a.Generation == b.Generation &&
			a.Temporary == b.Temporary && (a.Status == "offline") == (b.Status == "offline") && canPreview(a) == canPreview(b)
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		p := project.Get()
		if !canPreview(p) || p.Temporary && p.Generation == "" {
			return nil
		}
		var docs func() []TaskDocument
		if o.Documents != nil && p.Ref != "" && p.Generation != "" && p.Status != "offline" {
			docs = core.NewMemoFunc(cx, o.Documents(cx, p), slices.Equal[[]TaskDocument]).Get
		}
		tab := core.NewSignal(cx, "docs")
		selectedStep := core.NewMemo(cx, func() string { return o.State().Dialogue.StepID })
		file := core.NewSignal(cx, 0)
		return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				active := tab.Get()
				if o.menu.shown.Get() == "dialogue" {
					active = "dialogue"
				}
				step := focusStep(p)
				title := stageLabel(p, true)
				if active == "dialogue" {
					stepID := selectedStep.Get()
					if i := slices.IndexFunc(p.Steps, func(s Step) bool { return s.ID == stepID }); i >= 0 {
						step = p.Steps[i]
						title = step.ID + " " + stepTitle(step)
					}
				}
				if title == "" {
					title = hint(p)
				}
				current := o.button("callout", title, func() { o.Act("step", step.ID) },
					o.orbitText(p, step.ID, title, 17, ui.Semibold, o.projectInk(p)))
				current.Class = "flex-1 min-w-0 h-[36px]"
				current.Style.JustifyContent = core.JustifyStart
				current.Disabled = func() bool { return !inspectable(p, step.ID) }
				o.bindOrbitFocus(&current, step.ID, -1)
				head := core.Box("flex-row items-center h-[36px]", current)
				if active == "dialogue" {
					back := o.desktopIcon("back", "返回", lucide.ArrowLeft, "back")
					back.Class = "w-[34px] h-[34px] rounded-full"
					head.Children = append(head.Children, back)
				}
				tabs := core.Box("h-[40px] flex-row items-center justify-between")
				tabs.Style.Borders, tabs.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
				for _, t := range []struct {
					id, key, label string
					icon           symbol
				}{
					{"documents", "docs", "文档", lucide.Files},
					{"conversation", "dialogue", "对话", lucide.MessagesSquare},
					{"history", "history", "记录", lucide.ClockArrowLeft},
				} {
					tone := o.muted
					if active == t.key {
						tone = o.ink
					}
					b := o.button(t.id, t.label, func() {
						if active == t.key {
							return
						}
						if t.key == "dialogue" {
							o.Act("step", step.ID)
							return
						}
						tab.Set(t.key)
						if active == "dialogue" {
							o.Act("list", "")
						}
					}, glyph(t.icon, 13, tone), o.lettering(t.label, 13, ui.Medium, tone))
					b.Class = "h-[40px] px-[4px]"
					b.Selected = func() bool { return active == t.key }
					b.Style.Selected = &core.Style{Borders: core.Edges{Bottom: 2}, BorderColor: o.projectInk(p)}
					if t.key == "dialogue" {
						b.Disabled = func() bool { return active != "dialogue" && !inspectable(p, step.ID) }
						b.Style.Disabled = &core.Style{Opacity: core.Alpha(.48), Cursor: core.CursorDefault}
					}
					tabs.Children = append(tabs.Children, b)
				}
				column := core.Box("flex-1 min-h-0 gap-[10px]", head, tabs)
				switch active {
				case "history":
					column.Children = append(column.Children, o.replayLog(p, true))
				case "dialogue":
					column.Children = append(column.Children, o.replayConversation(p))
				default:
					column.Children = append(column.Children, o.replayDocuments(p, docs, file), o.replayLog(p, false))
				}
				return column
			})
		})
	})
}

func (o observatory) replayDocuments(p Project, read func() []TaskDocument, file *core.Signal[int]) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		title := o.lettering(p.Task, 17, ui.Semibold, o.ink)
		title.MaxLines = 2
		body := core.Box("flex-1 min-h-0 gap-[10px]", title)
		var docs []TaskDocument
		if read != nil {
			docs = read()
		}
		if len(docs) == 0 {
			body.Children = append(body.Children, o.lettering("暂无任务文档", 13, ui.Medium, o.muted))
			return body
		}
		selected := min(file.Get(), len(docs)-1)
		files := core.Box("flex-row items-center justify-between h-[30px]")
		for i, doc := range docs {
			tone := o.muted
			if i == selected {
				tone = o.projectInk(p)
			}
			b := o.button("file-"+strconv.Itoa(i), doc.Label, func() { file.Set(i) }, o.lettering(doc.Label, 12, ui.Semibold, tone))
			b.Class = "h-[30px] px-[3px] min-w-0"
			b.Selected = func() bool { return i == selected }
			files.Children = append(files.Children, b)
		}
		// Only local text is rendered. In particular Markdown images must
		// never fetch a remote URL or access a path supplied by a document.
		style := o.lettering("", 13, ui.Medium, o.ink).Style
		style.LineHeight, style.Gap = 22, 9
		doc := textview.TextView{TestID: "launcher-task-document", Markdown: docs[selected].Text, Selectable: true,
			Options:     textview.Options{NoHTML: true, NoMath: true},
			RenderImage: func(_ *core.Scope, img textview.Image) core.Node { return o.lettering(img.Alt, 12, ui.Medium, o.muted) },
			Styles: textview.Styles{
				textview.PartRoot:            style,
				textview.PartHeading:         {FontSize: 15, FontWeight: ui.Semibold, Color: o.projectInk(p)},
				textview.PartStrong:          {FontWeight: ui.Bold},
				textview.PartList:            {Gap: 5},
				textview.PartListItem:        {Direction: core.Row, AlignItems: core.AlignStart, Gap: 6},
				textview.PartListItemContent: {FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 4},
				textview.PartListMarker:      {MinWidth: core.Pt(15), Color: o.muted},
				textview.PartTaskMarker: {Width: core.Pt(12), Height: core.Pt(12), Margin: core.Edges{Top: 5},
					BorderWidth: 1, BorderColor: o.muted, CornerRadius: 3, FontSize: 10, LineHeight: 10, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
				textview.PartTaskMarkerChecked: {Background: o.projectInk(p), BorderColor: o.projectInk(p), Color: o.sheet},
				textview.PartCode:              {Color: o.tint},
			},
		}
		body.Children = append(body.Children, files, core.Scroll{TestID: "launcher-doc-scroll", Children: []core.Node{doc}})
		return body
	})
}

func (o observatory) replayConversation(p Project) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		chat := core.NewMemoFunc(cx, func() Dialogue { return o.State().Dialogue }, func(a, b Dialogue) bool { return reflect.DeepEqual(a, b) })
		return core.Dynamic(func(*core.Scope) core.Node {
			d := chat.Get()
			if !inspectable(p, d.StepID) {
				return o.lettering("暂无步骤对话", 13, ui.Medium, o.muted)
			}
			title := o.orbitText(p, d.StepID, "", 15, ui.Semibold, o.ink)
			title.ContentFunc = o.dialogueTitle
			column := core.Box("flex-1 min-h-0 gap-[8px]", title)
			if d.Total > 0 && d.Round > 0 {
				column.Children = append(column.Children, core.Box("flex-row items-center gap-[4px] h-[34px]", o.rounds(d)...))
			}
			thread := core.Box("gap-[19px] py-[8px] pr-[6px]")
			for _, m := range d.Messages {
				speaker := activityLabel(Project{Host: d.Host}, "", "")
				if m.Role == "user" {
					speaker = "用户"
				} else if speaker == "" {
					speaker = "助手"
				}
				if m.At > 0 {
					speaker += "　·　" + time.UnixMilli(m.At).Format("15:04:05")
				}
				body := o.lettering(m.Text, 13, ui.Medium, o.ink)
				body.MaxLines, body.Selectable, body.Style.LineHeight = 0, core.SelectableOn, 23
				thread.Children = append(thread.Children, core.Box("gap-[6px]", o.lettering(speaker, 12, ui.Semibold, o.projectInk(p)), body))
			}
			if len(d.Messages) == 0 || d.Issue != "" {
				text := d.Issue
				if d.Loading {
					text = "正在读取步骤对话…"
				} else if text == "" {
					text = "这个步骤还没有可显示的对话。"
				}
				note := o.lettering(text, 13, ui.Medium, o.muted)
				note.MaxLines = 0
				thread.Children = append(thread.Children, note)
			}
			column.Children = append(column.Children, o.visitNavigation(d), core.Scroll{TestID: "launcher-dialogue", AnchorContent: true, Children: []core.Node{thread}})
			return column
		})
	})
}

func (o observatory) replayLog(p Project, all bool) core.Node {
	label := "最近执行"
	first := max(0, len(p.Recent)-4)
	if all {
		label, first = "执行记录", 0
	}
	head := o.caption(label, fmt.Sprintf("共 %d 次", len(p.Recent)))
	rows := core.Box("")
	projects := []Project{p}
	ranks := visitRanks(activityVisits(projects), projects, true)
	for i := first; i < len(p.Recent); i++ {
		step := p.Recent[i]
		v := orbitVisit{position: i}
		if len(p.RecentAt) == len(p.Recent) {
			v.at = p.RecentAt[i]
		}
		tone := o.ink
		if i == len(p.Recent)-1 {
			tone = o.projectInk(p)
		}
		title := step.ID + " " + stepTitle(step)
		at := visitTime(p, i)
		b := o.button("visit-"+strconv.Itoa(i), "查看"+title+"对话 "+at, func() { o.inspectVisit(p, v) },
			core.Box("flex-1 min-w-0", o.orbitText(p, step.ID, title, 13, ui.Medium, tone)), o.lettering(at, 11, ui.Medium, o.muted))
		b.Class = "h-[30px] pr-[5px]"
		b.Disabled = func() bool { return !inspectable(p, step.ID) || (len(p.RecentAt) > 0 && at == "") }
		b.Style.Disabled = &core.Style{Opacity: core.Alpha(.5), Cursor: core.CursorDefault}
		rank, ok := ranks[v]
		if !ok {
			rank = -1
		}
		o.bindOrbitFocus(&b, step.ID, rank)
		rows.Children = append(rows.Children, b)
	}
	if all && len(p.Recent) > 4 {
		return core.Box("flex-1 min-h-0", head, core.Scroll{TestID: "launcher-log-scroll", Children: []core.Node{rows}})
	}
	return core.Box("shrink-0", head, rows)
}
