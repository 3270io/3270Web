// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jnnngs/3270Web/internal/authz"
)

// An unknown page gets the styled error template, and an unknown /api path gets
// a JSON body — not Gin's plain-text "404 page not found".
func TestNoRouteServesStyledPageAndJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv(authz.ModeEnv, "none")

	r, err := buildRouter(newTestApp(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}

	page := httptest.NewRecorder()
	r.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/does-not-exist", nil))
	if page.Code != http.StatusNotFound {
		t.Errorf("page status = %d, want 404", page.Code)
	}
	if ct := page.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("page content-type = %q, want text/html", ct)
	}
	if !strings.Contains(page.Body.String(), "error-card") {
		t.Error("404 page did not render the styled error template")
	}

	api := httptest.NewRecorder()
	r.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil))
	if api.Code != http.StatusNotFound {
		t.Errorf("api status = %d, want 404", api.Code)
	}
	if ct := api.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("api content-type = %q, want application/json", ct)
	}
}
