//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/goalterm"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

// No real terminal or host process. The event loop, CLI and binding checks
// remain in the path. Only the final driver responses come from this fixture.
const goalActive = `{"run":"fixture-run","revision":7,"reason":"active","next":"review","step":"2.2","completed":"implement","rounds":2,"requiredFlags":[],"recovery":"resume"}`
const goalStopped = `{"run":"fixture-run","revision":8,"reason":"revoked","next":"revoked"}`
const goalUnknown = `{"run":"another-run","revision":8,"reason":"revoked","next":"revoked"}`

func (g goalFixture) control(status string) string {
	t := g.t
	t.Helper()
	node := filepath.Join(t.TempDir(), "driver-observer")
	mock := `#!/bin/sh
case "$2" in
 status)
   if [ "$#" -gt 6 ] && [ "$7" != "--run=fixture-run" ]; then exit 29; fi
   printf '%s' "$WL_STATUS"
   ;;
 cancel|resume)
   [ "$7" = "--run=fixture-run" ] || exit 33
   printf '%s\n' "$2" >> "$WL_ACTION_LOG"
   printf '%s' "$WL_STOP"
   ;;
 *) exit 44 ;;
esac
`
	if err := os.WriteFile(node, []byte(mock), 0700); err != nil {
		t.Fatal(err)
	}
	g.ws.tools.node = node
	log := node + ".log"
	t.Setenv("WL_STATUS", status)
	t.Setenv("WL_STOP", goalStopped)
	t.Setenv("WL_ACTION_LOG", log)
	return log
}

type fakeGoalTicket struct {
	run           goalterm.Run
	opens, copies int
	closed, fail  bool
}

func (t *fakeGoalTicket) Close() { t.closed = true }
func (t *fakeGoalTicket) Open() error {
	t.opens++
	if t.fail {
		return errors.New("private launch diagnostics")
	}
	return nil
}
func (t *fakeGoalTicket) Command() string {
	t.copies++
	return "one-time command"
}

type goalScreen struct {
	clientScreen
	t *testing.T
}

func (g goalFixture) screen(h *goalHandoff) goalScreen {
	t := g.t
	t.Helper()
	c := clientHarness(t)
	c.window.ws = g.ws
	if err := c.window.cx.Storage().SetItem(clientPathKey(h.snapshot.owner.target.Host), h.snapshot.client.exe); err != nil {
		t.Fatal(err)
	}
	return goalScreen{c, t}
}

func (c goalScreen) issue(a goalAction, fake *fakeGoalTicket) (goalResult, error) {
	t := c.t
	t.Helper()
	data, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var result goalResult
	var done bool
	c.Post(func() {
		c.window.actGoal(data, func(ctx context.Context, run goalterm.Run) (goalTicket, error) {
			fake.run = run
			return fake, nil
		}, func(v any, e error) {
			result, _ = v.(goalResult)
			err, done = e, true
		})
	})
	c.WaitUntil(15*time.Second, func() bool { return done })
	if !done || c.window.launching {
		t.Fatal("action did not settle")
	}
	return result, err
}

func (c goalScreen) attach(fake *fakeGoalTicket) error {
	t := c.t
	t.Helper()
	file, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	done := make(chan error, 1)
	go func() { done <- fake.run(t.Context(), file, file, file) }()
	c.WaitUntil(15*time.Second, func() bool { return len(done) == 1 && !c.window.executing() })
	select {
	case err := <-done:
		return err
	default:
		t.Fatal("mock terminal did not exit")
		return nil
	}
}

func TestSharedGoalTerminalChoices(t *testing.T) {
	g, r, choices := goalActionsFixture(t)
	log := g.control(goalActive)
	h := g.transfer(r, choices[0], nil, &sharedgoal.Resume{})
	c := g.screen(h)
	a := h.action
	first := &fakeGoalTicket{}
	result, err := c.issue(a, first)
	if err != nil || result.Command != "one-time command" || first.opens != 0 || first.copies != 1 {
		t.Fatal("copy launched", result, err)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("action before terminal")
	}
	a.Op = "open"
	unavailable := &fakeGoalTicket{fail: true}
	result, err = c.issue(a, unavailable)
	if err != nil || !result.CanCopy || result.Command != "" || !first.closed || unavailable.opens != 1 || unavailable.copies != 0 ||
		strings.Contains(result.Message, "diagnostics") {
		t.Fatal("open fallback", result, err)
	}
	if err := c.attach(first); !errors.Is(err, errGoalChanged) {
		t.Fatal("superseded handoff", err)
	}
	active := &fakeGoalTicket{}
	result, err = c.issue(a, active)
	if err != nil || active.opens != 1 || active.copies != 0 || result.Command != "" || !unavailable.closed {
		t.Fatal("explicit open", result, err)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("started on open")
	}
	if err := c.attach(active); err != nil {
		t.Fatal(err)
	}
	if err := c.attach(active); err == nil {
		t.Fatal("consumed twice")
	}
	if _, err := c.issue(a, &fakeGoalTicket{}); err == nil {
		t.Fatal("one-time snapshot replayed")
	}
	if data, err := os.ReadFile(log); err != nil || string(data) != "resume\n" {
		t.Fatal("unexpected retry", err, string(data))
	}
}

func TestSharedGoalTerminalConflicts(t *testing.T) {
	g, r, choices := goalActionsFixture(t)
	g.control(goalActive)
	h := g.transfer(r, choices[0], nil, &sharedgoal.Resume{})
	c := g.screen(h)
	w := c.window
	a := h.action
	ticket := &fakeGoalTicket{}
	w.job = &runner.Job{}
	if _, err := c.issue(a, ticket); !errors.Is(err, errGoalBusy) {
		t.Fatal("desktop job bypassed", err)
	}
	w.job = nil
	w.goalLive = h
	if _, err := c.issue(a, ticket); !errors.Is(err, errGoalBusy) {
		t.Fatal("shared run bypassed", err)
	}
	if ticket.run != nil {
		t.Fatal("issued while busy")
	}
	w.goalLive = nil
	if _, err := c.issue(a, ticket); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(a.goalHandle)
	var released bool
	w.handle(web.Request{Cmd: "studio_goal_release", Args: data}, func(v any, err error) { released, _ = v.(bool) })
	if !ticket.closed || !released || c.attach(ticket) == nil {
		t.Fatal("edited form retained its command")
	}
	if _, _, err := g.ws.decodeGoalAction(data); err == nil {
		t.Fatal("missing action")
	}
}

func TestSharedGoalStopConfirmation(t *testing.T) {
	g, r, choices := goalActionsFixture(t)
	log := g.control(goalActive)
	h := g.transfer(r, choices[0], nil, &sharedgoal.Resume{})
	c := g.screen(h)
	a := h.action
	a.Op = "cancel"
	a.Resume = nil
	data, _ := json.Marshal(a)
	ask := func(answer int, before func()) (goalResult, error) {
		t.Helper()
		var done bool
		var result goalResult
		var err error
		c.Post(func() {
			c.window.handle(web.Request{Cmd: "studio_goal_action", Args: data}, func(v any, e error) { result, _ = v.(goalResult); err = e; done = true })
		})
		c.WaitUntil(3*time.Second, func() bool { return done || len(c.Alerts()) > 0 })
		if done || len(c.Alerts()) == 0 || !c.window.launching {
			t.Fatal("missing native confirmation", err)
		}
		msg := c.Alerts()[len(c.Alerts())-1].Message
		if !strings.Contains(msg, a.Task) || !strings.Contains(msg, h.snapshot.owner.target.Host) || strings.Contains(msg, "fixture-run") {
			t.Fatal(msg)
		}
		if before != nil {
			before()
		}
		c.Answer(answer)
		c.WaitUntil(10*time.Second, func() bool { return done })
		if !done || c.window.launching {
			t.Fatal("stop request still pending")
		}
		return result, err
	}
	if _, err := ask(0, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := ask(1, func() { t.Setenv("WL_STATUS", strings.Replace(goalActive, "revision\":7", "revision\":8", 1)) }); !errors.Is(err, errGoalChanged) {
		t.Fatal("revision changed during prompt", err)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("cancelled or stale request dispatched")
	}
	t.Setenv("WL_STATUS", goalActive)
	lock, err := lockWorkspace(g.ws.path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	c.window.goalLive = h
	result, err := ask(1, nil)
	c.window.goalLive = nil
	if err != nil || !strings.Contains(result.Message, "已撤销") {
		t.Fatal("own live driver blocked stop", result, err)
	}
	if _, _, err := g.ws.decodeGoalAction(data); err == nil {
		t.Fatal("stop replayed")
	}
	if b, err := os.ReadFile(log); err != nil || string(b) != "cancel\n" {
		t.Fatal(string(b), err)
	}
}
