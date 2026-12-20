//go:build demo

package devseed

import (
	"bytes"
	"fmt"
)

// demoPDF builds a small, valid, one page PDF for the demo attachments, so the viewer has a real document to open.
func demoPDF() []byte {
	lines := []string{
		"BT /F2 22 Tf 72 740 Td (Quote 4417, revision 2) Tj ET",
		"BT /F1 12 Tf 72 712 Td (Northwind Mills / Millwork Industrial) Tj ET",
		"BT /F1 12 Tf 72 680 Td (Line 3 retrofit: drive, guarding and controls) Tj ET",
		"BT /F1 12 Tf 72 656 Td (Variable frequency drives, 4 each ........ 18,400.00) Tj ET",
		"BT /F1 12 Tf 72 640 Td (Guarding and interlocks ................. 6,950.00) Tj ET",
		"BT /F1 12 Tf 72 624 Td (Install, 6 hour shutdown window ........ 9,200.00) Tj ET",
		"BT /F2 12 Tf 72 596 Td (Total ................................... 34,550.00) Tj ET",
		"BT /F1 11 Tf 72 560 Td (Start the week of Dec 8 if the PO lands by Friday.) Tj ET",
		"BT /F1 11 Tf 72 540 Td (Sign here:) Tj ET",
		"72 530 m 300 530 l S",
	}
	var content bytes.Buffer
	for _, l := range lines {
		content.WriteString(l + "\n")
	}
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", content.Len(), content.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	off := make([]int, len(objs))
	for i, o := range objs {
		off[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range off {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}
