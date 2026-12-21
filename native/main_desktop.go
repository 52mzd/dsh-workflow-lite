//go:build !standalone && (windows || (darwin && !ios) || (linux && !android))

package main

import (
	"github.com/52mzd/dsh-workflow-lite/native/internal/webstudio"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func main() {
	app := webstudio.Window{}
	defer app.Close()
	nsgo.Run(app.Root, nsgo.WindowTitleBar(core.TitleBarHidden, ui.HeaderHeight),
		nsgo.WindowMaterial(core.WindowMaterialSidebar), nsgo.WindowSize(1400, 860),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 850, MinHeight: 570}))
}
