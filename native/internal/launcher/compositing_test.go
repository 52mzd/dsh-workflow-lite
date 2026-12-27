//go:build windows || (darwin && !ios)

package launcher

import (
	"bytes"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestCompositeRequiresBothSources(t *testing.T) {
	for _, sample := range []color.RGBA{{128, 16, 0, 255}, {16, 128, 0, 255}, {255, 255, 255, 255}, {0, 0, 0, 0}} {
		if compositeVisible(image.NewUniform(sample)) {
			t.Fatalf("missing source reported as visible: %v", sample)
		}
	}
	if !compositeVisible(image.NewUniform(color.RGBA{144, 144, 0, 255})) {
		t.Fatal("rejected a correct additive blend")
	}
}

func TestNativeOrbitPixels(t *testing.T) {
	probe, err := nsgotest.Render(compositeSample(), core.Size{Width: 16, Height: 16}, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("native additive blending", compositeVisible(probe))
	size := core.Size{Width: 360, Height: 360}
	original, basic := newDesktopSky(folioProject()), newDesktopSky(folioProject())
	basic.basicEffects = true
	for i, cam := range []stellarCamera{{}, {spin: .4, tilt: .3}} {
		d := new(core.Drawing)
		original.draw(new(core.Drawing), size, cam, 0)
		var halo *image.RGBA
		if i > 0 {
			halo = basic.halos[0].Pixels
		}
		basic.draw(d, size, cam, 0)
		if !slices.Equal(basic.targets, original.targets) || len(basic.halos) != len(basic.clusters) || len(original.halos) != 0 {
			t.Fatal("fallback changed projections or allocated redundant images")
		}
		if i > 0 && halo != basic.halos[0].Pixels {
			t.Fatal("moving the camera must reuse the texture")
		}
		img, err := nsgotest.Render(d, size, 1)
		if err != nil {
			t.Fatal(err)
		}
		bright := 0
		for y := 100; y < 260; y++ {
			for x := 100; x < 260; x++ {
				c := img.RGBAAt(x, y)
				if max(c.R, c.G, c.B) > 110 {
					bright++
				}
			}
		}
		// A lost layer leaves only the dark background. Solid gradient disks
		// replace nearly the entire particle field with an overexposed patch.
		if bright < 240 || bright > 21000 {
			t.Fatalf("unexpected luminous area: %d of 25600", bright)
		}
	}
}

func TestNativeChineseLabelsRenderDistinctly(t *testing.T) {
	glyph := func(label string) []byte {
		d := new(core.Drawing)
		d.SetFillColor(core.RGB(0xffffff)).FillText(label, 6, 20, desktopui.Font(23, ui.Medium))
		img, err := nsgotest.Render(d, core.Size{Width: 40, Height: 40}, 2)
		if err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	if bytes.Equal(glyph("项"), glyph("目")) {
		t.Fatal("Chinese labels rendered as missing glyphs")
	}
}
