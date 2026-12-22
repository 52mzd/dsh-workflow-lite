//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	lunarButton  = "id:launcher-toggle"
	lunarSurface = "id:launcher-orbit-surface"
	lunarZoom    = "id:launcher-orbit-zoom"
	lunarImage   = "id:launcher-lunar-dial"
)

func coldPreview(t *testing.T, reduced bool) *nsgotest.App {
	t.Helper()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page := core.NewSignal(cx, "compact")
		return View{
			State: func() State { return State{Page: page.Get(), CanDesktop: true, Skin: SkinDesktop} },
			Act:   func(cmd, arg string) { page.Set(cmd) },
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>ring</p>", "")} },
		}.Content(cx)
	}, nsgotest.Environment(core.Environment{ReduceMotion: reduced}), nsgotest.Size(1440, 900), nsgotest.ManualFrames())
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	return app
}

func firstProjection(rev int) string {
	pts := make([]orbitCoord, 48)
	for i := range pts {
		s, c := math.Sincos(2 * math.Pi * float64(i) / float64(len(pts)))
		pts[i] = orbitCoord{.5 + .47*c, .5 + .47*s}
	}
	msg, _ := json.Marshal(orbitReply{Type: "projection", Rev: rev, Outline: pts})
	return string(msg)
}

func TestMoonWaitsForRenderedOrbitBeforeZoom(t *testing.T) {
	app := coldPreview(t, false)
	// WebView may still be starting long after the generic menu clock would finish.
	app.Advance(3 * menuOpen)
	if !app.Exists(lunarImage) {
		t.Fatal("moon disappeared before first frame")
	}
	app.PostMessage(lunarSurface, `{"type":"ready"}`)
	app.PostMessage(lunarSurface, firstProjection(9))
	app.Advance(time.Second)
	if !app.Exists(lunarImage) {
		t.Fatal("stale scene started zoom")
	}
	scale := func() float32 { return app.Find(lunarZoom).Style.Transform.Scale }
	small := scale()
	app.PostMessage(lunarSurface, firstProjection(1))
	app.Advance(140 * time.Millisecond)
	mid := scale()
	if !(small > 0 && small < mid && mid < .4) {
		t.Fatalf("zoom jumped %v -> %v", small, mid)
	}
	app.PostMessage(lunarSurface, firstProjection(1))
	app.Advance(360 * time.Millisecond)
	large := scale()
	if large < .4 || large <= mid || app.Exists(lunarImage) {
		t.Fatalf("not expanded: %v", large)
	}
	app.Hover("id:launcher-anchor")
	app.Advance(time.Second)
	if !app.Exists(lunarSurface) {
		t.Fatal("lost hover at original moon location")
	}
	app.HoverOut()
	app.Advance(hoverClose + 220*time.Millisecond)
	if !app.Exists(lunarSurface) || scale() >= large || scale() <= small {
		t.Fatal("missing reverse zoom")
	}
	app.Advance(250 * time.Millisecond)
	if !app.Exists(lunarButton) || !app.Exists(lunarImage) || app.Exists(lunarSurface) {
		t.Fatal("failed to return to moon")
	}
}

func TestMoonColdCancelFailureAndReducedMotion(t *testing.T) {
	t.Run("leave while loading", func(t *testing.T) {
		app := coldPreview(t, false)
		app.Hover("id:launcher-lunar-hold")
		app.HoverOut()
		app.Advance(hoverClose + time.Second)
		if !app.Exists(lunarButton) || app.Exists(lunarSurface) {
			t.Fatal("leaving during load did not cancel preview")
		}
	})
	t.Run("pin while loading", func(t *testing.T) {
		app := coldPreview(t, false)
		app.Press("id:launcher-lunar-hold")
		app.HoverOut()
		app.Advance(hoverClose + time.Second)
		app.PostMessage(lunarSurface, `{"type":"ready"}`)
		app.PostMessage(lunarSurface, firstProjection(1))
		app.Advance(time.Second)
		if !app.Exists("id:launcher-pin") || app.Exists(lunarImage) {
			t.Fatal("cold pin did not keep preview open")
		}
	})
	t.Run("cancel", func(t *testing.T) {
		app := coldPreview(t, false)
		app.Advance(time.Second)
		app.Key("escape")
		app.Advance(10 * time.Second)
		if !app.Exists(lunarButton) || app.Exists(lunarSurface) {
			t.Fatal("cold preview outlived escape")
		}
	})
	t.Run("fallback", func(t *testing.T) {
		app := coldPreview(t, false)
		app.PostMessage(lunarSurface, `{"type":"error"}`)
		app.Advance(time.Second)
		if !app.Exists("id:launcher-stellar-stars") || app.Exists(lunarImage) {
			t.Fatal("fallback stayed folded")
		}
	})
	t.Run("reduced", func(t *testing.T) {
		app := coldPreview(t, true)
		app.PostMessage(lunarSurface, `{"type":"ready"}`)
		app.PostMessage(lunarSurface, firstProjection(1))
		app.Advance(40 * time.Millisecond)
		if app.Exists(lunarImage) || app.Find(lunarZoom).Style.Transform.Scale < .4 {
			t.Fatal("reduced motion left intermediate frame")
		}
	})
}

func TestMoonColdToolsAndEdgeClearance(t *testing.T) {
	app := coldPreview(t, false)
	app.Advance(time.Second)
	for _, id := range []string{"launcher-stellar-camera", "launcher-standby", "launcher-pin", "launcher-settings", "launcher-anchor"} {
		if app.Exists("id:" + id) {
			t.Errorf("invisible %s still mounted", id)
		}
	}
	if !app.Exists("id:launcher-lunar-hold") {
		t.Error("waiting moon is inert")
	}
	app.PostMessage(lunarSurface, `{"type":"ready"}`)
	app.PostMessage(lunarSurface, firstProjection(1))
	app.Advance(time.Second)
	for _, id := range []string{"launcher-stellar-camera", "launcher-standby", "launcher-pin", "launcher-settings", "launcher-anchor"} {
		if !app.Exists("id:" + id) {
			t.Errorf("missing %s after zoom", id)
		}
	}
	for _, size := range []core.Size{{Width: 1440, Height: 900}, {Width: 1120, Height: 640}, {Width: 3440, Height: 1440}} {
		for _, y := range []core.Points{32, 52, size.Height - 52, size.Height - 32} {
			origin := orbitFrame{size.Width / 2, y, 60}
			f := orbitAt(preview, size, origin)
			if f.y-f.d/2-54 < 0 || f.y+f.d/2+58 > size.Height {
				t.Errorf("toolbar clipped at %v in %v", origin, size)
			}
			if gap := core.Points(math.Abs(float64(f.y-y))) - f.d/2 - 58 - moonFrame/2; gap < 0 {
				t.Errorf("anchor overlaps tools by %.1f pt at %v in %v", -gap, origin, size)
			}
		}
	}
}

func TestMoonReturnButtonClearOfControls(t *testing.T) {
	for _, size := range []core.Size{{Width: 1120, Height: 640}, {Width: 1440, Height: 900}, {Width: 3440, Height: 1440}} {
		for x := moonFrame / 2; x < size.Width-moonFrame/2; x += 23 {
			for y := moonFrame / 2; y < size.Height-moonFrame/2; y += 19 {
				origin := orbitFrame{x, y, 60}
				f := orbitAt(preview, size, origin)
				if f.x-f.d/2 < 0 || f.x+f.d/2 > size.Width || f.y-f.d/2-54 < 0 || f.y+f.d/2+58 > size.Height {
					t.Fatalf("clipped preview at %v in %v: %v", origin, size, f)
				}
				if !f.detached(origin) {
					continue
				}
				check := func(left, top, w, h core.Points) {
					t.Helper()
					if x+moonFrame/2 > left && x-moonFrame/2 < left+w && y+moonFrame/2 > top && y-moonFrame/2 < top+h {
						t.Fatalf("return button at %v overlaps [%v,%v,%v,%v] in %v", origin, left, top, w, h, size)
					}
				}
				check(f.x-64, f.y-f.d/2-54, 128, 44)
				check(f.x-88, f.y+f.d/2+14, 176, 44)
				check(f.x-89, f.y+f.d*.29, 178, 38)
				for i := range 4 {
					_, b := tagPosition(size, f, origin, i, 4, true, false)
					check(b.Origin.X, b.Origin.Y, b.Size.Width, b.Size.Height)
				}
			}
		}
	}
}
