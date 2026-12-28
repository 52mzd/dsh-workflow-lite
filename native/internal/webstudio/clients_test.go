//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type clientScreen struct {
	*nsgotest.App
	window *Window
}

func clientHarness(t *testing.T) clientScreen {
	t.Helper()
	w := &Window{data: t.TempDir(), ws: &workspace{}}
	screen := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		return core.Text{Content: "客户端"}
	}, nsgotest.PendingAlerts())
	return clientScreen{screen, w}
}

func (c clientScreen) command(t *testing.T, name, args string) (any, error) {
	t.Helper()
	var result any
	var failure error
	var answered bool
	if !c.window.clientCommand(web.Request{Cmd: name, Args: []byte(args)}, func(v any, err error) {
		result, failure, answered = v, err, true
	}) {
		t.Fatal("unhandled client command", name)
	}
	c.WaitUntil(3*time.Second, func() bool { return answered })
	return result, failure
}

func (c clientScreen) change(t *testing.T, name, args string) clientInfo {
	t.Helper()
	value, err := c.command(t, name, args)
	if err != nil {
		t.Fatal(err)
	}
	clients, ok := value.([]clientInfo)
	if !ok || len(clients) != 4 || clients[0].Host != "codex" || clients[1].Host != "dsh" || clients[1].Model != "" ||
		clients[2].Host != "opencode" || clients[3].Host != "pi" {
		t.Fatalf("unexpected client list: %+v", value)
	}
	return clients[0]
}

func TestSDKSettingsRequireAnExplicitPair(t *testing.T) {
	c := clientHarness(t)
	t.Setenv("PATH", filepath.Dir(fixtureClient(t, t.TempDir(), "dsh")))
	if _, err := c.command(t, "studio_sdk", `{"model":"alpha","provider":"beta"}`); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{`{"model":""}`, `{"provider":"one"}`, `{"model":"--flag","provider":"two"}`, `{"host":"codex"}`} {
		if _, err := c.command(t, "studio_sdk", args); err == nil {
			t.Fatalf("accepted incomplete or invalid settings %s", args)
		}
	}
	v, err := c.command(t, "studio_sdk", "{ }")
	if err != nil || v.(map[string]string)["model"] != "alpha" || v.(map[string]string)["provider"] != "beta" {
		t.Fatal(v, err)
	}
}

func TestClientChangesOnlyTrustNativeFilePicker(t *testing.T) {
	c := clientHarness(t)
	const codex = `{"host":"codex"}`
	for _, attempt := range []web.Request{
		{Cmd: "studio_pick_client", Args: []byte(`{"host":"codex","path":"/tmp/program"}`)},
		{Cmd: "studio_reset_client", Args: []byte(`{"host":"other"}`)},
		{Cmd: "studio_set_model", Args: []byte(`{"host":"dsh","model":"x"}`)},
		{Cmd: "studio_set_model", Args: []byte(`{"host":"codex","model":"--flag"}`)},
		{Cmd: "studio_set_model", Args: []byte(codex)},
	} {
		if _, err := c.command(t, attempt.Cmd, string(attempt.Args)); err == nil {
			t.Fatalf("accepted invalid settings: %+v", attempt)
		}
	}
	if len(c.FilePicks) != 0 {
		t.Fatal("invalid command showed picker")
	}
	dir := t.TempDir()
	explicit := fixtureClient(t, dir, "selected-codex")
	detected := fixtureClient(t, dir, "codex")
	t.Setenv("PATH", dir)
	if found := c.change(t, "studio_clients", "{}"); found.Path != detected || !found.Available || found.Custom {
		t.Fatal(found)
	}
	c.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: explicit}} }
	client := c.change(t, "studio_pick_client", codex)
	if client.Path != explicit || !client.Available || !client.Custom {
		t.Fatal(client)
	}
	c.PickFiles = nil
	if got := c.change(t, "studio_pick_client", codex); got != client {
		t.Fatal("cancel changed client", got)
	}
	c.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: dir}} }
	if _, err := c.command(t, "studio_pick_client", codex); err == nil {
		t.Fatal("accepted a directory")
	}
	if err := os.Remove(explicit); err != nil {
		t.Fatal(err)
	}
	if got := c.change(t, "studio_clients", "{}"); got.Available || !got.Custom || got.Path != explicit || got.Error == "" {
		t.Fatal("lost selection or fell back silently", got)
	}
	c.change(t, "studio_set_model", `{"host":"codex","model":"  example-1  "}`)
	if got := c.change(t, "studio_reset_client", codex); got.Custom || got.Path != detected || got.Model != "example-1" {
		t.Fatal(got)
	}
	if got := c.change(t, "studio_set_model", `{"host":"codex","model":""}`); got.Model != "" {
		t.Fatal(got)
	}
}

func TestPickerModelAndSelectedExecutableUsedAfterConfirmation(t *testing.T) {
	c := clientHarness(t)
	w := c.window
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	program := fixtureClient(t, dir, "fixture cli")
	c.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: program}} }
	c.change(t, "studio_pick_client", `{"host":"codex"}`)
	client := c.change(t, "studio_set_model", `{"host":"codex","model":"test-model"}`)
	if client.Path != program || !client.Custom {
		t.Fatal("fixture not selected")
	}
	ws, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.ws = ws
	w.host = &capture{result: []byte(fmt.Sprintf(`{"instance":"inst","session":"test","prompt":"fixture","root":%q}`, ws.path))}
	request, err := json.Marshal(map[string]any{"input": launch{Root: ws.path, Instance: "inst", Session: "test", Host: "codex"}})
	if err != nil {
		t.Fatal(err)
	}
	var answerErr error
	var approved bool
	w.launch(request, func(v any, err error) {
		approved, answerErr = v == true, err
	})
	c.Settle()
	if len(c.Alerts()) != 1 || !strings.Contains(c.Alerts()[0].Message, program) || !strings.Contains(c.Alerts()[0].Message, "test-model") {
		t.Fatal("native confirmation should show the chosen program and model", c.Alerts(), answerErr)
	}
	if _, err := c.command(t, "studio_reset_client", `{"host":"codex"}`); err == nil {
		t.Fatal("changed executable while awaiting confirmation")
	}
	c.Answer(0)
	c.WaitUntil(5*time.Second, func() bool { return answerErr != nil || approved && w.job == nil })
	if answerErr != nil || w.run == nil || w.run.State != "finished" || !strings.Contains(w.run.Output, "fixture exec --sandbox read-only --color never --skip-git-repo-check --model test-model -") {
		t.Fatal(answerErr, w.run)
	}
	rows, err := c.command(t, "studio_history", fmt.Sprintf(`{"root":%q}`, ws.path))
	if err != nil {
		t.Fatal(err)
	}
	list := rows.([]historyEntry)
	if len(list) != 1 || list[0].ID != w.run.ID || list[0].Model != "test-model" || list[0].Instance != "inst" {
		t.Fatal(list)
	}
}

func TestClientRecheckAndSDKSkipWorkspace(t *testing.T) {
	t.Setenv("DSH_HOME", t.TempDir())
	c := clientHarness(t)
	project, user, other := t.TempDir(), t.TempDir(), t.TempDir()
	c.window.ws.path = project
	fixtureClient(t, project, "dsh")
	fallback := fixtureClient(t, other, "dsh")
	t.Setenv("PATH", strings.Join([]string{project, user, other}, string(os.PathListSeparator)))
	check := func(expected string) {
		t.Helper()
		v, err := c.command(t, "studio_clients", "{}")
		if err != nil {
			t.Fatal(err)
		}
		client := v.([]clientInfo)[1]
		if client.Host != "dsh" || client.Custom || !client.Available || client.Path != expected {
			t.Fatal(client)
		}
		sdk, err := c.command(t, "studio_sdk", "{}")
		if err != nil || sdk.(map[string]string)["provider"] != "test-company" {
			t.Fatal(sdk, err)
		}
	}
	check(fallback)
	preferred := fixtureClient(t, user, "dsh")
	check(preferred)
	if err := os.Remove(preferred); err != nil {
		t.Fatal(err)
	}
	check(fallback)
}
