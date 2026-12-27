package hostkit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fixture(t testing.TB, name string, kind byte) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	for _, file := range []string{"LICENSE", "package.json", name} {
		entry := &tar.Header{Name: "package/" + file, Mode: 0755, Size: 3}
		if file == name {
			entry.Typeflag = kind
			if kind == tar.TypeSymlink {
				entry.Linkname = "../../other"
				entry.Size = 0
			}
		}
		if err := w.WriteHeader(entry); err != nil {
			t.Fatal(err)
		}
		if entry.Size != 0 {
			if _, err := io.WriteString(w, "123"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := errors.Join(w.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestIntegrityAndIsolation(t *testing.T) {
	cache := t.TempDir()
	prepare := func(name string, kind byte) error {
		_, err := materialize(t.Context(), fixture(t, name, kind), filepath.Join(cache, "test"), "test", "")
		return err
	}
	for _, name := range []string{"../escape", "sub/../bin", "/abs", "foo\\bar", "C:evil", "LICENSE", "bin/./app"} {
		if err := prepare(name, tar.TypeReg); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if err := prepare("escape", tar.TypeSymlink); err == nil {
		t.Error("accepted symlink")
	}
	if entries, err := os.ReadDir(cache); err != nil || len(entries) != 0 {
		t.Fatalf("partial staging %v %v", entries, err)
	}
	const bin = "bin/program"
	for range 2 {
		if err := prepare(bin, tar.TypeReg); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(cache, "test", bin)
	if err := os.WriteFile(path, []byte("321"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := prepare(bin, tar.TypeReg); err == nil {
		t.Fatal("accepted changed file")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "321" {
		t.Fatal("replaced user modification")
	}
	if err := os.WriteFile(path, []byte("123"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "test", "added.js"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := prepare(bin, tar.TypeReg); err == nil {
		t.Fatal("accepted additional files")
	}
}

type fetchFunc func(*http.Request) (*http.Response, error)

func (f fetchFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSourceValidationAndNoImplicitDownload(t *testing.T) {
	store := New(t.TempDir(), t.TempDir())
	if err := os.MkdirAll(store.bundle, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Prepare(t.Context(), "https://untrusted.invalid", "pi"); err == nil {
		t.Fatal("accepted arbitrary source")
	}
	if _, err := store.Prepare(t.Context(), "local", "../foo"); err == nil {
		t.Fatal("accepted arbitrary package")
	}
	if _, pinned := release.Packages["specrune-claude"]; pinned {
		t.Fatal("retired installer is still pinned")
	}
	for _, source := range []string{"online", "local"} {
		if _, err := store.Prepare(t.Context(), source, "claude"); err == nil || !strings.Contains(err.Error(), "宿主类型") {
			t.Fatalf("%s: expected rejection before package resolution, got %v", source, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := store.Prepare(ctx, "online", "pi"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// Substitute pins for deterministic fixture archives, with the same
	// integrity checks and URL generation used in the shipped executable.
	pins := release.Packages
	t.Cleanup(func() { release.Packages = pins })
	release.Packages = map[string]string{}
	var adapter []byte
	for name, entry := range map[string]string{"specrune-" + target(): "bin/specrune", "specrune-pi": "src/install.mjs", "specrune-dsh-host": "plugin.js"} {
		payload := fixture(t, entry, tar.TypeReg)
		sum := sha512.Sum512(payload)
		release.Packages[name] = "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
		if name == "specrune-pi" {
			adapter = payload
		}
		if err := os.WriteFile(filepath.Join(store.bundle, name+".tgz"), payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	body := adapter
	status := 200
	store.client.Transport = fetchFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://registry.npmjs.org/specrune-pi/-/specrune-pi-"+release.Version+".tgz" {
			t.Fatalf("untrusted source %s", r.URL)
		}
		return &http.Response{StatusCode: status, ContentLength: int64(len(body)), Header: http.Header{"Location": []string{"https://other.invalid"}}, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	local, err := store.Prepare(t.Context(), "local", "pi", "dsh-host")
	if err != nil || calls != 0 {
		t.Fatalf("local %d %v", calls, err)
	}
	state, err := os.ReadFile(filepath.Join(local.Packages["dsh-host"], "specrune-install.json"))
	if err != nil || !bytes.Contains(state, []byte("specrune")) {
		t.Fatalf("DSH state %v %s", err, state)
	}
	online, err := store.Prepare(t.Context(), "online", "pi")
	if err != nil || calls != 1 || online.CLI != local.CLI || online.Packages["pi"] != local.Packages["pi"] {
		t.Fatalf("online %d %v", calls, err)
	}
	body = []byte("bad")
	if _, err := store.Prepare(t.Context(), "online", "pi"); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatal(err)
	}
	status = 302
	if _, err := store.Prepare(t.Context(), "online", "pi"); err == nil || calls != 3 {
		t.Fatalf("redirect %v %d", err, calls)
	}
	if err := os.Remove(filepath.Join(store.bundle, "specrune-pi.tgz")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Prepare(t.Context(), "local", "pi"); err == nil || calls != 3 {
		t.Fatal("missing local archive caused download or cache reuse")
	}
}

func TestPrivatePnpmChecksLauncherAndArchive(t *testing.T) {
	data := t.TempDir()
	store := New(t.TempDir(), data)
	if Version() == "" || Bridge.Path(data) != filepath.Join(store.cache, "specrune-dsh-host-"+Bridge.Version()) {
		t.Fatal("unstable DSH destination")
	}
	store.client.Transport = fetchFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("a local package manager must not initiate a download")
		return nil, nil
	})
	if err := os.MkdirAll(store.bundle, 0700); err != nil {
		t.Fatal(err)
	}
	pins := release.Packages
	t.Cleanup(func() { release.Packages = pins })
	archive := filepath.Join(store.bundle, "pnpm.tgz")
	writeFixture := func(entry string) {
		t.Helper()
		payload := fixture(t, entry, tar.TypeReg)
		sum := sha512.Sum512(payload)
		release.Packages = map[string]string{"pnpm": "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}
		if err := os.WriteFile(archive, payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture("other.mjs")
	if _, err := store.Pnpm(t.Context()); err == nil {
		t.Fatal("accepted missing entry")
	}
	writeFixture("bin/pnpm.mjs")
	dir, err := store.Pnpm(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pnpm(t.Context()); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dir, "bin", "pnpm.mjs")
	if runtime.GOOS != "windows" {
		entry = filepath.Join(dir, "launcher", "pnpm")
		if body, err := os.ReadFile(entry); err != nil || !bytes.Contains(body, []byte("WORKFLOW_LITE_PNPM")) {
			t.Fatal("missing launcher", err)
		}
	}
	if err := os.WriteFile(entry, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pnpm(t.Context()); err == nil {
		t.Fatal("reused modified pnpm entry point")
	}
	if err := os.WriteFile(archive, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pnpm(t.Context()); err == nil || !strings.Contains(err.Error(), "完整性") {
		t.Fatal("archive not reverified", err)
	}
}

func BenchmarkPrepare(b *testing.B) {
	store := New("../../.studio/panel", b.TempDir())
	bundle, err := filepath.Abs(store.bundle)
	if err != nil {
		b.Fatal(err)
	}
	store.bundle = bundle
	if _, err := os.Stat(bundle); err != nil {
		b.Skip("build the studio before benchmarking")
	}
	if _, err := store.Prepare(b.Context(), "local", "codex"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := store.Prepare(b.Context(), "local", "codex"); err != nil {
			b.Fatal(err)
		}
	}
}
