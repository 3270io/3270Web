// SPDX-License-Identifier: AGPL-3.0-or-later
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jnnngs/3270Web/internal/authz"
	"github.com/jnnngs/3270Web/internal/users"
)

// Preferences are always scoped to the authenticated caller, never a supplied ID.
func (app *App) UIPreferencesHandler(c *gin.Context) {
	p := principalFrom(c)
	if p.IsAnonymous() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Sign in to save preferences.", "code": "authentication_required"})
		return
	}
	if p.UserID == authz.LocalUserID {
		c.JSON(http.StatusOK, gin.H{"local": true})
		return
	}
	u, found, err := app.userStore().ByID(p.UserID)
	if err != nil || !found {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load your preferences."})
		return
	}
	if c.Request.Method == http.MethodGet {
		c.JSON(http.StatusOK, u.UIPreferences)
		return
	}
	var patch users.UIPreferencesPatch
	if c.ShouldBindJSON(&patch) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid preference payload."})
		return
	}

	if !validUIPreferencesPatch(patch) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown presentation choice."})
		return
	}
	prefs, err := app.userStore().PatchUIPreferences(p.UserID, patch)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save your preferences."})
		return
	}
	c.JSON(http.StatusOK, prefs)
}

// validUIPreferencesPatch reports whether every choice the patch supplies is
// one the page offers. A field left out of the patch is not being changed, so
// it is not checked here. The store checks the merged result again under its
// lock; this answers the caller with a 400 rather than a 500.
func validUIPreferencesPatch(patch users.UIPreferencesPatch) bool {
	if patch.WorkspaceMode != nil && !validWorkspaceMode(*patch.WorkspaceMode) {
		return false
	}
	if patch.TerminalView != nil && !users.ValidTerminalView(*patch.TerminalView) {
		return false
	}
	return true
}

// validWorkspaceMode reports whether m is a workspace the page can show.
// Empty means "never chose" and is always allowed, as it is for the terminal
// view.
func validWorkspaceMode(m string) bool {
	switch m {
	case "", "business", "engineering":
		return true
	}
	return false
}

func (app *App) uiPreferences(c *gin.Context) users.UIPreferences {
	p := principalFrom(c)
	if p.IsAnonymous() || p.UserID == authz.LocalUserID {
		return users.UIPreferences{}
	}
	u, found, err := app.userStore().ByID(p.UserID)
	if err != nil || !found {
		return users.UIPreferences{}
	}
	return u.UIPreferences
}
