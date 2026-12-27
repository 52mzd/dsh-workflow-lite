//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestCachedChecksAreReadOnly(t *testing.T) {
	ctx := t.Context()
	root, snapshot, _ := projectFixture(t)
	simulateCLI(t, root, frameFor(t, snapshot))
	launches := 0
	r := New(func(context.Context) (string, error) {
		launches++
		return os.Executable()
	})
	defer r.Close()
	view := r.Cached()
	unavailable := func() {
		t.Helper()
		bounded, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if _, err := view.Read(bounded, root); err != ErrUnavailable || bounded.Err() != nil {
			t.Fatal("cache opened or waited for an observation")
		}
	}
	unavailable()
	if r.current(root) != nil || launches != 0 {
		t.Fatal("cache claimed a new grant")
	}
	w, err := r.Read(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	active := w.Events[1]
	check := func(id string) map[string]Binding {
		return map[string]Binding{active.Session: {Run: active.Run, ID: id}}
	}
	if !r.CheckBindings(ctx, root, w, check("first"))[active.Session] {
		t.Fatal("missing original binding")
	}
	p := r.current(root)
	p.gate <- struct{}{}
	unavailable()
	<-p.gate
	candidate, err := view.Read(ctx, root)
	if err != nil || !sameWindow(w, candidate) {
		t.Fatal("lost an idle authorized observation")
	}
	if view.CheckBindings(ctx, root, candidate, check("different"))[active.Session] ||
		!view.CheckBindings(ctx, root, candidate, check("first"))[active.Session] {
		t.Fatal("publication modified binding history")
	}
	r.CheckBindings(ctx, root, w, check("different"))
	if view.CheckBindings(ctx, root, candidate, check("first"))[active.Session] {
		t.Fatal("ignored a binding denial")
	}
	peer := w.Events[3]
	valid := map[string]Binding{peer.Session: {Run: peer.Run, ID: "peer"}}
	if !r.CheckBindings(ctx, root, w, valid)[peer.Session] {
		t.Fatal("missing unaffected peer")
	}
	simulateCLI(t, root, frameFor(t, snapshot))
	if len(view.CheckBindings(ctx, root, w, valid)) != 0 || !sameWindow(w, p.window) {
		t.Fatal("reused a changed signal or invalidated shared state")
	}
	r.Forget(root)
	unavailable()
	if launches != 1 || r.current(root) != nil {
		t.Fatal("publication restarted the CLI or reacquired a released grant")
	}
}
