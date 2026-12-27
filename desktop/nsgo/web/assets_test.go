package web

import (
	"mime"
	"path"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo/core"
)

func TestStudioAssetsIgnoreHostFileAssociations(t *testing.T) {
	files := fstest.MapFS{}
	serve := Assets(files)
	for name, want := range map[string]string{
		"index.html":          "text/html; charset=utf-8",
		"assets/RingHome.js":  "text/javascript; charset=utf-8",
		"assets/Studio.css":   "text/css; charset=utf-8",
		"assets/mono.woff2":   "font/woff2",
		"assets/artwork.webp": "image/webp",
	} {
		ext := path.Ext(name)
		previous := mime.TypeByExtension(ext)
		if previous != "" {
			// Only the test process' MIME table is affected.
			t.Cleanup(func() { _ = mime.AddExtensionType(ext, previous) })
			if err := mime.AddExtensionType(ext, "application/octet-stream"); err != nil {
				t.Fatal(err)
			}
		}
		files[name] = &fstest.MapFile{Data: []byte("asset")}
		r := serve(&core.WebSchemeRequest{URL: Origin + "/" + name})
		if r == nil || r.Headers["Content-Type"] != want || r.Headers["X-Content-Type-Options"] != "nosniff" || r.Headers["Content-Security-Policy"] != policy {
			t.Errorf("unexpected response for %s: %+v", name, r)
		}
	}
}
