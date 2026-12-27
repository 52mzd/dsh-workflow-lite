//go:build standalone || (!windows && (!darwin || ios) && (!linux || android))

package main

import (
	"github.com/52mzd/dsh-workflow-lite/native/internal/studio"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func main() {
	nsgo.Run(studio.Root,
		nsgo.WindowTitleBar(core.TitleBarHidden, ui.HeaderHeight),
		nsgo.WindowMaterial(core.WindowMaterialSidebar),
		nsgo.WindowSize(1320, 820),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 640, MinHeight: 490}))
}
