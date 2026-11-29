// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/jnnngs/3270Web/internal/host"
	"github.com/jnnngs/3270Web/internal/session"
)

func panFormApp(t *testing.T) (*host.MockHost, *session.Session, *gin.Engine) {
	t.Helper()
	app, mh, sess, r := newFormApp(t)
	copy(mh.Screen.Buffer[2][13:], []rune("4111111111111111    "))
	r.POST("/api/v1/sessions/:id/field", app.APIWriteField)
	return mh, sess, r
}

// issuePANToken reads the screen so the session issues [PAN_1].
func issuePANToken(t *testing.T, r http.Handler, sess *session.Session) {
	t.Helper()
	w := doJSON(r, http.MethodGet, "/screen.json", sess.ID, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("screen.json status = %d, body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "[PAN_1]") {
		t.Fatalf("screen.json did not issue [PAN_1]: %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "4111111111111111") {
		t.Fatalf("screen.json leaked the PAN: %s", w.Body.String())
	}
}

func TestSensitiveTokenIsSubstitutedOnBothWritePaths(t *testing.T) {
	for _, path := range []string{"/screen/write", "/api/v1/sessions/%s/field"} {
		t.Run(path, func(t *testing.T) {
			mh, sess, r := panFormApp(t)
			issuePANToken(t, r, sess)

			url := path
			if strings.Contains(path, "%s") {
				url = strings.Replace(path, "%s", sess.ID, 1)
			}
			w := doJSON(r, http.MethodPost, url, sess.ID,
				map[string]any{"row": 2, "col": 13, "text": "[PAN_1]", "erase": true})
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "4111111111111111") {
				t.Fatalf("the answer echoed the real PAN: %s", w.Body.String())
			}
			if !strings.Contains(w.Body.String(), "[PAN_1]") {
				t.Errorf("the answer should keep the placeholder: %s", w.Body.String())
			}
			if got := string(mh.Screen.Buffer[2][13:29]); got != "4111111111111111" {
				t.Errorf("the host received %q, want the real PAN", got)
			}
		})
	}
}

func TestUnknownSensitiveTokenIsRefusedOnBothWritePaths(t *testing.T) {
	for _, path := range []string{"/screen/write", "/api/v1/sessions/%s/field"} {
		t.Run(path, func(t *testing.T) {
			mh, sess, r := panFormApp(t)

			url := path
			if strings.Contains(path, "%s") {
				url = strings.Replace(path, "%s", sess.ID, 1)
			}
			w := doJSON(r, http.MethodPost, url, sess.ID,
				map[string]any{"row": 2, "col": 13, "text": "[PAN_9]", "erase": true})
			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422, body=%s", w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), "unknown sensitive token") {
				t.Errorf("the refusal should name the problem: %s", w.Body.String())
			}
			if got := string(mh.Screen.Buffer[2][13:29]); strings.Contains(got, "PAN_9") {
				t.Errorf("an unissued token was written through: %q", got)
			}
		})
	}
}
