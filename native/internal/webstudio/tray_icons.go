//go:build ignore

// Regenerate with go generate ./internal/webstudio from native.
package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image/png"
	"os"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	var marks string
	for _, name := range []string{"1-Feathers.svg", "2-Check.svg"} {
		data, err := os.ReadFile("../../assets/AppIcon.icon/Assets/" + name)
		must(err)
		var layer struct {
			Shapes string `xml:",innerxml"`
		}
		must(xml.Unmarshal(data, &layer))
		marks += layer.Shapes
	}
	// Place the artwork's upper-left corner (136, 279.62) on whole points.
	// AppKit scales to 18pt. Windows creates a 32px HICON, often shown at 16px.
	mask := strings.NewReplacer("#FFF7E5", "#000000", "#6CE7B8", "#000000").Replace(marks)
	write("tray-template.png", 40, 36, `<svg viewBox="0 0 20 18">
		<g transform="translate(1 3) scale(.024 .0258) translate(-136 -279.62)">`+mask+`</g></svg>`)
	write("tray.png", 32, 32, `<svg viewBox="0 0 16 16">
		<rect width="16" height="16" rx="4" ry="4" fill="#242943"/>
		<g transform="translate(2 4) scale(.0166 .0172) translate(-136 -279.62)">`+marks+`</g></svg>`)
}

func write(name string, width, height int, svg string) {
	icon, err := core.RasterizeSVG(core.MustParseSVG([]byte(svg)), width, height, 0)
	must(err)
	var encoded bytes.Buffer
	must(png.Encode(&encoded, icon))
	temp := fmt.Sprintf("%s.%d", name, os.Getpid())
	defer os.Remove(temp)
	must(os.WriteFile(temp, encoded.Bytes(), 0644))
	must(os.Rename(temp, name))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
