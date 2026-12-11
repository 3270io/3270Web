// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// The terminal page loads around 2 MB of script and stylesheet from /static/,
// and every one of them used to go over the wire uncompressed. Those files
// shrink to roughly a quarter under gzip (copilot-panel.js 220 KB -> 60 KB,
// keyboard.js 132 KB -> 36 KB), which is most of a cold page load on a slow or
// remote link. Only /static/ is compressed: the files there carry no secrets,
// so compressing them cannot leak a token the way compressing a page that
// echoes request data next to one can. Fonts and images are already compressed
// formats and are left alone.
var staticGzipExts = map[string]bool{
	".js": true, ".css": true, ".svg": true, ".json": true, ".txt": true, ".html": true, ".map": true,
}

// A gzip.Writer carries ~800 KB of compressor state; reusing them keeps a page
// load of a few dozen assets from allocating that per file.
var staticGzipPool = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
	return w
}}

func staticGzipMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		r := c.Request
		if r.Method != http.MethodGet ||
			!strings.HasPrefix(r.URL.Path, "/static/") ||
			!staticGzipExts[strings.ToLower(path.Ext(r.URL.Path))] ||
			r.Header.Get("Range") != "" ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			c.Next()
			return
		}
		c.Header("Vary", "Accept-Encoding")
		w := &gzipStaticWriter{ResponseWriter: c.Writer}
		c.Writer = w
		c.Next()
		if w.gz != nil {
			_ = w.gz.Close()
			staticGzipPool.Put(w.gz)
		}
	}
}

// gzipStaticWriter compresses a 200 response and passes anything else (a 304
// from a conditional request, a 404) through untouched. The choice waits for
// the first byte of body: gin's static handler provisionally sets 404 before
// the file server overwrites it with the real status, so the status at
// WriteHeader time is not yet the one that will be sent.
type gzipStaticWriter struct {
	gin.ResponseWriter
	decided bool
	gz      *gzip.Writer
}

func (w *gzipStaticWriter) decide() {
	w.decided = true
	h := w.Header()
	if w.Status() == http.StatusOK && h.Get("Content-Encoding") == "" {
		h.Set("Content-Encoding", "gzip")
		h.Del("Content-Length")
		w.gz = staticGzipPool.Get().(*gzip.Writer)
		w.gz.Reset(w.ResponseWriter)
	}
}

func (w *gzipStaticWriter) Write(b []byte) (int, error) {
	if !w.decided {
		w.decide()
	}
	if w.gz != nil {
		return w.gz.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *gzipStaticWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *gzipStaticWriter) Flush() {
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}
