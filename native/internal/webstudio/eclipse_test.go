//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestEclipseCoversWindowAcrossShellSwitch(t *testing.T) {
	env := dragEnvironment()
	env.ReduceMotion = false
	w := &Window{ws: &workspace{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		return w.shell(cx, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
	}, nsgotest.Environment(env), nsgotest.Size(1100, 780), nsgotest.ManualFrames())
	editor := app.Find("id:editor")
	original := editor.Bounds()
	nav := app.Find("id:workspace-navigation").ID
	const overlay = "id:studio-eclipse"
	update := func(ring, eclipse bool) {
		t.Helper()
		shellCommand(t, app, w, "studio_chrome", fmt.Sprintf(`{"ring":%t,"eclipse":%t,"page":"home"}`, ring, eclipse))
	}
	checkCover := func(width, height core.Points) {
		t.Helper()
		want := core.Bounds{Size: core.Size{Width: width, Height: height}}
		if got := app.Find(overlay).Bounds(); got != want {
			t.Fatalf("eclipse covers %+v, want the entire window %+v", got, want)
		}
	}
	checkMessages := func(count int, last string) {
		t.Helper()
		view := app.Find("id:editor")
		if view.ID != editor.ID {
			t.Fatal("eclipse replaced the WebView")
		}
		sent := view.WebCommands
		if len(sent) != count || count > 0 && !strings.Contains(sent[count-1].Value, `"action":"`+last+`"`) {
			t.Fatalf("expected %d messages ending with %q, got %+v", count, last, sent)
		}
	}

	// Cancelling before the swap must not leave a timer that changes modes later.
	update(false, true)
	app.Advance(250 * time.Millisecond)
	checkCover(1100, 780)
	if opacity := app.Find(overlay).Style.Opacity; opacity <= 0 || opacity >= 1 {
		t.Fatalf("expected a gradual fade, got opacity %g", opacity)
	}
	update(false, false)
	app.Advance(2 * time.Second)
	checkMessages(0, "")
	if app.Exists(overlay) {
		t.Fatal("cancelled eclipse still covers the window")
	}

	for i, entering := range []bool{true, false} {
		update(!entering, true)
		app.Advance(600 * time.Millisecond)
		checkCover(1100, 780)
		if got := len(editor.WebCommands); got != 2*i {
			t.Fatalf("premature swap at 600ms, got %d messages", got)
		}
		app.Resize(1400, 880)
		checkCover(1400, 880)
		app.Advance(200 * time.Millisecond)
		checkMessages(2*i+1, "eclipse-swap")
		if app.Find(overlay).Style.Opacity != 1 {
			t.Fatal("layout switched before the window was obscured")
		}

		// Simulate a delayed React commit. The exit cannot run on the old layout.
		app.Advance(1200 * time.Millisecond)
		checkMessages(2*i+1, "eclipse-swap")
		checkCover(1400, 880)
		if app.Find(overlay).Style.Opacity != 1 {
			t.Fatal("old layout leaked through during a slow commit")
		}
		update(entering, true)
		if app.Exists("id:ring-shell") != entering {
			t.Fatal("destination shell did not mount under the eclipse")
		}
		app.Resize(1100, 780)
		app.Advance(500 * time.Millisecond)
		checkCover(1100, 780)
		checkMessages(2*i+1, "eclipse-swap")
		app.Advance(700 * time.Millisecond)
		checkMessages(2*i+2, "eclipse-done")
		update(entering, false)
		if app.Exists(overlay) {
			t.Fatal("finished eclipse still covers the window")
		}
	}
	app.Advance(2 * time.Second)
	checkMessages(4, "eclipse-done")
	if app.Find("id:workspace-navigation").ID != nav || editor.Bounds() != original {
		t.Fatal("round trip lost the sidebar or changed the editor bounds")
	}

	// A native preference change can precede the WebView's media query.
	env.ReduceMotion = true
	app.SetEnvironment(env)
	update(false, true)
	app.Advance(time.Millisecond)
	checkMessages(5, "eclipse-done")
	if app.Exists(overlay) {
		t.Fatal("reduced motion mounted an eclipse")
	}
}
