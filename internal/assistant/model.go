package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Call is one tool the model asked for.
type Call struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

// Msg is one turn of the transcript, the same for every provider.
type Msg struct {
	Role   string // user, assistant or tool
	Text   string
	Calls  []Call // on an assistant turn: what it asked to run
	CallID string // on a tool turn: which call this answers
	IsErr  bool
	// Raw is the provider's own content for an assistant turn, kept when it holds blocks the provider wants back unchanged (Claude's tool search).
	Raw json.RawMessage
}

// Tool is a tool offered to the model.
type Tool struct {
	Name, Description string
	Schema            json.RawMessage
	// Deferred tools are sent but not loaded into the model's context until it searches for them; only a provider with its own tool search
	// honors it (see NativeToolSearch).
	Deferred bool
}

// Model talks to one provider.
type Model interface {
	Chat(ctx context.Context, system string, msgs []Msg, tools []Tool) (Msg, error)
	Models(ctx context.Context) ([]string, error)
	// NativeToolSearch says the provider can hold tools back and find them for the model itself. Others get a find_tools function instead.
	NativeToolSearch() bool
}

var httpc = &http.Client{Timeout: 4 * time.Minute}

func do(req *http.Request, out any) error {
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the model server answered %d: %s", resp.StatusCode, apiMessage(b))
	}
	return json.Unmarshal(b, out)
}

// apiMessage pulls the readable message out of a provider's error body, never more than a short line.
func apiMessage(b []byte) string {
	var e struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil && e.Error != nil {
		switch v := e.Error.(type) {
		case string:
			return clip(v)
		case map[string]any:
			if m, ok := v["message"].(string); ok {
				return clip(m)
			}
		}
	}
	return clip(string(b))
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}

// ---- the OpenAI chat format (OpenAI, Gemini, Grok, Ollama and any server that copies it) ----

type openai struct{ base, key, model string }

func (o openai) req(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(o.base, "/")+path, rd)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	if o.key != "" {
		r.Header.Set("Authorization", "Bearer "+o.key)
	}
	return r, nil
}

func (o openai) NativeToolSearch() bool { return false }

func (o openai) Models(ctx context.Context) ([]string, error) {
	r, err := o.req(ctx, "GET", "/models", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := do(r, &out); err != nil {
		return nil, err
	}
	var ids []string
	for _, m := range out.Data {
		ids = append(ids, strings.TrimPrefix(m.ID, "models/"))
	}
	return ids, nil
}

func (o openai) Chat(ctx context.Context, system string, msgs []Msg, tools []Tool) (Msg, error) {
	var wire []map[string]any
	wire = append(wire, map[string]any{"role": "system", "content": system})
	for _, m := range msgs {
		switch m.Role {
		case "user":
			wire = append(wire, map[string]any{"role": "user", "content": m.Text})
		case "tool":
			wire = append(wire, map[string]any{"role": "tool", "tool_call_id": m.CallID, "content": m.Text})
		case "assistant":
			x := map[string]any{"role": "assistant", "content": m.Text}
			if len(m.Calls) > 0 {
				var cs []map[string]any
				for _, c := range m.Calls {
					args := string(c.Args)
					if args == "" {
						args = "{}"
					}
					cs = append(cs, map[string]any{"id": c.ID, "type": "function", "function": map[string]any{"name": c.Name, "arguments": args}})
				}
				x["tool_calls"] = cs
			}
			wire = append(wire, x)
		}
	}
	body := map[string]any{"model": o.model, "messages": wire}
	if len(tools) > 0 {
		var ts []map[string]any
		for _, t := range tools {
			ts = append(ts, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Description, "parameters": json.RawMessage(t.Schema)}})
		}
		body["tools"] = ts
	}
	r, err := o.req(ctx, "POST", "/chat/completions", body)
	if err != nil {
		return Msg{}, err
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := do(r, &out); err != nil {
		return Msg{}, err
	}
	if len(out.Choices) == 0 {
		return Msg{}, errors.New("the model sent no answer")
	}
	m := Msg{Role: "assistant", Text: out.Choices[0].Message.Content}
	for i, c := range out.Choices[0].Message.ToolCalls {
		id := c.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i)
		}
		args := c.Function.Arguments
		if strings.TrimSpace(args) == "" {
			args = "{}"
		}
		m.Calls = append(m.Calls, Call{ID: id, Name: c.Function.Name, Args: json.RawMessage(args)})
	}
	return m, nil
}

// ---- Claude's own format ----

type anthropic struct{ base, key, model string }

func (a anthropic) req(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(a.base, "/")+path, rd)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("x-api-key", a.key)
	r.Header.Set("anthropic-version", "2023-06-01")
	return r, nil
}

func (a anthropic) NativeToolSearch() bool { return true }

func (a anthropic) Models(ctx context.Context) ([]string, error) {
	r, err := a.req(ctx, "GET", "/v1/models?limit=100", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := do(r, &out); err != nil {
		return nil, err
	}
	var ids []string
	for _, m := range out.Data {
		ids = append(ids, m.ID)
	}
	return ids, nil
}

func (a anthropic) Chat(ctx context.Context, system string, msgs []Msg, tools []Tool) (Msg, error) {
	var wire []map[string]any
	for i := 0; i < len(msgs); i++ {
		m := msgs[i]
		switch m.Role {
		case "user":
			wire = append(wire, map[string]any{"role": "user", "content": m.Text})
		case "assistant":
			if len(m.Raw) > 0 {
				wire = append(wire, map[string]any{"role": "assistant", "content": m.Raw})
				continue
			}
			var blocks []map[string]any
			if strings.TrimSpace(m.Text) != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.Text})
			}
			for _, c := range m.Calls {
				in := json.RawMessage(c.Args)
				if len(in) == 0 {
					in = json.RawMessage("{}")
				}
				blocks = append(blocks, map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": in})
			}
			wire = append(wire, map[string]any{"role": "assistant", "content": blocks})
		case "tool":
			// every result for one assistant turn goes back together in one user message
			var blocks []map[string]any
			for ; i < len(msgs) && msgs[i].Role == "tool"; i++ {
				b := map[string]any{"type": "tool_result", "tool_use_id": msgs[i].CallID, "content": msgs[i].Text}
				if msgs[i].IsErr {
					b["is_error"] = true
				}
				blocks = append(blocks, b)
			}
			i--
			wire = append(wire, map[string]any{"role": "user", "content": blocks})
		}
	}
	// The system text and the tools are the same on every request, so both are marked for Claude's prompt cache (a read costs a tenth of a normal
	// input token). Deferred tools are held back by Claude's own tool search; the cache mark goes on the last tool that is not deferred.
	body := map[string]any{"model": a.model, "max_tokens": 4096, "messages": wire,
		"system": []map[string]any{{"type": "text", "text": system, "cache_control": map[string]any{"type": "ephemeral"}}}}
	if len(tools) > 0 {
		var ts []map[string]any
		lastLoaded, anyDeferred := -1, false
		for _, t := range tools {
			x := map[string]any{"name": t.Name, "description": t.Description, "input_schema": json.RawMessage(t.Schema)}
			if t.Deferred {
				x["defer_loading"] = true
				anyDeferred = true
			} else {
				lastLoaded = len(ts)
			}
			ts = append(ts, x)
		}
		if lastLoaded >= 0 {
			ts[lastLoaded]["cache_control"] = map[string]any{"type": "ephemeral"}
		}
		if anyDeferred {
			ts = append([]map[string]any{{"type": "tool_search_tool_bm25_20251119", "name": "tool_search_tool_bm25"}}, ts...)
		}
		body["tools"] = ts
	}
	r, err := a.req(ctx, "POST", "/v1/messages", body)
	if err != nil {
		return Msg{}, err
	}
	var out struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	var rawOut struct {
		Content json.RawMessage `json:"content"`
	}
	resp, err := httpc.Do(r)
	if err != nil {
		return Msg{}, err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode/100 != 2 {
		return Msg{}, fmt.Errorf("the model server answered %d: %s", resp.StatusCode, apiMessage(rb))
	}
	if err := json.Unmarshal(rb, &out); err != nil {
		return Msg{}, err
	}
	_ = json.Unmarshal(rb, &rawOut)
	m := Msg{Role: "assistant"}
	for _, b := range out.Content {
		if b.Type == "server_tool_use" || b.Type == "tool_search_tool_result" {
			m.Raw = rawOut.Content // the search blocks go back unchanged on the next request
		}
	}
	for _, b := range out.Content {
		switch b.Type {
		case "text":
			m.Text += b.Text
		case "tool_use":
			m.Calls = append(m.Calls, Call{ID: b.ID, Name: b.Name, Args: b.Input})
		}
	}
	return m, nil
}

// NewModel builds the client for a provider with the person's key.
func NewModel(p Provider, baseURL, key, model string) (Model, error) {
	base := p.BaseURL
	if baseURL != "" && (p.ID == "local" || p.ID == "server") {
		base = baseURL
	}
	if strings.TrimSpace(base) == "" {
		return nil, errors.New("add the server address first")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, errors.New("the server address must start with http:// or https://")
	}
	if p.NeedKey && key == "" {
		return nil, errors.New("add a key first")
	}
	if p.Wire == "anthropic" {
		return anthropic{base, key, model}, nil
	}
	return openai{base, key, model}, nil
}
