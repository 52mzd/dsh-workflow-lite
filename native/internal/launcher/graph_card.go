//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// The Go studio build projects these values from the actual Workflow Lite
// palettes, presets and step icon paths. The canvas does no file or RPC I/O.
type graphPalette struct {
	panel, text, subtle, accent, wire, success, danger, warn, ink core.Color
}

type stepDesign struct {
	title, description string
	icon               *core.Path
	light, dark        core.Color
}

func designFor(step Step) stepDesign {
	if preset, ok := graphSteps[step.ID]; ok && stepTitle(step) == preset.title {
		return preset
	}
	// A custom workflow may reuse a standard ID for a different purpose.
	return stepDesign{title: stepTitle(step)}
}

func completedStep(s Step) bool {
	return s.Status == "done" || s.Status == "completed" || s.Status == "succeeded"
}

func (p graphPalette) state(step Step) (string, core.Color) {
	if completedStep(step) {
		return "完成", p.success
	}
	switch step.Status {
	case "running":
		return "运行中", p.accent
	case "failed", "error":
		return "失败", p.danger
	case "paused":
		return "已暂停", p.warn
	case "waiting":
		return "等待中", p.warn
	case "skipped":
		return "跳过", p.subtle
	case "cancelled", "canceled":
		return "取消", p.subtle
	default:
		return "待执行", p.subtle
	}
}

func fillBox(d *core.Drawing, x, y, w, h, r float32, c core.Color) {
	d.SetFillColor(c).BeginPath().RoundRect(x, y, w, h, r).Fill()
}

func (p graphPalette) chip(d *core.Drawing, x, y float32, label string, tone core.Color) {
	font := desktopui.Font(10, ui.Semibold)
	w := d.MeasureText(label, font) + 26
	fillBox(d, x, y, w, 16, 8, p.panel)
	fillBox(d, x, y, w, 16, 8, tone.Faded(.11))
	d.SetStrokeColor(tone.Faded(.36)).SetLineWidth(.85).BeginPath().RoundRect(x, y, w, 16, 8).Stroke()
	d.SetStrokeColor(tone).SetLineWidth(1.3).BeginPath()
	switch label {
	case "完成":
		d.MoveTo(x+6, y+8).LineTo(x+8.5, y+10.5).LineTo(x+13, y+5.5)
	case "运行中":
		d.MoveTo(x+5, y+8).LineTo(x+7, y+8).LineTo(x+9, y+4.5).LineTo(x+11, y+11).LineTo(x+12.5, y+8).LineTo(x+14, y+8)
	default:
		d.Ellipse(x+10, y+8, 3.4, 3.4)
	}
	d.Stroke().SetFillColor(tone).FillText(label, x+18, y+8, font)
}

func (p graphPalette) card(d *core.Drawing, n vertex, w, h float32, current, dark bool) {
	x, y := n.x, n.y
	state, tone := p.state(n.Step)
	border := p.ink.Faded(.16)
	weight := float32(1)
	if current {
		border = p.accent
		weight = 1.5
		fillBox(d, x-3, y-3, w+6, h+6, 10, p.accent.Faded(.13))
	}
	d.Save().SetShadow(core.RGBA(0x101824, .11), 0, 1.5, 3)
	fillBox(d, x, y, w, h, 7, p.panel)
	d.Restore()
	if n.Status == "pending" && !current {
		d.SetLineDash(4, 3)
		border = p.ink.Faded(.35)
	}
	d.SetStrokeColor(border).SetLineWidth(weight).BeginPath().RoundRect(x, y, w, h, 7).Stroke().SetLineDash()
	d.SetTextAlign(core.TextAlignLeft).SetTextBaseline(core.BaselineMiddle)
	// The four-row ring preview reserves a column for status, keeping
	// both lanes available for returns. Other skins use the canvas chip.
	right, center, second := x+w-10, y+23, y+43
	if h == ringCards.height {
		font := desktopui.Font(11, ui.Semibold)
		right -= d.MeasureText(state, font) + 6
		d.SetFillColor(tone).FillText(state, right, y+h/2, font)
		right -= 8
		center, second = y+15, y+33
	} else {
		p.chip(d, x+12, y-8, state, tone)
	}
	meta := designFor(n.Step)
	titleX := x + 12
	if meta.icon != nil {
		tint := meta.light
		if dark {
			tint = meta.dark
		}
		fillBox(d, x+11, y+13, 20, 20, 5, tint.Faded(.12))
		d.Save().Translate(x+14, y+16).Scale(14.0/24, 14.0/24).
			SetStrokeColor(tint).SetLineWidth(1.85).SetLineCap(core.CapRound).SetLineJoin(core.JoinRound).
			StrokePath(meta.icon).Restore()
		titleX = x + 38
	}
	font := desktopui.Font(13, ui.Semibold)
	title := strings.TrimSpace(n.ID + " " + meta.title)
	first, last := graphLabel(title, meta.description == "", func(text string) bool { return d.MeasureText(text, font) <= right-titleX })
	if last == "" && meta.description == "" {
		center = y + h/2 + 1
	}
	d.SetFillColor(p.text).FillText(first, titleX, center, font)
	if last != "" {
		d.FillText(last, titleX, second, font)
	} else if meta.description != "" {
		left := x + 12
		if h == ringCards.height {
			left = titleX
		}
		font := desktopui.Font(11, ui.Medium)
		desc, _ := graphLabel(meta.description, false, func(text string) bool { return d.MeasureText(text, font) <= right-left })
		d.SetFillColor(p.subtle).FillText(desc, left, second+1, font)
	}
	// Hollow input and solid square output match the editor's ports.
	d.SetFillColor(p.panel).BeginPath().Ellipse(x, y+h/2, 3.2, 3.2).Fill()
	d.SetStrokeColor(p.accent).SetLineWidth(1.6).BeginPath().Ellipse(x, y+h/2, 3.2, 3.2).Stroke()
	fillBox(d, x+w-3.3, y+h/2-3.3, 6.6, 6.6, 1.7, p.accent)
}
