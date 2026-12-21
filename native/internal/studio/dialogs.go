package studio

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (a *app) newDocument() { a.modal.Set("new") }
func (a *app) dismiss()     { a.modal.Set("") }
func (a *app) closeModal(open bool, _ base.Reason) {
	if !open {
		a.dismiss()
	}
}

func (a *app) dialog(cx *core.Scope) core.Node {
	switch a.modal.Get() {
	case "new":
		return a.nameDialog(cx, false)
	case "rename":
		return a.nameDialog(cx, true)
	case "settings":
		return a.preferences()
	case "run":
		return a.runDialog(cx)
	case "sidebar", "panel", "follow-panel":
		label := "资料库"
		height := cx.Env().Window().Height
		var contents core.Node
		if a.modal.Get() == "sidebar" {
			contents = core.Box("flex-1", core.Box("flex-row items-center pb-3", a.heading(label), ui.Spacer{}, a.action("new", "新建工作流", lucide.SquarePen, a.newDocument)), a.sources(cx), core.Box("flex-row h-10", a.footer()))
		} else if a.modal.Get() == "follow-panel" {
			label = "任务详情"
			contents = core.Box("flex-1", core.Box("flex-row items-center pb-3", a.followHeading(), ui.Spacer{}, a.action("close-follow-panel", "完成", lucide.Check, a.dismiss)), a.followInspector())
		} else {
			label = "节点"
			contents = core.Box("flex-1", core.Box("flex-row items-center pb-3", a.panelTitle(), ui.Spacer{}, a.action("dismiss-panel", "完成", lucide.Check, a.dismiss)), a.panel())
		}
		return ui.Sheet{Open: func() bool { return true }, OnClose: a.dismiss, CloseOnSwipe: true, Label: label,
			Children: []core.Node{core.View{Style: core.Style{Height: core.Pt(min(590, height*0.70)), FlexShrink: core.Shrink(1)}, Children: []core.Node{contents}}}}
	}
	return nil
}

func (a *app) nameDialog(cx *core.Scope, rename bool) core.Node {
	title, button, initial := "新建工作流", "创建", ""
	if rename {
		if a.lib.doc() == nil {
			return nil
		}
		title, button, initial = "重新命名", "完成", a.lib.doc().Name
	}
	name := core.NewSignal(cx, initial)
	template := core.NewSignal(cx, "blank")
	submit := func() {
		if a.modal.Get() == "" {
			return
		}
		text := strings.TrimSpace(name.Get())
		if rename {
			if text == "" {
				return
			}
			a.rename(text)
		} else {
			d := workflow.New(text)
			if template.Get() == "review" {
				d = example()
				if text != "" {
					d.Name = text
				}
			}
			if !a.insert(d) {
				return
			}
		}
		a.dismiss()
	}
	rows := []core.Node{ui.Input{Label: "工作流名称", Placeholder: "工作流名称", TestID: "name", AutoFocus: true, MaxLength: 96, Value: name.Get, OnChange: name.Set, OnSubmit: func(string) { submit() }, Style: core.Style{Height: core.Pt(36)}}}
	if !rename {
		rows = append(rows, ui.Select[string]{Label: "起点", TestID: "template", Options: []ui.Option[string]{{Value: "blank", Label: "空白画布"}, {Value: "review", Label: "变更审查 · 分支与汇合"}}, Value: template.Get, OnChange: template.Set, Style: core.Style{Width: core.Pct(100)}})
	}
	return ui.Dialog{Title: title, TestID: "name-dialog", Open: func() bool { return true }, OnOpenChange: a.closeModal, Children: rows,
		Footer: []core.Node{ui.Button{Text: "取消", Variant: ui.ButtonGhost, OnPress: a.dismiss}, ui.Button{Text: button, OnPress: submit, TestID: "commit-name", Disabled: func() bool { return rename && strings.TrimSpace(name.Get()) == "" }}}}
}

func (a *app) duplicate() {
	if d := a.lib.doc(); d != nil {
		fresh := d.Clone()
		fresh.ID = workflow.New("").ID
		fresh.WorkflowID = ""
		fresh.Name = d.Name + " 副本"
		a.insert(fresh)
	}
}

func clientSelector(id string, value func() string, onChange func(string)) ui.Select[string] {
	return ui.Select[string]{Label: "执行客户端", TestID: id, Value: value, OnChange: onChange,
		Options: []ui.Option[string]{{Value: "codex", Label: "Codex"}, {Value: "dsh", Label: "DSH"}}}
}

func (a *app) preferences() core.Node {
	var rows []core.Node
	if runner.Available() {
		rows = append(rows, a.heading("本机工作区"), ui.Textf(func() string { a.revision.Get(); return cmp.Or(a.lib.Folder, "未选择文件夹") }, 13, ui.Regular, a.colors.Muted),
			core.Box("flex-row", ui.Button{Icon: lucide.FolderOpen, Text: "选择文件夹…", Variant: ui.ButtonOutline, OnPress: func() { a.chooseFolder(nil) }}),
			a.heading("默认执行客户端"), clientSelector("engine", func() string { a.revision.Get(); return a.lib.Engine }, func(key string) { a.lib.Engine = key; a.changed() }),
			core.Dynamic(func(*core.Scope) core.Node {
				a.revision.Get()
				path, err := runner.Find(a.lib.Engine)
				if err != nil {
					return a.caption(err.Error())
				}
				return a.caption(path)
			}))
	} else {
		rows = append(rows, a.heading("本机编辑"), a.caption("可编排和导出工作流。运行本地客户端请使用桌面版。"))
	}
	rows = append(rows, a.caption("资料库保存在此设备。可从工作流菜单导入或导出 JSON。"))
	return ui.Dialog{Title: "设置", Open: func() bool { return true }, OnOpenChange: a.closeModal, Children: rows,
		Footer: []core.Node{ui.Button{Text: "完成", OnPress: a.dismiss}}}
}

// Allow room for indentation when re-importing a full library's document.
const maxImportSize = 16 << 20

func readDocument(f core.File) (workflow.Document, error) {
	if f.Temporary && f.Path != "" {
		defer os.Remove(f.Path)
	}
	in, err := f.Open()
	if err != nil {
		return workflow.Document{}, err
	}
	defer in.Close()
	b, err := io.ReadAll(io.LimitReader(in, maxImportSize+1))
	if err != nil {
		return workflow.Document{}, err
	}
	if len(b) > maxImportSize {
		return workflow.Document{}, errors.New("导入文件超过 16 MiB。")
	}
	return workflow.ImportNamed(b, strings.TrimSuffix(filepath.Base(f.Name), filepath.Ext(f.Name)))
}

func (a *app) importDocument() {
	a.cx.PickFiles(core.PickFilesOptions{Title: "导入工作流", Types: []string{".json"}}, func(files []core.File, err error) {
		if err != nil {
			a.problem(err)
			return
		}
		if len(files) != 1 {
			return
		}
		go func() {
			d, err := readDocument(files[0])
			a.cx.Post(func() {
				if err != nil {
					a.problem(err)
					return
				}
				if a.insert(d) {
					a.notify("已导入「" + a.lib.doc().Name + "」")
				}
			})
		}()
	})
}

func (a *app) export(legacy bool) {
	d := a.lib.doc()
	if d == nil {
		return
	}
	var b []byte
	var err error
	if legacy {
		b, err = d.Export()
	} else {
		b, err = json.MarshalIndent(d, "", "  ")
	}
	if err != nil {
		a.problem(err)
		return
	}
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("/\\:*?\"<>|", r) {
			return '_'
		}
		return r
	}, d.Name)
	a.cx.SaveFile(core.SaveOptions{Name: name + ".json", MIME: "application/json", Data: b}, func(saved bool, _ string, err error) {
		if err != nil {
			a.problem(err)
		} else if saved {
			a.notify("已导出工作流")
		}
	})
}
