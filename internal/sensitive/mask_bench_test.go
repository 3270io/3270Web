// SPDX-License-Identifier: AGPL-3.0-or-later

package sensitive

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// benchScreen is a typical 80x24 menu screen: dates, times, panel ids and
// option numbers, but nothing sensitive, which is what Mask sees on almost
// every call.
func benchScreen() string {
	rows := []string{
		"  CUSTMENU              CUSTOMER SERVICES MAIN MENU           12/04/26 10:31:07",
		"  TERMINAL: T0042         USER: OPER01                       SYSTEM: CICSPRD1",
		"",
		"   1  Customer enquiry               7  Statement reprint",
		"   2  Account maintenance            8  Standing orders",
		"   3  Payments and transfers         9  Direct debits",
		"   4  Card services                 10  Correspondence",
		"   5  Loans and mortgages           11  Audit trail",
		"   6  Branch reports                12  Sign off",
		"",
		"  Selection ===> __",
		"",
		"  PF1=Help  PF3=Exit  PF7=Back  PF8=Forward  PF12=Cancel",
		"  DFHCE3549 Sign-on is complete (Language ENU).",
	}
	for len(rows) < 24 {
		rows = append(rows, "")
	}
	for i, r := range rows {
		rows[i] = r + strings.Repeat(" ", 80-len(r))
	}
	return strings.Join(rows, "\n")
}

func BenchmarkMaskScreenWithoutSensitiveValues(b *testing.B) {
	tok := NewTokenizer()
	text := benchScreen()
	b.ReportAllocs()
	for b.Loop() {
		tok.Mask(text)
	}
}

func BenchmarkMaskFieldValues(b *testing.B) {
	tok := NewTokenizer()
	values := []string{"Selection ===>", "OPER01  ", "CUSTOMER SERVICES MAIN MENU", "12/04/26", "PF3=Exit", "T0042", "        "}
	b.ReportAllocs()
	for b.Loop() {
		for _, v := range values {
			tok.Mask(v)
		}
	}
}

// The shape checks only decide whether a regexp runs at all, so one that
// says no while its regexp would match leaves a value in clear. This drives
// both with random text built from the characters the patterns care about.
func TestShapeChecksNeverHideARegexpMatch(t *testing.T) {
	const alphabet = "01234567-AZ x"
	rng := rand.New(rand.NewPCG(1, 2))
	buf := make([]byte, 40)
	for n := 0; n < 200000; n++ {
		size := rng.IntN(len(buf)) + 1
		for i := range size {
			buf[i] = alphabet[rng.IntN(len(alphabet))]
		}
		text := string(buf[:size])
		if ssnPattern.MatchString(text) && !hasSSNShape(text) {
			t.Fatalf("hasSSNShape(%q) = false, but ssnPattern matches", text)
		}
		if ibanPattern.MatchString(text) && !hasIBANShape(text) {
			t.Fatalf("hasIBANShape(%q) = false, but ibanPattern matches", text)
		}
	}
	for _, text := range []string{"123-45-6789", "x123-45-67890", "GB82WEST12345698765432", "(GB82WEST123456)"} {
		if !hasSSNShape(text) && ssnPattern.MatchString(text) || !hasIBANShape(text) && ibanPattern.MatchString(text) {
			t.Fatalf("shape check missed %q", text)
		}
	}
	if hasIBANShape(benchScreen()) || hasSSNShape(benchScreen()) {
		t.Fatal("the benchmark screen should skip both regexps")
	}
}
