// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sensitive replaces card numbers, SSNs and IBANs with stable
// placeholders, and puts the real values back when a placeholder is written
// into a field.
//
// The map lives in memory for the life of one 3270 session, is bounded, and is
// never logged or persisted. A placeholder is stable within that session, so a
// model can still tell whether two masked values are the same value.
package sensitive

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// TokenLimit bounds how many placeholder-to-value pairs a session remembers.
// Past it the oldest mapping is forgotten; the value gets a new placeholder if
// it is seen again.
const TokenLimit = 512

var (
	ssnPattern   = regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}`)
	ibanPattern  = regexp.MustCompile(`\b[A-Z]{2}\d{2}[A-Z0-9]{11,30}\b`)
	tokenPattern = regexp.MustCompile(`\[(PAN|SSN|IBAN)_\d+\]`)
)

type tokenEntry struct {
	kind, value string
}

// Tokenizer holds the placeholder map for one session.
type Tokenizer struct {
	mu      sync.Mutex
	next    map[string]int
	byValue map[string]string
	byToken map[string]tokenEntry
	order   []string
}

// NewTokenizer returns an empty tokenizer.
func NewTokenizer() *Tokenizer {
	return &Tokenizer{
		next:    map[string]int{},
		byValue: map[string]string{},
		byToken: map[string]tokenEntry{},
	}
}

// Mask replaces every detected PAN, SSN and IBAN in text with a placeholder.
// The same value keeps the same placeholder for the tokenizer's lifetime.
func (t *Tokenizer) Mask(text string) string {
	if t == nil || text == "" {
		return text
	}
	spans := findSensitive(text)
	if len(spans) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		if sp.start < last {
			continue
		}
		b.WriteString(text[last:sp.start])
		b.WriteString(t.tokenFor(sp.kind, sp.value))
		last = sp.end
	}
	b.WriteString(text[last:])
	return b.String()
}

// Substitute replaces placeholders in text with the values they stand for. A
// placeholder that this tokenizer did not issue is an error, never literal
// text and never silently dropped.
func (t *Tokenizer) Substitute(text string) (string, error) {
	if !strings.Contains(text, "[") {
		return text, nil
	}
	locs := tokenPattern.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return text, nil
	}
	if t == nil {
		return "", &UnknownTokenError{Token: text[locs[0][0]:locs[0][1]]}
	}
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		token := text[loc[0]:loc[1]]
		t.mu.Lock()
		entry, ok := t.byToken[token]
		t.mu.Unlock()
		if !ok {
			return "", &UnknownTokenError{Token: token}
		}
		b.WriteString(text[last:loc[0]])
		b.WriteString(entry.value)
		last = loc[1]
	}
	b.WriteString(text[last:])
	return b.String(), nil
}

// UnknownTokenError reports a placeholder that was not issued in this session.
type UnknownTokenError struct {
	Token string
}

func (e *UnknownTokenError) Error() string {
	return fmt.Sprintf("unknown sensitive token %s: it was not issued in this session", e.Token)
}

func (t *Tokenizer) tokenFor(kind, value string) string {
	key := kind + "\x00" + value
	t.mu.Lock()
	defer t.mu.Unlock()
	if token, ok := t.byValue[key]; ok {
		return token
	}
	t.next[kind]++
	token := fmt.Sprintf("[%s_%d]", kind, t.next[kind])
	t.byValue[key] = token
	t.byToken[token] = tokenEntry{kind: kind, value: value}
	t.order = append(t.order, token)
	if over := len(t.order) - TokenLimit; over > 0 {
		for _, old := range t.order[:over] {
			entry, ok := t.byToken[old]
			if !ok {
				continue
			}
			delete(t.byToken, old)
			delete(t.byValue, entry.kind+"\x00"+entry.value)
		}
		trimmed := make([]string, TokenLimit)
		copy(trimmed, t.order[over:])
		t.order = trimmed
	}
	return token
}

type sensitiveSpan struct {
	start, end  int
	kind, value string
}

// shortcut: only contiguous digit PANs and uppercase contiguous IBANs are
// detected; widen the patterns if hosts are seen printing spaced or
// lowercase forms.
func findSensitive(text string) []sensitiveSpan {
	var out []sensitiveSpan
	for i := 0; i < len(text); {
		if !isDigit(text[i]) {
			i++
			continue
		}
		j := i
		for j < len(text) && isDigit(text[j]) {
			j++
		}
		if j-i >= 13 && j-i <= 19 && bounded(text, i, j) && luhn(text[i:j]) {
			out = append(out, sensitiveSpan{i, j, "PAN", text[i:j]})
		}
		i = j
	}
	// The two regexps cost ~170us on an 80x24 screen even when nothing
	// matches, and Mask runs on every field of every screen sent out. A
	// byte scan for the shape each one needs rules most text out first; the
	// regexp still decides every match, so what is masked does not change.
	var ssnLocs, ibanLocs [][]int
	if hasSSNShape(text) {
		ssnLocs = ssnPattern.FindAllStringIndex(text, -1)
	}
	if hasIBANShape(text) {
		ibanLocs = ibanPattern.FindAllStringIndex(text, -1)
	}
	for _, loc := range ssnLocs {
		value := text[loc[0]:loc[1]]
		if validSSN(value) {
			// Absorb digits that follow with no separator: an SSN printed
			// against a reference number is one unbroken sensitive run, and
			// stopping at the ninth digit would leave the rest in clear.
			end := loc[1]
			for end < len(text) && isDigit(text[end]) {
				end++
			}
			out = append(out, sensitiveSpan{loc[0], end, "SSN", text[loc[0]:end]})
		}
	}
	for _, loc := range ibanLocs {
		value := text[loc[0]:loc[1]]
		if validIBAN(value) {
			out = append(out, sensitiveSpan{loc[0], loc[1], "IBAN", value})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].start != out[j].start {
			return out[i].start < out[j].start
		}
		return out[i].end > out[j].end
	})
	return mergeSensitiveSpans(out, text)
}

// mergeSensitiveSpans splits overlapping spans so each covers a disjoint
// region. Masking the earlier span would otherwise skip a later span that
// starts inside it and runs on past its end, leaving that tail in clear — for
// example an SSN followed immediately by a PAN. The tail keeps the later
// span's kind and takes the uncovered text as its value, so Substitute still
// rebuilds the original text exactly.
func mergeSensitiveSpans(spans []sensitiveSpan, text string) []sensitiveSpan {
	out := spans[:0]
	last := 0
	for _, sp := range spans {
		if sp.end <= last {
			continue
		}
		if sp.start < last {
			sp.start = last
			sp.value = text[sp.start:sp.end]
		}
		out = append(out, sp)
		last = sp.end
	}
	return out
}

// hasSSNShape reports whether text holds ddd-dd-dddd anywhere, which every
// ssnPattern match does.
func hasSSNShape(text string) bool {
	for i := 0; i+11 <= len(text); i++ {
		s := text[i : i+11]
		if s[3] == '-' && s[6] == '-' && isDigit(s[0]) && isDigit(s[1]) && isDigit(s[2]) &&
			isDigit(s[4]) && isDigit(s[5]) && isDigit(s[7]) && isDigit(s[8]) && isDigit(s[9]) && isDigit(s[10]) {
			return true
		}
	}
	return false
}

// hasIBANShape reports whether text holds two capitals, two digits and at
// least eleven more capitals or digits anywhere, which every ibanPattern
// match does. Requiring the whole run matters: a message id such as
// DFHCE3549 has the two-capitals-two-digits start on many CICS screens.
func hasIBANShape(text string) bool {
	for i := 0; i+15 <= len(text); i++ {
		if !isUpper(text[i]) || !isUpper(text[i+1]) || !isDigit(text[i+2]) || !isDigit(text[i+3]) {
			continue
		}
		j := i + 4
		for j < i+15 && (isUpper(text[j]) || isDigit(text[j])) {
			j++
		}
		if j == i+15 {
			return true
		}
	}
	return false
}

func bounded(text string, start, end int) bool {
	if start > 0 && isAlphaNumeric(text[start-1]) {
		return false
	}
	return end == len(text) || !isAlphaNumeric(text[end])
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isUpper(b byte) bool { return b >= 'A' && b <= 'Z' }

func isAlphaNumeric(b byte) bool {
	return isDigit(b) || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func luhn(digits string) bool {
	sum := 0
	parity := len(digits) % 2
	for i := 0; i < len(digits); i++ {
		d := int(digits[i] - '0')
		if i%2 == parity {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

func validSSN(ssn string) bool {
	if len(ssn) != 11 || ssn[3] != '-' || ssn[6] != '-' {
		return false
	}
	area, group, serial := ssn[:3], ssn[4:6], ssn[7:]
	if area == "000" || area == "666" || area[0] == '9' {
		return false
	}
	return group != "00" && serial != "0000"
}

func validIBAN(iban string) bool {
	if len(iban) < 15 || len(iban) > 34 {
		return false
	}
	rearranged := iban[4:] + iban[:4]
	rem := 0
	for i := 0; i < len(rearranged); i++ {
		c := rearranged[i]
		switch {
		case c >= '0' && c <= '9':
			rem = (rem*10 + int(c-'0')) % 97
		case c >= 'A' && c <= 'Z':
			rem = (rem*100 + int(c-'A') + 10) % 97
		default:
			return false
		}
	}
	return rem == 1
}
