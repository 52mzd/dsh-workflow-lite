//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	splashID = "id:spring-splash"
	filmID   = "id:spring-film"
	posterID = "id:spring-poster"
)

func springFiles(t *testing.T) paths {
	t.Helper()
	dir := t.TempDir()
	for _, holiday := range []string{"christmas", "new-year"} {
		media := filepath.Join(dir, "holidays", holiday)
		if err := os.MkdirAll(media, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"film.mp4", "poster.jpg"} {
			if err := os.WriteFile(filepath.Join(media, name), []byte("test"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return paths{ui: filepath.Join(dir, "ui"), data: filepath.Join(dir, "data")}
}

func springApp(t *testing.T, p paths, env core.Environment) (*nsgotest.App, *Window) {
	t.Helper()
	return springAppAt(t, p, env, time.Date(2026, time.December, 25, 10, 0, 0, 0, time.UTC))
}

// Model the production scopes without opening a WebView or playing audio.
func springAppAt(t *testing.T, p paths, env core.Environment, now time.Time) (*nsgotest.App, *Window) {
	t.Helper()
	w := &Window{ws: &workspace{}}
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		app.SetMainView(func(cx *core.Scope) core.Node {
			// Mirror the main window's hide/reopen behavior without starting a monitor.
			main := desktop.CurrentWindow(cx)
			main.OnClosing(cx, func(c *desktop.WindowClosing) {
				c.Cancel()
				main.Hide()
			})
			desktop.OnReopen(cx, main.Focus)
			editor := core.Func(func(editor *core.Scope) core.Node {
				w.cx = editor
				editor.ProvideAccess(web.LocalAccess{})
				desktop.OnQuitRequest(editor, w.onQuit)
				return w.shell(editor, core.WebView{TestID: "editor", Ref: &w.view, Source: core.WebSrc(web.StartPage), Style: core.Style{FlexGrow: 1}})
			})
			return core.Group{editor, core.Func(func(cx *core.Scope) core.Node { return w.springSplash(cx, p) })}
		})
	}, nsgotest.WallTime(now), nsgotest.Environment(env), nsgotest.Size(1400, 860), nsgotest.ManualFrames())
	return app, w
}

func TestSpringLocalCalendar(t *testing.T) {
	east := time.FixedZone("east", 8*60*60)
	west := time.FixedZone("west", -8*60*60)
	christmas := time.Date(2026, time.December, 25, 0, 0, 0, 0, east)
	afterChristmas := christmas.AddDate(0, 0, 2)
	newYear := time.Date(2027, time.January, 1, 0, 0, 0, 0, east)
	for _, tc := range []struct {
		now    time.Time
		period string
	}{
		{christmas.In(west), ""},
		{christmas, "christmas"},
		{afterChristmas.In(west), "christmas"},
		{afterChristmas, ""},
		{newYear.In(west), ""},
		{newYear, "new-year"},
		{newYear.AddDate(0, 0, 1), ""},
	} {
		t.Run(tc.now.Format(time.RFC3339), func(t *testing.T) {
			p := springFiles(t)
			env := dragEnvironment()
			env.ReduceMotion = false
			app, _ := springAppAt(t, p, env, tc.now)
			if tc.period == "" {
				if _, err := os.Stat(p.data); !os.IsNotExist(err) || app.Exists(splashID) || !app.Exists("id:editor") {
					t.Fatalf("ordinary day mounted a splash or reserved a start: %v", err)
				}
				return
			}
			dir := filepath.Join(filepath.Dir(p.ui), "holidays", "new-year")
			if app.Find(filmID).Video.Source != filepath.Join(dir, "film.mp4") ||
				app.Find(posterID).Image.Source.URI != filepath.Join(dir, "poster.jpg") ||
				app.Find("role:dialog").Props.Label != "小砚元旦 · 恭贺新年" || app.Find(splashID).Props.Label != springHint {
				t.Fatalf("wrong holiday media or greeting\n%s", app.Dump())
			}
			if _, err := os.Stat(filepath.Join(p.data, "holidays", strconv.Itoa(tc.now.Year()), tc.period, "1")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSpringExistingDecemberStarts(t *testing.T) {
	p := springFiles(t)
	// The new package ships only the New Year media, but upgrades keep the old slots.
	if err := os.RemoveAll(filepath.Join(filepath.Dir(p.ui), "holidays", "christmas")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(p.data, "holidays", "2026", "christmas")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{"1", "2"} {
		if err := os.WriteFile(filepath.Join(dir, slot), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	env := dragEnvironment()
	env.ReduceMotion = false
	now := time.Date(2026, time.December, 26, 9, 0, 0, 0, time.UTC)
	third, _ := springAppAt(t, p, env, now)
	if !third.Exists(filmID) || !third.Exists(posterID) {
		t.Fatal("missing New Year greeting on the last December start")
	}
	if _, err := os.Stat(filepath.Join(dir, "3")); err != nil {
		t.Fatal(err)
	}
	fourth, _ := springAppAt(t, p, env, now)
	if fourth.Exists(splashID) || !fourth.Exists("id:editor") {
		t.Fatal("upgrade reset the December count")
	}
}

func TestSpringStartLimit(t *testing.T) {
	p := springFiles(t)
	// An unsuccessful mount has no editor and must not reserve a slot.
	if (&Window{}).springSplash(nil, p) != nil {
		t.Fatal("splash appeared over a load error")
	}
	old := filepath.Join(p.data, "spring")
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{"1", "2", "3"} {
		if err := os.WriteFile(filepath.Join(old, slot), []byte("legacy"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	env := dragEnvironment()
	env.ReduceMotion = false
	for _, tc := range []struct {
		year  int
		month time.Month
		name  string
		days  []int
	}{
		{2026, time.December, "christmas", []int{25, 25, 26, 26}},
		{2027, time.January, "new-year", []int{1, 1, 1, 1}},
		{2027, time.December, "christmas", []int{25, 26, 26, 26}},
		{2028, time.January, "new-year", []int{1}},
	} {
		for i, day := range tc.days {
			now := time.Date(tc.year, tc.month, day, 12, 0, 0, 0, time.UTC)
			app, _ := springAppAt(t, p, env, now)
			want := i < 3
			if app.Exists(splashID) != want || app.Exists(filmID) != want || app.Exists(posterID) != want {
				t.Fatalf("%s start %d: unexpected media\n%s", now, i+1, app.Dump())
			}
			entries, err := os.ReadDir(filepath.Join(p.data, "holidays", strconv.Itoa(tc.year), tc.name))
			if err != nil || len(entries) != min(i+1, 3) {
				t.Fatalf("%s start %d recorded %d markers: %v", now, i+1, len(entries), err)
			}
		}
	}
	for _, slot := range []string{"1", "2", "3"} {
		if data, err := os.ReadFile(filepath.Join(old, slot)); err != nil || string(data) != "legacy" {
			t.Fatalf("changed legacy slot %s: %v", slot, err)
		}
	}
}

func TestSpringConcurrentStarts(t *testing.T) {
	dir := t.TempDir()
	groups := []springHoliday{
		holidayAt(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC)),
		holidayAt(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)),
		holidayAt(time.Date(2027, time.December, 26, 0, 0, 0, 0, time.UTC)),
	}
	shown := make([]atomic.Int32, len(groups))
	var wg sync.WaitGroup
	for range 25 {
		for i, holiday := range groups {
			wg.Go(func() {
				if holiday.claimStart(dir) {
					shown[i].Add(1)
				}
			})
		}
	}
	wg.Wait()
	for i, holiday := range groups {
		if shown[i].Load() != 3 || holiday.claimStart(dir) {
			t.Fatalf("%+v claimed %d slots", holiday, shown[i].Load())
		}
	}
}

func TestSpringReopenAcrossMidnight(t *testing.T) {
	for _, day := range []int{25, 26, 31} {
		now := time.Date(2026, time.December, day, 23, 59, 59, 0, time.UTC)
		t.Run(now.Format(time.DateOnly), func(t *testing.T) {
			christmas := day == 25 || day == 26
			p := springFiles(t)
			env := dragEnvironment()
			env.ReduceMotion = false
			app, w := springAppAt(t, p, env, now)
			editor := app.FindMounted("id:editor").ID
			if christmas {
				app.FirstFrame(filmID)
			}
			app.Advance(2 * time.Second)
			app.Navigate("id:editor", core.WebNavigation{URL: web.StartPage})
			app.Post(func() {
				if w.springSplash(w.cx, p) != nil {
					t.Fatal("same window presented a second splash")
				}
			})
			app.Settle()
			if app.Exists(filmID) != christmas {
				t.Fatal("midnight changed playback")
			}
			app.CloseWindow()
			if len(app.QueryMounted(filmID)) != 0 {
				t.Fatal("hidden window retained the player")
			}
			app.Launch(nsgotest.Launch{})
			if app.Exists(filmID) || app.Exists(posterID) != christmas || app.FindMounted("id:editor").ID != editor {
				t.Fatal("reopen restarted playback or replaced the editor")
			}
			if christmas {
				if slots, err := os.ReadDir(filepath.Join(p.data, "holidays", "2026", "christmas")); err != nil || len(slots) != 1 {
					t.Fatalf("reopen changed the Christmas count: %v, %v", slots, err)
				}
			} else if _, err := os.Stat(p.data); !os.IsNotExist(err) {
				t.Fatalf("reopen reserved a New Year start: %v", err)
			}
		})
	}
}

func TestSpringPlaybackAndInput(t *testing.T) {
	env := dragEnvironment()
	env.ReduceMotion = false
	app, w := springApp(t, springFiles(t), env)
	editor := app.FindMounted("id:editor").ID
	v := app.Find(filmID).Video
	if v.Paused || v.Muted || v.Repeat || v.Source == "" || !app.Find(splashID).Focused || app.Find("id:spring-prompt").Text != springHint {
		t.Fatalf("initial focus, hint or playback incorrect: %+v\n%s", v, app.Dump())
	}
	shellCommand(t, app, w, "studio_chrome", `{"page":"home"}`)
	app.Play(filmID, core.VideoInfo{Duration: 8 * time.Second})
	app.FirstFrame(filmID)
	app.Advance(7 * time.Second)
	app.Progress(filmID, 8*time.Second, 8*time.Second)
	app.Advance(time.Minute)
	app.Key("shift")
	if !app.Exists(posterID) || app.Exists(filmID) || !app.Find(splashID).Focused {
		t.Fatal("film did not stay on the greeting")
	}
	app.KeyDown("k")
	const ink = "id:spring-ink"
	app.Advance(120 * time.Millisecond)
	if opacity := app.Find(ink).Style.Opacity; opacity <= 0 || opacity >= 1 || !app.Exists(posterID) {
		t.Fatal("greeting did not fade into the brush stroke")
	}
	app.Advance(130 * time.Millisecond)
	if app.Find(ink).Style.Opacity != 1 || app.Exists(posterID) {
		t.Fatal("the greeting and workspace must switch under an opaque layer")
	}
	app.Advance(150 * time.Millisecond)
	if opacity := app.Find(ink).Style.Opacity; opacity <= 0 || opacity >= 1 || app.Exists(posterID) {
		t.Fatal("workspace did not fade in independently")
	}
	app.ChooseMenu("文件", "新建工作流…")
	app.ChooseMenu("显示", "快速打开…")
	app.ChooseMenu("显示", "显示或隐藏侧栏")
	app.Advance(time.Second)
	app.KeyDown("k")
	if !app.Find(splashID).Focused {
		t.Fatal("holding a key leaked repeat presses")
	}
	app.KeyUp("k")
	webview := app.Find("id:editor")
	collapsed, _ := app.Storage().GetItem("studio.collapsed")
	if app.Exists(splashID) || w.spring != nil || collapsed != "" || app.Exists("id:quick-open") || len(webview.WebCommands) != 0 || webview.ID != editor {
		t.Fatalf("splash leaked an action or replaced the editor: %+v", webview.WebCommands)
	}
	app.Key("mod+k")
	if !app.Exists("id:quick-open") {
		t.Fatal("shortcut not restored after entering")
	}
}

func TestSpringPhysicalKeys(t *testing.T) {
	start := func(t *testing.T) (*nsgotest.App, *Window) {
		t.Helper()
		env := dragEnvironment()
		env.OS = core.OSWindows
		app, w := springApp(t, springFiles(t), env)
		shellCommand(t, app, w, "studio_chrome", `{"page":"home"}`)
		return app, w
	}
	// KeyCode synthesizes a US key name. Windows can send only the code.
	for _, code := range []string{"Insert", "Pause"} {
		t.Run(code, func(t *testing.T) {
			app, w := start(t)
			event := core.KeyEvent{Code: code}
			app.Post(func() { w.spring.keyDown(event) })
			app.Settle()
			if !app.Exists(splashID) || !w.spring.entering.GetUntracked() {
				t.Fatalf("%s without a key name did not start a guarded entry", code)
			}
			app.Post(func() { w.spring.keyUp(event) })
			app.Settle()
			if app.Exists(splashID) || len(app.Find("id:editor").WebCommands) != 0 {
				t.Fatalf("releasing %s did not enter cleanly", code)
			}
		})
	}
	t.Run("overlapping-enter", func(t *testing.T) {
		app, _ := start(t)
		app.KeyCodeDown("Enter")
		app.KeyCodeDown("NumpadEnter")
		app.KeyCodeUp("Enter")
		if !app.Exists(splashID) {
			t.Fatal("released the input guard while NumpadEnter was still held")
		}
		app.KeyCodeUp("NumpadEnter")
		if app.Exists(splashID) || len(app.Find("id:editor").WebCommands) != 0 {
			t.Fatal("releasing both Enter keys did not enter cleanly")
		}
	})
	t.Run("modifiers", func(t *testing.T) {
		app, w := start(t)
		for _, code := range []string{"ShiftLeft", "ControlRight", "AltLeft", "MetaRight"} {
			app.KeyCode(code)
			app.Post(func() {
				event := core.KeyEvent{Code: code}
				w.spring.keyDown(event)
				w.spring.keyUp(event)
			})
			app.Settle()
			if !app.Exists(splashID) || w.spring.entering.GetUntracked() {
				t.Fatalf("%s started entry on its own", code)
			}
		}
	})
}

func TestSpringLostKeyUp(t *testing.T) {
	app, w := springApp(t, springFiles(t), dragEnvironment())
	shellCommand(t, app, w, "studio_chrome", `{"page":"home"}`)
	app.KeyDown("space")
	app.Advance(800 * time.Millisecond)
	app.KeyDown("space")
	app.Advance(800 * time.Millisecond)
	if !app.Exists(splashID) {
		t.Fatal("ongoing key repeats leaked through the input guard")
	}
	app.Advance(time.Second)
	if w.spring != nil || !app.Exists("id:editor") {
		t.Fatal("a swallowed key-up left the workspace unresponsive")
	}
}

func TestSpringPointerAndAccessibility(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSWindows} {
		t.Run(string(platform), func(t *testing.T) {
			env := dragEnvironment()
			env.OS, env.ReduceMotion = platform, false
			app, w := springApp(t, springFiles(t), env)
			shellCommand(t, app, w, "studio_chrome", `{"page":"home"}`)
			hidden := func() bool {
				for v := app.FindMounted("id:editor"); v != nil; v = v.Parent {
					if v.Props.ElementsHidden {
						return true
					}
				}
				return false
			}
			if !hidden() || app.Find(splashID).Props.PointerEvents != core.PointerEventsBoxOnly {
				t.Fatal("workspace is reachable behind the player")
			}
			// PressAt hit-tests the frontmost view, unlike choosing an AX button.
			app.FirstFrame(filmID)
			app.PressAt(splashID, core.Point{X: 700, Y: 430})
			if !app.Find(filmID).Video.Paused {
				t.Fatal("a click in the movie did not reach the splash")
			}
			app.PressAt(splashID, core.Point{X: 110, Y: 120})
			app.Advance(time.Second)
			if hidden() || app.Exists(splashID) || len(app.Find("id:editor").WebCommands) != 0 {
				t.Fatal("click leaked or accessibility was not restored")
			}
		})
	}
}

func TestSpringEarlyRingEntry(t *testing.T) {
	env := dragEnvironment()
	env.OS, env.ReduceMotion, env.Dark = core.OSWindows, false, true
	app, w := springAppAt(t, springFiles(t), env, time.Date(2027, time.January, 1, 9, 0, 0, 0, time.UTC))
	editor := app.FindMounted("id:editor").ID
	for _, size := range []core.Size{{Width: 1400, Height: 860}, {Width: 850, Height: 570}, {Width: 850, Height: 1100}, {Width: 2200, Height: 570}} {
		app.Resize(size.Width, size.Height)
		video, poster := app.Find(filmID), app.Find(posterID)
		f := video.Bounds().Size
		effects := video.Parent.Style.Effects
		softEdge := effects != nil && effects.Mask != nil
		letterbox := size.Width == 2200 || size.Height == 1100
		if f != poster.Bounds().Size || app.Find(splashID).Bounds().Size != size ||
			math.Abs(float64(f.Width/f.Height-16.0/9)) > .01 || f.Width*.83 > size.Width+1 || f.Height*.92 > size.Height+1 ||
			softEdge != letterbox || letterbox != (f.Width < size.Width || f.Height < size.Height) {
			t.Fatalf("misaligned film %+v, poster %+v or overlay %+v at %+v", video.Bounds(), poster.Bounds(), app.Find(splashID).Bounds(), size)
		}
	}
	app.Key("mod+n")
	if video := app.Find(filmID).Video; !video.Paused || !video.Muted {
		t.Fatal("skipping left the soundtrack active")
	}
	shellCommand(t, app, w, "studio_chrome", `{"ring":true,"page":"home"}`)
	app.Advance(400 * time.Millisecond)
	if w.spring.progress.GetUntracked() != 0 {
		t.Fatal("showed ring before its renderer was ready")
	}
	app.Post(func() { w.ring = &ringReader{} })
	app.Settle()
	app.Advance(50 * time.Millisecond)
	app.Advance(time.Second)
	view := app.Find("id:editor")
	if app.Exists(splashID) || app.Exists(filmID) || !app.Exists("id:ring-shell") || view.ID != editor || len(view.WebCommands) != 0 {
		t.Fatal("shortcut reached the page or did not reveal the active ring")
	}
}

func TestSpringUnavailable(t *testing.T) {
	for _, scenario := range []string{"missing", "empty", "reduced-no-poster", "denied", "no-data"} {
		t.Run(scenario, func(t *testing.T) {
			p := springFiles(t)
			dir := filepath.Join(filepath.Dir(p.ui), "holidays", "new-year")
			env := dragEnvironment()
			env.ReduceMotion = scenario == "reduced-no-poster"
			switch scenario {
			case "missing":
				// Stale Christmas media must not be used as a fallback.
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
			case "empty":
				if err := os.Truncate(filepath.Join(dir, "film.mp4"), 0); err != nil {
					t.Fatal(err)
				}
				fallthrough
			case "reduced-no-poster":
				if err := os.Remove(filepath.Join(dir, "poster.jpg")); err != nil {
					t.Fatal(err)
				}
			case "denied":
				p.data = filepath.Join(dir, "poster.jpg")
			case "no-data":
				p.data = ""
			}
			app, _ := springApp(t, p, env)
			if app.Exists(splashID) || !app.Exists("id:editor") {
				t.Fatal("could not skip unusable splash")
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(p.ui), "data")); !os.IsNotExist(err) {
				t.Fatalf("unavailable media reserved a start: %v", err)
			}
		})
	}
}

func TestSpringFallbacks(t *testing.T) {
	for _, scenario := range []string{"poster-only", "poster-error", "film-only", "film-error", "decode", "no-frame", "stalled", "audio", "reduced", "minimized"} {
		t.Run(scenario, func(t *testing.T) {
			p := springFiles(t)
			dir := filepath.Join(filepath.Dir(p.ui), "holidays", "new-year")
			env := dragEnvironment()
			env.ReduceMotion = scenario == "reduced"
			switch scenario {
			case "poster-only", "poster-error":
				if err := os.Remove(filepath.Join(dir, "film.mp4")); err != nil {
					t.Fatal(err)
				}
			case "film-only", "film-error":
				if err := os.Remove(filepath.Join(dir, "poster.jpg")); err != nil {
					t.Fatal(err)
				}
			}
			app, w := springApp(t, p, env)
			switch scenario {
			case "poster-error":
				app.Report(nsgotest.Event{ID: app.Find(posterID).ID, Kind: nsgotest.EventError, Text: "decode"})
			case "film-only":
				app.FirstFrame(filmID)
				app.Progress(filmID, 8*time.Second, 8*time.Second)
				app.Advance(time.Minute)
			case "decode", "film-error":
				app.VideoError(filmID, "no decoder", core.MediaErrorNoPlayer)
			case "no-frame":
				app.Advance(4 * time.Second)
			case "stalled":
				app.FirstFrame(filmID)
				app.Advance(13 * time.Second)
			case "audio":
				app.PauseVideo(filmID, core.VideoPauseRouteLost)
			case "minimized":
				app.Key("meta+m")
				app.SetEnvironment(env)
			}
			if scenario == "poster-error" || scenario == "film-error" {
				if app.Exists(splashID) || !app.Exists("id:editor") {
					t.Fatal("unusable media blocked entry")
				}
				return
			}
			filmOnly := scenario == "film-only"
			if app.Exists(posterID) == filmOnly || app.Exists(filmID) != filmOnly || !app.Find(splashID).Focused {
				t.Fatal("expected a greeting on the poster or last frame")
			}
			if !filmOnly && app.Find(posterID).Image.Source.URI != filepath.Join(dir, "poster.jpg") {
				t.Fatal("expected the New Year poster")
			}
			shellCommand(t, app, w, "studio_chrome", `{"page":"home"}`)
			app.Press(splashID)
			if !env.ReduceMotion {
				app.Press(splashID)
				app.Advance(time.Second)
			}
			if w.spring != nil || len(app.Find("id:editor").WebCommands) != 0 {
				t.Fatal("click did not enter cleanly")
			}
		})
	}
}

func TestSpringExitBeforeReady(t *testing.T) {
	env := dragEnvironment()
	env.ReduceMotion = false
	app, _ := springApp(t, springFiles(t), env)
	app.Key("escape")
	app.Advance(1100 * time.Millisecond)
	app.Advance(time.Second)
	if app.Exists(splashID) || !app.Exists("id:editor") {
		t.Fatal("unresponsive page held the splash indefinitely")
	}
}

func TestSpringWindowQuit(t *testing.T) {
	for _, platform := range []core.OS{core.OSMacOS, core.OSWindows} {
		t.Run(string(platform), func(t *testing.T) {
			env := dragEnvironment()
			env.OS, env.ReduceMotion = platform, false
			app, w := springApp(t, springFiles(t), env)
			if platform == core.OSMacOS {
				app.Key("meta+q")
			} else {
				app.Key("alt+f4")
			}
			if app.Exists(splashID) || w.closing == nil || app.Quits != 0 {
				t.Fatal("quit did not release media before asking the editor to save")
			}
			shellCommand(t, app, w, "workflow_close_result", `{"id":"`+w.closing.id+`","saved":true}`)
			if app.Quits != 1 {
				t.Fatal("save confirmation failed to quit")
			}
		})
	}
}
