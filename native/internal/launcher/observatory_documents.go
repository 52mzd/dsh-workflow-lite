//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) replayDocuments(p Project, read func() []TaskDocument, file, expand *core.Signal[string], width core.Points) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		title := o.readerTitle(p.Task, width)
		title.TestID, title.MaxLines = "launcher-document-title", 2
		body := core.Box("flex-1 min-h-0 gap-[9px]", title)
		var docs []TaskDocument
		if read != nil {
			docs = read()
		}
		if len(docs) == 0 {
			if read == nil {
				// Offline and older hosts can expose an observed trail without documents.
				return o.localTrail(p, width)
			}
			body.Children = append(body.Children, o.lettering("暂无任务文档", 13, ui.Medium, o.muted))
			return body
		}
		key := file.Get()
		selected := max(0, slices.IndexFunc(docs, func(d TaskDocument) bool { return d.Label == key }))
		files := core.Box("flex-row items-center h-[38px]")
		files.Style.Borders, files.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
		files.Style.Gap = min(24, max(5, (width-25)/core.Points(len(docs))-27))
		for i, doc := range docs {
			tone := o.muted
			if i == selected {
				tone = o.projectInk(p)
			}
			b := o.button("file-"+strconv.Itoa(i), doc.Label, func() { file.Set(doc.Label) }, o.lettering(doc.Label, 13, ui.Regular, tone))
			b.Class = "h-[38px] min-w-0"
			b.Style.Hover = nil
			b.Selected = func() bool { return i == selected }
			b.Style.Selected = &core.Style{Borders: core.Edges{Bottom: 2}, BorderColor: tone}
			files.Children = append(files.Children, b)
		}
		doc := docs[selected]
		open := o.button("doc-expand", "展开阅读", func() { expand.Set(doc.Label) }, glyph(lucide.BookOpen, 14, o.muted))
		open.Class, open.Hint = "w-[22px] h-[34px] rounded-[4px]", "展开阅读"
		files.Children = append(files.Children, core.Box("flex-1 items-end", open))
		scroll := core.Scroll{TestID: "launcher-doc-scroll", Style: ui.FillRest, AnchorContent: true, Children: []core.Node{o.documentText(doc.body(p.Task), false)}}
		scroll.Style.Margin.Top = 8
		body.Children = append(body.Children, files, scroll)
		return body
	})
}

func (o observatory) readingWindow(cx *core.Scope, size core.Size, p Project, d TaskDocument, close func()) core.Node {
	cx.OnKey("escape", close)
	width, height := min(680, size.Width-96), min(860, size.Height*.84)
	name := cmp.Or(o.names.Get()[p.Root], p.Name)
	heading := o.lettering(name+"    /    "+d.Label, 13, ui.Medium, o.muted)
	dismiss := o.button("doc-close", "关闭文档", close, glyph(lucide.X, 16, o.ink))
	dismiss.Class, dismiss.Hint = "h-[34px] w-[34px] rounded-full", "关闭文档 · Esc"
	bar := core.Box("h-[51px] flex-row items-center pl-[26px] pr-[12px]", core.Box("flex-1 min-w-0", heading), dismiss)
	bar.Style.Borders, bar.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
	title := o.readerTitle(p.Task, width)
	title.MaxLines = 3
	scroll := core.Scroll{TestID: "launcher-doc-reading", AnchorContent: true, Style: ui.FillRest,
		Children: []core.Node{core.Box("p-[46px] gap-[26px]", title, o.documentText(d.body(p.Task), true))}}
	window := core.Box("flex-1 overflow-hidden", bar, scroll)
	window.TestID = "launcher-reading-window"
	window.Style.Background, window.Style.BorderColor = core.RGBA(0x0c1b2b, .98), o.edge
	if o.onPanel {
		window.Style.Background = o.sheet
	}
	window.Style.BorderWidth, window.Style.CornerRadius = 1, 15
	t := intro(cx, 190*time.Millisecond)
	window.StyleFunc = func() core.Style {
		return core.Style{Opacity: core.Alpha(float32(t())), Transform: core.Transform{TranslateY: core.Points(10 * (1 - t()))}}
	}
	// The backdrop only exists while explicitly reading, and never contains
	// a WebView. Outside clicks dismiss the document before reaching the disc.
	backdrop := core.View{TestID: "launcher-doc-shade", Class: "absolute inset-0",
		Style: core.Style{Background: core.RGBA(0x030a12, .68)}, OnPress: func(core.PressEvent) { close() }}
	return instrumentLayer(backdrop, place(window, (size.Width-width)/2, (size.Height-height)/2, width, height))
}

// The reader already displays the task title. Keep every other heading,
// including a design or review document with its own title.
func (d TaskDocument) body(title string) string {
	first, rest, _ := strings.Cut(strings.TrimLeft(d.Text, "\r\n"), "\n")
	if h, ok := strings.CutPrefix(first, "# "); ok && title != "" && strings.TrimSpace(h) == title {
		return strings.TrimLeft(rest, "\r\n")
	}
	return d.Text
}

func (o observatory) documentText(body string, expanded bool) textview.TextView {
	// Markdown cannot open links, fetch images or read local paths.
	size, line := core.Points(13), core.Points(23)
	id := "launcher-task-document"
	if expanded {
		size, line, id = 15, 28, "launcher-task-reading"
	}
	style := o.lettering("", size, ui.Regular, o.ink).Style
	style.LineHeight, style.Gap = line, 12
	return textview.TextView{TestID: id, Markdown: body, Selectable: true,
		Options:     textview.Options{NoHTML: true, NoMath: true},
		RenderImage: func(_ *core.Scope, img textview.Image) core.Node { return o.lettering(img.Alt, 12, ui.Medium, o.muted) },
		Styles: textview.Styles{
			textview.PartRoot:            style,
			textview.PartHeading:         {FontSize: size + 1, FontWeight: ui.Semibold, Color: o.ink},
			textview.PartStrong:          {FontWeight: ui.Bold},
			textview.PartList:            {Gap: 5},
			textview.PartListItem:        {Direction: core.Row, AlignItems: core.AlignStart, Gap: 6},
			textview.PartListItemContent: {FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 4},
			textview.PartListMarker:      {MinWidth: core.Pt(12), Color: o.tint},
			textview.PartTaskMarker: {Width: core.Pt(12), Height: core.Pt(12), Margin: core.Edges{Top: 5},
				BorderWidth: 1, BorderColor: o.muted, CornerRadius: 3, FontSize: 10, LineHeight: 10, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			textview.PartTaskMarkerChecked: {Background: o.tint, BorderColor: o.tint, Color: o.sheet},
			textview.PartCode:              {Color: o.tint},
		},
	}
}
