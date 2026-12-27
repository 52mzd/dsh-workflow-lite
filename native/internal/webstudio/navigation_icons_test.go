//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestSidebarIconAppearance(t *testing.T) {
	app, w := sidebarWithRecent(t)
	check := func(title string, want core.Color) {
		t.Helper()
		icon := app.Find("role:button " + title).Children[0]
		for _, op := range icon.Ops {
			if op.Color == want {
				return
			}
		}
		t.Fatalf("%s icon missing tint %x", title, want)
	}

	w.chrome.Set(chromeState{Page: "projects"})
	app.Settle()
	check("项目管理", core.RGB(0x3655ac))
	check("SpecRune 任务", core.RGB(0x262945))

	env := dragEnvironment()
	env.Dark = true
	app.SetEnvironment(env)
	check("项目管理", core.RGB(0x9fb7ff))
	w.chrome.Set(chromeState{Page: "tasks"})
	app.Settle()
	check("项目管理", core.RGB(0xfff1db))
	check("SpecRune 任务", core.RGB(0x9fb7ff))

	env.IncreaseContrast = true
	app.SetEnvironment(env)
	colors := ui.ColorsOf(w.cx)
	check("项目管理", colors.Text())
	check("SpecRune 任务", colors.AccentFill())
}
