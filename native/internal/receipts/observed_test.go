//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"os"
	"testing"
)

func TestSubscriptionObservedRoots(t *testing.T) {
	root, _, _ := projectFixture(t)
	other, _, _ := projectFixture(t)
	r := New(nil)
	defer r.Close()
	a, b := r.Subscribe().(*Reader), r.Subscribe().(*Reader)
	a.Select(t.Context(), map[string]os.FileInfo{root: nil, other: nil})
	b.Select(t.Context(), map[string]os.FileInfo{other: nil})
	if len(a.Observed()) != 0 {
		t.Fatal("unopened shortcuts should not require repeated history checks")
	}
	if _, err := a.Read(t.Context(), root); err != ErrMissing {
		t.Fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	held := a.Observed()
	if len(held) != 1 || !os.SameFile(info, held[root]) || len(b.Observed()) != 0 || len(r.Observed()) != 0 {
		t.Fatal("observation escaped its subscription")
	}
	delete(held, root)
	b.Select(t.Context(), map[string]os.FileInfo{root: nil})
	if !os.SameFile(info, a.Observed()[root]) || !os.SameFile(info, b.Observed()[root]) {
		t.Fatal("snapshot mutation or unread peer lost a shared observation")
	}
	a.Close()
	if len(a.Observed()) != 0 || !os.SameFile(info, b.Observed()[root]) {
		t.Fatal("closed the wrong observation")
	}
	b.Close()
	if len(b.Observed()) != 0 {
		t.Fatal("closed reader still reports observations")
	}
}
