// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jnnngs/3270Web/internal/host"
	"github.com/jnnngs/3270Web/internal/sensitive"
)

// passwordScreen builds a screen with a hidden password field holding
// "hunter2" and an ordinary input holding "alice".
func passwordScreen() *host.Screen {
	s := &host.Screen{
		Width:       80,
		Height:      3,
		IsFormatted: true,
		Buffer:      make([][]rune, 3),
	}
	for i := range s.Buffer {
		s.Buffer[i] = make([]rune, 80)
		for x := range s.Buffer[i] {
			s.Buffer[i][x] = ' '
		}
	}
	// Protected label "Password:" at row 0, cols 0-8.
	s.Fields = append(s.Fields, host.NewField(s, host.AttrProtected, 0, 0, 8, 0, 0, 0))
	// Hidden (password) input at row 0, cols 10-19.
	s.Fields = append(s.Fields, host.NewField(s, host.AttrDisp1|host.AttrDisp2, 10, 0, 19, 0, 0, 0))
	copy(s.Buffer[0][10:], []rune("hunter2   "))
	// Ordinary unprotected input at row 1, cols 0-9.
	s.Fields = append(s.Fields, host.NewField(s, 0x00, 0, 1, 9, 1, 0, 0))
	copy(s.Buffer[1][0:], []rune("alice     "))
	return s
}

// TestEveryScreenSerializerRedactsHiddenFields runs the hidden-field rule
// over every function that turns a *host.Screen into JSON.
//
// screenToPublicJSON shipped without the redaction screenToJSON has, so
// /api/v1 returned typed passwords in both `value` and `text` to any bearer
// token holder. Enumerating the serializers here — rather than testing one
// of them — is what makes the next serializer fail loudly instead of
// quietly repeating it.
func TestEveryScreenSerializerRedactsHiddenFields(t *testing.T) {
	// Each serializer names its own keys; the rule is identical.
	serializers := []struct {
		name      string
		render    func(*host.Screen, *sensitive.Tokenizer) gin.H
		rowKey    string
		colKey    string
		hiddenAt  [2]int // row, col of the hidden field
		visibleAt [2]int
	}{
		{"screenToJSON", screenToJSON, "row", "col", [2]int{0, 10}, [2]int{1, 0}},
		{"screenToPublicJSON", screenToPublicJSON, "start_row", "start_col", [2]int{0, 10}, [2]int{1, 0}},
	}

	for _, sz := range serializers {
		t.Run(sz.name, func(t *testing.T) {
			out := sz.render(passwordScreen(), sensitive.NewTokenizer())

			text, _ := out["text"].(string)
			if strings.Contains(text, "hunter2") {
				t.Errorf("screen text leaked hidden field value: %q", text)
			}
			if !strings.Contains(text, "alice") {
				t.Errorf("screen text should still contain the visible field value: %q", text)
			}

			fields, ok := out["fields"].([]gin.H)
			if !ok {
				t.Fatalf("fields has unexpected type %T", out["fields"])
			}

			var sawHidden, sawVisible bool
			for _, f := range fields {
				row, _ := f[sz.rowKey].(int)
				col, _ := f[sz.colKey].(int)
				val, _ := f["value"].(string)
				switch {
				case row == sz.hiddenAt[0] && col == sz.hiddenAt[1]:
					sawHidden = true
					if h, _ := f["hidden"].(bool); !h {
						t.Error("expected hidden=true on the password field")
					}
					if val != "" {
						t.Errorf("hidden field value should be redacted, got %q", val)
					}
				case row == sz.visibleAt[0] && col == sz.visibleAt[1]:
					sawVisible = true
					if !strings.HasPrefix(val, "alice") {
						t.Errorf("visible field value should pass through unmodified, got %q", val)
					}
				}
			}
			if !sawHidden {
				t.Error("hidden field not found in fields output")
			}
			if !sawVisible {
				t.Error("visible field not found in fields output")
			}
		})
	}
}

// sensitiveScreen is a screen with a PAN, an SSN and an IBAN in the screen
// text, in visible field values, and in a field label.
func sensitiveScreen() *host.Screen {
	s := &host.Screen{
		Width:       80,
		Height:      2,
		IsFormatted: true,
		Buffer:      make([][]rune, 2),
	}
	for i := range s.Buffer {
		s.Buffer[i] = []rune(strings.Repeat(" ", s.Width))
	}
	label := "CARD 4111111111111111 SSN 123-45-6789"
	copy(s.Buffer[0], []rune(label))
	copy(s.Buffer[0][len(label)+2:], []rune("SMITH"))
	copy(s.Buffer[1], []rune("IBAN GB82WEST12345698765432"))
	s.Fields = append(s.Fields, host.NewField(s, host.AttrProtected, 0, 0, len(label)-1, 0, 0, 0))
	s.Fields = append(s.Fields, host.NewField(s, 0x00, len(label)+2, 0, 79, 0, 0, 0))
	s.Fields = append(s.Fields, host.NewField(s, 0x00, 0, 1, 79, 1, 0, 0))
	return s
}

// TestEveryAIOutputPathMasksSensitiveValues covers all four places a screen
// reaches a model or an external client. A detector that only some of them
// call is a leak down the others.
func TestEveryAIOutputPathMasksSensitiveValues(t *testing.T) {
	realValues := []string{"4111111111111111", "123-45-6789", "GB82WEST12345698765432"}
	placeholders := []string{"[PAN_1]", "[SSN_1]", "[IBAN_1]"}
	tokens := sensitive.NewTokenizer()

	check := func(t *testing.T, name, text string) {
		t.Helper()
		for _, value := range realValues {
			if strings.Contains(text, value) {
				t.Errorf("%s leaked %q: %s", name, value, text)
			}
		}
		for _, placeholder := range placeholders {
			if !strings.Contains(text, placeholder) {
				t.Errorf("%s is missing %q: %s", name, placeholder, text)
			}
		}
	}

	for _, render := range []struct {
		name string
		fn   func(*host.Screen, *sensitive.Tokenizer) gin.H
	}{
		{"screenToJSON", screenToJSON},
		{"screenToPublicJSON", screenToPublicJSON},
	} {
		t.Run(render.name, func(t *testing.T) {
			body, err := json.Marshal(render.fn(sensitiveScreen(), tokens))
			if err != nil {
				t.Fatal(err)
			}
			check(t, render.name, string(body))
		})
	}

	t.Run("writeScreenContext", func(t *testing.T) {
		var b strings.Builder
		writeScreenContext(&b, sensitiveScreen(), tokens)
		check(t, "writeScreenContext", b.String())
	})

	t.Run("fieldWriteJSON", func(t *testing.T) {
		value := strings.Join(realValues, " ")
		body, err := json.Marshal(fieldWriteJSON(
			&host.FieldWrite{Value: value, Length: len(value)}, tokens))
		if err != nil {
			t.Fatal(err)
		}
		check(t, "fieldWriteJSON", string(body))
	})
}

// TestFieldLabelMasksBeforeTruncation guards the ordering in fieldLabels: a
// caption longer than the label limit used to be shortened before masking, so
// a cut through a PAN left a sub-threshold digit run that the detector no
// longer recognised and the label published.
func TestFieldLabelMasksBeforeTruncation(t *testing.T) {
	const pan = "4111111111111111"
	label := pan + " " + strings.Repeat("X", 35)
	s := &host.Screen{
		Width:       80,
		Height:      1,
		IsFormatted: true,
		Buffer:      make([][]rune, 1),
	}
	s.Buffer[0] = []rune(strings.Repeat(" ", s.Width))
	copy(s.Buffer[0], []rune(label))
	copy(s.Buffer[0][len(label)+1:], []rune("SMITH"))
	s.Fields = append(s.Fields, host.NewField(s, host.AttrProtected, 0, 0, len(label)-1, 0, 0, 0))
	s.Fields = append(s.Fields, host.NewField(s, 0x00, len(label)+1, 0, 79, 0, 0, 0))

	body, err := json.Marshal(screenToJSON(s, sensitive.NewTokenizer()))
	if err != nil {
		t.Fatal(err)
	}
	out := string(body)
	for _, fragment := range []string{pan[:4], pan[4:]} {
		if strings.Contains(out, fragment) {
			t.Errorf("truncated label leaked %q: %s", fragment, out)
		}
	}
	if !strings.Contains(out, "[PAN_1]") {
		t.Errorf("label is missing the PAN placeholder: %s", out)
	}
}
