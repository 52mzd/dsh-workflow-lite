//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func gitPointer(primary string) string {
	return "gitdir: " + filepath.Join(primary, ".git", "worktrees", "topic") + "\n"
}

func writePointer(t *testing.T, root, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func linkedFixture(t *testing.T) (string, string, Window) {
	t.Helper()
	root, w, _ := projectFixture(t)
	primary, main, _ := projectFixture(t)
	w.Repo = main.Worktree
	writePointer(t, root, gitPointer(primary))
	simulateCLI(t, root, frameFor(t, w))
	return root, primary, w
}

func checkRepository(t *testing.T, r *Reader, root string, want Window) {
	t.Helper()
	w, err := r.Read(t.Context(), root)
	if want.Schema == 0 {
		if err != ErrInvalid || w.Schema != 0 || len(w.Events) != 0 {
			t.Fatalf("unverified repository returned seq=%d err=%v", w.Seq, err)
		}
	} else if err != nil || w.Repo != want.Repo || w.Worktree != want.Worktree || w.Seq != want.Seq {
		t.Fatalf("expected verified repository at seq=%d, got seq=%d err=%v", want.Seq, w.Seq, err)
	}
}

func TestReaderRepositoryIdentity(t *testing.T) {
	for _, change := range []string{"lost-marker", "lost-primary", "replaced", "retarget", "submodule", "primary-link"} {
		t.Run(change, func(t *testing.T) {
			root, primary, w := linkedFixture(t)
			calls := 0
			r := New(func(context.Context) (string, error) { calls++; return os.Executable() })
			defer r.Close()
			for range 10 {
				checkRepository(t, r, root, w)
			}
			rel, err := filepath.Rel(root, primary)
			if err != nil {
				t.Fatal(err)
			}
			writePointer(t, root, gitPointer(rel))
			checkRepository(t, r, root, w)
			writePointer(t, root, gitPointer(primary))
			checkRepository(t, r, root, w)
			if calls != 1 {
				t.Fatal("unchanged physical repository relaunched the CLI", calls)
			}
			marker := filepath.Join(root, ".git")
			restore := func() { writePointer(t, root, gitPointer(primary)) }
			switch change {
			case "lost-marker":
				if err := os.Remove(marker); err != nil {
					t.Fatal(err)
				}
			case "submodule":
				writePointer(t, root, "gitdir: "+filepath.Join(primary, ".git", "modules", "lib"))
			case "retarget":
				peer, _, _ := projectFixture(t)
				st, err := os.Stat(marker)
				if err != nil || int64(len(gitPointer(peer))) != st.Size() {
					t.Fatal("need equal-length pointers", err)
				}
				writePointer(t, root, gitPointer(peer))
				if err := os.Chtimes(marker, st.ModTime(), st.ModTime()); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.Rename(primary, primary+"-old"); err != nil {
					t.Fatal(err)
				}
				if change == "replaced" {
					if err := os.Mkdir(primary, 0700); err != nil {
						t.Fatal(err)
					}
				} else if change == "primary-link" {
					if err := os.Symlink(primary+"-old", primary); err != nil {
						t.Skip("symlinks unavailable")
					}
				}
				restore = func() {
					if change != "lost-primary" {
						if err := os.Remove(primary); err != nil {
							t.Fatal(err)
						}
					}
					if err := os.Rename(primary+"-old", primary); err != nil {
						t.Fatal(err)
					}
				}
			}
			for range 2 {
				checkRepository(t, r, root, Window{})
			}
			restore()
			checkRepository(t, r, root, w)
			if calls != 2 {
				t.Fatal("expected only initial read and immediate recovery", calls)
			}
		})
	}
}

func TestReaderRepositoryColdAndRecovery(t *testing.T) {
	root, primary, w := linkedFixture(t)
	calls := 0
	r := New(func(context.Context) (string, error) { calls++; return os.Executable() })
	defer r.Close()
	// A syntactically valid CLI response from another repo is insufficient.
	writePointer(t, root, "gitdir: ../super/.git/modules/lib")
	for range 2 {
		checkRepository(t, r, root, Window{})
	}
	if calls != 1 {
		t.Fatal("unchanged rejected response bypassed backoff", calls)
	}
	writePointer(t, root, gitPointer(primary))
	checkRepository(t, r, root, w)
	r.Forget(root)
	if err := os.Rename(primary, primary+"-old"); err != nil {
		t.Fatal(err)
	}
	checkRepository(t, r, root, Window{})
	if err := os.Rename(primary+"-old", primary); err != nil {
		t.Fatal(err)
	}
	checkRepository(t, r, root, w)
	r.Forget(root)
	// Submodules keep the worktree's own ID, even with an existing parent.
	writePointer(t, root, "gitdir: "+filepath.Join(primary, ".git", "modules", "lib"))
	w.Repo = w.Worktree
	simulateCLI(t, root, frameFor(t, w))
	checkRepository(t, r, root, w)
	writePointer(t, root, gitPointer(primary))
	checkRepository(t, r, root, Window{})
}

func TestReaderRepositoryUnsafeMarker(t *testing.T) {
	root, primary, _ := linkedFixture(t)
	marker := filepath.Join(root, ".git")
	r := New(func(context.Context) (string, error) { t.Fatal("unsafe marker started CLI"); return "", nil })
	defer r.Close()
	for _, text := range []string{
		"", "broken", "gitdir: ", "gitdir: one\nother", "gitdir: bad\x00path",
		gitPointer(primary) + strings.Repeat(" ", 4096),
		gitPointer(filepath.VolumeName(root) + string(filepath.Separator)),
	} {
		writePointer(t, root, text)
		checkRepository(t, r, root, Window{})
	}
	writePointer(t, root, gitPointer(primary))
	alias := filepath.Join(root, "marker")
	if err := os.Link(marker, alias); err != nil {
		t.Skip("hard links unavailable")
	}
	checkRepository(t, r, root, Window{})
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(alias, marker); err != nil {
		t.Skip("symlinks unavailable")
	}
	checkRepository(t, r, root, Window{})
}

func TestReaderRepositoryTransitions(t *testing.T) {
	for _, change := range []string{"resolve", "fetch", "confirm"} {
		t.Run(change, func(t *testing.T) {
			root, primary, w := linkedFixture(t)
			marker := filepath.Join(root, ".git")
			calls := 0
			r := New(func(context.Context) (string, error) {
				calls++
				if change == "resolve" && calls == 1 {
					if err := os.Remove(marker); err != nil {
						t.Fatal(err)
					}
				}
				if change == "confirm" && calls == 2 {
					return "", ErrUnavailable
				}
				return os.Executable()
			})
			defer r.Close()
			switch change {
			case "confirm":
				for i, e := range w.Events {
					if e.Host == "pi" {
						w.Events[i].Session = evidence.WorkflowHash("pi_main")
					}
				}
				simulateCLI(t, root, frameFor(t, w))
				checkRepository(t, r, root, w)
				if err := os.Remove(marker); err != nil {
					t.Fatal(err)
				}
				if got := r.ConfirmSessions(t.Context(), root, w, map[string]string{"pi_main": w.Events[0].TaskRef}); len(got) != 0 || calls != 1 {
					t.Fatal("resolved a session after repository loss", calls)
				}
				return
			case "fetch":
				// The fixture child writes its cursor before returning the frame.
				if err := os.Symlink(marker, filepath.Join(root, "cursor")); err != nil {
					t.Skip("symlinks unavailable")
				}
			}
			checkRepository(t, r, root, Window{})
			cursor := filepath.Join(root, "cursor")
			if change == "resolve" {
				if _, err := os.Stat(cursor); !os.IsNotExist(err) {
					t.Fatal("child launched in replaced repository")
				}
			} else if err := os.Remove(cursor); err != nil {
				t.Fatal(err)
			}
			writePointer(t, root, gitPointer(primary))
			checkRepository(t, r, root, w)
		})
	}
}

func TestReaderRepositoryKeepsWatermark(t *testing.T) {
	root, active, stopped := projectFixture(t)
	primary, main, _ := projectFixture(t)
	active.Repo, stopped.Repo, stopped.Reset = main.Worktree, main.Worktree, true
	writePointer(t, root, gitPointer(primary))
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	simulateCLI(t, root, frameFor(t, stopped))
	checkRepository(t, r, root, stopped)
	if err := os.Remove(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	checkRepository(t, r, root, Window{})
	writePointer(t, root, gitPointer(primary))
	simulateCLI(t, root, frameFor(t, active))
	checkRepository(t, r, root, Window{})
	simulateCLI(t, root, frameFor(t, stopped))
	checkRepository(t, r, root, stopped)
}
