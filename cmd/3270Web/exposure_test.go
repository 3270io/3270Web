// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/jnnngs/3270Web/internal/authz"
)

// DNS rebinding: a page re-points its own name at 127.0.0.1, so its requests
// reach this server over loopback carrying that name as the Host. With no
// sign-in such a request is refused; a loopback name, or a request arriving on
// another interface, is not.
func TestLoopbackHostCheckRefusesRebinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app := &App{authMode: authz.ModeNone}
	r := gin.New()
	r.Use(app.LoopbackHostCheck())
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })

	serve := func(local, host string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		addr, err := net.ResolveTCPAddr("tcp", local)
		if err != nil {
			t.Fatal(err)
		}
		req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, addr))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	if code := serve("127.0.0.1:3270", "attacker.example:3270"); code != http.StatusMisdirectedRequest {
		t.Errorf("a rebound name over loopback answered %d, want 421", code)
	}
	for _, host := range []string{"localhost:3270", "127.0.0.1:3270", "[::1]:3270", "app.localhost", "0.0.0.0:3270"} {
		if code := serve("127.0.0.1:3270", host); code != http.StatusOK {
			t.Errorf("Host %q over loopback answered %d, want 200", host, code)
		}
	}
	if code := serve("10.0.0.5:3270", "terminal.corp.example"); code != http.StatusOK {
		t.Errorf("a request on a network interface answered %d, want 200", code)
	}

	// A reverse proxy on this machine forwards the public name over loopback.
	t.Setenv("TRUST_PROXY_HEADERS", "true")
	if code := serve("127.0.0.1:3270", "terminal.corp.example"); code != http.StatusOK {
		t.Errorf("behind a declared proxy the check should stand aside; answered %d", code)
	}
	t.Setenv("TRUST_PROXY_HEADERS", "")

	app.authMode = authz.ModeLocal
	if code := serve("127.0.0.1:3270", "attacker.example:3270"); code != http.StatusOK {
		t.Errorf("with sign-in on, the check should stand aside; answered %d", code)
	}
}
