// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/jnnngs/3270Web/internal/authz"
	"github.com/jnnngs/3270Web/internal/reqsec"
)

// warnIfUnauthenticatedAndExposed says so, loudly, when this instance is
// listening somewhere other people can reach it and has no sign-in.
//
// The two settings are individually reasonable and only dangerous together.
// AUTH_MODE=none is the historical default and the right one for a laptop:
// there is one person, and asking them to invent a password to reach their own
// terminal would be theatre. Listening on every interface is what a container
// has to do for a published port to work at all — a loopback-only listener
// inside a container is unreachable however the ports are mapped.
//
// Put together they are an unauthenticated administrator: with no
// authentication every request resolves to authz.Local(), which holds the
// admin role, so whoever reaches the port can open terminal sessions, read the
// settings and the log, and restart the service. Nothing about the running
// system looks different, which is why this is worth a paragraph in the log
// rather than a line.
//
// It warns rather than refuses. An operator who has put this behind an
// authenticating proxy, or on a network where that is genuinely the intent,
// has made a decision this process cannot see, and refusing to start would
// break their deployment on an upgrade to make a point. The shipped Docker
// Compose file turns authentication on instead, which is where the default
// that mattered actually lives.
func (app *App) warnIfUnauthenticatedAndExposed(addr string) {
	if app.authMode != authz.ModeNone || !isExposedListenAddr(addr) {
		return
	}
	log.Printf("SECURITY: 3270Web is listening on %s with %s unset, so it is "+
		"reachable from the network with no sign-in.", addr, authz.ModeEnv)
	log.Printf("SECURITY: every request then arrives as the local operator, " +
		"which carries the administrator role — terminal sessions, settings, " +
		"the audit log and restart, without a password.")
	log.Printf("SECURITY: set %s=local (the first start prints a setup code "+
		"for creating the first administrator), or bind the listener to "+
		"127.0.0.1 with WEBUI_BIND. See https://3270Web.3270.io/multi-user/", authz.ModeEnv)
}

// isExposedListenAddr reports whether a listen address can be reached from
// somewhere other than this machine.
//
// The unspecified address ("0.0.0.0", "::", and the empty host net.Listen
// accepts) is every interface, which is the case that matters. A specific
// non-loopback address is reachable on that interface. Loopback is not.
func isExposedListenAddr(addr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		host = strings.TrimSpace(addr)
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		// A name rather than an address. "localhost" is the one worth
		// recognising; anything else this process cannot classify is assumed
		// reachable, because a warning nobody needed is cheaper than a silence
		// somebody did.
		return !strings.EqualFold(host, "localhost")
	}
	return !ip.IsLoopback()
}

// LoopbackHostCheck refuses, with no sign-in configured, a request that
// arrived over loopback but names some other host.
//
// That combination is DNS rebinding: a page on attacker.example re-points its
// own name at 127.0.0.1, so the browser treats this server as that site. Its
// Origin then matches its Host and passes the CSRF check, and with no sign-in
// the page is the local administrator. A browser only ever sends a loopback
// name to a loopback listener of its own accord, so nothing legitimate is
// refused. Requests arriving on another interface are left alone: anyone who
// can reach those can already send whatever they like. With
// TRUST_PROXY_HEADERS set the operator has declared a proxy in front, which
// connects over loopback carrying the public name, so the check stands aside.
func (app *App) LoopbackHostCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		if app.authMode == authz.ModeNone && !reqsec.TrustProxyHeaders() && arrivedOnLoopback(c.Request) && !isLoopbackHostHeader(c.Request.Host) {
			log.Printf("refusing a request for host %q that arrived on loopback with %s unset", c.Request.Host, authz.ModeEnv)
			c.AbortWithStatus(http.StatusMisdirectedRequest)
			return
		}
		c.Next()
	}
}

func arrivedOnLoopback(r *http.Request) bool {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHostHeader(hostHeader string) bool {
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	// Some distributions map the machine's own name to 127.0.1.1, so a browser
	// on this machine may legitimately use it. A rebinding page uses its own.
	if name, err := os.Hostname(); err == nil && name != "" {
		name = strings.ToLower(name)
		if host == name || host == strings.SplitN(name, ".", 2)[0] {
			return true
		}
	}
	// 0.0.0.0 reaches this machine's listeners on Linux and macOS, and people
	// type it.
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}
