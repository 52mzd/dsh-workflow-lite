//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// NSGo 0.7 can leave a placeholder without an OnError when either the
// DirectComposition visual or the WebView2 runtime is unavailable. Watch
// the first navigation only. A slow browser can still start in place.
func studioEditor(cx *core.Scope, view core.WebView) core.Node {
	if cx.Env().OS() != core.OSWindows {
		return view
	}
	delayed := core.NewSignal(cx, false)
	stop := cx.AfterFunc(10*time.Second, func() { delayed.Set(true) })
	started, failed := view.OnLoadStart, view.OnError
	view.OnLoadStart = func(n core.WebNavigation) {
		stop()
		delayed.Set(false)
		if started != nil {
			started(n)
		}
	}
	view.OnError = func(err error) {
		stop()
		delayed.Set(false)
		if failed != nil {
			failed(err)
		}
	}
	return core.Group([]core.Node{view, core.Show{When: delayed.Get, Then: webViewHelp}})
}

func webViewHelp(cx *core.Scope) core.Node {
	const download = "https://developer.microsoft.com/zh-cn/microsoft-edge/webview2/"
	colors := ui.ColorsOf(cx)
	return core.View{TestID: "webview-help", Class: "gap-2 p-5 shrink-0", StyleFunc: func() core.Style {
		return core.Style{Background: colors.Background(), Color: colors.Text(), AlignItems: core.AlignStart}
	}, Children: []core.Node{
		ui.Textf(func() string { return "工作台尚未启动" }, 15, ui.Semibold, colors.Text),
		core.Text{Content: "请检查 Microsoft Edge WebView2 运行时和 Windows 图形合成支持。修复后重新打开应用。"},
		ui.Button{Text: "查看微软 WebView2 下载页", OnPress: func() {
			cx.OpenURL(download, func(opened bool) {
				if !opened {
					cx.ShowAlert(core.AlertConfig{Title: "请在浏览器中打开", Message: download}, nil)
				}
			})
		}},
	}}
}
