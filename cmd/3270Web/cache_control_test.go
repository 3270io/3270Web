// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jnnngs/3270Web/internal/authz"
)

// The sign-in page, the first-run setup page and the forced password-change
// page all carry credential fields and echo transient state (the typed
// username, the setup code, a refusal message). A shared proxy, a browser's
// back-forward cache, or the disk cache holding a copy of any of them turns a
// one-time submission into something somebody else can read later, so these
// responses must refuse storage.
func TestCredentialFormsAreNotStorable(t *testing.T) {
	app, r := newAuthTestApp(t, "local")
	addUser(t, app, "alice", authz.RoleUser, false)

	// GET /login: the sign-in form itself.
	w := getWithAuth(r, loginPath, "", "10.0.0.1")
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want 200", loginPath, w.Code)
	}
	assertNotStorable(t, "GET "+loginPath, w.Header())

	// A failed POST /login re-renders the form with the typed username; the
	// re-render must also refuse storage.
	w = doLogin(t, r, "alice", "wrong-password", "10.0.0.1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("failed login status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
	assertNotStorable(t, "POST "+loginPath+" (refusal)", w.Header())

	// GET /account/password is a form with a password field.
	w = getWithAuth(r, changePasswordPath, "", "10.0.0.1")
	// It redirects for an anonymous caller, but when it renders the form it
	// must refuse storage.
	if w.Code == http.StatusOK {
		assertNotStorable(t, "GET "+changePasswordPath, w.Header())
	}
}

func TestSetupFormIsNotStorable(t *testing.T) {
	_, r := newSetupTestApp(t)

	w := getWithAuth(r, setupPath, "", "10.0.0.1")
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want 200", setupPath, w.Code)
	}
	assertNotStorable(t, "GET "+setupPath, w.Header())

	// A refusal refills the form with the typed setup code; a cached copy would
	// leak that code to whoever reads the cache next.
	form := url.Values{
		"setupCode":       {"WRONGCODE"},
		"username":        {"admin"},
		"password":        {loginTestPassword},
		"confirmPassword": {loginTestPassword},
	}
	w = postSetup(r, form, "10.0.0.1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("setup refusal status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
	assertNotStorable(t, "POST "+setupPath+" (refusal)", w.Header())
}

func assertNotStorable(t *testing.T, name string, h http.Header) {
	t.Helper()
	if got := h.Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("%s: Cache-Control = %q, want to contain no-store", name, got)
	}
	if got := h.Get("Pragma"); got != "no-cache" {
		t.Errorf("%s: Pragma = %q, want no-cache", name, got)
	}
}
