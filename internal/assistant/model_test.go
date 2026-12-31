package assistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Claude's own tool search: deferred tools are marked, the search tool is added, the cache marks go on the system text and the last tool that
// is loaded, and the search blocks of a reply go back unchanged on the next request.
func TestAnthropicToolSearchAndCache(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		if len(bodies) == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{"content": []map[string]any{
				{"type": "server_tool_use", "id": "srvtoolu_1", "name": "tool_search_tool_bm25", "input": map[string]any{"query": "export"}},
				{"type": "tool_search_tool_result", "tool_use_id": "srvtoolu_1", "content": map[string]any{"type": "tool_search_tool_search_result", "tool_references": []map[string]any{{"type": "tool_reference", "tool_name": "export_document"}}}},
				{"type": "tool_use", "id": "toolu_1", "name": "export_document", "input": map[string]any{"path": "/x.docx", "format": "pdf"}},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"content": []map[string]any{{"type": "text", "text": "done"}}})
	}))
	defer srv.Close()
	m := anthropic{base: srv.URL, key: "k", model: "m"}
	schema := json.RawMessage(`{"type":"object"}`)
	tools := []Tool{{Name: "get_thread", Description: "d", Schema: schema}, {Name: "list_accounts", Description: "d", Schema: schema}, {Name: "export_document", Description: "d", Schema: schema, Deferred: true}}
	reply, err := m.Chat(context.Background(), "system text", []Msg{{Role: "user", Text: "hi"}}, tools)
	if err != nil {
		t.Fatal(err)
	}
	first := bodies[0]
	ts := first["tools"].([]any)
	if ts[0].(map[string]any)["type"] != "tool_search_tool_bm25_20251119" {
		t.Fatalf("no search tool first: %v", ts[0])
	}
	var deferred, cached int
	for _, x := range ts[1:] {
		o := x.(map[string]any)
		if o["defer_loading"] == true {
			deferred++
			if o["cache_control"] != nil {
				t.Fatal("a deferred tool carries a cache mark")
			}
		}
		if o["cache_control"] != nil {
			cached++
			if o["name"] != "list_accounts" {
				t.Fatalf("the cache mark is on %v, not the last loaded tool", o["name"])
			}
		}
	}
	if deferred != 1 || cached != 1 {
		t.Fatalf("deferred %d cached %d", deferred, cached)
	}
	sys := first["system"].([]any)[0].(map[string]any)
	if sys["cache_control"] == nil || sys["text"] != "system text" {
		t.Fatalf("system: %v", sys)
	}
	if len(reply.Raw) == 0 || len(reply.Calls) != 1 || reply.Calls[0].Name != "export_document" {
		t.Fatalf("reply: %+v", reply)
	}
	msgs := []Msg{{Role: "user", Text: "hi"}, reply, {Role: "tool", CallID: "toolu_1", Text: "ok"}}
	if _, err := m.Chat(context.Background(), "system text", msgs, tools); err != nil {
		t.Fatal(err)
	}
	asst := bodies[1]["messages"].([]any)[1].(map[string]any)["content"].([]any)
	if len(asst) != 3 || asst[0].(map[string]any)["type"] != "server_tool_use" || asst[1].(map[string]any)["type"] != "tool_search_tool_result" {
		t.Fatalf("the search blocks did not go back unchanged: %v", asst)
	}
}

func TestFindToolsLoadsWhatMatches(t *testing.T) {
	all := map[string]Tool{}
	for n, d := range map[string]string{"export_document": "Save a copy in another format pdf", "get_vacation": "Read the automatic reply", "list_events": "List calendar events", "send_message": "send"} {
		all[n] = Tool{Name: n, Description: d}
	}
	loaded := map[string]bool{}
	got := find(all, "export a document to pdf", loaded)
	if len(got) == 0 || got[0].Name != "export_document" || !loaded["export_document"] {
		t.Fatalf("found %+v", got)
	}
	if strings.Contains(wrapFound(nil), "now yours") {
		t.Fatal("an empty search claims tools")
	}
	if f := find(all, "send", map[string]bool{}); len(f) != 0 {
		t.Fatalf("a core tool was returned by search: %+v", f)
	}
}
