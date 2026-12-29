//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"bytes"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestLunarCompositorDragRegion(t *testing.T) {
	var action string
	var dropped bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{
			State: func() State { return State{Page: "compact", Waiting: "待审批"} },
			Act:   func(cmd, _ string) { action += cmd },
			Drag:  DragHandle,
			Drop:  func([]string) { dropped = true },
		}.WindowContent(cx)
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}), nsgotest.Size(moonFrame, moonFrame))
	// On Wayland WindowDragOn consumes a mouse click even on a button
	// with its own OnPress. A simulated Press alone cannot catch this.
	button := app.Find(lunarButton)
	if button.Props.WindowDrag == core.WindowDragOn {
		t.Fatal("native window drag consumes the moon's click")
	}
	handle := app.Find("id:launcher-drag")
	dial := button.WindowFrame()
	star := handle.WindowFrame()
	if handle.Props.WindowDrag != core.WindowDragOn || handle.Style.Cursor != core.CursorGrab ||
		!star.Contains(core.Point{X: 43, Y: 20}) || star.Contains(core.Point{X: 32, Y: 32}) ||
		!dial.Contains(star.Origin) || !strings.Contains(button.Props.Label, "星星") {
		t.Fatalf("expected a separate native handle on the star: %v within %v", star, dial)
	}
	app.Hover("id:launcher-drag")
	pointer := app.Touch("id:launcher-drag", core.Point{X: 11, Y: 11})
	pointer.Hold(hoverOpen + time.Millisecond)
	if action != "" {
		t.Fatal("holding the drag handle opened the preview")
	}
	pointer.Cancel() // The compositor consumes the release.
	app.HoverOut()
	app.DropFiles(lunarButton, "file:///project")
	app.Press(lunarButton)
	if action != "list" || !dropped {
		t.Fatalf("moon action=%q dropped=%t", action, dropped)
	}
	action = ""
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	if action != "list" {
		t.Fatal("the moon no longer opens a hover preview")
	}
}

func TestLunarPrimaryPhases(t *testing.T) {
	// U.S. Naval Observatory, primary phases in December 2026 (UTC).
	// https://aa.usno.navy.mil/calculated/moon/phases?date=2026-12-01&format=p&nump=8&submit=Get+Data
	for quarter, instant := range []string{
		"2026-12-09T00:52:00Z", "2026-12-17T05:42:00Z",
		"2026-12-24T01:28:00Z", "2026-12-30T18:59:00Z",
	} {
		when, err := time.Parse(time.RFC3339, instant)
		if err != nil {
			t.Fatal(err)
		}
		phase := lunarPhase(when)
		delta := math.Remainder(phase-float64(quarter)*math.Pi/2, 2*math.Pi)
		if math.Abs(delta) > math.Pi/180 {
			t.Fatalf("%s: phase off by %.2f°", instant, delta*180/math.Pi)
		}
		img := lunarDisc(phase)
		r := img.Bounds().Dx() / 2
		left, right := img.RGBAAt(r/2, r), img.RGBAAt(r+r/2, r)
		if (left.R > 100) != (quarter >= 2) || (right.R > 100) != (quarter == 1 || quarter == 2) {
			t.Errorf("%s: wrong illumination: left %v, right %v", instant, left, right)
		}
		if img.RGBAAt(0, 0).A != 0 {
			t.Error("disc covers the transparent corners")
		}
	}
}

func TestLunarEmblemAtFullMoon(t *testing.T) {
	// Sample the composed canvas in the prototype's 64-unit viewBox. A
	// completely illuminated disc must still read as a moon on its own.
	full := time.Date(2026, 12, 24, 1, 28, 0, 0, time.UTC)
	for _, day := range []int{-1, 0, 1} {
		now := full.AddDate(0, 0, day)
		app := nsgotest.Start(t, lunarDial, nsgotest.WallTime(now), nsgotest.Size(60, 60))
		dial := app.Find("id:launcher-lunar-dial")
		const scale = 8
		img, err := nsgotest.Render(dial.Drawing, dial.Bounds().Size, scale)
		if err != nil {
			t.Fatal(err)
		}
		pixel := func(u float64) int { return int((4 + u*52/64) * scale) }
		near := func(a, b uint8) bool { return math.Abs(float64(a)-float64(b)) <= 8 }
		check := func(name string, x, y float64, want color.RGBA) {
			t.Helper()
			got := img.RGBAAt(pixel(x), pixel(y))
			if !near(got.R, want.R) || !near(got.G, want.G) || !near(got.B, want.B) || got.A != want.A {
				t.Errorf("%s: %s at %g,%g: got %v, want %v", now, name, x, y, got, want)
			}
		}
		pearl := color.RGBA{255, 249, 231, 255}
		ice := color.RGBA{227, 246, 255, 255}
		crater := color.RGBA{218, 222, 217, 255}
		check("moon", 29.5, 34, pearl)
		check("large crater", 20.5, 29, crater)
		check("upper crater", 25.5, 23, crater)
		check("lower crater", 33.5, 44, crater)
		check("blue shadow", 29.5, 53, color.RGBA{201, 214, 221, 255})
		check("spark", 46, 17, pearl)
		check("spark outline", 49.25, 20.25, color.RGBA{20, 41, 68, 255})
		check("small spark", 55, 28, ice)
		check("star", 33, 6, ice)
		check("moon rim", 50.8, 34, color.RGBA{203, 222, 240, 255})
		check("outside disc", 6, 34, color.RGBA{})
		if img.RGBAAt(0, 0).A != 0 {
			t.Error("emblem covers transparent corner")
		}
	}
}

func TestLunarFlatSilhouette(t *testing.T) {
	quarter := lunarDisc(math.Pi / 2)
	r := quarter.Bounds().Dx() / 2
	shadow, light := quarter.RGBAAt(r/2, r), quarter.RGBAAt(r+r/2, r)
	if shadow == light || shadow.A != 255 || light.A != 255 {
		t.Fatal("moon needs distinct opaque light and shadow")
	}
	for _, phase := range []float64{0, math.Pi / 3, math.Pi / 2, 2 * math.Pi / 3, math.Pi} {
		waxing, waning := lunarDisc(phase), lunarDisc(-phase)
		for y := range 2 * r {
			for x := range 2 * r {
				c := waxing.RGBAAt(x, y)
				if c.A != 0 && c != shadow && c != light {
					t.Fatalf("phase %.2f has texture at %d,%d: %v", phase, x, y, c)
				}
				if waning.RGBAAt(2*r-1-x, y) != c {
					t.Fatalf("phase %.2f does not mirror at %d,%d", phase, x, y)
				}
			}
		}
	}
}

func TestLunarDialRollover(t *testing.T) {
	now := time.Date(2026, 12, 22, 23, 59, 58, 0, time.FixedZone("UTC+5:30", 19800))
	app := nsgotest.Start(t, lunarDial, nsgotest.WallTime(now), nsgotest.Size(60, 60))
	dial := app.Find("id:launcher-lunar-dial")
	if dial.Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("decorative dial intercepts pointer events")
	}
	before := dial.Drawing.Images[0].Pixels
	app.Advance(time.Second)
	if before != app.Find("id:launcher-lunar-dial").Drawing.Images[0].Pixels {
		t.Fatal("regenerated the disc between hourly ticks")
	}
	app.Advance(time.Second)
	after := app.Find("id:launcher-lunar-dial").Drawing.Images[0].Pixels
	want := lunarDisc(lunarPhase(now.Add(2 * time.Second)))
	if before == after || !bytes.Equal(after.Pix, want.Pix) {
		t.Fatal("moon did not refresh at local midnight")
	}
}
