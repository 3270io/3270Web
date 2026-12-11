// SPDX-License-Identifier: AGPL-3.0-or-later

package copilot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jnnngs/3270Web/internal/aipolicy"
)

const testCatalogue = `{"data":[
 {"id":"claude-new","model_picker_enabled":true,"capabilities":{"type":"chat","supports":{"tool_calls":true}},"supported_endpoints":["/chat/completions","/v1/messages"]},
 {"id":"gpt-both","model_picker_enabled":true,"is_chat_default":true,"capabilities":{"type":"chat","supports":{"tool_calls":true}}},
 {"id":"gpt-resp","model_picker_enabled":true,"capabilities":{"type":"chat","supports":{"tool_calls":true}},"supported_endpoints":["/responses","ws:/responses"]},
 {"id":"messages-only","model_picker_enabled":true,"capabilities":{"type":"chat","supports":{"tool_calls":true}},"supported_endpoints":["/v1/messages"]},
 {"id":"hidden","capabilities":{"type":"chat","supports":{"tool_calls":true}}},
 {"id":"off","model_picker_enabled":true,"policy":{"state":"disabled"},"capabilities":{"type":"chat","supports":{"tool_calls":true}}},
 {"id":"no-tools","model_picker_enabled":true,"capabilities":{"type":"chat","supports":{}}},
 {"id":"embed","model_picker_enabled":true,"capabilities":{"type":"embeddings","supports":{"tool_calls":true}}}]}`

// catalogueServer serves testCatalogue, answers a chat with stream, and
// records the chat's path and body.
func catalogueServer(t *testing.T, stream string) (c *Client, path *string, body *map[string]any) {
	t.Helper()
	path, body = new(string), new(map[string]any)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, testCatalogue)
			return
		}
		*path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, stream)
	}))
	t.Cleanup(srv.Close)
	return NewClient(newPrimedManager(t, srv.URL)), path, body
}

func TestListModelsOffersEveryUsableModel(t *testing.T) {
	c, _, _ := catalogueServer(t, "")
	ids, err := c.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"gpt-both", "claude-new", "gpt-resp"}; !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
}

func chatFor(t *testing.T, model string) ChatRequest {
	t.Helper()
	var raw map[string]any
	err := json.Unmarshal([]byte(`{"model":"`+model+`","max_tokens":4096,"messages":[
	 {"role":"system","content":"sys"},{"role":"user","content":"hi"},
	 {"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"get_screen","arguments":"{}"}}]},
	 {"role":"tool","tool_call_id":"c1","content":"SCREEN"}],
	 "tools":[{"type":"function","function":{"name":"get_screen","description":"d","parameters":{"type":"object"}}}]}`), &raw)
	if err != nil {
		t.Fatal(err)
	}
	return ChatRequest{Raw: raw}
}

func TestStreamChatTranslatesAResponsesOnlyModel(t *testing.T) {
	c, path, body := catalogueServer(t, `data: {"type":"response.output_text.delta","delta":"hello"}

data: {"type":"response.output_item.done","item":{"type":"function_call","call_id":"c2","name":"send_key","arguments":"{\"key\":\"PF3\"}"}}

data: {"type":"response.completed","response":{"error":null}}

`)
	var out bytes.Buffer
	if err := c.StreamChat(context.Background(), chatFor(t, "gpt-resp"), &out); err != nil {
		t.Fatal(err)
	}
	if *path != "/responses" {
		t.Errorf("path = %q", *path)
	}
	for _, want := range []string{`"content":"hello"`, `"id":"c2"`, `"name":"send_key"`, `"finish_reason":"tool_calls"`, "data: [DONE]"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stream lacks %s: %s", want, out.String())
		}
	}
	got, _ := json.Marshal((*body)["input"])
	want := `[{"content":"hi","role":"user"},{"arguments":"{}","call_id":"c1","name":"get_screen","type":"function_call"},{"call_id":"c1","output":"SCREEN","type":"function_call_output"}]`
	if string(got) != want {
		t.Errorf("input = %s", got)
	}
	if (*body)["instructions"] != "sys" {
		t.Errorf("instructions = %v", (*body)["instructions"])
	}
	tools, _ := json.Marshal((*body)["tools"])
	if !strings.Contains(string(tools), `"name":"get_screen","parameters":{"type":"object"}`) {
		t.Errorf("tools = %s", tools)
	}
}

func TestStreamChatResponsesFailures(t *testing.T) {
	c, _, _ := catalogueServer(t, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"par\"}\n\n")
	if err := c.StreamChat(context.Background(), chatFor(t, "gpt-resp"), io.Discard); !errors.Is(err, aipolicy.ErrStreamIncomplete) {
		t.Errorf("cut-off stream: err = %v", err)
	}
	c, _, _ = catalogueServer(t, "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"code\":\"rate_limit_exceeded\",\"message\":\"slow\"}}}\n\n")
	var apiErr *APIError
	if err := c.StreamChat(context.Background(), chatFor(t, "gpt-resp"), io.Discard); !errors.As(err, &apiErr) || apiErr.Status != 429 {
		t.Errorf("failed response: err = %v", err)
	}
}

func TestStreamChatKeepsOtherModelsOnChatCompletions(t *testing.T) {
	c, path, body := catalogueServer(t, "data: [DONE]\n\n")
	if err := c.StreamChat(context.Background(), chatFor(t, "gpt-both"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, has := (*body)["max_tokens"]; *path != "/chat/completions" || has {
		t.Errorf("path = %q, max_tokens sent = %v", *path, has)
	}
}
