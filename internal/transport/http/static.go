package http

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/rezaali/digital-proof-service/internal/ui"
)

func staticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
			return
		}

		name, ok := safeAsset(r.URL.Path)
		if !ok {
			writeError(w, http.StatusNotFound, "INVALID_REQUEST", "not found")
			return
		}

		setStaticHeaders(w, name)
		http.ServeFileFS(w, r, ui.FS, name)
	})
}

func setStaticHeaders(w http.ResponseWriter, name string) {
	switch {
	case name == "index.html" || name == "docs.html":
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case name == "openapi.yaml":
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(name, ".woff2"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("Content-Type", "font/woff2")
	default:
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
}

func safeAsset(urlPath string) (string, bool) {
	switch urlPath {
	case "/":
		return "index.html", true
	case "/docs", "/docs/":
		return "docs.html", true
	}
	cleaned := path.Clean(urlPath)
	if cleaned != urlPath || strings.Contains(urlPath, "..") {
		return "", false
	}
	name := strings.TrimPrefix(cleaned, "/")
	if name == "" || strings.HasPrefix(name, ".") {
		return "", false
	}
	if name == "openapi.yaml" {
		return name, true
	}
	if !strings.HasPrefix(name, "static/") || strings.HasSuffix(name, "/") {
		return "", false
	}
	info, err := fs.Stat(ui.FS, name)
	if err != nil || info.IsDir() {
		return "", false
	}
	return name, true
}
