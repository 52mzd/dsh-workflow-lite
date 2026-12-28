package sharedgoal

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T) (Target, Plan) {
	return Target{Root: t.TempDir(), Host: "pi", Key: "pi_fixture", Task: ".specrune/tasks/12-28-demo"},
		Plan{Files: []string{"result.txt"}, Read: []string{"check.mjs"}, Verify: `["node", "check.mjs"]`, Repairs: new(2)}
}

func TestReadOnlyArguments(t *testing.T) {
	target, plan := fixture(t)
	plan.Files = []string{"src/app/[id]/page.tsx", "docs/使用 说明.md", "--commit"}
	plan.Tests, plan.Assertion, plan.Verify = []string{"test.go"}, "--archive", "@checks.json"
	plan.Finish = true
	for _, host := range []string{"pi", "codex", "opencode", "dsh"} {
		target.Host, target.Key = host, host+"_fixture"
		status, err := target.StatusArgs()
		if err != nil || !slices.Equal(status, []string{"status", "--context-key", target.Key, "--task", target.Task}) {
			t.Fatalf("%s status: %v %v", host, status, err)
		}
		for n := range 3 {
			plan.Repairs = &n
			args, err := target.PreviewArgs(plan)
			expected := []string{"preview", "--context-key", target.Key, "--task", target.Task,
				"--file=src/app/[id]/page.tsx", "--file=docs/使用 说明.md", "--file=--commit",
				"--test-file=test.go", "--read=check.mjs", "--verify=@checks.json",
				[]string{"--rounds=1", "--rounds=2", "--rounds=3"}[n], "--assertion=--archive", "--finish"}
			if err != nil || !slices.Equal(args, expected) {
				t.Fatalf("%s preview: %v %v", host, args, err)
			}
		}
	}
}

func TestRejectAmbiguousTargetAndPlan(t *testing.T) {
	target, plan := fixture(t)
	for _, bad := range []Target{
		{".", target.Host, target.Key, target.Task},
		{target.Root, "other", "other_x", target.Task},
		{target.Root, "dsh", target.Key, target.Task},
		{target.Root, "pi", "pi_process_123", target.Task},
		{target.Root, "pi", "pi_", target.Task},
		{target.Root, "pi", "pi_user --run", target.Task},
		{target.Root, "pi", target.Key, "demo"},
		{target.Root, "pi", target.Key, ".specrune/tasks/../demo"},
		{target.Root, "pi", target.Key, ".specrune/tasks/archive"},
	} {
		_, status := bad.StatusArgs()
		_, preview := bad.PreviewArgs(plan)
		if status == nil || preview == nil {
			t.Fatalf("invalid target accepted: %+v", bad)
		}
	}
	for _, mutate := range []func(*Plan){
		func(p *Plan) { p.Repairs = nil },
		func(p *Plan) { p.Repairs = new(-1) },
		func(p *Plan) { p.Repairs = new(3) },
		func(p *Plan) { p.Archive = true },
		func(p *Plan) { p.Files = nil },
		func(p *Plan) { p.Read = []string{"Result.txt"} },
		func(p *Plan) { p.Tests = []string{"test.go"} },
		func(p *Plan) { p.Assertion = "failed\n--commit" },
	} {
		bad := plan
		mutate(&bad)
		if args, err := target.PreviewArgs(bad); err == nil {
			t.Errorf("invalid plan accepted: %v", args)
		}
	}
	for _, verify := range []string{"", "@", "check.sh", "[]", "{}", `["node",""]`, `["node",4]`, `["a\u0000b"]`,
		"@../x", "@/root", "@.specrune/config", "@a/.env", "@a\\b", "@a/*.js", "@a//b", "@check.mjs"} {
		plan.Verify = verify
		if _, err := target.PreviewArgs(plan); err == nil {
			t.Errorf("invalid verify accepted: %q", verify)
		}
	}
}

func encode(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func summary(target Target) map[string]any {
	return map[string]any{
		"root": target.Root, "host": target.Host, "key": target.Key, "taskRef": target.Task, "branch": "trial",
		"grants": []string{"implement", "review", "fix"}, "rounds": 3, "writable": []string{"result.txt"},
		"tests": []string{}, "context": []string{"check.mjs"}, "verify": []string{"node", "check.mjs"},
		"materials": []string{".specrune/spec/backend/index.md", target.Task + "/prd.md"}, "criteria": 1,
		"deliverables": map[string][]string{"AC1": {"result.txt"}}, "next": "implement", "step": "2.1", "steps": 110,
		"endpoint": "review", "scope": strings.Repeat("f", 24), "notice": "private-note",
		"initial": map[string]any{"head": strings.Repeat("a", 40), "data": strings.Repeat("b", 64), "modes": []any{nil, 420}},
	}
}

func TestPreviewView(t *testing.T) {
	target, p := fixture(t)
	reply := summary(target)
	got, err := target.ParsePreview(encode(t, reply), p)
	if err != nil || got.Criteria != 1 || got.Endpoint != "review" || got.HasAssertion ||
		!slices.Equal(got.Deliverables["AC1"], p.Files) || got.Tests == nil {
		t.Fatalf("preview: %+v %v", got, err)
	}
	reply["criteria"], reply["deliverables"] = 0, map[string][]string{}
	got, err = target.ParsePreview(encode(t, reply), p)
	if err != nil || got.Criteria != 0 || got.Deliverables == nil {
		t.Fatalf("no checklist: %+v %v", got, err)
	}
	p.Tests, p.Verify, p.Read = []string{"test.go"}, "@checks.json", nil
	p.Finish, p.Archive = true, true
	reply["tests"], reply["writable"], reply["context"] = p.Tests, slices.Concat(p.Files, p.Tests), []string{}
	reply["next"], reply["endpoint"] = "test", "archive"
	reply["grants"] = []string{"test", "implement", "review", "fix", "finish", "archive"}
	reply["criteria"], reply["deliverables"] = 1, map[string][]string{"AC1": p.Tests}
	reply["profile"] = map[string]any{"name": "checks.json", "digest": strings.Repeat("c", 64)}
	reply["verify"] = []string{"node", "private-argument"}
	reply["assertion"], reply["profileAssertion"] = "private-marker", true
	reply["checks"] = map[string]string{"AC1": "private-output"}
	got, err = target.ParsePreview(encode(t, reply), p)
	if err != nil || !got.HasAssertion || got.Context == nil || got.Endpoint != "archive" {
		t.Fatalf("TDD preview: %+v %v", got, err)
	}
	view := string(encode(t, got))
	for _, secret := range []string{target.Key, "private-", "scope", "initial", "verify", "checks", "null", strings.Repeat("c", 64)} {
		if strings.Contains(view, secret) {
			t.Errorf("unsafe preview field %q", secret)
		}
	}
	reply["profileAssertion"] = false
	if _, err := target.ParsePreview(encode(t, reply), p); err == nil {
		t.Fatal("mismatched assertion source accepted")
	}
	p.Assertion = "private-marker"
	if _, err := target.ParsePreview(encode(t, reply), p); err != nil {
		t.Fatalf("profile with a separate assertion: %v", err)
	}
	reply["checks"] = map[string]string{"AC2": "private-output"}
	if _, err := target.ParsePreview(encode(t, reply), p); err == nil {
		t.Fatal("unknown verification criterion accepted")
	}
}

func TestRejectMismatchedPreview(t *testing.T) {
	target, p := fixture(t)
	for field, value := range map[string]any{
		"root": "/", "host": "codex", "key": "pi_other", "taskRef": ".specrune/tasks/new", "branch": "main\nprivate",
		"tests": nil, "context": []string{}, "writable": []string{"other"}, "grants": []string{"implement", "review", "fix", "commit"},
		"verify": []string{"node", "private"}, "assertion": "private", "hasAssertion": true, "next": "review", "step": "2.2", "endpoint": "finish",
		"steps": 1, "scope": "", "rounds": 4, "initial": nil, "criteria": nil, "run": "private", "allow": true,
		"materials": []string{".specrune/.runtime/private", target.Task + "/prd.md"},
	} {
		reply := summary(target)
		reply[field] = value
		if _, err := target.ParsePreview(encode(t, reply), p); err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("unsafe or ignored field %q: %v", field, err)
		}
	}
	reply := summary(target)
	reply["initial"].(map[string]any)["modes"] = []any{nil, 0o1777}
	if _, err := target.ParsePreview(encode(t, reply), p); err == nil {
		t.Fatal("invalid file mode accepted")
	}
	for _, d := range []map[string][]string{nil, {"AC0": p.Files}, {"AC2": p.Files}, {"AC1": {}}, {"AC1": p.Read}, {"AC1": {"result.txt", "result.txt"}}} {
		reply := summary(target)
		reply["deliverables"] = d
		if _, err := target.ParsePreview(encode(t, reply), p); err == nil {
			t.Errorf("invalid deliverables accepted: %v", d)
		}
	}
}
