//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"

	"github.com/nsgo-dev/nsgo/desktop"
)

func (w *Window) launcherAction(command, target string) {
	l := w.monitor
	if l == nil || w.closing != nil {
		return
	}
	state := l.state.GetUntracked()
	switch command {
	case "peek", "directory":
		if state.Skin == launcher.SkinDesktop && state.CanDesktop {
			l.setPage(command)
		}
	case "compact", "list", "graph", "settings":
		l.setPage(command)
	case "pin-preview":
		if state.Skin != launcher.SkinDesktop || !state.CanDesktop || state.Page != "peek" {
			return
		}
		state.PreviewPinned = !state.PreviewPinned
		l.prefs.PreviewPinned = state.PreviewPinned
		l.state.Set(state)
		l.save(w.cx)
	case "live-preview":
		if state.Skin != launcher.SkinDesktop || !state.CanDesktop {
			return
		}
		state.LivePreview = !state.LivePreview
		l.prefs.LivePreview = state.LivePreview
		l.state.Set(state)
		l.save(w.cx)
	case "orbit", "hover":
		if !state.FloatingRing() {
			return
		}
		if command == "orbit" {
			l.setPage("orbit")
			return
		}
		state.ManualExpand = !state.ManualExpand
		l.prefs.ManualExpand = state.ManualExpand
		l.state.Set(state)
		l.save(w.cx)
	case "step", "visit", "round", "back":
		if !state.Skin.Stellar() {
			return
		}
		switch command {
		case "back":
			if state.Page == "dialogue" {
				l.setPage(l.stepOrigin)
			} else {
				l.setPage("list")
			}
		case "step", "visit", "round":
			w.inspectStep(state, command, target)
		}
	case "skin":
		skin := launcher.Skin(target)
		if !skin.Valid() || skin == launcher.SkinDesktop && !state.CanDesktop {
			return
		}
		state.Skin, state.Page, state.Dialogue = skin, "list", launcher.Dialogue{}
		if skin == launcher.SkinDesktop {
			state.Page = state.RestingPage()
		}
		l.prefs.Skin = skin
		l.state.Set(state)
		l.save(w.cx)
	case "scope":
		l.prefs.RegisteredOnly = !l.prefs.RegisteredOnly
		l.syncRoots(w)
		l.save(w.cx)
	case "level":
		if !state.CanLevel {
			return
		}
		state.Desktop = !state.Desktop
		l.prefs.Desktop = state.Desktop
		l.state.Set(state)
		l.save(w.cx)
	case "add":
		if l.picking {
			return
		}
		l.picking = true
		projectPicker(l.cx, "", "添加到桌面监控", true, func(path string, err error) {
			l.picking = false
			if err != nil {
				l.notice("无法打开目录，请重新选择。")
				return
			}
			if path != "" {
				w.addMonitorFolders([]string{path})
			}
		})
	case "pause", "resume", "return":
		p := state.Current()
		if !p.Managed || target == "" || target != p.JobID {
			return
		}
		if err := w.controlManagement(p.Root, p.JobID, command); err != nil {
			l.notice(err.Error())
		}
	case "select", "remove", "open", "manage", "sessions":
		root := target
		i := slices.Index(l.prefs.Roots, root)
		if root == "" {
			return
		}
		if i < 0 {
			if command == "select" && slices.ContainsFunc(state.Projects, func(p launcher.Project) bool { return p.Root == root && p.Temporary }) {
				l.selection = root
				l.publish(l.rows, w.ws.path, w.run)
			}
			return
		}
		switch command {
		case "select":
			l.selection = root
			l.prefs.Selected = root
			w.updateLauncherRun()
		case "remove":
			l.prefs.Roots = slices.Delete(l.prefs.Roots, i, i+1)
			if l.prefs.Selected == root {
				l.prefs.Selected = ""
			}
			if state.Current().Root == root {
				l.selection = ""
				l.setPage("list")
			}
			l.syncRoots(w)
			if l.prefs.RegisteredOnly {
				l.notice("已移出监控，项目文件保留。")
			} else {
				l.notice("已取消添加，对话期间仍临时显示。")
			}
		case "open", "manage", "sessions":
			p := state.Current()
			if root != p.Root || p.Temporary || p.Status == "offline" || p.Status == "loading" {
				return
			}
			if command != "open" && (p.Status != "active" || p.Ref == "" || p.Generation == "" ||
				(command == "sessions") != p.SessionShortcut() || command == "manage" && w.executing()) {
				return
			}
			l.main.Focus()
			if p.Status == "uninitialized" {
				if !slices.Contains(w.grants, root) {
					w.grants = append(w.grants, root)
				}
				w.send("launcher-setup", root)
			} else {
				payload, _ := json.Marshal(map[string]string{"path": root, "ref": p.Ref, "generation": p.Generation})
				w.send("launcher-"+command, string(payload))
			}
			l.setPage("compact")
			return
		}
		l.save(w.cx)
	case "home", "projects", "waiting":
		l.main.Focus()
		if command == "projects" {
			w.send("projects", "")
		}
		if command == "waiting" {
			w.send("runs", "")
		}
		l.setPage("compact")
	case "hide":
		if state.Skin.Stellar() {
			l.setPage("compact")
		}
		if !l.main.Visible() && !w.hasSystemEntry() {
			l.main.Focus()
		}
		l.prefs.Hidden = true
		l.save(w.cx)
		l.window.Hide()
	case "quit":
		desktop.RequestQuit(w.cx)
	}
}

// Prefer the observed time to a round number. Only an older bundled host
// without timestamps needs to count repeated visits from the tail.
func (w *Window) inspectStep(s launcher.State, command, target string) {
	p := s.Current()
	if p.Ref == "" || p.Generation == "" || p.Status == "offline" {
		return
	}
	step, round := target, 0
	var at int64
	switch command {
	case "visit":
		n, err := strconv.Atoi(target)
		if err != nil || n < 0 || n >= len(p.Recent) {
			return
		}
		step = p.Recent[n].ID
		if len(p.RecentAt) == len(p.Recent) {
			at = p.RecentAt[n]
			break
		}
		for _, later := range p.Recent[n+1:] {
			if later.ID == step {
				round--
			}
		}
	case "round":
		n, err := strconv.Atoi(target)
		if s.Page != "dialogue" || err != nil || n <= 0 || n > s.Dialogue.Total {
			return
		}
		step, round = s.Dialogue.StepID, n
	}
	if step == "" || !slices.ContainsFunc(p.Steps, func(x launcher.Step) bool { return x.ID == step }) {
		return
	}
	if s.Page != "dialogue" {
		w.monitor.stepOrigin = s.Page
	}
	s.Page = "dialogue"
	next := launcher.Dialogue{StepID: step, Round: round, At: at, Loading: true}
	if command == "round" && s.Skin == launcher.SkinDesktop {
		// Keep the confirmed choices in place while the new visit loads.
		// Its client, time and messages may all differ from the previous one.
		next.Total = s.Dialogue.Total
	}
	s.Dialogue = next
	w.openLauncherDialogue(s)
}

// Accept local folders only. Dropped paths have the same canonicalization as
// paths chosen in the native picker. No changes to the project are made here.
func droppedPath(raw string) string {
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.User != nil || u.Host != "" && !strings.EqualFold(u.Host, "localhost") || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	path := u.Path
	if runtime.GOOS == "windows" && len(path) > 3 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		return ""
	}
	return filepath.Clean(path)
}

func (w *Window) dropMonitorFolders(uris []string) {
	paths := make([]string, 0, len(uris))
	for _, uri := range uris {
		paths = append(paths, droppedPath(uri))
	}
	w.addMonitorFolders(paths)
}

func (w *Window) addMonitorFolders(paths []string) {
	l, cx := w.monitor, w.cx
	go func() {
		var roots []string
		for _, path := range paths {
			if cx.Context().Err() != nil {
				return
			}
			if ws, err := openWorkspace(path); err == nil {
				roots = append(roots, ws.path)
			}
		}
		cx.Post(func() {
			if len(roots) > 0 {
				l.setPage("list")
				l.include(w, roots, true)
				l.notice("已添加项目，有活跃对话时自动显示。")
			}
			if len(roots) != len(paths) {
				l.notice("仅支持可访问的本机项目目录。")
			}
		})
	}()
}

func (l *monitorWindow) include(w *Window, roots []string, selectFirst bool) {
	before := len(l.prefs.Roots)
	for _, root := range roots {
		if root != "" && !slices.Contains(l.prefs.Roots, root) {
			l.prefs.Roots = append(l.prefs.Roots, root)
		}
	}
	if selectFirst && len(roots) > 0 {
		l.selection = roots[0]
		l.prefs.Selected = roots[0]
	}
	if len(l.prefs.Roots) > before {
		l.syncRoots(w)
	} else {
		w.updateLauncherRun()
	}
	l.save(w.cx)
}
