// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The administrator's log is a scrolling box with nothing focusable in it, so
// without a tab stop of its own some browsers give the keyboard no way to
// scroll it. It also opened on the oldest entry, unlike the log viewer in the
// terminal.
func TestTheAdminLogCanBeScrolledFromTheKeyboardAndOpensAtTheNewestEntry(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "web", "templates", "admin-logs.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `data-admin-logs-content tabindex="0" role="region" aria-label="Log entries"`) {
		t.Error("admin-logs.html: the log box must be a named region with a tab stop")
	}
	if !strings.Contains(staticSource(t, "admin-logs.js"), "content.scrollTop = content.scrollHeight") {
		t.Error("admin-logs.js: a refresh must leave the newest entries in view")
	}
}
