package mcpserver

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/patrickryan01/halyard/internal/connections"
	"github.com/patrickryan01/halyard/internal/mailtypes"
)

// AssistantMeta is the label the in-app assistant puts on its own tool calls. It counts only on a connection with no key, which is the
// in-process one; over HTTP the caller is whoever the key says it is.
const AssistantMeta = "halyard/caller"

// sends are the tools that put a message into the outbox. Each one is recorded under the name of whoever called it, so the person can see
// what a connected program or the assistant sent.
var sends = map[string]bool{"send_message": true, "reply_message": true, "forward_message": true, "send_draft": true,
	"respond_invite": true, "send_read_receipt": true}

// caller says which connection a tool call came from: "" for the command line and stdio, the connection id for a keyed HTTP call, or the
// assistant for the app's own in-process one.
func caller(r *mcp.CallToolRequest) string {
	if x := r.GetExtra(); x != nil && x.TokenInfo != nil {
		return x.TokenInfo.UserID
	}
	if r.Params != nil {
		if v, ok := r.Params.GetMeta()[AssistantMeta].(string); ok && v == "assistant" {
			return connections.AssistantID
		}
	}
	return ""
}

// changes are the tools that alter mail without sending it. Each is recorded under the caller's name with a phrase the Connections page
// shows, so a person can see what a connected app or the assistant did, not only what it sent.
func describeChange(tool string, args json.RawMessage) (string, int) {
	var in struct {
		Kind      string   `json:"kind"`
		ThreadIDs []string `json:"threadIds"`
	}
	_ = json.Unmarshal(args, &in)
	n := len(in.ThreadIDs)
	switch tool {
	case "thread_action":
		switch in.Kind {
		case "trash":
			return "Moved {n} conversations to Trash", n
		case "archive":
			return "Archived {n} conversations", n
		case "delete":
			return "Deleted {n} conversations forever", n
		}
		return "Changed {n} conversations", n
	case "move_threads", "label_threads", "unlabel_threads", "snooze_threads":
		return "Changed {n} conversations", n
	case "save_rule", "delete_rule", "move_rule":
		return "Changed a filter rule", 0
	case "empty_folder", "delete_folder", "create_folder", "rename_folder":
		return "Changed folders or labels", 0
	}
	return "", 0
}

func (s *Server) audit(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		if method != "tools/call" || s.Conns == nil || err != nil {
			return res, err
		}
		r, ok := req.(*mcp.CallToolRequest)
		if !ok || r.Params == nil {
			return res, err
		}
		out, ok := res.(*mcp.CallToolResult)
		if !ok || out.IsError {
			return res, err
		}
		if !sends[r.Params.Name] {
			if text, n := describeChange(r.Params.Name, r.Params.Arguments); text != "" {
				if who := caller(r); who != "" {
					s.Conns.LogChange(who, text, n)
				}
			}
			return res, err
		}
		who := caller(r)
		if who == "" {
			return res, err
		}
		var m map[string]any
		if b, e := json.Marshal(out.StructuredContent); e == nil {
			_ = json.Unmarshal(b, &m)
		}
		id, _ := m["outboxId"].(string)
		if id == "" {
			return res, err
		}
		to, subject := "", ""
		if it, e := s.Eng.St.OutboxGet(id); e == nil {
			subject = it.Subject
			var o mailtypes.Outgoing
			if json.Unmarshal(it.Payload, &o) == nil {
				var addrs []string
				for _, list := range [][]mailtypes.Address{o.To, o.Cc, o.Bcc} {
					for _, a := range list {
						addrs = append(addrs, a.Email)
					}
				}
				to = strings.Join(addrs, ", ")
			}
		}
		s.Conns.LogSend(who, id, to, subject)
		return res, err
	}
}
