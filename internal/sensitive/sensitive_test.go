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
