// SPDX-License-Identifier: AGPL-3.0-or-later

package copilot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jnnngs/3270Web/internal/aipolicy"
)

// streamIdleTimeout is the maximum time the proxied SSE stream may go without
// receiving any data before it is treated as stalled and aborted. This is far
// tighter than the handler's overall stream cap so a hung upstream fails fast
// (with an actionable error) instead of pinning the connection for minutes.
const streamIdleTimeout = 60 * time.Second

// errStreamStalled is returned when the upstream stops sending data for longer
// than streamIdleTimeout.
var errStreamStalled = aipolicy.ErrStreamStalled

// ChatRequest is a thin wrapper around the OpenAI-compatible request body
// the Copilot API expects. We let the frontend supply most of the JSON
// verbatim so we don't duplicate the schema; only the trusted fields below
// are inspected server-side.
type ChatRequest struct {
	// Raw is the verbatim JSON payload sent to /chat/completions. The
	// handler enforces `stream: true` and substitutes a default model if
	// none was supplied, but otherwise passes through unchanged.
	Raw map[string]any
}

// Client speaks the GitHub Copilot Chat completions protocol.
type Client struct {
	auth       *AuthManager
	httpClient *http.Client

	mu sync.Mutex
	// responsesOnly is the models the last catalogue served only on
	// /responses; nil until one has been read.
	responsesOnly map[string]bool

	// Identification headers — exposed for tests.
	userAgent           string
	editorVersion       string
	editorPluginVersion string
	integrationID       string
}

// NewClient returns a Client backed by the given AuthManager.
func NewClient(auth *AuthManager) *Client {
	return &Client{
		auth:                auth,
		httpClient:          aipolicy.HTTPClient(0),
		userAgent:           defaultUserAgent,
		editorVersion:       defaultEditorVersion,
		editorPluginVersion: defaultEditorPluginVersion,
		integrationID:       defaultIntegrationID,
	}
}

// StreamChat forwards req to Copilot and copies the SSE response into out, in
// chat/completions form whichever endpoint serves the model. The returned error is non-nil on transport
// failures or non-2xx responses; once the stream starts copying, partial
// writes to out are surfaced to the caller too.
//
// The model field defaults to DefaultModel if the caller did not set
// one. `stream` is forced to true. Other fields (messages, tools,
// tool_choice, temperature, max_tokens, ...) are passed through.
func (c *Client) StreamChat(ctx context.Context, req ChatRequest, out io.Writer) error {
	token, apiEndpoint, err := c.auth.CopilotToken(ctx)
	if err != nil {
		return err
	}
	payload := req.Raw
	if payload == nil {
		return errors.New("copilot: empty chat request")
	}

	if _, ok := payload["model"]; !ok {
		payload["model"] = DefaultModel
	}
	payload["stream"] = true

	initiator := initiatorFromMessages(payload)
	model, _ := payload["model"].(string)
	if strings.HasPrefix(model, "gpt-") {
		// Reasoning models refuse the older name for this limit.
		delete(payload, "max_tokens")
	}
	path := "/chat/completions"
	if c.usesResponses(ctx, model) {
		path = "/responses"
		payload = toResponsesRequest(payload)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode chat request: %w", err)
	}

	// Derive a cancellable context so the idle watchdog can abort a stalled
	// stream (which unblocks the in-flight Body.Read) independently of the
	// caller's overall timeout.
	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	httpReq, err := http.NewRequestWithContext(streamCtx, "POST", apiEndpoint+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("User-Agent", c.userAgent)
	httpReq.Header.Set("Editor-Version", c.editorVersion)
	httpReq.Header.Set("Editor-Plugin-Version", c.editorPluginVersion)
	httpReq.Header.Set("Copilot-Integration-Id", c.integrationID)
	httpReq.Header.Set("Openai-Intent", "conversation-edits")
	httpReq.Header.Set("X-Initiator", initiator)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("copilot chat request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		return &APIError{
			Status:     resp.StatusCode,
			Body:       readErrorBody(resp),
			RetryAfter: ParseRetryAfter(resp.Header, time.Now()),
		}
	}

	// Nothing is relayed until the response has said it is an event stream.
	if err := aipolicy.CheckContentType(resp, aipolicy.ContentEventStream); err != nil {
		return fmt.Errorf("copilot chat response: %w", err)
	}

	var responses *responsesStream
	if path == "/responses" {
		responses = &responsesStream{out: out}
		out = responses
	}
	if err := copyWithIdleTimeout(out, resp.Body, streamIdleTimeout, cancelStream); err != nil {
		return fmt.Errorf("copilot stream: %w", err)
	}
	if responses != nil && !responses.done {
		return aipolicy.ErrStreamIncomplete
	}
	return nil
}

// copyWithIdleTimeout copies src to dst like io.Copy, but aborts (via onIdle,
// which cancels the request context to unblock a stuck Read) when no data has
// arrived for `idle`. The deadline resets on every chunk received, so a slow
// but steadily-streaming completion is never interrupted — only a genuinely
// stalled upstream is. Returns errStreamStalled when the idle watchdog fires.
func copyWithIdleTimeout(dst io.Writer, src io.Reader, idle time.Duration, onIdle func()) error {
	var stalled atomic.Bool
	timer := time.AfterFunc(idle, func() {
		stalled.Store(true)
		onIdle()
	})
	defer timer.Stop()

	buf := make([]byte, 32*1024)
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			timer.Reset(idle)
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				return nil
			}
			if stalled.Load() {
				return errStreamStalled
			}
			return rerr
		}
	}
}

// usesResponses reports whether model is served only on /responses, reading
// the catalogue first if this client has not seen it yet.
func (c *Client) usesResponses(ctx context.Context, model string) bool {
	c.mu.Lock()
	known := c.responsesOnly != nil
	c.mu.Unlock()
	if !known {
		// On failure the request goes to chat/completions and reports its own error.
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_, _ = c.ListModels(ctx)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.responsesOnly[model]
}

// ListModels fetches the chat models this account can use from the Copilot
// /models endpoint, the account's default first. The list may be empty.
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	token, apiEndpoint, err := c.auth.CopilotToken(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", apiEndpoint+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Editor-Version", c.editorVersion)
	req.Header.Set("Editor-Plugin-Version", c.editorPluginVersion)
	req.Header.Set("Copilot-Integration-Id", c.integrationID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("copilot models request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, &APIError{Status: resp.StatusCode, Body: readErrorBody(resp)}
	}
	bodyBytes, err := readCapped(resp, maxCatalogueResponseBytes, "copilot models response")
	if err != nil {
		return nil, err
	}
	var payload struct {
		Data []struct {
			ID                 string   `json:"id"`
			PickerEnabled      bool     `json:"model_picker_enabled"`
			IsChatDefault      bool     `json:"is_chat_default"`
			SupportedEndpoints []string `json:"supported_endpoints"`
			Policy             struct {
				State string `json:"state"`
			} `json:"policy"`
			Capabilities struct {
				Type     string `json:"type"`
				Supports struct {
					ToolCalls bool `json:"tool_calls"`
				} `json:"supports"`
			} `json:"capabilities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bodyBytes, &payload); err != nil {
		return nil, fmt.Errorf("decode models response: %w", err)
	}
	ids := make([]string, 0, len(payload.Data))
	responsesOnly := map[string]bool{}
	for _, m := range payload.Data {
		// The catalogue also lists embedding models, models that cannot call
		// tools, hidden ones and ones an administrator has turned off.
		if m.ID == "" || !m.PickerEnabled || m.Policy.State == "disabled" ||
			m.Capabilities.Type != "chat" || !m.Capabilities.Supports.ToolCalls {
			continue
		}
		// An entry naming no endpoints predates the field and means chat/completions.
		if len(m.SupportedEndpoints) > 0 && !slices.Contains(m.SupportedEndpoints, "/chat/completions") {
			if !slices.Contains(m.SupportedEndpoints, "/responses") {
				continue
			}
			responsesOnly[m.ID] = true
		}
		// The account's default goes first: it is what a retired choice becomes.
		if m.IsChatDefault {
			ids = slices.Insert(ids, 0, m.ID)
		} else {
			ids = append(ids, m.ID)
		}
	}
	c.mu.Lock()
	c.responsesOnly = responsesOnly
	c.mu.Unlock()
	return ids, nil
}

// APIError is returned when Copilot answers with a non-2xx status.
type APIError struct {
	Status int
	Body   string
	// RetryAfter is how long the upstream asked callers to wait, from its
	// Retry-After header; zero when it did not say.
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	return fmt.Sprintf("copilot chat: status %d: %s", e.Status, truncate(e.Body, 200))
}

// Upstream implements aipolicy.UpstreamError.
func (e *APIError) Upstream() (string, int, string) { return "GitHub Copilot", e.Status, e.Body }

// initiatorFromMessages returns "user" if the trailing message is a user
// message, otherwise "agent". This matches the X-Initiator semantics used
// by the official Copilot Chat extension.
func initiatorFromMessages(payload map[string]any) string {
	msgs, ok := payload["messages"].([]any)
	if !ok || len(msgs) == 0 {
		return "user"
	}
	last, ok := msgs[len(msgs)-1].(map[string]any)
	if !ok {
		return "user"
	}
	role, _ := last["role"].(string)
	if role == "user" {
		return "user"
	}
	return "agent"
}
