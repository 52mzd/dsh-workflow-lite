//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"math"
	"os"
	"path/filepath"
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
	if err := os.Mkdir(filepath.Join(dir, "spring"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"film.mp4", "poster.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, "spring", name), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return paths{ui: filepath.Join(dir, "ui"), data: filepath.Join(dir, "data")}
}

// Model the production scopes without opening a WebView or playing audio.
func springApp(t *testing.T, p paths, env core.Environment) (*nsgotest.App, *Window) {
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
	}, nsgotest.Environment(env), nsgotest.Size(1400, 860), nsgotest.ManualFrames())
	return app, w
}

func TestSpringStartLimit(t *testing.T) {
	p := springFiles(t)
	// An unsuccessful mount has no editor and must not reserve a slot.
	if (&Window{}).springSplash(nil, p) != nil {
		t.Fatal("splash appeared over a load error")
	}
	env := dragEnvironment()
	env.ReduceMotion = false
	for i := 1; i <= 4; i++ {
		app, w := springApp(t, p, env)
		want := i <= 3
		if app.Exists(splashID) != want || app.Exists(filmID) != want || app.Exists(posterID) != want {
			t.Fatalf("unexpected media at start %d\n%s", i, app.Dump())
		}
		app.Navigate("id:editor", core.WebNavigation{URL: web.StartPage})
		app.Post(func() {
			if w.springSplash(w.cx, p) != nil {
				t.Fatal("same window presented the splash twice")
			}
		})
		app.Settle()
		app.CloseWindow()
		app.Launch(nsgotest.Launch{})
		if app.Exists(filmID) || app.Exists(splashID) != want {
			t.Fatalf("reopen restarted the movie at start %d", i)
		}
		entries, err := os.ReadDir(filepath.Join(p.data, "spring"))
		if err != nil || len(entries) != min(i, 3) {
			t.Fatalf("start %d recorded %d markers: %v", i, len(entries), err)
		}
	}
}

func TestSpringConcurrentStarts(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	var shown atomic.Int32
	for range 25 {
		wg.Go(func() {
			if claimSpringStart(dir) {
				shown.Add(1)
			}
		})
	}
	wg.Wait()
	if shown.Load() != 3 || claimSpringStart(dir) {
		t.Fatalf("claimed %d slots", shown.Load())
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
	app, w := springApp(t, springFiles(t), env)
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

func TestSpringFallbacks(t *testing.T) {
	for _, scenario := range []string{"missing", "denied", "poster-only", "decode", "no-frame", "stalled", "audio", "reduced", "minimized"} {
		t.Run(scenario, func(t *testing.T) {
			p := springFiles(t)
			env := dragEnvironment()
			env.ReduceMotion = scenario == "reduced"
			switch scenario {
			case "missing":
				p.ui = filepath.Join(t.TempDir(), "ui")
			case "denied":
				p.data = filepath.Join(filepath.Dir(p.ui), "spring", "poster.jpg")
			case "poster-only":
				if err := os.Remove(filepath.Join(filepath.Dir(p.ui), "spring", "film.mp4")); err != nil {
					t.Fatal(err)
				}
			}
			app, w := springApp(t, p, env)
			switch scenario {
			case "missing", "denied":
				if app.Exists(splashID) || !app.Exists("id:editor") {
					t.Fatal("could not skip unusable splash")
				}
				return
			case "decode":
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
			if !app.Exists(posterID) || app.Exists(filmID) || !app.Find(splashID).Focused {
				t.Fatal("expected a silent greeting")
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
