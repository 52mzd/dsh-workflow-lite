//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestHasSessionConfirmsDSHHeaderIndependentlyOfProjection(t *testing.T) {
	q := workspace(t, "dsh", "session-active")
	base := os.Getenv("DSH_HOME")
	path := filepath.Join(base, "sessions", DSHProjectKey(q.Root), q.Session, "session.v4.jsonl.zstd")
	r := New()
	appendBytes(t, filepath.Join(base, "workflow-lite", "projections", "old.json"), []byte(fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":%q},"session":%q}`, q.Root, q.Ref, q.Session)))
	present := func() bool { return r.HasSession(q.Root, q.Host, q.Session) }
	if present() {
		t.Fatal("projection granted control without a DSH session")
	}
	z, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	write := func(root string) {
		header := fmt.Sprintf(`{"type":"session","id":%q,"cwd":%q}`+"\n", q.Session, root)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, z.EncodeAll([]byte(header), nil), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(q.Root)
	if !present() || r.SessionLocation(q.Root, q.Host, q.Session) != WorkspaceSession || len(r.logs) != 0 {
		t.Fatal("should read only the current DSH metadata")
	}
	child := filepath.Join(q.Root, "nested")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	write(child)
	if !present() || r.SessionLocation(q.Root, q.Host, q.Session) != NestedSession {
		t.Fatal("nested DSH sessions can be followed, but not resumed in the project root")
	}
	write(t.TempDir())
	if present() {
		t.Fatal("trusted cached header after replacement")
	}
	if r.HasSession(q.Root, "other", "session-active") || r.HasSession(q.Root, "dsh", "../session-active") {
		t.Fatal("invalid client or id accepted")
	}
}
