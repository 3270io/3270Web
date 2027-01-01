// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"strings"
	"testing"
)

// An open printer panel re-reads its status every five seconds. Redrawing an
// unchanged job list each time took the focus off its buttons, so a keyboard
// user had five seconds to reach Delete. The buttons also read the same on
// every row, with no word of which job they act on.
func TestThePrinterPanelKeepsTheKeyboardsPlaceAndNamesEachJobsButtons(t *testing.T) {
	js := staticSource(t, "printer.js")
	guard := strings.Index(js, "if (key === shownJobs)")
	redraw := strings.Index(js, `jobsEl.textContent = "";`)
	if guard < 0 || redraw < 0 || guard > redraw {
		t.Error("printer.js: an unchanged job list must be left alone, not redrawn")
	}
	for _, want := range []string{
		`download.setAttribute("aria-label", "Download print job, " + label)`,
		`remove.setAttribute("aria-label", "Delete print job, " + label)`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("printer.js does not contain %q", want)
		}
	}
}
