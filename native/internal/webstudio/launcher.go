//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// Only the event loop owns the window handles and preferences. Workers never
// switch the editor's workspace and cannot forward raw events into a WebView.
type monitorWindow struct {
	main, window *desktop.Window
	cx           *core.Scope
	state        *core.Signal[launcher.State]
	prefs        launcherPrefs
	rows         []launcher.Project
	changes      chan launcherRegistry
	requested    launcherRegistry
	selection    string
	cancel       context.CancelFunc
	done         chan struct{}
	picking      bool
	noticeID     uint64
	activity     *evidence.ActivityReader
	warm         map[ring.StepRequest]*warmTask
	sources      *core.Signal[map[string]*launcherSource]
	stopWarm     func()
	preview      *monitorSession
	dialogue     dialogueReader
	stepOrigin   string
}

type launcherPrefs struct {
	Roots          []string      `json:"roots"`
	Selected       string        `json:"selected"`
	Desktop        bool          `json:"desktop"`
	Hidden         bool          `json:"hidden"`
	ManualExpand   bool          `json:"manualExpand,omitempty"`
	PreviewPinned  bool          `json:"previewPinned,omitempty"`
	LivePreview    bool          `json:"livePreview,omitempty"`
	RegisteredOnly bool          `json:"registeredOnly,omitempty"`
	Skin           launcher.Skin `json:"skin,omitempty"`
}

const launcherKey = "studio.launcher"

// Decode optional appearance settings separately so a malformed value leaves the
// user's project shortcuts, selection and monitoring scope intact.
func parseLauncherPrefs(raw string) launcherPrefs {
	var saved struct {
		launcherPrefs
		Skin          json.RawMessage `json:"skin"`
		PreviewPinned json.RawMessage `json:"previewPinned"`
	}
	if json.Unmarshal([]byte(raw), &saved) != nil {
		return launcherPrefs{}
	}
	saved.launcherPrefs.PreviewPinned = string(saved.PreviewPinned) == "true"
	var skin launcher.Skin
	if json.Unmarshal(saved.Skin, &skin) != nil {
		return saved.launcherPrefs
	}
	// Only previously saved preferences may name the retired floating skin.
	if skin == "arc" {
		skin = launcher.SkinRing
	}
	if skin.Valid() {
		saved.launcherPrefs.Skin = skin
	}
	return saved.launcherPrefs
}

// Open under the native owner before the editor installs its WebView-only
// access policy. The widget needs pointer passthrough in transparent space.
func (w *Window) prepareLauncher(cx *core.Scope) {
	main := desktop.CurrentWindow(cx)
	if main == nil {
		return
	}
	l := &monitorWindow{main: main, changes: make(chan launcherRegistry, 1)}
	if data, ok := cx.Storage().GetItem(launcherKey); ok {
		l.prefs = parseLauncherPrefs(data)
	}
	initial := launcher.State{
		Page: "compact", Skin: l.prefs.Skin, RegisteredOnly: l.prefs.RegisteredOnly,
		ManualExpand: l.prefs.ManualExpand, PreviewPinned: l.prefs.PreviewPinned, LivePreview: l.prefs.LivePreview,
		Desktop: l.prefs.Desktop, CanLevel: desktop.Capabilities(cx).Level,
	}
	l.state = core.NewSignalFunc(cx, initial, func(a, b launcher.State) bool { return reflect.DeepEqual(a, b) })
	width, height := launcher.MonitorSize(initial.Page, initial.Skin)
	win := desktop.OpenWindow(cx, desktop.WindowOptions{
		Key: "studio-launcher", Title: "桌面监控 · " + appName, Width: width, Height: height, Hidden: true,
		Transparent: true, NoShadow: true, SkipTaskbar: true, TitleBar: core.TitleBarHidden,
		PointerEvents: desktop.WindowPointerPainted, Workspaces: desktop.WindowWorkspacesAll,
		Frame:       launcher.InitialFrame(cx, width, height),
		Constraints: core.WindowConstraints{NoResize: true, NoMinimize: true, NoMaximize: true},
	}, func(child *core.Scope) core.Node {
		l.cx = child
		child.Effect(func() {
			s := l.state.GetUntracked()
			if available := launcher.CanDesktop(child); available != s.CanDesktop {
				s.CanDesktop = available
				// The child first learns its display capabilities after creation.
				// A display change must not replace an explicit destination.
				if s.Skin == launcher.SkinDesktop && !l.prefs.Hidden && (s.Page == "compact" || s.Page == "peek") {
					s.Page = s.RestingPage()
				}
				l.state.Set(s)
			}
		})
		orbit := monitorPage(child, w.monitorDir)
		v := launcher.View{
			Documents: w.monitorDocuments, PreviewVisit: w.previewVisit, VisitHistory: w.monitorHistory,
			Orbit: orbit, Canvas: monitorCanvas(orbit), State: l.state.Get, Act: w.launcherAction, Drag: launcher.DragHandle, Drop: w.dropMonitorFolders}
		return v.WindowContent(child)
	})
	if win != nil {
		l.window = win
		w.monitor = l
	}
}

func (w *Window) startLauncher(p paths) {
	l := w.monitor
	if l == nil {
		return
	}
	cx := w.cx
	l.activity = evidence.NewActivityReader()
	w.bindLauncherWarm()
	w.bindLauncherDialogue()
	// A window close keeps the editor, its unsaved history, and the job alive.
	// An explicit app quit still travels through onQuit and the save barrier.
	l.main.OnClosing(cx, func(c *desktop.WindowClosing) {
		if c.Canceled() || w.closing != nil {
			return
		}
		c.Cancel()
		if !l.window.Visible() {
			l.setPage("compact")
			l.window.Show()
		}
		l.main.Hide()
	})
	l.window.OnClosing(cx, func(c *desktop.WindowClosing) { c.Cancel(); w.launcherAction("hide", "") })
	desktop.OnReopen(cx, func() { l.main.Focus() })
	ctx, cancel := context.WithCancel(cx.Context())
	l.cancel = cancel
	l.done = make(chan struct{})
	cx.Cleanup(cancel)
	go func() {
		defer close(l.done)
		watchActiveLauncher(ctx, p, w.host, l.changes, l.activity, func(snapshot launcherSnapshot) {
			cx.Post(func() {
				if ctx.Err() == nil {
					l.sources.Set(snapshot.sources)
					l.publish(snapshot.rows, w.ws.path, w.run)
				}
			})
		})
	}()
	if l.prefs.Roots == nil && w.ws.path != "" {
		l.prefs.Roots = []string{w.ws.path}
	}
	l.syncRoots(w)
	if !l.prefs.Hidden {
		l.window.Show()
	}
}

func (l *monitorWindow) stop() {
	if l != nil && l.stopWarm != nil {
		l.stopWarm()
	}
	if l != nil && l.cancel != nil {
		l.cancel()
		<-l.done
	}
}
func (l *monitorWindow) setPage(page string) {
	s := l.state.GetUntracked()
	s.Page = page
	s.Dialogue = launcher.Dialogue{}
	l.state.Set(s)
}
func (l *monitorWindow) notice(message string) {
	s := l.state.GetUntracked()
	s.Notice = message
	l.state.Set(s)
	l.noticeID++
	ticket := l.noticeID
	if message != "" {
		l.cx.AfterFunc(4*time.Second, func() {
			if ticket == l.noticeID {
				l.notice("")
			}
		})
	}
}

func (l *monitorWindow) save(cx *core.Scope) {
	data, err := json.Marshal(l.prefs)
	if err == nil {
		err = cx.Storage().SetItem(launcherKey, string(data))
	}
	if err != nil {
		l.notice("无法保存监控设置，下次启动需重新选择。")
	}
}

func (l *monitorWindow) syncRoots(w *Window) {
	next := launcherRegistry{roots: slices.Clone(l.prefs.Roots), registeredOnly: l.prefs.RegisteredOnly, receipts: w.receipts}
	if liveRun(w.run) {
		next.runRoot, next.generation = w.ws.path, w.run.Generation
	}
	if !reflect.DeepEqual(next, l.requested) || l.requested.roots == nil {
		if next.registeredOnly != l.requested.registeredOnly || !slices.Equal(next.roots, l.requested.roots) {
			// Revoke the old live scope without dropping independently
			// authorized history when changing the monitor's project list.
			w.switchRingWorkspace(w.ws)
		}
		l.requested = next
		// Coalesce back-to-back updates, including changes while the main window is hidden.
		select {
		case <-l.changes:
		default:
		}
		l.changes <- next
	}
	l.publish(l.rows, w.ws.path, w.run)
}

func liveRun(r *output) bool {
	return r != nil && (r.State == "running" || r.State == "waiting")
}

// Reject late results if the user has since added or removed a directory.
// Always preserve the shortcut order, followed by temporary conversations.
func (prefs launcherPrefs) visibleProjects(rows []launcher.Project, root string, r *output) []launcher.Project {
	registered := make(map[string]bool, len(prefs.Roots))
	for _, path := range prefs.Roots {
		registered[path] = true
	}
	order := slices.Clone(prefs.Roots)
	active := make(map[string]launcher.Project, len(rows))
	for _, p := range rows {
		if p.Temporary == registered[p.Root] || p.Temporary && prefs.RegisteredOnly {
			continue
		}
		if p.Status == "managed" && (!liveRun(r) || p.Root != root || p.Generation != r.Generation) {
			continue
		}
		if p.Temporary {
			order = append(order, p.Root)
		}
		active[p.Root] = p
	}
	// A pending local job can have no client file yet. It may still be
	// actionable even if the user removed the shortcut while the job ran.
	if liveRun(r) && root != "" && (registered[root] || !prefs.RegisteredOnly) {
		p, ok := active[root]
		if !registered[root] && !ok {
			order = append(order, root)
		}
		if !ok || p.Generation != r.Generation || r.Generation == "" && p.Ref != "" {
			p = launcher.Project{Root: root, Name: filepath.Base(root), Temporary: !registered[root], Host: p.Host}
		}
		p.Status = r.State
		if r.Managed {
			p.Managed, p.JobID, p.Phase, p.Round, p.Paused = true, r.ID, r.Phase, r.Round, r.Paused
			if r.PauseRequested {
				p.Phase += " · 将暂停"
			}
			if r.Returning {
				p.Phase += " · 将交还"
			}
		}
		if r.Index >= 0 && r.Index < len(r.Steps) {
			p.Host = combinedHost(p.Host, r.Steps[r.Index].Host)
		}
		active[root] = p
	}
	projects := make([]launcher.Project, 0, len(active))
	for _, path := range order {
		if p, ok := active[path]; ok {
			projects = append(projects, p)
			delete(active, path)
		}
	}
	return projects
}

// Never use a transient conversation as an authorization or persist its path.
// A finished conversation disappears without removing the saved shortcut.
func (l *monitorWindow) publish(rows []launcher.Project, root string, r *output) {
	l.rows = rows
	s := l.state.GetUntracked()
	before := s.Current()
	previous := before.Root
	s.RegisteredOnly = l.prefs.RegisteredOnly
	s.Selected = 0
	s.Waiting = ""
	running := liveRun(r)
	if running && r.Question != nil {
		s.Waiting = map[string]string{"handoff": "待交接", "input": "待输入", "approval": "待审批"}[r.Question.Kind]
		if s.Waiting == "" {
			s.Waiting = "待处理"
		}
	}
	s.Projects = l.prefs.visibleProjects(rows, root, r)
	find := func(path string) int {
		return slices.IndexFunc(s.Projects, func(p launcher.Project) bool { return p.Root == path })
	}
	if i := find(l.selection); i >= 0 {
		s.Selected = i
	} else {
		l.selection = ""
		if i := find(previous); i >= 0 {
			s.Selected = i
		} else if i := find(l.prefs.Selected); i >= 0 {
			s.Selected = i
		}
	}
	after := s.Current()
	if s.Page == "dialogue" && (before.Root != after.Root || before.Ref != after.Ref ||
		before.Generation != after.Generation || before.Temporary != after.Temporary || after.Status == "offline" ||
		!slices.ContainsFunc(after.Steps, func(step launcher.Step) bool { return step.ID == s.Dialogue.StepID })) {
		s.Page, s.Dialogue = "list", launcher.Dialogue{}
	}
	if (s.Page == "graph" || s.Page == "orbit") && previous != "" && after.Root != previous {
		s.Page = "list"
	}
	l.state.Set(s)
}

func (w *Window) updateLauncherRun() {
	if l := w.monitor; l != nil {
		l.syncRoots(w)
	}
}

// Focus moves to the editor when the sidebar is clicked. An inactive window
// can still be in view, while a covered or minimized one needs bringing back.
func (w *Window) launcherExpanded() bool {
	l := w.monitor
	if l == nil || !l.window.Visible() {
		return false
	}
	s := l.state.Get()
	return s.Page != "compact" && !s.Desktop && !desktop.Minimized(l.cx) && l.cx.Env().Lifecycle() != core.LifecycleBackground
}

// Restore ordinary visibility without changing the saved window layer.
func (l *monitorWindow) restore(cx *core.Scope) {
	if s := l.state.GetUntracked(); s.Skin == launcher.SkinDesktop && s.CanDesktop {
		l.setPage(s.RestingPage())
	}
	if l.prefs.Hidden {
		l.prefs.Hidden = false
		l.save(cx)
	}
	l.window.Focus()
}

func (w *Window) showLauncher() {
	l := w.monitor
	unavailable := func() {
		w.cx.ShowAlert(core.AlertConfig{Title: "无法打开桌面监控", Message: "监控窗口不可用，请重新启动应用后再试。"}, nil)
	}
	if l == nil || l.window.Closed() {
		unavailable()
		return
	}
	if w.launcherExpanded() {
		l.setPage("compact")
		return
	}
	state := l.state.GetUntracked()
	if state.Skin == launcher.SkinDesktop && state.CanDesktop {
		l.restore(w.cx)
		return
	}
	state.Page, state.Desktop, state.Dialogue = "list", false, launcher.Dialogue{}
	l.state.Set(state)
	if l.prefs.Hidden || l.prefs.Desktop {
		l.prefs.Hidden, l.prefs.Desktop = false, false
		l.save(w.cx)
	}
	// Focus only raises a window within its current level. Let bindLevel
	// apply the floating level first, and respect a subsequent hide or fold.
	w.cx.Post(func() {
		s := l.state.GetUntracked()
		if l.prefs.Hidden || s.Desktop || s.Page == "compact" {
			return
		}
		l.window.Focus()
		if !l.window.Visible() {
			unavailable()
		}
	})
}
