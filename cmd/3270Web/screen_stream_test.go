// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/jnnngs/3270Web/internal/host"
	"github.com/jnnngs/3270Web/internal/render"
	"github.com/jnnngs/3270Web/internal/session"
)

func newScreenStreamTestApp(t *testing.T) (*App, *host.MockHost, *session.Session) {
	t.Helper()
	mh, err := host.NewMockHost("")
	if err != nil {
		t.Fatal(err)
	}
	mh.Connected = true
	app := &App{
		SessionManager: session.NewManager(),
		Renderer:       render.NewHtmlRenderer(),
		chaosEngines:   newChaosEngineStore(),
	}
	sess := app.SessionManager.CreateSession(mh)
	return app, mh, sess
}

// TestRenderScreenStreamUpdateDetectsChange guards the core diffing logic:
// the same screen content must not be reported as changed twice in a row,
// but an actual field write must be.
func TestRenderScreenStreamUpdateDetectsChange(t *testing.T) {
	app, mh, sess := newScreenStreamTestApp(t)
	// Unformatted so the rendered HTML reflects the raw buffer directly
	// (renderFormatted instead walks s.Fields, which is empty on a bare
	// MockHost screen, so a raw buffer edit wouldn't show up there).
	mh.Screen.IsFormatted = false
	var last screenStreamFrame

	_, changed := app.renderScreenStreamUpdate(sess, &last)
	if !changed {
		t.Fatalf("first render reported unchanged, want changed (nothing pushed yet)")
	}
	if last.html == "" {
		t.Fatalf("the last frame was not populated after a changed render")
	}

	_, changedAgain := app.renderScreenStreamUpdate(sess, &last)
	if changedAgain {
		t.Fatalf("second render with no host mutation reported changed, want unchanged")
	}

	mh.Screen.Buffer[0][0] = 'X'
	_, changedAfterMutation := app.renderScreenStreamUpdate(sess, &last)
	if !changedAfterMutation {
		t.Fatalf("render after mutating the screen buffer reported unchanged, want changed")
	}
}

// TestRenderScreenStreamUpdateYieldsDuringPlayback guards the handoff to the
// existing chaos/playback polling: while a workflow playback is active for
// the session, the SSE poller must not also push updates (it would just
// race the same DOM patch against workflow.js's own, tighter-cadence poll).
func TestRenderScreenStreamUpdateYieldsDuringPlayback(t *testing.T) {
	app, _, sess := newScreenStreamTestApp(t)
	withSessionLock(sess, func() {
		sess.Playback = &session.WorkflowPlayback{Active: true}
	})

	var last screenStreamFrame
	_, changed := app.renderScreenStreamUpdate(sess, &last)
	if changed {
		t.Fatalf("renderScreenStreamUpdate pushed a change while playback is active, want it to yield")
	}
}

// TestScreenStreamHandlerRequiresSession guards the auth check: no session
// cookie must be rejected before any SSE headers are written.
func TestScreenStreamHandlerRequiresSession(t *testing.T) {
	app, _, _ := newScreenStreamTestApp(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/screen/stream", app.ScreenStreamHandler)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/screen/stream", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

// TestScreenStreamHandlerPushesAndReconnects is a live end-to-end check: a
// real HTTP client connects, receives the SSE content-type and at least one
// event within a couple of poll intervals, then disconnects cleanly.
func TestScreenStreamHandlerPushesAndReconnects(t *testing.T) {
	app, _, sess := newScreenStreamTestApp(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/screen/stream", app.ScreenStreamHandler)

	srv := httptest.NewServer(r)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/screen/stream", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.AddCookie(&http.Cookie{Name: "3270Web_session", Value: sess.ID})

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}

	scanner := bufio.NewScanner(resp.Body)
	deadline := time.Now().Add(3 * time.Second)
	sawDataLine := false
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			sawDataLine = true
			break
		}
		if time.Now().After(deadline) {
			break
		}
	}
	if !sawDataLine {
		t.Fatalf("did not observe an SSE data line within the deadline")
	}
}

// TestRenderScreenStreamUpdateSeesWhatTheTextDoesNotSay guards the comparison
// that lets an idle poll skip rendering: anything the page draws, not only the
// characters, has to count as a change.
func TestRenderScreenStreamUpdateSeesWhatTheTextDoesNotSay(t *testing.T) {
	app, mh, sess := newScreenStreamTestApp(t)
	idleStatus := "U F U C(host) I 2 24 80 0 0 0x0 0.001"
	mh.Screen.Status = idleStatus
	mh.Screen.Fields = []*host.Field{host.NewField(mh.Screen, 0, 1, 1, 10, 1, host.AttrColDefault, host.AttrEhDefault)}
	var last screenStreamFrame
	if _, changed := app.renderScreenStreamUpdate(sess, &last); !changed {
		t.Fatal("first render reported unchanged")
	}

	mh.Screen.Status = "U F U C(host) I 2 24 80 0 0 0x0 0.093"
	if _, changed := app.renderScreenStreamUpdate(sess, &last); changed {
		t.Fatal("a different command time in the status line was pushed as a change")
	}

	for _, tc := range []struct {
		name   string
		change func()
	}{
		{"field colour", func() { mh.Screen.Fields[0].Color = host.AttrColRed }},
		{"field value", func() { mh.Screen.Fields[0].SetValue("typed") }},
		{"field added", func() {
			mh.Screen.Fields = append(mh.Screen.Fields, host.NewField(mh.Screen, 0, 1, 3, 10, 3, host.AttrColDefault, host.AttrEhDefault))
		}},
		{"keyboard locked", func() { mh.Screen.Status = "L F U C(host) I 2 24 80 0 0 0x0 0.001" }},
	} {
		tc.change()
		if _, changed := app.renderScreenStreamUpdate(sess, &last); !changed {
			t.Errorf("%s: reported unchanged, want a push", tc.name)
		}
		if _, changed := app.renderScreenStreamUpdate(sess, &last); changed {
			t.Errorf("%s: pushed twice", tc.name)
		}
	}
}

// BenchmarkScreenStreamIdlePoll is one poll of a stream whose screen has not
// changed, which is what every open tab does while nobody is typing.
func BenchmarkScreenStreamIdlePoll(b *testing.B) {
	mh, err := host.NewMockHost("")
	if err != nil {
		b.Fatal(err)
	}
	mh.Connected = true
	for y := 0; y < mh.Screen.Height; y++ {
		for x := range mh.Screen.Buffer[y] {
			mh.Screen.Buffer[y][x] = 'A' + rune((x+y)%26)
		}
		mh.Screen.Fields = append(mh.Screen.Fields,
			host.NewField(mh.Screen, host.AttrProtected, 1, y, 39, y, host.AttrColGreen, host.AttrEhDefault),
			host.NewField(mh.Screen, 0, 41, y, 78, y, host.AttrColDefault, host.AttrEhDefault))
	}
	app := &App{SessionManager: session.NewManager(), Renderer: render.NewHtmlRenderer(), chaosEngines: newChaosEngineStore()}
	sess := app.SessionManager.CreateSession(mh)
	var last screenStreamFrame
	app.renderScreenStreamUpdate(sess, &last)
	b.ReportAllocs()
	for b.Loop() {
		if _, changed := app.renderScreenStreamUpdate(sess, &last); changed {
			b.Fatal("an idle screen was pushed")
		}
	}
}
