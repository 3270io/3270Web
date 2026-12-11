// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Refresh button on an admin page fetches without a form submit, so ui.js's
// automatic busy state never reaches it. Without its own, a slow answer looks
// like a click that did nothing, and a screen reader hears nothing at all.
func TestAdminRefreshButtonsAnnounceTheirBusyState(t *testing.T) {
	for _, name := range []string{"admin-audit.js", "admin-groups.js", "admin-overview.js", "admin-users.js"} {
		source, err := os.ReadFile(filepath.Join("..", "..", "web", "static", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(source)
		for _, want := range []string{"setAttribute('aria-busy', 'true')", "removeAttribute('aria-busy')", "Refreshing…"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: Refresh handler lacks %q", name, want)
			}
		}
	}
}
