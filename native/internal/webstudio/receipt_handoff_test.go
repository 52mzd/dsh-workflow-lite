//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

// The renderer may go directly to history. No live poll has populated a
// discovery list, but the subscription has already observed a stop.
func TestReceiptHistoryHandoff(t *testing.T) {
	for _, first := range []string{"task", "roots", "list", "live"} {
		t.Run(first, func(t *testing.T) {
			w := lifetimeWindow(t)
			ws, win := receiptProject(t, "pi")
			initial := w.newRingReader()
			w.ring = &initial
			registry := projects.New(w.data)
			if _, err := registry.Scan(t.Context(), ws.path, false); err != nil {
				t.Fatal(err)
			}
			runs := t.TempDir()
			scope := w.ring.scope(w.ws, w.ringRegistry(), runs)
			var dirs []struct{ ID, Path string }
			roots := func() { lifetimeQuery(t, w.ring, scope, `{"route":"roots"}`, &dirs) }
			roots()
			if len(dirs) != 1 || dirs[0].Path != ws.path {
				t.Fatal("missing scanned project")
			}
			publishLifetimeWindow(t, ws.path, win)
			list := fmt.Sprintf(`{"route":"list","root":%q}`, dirs[0].ID)
			var cards []observedCard
			lifetimeQuery(t, w.ring, scope, list, &cards)
			if len(cards) != 1 || len(cards[0].Hosts) != 1 {
				t.Fatal("missing historical source")
			}
			detail := fmt.Sprintf(`{"route":"task","id":%q}`, cards[0].ID)
			stopped := win
			stopReceipt(&stopped)
			publishLifetimeWindow(t, ws.path, stopped)
			if _, err := w.ring.service.Read(t.Context(), scope, []byte(detail)); err != nil || len(w.host.(*capture).last.Sessions) != 0 {
				t.Fatal("history missed the stop", err)
			}
			switchProject := func() {
				t.Helper()
				next, err := openWorkspace(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				w.useWorkspace(next)
				w.ring.activity = w.ringActivity()
				scope = w.ring.scope(w.ws, w.ringRegistry(), runs)
			}
			if first == "roots" {
				switchProject()
				if _, err := w.ring.service.Read(t.Context(), scope, []byte(detail)); err != nil {
					t.Fatal("authorized history lost on switch", err)
				}
			}
			log := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/owner.jsonl")
			end := lifetimeChat(t, log, ws.path)
			if err := registry.Remove(t.Context(), ws.path); err != nil {
				t.Fatal(err)
			}
			if first == "list" || first == "live" {
				switchProject()
				switchProject()
			}
			publishLifetimeWindow(t, ws.path, win)
			switch first {
			case "roots":
				roots()
				for _, dir := range dirs {
					if dir.Path == ws.path {
						t.Fatal("independent activity registered the project")
					}
				}
			case "task", "list":
				query := detail
				if first == "list" {
					query = list
				}
				if _, err := w.ring.service.Read(t.Context(), scope, []byte(query)); err == nil {
					t.Fatal("independent activity extended a historical grant")
				}
			}
			live := func() []observedCard { return lifetimeLive(t, w.ring, scope) }
			if len(live()) != 0 {
				t.Fatal("continuous independent activity revived a stopped receipt")
			}
			end()
			roots()
			lifetimeChat(t, log, ws.path)
			if rows := live(); len(rows) != 1 || rows[0].ID == cards[0].ID {
				t.Fatal("last release did not allow a fresh temporary preview")
			}
		})
	}
}

// A live reader can have a cursor without having issued a card. Changing
// monitor settings must preserve the cursor only across uninterrupted grants.
func TestReceiptMonitorHandoff(t *testing.T) {
	for _, mode := range []string{"monitor", "alias", "unicode", "independent", "restricted", "released"} {
		t.Run(mode, func(t *testing.T) {
			w := lifetimeWindow(t)
			ws, win := receiptProject(t, "opencode")
			original, path := ws.path, ws.path
			if mode == "alias" {
				path = handoffAlias(t, ws)
			} else if mode == "unicode" {
				parent, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				original, path = filepath.Join(parent, "caf\u00e9"), filepath.Join(parent, "cafe\u0301")
				if err := os.Rename(ws.path, original); err != nil {
					t.Fatal(err)
				}
				if info, err := os.Stat(path); os.IsNotExist(err) {
					t.Skip("volume distinguishes Unicode spellings")
				} else if err != nil || !os.SameFile(info, ws.identity) {
					t.Fatal("expected two spellings of one directory", err)
				}
			}
			w.monitor = &monitorWindow{}
			w.monitor.prefs.Roots = []string{original}
			initial := w.newRingReader()
			w.ring = &initial
			runs := t.TempDir()
			scope := w.ring.scope(w.ws, w.ringRegistry(), runs)
			stopped := win
			stopReceipt(&stopped)
			publishLifetimeWindow(t, original, stopped)
			if len(lifetimeLive(t, w.ring, scope)) != 0 {
				t.Fatal("unexpected card for a stopped receipt")
			}
			if !os.SameFile(w.ring.receipts.(*receipts.Reader).Observed()[original], ws.identity) {
				t.Fatal("stopped worktree was never observed")
			}
			w.monitor.prefs.RegisteredOnly = mode != "independent"
			w.monitor.prefs.Roots = []string{path}
			if mode == "independent" || mode == "restricted" {
				lifetimeChat(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/owner.jsonl"), ws.path)
				w.monitor.prefs.Roots = nil
			}
			if mode == "released" {
				w.monitor.prefs.Roots = nil
			}
			w.switchRingWorkspace(w.ws)
			if mode == "released" || mode == "restricted" {
				w.monitor.prefs.Roots = []string{path}
				w.switchRingWorkspace(w.ws)
			}
			w.ring.activity = w.ringActivity()
			scope = w.ring.scope(w.ws, w.ringRegistry(), runs)
			publishLifetimeWindow(t, original, win)
			var roots []struct{ Path string }
			lifetimeQuery(t, w.ring, scope, `{"route":"roots"}`, &roots)
			if len(roots) != 0 {
				t.Fatal("monitor granted historical access")
			}
			want := 0
			if mode == "released" || mode == "restricted" {
				want = 1
			}
			if got := len(lifetimeLive(t, w.ring, scope)); got != want {
				t.Fatalf("after handoff got %d active cards, want %d", got, want)
			}
		})
	}
}

func handoffAlias(t *testing.T, ws *workspace) string {
	t.Helper()
	parent := filepath.Dir(ws.path)
	alias := filepath.Join(filepath.Dir(parent), strings.ToUpper(filepath.Base(parent)), filepath.Base(ws.path))
	if info, err := os.Stat(alias); os.IsNotExist(err) {
		t.Skip("case-sensitive volume")
	} else if err != nil || alias == ws.path || !os.SameFile(info, ws.identity) {
		t.Fatal("expected an alias of the same project", err)
	}
	return alias
}

func TestReceiptRootsDoNotAdoptUnopenedHistory(t *testing.T) {
	w := lifetimeWindow(t)
	ws, win := receiptProject(t, "pi")
	publishLifetimeWindow(t, ws.path, win)
	peer := w.receipts.Subscribe()
	defer peer.Close()
	if _, err := peer.Read(t.Context(), ws.path); err != nil {
		t.Fatal(err)
	}
	r := w.newRingReader()
	scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
	scope.Recent = []string{ws.path}
	var roots []struct{ Path string }
	lifetimeQuery(t, &r, scope, `{"route":"roots"}`, &roots)
	if len(roots) != 1 || len(r.receipts.(*receipts.Reader).Observed()) != 0 {
		t.Fatal("listing a shortcut adopted another subscription's cursor")
	}
}

func TestReceiptTemporaryHistoryRelease(t *testing.T) {
	w := lifetimeWindow(t)
	ws, win := receiptProject(t, "pi")
	r := w.newRingReader()
	scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
	publishLifetimeWindow(t, ws.path, win)
	log := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/owner.jsonl")
	end := lifetimeChat(t, log, ws.path)
	cards := lifetimeLive(t, &r, scope)
	if len(cards) != 1 {
		t.Fatal("missing temporary preview")
	}
	query := []byte(fmt.Sprintf(`{"route":"task","id":%q}`, cards[0].ID))
	if _, err := r.service.Read(t.Context(), scope, query); err != nil {
		t.Fatal(err)
	}
	end()
	var dirs []struct{ Path string }
	lifetimeQuery(t, &r, scope, `{"route":"roots"}`, &dirs)
	lifetimeChat(t, log, ws.path)
	if _, err := r.service.Read(t.Context(), scope, query); err == nil {
		t.Fatal("expired temporary ID reopened without a fresh live poll")
	}
}

func TestReceiptHistoryReplacedDirectory(t *testing.T) {
	w := lifetimeWindow(t)
	old, first := receiptProject(t, "pi")
	replacement, second := receiptProject(t, "opencode")
	r := w.newRingReader()
	scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
	scope.Recent = []string{old.path}
	list := func(win receipts.Window) observedCard {
		t.Helper()
		publishLifetimeWindow(t, old.path, win)
		var roots []struct{ ID, Path string }
		lifetimeQuery(t, &r, scope, `{"route":"roots"}`, &roots)
		if len(roots) != 1 {
			t.Fatal("no roots")
		}
		var cards []observedCard
		lifetimeQuery(t, &r, scope, fmt.Sprintf(`{"route":"list","root":%q}`, roots[0].ID), &cards)
		if len(cards) != 1 || len(cards[0].Hosts) != 1 {
			t.Fatalf("no receipt from listed project %+v", cards)
		}
		return cards[0]
	}
	one := list(first)
	if err := os.Rename(old.path, old.path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement.path, old.path); err != nil {
		t.Fatal(err)
	}
	two := list(second)
	if two.ID == one.ID || two.Hosts[0] != "opencode" {
		t.Fatalf("replacement not observed independently %+v %+v", one, two)
	}
}

func TestReceiptHandoffTwoSpellings(t *testing.T) {
	w := lifetimeWindow(t)
	ws, win := receiptProject(t, "opencode")
	alias := handoffAlias(t, ws)
	lifetimeChat(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/owner.jsonl"), ws.path)
	w.monitor = &monitorWindow{}
	w.monitor.prefs.Roots = []string{alias}
	r := w.newRingReader()
	scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
	publishLifetimeWindow(t, ws.path, win)
	rows := lifetimeLive(t, &r, scope)
	if len(rows) == 0 {
		t.Fatal("no preview for the active project")
	}
	for _, row := range rows {
		query := fmt.Sprintf(`{"route":"task","id":%q}`, row.ID)
		if _, err := r.service.Read(t.Context(), scope, []byte(query)); err != nil {
			t.Errorf("direct detail dropped a valid alias %s %v", row.ID, err)
		}
	}
}
