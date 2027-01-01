// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"github.com/jnnngs/3270Web/internal/audit"
	"github.com/jnnngs/3270Web/internal/reqsec"
	"github.com/jnnngs/3270Web/internal/users"
)

const setupPath = "/setup"

// setupFocusKey lets a handler name the field the cursor should land in on the
// re-rendered form, when it is not the one renderSetup would guess.
const setupFocusKey = "setupFocus"

// setupState tracks whether the instance still needs its first administrator.
//
// The flag is cached rather than recomputed from the account store on every
// request: this is consulted by middleware on the hot path, and re-reading a
// file per request to answer a question that changes exactly once would be
// waste. It only ever flips one way, from true to false.
type setupState struct {
	mu       sync.RWMutex
	required bool
	// code must be presented on the setup form. It is generated per start and
	// only exists while setup is pending.
	code string
}

func (s *setupState) begin(code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.required = true
	s.code = code
}

func (s *setupState) complete() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.required = false
	s.code = ""
}

func (s *setupState) pending() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.required
}

// matches compares a submitted code in constant time.
func (s *setupState) matches(candidate string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.code == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(normaliseSetupCode(candidate)), []byte(s.code)) == 1
}

// newSetupCode returns a short, unambiguous code for reading off a log and
// typing into a form.
//
// Base32 without padding avoids the character pairs people misread when
// copying by hand (0/O, 1/I/l), which matters because this is a value someone
// transcribes from a terminal rather than pastes.
func newSetupCode() (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate setup code: %w", err)
	}
	raw := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
	return strings.ToUpper(raw), nil
}

// normaliseSetupCode makes transcription forgiving: case and the spacing or
// dashes people insert while copying are ignored.
func normaliseSetupCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if (r >= 'A' && r <= 'Z') || (r >= '2' && r <= '7') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// formatSetupCode groups the code for legibility in the log.
func formatSetupCode(code string) string {
	var parts []string
	for i := 0; i < len(code); i += 4 {
		end := i + 4
		if end > len(code) {
			end = len(code)
		}
		parts = append(parts, code[i:end])
	}
	return strings.Join(parts, "-")
}

// beginSetupIfNeeded arms first-run setup when authentication is on and no
// accounts exist yet.
//
// Requiring a code from the server's own log, rather than letting the first
// visitor claim the instance, is what keeps the window between "started" and
// "has an administrator" from being a land grab. Whoever can read the log is
// already trusted; whoever merely reached the port is not.
func (app *App) beginSetupIfNeeded() error {
	// Every mode that separates users needs a first account, including the one
	// that signs people in through an identity provider: that account is the
	// local administrator who can still get in when the provider cannot be
	// reached, and somebody has to exist before anybody can be given a role.
	if !app.separatesUsers() {
		return nil
	}

	count, err := app.userStore().Count()
	if err != nil {
		return fmt.Errorf("read user store %s: %w", app.userStore().Path(), err)
	}
	if count > 0 {
		app.setup.complete()
		// Accounts may have been created with the CLI, which never runs the
		// setup handler, so the flat layout can still be sitting there. The
		// marker file makes this a no-op on every start after the first.
		if admin, ok, err := app.firstAdminID(); err == nil && ok {
			if err := app.migrateFlatDataToOwner(admin); err != nil {
				log.Printf("data: could not move pre-existing files: %v", err)
			}
		}
		return nil
	}

	code, err := newSetupCode()
	if err != nil {
		return err
	}
	app.setup.begin(code)

	announceSetupCode(code)
	return nil
}

// announceSetupCode puts the code where whoever started the server will look.
//
// To the log, and also to stderr — because those are different places. The
// server redirects its log to a file beside its data, which is exactly where
// a container's operator cannot see it: `docker compose logs` shows the
// process's stdout and stderr, so a code that only reaches the file makes the
// documented first-run flow impossible to complete without exec'ing into the
// container to read it.
//
// On a desktop the two land in the same terminal, so this costs a duplicate
// line in the one case where nobody needed the help.
func announceSetupCode(code string) {
	const (
		intro  = "auth: no accounts yet — open the web interface to create the first administrator"
		expiry = "auth: the code is required once, and stops working as soon as the account exists"
	)
	line := fmt.Sprintf("auth: setup code: %s", formatSetupCode(code))

	log.Print(intro)
	log.Print(line)
	log.Print(expiry)

	fmt.Fprintln(os.Stderr, intro)
	fmt.Fprintln(os.Stderr, line)
	fmt.Fprintln(os.Stderr, expiry)
}

// setupStillPending reports whether the instance is waiting for its first
// administrator, re-reading the account store if it thinks so.
//
// The check at startup is a snapshot, and an account can appear afterwards:
// `3270Web user add` edits the same file while the server runs, which is the
// documented way to create one without a browser. Without this re-read the
// instance would go on funnelling every request into setup — showing a code
// that no longer works — until somebody restarted it.
//
// The extra read costs nothing in the state that matters: it happens only
// while setup is pending, and pending ends the moment an account exists.
func (app *App) setupStillPending() bool {
	if !app.setup.pending() {
		return false
	}
	count, err := app.userStore().Count()
	if err != nil || count == 0 {
		return true
	}
	app.setup.complete()
	// Same tidying the startup path does when it finds accounts already
	// there; the marker file makes it a no-op after the first time.
	if admin, ok, err := app.firstAdminID(); err == nil && ok {
		if err := app.migrateFlatDataToOwner(admin); err != nil {
			log.Printf("data: could not move pre-existing files: %v", err)
		}
	}
	log.Printf("auth: an account now exists; first-run setup is closed")
	return false
}

// RequireSetup funnels every request to the setup page until an administrator
// exists.
//
// Without this an operator would meet a sign-in form with no account that can
// pass it, which looks like a broken instance rather than one waiting to be
// configured.
func (app *App) RequireSetup() gin.HandlerFunc {
	return func(c *gin.Context) {
		pending := app.setupStillPending()
		path := c.Request.URL.Path

		if !pending {
			// Setup is a one-time door; leaving it open afterwards would be a
			// second way to create an administrator.
			if path == setupPath {
				c.Redirect(http.StatusFound, loginPath)
				c.Abort()
				return
			}
			c.Next()
			return
		}

		if path == setupPath || isStaticAssetPath(path) || path == "/healthz" {
			c.Next()
			return
		}
		// A token client cannot complete setup and should not be redirected
		// into it; the 503 below already says the instance is not ready.
		if wantsJSON(c) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error": "3270Web is not set up yet",
				"setup": setupPath,
			})
			return
		}
		c.Redirect(http.StatusFound, setupPath)
		c.Abort()
	}
}

// SetupPageHandler serves the first-run form.
func (app *App) SetupPageHandler(c *gin.Context) {
	app.renderSetup(c, http.StatusOK, "")
}

func (app *App) renderSetup(c *gin.Context, status int, errMessage string) {
	// The two fields that are not secrets come back after a refusal. The setup
	// code is copied out of a log and the username was chosen; both cost
	// something to produce again. Neither password is ever written back. Empty
	// on a first visit, when nothing has been posted.
	code := strings.TrimSpace(c.PostForm("setupCode"))
	username := strings.TrimSpace(c.PostForm("username"))

	// The cursor goes to the field the refusal was about, or failing that the
	// first one still empty, rather than to the top of a form that is mostly
	// filled in.
	focus := c.GetString(setupFocusKey)
	if focus == "" {
		switch {
		case code == "" || status == http.StatusUnauthorized || status == http.StatusTooManyRequests:
			focus = "setupCode"
		case username == "":
			focus = "username"
		default:
			focus = "password"
		}
	}

	setNoStoreHeaders(c)
	c.HTML(status, "setup.html", gin.H{
		"Error":          errMessage,
		"SetupCode":      code,
		"Username":       username,
		"Focus":          focus,
		"MinLength":      users.MinPasswordLength,
		"LogPath":        app.logFilePath,
		"ShowNoTLS":      !reqsec.IsTLS(c.Request),
		"ProxySaysHTTPS": proxyClaimsHTTPS(c),
	})
}

// SetupHandler creates the first administrator.
func (app *App) SetupHandler(c *gin.Context) {
	if !app.setup.pending() {
		c.Redirect(http.StatusFound, loginPath)
		return
	}

	clientIP := reqsec.ClientIP(c.Request)
	code := c.PostForm("setupCode")
	username := strings.TrimSpace(c.PostForm("username"))
	password := c.PostForm("password")
	confirm := c.PostForm("confirmPassword")

	// Throttle the code as if it were a password, because that is what it is.
	// Attempt counts the failure up front, under the same lock that checks the
	// allowance: Allow then RecordFailure let parallel guesses all pass the
	// limiter before the first failure was recorded, which is what login.go
	// closed in the password-form path. See loginLimiter.Attempt.
	limitKeys := []string{"setup:" + clientIP}
	if ok, retryIn := app.loginLimiter.Attempt(limitKeys...); !ok {
		c.Header("Retry-After", strconv.Itoa(retryAfterSeconds(retryIn)))
		app.renderSetup(c, http.StatusTooManyRequests, "Too many attempts. Try again in "+retryAfterText(retryIn)+".")
		return
	}

	if !app.setup.matches(code) {
		log.Printf("auth: setup attempted from %s with an incorrect code", clientIP)
		app.auditRecorder().Log(audit.Entry{
			Event: audit.EventFirstAdmin, Outcome: audit.Denied, ClientIP: clientIP,
			Detail: map[string]string{"reason": "incorrect setup code"},
		})
		app.renderSetup(c, http.StatusUnauthorized, "That setup code is not correct. It is printed in the server log.")
		return
	}
	// The code was right; refund the pre-counted failure so a form-validation
	// error below (bad username, password too short, mismatched confirmation)
	// does not eat into the operator's remaining allowance. Only a wrong code
	// counts against the lockout, which is the behaviour this handler had
	// before Attempt replaced Allow.
	app.loginLimiter.Reset(limitKeys...)
	if err := users.ValidateUsername(username); err != nil {
		c.Set(setupFocusKey, "username")
		app.renderSetup(c, http.StatusBadRequest, humanPasswordError(err))
		return
	}
	if password != confirm {
		app.renderSetup(c, http.StatusBadRequest, "The passwords do not match.")
		return
	}
	if err := users.ValidatePassword(password); err != nil {
		app.renderSetup(c, http.StatusBadRequest, humanPasswordError(err))
		return
	}

	user, err := app.userStore().AddFirstAdmin(username, password)
	if err != nil {
		if errors.Is(err, users.ErrNotFirstUser) {
			// Another request won the race; there is nothing to set up.
			app.setup.complete()
			c.Redirect(http.StatusFound, loginPath)
			return
		}
		log.Printf("auth: setup failed: %v", err)
		app.renderSetup(c, http.StatusInternalServerError, "Could not create the account. Check the server log.")
		return
	}

	app.setup.complete()
	app.loginLimiter.Reset(limitKeys...)
	log.Printf("auth: first administrator %q created from %s; setup is now closed", user.Username, clientIP)
	app.auditRecorder().Log(audit.Entry{
		Event:    audit.EventFirstAdmin,
		Actor:    audit.Actor{UserID: user.ID, Username: user.Username, Role: string(user.Role)},
		ClientIP: clientIP,
		Target:   user.Username,
	})

	// An instance that ran without accounts has files in the flat layout that
	// nothing looks for once data is per-user. Attribute them to the account
	// just created — the only one that exists, and the operator who made them.
	if err := app.migrateFlatDataToOwner(user.ID); err != nil {
		log.Printf("data: could not move pre-existing files to %q: %v", user.Username, err)
	}

	// Sign the new administrator straight in — making them retype the password
	// they just chose proves nothing.
	sess, err := app.authSessions.Create(user.ID, user.Username, user.Role, clientIP, false)
	if err != nil {
		c.Redirect(http.StatusFound, loginPath)
		return
	}
	app.setAuthCookie(c, sess.ID)
	c.Redirect(http.StatusFound, "/")
}
