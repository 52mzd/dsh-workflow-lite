//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"strings"
	"testing"
)

func TestCanceledOrConflictingLaunchDoesNotLoadOrWritePlan(t *testing.T) {
	c := executionHarness(t)
	svc := &capture{}
	c.window.host = svc
	req := map[string]launch{"input": {Interactive: true, Root: c.root, Host: "codex", Instance: "demo", Workflow: "工作流", Session: "pending", Prompt: "preview"}}
	if _, err := c.invoke("studio_launch", req, func(string) int { return 1 }); err == nil || svc.last.Method != "" || c.window.job != nil {
		t.Fatal("loaded plan despite cancellation")
	}
	held, err := lockWorkspace(c.root)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if _, err := c.invoke("studio_launch", req, func(string) int { return 0 }); err == nil || !strings.Contains(err.Error(), "其他操作") || svc.last.Method != "" || c.window.job != nil {
		t.Fatal("writer lock ignored", err)
	}
}
