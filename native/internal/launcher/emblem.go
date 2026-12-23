//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	_ "embed"

	"github.com/nsgo-dev/nsgo/core"
)

// Both appearances are rendered from the app's Icon Composer source by
// assets/export-icons.sh. The artwork includes the system icon safe area.
//
//go:embed emblem.png
var lightIcon []byte

//go:embed emblem-dark.png
var darkIcon []byte

func Emblem(size core.Points) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		data := lightIcon
		if cx.Dark() {
			data = darkIcon
		}
		// Lay out the safe area at its final pixel size. Scaling a decoded
		// image afterwards blurs the details on non-Retina displays.
		inset := core.Points(int(size) / 10)
		extent := core.Pt(size + 2*inset)
		return core.Image{Source: core.ImageSource{Data: data}, MaxPixels: 256, Style: core.Style{
			Width: extent, Height: extent, Margin: core.All(-inset),
		}, ElementsHidden: true}
	})
}

func runeMarkHandle() core.Node {
	return core.Box("w-[56px] h-[56px] shrink-0 items-center justify-center pl-[4px]", Emblem(40))
}
