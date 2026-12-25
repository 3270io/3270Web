// SPDX-License-Identifier: AGPL-3.0-or-later

// Package audit records who did what, separately from the debug log.
//
// The debug log is for diagnosing the server: it is verbose, it is written by
// whatever code happens to be running, and its format changes whenever a
// message reads badly. Neither property suits the question an audit answers —
// "who opened a session against that host, and when" — which has to survive
// being asked months later, by somebody who was not there.
//
// So this is a separate file, append-only, one JSON object per line, holding
// only security-relevant events. It is deliberately small: a handful of event
// names, a principal, an address, and a few named details. Recording
// everything would make it another debug log, and the reason to keep the two
// apart is precisely that one of them can be read.
package audit

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Event names what happened. They are constants rather than free text so that
// searching for every login failure is a match on one string, not a guess at
// how each call site phrased it.
type Event string

const (
	EventLoginSucceeded Event = "login.succeeded"
	EventLoginFailed    Event = "login.failed"
	EventLoginLockedOut Event = "login.locked_out"
	EventLogout         Event = "logout"

	EventPasswordChanged Event = "account.password_changed"
	EventAccountCreated  Event = "account.created"
	EventAccountUpdated  Event = "account.updated"
	EventAccountDeleted  Event = "account.deleted"
	EventFirstAdmin      Event = "account.first_admin_created"

	EventTokenIssued  Event = "token.issued"
	EventTokenRevoked Event = "token.revoked"
	EventTokenRefused Event = "token.refused"

	// A role granted to or removed from a group changes what every member may
	// do, so it is recorded with the same weight as changing an account.
	EventGroupRoleSet Event = "group.role_changed"

	// Maintaining a group is maintaining who reaches which mainframe: its
	// membership decides that, and so does the host list assigned to it. Each
	// change is recorded with the group as its target.
	EventGroupCreated Event = "group.created"
	EventGroupUpdated Event = "group.updated"
	EventGroupDeleted Event = "group.deleted"

	// The published host list: what the session-selection screen offers, and
	// to whom. Private profiles are not recorded — they are one person's own.
	EventProfilePublished Event = "profile.published"
	EventProfileRemoved   Event = "profile.removed"

	// A library moves a deployment's tasks and host presets in one document.
	// Both directions are recorded: the export because it is the moment a copy
	// of the host list leaves the instance, and the import because it is a bulk
	// change to what operators are offered that no per-preset line would show
	// as one act.
	EventLibraryExported Event = "library.exported"
	EventLibraryImported Event = "library.imported"

	// Opening is recorded; routine closing is not. Sessions end in four ways —
	// the person closes one, the idle reaper takes it, the server restarts, an
	// administrator disconnects it — and only the first and last have anybody
	// to attribute them to. A trail with close lines for some of them would
	// read as though the others were still open, so EventSessionClosed is
	// written only for the administrative disconnect, where who did it to
	// whose session is exactly what the trail is for.
	EventSessionOpened Event = "session.opened"
	EventSessionDenied Event = "session.denied"
	EventSessionClosed Event = "session.closed"

	// A printer session binds a second LU on the host in the account's name
	// and writes what the host sends to it into a file on this server. Both
	// halves are worth a line: which LU was taken, and by whom.
	EventPrinterStarted Event = "printer.started"
	EventPrinterStopped Event = "printer.stopped"

	EventFileTransfer  Event = "file.transfer"
	EventSettingsSaved Event = "settings.saved"
	EventAppRestarted  Event = "app.restarted"
	EventLogAccessSet  Event = "logs.access_changed"
)

// Outcome says whether the thing being recorded happened.
//
// A refusal is as much a record as a success — more so, since a run of them is
// what somebody reading this is usually looking for.
type Outcome string

const (
	Success Outcome = "success"
	Failure Outcome = "failure"
	Denied  Outcome = "denied"
)

// Actor is who did it, flattened into the entry rather than referenced by ID.
//
// The username is copied in even though the ID identifies the account: an
// audit read months later must not depend on the account still existing, and
// "deleted account 7f3c" is not an answer to "who did this".
type Actor struct {
	UserID   string `json:"userId,omitempty"`
	Username string `json:"username,omitempty"`
	// Role and Kind record the rights used and the door came in by — a token
	// and a browser are different things to see in a trail.
	Role string `json:"role,omitempty"`
	Kind string `json:"kind,omitempty"`
}

// Entry is one line of the log.
type Entry struct {
	Time     time.Time `json:"time"`
	Event    Event     `json:"event"`
	Outcome  Outcome   `json:"outcome"`
	Actor    Actor     `json:"actor"`
	ClientIP string    `json:"clientIp,omitempty"`
	// Target is what was acted on: a hostname, an account name, a token ID.
	Target string `json:"target,omitempty"`
	// Detail carries a few extra named values. Deliberately not a dumping
	// ground — see Log for what must never go in it.
	Detail map[string]string `json:"detail,omitempty"`
}

// Recorder appends entries to a file.
//
// A nil *Recorder is usable and does nothing, so a call site never has to
// check whether auditing is configured before recording something. Making the
// caller check would mean every one of them is a place the check can be
// forgotten, and a missing audit line is invisible.
type Recorder struct {
	mu      sync.Mutex
	path    string
	maxSize int64
	now     func() time.Time
}

// DefaultMaxSize is when the file is rolled over. One previous generation is
// kept; beyond that, a host that needs long retention needs somewhere to ship
// the lines to, not a bigger file on the same disk.
const DefaultMaxSize = 8 << 20 // 8 MiB

// NewRecorder opens (lazily) the audit log at path.
func NewRecorder(path string) *Recorder {
	return &Recorder{path: path, maxSize: DefaultMaxSize, now: time.Now}
}

// Path reports where entries are written.
func (r *Recorder) Path() string {
	if r == nil {
		return ""
	}
	return r.path
}

// Log records an entry.
//
// Never pass a password, a token, a screen's contents or a field's value.
// The point of the file is that an administrator can read it, which means
// anything written here is disclosed to every administrator, for as long as
// the file exists. What belongs here is who, what, where and whether it
// worked.
//
// Failure to write is logged and swallowed. An audit that can refuse a login
// because a disk filled up is a denial-of-service dressed as a safeguard, and
// the alternative — carrying on unrecorded, loudly — is the lesser harm.
func (r *Recorder) Log(entry Entry) {
	if r == nil {
		return
	}
	if entry.Time.IsZero() {
		entry.Time = r.now()
	}
	if entry.Outcome == "" {
		entry.Outcome = Success
	}

	// Cap the attacker-controllable fields. A request path, a hostname or a
	// rejected username can be chosen by whoever makes the request, and the log
	// keeps only a bounded amount on disk. Without a cap, a few requests with a
	// megabyte-long path roll the file over and evict earlier entries — a cheap
	// way to erase evidence of a prior action.
	entry.Target = clampAuditField(entry.Target)
	entry.Actor.Username = clampAuditField(entry.Actor.Username)
	entry.Actor.UserID = clampAuditField(entry.Actor.UserID)
	if len(entry.Detail) > 0 {
		clamped := make(map[string]string, len(entry.Detail))
		for k, v := range entry.Detail {
			clamped[clampAuditField(k)] = clampAuditField(v)
		}
		entry.Detail = clamped
	}

	line, err := json.Marshal(entry)
	if err != nil {
		log.Printf("audit: could not encode %s: %v", entry.Event, err)
		return
	}
	line = append(line, '\n')

	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.append(line); err != nil {
		log.Printf("audit: could not record %s: %v", entry.Event, err)
	}
}

// maxAuditFieldLen caps each attacker-controllable field in an entry. Long
// enough for any legitimate hostname, path or name; short enough that no single
// entry can roll the log.
const maxAuditFieldLen = 256

// clampAuditField trims a field to maxAuditFieldLen on a rune boundary, marking
// that it was cut.
func clampAuditField(s string) string {
	if len(s) <= maxAuditFieldLen {
		return s
	}
	end := maxAuditFieldLen
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "…(truncated)"
}

func (r *Recorder) append(line []byte) error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return fmt.Errorf("create audit dir: %w", err)
	}
	r.rollIfLarge(int64(len(line)))

	// Append-only and owner-only. O_APPEND rather than seek-and-write so
	// concurrent writers — this process and, say, the token CLI run in a
	// container shell — interleave whole lines instead of overwriting each
	// other.
	f, err := os.OpenFile(r.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(line)
	return err
}

// rollIfLarge renames the current file aside once it passes the size limit.
func (r *Recorder) rollIfLarge(incoming int64) {
	if r.maxSize <= 0 {
		return
	}
	info, err := os.Stat(r.path)
	if err != nil || info.Size()+incoming <= r.maxSize {
		return
	}
	previous := r.path + ".1"
	_ = os.Remove(previous)
	if err := os.Rename(r.path, previous); err != nil {
		log.Printf("audit: could not roll over %s: %v", r.path, err)
	}
}

// Read returns the most recent entries, newest first.
//
// Both generations are considered, so rolling over does not make the last
// few minutes vanish from a view that asked for the last hundred lines.
// Unparseable lines are skipped rather than failing the read: a truncated
// final line from a killed process must not hide everything before it.
func (r *Recorder) Read(limit int) ([]Entry, error) {
	if r == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var entries []Entry
	// Oldest generation first, so the combined slice is in file order before
	// it is reversed.
	for _, path := range []string{r.path + ".1", r.path} {
		found, err := readEntries(path)
		if err != nil {
			return nil, err
		}
		entries = append(entries, found...)
	}

	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Time.After(entries[j].Time)
	})
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}

func readEntries(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read audit log: %w", err)
	}
	var out []Entry
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}

// Dump streams the whole log, oldest first, for an administrator
// downloading it. Both generations, so a download is the same set of lines a
// read would have seen.
func (r *Recorder) Dump(w io.Writer) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, path := range []string{r.path + ".1", r.path} {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return nil
}
