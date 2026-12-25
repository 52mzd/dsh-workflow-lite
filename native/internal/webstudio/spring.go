//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type springHoliday struct {
	year   int
	period string
}

// Use the date in the wall clock's location once, even if playback or
// a later tray reopen crosses midnight. Keep the original counting periods
// even while both holidays show the New Year film.
func holidayAt(now time.Time) springHoliday {
	year, month, day := now.Date()
	switch {
	case month == time.December && (day == 25 || day == 26):
		return springHoliday{year, "christmas"}
	case month == time.January && day == 1:
		return springHoliday{year, "new-year"}
	}
	return springHoliday{}
}

// An empty file is the entire record. Exclusive creation commits one start
// even if the process exits mid-film, without reading or rewriting a counter.
func (h springHoliday) claimStart(data string) bool {
	if data == "" || h.period == "" {
		return false
	}
	dir := filepath.Join(data, "holidays", strconv.Itoa(h.year), h.period)
	if _, err := os.Lstat(filepath.Join(dir, "3")); !errors.Is(err, os.ErrNotExist) || os.MkdirAll(dir, 0700) != nil {
		return false
	}
	for _, slot := range []string{"1", "2", "3"} {
		f, err := os.OpenFile(filepath.Join(dir, slot), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			return f.Close() == nil
		}
		if !errors.Is(err, os.ErrExist) {
			return false
		}
	}
	return false
}

func (w *Window) springSplash(cx *core.Scope, p paths) core.Node {
	// Only a successfully mounted editor creates the workspace shell.
	if w.splashOpen == nil || w.didSpring {
		return nil
	}
	w.didSpring = true
	holiday := holidayAt(cx.WallTime())
	if holiday.period == "" {
		return nil
	}
	asset := func(name string) string {
		path := filepath.Join(filepath.Dir(p.ui), "holidays", "new-year", name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return path
		}
		return ""
	}
	film, poster := asset("film.mp4"), asset("poster.jpg")
	if poster == "" && (film == "" || cx.Env().ReduceMotion()) {
		return nil
	}
	if !holiday.claimStart(p.data) {
		return nil
	}
	w.splashOpen.Set(true)
	return core.Show{When: w.splashOpen.Get, Then: func(cx *core.Scope) core.Node {
		s := &springScreen{
			cx: cx, window: w,
			entering: core.NewSignal(cx, false), progress: core.NewSignal(cx, 0.0),
			held: make(map[string]bool),
		}
		w.spring = s
		cx.Cleanup(func() { w.spring = nil })
		return s.view(film, poster)
	}}
}

// A native menu accelerator can run before the focused view hears the
// key. Keep editor intents separate from background and quit messages.
func (w *Window) workspaceAction(run func()) func() {
	return func() {
		if w.spring != nil {
			w.spring.enter()
			return
		}
		run()
	}
}

type springScreen struct {
	cx        *core.Scope
	window    *Window
	entering  *core.Signal[bool]
	progress  *core.Signal[float64]
	hasChrome bool
	held      map[string]bool
	release   func() bool
	focus     core.Ref
}

func (s *springScreen) dismiss() {
	s.window.splashOpen.Set(false)
}

// Windows can report a code without a key name. The code also distinguishes
// keys that share a name, such as Enter and NumpadEnter.
func springKey(e core.KeyEvent) string {
	// A modifier alone might be the start of a system shortcut.
	switch e.Key {
	case "shift", "ctrl", "alt", "meta":
		return ""
	}
	switch e.Code {
	case "ShiftLeft", "ShiftRight", "ControlLeft", "ControlRight", "AltLeft", "AltRight", "MetaLeft", "MetaRight":
		return ""
	case "":
		return e.Key
	}
	return e.Code
}

func (s *springScreen) keyDown(e core.KeyEvent) bool {
	switch e.Shortcut() {
	case "meta+q", "ctrl+q", "alt+f4", "meta+h", "meta+m", "meta+w":
		return false
	}
	key := springKey(e)
	if key == "" {
		return true
	}
	s.held[key] = true
	if s.progress.GetUntracked() == 1 {
		s.finish()
	} else {
		s.enter()
	}
	return true
}

func (s *springScreen) keyUp(e core.KeyEvent) {
	delete(s.held, springKey(e))
	if len(s.held) == 0 && s.progress.GetUntracked() == 1 {
		s.dismiss()
	}
}

func (s *springScreen) finish() {
	if len(s.held) == 0 {
		s.dismiss()
		return
	}
	// Swallow auto-repeat until key-up. If focus changes and the OS
	// loses the release, one second of quiet also releases the modal.
	if s.release != nil {
		s.release()
	}
	s.release = s.cx.AfterFunc(time.Second, s.dismiss)
}

func (s *springScreen) enter() {
	if s.entering.GetUntracked() {
		return
	}
	// Pause and mute on the current frame, even on a very early skip.
	s.entering.Set(true)
	s.cx.Run(func() { s.reveal(s.cx.Now().Add(time.Second)) })
}

func (s *springScreen) reveal(deadline time.Time) {
	// The restored layout arrives with studio_chrome. The lazy ring
	// starts requesting data once its renderer has been set up.
	w := s.window
	if (!s.hasChrome || w.chrome.GetUntracked().Ring && w.ring == nil) && s.cx.Now().Before(deadline) {
		s.cx.AfterFunc(32*time.Millisecond, func() { s.reveal(deadline) })
		return
	}
	step := func(t float64) {
		s.progress.Set(t)
		if t == 1 {
			s.finish()
		}
	}
	if s.cx.Env().ReduceMotion() {
		step(1)
		return
	}
	s.cx.Animate(560*time.Millisecond, core.Linear, step)
}

func (s *springScreen) view(film, poster string) core.Node {
	cx := s.cx
	play := core.NewSignal(cx, false)
	still := func() {
		play.Set(false)
		if poster == "" {
			s.dismiss()
		}
	}
	main := desktop.CurrentWindow(cx)
	shown := false
	cx.Effect(func() {
		env := cx.Env()
		hidden := env.Minimized() || env.Lifecycle() == core.LifecycleBackground || main != nil && !main.Visible()
		if hidden {
			// Some platforms start in the background before first show.
			if shown {
				if s.entering.GetUntracked() {
					s.dismiss()
				} else {
					still()
				}
			}
			return
		}
		if !shown {
			shown = true
			play.Set(film != "" && !env.ReduceMotion())
		}
		if env.ReduceMotion() {
			still()
		}
		s.focus.Focus()
	})
	// Decode the final image under the film, ready to swap in without
	// a flash when playback ends or the platform reports a media error.
	var image core.Node
	if poster != "" {
		image = core.Image{
			TestID: "spring-poster", Class: "absolute inset-0", Source: core.Src(poster),
			ResizeMode: core.Contain, ElementsHidden: true,
			OnError: func(error) {
				poster = ""
				if !play.GetUntracked() {
					s.dismiss()
				}
			},
		}
	}
	movie := core.Show{When: play.Get, Then: func(cx *core.Scope) core.Node {
		// A missing decoder can also leave an empty player without an error.
		wait := cx.AfterFunc(3*time.Second, still)
		timeout := cx.AfterFunc(12*time.Second, still)
		return core.Video{
			TestID: "spring-film", Class: "absolute inset-0", Source: film, ResizeMode: core.Contain,
			Style:      core.Style{Background: springNight},
			PausedFunc: s.entering.Get, MutedFunc: s.entering.Get,
			OnFirstFrame: func() { wait() }, OnError: func(error) { still() },
			OnPause: func(core.VideoPauseReason) {
				if !s.entering.GetUntracked() {
					still()
				}
			},
			OnEnd: func() {
				timeout()
				if poster != "" {
					still()
				}
			},
		}
	}}
	return core.Modal{
		Label: "小砚元旦 · 恭贺新年", Animation: core.ModalNone,
		OnShown: s.focus.Focus, OnRequestClose: func(string) { s.enter() },
		Children: []core.Node{core.View{
			TestID: "spring-splash", Ref: &s.focus, Class: "absolute inset-0",
			Role: core.RoleButton, Label: springHint, PointerEvents: core.PointerEventsBoxOnly,
			OnPress: func(core.PressEvent) { s.enter() }, OnKeyDown: s.keyDown, OnKeyUp: s.keyUp,
			Children: []core.Node{
				core.Show{When: func() bool { return s.progress.Get() < springHandoff },
					Then: func(*core.Scope) core.Node { return s.artwork(image, movie) }},
				s.brush(),
			},
		}},
	}
}
