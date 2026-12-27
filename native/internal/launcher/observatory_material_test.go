//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const materialID = "id:launcher-material-"

func TestPanelMaterialPreference(t *testing.T) {
	size := core.Size{Width: 1120, Height: 640}
	s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{folioProject()}}
	mac := nsgotest.Environment(core.Environment{OS: core.OSMacOS, OSVersion: core.OSVersion{Major: 26}})
	app, _ := directoryApp(t, size, s, mac)
	web := app.Find(lunarSurface).ID
	click := func(id string) {
		app.Press("id:launcher-" + id)
		app.Advance(time.Second)
	}
	layout := func() [3]core.Bounds {
		return [3]core.Bounds{app.Find(lunarSurface).WindowFrame(), app.Find("id:launcher-flow-card-2.2").WindowFrame(), app.Find("id:launcher-directory").WindowFrame()}
	}
	if !app.Exists(materialID+"flow") || !app.Exists(materialID+"reader") {
		t.Fatal("the initial appearance should protect both sides")
	}
	original := layout()
	click("settings")
	if !app.Find(materialID+"glass").Props.Selected || !app.Exists("text:液态玻璃") {
		t.Fatal("settings did not reflect the default")
	}
	click("material-clear")
	if !app.Find(materialID + "clear").Props.Selected {
		t.Fatal("the material switch did not update")
	}
	click("list")
	if app.Exists(materialID+"flow") || app.Exists(materialID+"reader") || app.Find(lunarSurface).ID != web {
		t.Fatal("clear did not release both materials in place")
	}
	value, ok := app.Storage().GetItem(panelMaterialKey)
	if !ok || value != "clear" {
		t.Fatal("clear preference was not saved")
	}
	reopened, _ := directoryApp(t, size, s, mac, nsgotest.Storage(map[string]string{panelMaterialKey: value}))
	if reopened.Exists(materialID + "flow") {
		t.Fatal("reopening did not restore the transparent side panels")
	}
	click("settings")
	click("material-glass")
	click("list")
	if app.Find(lunarSurface).ID != web || layout() != original || !app.Exists(materialID+"flow") {
		t.Fatal("switching back moved the orbit or its controls")
	}
	if v, _ := app.Storage().GetItem(panelMaterialKey); v != "glass" {
		t.Fatal("glass preference was not saved")
	}
}

func TestPanelMaterialFollowsContent(t *testing.T) {
	for _, size := range []core.Size{{Width: 1120, Height: 640}, {Width: 1440, Height: 900}, {Width: 3440, Height: 1304}} {
		p := folioProject()
		s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
		app, state := directoryApp(t, size, s, nsgotest.Environment(core.Environment{OS: core.OSMacOS, OSVersion: core.OSVersion{Major: 27}}))
		panel := func(id string) core.Bounds {
			t.Helper()
			v := app.Find(materialID + id)
			if v.Props.PointerEvents != core.PointerEventsNone || v.Style.Glass != core.GlassRegular || v.Style.Background != 0 || v.Style.Effects != nil || v.Style.CornerRadius == 0 || len(v.Children) != 0 {
				t.Fatalf("%s needs untinted native glass with no overlays or hit target", id)
			}
			b := v.WindowFrame()
			if b.Origin.X < 0 || b.Origin.Y < 0 || b.Origin.X+b.Size.Width > size.Width || b.Origin.Y+b.Size.Height > size.Height {
				t.Fatalf("%s outside desktop %v: %v", id, size, b)
			}
			return b
		}
		left, right := panel("flow"), panel("reader")
		f := orbitAt(replay, size, orbitFrame{})
		if left.Origin.Y != right.Origin.Y || left.Origin.X+left.Size.Width >= f.x-f.d/2 || right.Origin.X <= f.x+f.d/2 {
			t.Fatalf("misaligned or intersecting orbit: %v, %v, %v", left, right, f)
		}
		tools := app.Find("id:launcher-project-tools").WindowFrame()
		gap := left.Origin.Y + left.Size.Height - tools.Origin.Y - tools.Size.Height
		if gap < 11 || gap > 13 {
			t.Fatalf("map background does not end at tools: gap=%v, %v %v", gap, left, tools)
		}
		app.Press("id:launcher-history")
		app.Advance(time.Second)
		history := panel("reader")
		last := app.Find("id:launcher-visit-3").WindowFrame()
		padding := history.Origin.Y + history.Size.Height - last.Origin.Y - last.Size.Height
		if padding < 10 || padding > 18 || history.Origin.Y != right.Origin.Y {
			t.Fatalf("short history has extra or clipped material: %v, last %v", history, last)
		}
		app.Press("id:launcher-directory")
		app.Advance(time.Second)
		if panel("index").Size.Height > 230 || panel("now").Size.Height > 460 {
			t.Fatal("directory stretched over empty desktop")
		}
		s.Page = preview
		state.Set(&s)
		app.Advance(time.Second)
		app.Hover("id:launcher-tag-0")
		app.Advance(time.Second)
		list, trail := panel("projects"), panel("trail")
		if list.Size.Height > 116 || trail.Size.Height > 182 || list.Origin.X < trail.Origin.X+trail.Size.Width && trail.Origin.X < list.Origin.X+list.Size.Width && list.Origin.Y < trail.Origin.Y+trail.Size.Height && trail.Origin.Y < list.Origin.Y+list.Size.Height {
			t.Fatalf("overlapping or oversized menus: %v %v", list, trail)
		}
		name := app.Find("id:launcher-tag-0 >> App")
		if name.TextShadow.Color != 0 || name.Style.Effects != nil {
			t.Fatal("double shadow on protected text")
		}
	}
}

func TestPanelMaterialFallbacks(t *testing.T) {
	for _, env := range []core.Environment{{OS: core.OSMacOS, IncreaseContrast: true}, {OS: core.OSWindows}, {OS: core.OSLinux}} {
		s := State{Page: preview, Skin: SkinDesktop, CanDesktop: true, Projects: []Project{folioProject()}}
		app, _ := directoryApp(t, core.Size{Width: 1440, Height: 900}, s, nsgotest.Environment(env))
		v := app.Find(materialID + "projects")
		if v.Style.Background == 0 || v.Style.Effects != nil || (env.IncreaseContrast && v.Style.Background&255 != 255) {
			t.Errorf("expected solid contrast or tinted fallback for OS %v", env.OS)
		}
	}
}

func TestPanelInkFollowsMacAppearance(t *testing.T) {
	size := core.Size{Width: 1440, Height: 900}
	s := State{Page: preview, Skin: SkinDesktop, CanDesktop: true, Projects: []Project{folioProject()}}
	env := core.Environment{OS: core.OSMacOS, OSVersion: core.OSVersion{Major: 27}}
	app, _ := directoryApp(t, size, s, nsgotest.Environment(env))
	name := "id:launcher-tag-0 >> App"
	material := materialID + "projects"
	if app.Find(name).TextStyle.Color != core.RGB(0x111114) || app.Find(material).Style.Glass != core.GlassRegular {
		t.Fatal("light appearance needs dark text on regular glass")
	}
	env.Dark = true
	app.SetEnvironment(env)
	app.Advance(time.Second)
	if app.Find(name).TextStyle.Color != core.RGB(0xffffff) || app.Find(material).Style.Glass != core.GlassRegular {
		t.Fatal("dark appearance needs light text on regular glass")
	}
	env.OSVersion.Major = 15
	app.SetEnvironment(env)
	app.Advance(time.Second)
	b := app.Find(material)
	if b.Style.Glass != 0 || b.Style.Background != 0 || b.Style.Material != core.BackdropRegular || b.Style.Effects == nil || b.Style.Effects.BackdropBlur() == 0 {
		t.Fatal("older macOS needs a behind-window material without a tint")
	}
}

func TestWindowsMonitorAppearance(t *testing.T) {
	env := core.Environment{OS: core.OSWindows, OSVersion: core.OSVersion{Major: 10}, PixelRatio: 1.5}
	s := State{Page: preview, Skin: SkinDesktop, CanDesktop: true, Projects: []Project{folioProject()}}
	app, _ := directoryApp(t, core.Size{Width: 1280, Height: 672}, s, nsgotest.Environment(env))
	web := app.Find(lunarSurface).ID
	name := "id:launcher-tag-0 >> App"
	frame := app.Find(name).WindowFrame()
	for _, dark := range []bool{false, true} {
		env.Dark = dark
		app.SetEnvironment(env)
		app.Advance(time.Second)
		panel := app.Find(materialID + "projects").Style
		ink, sheet := core.RGB(0x111114), core.RGB(0xf7f7f9)
		if dark {
			ink, sheet = core.RGB(0xffffff), core.RGB(0x1c1c1e)
		}
		if got := app.Find(name).TextStyle.Color; got != ink {
			t.Errorf("dark=%v: project ink = %v, want %v", dark, got, ink)
		}
		if panel.Glass != core.GlassRegular || panel.Background>>8 != sheet>>8 || panel.Background&255 == 0 {
			t.Errorf("dark=%v: missing Windows lens or matching fallback color: %v %v", dark, panel.Glass, panel.Background)
		}
		if panel.Opacity <= 0 || panel.Opacity >= 1 || app.Find(name).WindowFrame() != frame || app.Find(lunarSurface).ID != web {
			t.Errorf("dark=%v opacity=%v, moved: %v -> %v, web ID %v -> %v", dark, panel.Opacity, frame, app.Find(name).WindowFrame(), web, app.Find(lunarSurface).ID)
		}
	}
	env.IncreaseContrast = true
	app.SetEnvironment(env)
	app.Advance(time.Second)
	if panel := app.Find(materialID + "projects").Style; panel.Glass != 0 || panel.Background&255 != 255 || panel.Opacity != 1 {
		t.Error("contrast mode needs an opaque panel without a lens")
	}
}
