// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/jnnngs/3270Web/internal/config"
	"github.com/jnnngs/3270Web/internal/host"
	"github.com/jnnngs/3270Web/internal/session"
)

func TestStopWorkflowPlaybackUpdatesState(t *testing.T) {
	sess := &session.Session{Playback: &session.WorkflowPlayback{Active: true, Paused: true}}

	stopWorkflowPlayback(sess)

	var stopRequested bool
	var events []session.WorkflowEvent
	withSessionLock(sess, func() {
		if sess.Playback != nil {
			stopRequested = sess.Playback.StopRequested
		}
		events = append([]session.WorkflowEvent(nil), sess.PlaybackEvents...)
	})

	if !stopRequested {
		t.Fatalf("expected StopRequested to be true")
	}
	if len(events) == 0 {
		t.Fatalf("expected playback events to include stop message")
	}
	if got := events[len(events)-1].Message; got != "Stop requested" {
		t.Fatalf("expected stop event message, got %q", got)
	}
}

func TestPlayWorkflow_SkipsUnsupportedStepsAndContinues(t *testing.T) {
	mockHost, err := host.NewMockHost("")
	if err != nil {
		t.Fatalf("NewMockHost failed: %v", err)
	}
	mockHost.Connected = true
	sess := &session.Session{Host: mockHost}
	app := &App{}

	workflow := &WorkflowConfig{
		Steps: []session.WorkflowStep{
			{Type: "AsciiScreenGrab"},
			{Type: "PressEnter"},
		},
	}

	app.playWorkflow(sess, workflow)

	withSessionLock(sess, func() {
		if sess.Playback != nil && sess.Playback.Active {
			t.Fatalf("playback should be inactive after completion")
		}
	})

	if len(mockHost.Commands) == 0 {
		t.Fatalf("expected playback to continue to supported step")
	}
	foundEnter := false
	for _, cmd := range mockHost.Commands {
		if cmd == "key:Enter" {
			foundEnter = true
			break
		}
	}
	if !foundEnter {
		t.Fatalf("expected PressEnter to execute after unsupported step, commands=%v", mockHost.Commands)
	}

	var sawSkip, sawCompleted bool
	withSessionLock(sess, func() {
		for _, ev := range sess.PlaybackEvents {
			msg := ev.Message
			if strings.Contains(msg, "skipped unsupported step") && strings.Contains(msg, "AsciiScreenGrab") {
				sawSkip = true
			}
			if msg == "Playback completed" {
				sawCompleted = true
			}
		}
	})
	if !sawSkip {
		t.Fatalf("expected skip event for unsupported step")
	}
	if !sawCompleted {
		t.Fatalf("expected playback completion event")
	}
}

func TestApplyWorkflowStep_CheckValue(t *testing.T) {
	mockHost, err := host.NewMockHost("")
	if err != nil {
		t.Fatalf("NewMockHost failed: %v", err)
	}
	mockHost.Connected = true
	if err := mockHost.WriteStringAt(0, 28, "3270 Example Application"); err != nil {
		t.Fatalf("WriteStringAt failed: %v", err)
	}
	sess := &session.Session{Host: mockHost}
	app := &App{}

	step := session.WorkflowStep{
		Type: "CheckValue",
		Coordinates: &session.WorkflowCoordinates{
			Row:    1,
			Column: 29,
			Length: 24,
		},
		Text: "3270 Example Application",
	}
	if err := app.applyWorkflowStep(sess, step); err != nil {
		t.Fatalf("applyWorkflowStep(CheckValue) failed: %v", err)
	}
}

func TestApplyWorkflowStep_CheckValueMismatch(t *testing.T) {
	mockHost, err := host.NewMockHost("")
	if err != nil {
		t.Fatalf("NewMockHost failed: %v", err)
	}
	mockHost.Connected = true
	if err := mockHost.WriteStringAt(0, 28, "3270 Example Application"); err != nil {
		t.Fatalf("WriteStringAt failed: %v", err)
	}
	sess := &session.Session{Host: mockHost}
	app := &App{}

	step := session.WorkflowStep{
		Type: "CheckValue",
		Coordinates: &session.WorkflowCoordinates{
			Row:    1,
			Column: 29,
			Length: 24,
		},
		Text: "Wrong Header Value Here!!!",
	}
	err = app.applyWorkflowStep(sess, step)
	if err == nil {
		t.Fatalf("expected mismatch error for CheckValue")
	}
	if !strings.Contains(err.Error(), "check value mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPlayWorkflow_ContinuesAfterFailedStep(t *testing.T) {
	mockHost, err := host.NewMockHost("")
	if err != nil {
		t.Fatalf("NewMockHost failed: %v", err)
	}
	mockHost.Connected = true
	// Write known text so the last CheckValue passes.
	if err := mockHost.WriteStringAt(0, 0, "SCREEN"); err != nil {
		t.Fatalf("WriteStringAt failed: %v", err)
	}
	sess := &session.Session{Host: mockHost}
	app := &App{}

	workflow := &WorkflowConfig{
		Steps: []session.WorkflowStep{
			// This CheckValue will fail (wrong text).
			{
				Type:        "CheckValue",
				Coordinates: &session.WorkflowCoordinates{Row: 1, Column: 1, Length: 6},
				Text:        "NOSUCH",
			},
			// This step should still execute after the failed check.
			{Type: "PressEnter"},
		},
	}

	app.playWorkflow(sess, workflow)

	withSessionLock(sess, func() {
		if sess.Playback != nil && sess.Playback.Active {
			t.Fatalf("playback should be inactive after completion")
		}
	})

	foundEnter := false
	for _, cmd := range mockHost.Commands {
		if cmd == "key:Enter" {
			foundEnter = true
			break
		}
	}
	if !foundEnter {
		t.Fatalf("expected PressEnter to execute after failed CheckValue, commands=%v", mockHost.Commands)
	}

	var sawSkip, sawCompleted bool
	withSessionLock(sess, func() {
		for _, ev := range sess.PlaybackEvents {
			msg := ev.Message
			if strings.Contains(msg, "skipped failed step") && strings.Contains(msg, "CheckValue") {
				sawSkip = true
			}
			if msg == "Playback completed" {
				sawCompleted = true
			}
		}
	})
	if !sawSkip {
		t.Fatalf("expected skip event for failed CheckValue step")
	}
	if !sawCompleted {
		t.Fatalf("expected playback completion event")
	}
}

// A recorded empty fill is a field somebody cleared. Replaying it used to type
// nothing, which left the host's own value in the field to be submitted.
func TestPlaybackOfAnEmptyFillClearsTheField(t *testing.T) {
	mockHost, err := host.NewMockHost("")
	if err != nil {
		t.Fatalf("NewMockHost: %v", err)
	}
	screen := mockHost.GetScreen()
	screen.Width, screen.Height, screen.IsFormatted = 80, 24, true
	input := &host.Field{Screen: screen, StartX: 10, StartY: 2, EndX: 17, EndY: 2, Value: "DEFAULT"}
	label := &host.Field{Screen: screen, StartX: 0, StartY: 2, EndX: 8, EndY: 2, FieldCode: host.AttrProtected, Value: "Region"}
	screen.Fields = []*host.Field{label, input}

	sess := &session.Session{Host: mockHost, Playback: &session.WorkflowPlayback{Active: true}}
	app := &App{}
	clear := session.WorkflowStep{Type: "FillString", Coordinates: &session.WorkflowCoordinates{Row: 3, Column: 11}}
	if err := app.applyWorkflowFill(sess, clear); err != nil {
		t.Fatalf("applyWorkflowFill: %v", err)
	}
	if got := strings.TrimSpace(input.GetValue()); got != "" {
		t.Errorf("the field still holds %q after an empty fill", got)
	}

	// On a protected position it stays what it was: nothing typed, no error.
	onLabel := session.WorkflowStep{Type: "FillString", Coordinates: &session.WorkflowCoordinates{Row: 3, Column: 2}}
	if err := app.applyWorkflowFill(sess, onLabel); err != nil {
		t.Errorf("an empty fill on a protected position should be a no-op, got %v", err)
	}
	if got := strings.TrimSpace(label.GetValue()); got != "Region" {
		t.Errorf("the protected field was changed to %q", got)
	}
}

// stallingStopHost holds its first Stop until released, which parks a Play
// request inside the host swap — the window a second Play used to slip into.
type stallingStopHost struct {
	*host.MockHost
	stops   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func (h *stallingStopHost) Stop() error {
	if h.stops.Add(1) == 1 {
		close(h.entered)
		<-h.release
	}
	return nil
}

// Two Play requests close together must start one replay, not two: the second
// used to pass the "already playing" check while the first was still swapping
// the host, and then swap it again.
func TestPlayWorkflowHandler_SecondPlayWhileStartingIsRefused(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mh, err := host.NewMockHost("")
	if err != nil {
		t.Fatal(err)
	}
	h := &stallingStopHost{MockHost: mh, entered: make(chan struct{}), release: make(chan struct{})}
	app := &App{
		SessionManager: session.NewManager(),
		Config:         &config.Config{ExecPath: t.TempDir()},
		chaosEngines:   newChaosEngineStore(),
	}
	sess := app.SessionManager.CreateSession(h)
	t.Cleanup(func() { app.cleanupSession(sess) })
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(h.release) }) }
	t.Cleanup(release)
	sess.LoadedWorkflow = &session.LoadedWorkflow{
		Payload: []byte(`{"Host":"sampleapp:petstore","Steps":[{"Type":"Connect"}]}`),
	}
	r := gin.New()
	r.SetHTMLTemplate(template.Must(template.New("error.html").Parse("{{.Error}}")))
	r.POST("/workflow/play", app.PlayWorkflowHandler)
	play := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/workflow/play", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- play() }()
	select {
	case <-h.entered:
	case w := <-first:
		t.Fatalf("the first Play never reached the host swap: %d %s", w.Code, w.Body.String())
	}

	play()
	if n := h.stops.Load(); n != 1 {
		t.Errorf("the second Play went on to swap the host too (%d stops)", n)
	}
	release()
	<-first
}

// A replay logs every step and may run 100,000 of them, so the log keeps only
// the most recent events.
func TestAddPlaybackEvent_KeepsOnlyTheRecentEnd(t *testing.T) {
	s := &session.Session{}
	total := playbackEventLimit + 10
	for i := 0; i < total; i++ {
		addPlaybackEvent(s, strconv.Itoa(i))
	}
	if len(s.PlaybackEvents) != playbackEventLimit {
		t.Fatalf("kept %d events, want %d", len(s.PlaybackEvents), playbackEventLimit)
	}
	if got, want := s.PlaybackEvents[0].Message, strconv.Itoa(total-playbackEventLimit); got != want {
		t.Errorf("oldest kept event = %q, want %q", got, want)
	}
	if got, want := s.PlaybackEvents[playbackEventLimit-1].Message, strconv.Itoa(total-1); got != want {
		t.Errorf("newest event = %q, want %q", got, want)
	}
}
