package web

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestExternalLinksRemainOutsideWebView(t *testing.T) {
	access := LocalAccess{}
	if len(access.WebHosts()) != 0 || len(access.WebSchemes()) != 0 {
		t.Fatal("the page must remain local")
	}
	for url, want := range map[string]bool{
		"https://example.com/a?x=1#part":     true,
		"http://localhost:8080":              true,
		"https:/missing-host":                false,
		"https://user:password@example.com/": false,
		"file:///private/data":               false,
		"workflow://localhost/index.html":    false,
		"javascript:alert(1)":                false,
		"mailto:user@example.com":            false,
	} {
		got := access.Allows(core.AccessRequest{Permission: core.AccessOpenURL, Resource: url})
		if got != want {
			t.Errorf("external link %q allowed = %v", url, got)
		}
	}
}

func TestPickedFileTransfer(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "工作流.wflite.ZIP")
	source := append(bytes.Repeat([]byte{42}, importChunkSize), 0, 255)
	if err := os.WriteFile(file, source, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := openImport(file, false)
	if err != nil {
		t.Fatal(err)
	}
	w := Actions{current: f}
	defer w.clear()
	for i, expected := range []string{f.token, ""} {
		part, err := f.chunk()
		if err != nil {
			t.Fatal(err)
		}
		var msg struct {
			Name, Next string
			Data       []byte
		}
		if err := json.Unmarshal(part, &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Name != filepath.Base(file) || msg.Next != expected || !bytes.Equal(msg.Data, source[i*importChunkSize:min(len(source), (i+1)*importChunkSize)]) {
			t.Fatal("incorrect name, continuation or bytes")
		}
	}
}

func TestImportRestrictions(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "steps.json")
	if err := os.WriteFile(doc, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := openImport(doc, true)
	if err != nil {
		t.Fatal(err)
	}
	f.file.Close()
	if _, err := openImport(doc, false); err == nil {
		t.Fatal("discovery only accepts ZIP")
	}
	if err := os.Truncate(doc, maxImportSize+1); err != nil {
		t.Fatal(err)
	}
	if _, err := openImport(doc, true); err == nil {
		t.Fatal("accepted oversize file")
	}
	if _, err := openImport(dir, true); err == nil {
		t.Fatal("accepted directory")
	}
	w := Actions{}
	var message string
	w.Handle(Request{Cmd: "read_import", Args: json.RawMessage(`{"path":"file.json","token":"invalid"}`)}, func(_ json.RawMessage, err string) { message = err })
	if message == "" {
		t.Fatal("read without an active selection")
	}
}
