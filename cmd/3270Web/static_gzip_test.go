// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func staticGzipTestRouter(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	body := strings.Repeat("function terminal() { return 3270; }\n", 500)
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logo.png"), []byte("\x89PNG not really"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(staticGzipMiddleware())
	r.Static("/static", dir)
	return r, body
}

func getStatic(r http.Handler, p string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, p, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestStaticScriptIsServedGzippedAndDecodesToTheFile(t *testing.T) {
	r, body := staticGzipTestRouter(t)
	w := getStatic(r, "/static/app.js", map[string]string{"Accept-Encoding": "gzip, br"})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if got := w.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if cl := w.Header().Get("Content-Length"); cl != "" {
		t.Errorf("Content-Length %q describes the uncompressed file and must not be sent", cl)
	}
	if w.Body.Len() >= len(body) {
		t.Errorf("compressed body %d bytes is not smaller than the %d byte file", w.Body.Len(), len(body))
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Error("decompressed body differs from the file")
	}
}

func TestStaticIsNotCompressedWhereItWouldBeWrongOrPointless(t *testing.T) {
	r, body := staticGzipTestRouter(t)
	cases := map[string]struct {
		path string
		hdr  map[string]string
	}{
		"client without gzip": {"/static/app.js", nil},
		"already compressed":  {"/static/logo.png", map[string]string{"Accept-Encoding": "gzip"}},
		"range request":       {"/static/app.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"}},
		"missing file":        {"/static/nope.js", map[string]string{"Accept-Encoding": "gzip"}},
	}
	for name, tc := range cases {
		w := getStatic(r, tc.path, tc.hdr)
		if got := w.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("%s: Content-Encoding = %q, want none", name, got)
		}
		if name == "client without gzip" && w.Body.String() != body {
			t.Errorf("%s: body differs from the file", name)
		}
	}
}

func TestStaticRevalidationStillAnswers304(t *testing.T) {
	r, _ := staticGzipTestRouter(t)
	first := getStatic(r, "/static/app.js", map[string]string{"Accept-Encoding": "gzip"})
	lm := first.Header().Get("Last-Modified")
	if lm == "" {
		t.Fatal("no Last-Modified to revalidate against")
	}
	w := getStatic(r, "/static/app.js", map[string]string{"Accept-Encoding": "gzip", "If-Modified-Since": lm})
	if w.Code != http.StatusNotModified {
		t.Fatalf("status %d, want 304", w.Code)
	}
	if w.Header().Get("Content-Encoding") != "" || w.Body.Len() != 0 {
		t.Error("a 304 must carry no compressed body")
	}
}
