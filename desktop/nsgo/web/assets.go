package web

import (
	"io/fs"
	"mime"
	"net/url"
	"path"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	Origin    = "workflow://localhost"
	StartPage = Origin + "/index.html"
	policy    = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-src 'none'; base-uri 'none'; form-action 'none'"
)

// These are the formats in the packaged UI. WebView2 enforces module MIME
// types even for local schemes. Keep them independent of Windows file
// associations, including the chunks first requested when entering the ring.
func assetType(name string) string {
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	default:
		return mime.TypeByExtension(ext)
	}
}

// Keep a stable storage origin for local drafts. Only the Vite output is
// served, never workspace files, executables or the rest of the app bundle.
func Assets(dist fs.FS) func(*core.WebSchemeRequest) *core.WebSchemeResponse {
	return func(r *core.WebSchemeRequest) *core.WebSchemeResponse {
		if r.Method != "" && r.Method != "GET" {
			return &core.WebSchemeResponse{Status: 405}
		}
		u, err := url.Parse(r.URL)
		if err != nil || u.Scheme != "workflow" || u.Host != "localhost" || u.User != nil {
			return nil
		}
		name := strings.TrimPrefix(u.Path, "/")
		if !fs.ValidPath(name) || (name != "index.html" && !strings.HasPrefix(name, "assets/")) {
			return nil
		}
		data, err := fs.ReadFile(dist, name)
		if err != nil {
			return nil
		}
		return &core.WebSchemeResponse{Body: data, Headers: map[string]string{
			"Content-Type":            assetType(name),
			"Content-Security-Policy": policy,
			"X-Content-Type-Options":  "nosniff",
			"Cache-Control":           "no-store",
		}}
	}
}

// NSGo automatically allows the app-owned scheme. Keep external pages and
// data URLs out of the main frame, even when a link is dragged onto it.
type LocalAccess struct{}

func (LocalAccess) WebHosts() []string   { return nil }
func (LocalAccess) WebSchemes() []string { return nil }
func (LocalAccess) Allows(r core.AccessRequest) bool {
	if r.Permission == core.AccessOpenURL {
		return externalURL(r.Resource)
	}
	return r.Permission == core.AccessPicker || r.Permission == core.AccessWebView
}
