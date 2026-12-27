package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The graph keeps a separate execution order. A step's document index stays
// attached to its ID even after moving it or loading a graph with other cards.
func (g *graph) stepData(s graphStep) map[string]any {
	nodes := g.document["nodes"].([]any)
	return nodes[s.index].(map[string]any)["data"].(map[string]any)
}

// Match the library's built-in icons on both the canvas and the inspector.
func (w *workbench) stepBadge(g *graph, s graphStep, large bool) core.Node {
	icon, explicit := g.stepData(s)["icon"].(string)
	if !explicit {
		icon = strings.ToLower(s.ID)
		if base, suffix, ok := strings.Cut(icon, "-"); ok {
			if _, err := strconv.ParseUint(suffix, 10, 64); err == nil {
				icon = base
			}
		}
	}
	symbol, ink := lucide.SquareTerminal, w.colors.Muted
	for _, p := range libraryPresets {
		if icon == p.id || !explicit && s.Prompt == p.prompt {
			symbol = p.icon
			ink = func() core.Color {
				if w.cx.Dark() {
					return core.RGB(p.dark)
				}
				return core.RGB(p.light)
			}
			break
		}
	}
	shape, size := "w-6 h-6 rounded-md", core.Points(15)
	if large {
		shape, size = "w-9 h-9 rounded-lg", 18
	}
	mark := core.Box(shape+" items-center justify-center", ui.Icon(symbol, size, ink))
	mark.StyleFunc = ui.Filled(func() core.Color { return ui.Alpha(ink(), 0.12) })
	return mark
}

// Keep labels safe for the plan table and descriptions on a single line,
// matching NodeHeads.cleanName and DescriptionField in the full editor.
var cleanStepLabel = strings.NewReplacer("|", "", "\r", "", "\n", "")
var cleanDescription = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

func (w *workbench) inspectorPanel(g *graph) core.Node {
	i := w.selected
	if i < 0 || i >= len(g.Steps) {
		return nil
	}
	s := &g.Steps[i]
	data := g.stepData(*s)
	c := w.colors
	body := core.Box("flex-1 px-4 py-3 gap-4",
		core.Box("gap-2", w.text("描述", 13), ui.Input{
			TestID: "step-description", Label: "描述", Placeholder: "一句话说明这一步做什么", MaxLength: 2000,
			Style: core.Style{Height: core.Pt(32)}, Disabled: w.busy.Get,
			Value: func() string { w.edits.Get(); value, _ := data["description"].(string); return value },
			OnChange: func(text string) {
				text = cleanDescription.Replace(text)
				if text == "" {
					delete(data, "description")
				} else {
					data["description"] = text
				}
				w.changed()
			},
		}),
		core.Box("flex-1 gap-2",
			core.Box("flex-row items-center", w.text("提示词", 13), gap(), ui.Textf(func() string {
				w.edits.Get()
				return fmt.Sprintf("%d 字", utf8.RuneCountInString(s.Prompt))
			}, 12, ui.Regular, c.Muted)),
			ui.Input{
				TestID: "step-prompt", Label: "提示词", Multiline: true, DefaultValue: s.Prompt,
				Placeholder: "告诉执行者这一步要做什么、产出什么…", Disabled: w.busy.Get,
				Style:    core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), FontSize: 14, Padding: core.All(10)},
				OnChange: func(value string) { s.Prompt = value; w.changed() },
			}),
		rule(), w.stepSettings(g, data))
	panel := core.Box("w-[302px] h-full max-h-[650px] rounded-[12px] shadow-md border border-zinc-200 dark:border-zinc-700 bg-white dark:bg-zinc-900",
		w.inspectorHead(g, s), rule(), body, rule(), w.inspectorActions(g, i))
	panel.TestID = "inspector"
	return panel
}

func (w *workbench) inspectorHead(g *graph, s *graphStep) core.Node {
	c := w.colors
	title := core.Input{
		TestID: "step-name", Label: "步骤名称", Placeholder: s.ID, Disabled: w.busy.Get,
		Style: core.Style{Height: core.Pt(25), FontSize: 15, FontWeight: ui.Semibold},
		StyleFunc: func() core.Style {
			return core.Style{Color: c.Text(), CaretColor: c.Accent(), PlaceholderColor: c.Muted()}
		},
		Value: func() string { w.edits.Get(); return s.Label },
		OnChange: func(value string) {
			s.Label = cleanStepLabel.Replace(value)
			w.changed()
		},
	}
	return core.Box("flex-row items-center px-3 py-3 gap-3",
		w.stepBadge(g, *s, true),
		core.Box("flex-1", title, single(ui.Text(s.ID, 12, ui.Regular, c.Muted))),
		ui.Button{Label: "关闭", TestID: "inspector-close", Icon: lucide.X, Variant: ui.ButtonGhost, Disabled: w.busy.Get, OnPress: func() { w.selectStep(-1) }})
}

func (w *workbench) stepSettings(g *graph, data map[string]any) core.Node {
	paused := func() bool { w.edits.Get(); return data["pauseAfter"] == true }
	toggle := ui.Switch{Label: "微停", TestID: "pause-after", Checked: paused, Disabled: w.busy.Get, OnChange: func(on bool) {
		// Keep the absent-by-default representation used by shared/model.ts.
		if on {
			data["pauseAfter"] = true
		} else {
			delete(data, "pauseAfter")
		}
		w.changed()
	}}
	return core.Box("gap-2", w.text("执行设置", 13),
		core.Box("flex-row items-center gap-3",
			core.Box("flex-1 gap-1", ui.Text("微停", 13, ui.Medium, w.colors.Text),
				ui.Text("本步完成后，等我确认再继续。", 12, ui.Regular, w.colors.Muted)), toggle),
		core.Show{When: paused, Then: func(*core.Scope) core.Node {
			if warning := pauseWarning(g); warning != "" {
				return ui.Text(warning, 12, ui.Regular, w.colors.Warn)
			}
			return nil
		}})
}

// Mirror the two warnings in shared/validate.ts without changing workflow
// defaults or the trigger policy on the user's behalf.
func pauseWarning(g *graph) string {
	var warnings []string
	settings, _ := g.document["settings"].(map[string]any)
	if settings["setGoal"] != false {
		warnings = append(warnings, "「设定目标」可能让执行者跳过微停。")
	}
	for _, raw := range g.document["nodes"].([]any) {
		node, _ := raw.(map[string]any)
		if node["type"] != "wfTrigger" {
			continue
		}
		data, _ := node["data"].(map[string]any)
		launch, _ := data["launch"].(map[string]any)
		if launch["overlap"] != "parallel" {
			warnings = append(warnings, "微停期间，新触发会跳过或排队。")
			break
		}
	}
	return strings.Join(warnings, "")
}

func (w *workbench) inspectorActions(g *graph, i int) core.Node {
	actions := []core.Node{ui.Button{Text: "完整画布", Icon: lucide.PanelsTopLeft, Variant: ui.ButtonGhost,
		Disabled: w.busy.Get, OnPress: func() { w.save(w.canvas) }}, gap()}
	if g.CanReorder {
		move := func(delta int) func() { return func() { w.modify(func() error { return g.Move(i, delta) }, i+delta) } }
		remove := func() {
			w.confirm("删除「"+g.Steps[i].Title()+"」？", "删除后，其余步骤将按顺序连接。", "删除", func() {
				w.modify(func() error { return g.Remove(i) }, i)
			})
		}
		actions = append(actions,
			ui.Button{Label: "上移", Icon: lucide.ArrowUp, Variant: ui.ButtonGhost, OnPress: move(-1), Disabled: func() bool { return w.busy.Get() || i == 0 }},
			ui.Button{Label: "下移", Icon: lucide.ArrowDown, Variant: ui.ButtonGhost, OnPress: move(1), Disabled: func() bool { return w.busy.Get() || i+1 == len(g.Steps) }},
			ui.Button{Label: "删除步骤", Icon: lucide.Trash, Variant: ui.ButtonDanger, OnPress: remove, Disabled: w.busy.Get})
	}
	return core.Box("flex-row items-center px-3 py-2 gap-2", actions...)
}
