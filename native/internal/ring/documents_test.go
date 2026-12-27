//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const docTask = "tasks/12-22-data"

func putDocument(t *testing.T, dir, name, text string) string {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestDocumentsTask(t *testing.T) {
	db, scope := fixture(t, nil)
	dir, item := documentFixture(t, db, &scope)
	for _, key := range []string{"prd", "design", "implement", "review", "record", "research"} {
		putDocument(t, dir, docTask+"/"+key+".md", key)
	}
	putDocument(t, dir, docTask+"/secret.md", "ignored")
	putDocument(t, dir, docTask+"/research-old.md", "old")
	putDocument(t, dir, docTask+"/research/research.md", "new")
	latest := putDocument(t, dir, docTask+"/research/notes.md", "notes")
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(latest, future, future); err != nil {
		t.Fatal(err)
	}
	putDocument(t, dir, docTask+"/research/hidden/doc.md", "ignored")
	putDocument(t, dir, docTask+"/implement.jsonl", `{"file":".specrune/spec/ui/docs.md","reason":"review"}
{"_example":null}
malformed
{"path":" src/view.ts ","description":" view "}
{"reason":"missing"}
`)
	putDocument(t, dir, docTask+"/check.jsonl", `{"file":".specrune/spec/ui/docs.md"}
{"file":".specrune/spec/backend/manual.md"}
{"file":".specrune/spec/../workflow.md"}`)
	putDocument(t, dir, "sessions/01.md", "---\nid: s1\ntask: 12-22-data\n---\n\none")
	putDocument(t, dir, "sessions/02.md", "---\r\nid: s2\r\ntask: data\r\ntitle: Title\r\n---\r\n\r\ntwo")
	putDocument(t, dir, "sessions/03.md", "---\nid: s3\ntask: unrelated\n---\nignored")
	putDocument(t, dir, "sessions/04.md", "---\nid:\ntask: data\n---\nignored")
	putDocument(t, dir, "sessions/05.md", "---\nid: s5\ntask: data\ntask: another\n---\nignored")
	out := documents(t, db, scope, item)
	if out.Path != "/.specrune/tasks/"+item.ID || len(out.Docs) != 6 || out.Docs["prd"].Content != "prd" ||
		out.Docs["research"].Content != "research" || out.Docs["review"].Content != "review" {
		t.Fatalf("task docs: %+v", out)
	}
	if len(out.Research) != 3 || out.Research[0].Name != "notes.md" || !slices.ContainsFunc(out.Research, func(p documentPiece) bool { return p.Name == "research.md" && p.Content == "new" }) {
		t.Fatalf("research: %+v", out.Research)
	}
	if len(out.Records) != 2 || out.Records[0].Name != "02.md" || out.Records[0].Meta["title"] != "Title" || out.Records[0].Body != "two" || out.Records[1].Body != "one" {
		t.Fatalf("records: %+v", out.Records)
	}
	want := []contextRow{{File: ".specrune/spec/ui/docs.md", Reason: "review"}, {Example: true}, {File: "src/view.ts", Reason: "view"}}
	if !slices.Equal(out.Context["implement"], want) || !slices.Equal(out.SpecRefs, []string{".specrune/spec/backend/manual.md", ".specrune/spec/ui/docs.md"}) {
		t.Fatalf("context or specRefs: %v %v", out.Context, out.SpecRefs)
	}
}

func TestDocumentsMissingAndSize(t *testing.T) {
	db, scope := fixture(t, nil)
	dir, item := documentFixture(t, db, &scope)
	details := documents(t, db, scope, item)
	if details.Docs == nil || len(details.Docs) != 0 || details.Research == nil || details.Records == nil {
		t.Fatalf("empty task: %+v", details)
	}
	large := strings.Repeat("x", documentLimit-1)
	putDocument(t, dir, docTask+"/prd.md", large+"字")
	putDocument(t, dir, docTask+"/record.md", large+"!")
	details = documents(t, db, scope, item)
	if !details.Docs["prd"].Truncated || details.Docs["prd"].Content != large ||
		details.Docs["record"].Truncated || len(details.Docs["record"].Content) != documentLimit {
		t.Fatal("incorrect byte limit or partial UTF-8 code point")
	}
	for ch := 'a'; ch <= 'o'; ch++ {
		putDocument(t, dir, docTask+"/research/"+string(ch)+".md", large)
	}
	reject(t, db, scope, request{Route: "task-docs", Root: item.Root, ID: item.ID}, tooLarge)
}

func TestDocumentsArchiveAndGeneration(t *testing.T) {
	db, scope := fixture(t, nil)
	dir, item := documentFixture(t, db, &scope)

	reject(t, db, scope, request{Route: "task-docs", Root: "other", ID: item.ID}, missing)
	reject(t, db, scope, request{Route: "task-docs", Root: item.Root, ID: "12-22-data"}, missing)
	putDocument(t, dir, docTask+"/prd.md", "original")
	putDocument(t, dir, "sessions/01.md", "---\nid: s1\ntask: 12-22-data\n---\nowned")
	archive := filepath.Join(dir, "tasks/archive/2026-12/12-22-data")
	if err := os.MkdirAll(filepath.Dir(archive), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, docTask), archive); err != nil {
		t.Fatal(err)
	}
	out := documents(t, db, scope, item)
	if out.Docs["prd"].Content != "original" || len(out.Records) != 1 {
		t.Fatalf("archive lost: %v", out)
	}
	putDocument(t, dir, docTask+"/prd.md", "new generation")
	items := read[[]card](t, db, scope, request{Route: "list", Root: item.Root})
	if len(items) != 2 {
		t.Fatalf("wrong number of tasks: %v", items)
	}
	for _, row := range items {
		body := documents(t, db, scope, row)
		want := "new generation"
		if row.Archived {
			want = "original"
		}
		if body.Docs["prd"].Content != want || len(body.Records) != 0 || row.Archived != (row.ID == item.ID) {
			t.Fatalf("generation or ambiguous session mismatch: %v", body)
		}
	}
	if err := os.Rename(archive, filepath.Join(dir, "removed")); err != nil {
		t.Fatal(err)
	}
	putDocument(t, archive, "prd.md", "replaced")
	reject(t, db, scope, request{Route: "task-docs", Root: item.Root, ID: item.ID}, missing)
}

func documents(t *testing.T, db *Service, scope Scope, item card) taskDocuments {
	t.Helper()
	out := read[taskDocuments](t, db, scope, request{Route: "task-docs", Root: item.Root, ID: item.ID})
	data, _ := json.Marshal(out)
	if scope.Current != "" && strings.Contains(string(data), scope.Current) {
		t.Fatal("absolute path returned")
	}
	return out
}

func TestDocumentsRejectLinks(t *testing.T) {
	db, scope := fixture(t, nil)
	dir, item := documentFixture(t, db, &scope)
	other := t.TempDir()
	secret := putDocument(t, other, "private.md", "private")
	removeLink := func(path string) {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	}
	linkDir := dir
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(linkDir, name)); err != nil {
			t.Skip(err)
		}
		t.Cleanup(func() { removeLink(filepath.Join(linkDir, name)) })
	}
	link(secret, docTask+"/prd.md")
	link(secret, docTask+"/implement.jsonl")
	link(other, docTask+"/research")
	if err := os.Link(secret, filepath.Join(dir, docTask, "record.md")); err != nil {
		t.Fatal(err)
	}
	putDocument(t, other, "sessions/test.md", "---\nid: 1\ntask: data\n---\nprivate")
	link(filepath.Join(other, "sessions"), "sessions")
	body := documents(t, db, scope, item)
	if len(body.Docs) != 0 || len(body.Research) != 0 || len(body.Records) != 0 || len(body.Context["implement"]) != 0 {
		t.Fatalf("linked content: %v", body)
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	linkDir = dir + ".old"
	if err := os.Symlink(other, dir); err != nil {
		t.Fatal(err)
	}
	defer removeLink(dir)
	reject(t, db, scope, request{Route: "task-docs", Root: item.Root, ID: item.ID}, missing)
}
