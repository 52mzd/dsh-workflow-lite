package main

import (
	"encoding/json"
	"os/exec"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// The native library must keep the same order, names and prompt text as the
// full editor. Resolve its presets through the real model, including newlines.
func TestLibraryPresetsMatchEditor(t *testing.T) {
	data, err := exec.Command("node", "--experimental-strip-types", "--input-type=module", "-e", `
		import { zh } from '../../src/client/i18n/library.ts'
		import { presetsOf, presetData } from '../../src/client/model/library.ts'
		console.log(JSON.stringify(presetsOf('common').map(p => ({id:p.id, ...presetData(p,k => zh[k])}))))
	`).Output()
	if err != nil {
		t.Fatalf("read editor presets: %v", err)
	}
	var expected []struct{ ID, Label, Description, Prompt string }
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) != len(libraryPresets) {
		t.Fatal("native and full editor preset counts differ")
	}
	for i, item := range libraryPresets {
		preset := expected[i]
		if item.id != preset.ID || item.label != preset.Label || item.description != preset.Description || item.prompt != preset.Prompt {
			t.Errorf("update native preset %q to match %q", item.id, preset.ID)
		}
	}
}

func TestLibraryActions(t *testing.T) {
	g := decodeGraph(t, `{"nodes":[],"edges":[]}`)
	var w *workbench
	opens := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w = &workbench{cx: cx, colors: ui.ColorsOf(cx), current: g, canvas: func() { opens++ },
			busy: core.NewSignal(cx, false), dirty: core.NewSignal(cx, false),
			edits: core.NewSignal(cx, 0), revision: core.NewSignal(cx, 0)}
		return core.Dynamic(func(*core.Scope) core.Node {
			w.revision.Get()
			return w.stepLibrary(g)
		})
	}, nsgotest.Size(212, 480), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Press("role:button 基础")
	if len(app.Query("append")) != 0 {
		t.Fatal("basic group did not collapse")
	}
	app.Press("role:button 基础")
	for _, id := range []string{"resource", "input", "memory", "trigger"} {
		app.Press("library-" + id)
	}
	if opens != 4 || w.dirty.Get() {
		t.Fatal("canvas entries must not append native steps")
	}
	app.Press("append")
	app.ScrollIntoView("library-report")
	app.Press("library-report")
	if len(g.Steps) != 2 || g.Steps[0].Prompt != "" || g.Steps[1].Label != "汇总" || g.Steps[1].Prompt == "" || w.selected != 1 || !w.dirty.Get() {
		t.Fatal("expected blank and summary steps", g.Steps)
	}
	g.CanAppend = false
	w.dirty.Set(false)
	w.redraw()
	app.Advance(0)
	app.Press("append")
	if opens != 5 || w.dirty.Get() || len(g.Steps) != 2 {
		t.Fatalf("complex graph must open the full editor, opens=%d, steps=%d", opens, len(g.Steps))
	}
	app.Press("collapse-library")
	if !w.libraryHidden {
		t.Fatal("could not close library")
	}
}
