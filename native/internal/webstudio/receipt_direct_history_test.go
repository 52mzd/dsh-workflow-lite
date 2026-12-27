//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
)

// In live mode the scene can open the first task without requesting roots.
// A stopped receipt must survive the loss of the independent discovery chat,
// even when the first window was already stopped and no task ID was issued.
func TestReceiptDirectHistory(t *testing.T) {
	for _, mode := range []string{"task", "live", "scan", "task-only", "no-card", "no-card-switch", "roots-switch", "alias", "alias-scan", "alias-discovery", "revoke-task", "revoke-live", "revoke-scan"} {
		t.Run(mode, func(t *testing.T) {
			w := lifetimeWindow(t)
			host := "pi"
			if strings.Contains(mode, "scan") || mode == "task-only" {
				host = "opencode"
			}
			ws, win := receiptProject(t, host)
			initial := w.newRingReader()
			w.ring = &initial
			r := w.ring
			runs := t.TempDir()
			scope := r.scope(w.ws, w.ringRegistry(), runs)
			root, path := ws.path, ws.path
			alias := strings.Replace(root, "DirectHistory", "DIRECTHISTORY", 1)
			if strings.HasPrefix(mode, "alias") {
				info, err := os.Stat(alias)
				if os.IsNotExist(err) {
					t.Skip("case-sensitive volume")
				}
				if err != nil || !os.SameFile(info, ws.identity) || alias == root {
					t.Fatal("same-directory alias required", err)
				}
			}
			scan := func(project string) {
				t.Helper()
				if _, err := projects.New(w.data).Scan(t.Context(), project, false); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "scan" || mode == "revoke-scan" {
				scan(root)
			} else {
				scope.Recent = []string{root}
			}
			if mode == "alias-discovery" {
				path = alias
			}
			live := func() []observedCard { return lifetimeLive(t, r, scope) }
			chat := func(id string) func() {
				return lifetimeChat(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions", id+".jsonl"), path)
			}
			end := chat("owner")
			var id string
			detail := func() (int, error) {
				_, err := r.service.Read(t.Context(), scope, []byte(fmt.Sprintf(`{"route":"task","id":%q}`, id)))
				return len(w.host.(*capture).last.Sessions), err
			}
			if mode == "roots-switch" {
				var roots []struct{ ID string }
				lifetimeQuery(t, r, scope, `{"route":"roots"}`, &roots)
				if len(roots) != 1 {
					t.Fatal("missing project")
				}
			}
			if !strings.HasPrefix(mode, "no-card") && mode != "roots-switch" {
				publishLifetimeWindow(t, root, win)
				cards := live()
				if len(cards) != 1 {
					t.Fatal("expected active task", cards)
				}
				id = cards[0].ID
				if mode == "task-only" || mode == "task" || mode == "scan" {
					if n, err := detail(); err != nil || n != 1 {
						t.Fatal("expected registered task", n, err)
					}
				}
			}
			stopped := win
			stopReceipt(&stopped)
			publishLifetimeWindow(t, root, stopped)
			if mode == "task-only" {
				if n, err := detail(); err != nil || n != 0 {
					t.Fatal("detail did not see stop", n, err)
				}
			} else if len(live()) != 0 {
				t.Fatal("stopped task still live")
			}
			end()
			switch mode {
			case "alias":
				scope.Recent = []string{alias}
				path = alias
			case "alias-scan":
				scan(alias)
				scope.Recent = nil
				path = alias
			case "revoke-live", "revoke-task":
				scope.Recent = nil
			case "revoke-scan":
				if err := projects.New(w.data).Remove(t.Context(), root); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "revoke-task" {
				if _, err := detail(); err == nil {
					t.Fatal("revoked task still readable")
				}
			} else if len(live()) != 0 {
				t.Fatal("history enabled discovery")
			}
			if strings.HasSuffix(mode, "-switch") {
				recent, _ := json.Marshal(scope.Recent)
				if err := w.cx.Storage().SetItem(recentKey, string(recent)); err != nil {
					t.Fatal(err)
				}
				other, err := openWorkspace(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				w.useWorkspace(other)
				r = w.ring
				r.activity = w.ringActivity()
				scope = r.scope(w.ws, w.ringRegistry(), runs)
				scope.Recent = w.recentProjects()
			}
			publishLifetimeWindow(t, root, win)
			if mode == "task" || mode == "task-only" || mode == "scan" {
				if n, err := detail(); err != nil || n != 0 {
					t.Fatal("detail lost the stop or its authorization", n, err)
				}
				return
			}
			want := 0
			if strings.HasPrefix(mode, "revoke") {
				scope.Recent = []string{root}
				if _, err := detail(); err == nil {
					t.Fatal("old ID survived withdrawal without roots")
				}
				want = 1
			}
			if len(live()) != 0 {
				t.Fatal("history granted automatic discovery")
			}
			chat("another")
			if got := len(live()); got != want {
				t.Fatalf("after grant change got %d live tasks, want %d", got, want)
			}
		})
	}
}

func TestReceiptDirectHistoryBudget(t *testing.T) {
	w := lifetimeWindow(t)
	r := w.newRingReader()
	scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
	home := os.Getenv("CODEX_HOME")
	for i := 1; i <= 65; i++ {
		ws, win := receiptProject(t, "pi")
		t.Setenv("CODEX_HOME", home)
		scope.Recent = []string{ws.path}
		publishLifetimeWindow(t, ws.path, win)
		end := lifetimeChat(t, filepath.Join(home, fmt.Sprintf("sessions/owner-%d.jsonl", i)), ws.path)
		if len(lifetimeLive(t, &r, scope)) != 1 {
			t.Fatal("lost direct history slot", i)
		}
		end()
		if len(lifetimeLive(t, &r, scope)) != 0 {
			t.Fatal("idle project stayed active", i)
		}
		scope.Recent = nil
		if len(lifetimeLive(t, &r, scope)) != 0 {
			t.Fatal("revoked history stayed active", i)
		}
	}
}

// The old history grant and a new independent chat can change in the
// same poll. The ID is revoked, but the physical observation never ended.
func TestReceiptDirectHistoryHandoff(t *testing.T) {
	for _, route := range []string{"live", "task", "roots"} {
		t.Run(route, func(t *testing.T) {
			w := lifetimeWindow(t)
			ws, win := receiptProject(t, "pi")
			r := w.newRingReader()
			scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
			scope.Recent = []string{ws.path}
			live := func() []observedCard { return lifetimeLive(t, &r, scope) }
			publishLifetimeWindow(t, ws.path, win)
			log := func(name string) string { return filepath.Join(os.Getenv("CODEX_HOME"), "sessions", name+".jsonl") }
			end := lifetimeChat(t, log("first"), ws.path)
			cards := live()
			if len(cards) != 1 {
				t.Fatal("missing registered task")
			}
			stopped := win
			stopReceipt(&stopped)
			publishLifetimeWindow(t, ws.path, stopped)
			if len(live()) != 0 {
				t.Fatal("no stop")
			}
			end()
			if len(live()) != 0 {
				t.Fatal("history gave discovery access")
			}
			lifetimeChat(t, log("second"), ws.path)
			scope.Recent = nil
			publishLifetimeWindow(t, ws.path, win)
			switch route {
			case "task":
				if _, err := r.service.Read(t.Context(), scope, []byte(fmt.Sprintf(`{"route":"task","id":%q}`, cards[0].ID))); err == nil {
					t.Fatal("history ID still valid")
				}
			case "roots":
				var roots []struct{ ID string }
				lifetimeQuery(t, &r, scope, `{"route":"roots"}`, &roots)
				if len(roots) != 0 {
					t.Fatal("new chat registered a project")
				}
			}
			if len(live()) != 0 {
				t.Fatal("history-to-live handoff lost the stop")
			}
		})
	}
}
