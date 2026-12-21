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

//go:embed feather.svg
var featherSVG []byte

var runeMark = core.MustParseSVG(featherSVG)

func runeMarkHandle() core.Node {
	white := core.RGB(0xffffff)
	return core.Box("w-[56px] h-[56px] shrink-0 items-center justify-center",
		core.View{Class: "w-[40px] h-[40px] ml-[4px] items-center justify-center", Style: core.Style{
			CornerRadius: 11, BorderCurve: core.BorderCurveContinuous,
			Gradients: []core.Gradient{core.LinearGradient(135, core.RGBA(0x586c7d, .95), core.RGBA(0x233143, .94))},
		}, Children: []core.Node{core.Icon{SVG: runeMark, Style: core.Style{Width: core.Pt(28), Height: core.Pt(28), Color: white}}}})
}
