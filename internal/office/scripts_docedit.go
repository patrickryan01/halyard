package office

// Editing a rich document from a script: read its text, add paragraphs at the end, replace text. The edit is made the way the editor makes one, as
// ProseMirror steps, so the open page picks it up through the same revision log. These are Hearth's own routines for the document API, copied here
// (the server has no ProseMirror schema, so it works out positions itself and refuses where it cannot be sure of one).

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
)

var errDocUnsupported = errors.New("this document holds something a script cannot edit yet: open it in the editor")
var errDocBadOp = errors.New("bad edit")

type pmNode struct {
	Type    string          `json:"type"`
	Attrs   json.RawMessage `json:"attrs,omitempty"`
	Content []*pmNode       `json:"content,omitempty"`
	Marks   json.RawMessage `json:"marks,omitempty"`
	Text    string          `json:"text,omitempty"`
	hasKids bool
}

func (n *pmNode) UnmarshalJSON(b []byte) error {
	type plain pmNode
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*n = pmNode(p)
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(b, &probe); err == nil {
		_, n.hasKids = probe["content"]
	}
	return nil
}

// leaves are the node types that have no content: each is one position wide.
var leaves = map[string]bool{
	"hardBreak": true, "horizontalRule": true, "image": true, "chip": true, "equation": true, "bibliography": true, "drawing": true, "video": true, "linked": true,
	"bookmark": true, "docTab": true, "tableOfContents": true, "pageBreak": true, "sectionBreak": true, "columnBreak": true, "footnote": true,
}

// emptyBlocks are the block types that may stand with no content, two positions wide.
var emptyBlocks = map[string]bool{"paragraph": true, "heading": true, "codeBlock": true, "blockquote": true}

func u16(s string) int { return len(utf16.Encode([]rune(s))) }

// size is the node's width in ProseMirror positions.
func (n *pmNode) size() (int, error) {
	if n.Type == "text" {
		return u16(n.Text), nil
	}
	if !n.hasKids && len(n.Content) == 0 {
		switch {
		case leaves[n.Type]:
			return 1, nil
		case emptyBlocks[n.Type]:
			return 2, nil
		}
		return 0, errDocUnsupported
	}
	total := 2
	for _, c := range n.Content {
		s, err := c.size()
		if err != nil {
			return 0, err
		}
		total += s
	}
	return total, nil
}

func parsePMDoc(body string) (*pmNode, error) {
	var d pmNode
	if err := json.Unmarshal([]byte(body), &d); err != nil || d.Type != "doc" {
		return nil, fmt.Errorf("%w: not a rich document", errDocBadOp)
	}
	return &d, nil
}

// plainText is the text of a rich document, one line per block.
func plainText(body string) (string, error) {
	d, err := parsePMDoc(body)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	var walk func(n *pmNode)
	walk = func(n *pmNode) {
		if n.Type == "text" {
			b.WriteString(n.Text)
			return
		}
		if n.Type == "hardBreak" {
			b.WriteString("\n")
		}
		for _, c := range n.Content {
			walk(c)
		}
		switch n.Type {
		case "paragraph", "heading", "codeBlock", "blockquote", "listItem", "tableRow":
			b.WriteString("\n")
		}
	}
	walk(d)
	return strings.TrimRight(b.String(), "\n"), nil
}

type replaceStep struct {
	StepType string `json:"stepType"`
	From     int    `json:"from"`
	To       int    `json:"to"`
	Slice    any    `json:"slice,omitempty"`
}

func paragraphs(text string) []*pmNode {
	var out []*pmNode
	for _, p := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n\n") {
		p = strings.TrimSpace(strings.ReplaceAll(p, "\n", " "))
		if p == "" {
			continue
		}
		out = append(out, &pmNode{Type: "paragraph", Content: []*pmNode{{Type: "text", Text: p}}, hasKids: true})
	}
	return out
}

// planAppend gives the step and the new document for text added after the last block.
func planAppend(body, text string) (json.RawMessage, error) {
	d, err := parsePMDoc(body)
	if err != nil {
		return nil, err
	}
	add := paragraphs(text)
	if len(add) == 0 {
		return nil, fmt.Errorf("%w: nothing to add", errDocBadOp)
	}
	end := 0
	for _, c := range d.Content {
		s, err := c.size()
		if err != nil {
			return nil, err
		}
		end += s
	}
	d.Content = append(d.Content, add...)
	return richEdit([]any{replaceStep{"replace", end, end, map[string]any{"content": add}}}, d)
}

// planReplace gives the steps and the new document for every (or the first) place the words occur inside one run of text.
func planReplace(body, find, with string, all bool) (json.RawMessage, int, error) {
	if find == "" {
		return nil, 0, fmt.Errorf("%w: say what to find", errDocBadOp)
	}
	d, err := parsePMDoc(body)
	if err != nil {
		return nil, 0, err
	}
	type hit struct {
		from, to int
		node     *pmNode
	}
	var hits []hit
	var walk func(n *pmNode, pos int) (int, error)
	walk = func(n *pmNode, pos int) (int, error) {
		if n.Type == "text" {
			if len(hits) == 0 || all {
				off := 0
				for _, part := range splitKeep(n.Text, find) {
					if part == find && (all || len(hits) == 0) {
						hits = append(hits, hit{pos + u16(n.Text[:off]), pos + u16(n.Text[:off]) + u16(find), n})
					}
					off += len(part)
				}
			}
			return u16(n.Text), nil
		}
		s, err := n.size()
		if err != nil {
			return 0, err
		}
		if len(n.Content) == 0 {
			return s, nil
		}
		inner := pos + 1
		for _, c := range n.Content {
			w, err := walk(c, inner)
			if err != nil {
				return 0, err
			}
			inner += w
		}
		return s, nil
	}
	pos := 0
	for _, c := range d.Content {
		w, err := walk(c, pos)
		if err != nil {
			return nil, 0, err
		}
		pos += w
	}
	if len(hits) == 0 {
		return nil, 0, nil
	}
	// steps run from the end of the document backwards so earlier positions stay true; the new document is built the same way
	steps := []any{}
	for i := len(hits) - 1; i >= 0; i-- {
		h := hits[i]
		var slice any
		if with != "" {
			t := &pmNode{Type: "text", Text: with, Marks: h.node.Marks}
			slice = map[string]any{"content": []*pmNode{t}}
		}
		steps = append(steps, replaceStep{"replace", h.from, h.to, slice})
	}
	var rewrite func(n *pmNode)
	rewrite = func(n *pmNode) {
		for _, c := range n.Content {
			if c.Type == "text" && strings.Contains(c.Text, find) {
				if all {
					c.Text = strings.ReplaceAll(c.Text, find, with)
				} else if len(hits) > 0 && c == hits[0].node {
					c.Text = strings.Replace(c.Text, find, with, 1)
				}
			}
			rewrite(c)
		}
	}
	rewrite(d)
	// an emptied text run is not allowed in a document: drop it
	var clean func(n *pmNode)
	clean = func(n *pmNode) {
		kept := n.Content[:0]
		for _, c := range n.Content {
			if c.Type == "text" && c.Text == "" {
				continue
			}
			clean(c)
			kept = append(kept, c)
		}
		n.Content = kept
	}
	clean(d)
	op, err := richEdit(steps, d)
	return op, len(hits), err
}

// splitKeep cuts s around each occurrence of sep, keeping the occurrences as parts of their own.
func splitKeep(s, sep string) []string {
	var out []string
	for {
		i := strings.Index(s, sep)
		if i < 0 {
			if s != "" {
				out = append(out, s)
			}
			return out
		}
		if i > 0 {
			out = append(out, s[:i])
		}
		out = append(out, sep)
		s = s[i+len(sep):]
	}
}
func richEdit(steps []any, doc *pmNode) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"steps": steps, "doc": doc, "client": "api"})
}
