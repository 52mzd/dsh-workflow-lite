package hostkit

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Neither a successful earlier install nor the retired five-entry package
// authorizes falling back after an explicit online request fails.
func TestDSHSourceRetry(t *testing.T) {
	for _, bundle := range []DSHBundle{Bridge, CompatBridge} {
		t.Run(bundle.Adapter(), func(t *testing.T) {
			data := t.TempDir()
			store := New(t.TempDir(), data)
			name := "specrune-" + bundle.Adapter()
			old := filepath.Join(PreviousDSHPath(data), "panel", "package.json")
			if err := os.MkdirAll(filepath.Dir(old), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(old, []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(store.bundle, 0700); err != nil {
				t.Fatal(err)
			}
			pins := release.Packages
			t.Cleanup(func() { release.Packages = pins })
			release.Packages = maps.Clone(pins)
			plugin := fixture(t, "plugin.js", tar.TypeReg)
			write := func(pkg string, raw []byte) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(store.bundle, pkg+".tgz"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			platform := "specrune-" + target()
			cli := fixture(t, filepath.ToSlash(cliPath("")), tar.TypeReg)
			write(platform, cli)
			release.Packages[platform], release.Packages[name] = integrity(cli), integrity(plugin)
			write(name, fixture(t, "panel/lib/index.js", tar.TypeReg))
			calls := 0
			offline := errors.New("offline")
			store.client.Transport = fetchFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.String() != "https://codeload.github.com/SpecRune/SpecRune/tar.gz/"+release.DSH[name].Commit {
					t.Fatal("unexpected source", r.URL)
				}
				if calls == 1 {
					return nil, offline
				}
				// Even a valid local package isn't a verified source snapshot.
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(plugin))}, nil
			})
			prepare := func(ctx context.Context, source string) error {
				_, err := store.Prepare(ctx, source, bundle.Adapter())
				return err
			}
			if err := prepare(t.Context(), "local"); err == nil || !strings.Contains(err.Error(), "完整性") || calls != 0 {
				t.Fatal("accepted old panel archive or downloaded implicitly", err)
			}
			write(name, plugin)
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if err := prepare(ctx, "online"); !errors.Is(err, context.Canceled) || calls != 0 {
				t.Fatal("ignored cancellation", err)
			}
			if err := prepare(t.Context(), "online"); !errors.Is(err, offline) || calls != 1 {
				t.Fatal("fell back after a network error", err)
			}
			if _, err := os.Stat(bundle.Path(data)); !os.IsNotExist(err) {
				t.Fatal("published failed installation", err)
			}
			if err := prepare(t.Context(), "local"); err != nil {
				t.Fatal("local retry", err)
			}
			if err := prepare(t.Context(), "online"); err == nil || !strings.Contains(err.Error(), "源码完整性") || calls != 2 {
				t.Fatal("used cache instead of checking the downloaded snapshot", err)
			}
			if err := prepare(t.Context(), "local"); err != nil || calls != 2 {
				t.Fatal("retry after tampering", err)
			}
			if raw, err := os.ReadFile(old); err != nil || string(raw) != "old" {
				t.Fatal("modified the old package", err)
			}
		})
	}
}
