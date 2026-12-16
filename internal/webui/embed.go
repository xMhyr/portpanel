// Package webui embeds the built frontend (web/ is built into dist/).
package webui

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

type asset struct {
	raw, gz []byte
	ctype   string
	cache   string
}

// Files serves the embedded frontend. Every file is gzip-compressed once at
// startup, so requests cost no CPU for compression.
type Files struct {
	m map[string]*asset
}

// Load reads all embedded files into memory.
func Load() (*Files, error) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	f := &Files{m: map[string]*asset{}}
	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path.Base(p), ".") {
			return err
		}
		raw, err := fs.ReadFile(sub, p)
		if err != nil {
			return err
		}
		a := &asset{raw: raw, ctype: mime.TypeByExtension(path.Ext(p))}
		if a.ctype == "" {
			a.ctype = "application/octet-stream"
		}
		if strings.HasPrefix(p, "assets/") { // content-hashed by Vite
			a.cache = "public, max-age=31536000, immutable"
		} else {
			a.cache = "no-cache"
		}
		if len(raw) > 512 && !strings.HasSuffix(p, ".woff2") && !strings.HasSuffix(p, ".png") {
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			zw.Write(raw)
			zw.Close()
			if buf.Len() < len(raw) {
				a.gz = buf.Bytes()
			}
		}
		f.m[p] = a
		return nil
	})
	return f, err
}

// Has reports whether the frontend was built into the binary.
func (f *Files) Has(name string) bool { _, ok := f.m[name]; return ok }

// Serve writes the file name (relative to dist) or reports false.
func (f *Files) Serve(w http.ResponseWriter, r *http.Request, name string) bool {
	a, ok := f.m[name]
	if !ok {
		return false
	}
	h := w.Header()
	h.Set("Content-Type", a.ctype)
	h.Set("Cache-Control", a.cache)
	h.Set("Vary", "Accept-Encoding")
	body := a.raw
	if a.gz != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		body = a.gz
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		w.Write(body)
	}
	return true
}
