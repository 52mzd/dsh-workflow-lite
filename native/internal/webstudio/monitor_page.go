//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"os"

	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// NSGo 0.7.0 only calls put_DefaultBackgroundColor for opaque views.
// Set the documented WebView2 default before either controller is created.
// Never toggle it around an individual mount: controller creation is async.
const webView2Background = "WEBVIEW2_DEFAULT_BACKGROUND_COLOR"

func prepareWebViews(host core.OS) error {
	if host == core.OSWindows {
		return os.Setenv(webView2Background, "00000000")
	}
	return nil
}

func editorStyle(cx *core.Scope) core.Style {
	s := core.Style{FlexGrow: 1}
	if cx.Env().OS() == core.OSWindows {
		// Only the monitor should inherit the transparent process default.
		s.Background = cx.Palette().Background
	}
	return s
}

// The monitor is a separate window, so both its access policy and its
// asset root are scoped here. Do not install the studio message handler.
func monitorPage(cx *core.Scope, path string) func(*core.Scope) core.WebView {
	if path == "" || !cx.Env().HasWebView() {
		return nil
	}
	switch cx.Env().OS() {
	case core.OSMacOS:
		// WKWebView already clears its backing.
	case core.OSWindows:
		if !desktop.Transparent(cx) || os.Getenv(webView2Background) != "00000000" {
			return nil
		}
	default:
		// WebKitGTK still has an opaque backing.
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
