//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const legacySkinKey = "studio.skin"

func TestRetiredStudioSkinDoesNotOverrideTheSystem(t *testing.T) {
	for _, saved := range []string{"", "classic", "astral"} {
		t.Run(saved, func(t *testing.T) {
			w := Window{ws: &workspace{}}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				w.cx = cx
				return w.shell(cx, core.WebView{})
			}, nsgotest.Environment(dragEnvironment()), nsgotest.Storage(map[string]string{legacySkinKey: saved}))
			if !app.Exists("id:sidebar-glass") || len(chromeStyle(w.cx).Gradients) != 0 {
				t.Fatal("legacy preference overrode the system appearance")
			}
			var failure error
			w.handle(web.Request{Cmd: "studio_skin", Args: []byte(`{"skin":"astral"}`)}, func(_ any, err error) { failure = err })
			if failure == nil {
				t.Fatal("legacy skin command was accepted")
			}
			if got, _ := w.cx.Storage().GetItem(legacySkinKey); got != saved {
				t.Fatalf("legacy preference changed to %q", got)
			}
		})
	}
}
