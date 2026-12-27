//go:build windows || (darwin && !ios)

package launcher

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Exercise the active platform's own text engine (DirectWrite or CoreText).
// Compare the two shell layouts in logical points, not glyph rasterization.
func TestReplayPlatformGeometry(t *testing.T) {
	engine := nsgotest.PlatformTextEngine()
	if engine == nil {
		t.Fatal("native text metrics unavailable")
	}
	for _, display := range []struct {
		size  core.Size
		scale float32
	}{
		{core.Size{Width: 1366, Height: 768}, 1},
		{core.Size{Width: 1120, Height: 640}, 1.25},
		{core.Size{Width: 1280, Height: 720}, 1.5},
		{core.Size{Width: 1920, Height: 1080}, 2},
	} {
		t.Run(fmt.Sprintf("%.0f%%", 100*display.scale), func(t *testing.T) {
			size := display.size
			p := folioProject()
			p.Name, p.Task = "跨端协作 Workflow Lite", "桌面端会话接力与审查"
			p.Paused, p.RecentAt = true, nil
			s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
			var baseline []core.Bounds
			for _, env := range []core.Environment{
				{OS: core.OSMacOS, OSVersion: core.OSVersion{Major: 27}},
				{OS: core.OSWindows, OSVersion: core.OSVersion{Major: 10}},
			} {
				env.PixelRatio = display.scale
				app, _ := directoryApp(t, size, s, nsgotest.Environment(env), nsgotest.TextEngine(engine))
				for i := 0; i < 3; i++ {
					env.Dark, env.IncreaseContrast = i != 0, i == 2
					app.SetEnvironment(env)
					app.Advance(time.Second)
					requireReplayOnly(t, app)
					bounds := func(id string) core.Bounds { return app.Find(id).WindowFrame() }
					card := bounds("id:launcher-flow-card-2.2")
					title, status := bounds("id:launcher-flow-title-2.2"), bounds("id:launcher-flow-state-2.2")
					if title.Size.Width < 40 || title.Origin.X+title.Size.Width > status.Origin.X+1 || status.Origin.X+status.Size.Width > card.Origin.X+card.Size.Width || card != bounds("id:launcher-flow-step-2.2") {
						t.Fatalf("OS=%v clipped review or incorrect target: %v %v %v", env.OS, card, title, status)
					}
					for j, id := range []string{lunarSurface, materialID + "flow", materialID + "reader", "id:launcher-flow-card-2.2", "id:launcher-directory"} {
						b := bounds(id)
						if b.Origin.X < 0 || b.Origin.Y < 0 || b.Size.Width <= 0 || b.Size.Height <= 0 || b.Origin.X+b.Size.Width > size.Width+1 || b.Origin.Y+b.Size.Height > size.Height+1 {
							t.Fatalf("%s left the work area: %v", id, b)
						}
						if len(baseline) <= j {
							baseline = append(baseline, b)
						} else if b != baseline[j] {
							t.Errorf("OS %v dark=%v contrast=%v: %s moved from %v to %v", env.OS, env.Dark, env.IncreaseContrast, id, baseline[j], b)
						}
					}
				}
			}
		})
	}
}
