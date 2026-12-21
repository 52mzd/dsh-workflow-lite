//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestCommandSegmentsInOrder(t *testing.T) {
	command := `export KEY=unused
set -e
T=12-20-canvas
D=".specrune/tasks/$T"
specrune task create 'title; specrune task finish' --description 'private' --slug=canvas
cat > "$D/prd.md" <<'DOC'
specrune context --mode phase --step 1.9
DOC
pwd && specrune context --step='1.1' --mode="phase" --json && specrune context --mode phase --repo . --step 1.3
specrune task add-context "$T" implement private.ts "reason"
specrune task start "${T}"
specrune context --mode phase --step 2.1 | head -10
echo 'specrune context --mode phase --step 2.8' | tee -a "src/main.go"
git commit -m "specrune context --mode phase --step 3.8"
specrune task finish; specrune task archive "$T"`
	want := []string{
		"specrune task create --slug canvas",
		"tee '.specrune/tasks/12-20-canvas/prd.md'",
		"specrune context --mode phase --step 1.1",
		"specrune context --mode phase --step 1.3",
		"specrune task add-context 12-20-canvas",
		"specrune task start 12-20-canvas",
		"specrune context --mode phase --step 2.1",
		"tee 'src/main.go'",
		"git commit",
		"specrune task finish",
		"specrune task archive 12-20-canvas",
	}
	got := CommandSegments(command)
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, cmd := range got {
		if segments := CommandSegments(cmd); !slices.Equal(segments, []string{cmd}) {
			t.Fatalf("not stable: %q -> %q", cmd, segments)
		}
	}
}

func TestCommandSegmentsSkipUncertainCalls(t *testing.T) {
	const step = "specrune context --mode phase --step 2.2"
	for _, command := range []string{
		"echo 'dummy; " + step + "'",
		"# " + step,
		"printf '%s' \"$(echo '" + step + "')\"",
		"cat <<EOF\n" + step + "\nEOF",
		"if true; then " + step + "; fi",
		"false && " + step,
		"test -f main.go && " + step,
		"true || " + step,
		"f() { " + step + "; }",
		"exit 1; " + step,
		"echo \"unterminated\n" + step,
		"specrune context --mode default --step 2.2",
		"specrune context --mode phase --step 2.2.1",
		"specrune context --mode phase --step $UNSET",
		"specrune context --step 2.2",
		"specrune task add-context --help",
		"specrune task create child --no-start",
		"specrune task context --mode phase --step 2.2",
		"git commit --dry-run",
		"git restore --staged main.go",
		"git checkout -b example",
		"git stash list",
		step + " --mode default",
		step + " --help",
		step + strings.Repeat("x", 8192),
	} {
		if got := CommandSegments(command); len(got) != 0 {
			t.Errorf("unexpected commands for %.100q: %q", command, got)
		}
	}
	if got := CommandSegments(`specrune task start "$UNSET"`); !slices.Equal(got, []string{"specrune task start"}) {
		t.Fatal("lost unresolved task boundary", got)
	}
}

func TestWorkspaceCommandsScopePaths(t *testing.T) {
	root := canonical(t.TempDir())
	const step = "specrune context --mode phase --step 2.3"
	input := fmt.Sprintf("export KEY=unused; cd '%s'; set -e; cd src && echo private > main.go; %s", root, step)
	if got := WorkspaceCommands(input, root, root); !slices.Equal(got, []string{"tee 'src/main.go'", step}) {
		t.Fatal(got)
	}
	for _, cmd := range []string{"cd .. && " + step, step + " --repo=..", "cd $UNKNOWN; " + step, "echo private > ../other.go"} {
		if got := WorkspaceCommands(cmd, root, root); len(got) != 0 {
			t.Errorf("out-of-scope input %q: %q", cmd, got)
		}
	}
}
