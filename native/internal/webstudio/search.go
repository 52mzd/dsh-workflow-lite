//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Snapshot the index when invoked. A session update must never change the
// highlighted result between the user's last keystroke and pressing Return.
func searchItems(s chromeState, rows []follow.Entry) []base.CommandItem {
	items := []base.CommandItem{
		{ID: "home", Label: "工作台", Icon: lucide.LayoutGrid(), Shortcut: "mod+0"},
		{ID: "studio", Label: "工作流", Icon: lucide.Workflow(), Shortcut: "mod+1"},
		{ID: "tasks", Label: "SpecRune 任务", Icon: lucide.Orbit(), Shortcut: "mod+2"},
		{ID: "runs", Label: "运行记录", Icon: lucide.Clock3(), Shortcut: "mod+3"},
		{ID: "relay", Label: "多端接力", Icon: lucide.ArrowRightLeft(), Shortcut: "mod+4"},
		{ID: "sessions", Label: "客户端会话", Keywords: []string{"接管", "继续会话"}, Icon: lucide.MessagesSquare(), Shortcut: "mod+5"},
		{ID: "projects", Label: "项目管理", Keywords: []string{"项目列表", "SpecRune", "初始化", "导入", "克隆", "工作树", "归档"}, Icon: lucide.Folders(), Shortcut: "mod+6"},
		{ID: "hosting", Label: "宿主安装", Keywords: []string{"适配器", "插件"}, Icon: lucide.PackagePlus()},
		{ID: "guide", Label: "工作流指南", Keywords: []string{"workflow.md", "SpecRune", "文档"}, Icon: lucide.BookOpen(), Disabled: s.Root == ""},
		{ID: "add-project", Label: "添加项目", Icon: lucide.FolderPlus(), Shortcut: "mod+shift+n"},
		{ID: "choose", Label: "打开工作区…", Icon: lucide.FolderOpen(), Shortcut: "mod+o", Disabled: s.Running},
		{ID: "new", Label: "新建工作流…", Icon: lucide.Plus(), Shortcut: "mod+n"},
		{ID: "settings", Label: "设置", Icon: lucide.Settings(), Shortcut: "mod+,"},
	}
	for _, name := range s.Templates {
		items = append(items, base.CommandItem{ID: "template:" + name, Label: name, Group: "工作流", Icon: lucide.Waypoints()})
	}
	for _, path := range s.Recent {
		items = append(items, base.CommandItem{ID: "project:" + path, Label: filepath.Base(path), Description: path, Group: "最近项目", Icon: lucide.Folder(), Keywords: []string{path}, Disabled: s.Running})
	}
	for _, task := range rows {
		group := "SpecRune 任务"
		if task.Archived {
			group = "已归档"
		}
		items = append(items, base.CommandItem{ID: "task:" + task.Ref, Label: task.Title, Description: task.ID, Group: group, Icon: lucide.Orbit(), Keywords: []string{task.ID, task.Host}})
	}
	return items
}

func (w *Window) searchDialog(cx *core.Scope) (core.Node, func()) {
	open := core.NewSignal(cx, false)
	var items []base.CommandItem
	show := func() {
		s := w.chrome.Get()
		if w.closing != nil || s.Busy || s.Eclipse || s.Root != w.ws.path || open.Get() {
			return
		}
		items = searchItems(s, w.tasks)
		open.Set(true)
	}
	dialog := ui.CommandDialog{TestID: "quick-open", Open: open.Get, OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Command: ui.Command{Label: "快速打开", SearchLabel: "快速打开", Placeholder: "搜索任务、工作流、最近项目或操作", EmptyText: "没有匹配项",
			Items: func() []base.CommandItem { return items }, KeepInputSource: true,
			OnSelect: func(id string) {
				open.Set(false)
				action, value, _ := strings.Cut(id, ":")
				w.send(action, value)
			},
		}}
	return dialog, show
}
