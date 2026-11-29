// SPDX-License-Identifier: AGPL-3.0-or-later

package sensitive

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestMaskDetectsPANSSNAndIBAN(t *testing.T) {
	tok := NewTokenizer()
	text := "card 4111111111111111 ssn 123-45-6789 iban GB82WEST12345698765432"
	got := tok.Mask(text)
	want := "card [PAN_1] ssn [SSN_1] iban [IBAN_1]"
	if got != want {
		t.Fatalf("Mask = %q, want %q", got, want)
	}
}

func TestMaskIsStableForTheSameValue(t *testing.T) {
	tok := NewTokenizer()
	first := tok.Mask("4111111111111111 and 4111111111111111")
	if first != "[PAN_1] and [PAN_1]" {
		t.Fatalf("same value should get the same token, got %q", first)
	}
	second := tok.Mask("4111111111111111")
	if second != "[PAN_1]" {
		t.Fatalf("token changed across calls: %q", second)
	}
	if other := tok.Mask("4111111111111112"); other != "4111111111111112" {
		t.Fatalf("an invalid PAN should not be tokenized, got %q", other)
	}
	if other := tok.Mask("4000000000000002"); other != "[PAN_2]" {
		t.Fatalf("a new value should get the next token, got %q", other)
	}
}

func TestMaskLeavesInvalidValuesAlone(t *testing.T) {
	tok := NewTokenizer()
	for _, text := range []string{
		"4111111111111112",       // 16 digits, fails Luhn
		"123456789012",           // 12 digits, too short
		"000-12-3456",            // SSN area 000
		"666-12-3456",            // SSN area 666
		"900-12-3456",            // SSN area 9xx
		"123-00-6789",            // SSN group 00
		"123-45-0000",            // SSN serial 0000
		"123456789",              // SSN without separators
		"GB82WEST12345698765431", // IBAN fails mod-97
		"GB82WEST",               // too short to be an IBAN
	} {
		if got := tok.Mask(text); got != text {
			t.Errorf("Mask(%q) = %q, want unchanged", text, got)
		}
	}
}

func TestMaskDoesNotTouchAnExistingPlaceholder(t *testing.T) {
	tok := NewTokenizer()
	tok.Mask("4111111111111111")
	got := tok.Mask("already [PAN_1]")
	if got != "already [PAN_1]" {
		t.Fatalf("placeholder was remasked: %q", got)
	}
}

func TestSubstituteRestoresRealValues(t *testing.T) {
	tok := NewTokenizer()
	const real = "4111111111111111"
	masked := tok.Mask("card " + real)
	got, err := tok.Substitute(masked)
	if err != nil {
		t.Fatal(err)
	}
	if got != "card "+real {
		t.Fatalf("Substitute = %q, want the real value", got)
	}
}

func TestSubstituteRejectsUnknownTokens(t *testing.T) {
	tok := NewTokenizer()
	_, err := tok.Substitute("write [PAN_7]")
	if err == nil {
		t.Fatal("an unissued token should be an error")
	}
	var unknown *UnknownTokenError
	if !errors.As(err, &unknown) || unknown.Token != "[PAN_7]" {
		t.Fatalf("error = %v, want UnknownTokenError for [PAN_7]", err)
	}
	if !strings.Contains(err.Error(), "[PAN_7]") {
		t.Errorf("the error should name the token: %v", err)
	}
}

func TestTokenizerForgetsTheOldestValuePastTheLimit(t *testing.T) {
	tok := NewTokenizer()
	for i := 0; i < TokenLimit+1; i++ {
		// Areas 100..612 are all valid and unique; group and serial are fixed.
		tok.Mask(fmt.Sprintf("%03d-45-6789", 100+i))
	}
	if _, err := tok.Substitute("[SSN_1]"); err == nil {
		t.Fatal("the oldest mapping should have been evicted")
	}
	if _, err := tok.Substitute(fmt.Sprintf("[SSN_%d]", TokenLimit+1)); err != nil {
		t.Fatalf("the newest mapping should still be present: %v", err)
	}
}

// A sensitive run next to another one must not leave digits between them in
// clear. Before merging, an SSN glued to a longer digit run was never seen at
// all (its trailing word boundary failed), and a PAN starting inside an SSN
// was skipped by the masker, which leaked the tail.
func TestMaskHidesOverlappingSensitiveRuns(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"ssn glued to a digit tail", "123-45-6789123456789012", "[SSN_1]"},
		{"ssn overlaps a luhn-valid pan", "123-45-6789123456789019", "[SSN_1]"},
		{"ssn followed by a letter", "123-45-6789ABC", "[SSN_1]ABC"},
		{"separated ssn and pan", "123-45-6789 4111111111111111", "[SSN_1] [PAN_1]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok := NewTokenizer()
			got := tok.Mask(tc.in)
			if got != tc.want {
				t.Fatalf("Mask(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if strings.ContainsAny(tokenPattern.ReplaceAllString(got, ""), "0123456789") {
				t.Errorf("Mask(%q) left digits in clear: %q", tc.in, got)
			}
		})
	}
}

func TestMergeSensitiveSpansCoversEveryOverlap(t *testing.T) {
	text := "123-45-6789123456789019"
	cases := []struct {
		name string
		in   []sensitiveSpan
		want []sensitiveSpan
	}{
		{
			name: "later span straddles the first",
			in: []sensitiveSpan{
				{0, 11, "SSN", "123-45-6789"},
				{7, 23, "PAN", "6789123456789019"},
			},
			want: []sensitiveSpan{
				{0, 11, "SSN", "123-45-6789"},
				{11, 23, "PAN", "123456789019"},
			},
		},
		{
			name: "later span is swallowed",
			in: []sensitiveSpan{
				{0, 23, "SSN", text},
				{7, 23, "PAN", "6789123456789019"},
			},
			want: []sensitiveSpan{{0, 23, "SSN", text}},
		},
		{
			name: "disjoint spans are unchanged",
			in: []sensitiveSpan{
				{0, 11, "SSN", "123-45-6789"},
				{12, 28, "PAN", "4111111111111111"},
			},
			want: []sensitiveSpan{
				{0, 11, "SSN", "123-45-6789"},
				{12, 28, "PAN", "4111111111111111"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mergeSensitiveSpans(tc.in, text)
			if len(got) != len(tc.want) {
				t.Fatalf("merged %d spans, want %d: %v", len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("span %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}
