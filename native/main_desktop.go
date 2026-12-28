//go:build !standalone && (windows || (darwin && !ios) || (linux && !android))

package main

import (
	"fmt"
	"os"
	"runtime"

	"github.com/52mzd/dsh-workflow-lite/native/internal/goalterm"
	"github.com/52mzd/dsh-workflow-lite/native/internal/webstudio"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func mainWindowMaterial(os string) core.WindowMaterial {
	// NSGo maps Sidebar to Mica on Windows. Ask for the desktop blur
	// explicitly. NSGo keeps the window opaque when DWM cannot provide it.
	if os == "windows" {
		return core.WindowMaterialAcrylic
	}
	return core.WindowMaterialSidebar
}

func main() {
	if handled, err := goalterm.Handle(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	app := webstudio.Window{}
	defer app.Close()
	options := []nsgo.Option{
		nsgo.WindowTitleBar(core.TitleBarHidden, ui.HeaderHeight),
		nsgo.WindowMaterial(mainWindowMaterial(runtime.GOOS)), nsgo.WindowSize(1400, 860),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 850, MinHeight: 570}),
	}
	if runtime.GOOS == "windows" {
		// NSGo's root-view entry point has no window manager on Windows.
		// The monitor needs its own transparent, independently placed window.
		nsgo.Run(func(cx *core.Scope) { nsgo.SetMainView(cx, app.Root) }, options...)
		return
	}
	nsgo.Run(app.Root, options...)
}
