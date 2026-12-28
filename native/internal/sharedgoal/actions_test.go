package sharedgoal

import (
	"slices"
	"strings"
	"testing"
)

func TestStartMatchesPreview(t *testing.T) {
	target, plan := fixture(t)
	for _, host := range []string{"codex", "dsh", "pi", "opencode"} {
		target.Host, target.Key = host, host+"_fixture"
		for repairs := range 3 {
			p := plan
			p.Repairs = &repairs
			if repairs > 0 {
				p.Tests, p.Assertion = []string{"test file"}, "--archive"
				p.Files, p.Verify = []string{"--commit"}, "@checks.json"
				p.Commit, p.Finish, p.Archive = repairs == 2, true, repairs == 2
			}
			want, err := target.PreviewArgs(p)
			if err != nil {
				t.Fatal(err)
			}
			want[0] = "run"
			args, err := target.StartArgs(p)
			if err != nil || !slices.Equal(args, want) ||
				!slices.Contains(args, []string{"--rounds=1", "--rounds=2", "--rounds=3"}[repairs]) ||
				slices.Contains(args, "--commit") != p.Commit || slices.Contains(args, "--finish") != p.Finish ||
				slices.Contains(args, "--archive") != p.Archive {
				t.Fatalf("%s start: %v %v", host, args, err)
			}
		}
	}
	plan.Archive = true
	if args, err := target.StartArgs(plan); err == nil || args != nil {
		t.Fatal("start bypassed preview validation")
	}
}

func observed(t *testing.T, target Target, body string) Status {
	t.Helper()
	s, err := target.ParseStatus([]byte("{" + body + "}"))
	if err != nil {
		t.Fatalf("invalid fixture %s: %v", body, err)
	}
	return s
}

func TestResumeOnlySuppliesRequestedValues(t *testing.T) {
	target, plan := fixture(t)
	const closing = active + `"next":"finish","step":"3.4","round":1,`
	const archive = active + `"next":"archive","step":"3.4","round":1,`
	verify := "--verify=" + plan.Verify
	for _, tc := range []struct {
		body string
		in   Resume
		args []string
	}{
		{review + `"recovery":"resume","requiredFlags":[]`, Resume{}, nil},
		{review + `"recovery":"retry-checks","requiredFlags":["--verify"]`, Resume{Verify: plan.Verify}, []string{verify}},
		{review + `"recovery":"add-assertion","requiredFlags":["--assertion"]`, Resume{Assertion: "--archive"}, []string{"--assertion=--archive"}},
		{closing + `"recovery":"recheck","rechecked":false,"requiredFlags":[]`, Resume{}, nil},
		{closing + operation + `"pending":"finish","recovery":"reconcile","requiredFlags":[]`, Resume{}, nil},
		{closing + operation + `"pending":"recheck","recovery":"reconcile","requiredFlags":["--verify"]`, Resume{Verify: plan.Verify}, []string{verify}},
		{archive + `"completed":"finish","recovery":"resume","requiredFlags":[]`, Resume{}, nil},
		{archive + operation + `"pending":"recheck","recovery":"reconcile","requiredFlags":[]`, Resume{}, nil},
		{red + `"recovery":"extend-rounds","requiredFlags":["--verify","--assertion","--rounds"]`,
			Resume{Verify: plan.Verify, Assertion: "line", Rounds: new(50)}, []string{verify, "--assertion=line", "--rounds=50"}},
	} {
		s := observed(t, target, tc.body+`,"rounds":1`)
		args, err := target.ResumeArgs(s, tc.in)
		want := []string{"resume", "--context-key", target.Key, "--task", target.Task, "--run=private-run-id"}
		if err != nil || !slices.Equal(args, append(want, tc.args...)) {
			t.Errorf("unexpected resume for %s: %v %v", tc.body, args, err)
		}
	}
}

func TestResumeRejectsIncompleteOrExpandedScope(t *testing.T) {
	target, plan := fixture(t)
	const plain = review + `"recovery":"resume","rounds":2,`
	const inline = plain + `"requiredFlags":["--verify"]`
	const saved = plain + `"requiredFlags":[]`
	const marker = review + `"recovery":"add-assertion","rounds":2,"requiredFlags":["--assertion"]`
	const extend = red + `"recovery":"extend-rounds","rounds":1,"requiredFlags":["--rounds"]`
	for _, tc := range []struct {
		body string
		in   Resume
	}{
		{review + `"recovery":"resume","rounds":2`, Resume{}},
		{review + `"recovery":"resume","requiredFlags":[]`, Resume{}},
		{review + `"recovery":"inspect","rounds":1`, Resume{}},
		{review + `"recovery":"inspect","compatibilityIssue":"private"`, Resume{}},
		{inline, Resume{}}, {inline, Resume{Verify: "@other.json"}},
		{inline, Resume{Verify: `["node","private\u0000"]`}}, {inline, Resume{Verify: "[]"}},
		{saved, Resume{Verify: plan.Verify}}, {saved, Resume{Assertion: "extra"}}, {saved, Resume{Rounds: new(3)}},
		{marker, Resume{}}, {marker, Resume{Assertion: "  "}}, {marker, Resume{Assertion: "private\n--commit"}},
		{extend, Resume{}}, {extend, Resume{Rounds: new(0)}}, {extend, Resume{Rounds: new(1)}}, {extend, Resume{Rounds: new(51)}},
	} {
		s := observed(t, target, tc.body)
		if args, err := target.ResumeArgs(s, tc.in); err == nil || args != nil || strings.Contains(err.Error(), "private") {
			t.Errorf("unsafe resume for %s: %v %v", tc.body, args, err)
		}
	}
}

func TestActionsRequireActiveRunOnSameTarget(t *testing.T) {
	target, _ := fixture(t)
	const archiving = active + operation + `"next":"archive","step":"3.4","round":1,"rounds":2,"pending":"archive",`
	reject := func(dst Target, status Status) {
		t.Helper()
		if args, err := dst.CancelArgs(status); err == nil || args != nil {
			t.Errorf("unsafe cancellation: %v", args)
		}
		if args, err := dst.ResumeArgs(status, Resume{}); err == nil || args != nil {
			t.Errorf("unsafe resume: %v", args)
		}
	}
	for _, body := range []string{
		`"reason":"idle"`,
		run + `"reason":"revoked","next":"revoked"`,
		run + `"reason":"done","next":"done","round":1`,
		run + `"reason":"changed","next":"review","step":"2.2"`,
		archiving + `"recovery":"inspect"`,
		archiving + `"recovery":"reconcile","requiredFlags":[]`,
	} {
		reject(target, observed(t, target, body))
	}
	s := observed(t, target, review+`"recovery":"resume","rounds":2,"requiredFlags":[]`)
	for _, dst := range []Target{
		{t.TempDir(), target.Host, target.Key, target.Task},
		{target.Root, "dsh", "dsh_fixture", target.Task},
		{target.Root, target.Host, "pi_other", target.Task},
		{target.Root, target.Host, target.Key, ".specrune/tasks/other"},
	} {
		reject(dst, s)
	}
	for _, change := range []func(*Status){
		func(s *Status) { s.RequiredFlags = []string{"--commit"} },
		func(s *Status) { s.Recovery = "unknown" },
		func(s *Status) { s.Revision = 0 },
		func(s *Status) { s.Run = "--run other" },
		func(s *Status) { s.Pending = "review" },
	} {
		bad := s
		change(&bad)
		reject(target, bad)
	}
}

const (
	replyRun = `"run":"private-run-id","revision":8,`
	revoke   = replyRun + `"reason":"revoked","next":"revoked"`
	finished = replyRun + `"reason":"done","next":"done","round":1`
)

func TestCancellationPreservesPendingOrReportsCompletion(t *testing.T) {
	target, _ := fixture(t)
	const waiting = active + operation + `"next":"review","step":"2.2","pending":"review","recovery":"inspect"`
	for _, tc := range []struct{ previous, reply, reason, pending string }{
		{review + `"recovery":"resume","rounds":2,"requiredFlags":[]`, revoke, "revoked", ""},
		{waiting, operation + revoke + `,"pending":"review"`, "revoked", "review"},
		{waiting, finished, "done", ""},
	} {
		prior := observed(t, target, tc.previous)
		args, err := target.CancelArgs(prior)
		if err != nil || !slices.Equal(args, []string{"cancel", "--context-key", target.Key, "--task", target.Task, "--run=private-run-id"}) {
			t.Fatalf("unexpected cancel: %v %v", args, err)
		}
		s, err := target.ParseCancellation([]byte("{"+tc.reply+"}\n"), prior)
		if err != nil || s.Reason != tc.reason || s.Pending != tc.pending || s.Run != prior.Run || s.Revision != 8 {
			t.Fatalf("cancellation %s: %+v %v", tc.reply, s, err)
		}
		view := string(encode(t, s))
		for _, secret := range []string{"private-", "revision", "operation", target.Key, target.Root, target.Task} {
			if strings.Contains(view, secret) {
				t.Errorf("cancellation exposed %s", secret)
			}
		}
		if _, err := target.CancelArgs(s); err == nil {
			t.Error("replayed cancellation")
		}
	}
}

func TestCancellationRejectsAmbiguousResults(t *testing.T) {
	target, _ := fixture(t)
	prior := observed(t, target, active+operation+`"next":"review","step":"2.2","pending":"review","rounds":1,"recovery":"inspect"`)
	const valid = operation + revoke + `,"pending":"review"`
	for _, body := range []string{
		`"reason":"idle"`, review + `"recovery":"resume"`, revoke,
		operation + revoke + `,"pending":"implement"`,
		strings.Replace(valid, "private-run-id", "different-run", 1),
		strings.Replace(valid, "012345", "654321", 1),
		strings.Replace(valid, "revision\":8", "revision\":7", 1),
		strings.Replace(valid, "revision\":8", "revision\":9", 1),
		valid + `,"round":1`, valid + `,"reason":"revoked"`, valid + `,"detail":"private"`,
		strings.Replace(finished, `"round":1`, `"round":2`, 1),
		finished + `,"completed":"finish"`, finished + `,"rounds":2`, operation + finished + `,"pending":"review"`,
	} {
		s, err := target.ParseCancellation([]byte("{"+body+"}"), prior)
		if err == nil || s.Run != "" || strings.Contains(err.Error(), "private") {
			t.Errorf("unsafe cancellation reply %s: %+v %v", body, s, err)
		}
	}
	other := target
	other.Key = "pi_other"
	if _, err := other.ParseCancellation([]byte("{"+valid+"}"), prior); err == nil {
		t.Error("accepted cancellation from another session")
	}
}
