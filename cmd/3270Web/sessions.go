// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/jnnngs/3270Web/internal/host"
	"github.com/jnnngs/3270Web/internal/session"
)

// Concurrent sessions.
//
// A business user routinely keeps three to six host sessions open at once —
// one for the application they are working in, one for a lookup, one for
// TSO. Until now a browser could hold exactly one, because the
// 3270Web_session cookie was both "which session" and "the only session".
//
// The design keeps that cookie meaning "the ACTIVE session", so every
// existing handler — Screen, Submit, Chaos, Copilot, the REST API — resolves
// a session exactly as before and needed no changes. A second cookie carries
// the roster of session IDs this browser owns. Switching tabs is therefore
// just a matter of which ID is in the active cookie.
//
// Possession of a session ID is already the only credential this app has (see
// the audit's note on there being no authentication), so a roster of IDs is
// exactly as strong as the single ID it replaces — no more, no less. What the
// roster does add is a boundary: switching to or closing a session requires
// that ID to be in the caller's own roster, so these endpoints cannot be used
// to enumerate or hop into a session the caller does not already hold.

const (
	sessionRosterCookieName = "3270Web_sessions"
	// maxConcurrentSessions caps how many s3270 subprocesses one user may have
	// running. Six covers the realistic working set; the cap exists so a stuck
	// client cannot fork processes without bound.
	//
	// It is enforced in startHostSessionWithProfile, against the session
	// manager. It used to be enforced here against the length of the roster
	// cookie, which the client sends: clearing the cookie reset the count to
	// zero while the sessions and their subprocesses kept running, and two of
	// the three ways to open a session did not consult it at all.
	maxConcurrentSessions = 6
	// maxTotalSessionsDefault bounds the whole instance. Per-user caps do not
	// bound anything on their own once there can be many users.
	maxTotalSessionsDefault = 64
)

// sessionRoster returns the session IDs this browser owns, dropping any that
// no longer exist. Sessions die independently of the cookie — the idle reaper
// removes them, a host drops — so the roster is always filtered against the
// manager rather than trusted as-is.
func (app *App) sessionRoster(c *gin.Context) []string {
	raw := getCookieValue(c, sessionRosterCookieName)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	seen := make(map[string]struct{})
	var live []string
	for _, id := range strings.Split(raw, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		// PeekSession, not GetSession: merely listing tabs must not count as
		// activity on every session, or none of them would ever be reaped.
		sess, ok := app.SessionManager.PeekSession(id)
		if !ok {
			continue
		}
		// A cookie is client-supplied, so an ID in it proves nothing about
		// who may use the session. Filtering here keeps a stale or planted
		// entry from showing up as somebody else's tab.
		if !app.mayUseSession(c, sess) {
			continue
		}
		seen[id] = struct{}{}
		live = append(live, id)
	}
	return live
}

func (app *App) setSessionRoster(c *gin.Context, ids []string) {
	setSessionCookie(c, sessionRosterCookieName, strings.Join(ids, ","))
}

// rememberSession adds a session to the roster and makes it active. Returns
// the resulting roster.
func (app *App) rememberSession(c *gin.Context, id string) []string {
	roster := app.sessionRoster(c)
	for _, existing := range roster {
		if existing == id {
			app.setSessionRoster(c, roster)
			return roster
		}
	}
	roster = append(roster, id)
	app.setSessionRoster(c, roster)
	return roster
}

// forgetSession drops a session from the roster. If it was the active one,
// the caller is moved to whichever tab is left (the one before it, matching
// what closing a browser tab does), or to no session at all if it was the
// last.
func (app *App) forgetSession(c *gin.Context, id string) []string {
	roster := app.sessionRoster(c)
	next := make([]string, 0, len(roster))
	removedAt := -1
	for i, existing := range roster {
		if existing == id {
			removedAt = i
			continue
		}
		next = append(next, existing)
	}
	app.setSessionRoster(c, next)

	if getCookieValue(c, sessionCookieName) != id {
		return next
	}
	if len(next) == 0 {
		setSessionCookie(c, sessionCookieName, "")
		return next
	}
	fallback := removedAt - 1
	if fallback < 0 {
		fallback = 0
	}
	if fallback >= len(next) {
		fallback = len(next) - 1
	}
	setSessionCookie(c, sessionCookieName, next[fallback])
	return next
}

// replaceSessionInRoster swaps oldID for newID in place. Reconnecting starts
// a fresh session with a new ID, and without this the reconnected tab would
// silently jump to the end of the bar — the roster filters the dead ID out
// and the new one gets appended.
func (app *App) replaceSessionInRoster(c *gin.Context, oldID, newID string) {
	raw := getCookieValue(c, sessionRosterCookieName)
	var out []string
	replaced := false
	for _, id := range strings.Split(raw, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if id == oldID {
			out = append(out, newID)
			replaced = true
			continue
		}
		if id == newID {
			continue
		}
		if _, ok := app.SessionManager.PeekSession(id); !ok {
			continue
		}
		out = append(out, id)
	}
	if !replaced {
		out = append(out, newID)
	}
	app.setSessionRoster(c, out)
}

// selectionScreenTabLabel names a tab that is still on the menu.
const selectionScreenTabLabel = "Session manager"

type sessionTab struct {
	ID     string `json:"id"`
	Target string `json:"target"`
	Label  string `json:"label"`
	Active bool   `json:"active"`
	// Menu marks a tab still sitting on the selection screen. The label says
	// so too, but only until two of them collide and are numbered apart, and a
	// client should not have to parse its own labels back.
	Menu bool `json:"menu,omitempty"`
	// Dropped says the host has hung up. It is as fresh as the last probe the
	// screen stream made, see probeTabs.
	Dropped bool `json:"dropped,omitempty"`
	// Activity is "recording" or "exploring" while the session is doing that.
	Activity string `json:"activity,omitempty"`

	named   bool // renamed by its operator, so never numbered
	session *session.Session
}

// State is what the tab bar says about a session beyond its name, or "".
func (t sessionTab) State() string {
	switch {
	case t.Dropped:
		return "disconnected"
	default:
		return t.Activity
	}
}

// sessionTabs describes the browser's open sessions for the tab bar.
func (app *App) sessionTabs(c *gin.Context) []sessionTab {
	tabs := app.rosterTabs(c)
	disambiguateTabLabels(tabs)
	return tabs
}

func (app *App) rosterTabs(c *gin.Context) []sessionTab {
	activeID := getCookieValue(c, sessionCookieName)
	roster := app.sessionRoster(c)
	tabs := make([]sessionTab, 0, len(roster))
	for _, id := range roster {
		s, ok := app.SessionManager.PeekSession(id)
		if !ok {
			continue
		}
		tabs = append(tabs, app.tabFor(s, activeID))
	}
	return tabs
}

// tabFor describes one session the way the tab bar names it.
func (app *App) tabFor(s *session.Session, activeID string) sessionTab {
	target := formatSessionTarget(s)
	label := sessionTabLabel(s, target)
	// A session still sitting on the menu has no host to be named after —
	// its address is a loopback listener this process opened — so it is
	// named for what is on the screen. Once a system is chosen the menu is
	// stopped and the tab takes that host's name.
	_, onMenu := app.menus().get(s.ID)
	if onMenu {
		target = selectionScreenTabLabel
		label = selectionScreenTabLabel
	}
	tab := sessionTab{
		ID:      s.ID,
		Target:  target,
		Label:   label,
		Active:  s.ID == activeID,
		Menu:    onMenu,
		session: s,
	}
	withSessionLock(s, func() {
		if s.TabName != "" {
			tab.Label, tab.named = s.TabName, true
		}
		tab.Dropped = s.TabDropped
		if s.Recording != nil && s.Recording.Active {
			tab.Activity = "recording"
		}
	})
	if tab.Activity == "" && app.chaosEngines != nil {
		if eng, ok := app.chaosEngines.get(s.ID); ok && eng != nil && eng.Active() {
			tab.Activity = "exploring"
		}
	}
	return tab
}

// probeTabs refreshes TabDropped for every session on this browser's tab bar,
// by asking each terminal whether it still has a host. It can wait a while on
// a session in the middle of a file transfer, so it is not for a request path.
func (app *App) probeTabs(c *gin.Context) {
	for _, id := range app.sessionRoster(c) {
		s, ok := app.SessionManager.PeekSession(id)
		if !ok {
			continue
		}
		h := app.sessionHost(s)
		if h == nil {
			continue
		}
		dropped := !h.IsConnected()
		if !dropped {
			state, err := h.Query("ConnectionState")
			dropped = host.IsDisconnected(err) || strings.HasPrefix(strings.TrimSpace(state), "not-connected")
		}
		withSessionLock(s, func() { s.TabDropped = dropped })
	}
}

// accountSessionTabs lists every session the caller's account holds: the
// browser's own tabs first, then any others.
//
// The others are what the roster cannot show — a session opened from another
// browser or by an API client, or one this browser stopped remembering when its
// cookie expired. They count against the per-user cap all the same, so the
// connect page's "session limit reached" panel has to be able to offer them: a
// list limited to the roster is empty in exactly the case where somebody is
// stuck.
func (app *App) accountSessionTabs(c *gin.Context) []sessionTab {
	tabs := app.rosterTabs(c)
	listed := make(map[string]struct{}, len(tabs))
	for _, tab := range tabs {
		listed[tab.ID] = struct{}{}
	}
	activeID := getCookieValue(c, sessionCookieName)
	owned := app.SessionManager.ListSessionsFor(principalFrom(c).UserID)
	sort.Slice(owned, func(i, j int) bool { return owned[i].ID < owned[j].ID })
	for _, s := range owned {
		if _, dup := listed[s.ID]; dup || !app.mayUseSession(c, s) {
			continue
		}
		tabs = append(tabs, app.tabFor(s, activeID))
	}
	disambiguateTabLabels(tabs)
	return tabs
}

// mayManageSession reports whether the caller may switch to or close the
// session with this ID: it is in their roster, or it belongs to their account.
//
// The roster used to be the whole answer. It is still how the tab bar knows
// what to show, but isolation between people is ownership — see mayUseSession —
// and an owner who cannot reach their own session because a cookie lapsed has
// no way to free the slot it holds. An unowned session or another account's is
// not reachable this way: Principal.Owns refuses both.
func (app *App) mayManageSession(c *gin.Context, id string) bool {
	if containsString(app.sessionRoster(c), id) {
		return true
	}
	s, ok := app.SessionManager.PeekSession(id)
	return ok && principalFrom(c).Owns(s.OwnerID)
}

// disambiguateTabLabels makes every tab distinguishable at a glance. Two
// sessions to the same host is an ordinary thing to want — two TSO sessions,
// or the same application twice — and a row of tabs all reading "mainframe"
// is a row of tabs you cannot navigate.
//
// Labels shared by different hosts fall back to the full target, which carries
// the port. Labels still shared are numbered from the second tab on — "Pet
// Store", "Pet Store 2" — and a number is kept for the life of its session, so
// closing one tab does not rename another.
func disambiguateTabLabels(tabs []sessionTab) {
	targets := make(map[string]map[string]bool, len(tabs))
	for _, t := range tabs {
		if targets[t.Label] == nil {
			targets[t.Label] = make(map[string]bool)
		}
		targets[t.Label][t.Target] = true
	}
	for i, t := range tabs {
		// A sample app's address is ours, not something its operator would know.
		if !t.named && len(targets[t.Label]) > 1 && t.Target != "" && !strings.HasPrefix(t.Target, sampleAppPrefix) {
			tabs[i].Label = t.Target
		}
	}

	highest := make(map[string]int, len(tabs))
	ordinals := make([]int, len(tabs))
	for i, t := range tabs {
		if t.named || t.session == nil {
			continue
		}
		withSessionLock(t.session, func() {
			if t.session.TabBase == t.Label {
				ordinals[i] = t.session.TabOrdinal
			}
		})
		highest[t.Label] = max(highest[t.Label], ordinals[i])
	}
	for i, t := range tabs {
		if t.named {
			continue
		}
		if ordinals[i] == 0 {
			highest[t.Label]++
			ordinals[i] = highest[t.Label]
			if t.session != nil {
				withSessionLock(t.session, func() {
					t.session.TabBase, t.session.TabOrdinal = t.Label, ordinals[i]
				})
			}
		}
		if ordinals[i] > 1 {
			tabs[i].Label = fmt.Sprintf("%s %d", t.Label, ordinals[i])
		}
	}
}

// sessionTabLabel picks what to show on a tab. A saved connection gives its
// name and a sample app its short one; anything else gets the bare hostname, since "mainframe.corp:992" is
// mostly port noise at tab width.
func sessionTabLabel(s *session.Session, target string) string {
	if s == nil {
		return target
	}
	connection := ""
	withSessionLock(s, func() { connection = s.ConnectionName })
	if connection != "" {
		return connection
	}
	hostPart := target
	if id, _, ok := parseSampleAppHost(hostPart); ok {
		if cfg, ok := sampleAppConfig(id); ok {
			return cfg.TabName
		}
	}
	withoutPort := hostPart
	if idx := strings.LastIndex(hostPart, ":"); idx > 0 && !strings.Contains(hostPart[idx:], "]") {
		withoutPort = hostPart[:idx]
	}
	if withoutPort == "" {
		return target
	}
	return withoutPort
}

// SessionsListHandler returns the browser's open sessions.
func (app *App) SessionsListHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"sessions": app.sessionTabs(c),
		"max":      app.perUserSessionCap(),
		// Which chooser this account uses. Where the selection screen is what
		// they meet at sign-in, it is what another tab should be as well; see
		// SessionsNewHandler.
		"sessionManager": app.selectionScreenApplies(c),
	})
}

// SessionsNewHandler opens an additional host session and makes it active.
// The existing sessions keep running — that is the whole point.
func (app *App) SessionsNewHandler(c *gin.Context) {
	// A friendly early answer for the common case. The cap that actually
	// holds is in startHostSessionWithProfile, which every creation path goes
	// through; this one only exists so the UI can say something better than a
	// generic failure.
	if app.SessionManager.CountFor(principalFrom(c).UserID) >= app.perUserSessionCap() {
		c.JSON(http.StatusConflict, gin.H{
			"error": "You already have the maximum number of sessions open. Close one first.",
			"max":   app.perUserSessionCap(),
		})
		return
	}

	// Another tab of the selection screen, for an account that picks its host
	// there. Asking such an operator for a hostname, or offering them a second
	// chooser of our own, would answer a question the instance has already
	// decided how to ask: the menu is the host list they were given, branded
	// and audience-filtered, and it is what "open another session" should mean
	// wherever it is what "sign in" means.
	if strings.TrimSpace(c.PostForm("menu")) != "" {
		assigned, err := app.hostsAssigned(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not read the host list"})
			return
		}
		if len(assigned) < 2 {
			// Not a state the tab bar asks for — it is told which chooser
			// applies — so this is a stale page rather than a mistake worth a
			// paragraph.
			c.JSON(http.StatusConflict, gin.H{"error": "this account does not use the session manager"})
			return
		}
		// Whether there is a menu is decided by what the account was given;
		// what is on it is everything it may reach, as at sign-in.
		profiles, err := app.assignedProfiles(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not read the host list"})
			return
		}
		sess, ok := app.startSelectionScreen(c, profiles)
		if !ok {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "We couldn't open the session manager. Please try again."})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "id": sess.ID, "sessions": app.sessionTabs(c)})
		return
	}

	// A named profile is preferred over a bare hostname: it carries TLS, LU,
	// model and code page, none of which "host:port" can express.
	var profile *ConnectionProfile
	hostname := strings.TrimSpace(c.PostForm("hostname"))
	if name := strings.TrimSpace(c.PostForm("profile")); name != "" {
		found, ok := app.findVisibleProfile(c, name)
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("connection profile %q no longer exists", name)})
			return
		}
		profile = &found
		hostname = found.displayTarget()
	}
	if hostname == "" {
		hostname = strings.TrimSpace(getCookieValue(c, lastTargetCookieName))
	}
	if hostname == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "a host or profile is required to open a session"})
		return
	}

	sess, err := app.startHostSessionWithProfile(c, hostname, profile)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": connectErrorMessage(hostname, err)})
		return
	}
	setSessionCookie(c, sessionCookieName, sess.ID)
	setSessionCookie(c, lastTargetCookieName, hostname)
	app.rememberSession(c, sess.ID)

	c.JSON(http.StatusOK, gin.H{"ok": true, "id": sess.ID, "sessions": app.sessionTabs(c)})
}

// SessionsSwitchHandler makes another of the browser's sessions active.
func (app *App) SessionsSwitchHandler(c *gin.Context) {
	id := strings.TrimSpace(c.PostForm("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session id is required"})
		return
	}
	// Must be in this browser's own roster or belong to this account. Checking
	// only that the session exists would turn this into a way to step into
	// someone else's.
	if !app.mayManageSession(c, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That session has already ended."})
		return
	}
	setSessionCookie(c, sessionCookieName, id)
	// A session resumed from outside the roster joins it, so the tab bar on
	// the terminal page shows what the person has just opened.
	app.rememberSession(c, id)
	if s, ok := app.SessionManager.PeekSession(id); ok {
		if target := formatSessionTarget(s); target != "" {
			setSessionCookie(c, lastTargetCookieName, target)
		}
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "id": id, "sessions": app.sessionTabs(c)})
}

// SessionsCloseHandler ends one session and leaves the others running.
func (app *App) SessionsCloseHandler(c *gin.Context) {
	id := strings.TrimSpace(c.PostForm("id"))
	if id == "" {
		id = getCookieValue(c, sessionCookieName)
	}
	if id == "" || !app.mayManageSession(c, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That session has already ended."})
		return
	}
	if s, ok := app.SessionManager.PeekSession(id); ok {
		app.cleanupSession(s)
	}
	remaining := app.forgetSession(c, id)
	c.JSON(http.StatusOK, gin.H{
		"ok":        true,
		"remaining": len(remaining),
		"sessions":  app.sessionTabs(c),
	})
}

// maxTabNameRunes is the longest name a tab can be given.
const maxTabNameRunes = 40

// SessionsRenameHandler names one of the browser's tabs. An empty name puts
// the automatic one back.
func (app *App) SessionsRenameHandler(c *gin.Context) {
	id := strings.TrimSpace(c.PostForm("id"))
	if id == "" || !app.mayManageSession(c, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That session has already ended."})
		return
	}
	s, ok := app.SessionManager.PeekSession(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "That session has already ended."})
		return
	}
	name := strings.Join(strings.Fields(c.PostForm("name")), " ")
	if r := []rune(name); len(r) > maxTabNameRunes {
		name = string(r[:maxTabNameRunes])
	}
	withSessionLock(s, func() { s.TabName = name })
	c.JSON(http.StatusOK, gin.H{"ok": true, "sessions": app.sessionTabs(c)})
}

func containsString(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
