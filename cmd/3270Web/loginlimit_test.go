// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"strings"
	"testing"
	"time"
)

func newTestLimiter() (*loginLimiter, *time.Time) {
	l := newLoginLimiter()
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return clock }
	return l, &clock
}

func TestLimiterAllowsUpToTheFreeAllowance(t *testing.T) {
	l, _ := newTestLimiter()
	keys := loginLimitKeys("alice", "10.0.0.1")

	for i := 0; i < loginFreeAttempts; i++ {
		if ok, _ := l.Allow(keys...); !ok {
			t.Fatalf("locked out after %d failures, before the allowance was used", i)
		}
		l.RecordFailure(keys...)
	}

	ok, retry := l.Allow(keys...)
	if ok {
		t.Fatal("no lockout after the free allowance was exhausted")
	}
	if retry <= 0 {
		t.Errorf("retry-after = %v, want positive", retry)
	}
}

func TestLimiterBacksOffAndCaps(t *testing.T) {
	l, clock := newTestLimiter()
	keys := loginLimitKeys("alice", "10.0.0.1")

	var previous time.Duration
	for i := 0; i < loginFreeAttempts+12; i++ {
		l.RecordFailure(keys...)
		_, retry := l.Allow(keys...)
		if retry > loginMaxLockout {
			t.Fatalf("lockout %v exceeds the cap %v", retry, loginMaxLockout)
		}
		if retry > 0 && previous > 0 && retry < previous {
			t.Errorf("lockout shrank from %v to %v", previous, retry)
		}
		if retry > 0 {
			previous = retry
		}
	}
	if previous != loginMaxLockout {
		t.Errorf("lockout settled at %v, want the cap %v", previous, loginMaxLockout)
	}

	// Waiting out the lockout lets an attempt through again.
	*clock = clock.Add(loginMaxLockout + time.Second)
	if ok, _ := l.Allow(keys...); !ok {
		t.Error("still locked out after the lockout elapsed")
	}
}

func TestLimiterResetClearsCounters(t *testing.T) {
	l, _ := newTestLimiter()
	keys := loginLimitKeys("alice", "10.0.0.1")

	for i := 0; i < loginFreeAttempts+2; i++ {
		l.RecordFailure(keys...)
	}
	if ok, _ := l.Allow(keys...); ok {
		t.Fatal("expected a lockout")
	}

	l.Reset(keys...)
	if ok, _ := l.Allow(keys...); !ok {
		t.Error("Reset did not clear the lockout")
	}
}

// A username is throttled per address: failing on someone else's account
// must not lock them out everywhere. The address is still throttled as a
// whole, whichever usernames it tries.
func TestLimiterKeysAreIndependent(t *testing.T) {
	l, _ := newTestLimiter()

	// Exhaust alice's allowance from one address.
	for i := 0; i < loginFreeAttempts+2; i++ {
		l.RecordFailure(loginLimitKeys("alice", "10.0.0.1")...)
	}

	// The account can still be signed in to from another address.
	if ok, _ := l.Allow(loginLimitKeys("alice", "10.0.0.99")...); !ok {
		t.Error("failures from one address locked the account out everywhere")
	}
	// A different account from a clean address is unaffected.
	if ok, _ := l.Allow(loginLimitKeys("bob", "10.0.0.99")...); !ok {
		t.Error("an unrelated account was caught by another's lockout")
	}
	// The offending address is refused for every username.
	if ok, _ := l.Allow(loginLimitKeys("bob", "10.0.0.1")...); ok {
		t.Error("the offending address was not throttled for other usernames")
	}
}

// Case variation must not multiply the allowance.
func TestLimiterFoldsUsernameCase(t *testing.T) {
	l, _ := newTestLimiter()
	for i := 0; i < loginFreeAttempts+2; i++ {
		l.RecordFailure(loginLimitKeys("alice", "")...)
	}
	if ok, _ := l.Allow(loginLimitKeys("ALICE", "")...); ok {
		t.Error("changing the case of the username bypassed the lockout")
	}
}

// Parallel guesses must each be counted before the slow password check, or
// all of them pass the limiter before the first failure is recorded.
func TestLimiterAttemptCountsBeforeTheCheck(t *testing.T) {
	l, _ := newTestLimiter()
	keys := loginLimitKeys("alice", "10.0.0.1")
	allowed := 0
	for i := 0; i < loginFreeAttempts+5; i++ {
		if ok, _ := l.Attempt(keys...); ok {
			allowed++
		}
	}
	if allowed != loginFreeAttempts {
		t.Errorf("%d attempts in flight were allowed, want %d", allowed, loginFreeAttempts)
	}
}

// A missing username or address must not fall into a shared bucket: without
// this, two unrelated callers whose IP resolution failed would share a
// lockout, and one attacker spamming failed logins with no username could lock
// every other such caller out of the sign-in form.
func TestLoginLimitKeysDropEmptyHalves(t *testing.T) {
	cases := map[string]struct {
		username, ip string
		want         []string
	}{
		"both":        {"alice", "10.0.0.1", []string{"user:alice@10.0.0.1", "ip:10.0.0.1"}},
		"no username": {"", "10.0.0.1", []string{"ip:10.0.0.1"}},
		"no ip":       {"alice", "  ", []string{"user:alice"}},
		"neither":     {"", "", nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := loginLimitKeys(tc.username, tc.ip)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d keys (%v), want %d (%v)", len(got), got, len(tc.want), tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("got[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestLimiterIgnoresEmptyKeys(t *testing.T) {
	l, _ := newTestLimiter()
	if ok, _ := l.Allow("", ""); !ok {
		t.Error("empty keys produced a lockout")
	}
	l.RecordFailure("", "")
	if len(l.buckets) != 0 {
		t.Errorf("empty keys created %d buckets", len(l.buckets))
	}
}

// Buckets for quiet keys must be dropped, or the map grows with every address
// that ever mistyped a password.
func TestLimiterPrunesIdleBuckets(t *testing.T) {
	l, clock := newTestLimiter()
	l.RecordFailure(loginLimitKeys("alice", "10.0.0.1")...)
	if len(l.buckets) == 0 {
		t.Fatal("no buckets recorded")
	}

	*clock = clock.Add(loginAttemptTTL + time.Minute)
	l.RecordFailure(loginLimitKeys("bob", "10.0.0.2")...)

	for key := range l.buckets {
		if strings.Contains(key, "alice") || key == "ip:10.0.0.1" {
			t.Errorf("stale bucket %q survived pruning", key)
		}
	}
}

func TestLowerASCII(t *testing.T) {
	cases := map[string]string{
		"Alice": "alice", "ALICE": "alice", "alice": "alice",
		"": "", "A1-b_C": "a1-b_c",
		// Non-ASCII is left alone rather than mangled; it cannot reach a
		// username anyway, since ValidateUsername rejects it.
		"café": "café",
	}
	for in, want := range cases {
		if got := lowerASCII(in); got != want {
			t.Errorf("lowerASCII(%q) = %q, want %q", in, got, want)
		}
	}
}
