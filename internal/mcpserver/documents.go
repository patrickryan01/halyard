//go:build !android && !ios

package mcpserver

import (
	"context"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/patrickryan01/halyard/internal/office"
)

// documents are the tools for Documents, Sheets and Slides files: the same converters and editors the windows use, with no window.
// The panel and every connected app use them like any other tool.
func (s *Server) documents(srv *mcp.Server) {
	add(srv, "list_documents", "List documents, sheets and presentations (docx, odt, rtf, md, txt, pdf, xlsx, ods, csv, pptx, odp) in a folder, newest first. folder defaults to Documents in the home folder.", func(ctx context.Context, in struct {
		Folder    string `json:"folder,omitempty"`
		Recursive bool   `json:"recursive,omitempty"`
		Limit     int    `json:"limit,omitempty"`
	}) (any, error) {
		dir := in.Folder
		if dir == "" {
			h, _ := os.UserHomeDir()
			dir = filepath.Join(h, "Documents")
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				dir = h
			}
		}
		files, err := office.ListFiles(dir, in.Recursive, in.Limit)
		return obj{"folder": dir, "files": files}, err
	})
	add(srv, "read_document", "Read a file: a document as Markdown, a sheet as each tab's values and formulas, a presentation as each slide's text and notes.", func(ctx context.Context, in struct {
		Path string `json:"path"`
	}) (any, error) {
		return office.ReadFile(in.Path)
	})
	add(srv, "create_document", "Make a new file; the ending of path picks the kind. A document takes markdown, a sheet takes rows (text, formulas start with =), a presentation takes slides. It never replaces a file.", func(ctx context.Context, in office.NewSpec) (any, error) {
		return obj{"path": in.Path}, office.CreateFile(in.Path, in)
	})
	add(srv, "edit_document", "Change a file in place. Documents: replace, appendMarkdown. Sheets: setCells, appendRows (rowsTab), addTab. Presentations: addSlides, setSlideText, setNotes, deleteSlides (slides count from 1). Everything else in the file is kept.", func(ctx context.Context, in office.EditSpec) (any, error) {
		did, err := office.EditFile(in.Path, in)
		return obj{"path": in.Path, "did": did}, err
	})
	add(srv, "export_document", "Save a copy in another format (documents: docx, odt, rtf, epub, html, md, txt, pdf; sheets: xlsx, ods, csv, tsv, html, pdf; presentations: pptx, odp, pdf), next to the file unless to says where.", func(ctx context.Context, in struct {
		Path   string `json:"path"`
		Format string `json:"format"`
		To     string `json:"to,omitempty"`
	}) (any, error) {
		p, err := office.ExportFile(in.Path, in.Format, in.To)
		return obj{"path": p}, err
	})
}
