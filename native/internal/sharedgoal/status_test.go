package sharedgoal

import (
	"strings"
	"testing"
)

const (
	run       = `"run":"private-run-id","revision":7,`
	active    = run + `"reason":"active",`
	review    = active + `"next":"review","step":"2.2","completed":"implement",`
	red       = active + `"next":"fix","step":"2.5","round":1,"completed":"review","verdict":"red",`
	operation = `"operation":"0123456789abcdef0123456789abcdef",`
)

func TestStatusProjection(t *testing.T) {
	target, _ := fixture(t)
	for _, row := range []struct{ body, view string }{
		{`"reason":"idle"`, `{"reason":"idle"}`},
		{active + `"next":"test","step":"2.1","recovery":"resume","rounds":6,"requiredFlags":[]`, `"requiredFlags":[]`},
		{active + `"next":"implement","step":"2.2","completed":"test","recovery":"resume"`, `"completed":"test"`},
		{review + `"recovery":"add-assertion","requiredFlags":["--verify","--assertion"]`, `"recovery":"add-assertion"`},
		{review + `"recovery":"retry-checks","missingChecks":["AC1","AC3"]`, `"missingChecks":["AC1","AC3"]`},
		{red + `"rounds":1,"recovery":"extend-rounds","requiredFlags":["--rounds"]`, `"verdict":"red"`},
		{red + `"rounds":50,"recovery":"resume"`, `"rounds":50`},
		{active + `"next":"review","step":"2.4","round":1,"completed":"fix","recovery":"inspect"`, `"completed":"fix"`},
		{active + `"next":"finish","step":"3.4","round":1,"completed":"review","verdict":"green","recovery":"resume"`, `"verdict":"green"`},
		{active + `"next":"commit","step":"3.2","round":1,"completed":"review","rechecked":false,"recovery":"recheck"`, `"rechecked":false`},
		{active + `"next":"commit","step":"3.3","round":2,"recovery":"inspect","compatibilityIssue":"private-reason"`, `"incompatible":true`},
		{active + operation + `"next":"archive","step":"3.3","round":1,"pending":"recheck","recovery":"reconcile"`, `"pending":"recheck"`},
		{active + operation + `"next":"review","step":"2.2","pending":"review","recovery":"inspect"`, `"recovery":"inspect"`},
		{run + `"reason":"done","next":"done","round":1`, `{"reason":"done","next":"done","round":1}`},
		{run + `"reason":"done","next":"done","round":1,"completed":"review","verdict":"green"`, `"completed":"review"`},
		{run + `"reason":"done","next":"done","round":2,"completed":"commit","skipped":"unchanged","rechecked":true`, `"skipped":"unchanged"`},
		{run + `"reason":"done","next":"done","round":2,"completed":"finish"`, `"completed":"finish"`},
		{run + `"reason":"done","next":"done","round":2,"completed":"archive"`, `"completed":"archive"`},
		{run + `"reason":"changed","next":"review","step":"2.2"`, `"reason":"changed"`},
		{run + operation + `"reason":"revoked","next":"revoked","pending":"implement"`, `"pending":"implement"`},
	} {
		got, err := target.ParseStatus([]byte("{" + row.body + "}\n"))
		if err != nil {
			t.Errorf("rejected %s: %v", row.body, err)
			continue
		}
		if got.Reason != "idle" && (got.Run != "private-run-id" || got.Revision != 7) ||
			(got.Pending != "") != (got.Operation != "") {
			t.Errorf("native identity lost: %+v", got)
		}
		view := string(encode(t, got))
		if !strings.Contains(view, row.view) || strings.Contains(view, "private-") || strings.Contains(view, "revision") ||
			strings.Contains(view, "operation") || strings.Contains(view, "0123456789abcdef") {
			t.Errorf("unexpected status projection: %s, expected %s", view, row.view)
		}
	}
}

func TestRejectUnverifiedStatus(t *testing.T) {
	target, _ := fixture(t)
	for _, body := range []string{
		`"reason":"idle"}{"reason":"idle"`, `"reason":"active","reason":"idle"`, `"reason":"idle","allow":false`,
		`"reason":"idle","run":"private-run-id"`, `"reason":"idle","recovery":"resume"`,
		`"reason":"active","next":"review","step":"2.2","recovery":"resume"`,
		run + `"reason":"confirmed","next":"done","round":1`,
		run + `"reason":"done","next":"done","round":2,"recovery":"resume"`,
		run + `"reason":"done","next":"done","round":2,"completed":"implement"`,
		run + `"reason":"done","next":"done","round":2,"completed":"review","verdict":"red"`,
		run + `"reason":"revoked","next":"revoked","pending":"test"`,
		run + operation + `"reason":"revoked","next":"revoked","pending":"finish"`,
		run + `"reason":"changed","next":"test","step":"2.1","completed":"review"`,
		run + `"reason":"changed","next":"test","step":"2.1","rounds":2`,
		active + `"next":"review","step":"2.3","recovery":"resume"`,
		active + `"next":"external","step":"3.3","recovery":"inspect"`,
		active + `"next":"review","step":"2.2","pending":"review","recovery":"inspect"`,
		active + operation + `"next":"review","step":"2.2","pending":"review","recovery":"resume"`,
		active + operation + `"next":"review","step":"2.2","pending":"recheck","recovery":"reconcile"`,
		active + operation + `"next":"review","step":"2.2","pending":"review","recovery":"reconcile","completed":"review"`,
		active + `"next":"finish","step":"3.4","round":2,"completed":"review","verdict":"green","recovery":"inspect"`,
		active + `"next":"finish","step":"3.4","round":2,"recovery":"recheck","rechecked":true`,
		red + `"recovery":"resume","rounds":1`, red + `"recovery":"extend-rounds","rounds":2`,
		review + `"recovery":"unknown"`, review + `"recovery":"reconcile"`, review + `"recovery":"resume","rounds":51`,
		review + `"recovery":"retry-checks","missingChecks":["private-line"]`,
		review + `"recovery":"resume","requiredFlags":["--run"]`, review + `"recovery":"inspect","requiredFlags":["--verify"]`,
		review + `"recovery":"resume","compatibilityIssue":"private-reason"`,
	} {
		_, err := target.ParseStatus([]byte("{" + body + "}"))
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("unsafe status %s: %v", body, err)
		}
	}
}

func TestDriverDiagnosticsNeverForwardStderr(t *testing.T) {
	const prefix = "SpecRune Goal 停止 "
	for raw, want := range map[string]string{
		prefix + "busy private":           "正忙",
		prefix + "plan private":           "PRD",
		prefix + "绑定失败 private":           "查询失败",
		prefix + "AC2 要求交付未授权的文件 private": "可写范围",
		prefix + "派发材料缺失或截断 private":      "角色材料",
		"private\n" + prefix + "busy":     "查询失败",
	} {
		got := DriverError(raw).Error()
		if !strings.Contains(got, want) || strings.Contains(got, "private") {
			t.Errorf("diagnostic: %q", got)
		}
	}
}
