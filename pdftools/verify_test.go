package pdftools

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var reLastStartXref = regexp.MustCompile(`startxref\s+(\d+)\s*%%EOF\s*$`)

// appendUpdate adds an incremental update to a PDF with a classic cross reference table: the objects given, each under its number, and a table that leads back to the file's own.
func appendUpdate(t *testing.T, pdf []byte, size int, objs map[int]string) []byte {
	t.Helper()
	m := reLastStartXref.FindSubmatch(pdf)
	if m == nil {
		t.Fatal("no startxref")
	}
	prev, _ := strconv.Atoi(string(m[1]))
	var b bytes.Buffer
	b.Write(pdf)
	nrs := make([]int, 0, len(objs))
	for n := range objs {
		nrs = append(nrs, n)
	}
	sort.Ints(nrs)
	offs := map[int]int{}
	for _, n := range nrs {
		offs[n] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, objs[n])
	}
	at := b.Len()
	b.WriteString("xref\n")
	for _, n := range nrs {
		fmt.Fprintf(&b, "%d 1\n%010d 00000 n \n", n, offs[n])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", size, prev, at)
	return b.Bytes()
}

const pageObj = "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 5 0 R /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Annots [4 0 R 9 0 R] >>"

func annot(rect string) string {
	return "<< /Type /Annot /Subtype /Square /Rect " + rect + " /C [1 0 0] /P 3 0 R /F 4 >>"
}

func TestVerifyEditAcceptsANoteBesideASignedField(t *testing.T) {
	orig := signedPDF(t, false)
	saved := appendUpdate(t, orig, 10, map[int]string{3: pageObj, 9: annot("[100 100 200 160]")})
	if err := VerifyEdit(orig, saved); err != nil {
		t.Fatal(err)
	}
	if err := signatureVerifies(t, saved); err != nil {
		t.Fatalf("the update voided the signature: %v", err)
	}
}

func TestVerifyEditRefusesAnEditInsideASignedField(t *testing.T) {
	orig := signedPDF(t, false)
	saved := appendUpdate(t, orig, 10, map[int]string{3: pageObj, 9: annot("[330 510 400 540]")})
	if err := VerifyEdit(orig, saved); !errors.Is(err, ErrSignedField) {
		t.Fatalf("got %v, want the signed field refusal", err)
	}
}

func TestVerifyEditRefusesASignedPDFTheEditorWroteOutWhole(t *testing.T) {
	orig := signedPDF(t, false)
	whole := bytes.Replace(append([]byte{}, orig...), []byte("Signed agreement"), []byte("Signed agreemenX"), 1)
	if err := VerifyEdit(orig, whole); !errors.Is(err, ErrRewritten) {
		t.Fatalf("got %v, want the rewritten refusal", err)
	}
}

func TestVerifyEditLeavesAnUnsignedPDFAlone(t *testing.T) {
	orig := bytes.Replace(signedPDF(t, false), []byte("/ByteRange"), []byte("/ByteRanx"), -1)
	if err := VerifyEdit(orig, []byte("anything")); err != nil {
		t.Fatalf("an unsigned PDF is refused: %v", err)
	}
}

func TestVerifyEditAcceptsTheFileUnchanged(t *testing.T) {
	orig := signedPDF(t, false)
	if err := VerifyEdit(orig, orig); err != nil {
		t.Fatal(err)
	}
}

// saveInEditor runs the PDF editor's own engine on a PDF, the way its Save does, with a text note at the place given, in points from the top left of page 1.
func saveInEditor(t *testing.T, pdf []byte, x, y, w, h int) []byte {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.pdf"), filepath.Join(dir, "out.pdf")
	if err := os.WriteFile(in, pdf, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "../ui/test/pdfsave.mjs", in, out, strconv.Itoa(x), strconv.Itoa(y), strconv.Itoa(w), strconv.Itoa(h))
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the editor's engine failed: %v\n%s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// the editor's own Save of a signed PDF keeps the original bytes and adds the note after them, so the signature still verifies
func TestEditorSaveKeepsASignedPDFValid(t *testing.T) {
	for _, xrefStream := range []bool{false, true} {
		t.Run(fmt.Sprintf("xrefstream=%v", xrefStream), func(t *testing.T) {
			orig := signedPDF(t, xrefStream)
			saved := saveInEditor(t, orig, 72, 100, 200, 40)
			if !bytes.HasPrefix(saved, orig) {
				t.Fatal("the editor wrote the signed PDF out as a new file")
			}
			if len(saved) == len(orig) || !bytes.Contains(saved[len(orig):], []byte("a note")) && !bytes.Contains(saved[len(orig):], []byte("/Subtype/FreeText")) {
				t.Fatal("the note is not in the update")
			}
			if err := signatureVerifies(t, saved); err != nil {
				t.Fatalf("the editor's save voided the signature: %v", err)
			}
			if err := VerifyEdit(orig, saved); err != nil {
				t.Fatal(err)
			}
			if d := os.Getenv("PDFSIG_OUT"); d != "" {
				os.WriteFile(filepath.Join(d, fmt.Sprintf("editor-saved-xrefstream-%v.pdf", xrefStream)), saved, 0o644)
				os.WriteFile(filepath.Join(d, fmt.Sprintf("editor-source-xrefstream-%v.pdf", xrefStream)), orig, 0o644)
			}
		})
	}
}

// a note the editor put inside the signed field is refused, with words that say what to do
func TestEditorSaveInsideASignedFieldIsRefused(t *testing.T) {
	orig := signedPDF(t, false)
	saved := saveInEditor(t, orig, 340, 240, 120, 30) // the field is [320 500 520 560], which is 232 to 292 from the top
	err := VerifyEdit(orig, saved)
	if !errors.Is(err, ErrSignedField) {
		t.Fatalf("got %v, want the signed field refusal", err)
	}
	if !strings.Contains(err.Error(), "place it somewhere else") {
		t.Fatalf("the message does not say what to do: %v", err)
	}
}
