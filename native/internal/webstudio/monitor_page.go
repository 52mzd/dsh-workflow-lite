//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"os"
	"runtime"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/nsgo-dev/nsgo/core"
)

// The monitor is a separate window, so both its access policy and its
// asset root are scoped here. Do not install the studio message handler.
func monitorPage(cx *core.Scope, path string) func(*core.Scope) core.WebView {
	// NSGo 0.7.0 clears the native WKWebView backing on macOS. WebView2
	// and WebKitGTK retain their own opaque default under transparent CSS.
	// Keep the native disc on those hosts so the desktop stays visible.
	if runtime.GOOS != "darwin" || path == "" || !cx.Env().HasWebView() {
		return nil
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return nil
	}
	cx.Cleanup(func() { dir.Close() })

	if err := cx.ServeSchemeRequest("workflow", web.Assets(dir.FS())); err != nil {
		return nil
	}
	// A WebView policy on the whole child scope would also restrict
	// native window placement, desktop click-through and folder drops.
	return func(scope *core.Scope) core.WebView {
		scope.ProvideAccess(web.LocalAccess{})
		return core.WebView{
			Source: core.WebSrc(web.StartPage), Incognito: true,
			MessageOrigins: []string{web.Origin},
			Subresources:   &core.WebSubresources{Schemes: []string{"workflow", "data", "blob"}},
		}
	}
}

// The canvas reuses the monitor's sandbox. The fragment only selects the
// bundled read-only renderer; it carries no project or session information.
func monitorCanvas(orbit func(*core.Scope) core.WebView) func(*core.Scope) core.WebView {
	if orbit == nil {
		return nil
	}
	return func(cx *core.Scope) core.WebView {
		v := orbit(cx)
		v.Source = core.WebSrc(web.StartPage + "#canvas")
		return v
	}
}
