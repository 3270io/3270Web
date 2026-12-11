// SPDX-License-Identifier: AGPL-3.0-or-later

package copilot

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// Some Copilot models are served only on /responses. The panel speaks
// chat/completions, so for those the request and the stream are translated.

// toResponsesRequest rewrites a chat/completions payload as a /responses one.
// shortcut: message content must be a string, which is all the panel sends;
// map content parts here when it starts sending images.
func toResponsesRequest(payload map[string]any) map[string]any {
	out := map[string]any{
		"model":  payload["model"],
		"stream": true,
		"store":  false,
	}
	var instructions []string
	input := []any{}
	msgs, _ := payload["messages"].([]any)
	for _, raw := range msgs {
		m, _ := raw.(map[string]any)
		role, _ := m["role"].(string)
		content, _ := m["content"].(string)
		switch role {
		case "system":
			instructions = append(instructions, content)
		case "tool":
			input = append(input, map[string]any{
				"type": "function_call_output", "call_id": m["tool_call_id"], "output": content,
			})
		default:
			if content != "" {
				input = append(input, map[string]any{"role": role, "content": content})
			}
			calls, _ := m["tool_calls"].([]any)
			for _, rawCall := range calls {
				call, _ := rawCall.(map[string]any)
				fn, _ := call["function"].(map[string]any)
				input = append(input, map[string]any{
					"type": "function_call", "call_id": call["id"],
					"name": fn["name"], "arguments": fn["arguments"],
				})
			}
		}
	}
	out["input"] = input
	if len(instructions) > 0 {
		out["instructions"] = strings.Join(instructions, "\n\n")
	}
	tools := []any{}
	// Round-tripped because a Go caller may hand over typed tool definitions.
	var defs []struct {
		Function struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
		} `json:"function"`
	}
	if b, err := json.Marshal(payload["tools"]); err == nil {
		_ = json.Unmarshal(b, &defs)
	}
	for _, d := range defs {
		tool := map[string]any{
			"type": "function", "name": d.Function.Name, "description": d.Function.Description,
			// /responses defaults to strict schemas, which reject optional parameters.
			"strict": false,
		}
		if len(d.Function.Parameters) > 0 {
			tool["parameters"] = d.Function.Parameters
		}
		tools = append(tools, tool)
	}
	if len(tools) > 0 {
		out["tools"] = tools
		out["tool_choice"] = "auto"
	}
	return out
}

// responsesStream is a Writer that takes a /responses event stream and writes
// the equivalent chat/completions stream to out.
type responsesStream struct {
	out   io.Writer
	buf   []byte
	calls int
	// done is set by the terminal event; a stream that ends without one was cut off.
	done bool
}

func (s *responsesStream) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	for {
		i := bytes.IndexByte(s.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := bytes.TrimSpace(s.buf[:i])
		s.buf = s.buf[i+1:]
		if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			if err := s.event(data); err != nil {
				return 0, err
			}
		}
	}
}

func (s *responsesStream) event(data []byte) error {
	var ev struct {
		Type    string `json:"type"`
		Delta   string `json:"delta"`
		Code    string `json:"code"`
		Message string `json:"message"`
		Item    struct {
			Type      string `json:"type"`
			CallID    string `json:"call_id"`
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"item"`
		Response struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		} `json:"response"`
	}
	if json.Unmarshal(data, &ev) != nil {
		return nil // "[DONE]", or an event shape this does not read
	}
	switch ev.Type {
	case "response.output_text.delta", "response.refusal.delta":
		return s.chunk(map[string]any{"content": ev.Delta}, nil)
	case "response.output_item.done":
		if ev.Item.Type != "function_call" {
			return nil
		}
		call := map[string]any{
			"index": s.calls, "id": ev.Item.CallID, "type": "function",
			"function": map[string]any{"name": ev.Item.Name, "arguments": ev.Item.Arguments},
		}
		s.calls++
		return s.chunk(map[string]any{"tool_calls": []any{call}}, nil)
	case "response.completed":
		if s.calls > 0 {
			return s.finish("tool_calls")
		}
		return s.finish("stop")
	case "response.incomplete":
		return s.finish("length")
	case "response.failed":
		return responsesError(ev.Response.Error.Code, ev.Response.Error.Message)
	case "error":
		return responsesError(ev.Code, ev.Message)
	}
	return nil
}

func (s *responsesStream) finish(reason string) error {
	s.done = true
	if err := s.chunk(map[string]any{}, reason); err != nil {
		return err
	}
	_, err := io.WriteString(s.out, "data: [DONE]\n\n")
	return err
}

func (s *responsesStream) chunk(delta map[string]any, finishReason any) error {
	b, err := json.Marshal(map[string]any{"choices": []any{
		map[string]any{"index": 0, "delta": delta, "finish_reason": finishReason},
	}})
	if err != nil {
		return err
	}
	_, err = s.out.Write([]byte("data: " + string(b) + "\n\n"))
	return err
}

// responsesError reports a failure announced inside a stream that itself
// answered 200, so the status is ours to choose.
func responsesError(code, message string) error {
	status := http.StatusBadGateway
	if code == "rate_limit_exceeded" {
		status = http.StatusTooManyRequests
	}
	body, _ := json.Marshal(map[string]any{"error": map[string]any{"code": code, "message": message}})
	return &APIError{Status: status, Body: string(body)}
}
