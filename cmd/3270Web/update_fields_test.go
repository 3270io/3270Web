// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jnnngs/3270Web/internal/host"
)

func TestNormalizeInputValuePreservesLeadingIndentation(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"spaces only", "     ", ""},
		{"nuls only", "\x00\x00\x00", ""},
		{"underscores only", "_____", ""},
		{"leading spaces kept, trailing trimmed", "         LR    R12,R15   ", "         LR    R12,R15"},
		{"leading nuls match rendered spaces", "\x00\x00\x00ABC\x00\x00", "   ABC"},
		{"multiline preserves per-line indentation", "  LINE1  \n    LINE2\x00\x00", "  LINE1\n    LINE2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeInputValue(tc.in); got != tc.want {
				t.Errorf("normalizeInputValue(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestUpdateFieldsPreservesLeadingSpacesAndDetectsIndentChanges(t *testing.T) {
	gin.SetMode(gin.TestMode)

	makeScreen := func(val string) (*host.Screen, *host.Field) {
		screen := &host.Screen{
			Width:       80,
			Height:      1,
			IsFormatted: true,
			Buffer:      [][]rune{make([]rune, 80)},
		}
		for i := range screen.Buffer[0] {
			screen.Buffer[0][i] = ' '
		}
		f := host.NewField(screen, 0, 8, 0, 79, 0, host.AttrColDefault, host.AttrEhDefault)
		f.Value = val
		f.Changed = false
		screen.Fields = []*host.Field{f}
		return screen, f
	}

	postForm := func(app *App, screen *host.Screen, posted string) {
		form := url.Values{}
		form.Set("field_8_0", posted)
		req := httptest.NewRequest(http.MethodPost, "/submit", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		app.updateFields(c, screen)
	}

	app := &App{}

	t.Run("unmodified indented field is not marked changed", func(t *testing.T) {
		screen, f := makeScreen("         LR    R12,R15          ")
		postForm(app, screen, "         LR    R12,R15")
		if f.Changed {
			t.Fatalf("expected unchanged field, got Changed=true value=%q", f.Value)
		}
	})

	t.Run("editing indented field preserves leading spaces", func(t *testing.T) {
		screen, f := makeScreen("         LR    R12,R15          ")
		postForm(app, screen, "         LR    R11,R15")
		if !f.Changed {
			t.Fatal("expected Changed=true after editing indented field")
		}
		if f.Value != "         LR    R11,R15" {
			t.Fatalf("f.Value = %q, want %q", f.Value, "         LR    R11,R15")
		}
	})

	t.Run("indentation-only edit is detected", func(t *testing.T) {
		screen, f := makeScreen("LR    R12,R15                   ")
		postForm(app, screen, "         LR    R12,R15")
		if !f.Changed {
			t.Fatal("expected Changed=true when leading spaces are added")
		}
		if f.Value != "         LR    R12,R15" {
			t.Fatalf("f.Value = %q, want %q", f.Value, "         LR    R12,R15")
		}
	})
}
