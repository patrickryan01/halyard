#!/usr/bin/env python3
# Writes the small quote PDF the Windows proof opens through the PDF tool: mkpdf.py OUTFILE
import sys
lines = ["BT /F2 22 Tf 72 740 Td (Quote 4417, revision 2) Tj ET", "BT /F1 12 Tf 72 700 Td (Line 3 retrofit: drive, guarding and controls) Tj ET", "BT /F1 12 Tf 72 676 Td (Total ........ 34,550.00) Tj ET", "BT /F1 11 Tf 72 640 Td (Sign here:) Tj ET", "72 630 m 300 630 l S"]
content = "\n".join(lines) + "\n"
objs = ["<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R >> >> >>", "<< /Length %d >>\nstream\n%sendstream" % (len(content), content), "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>"]
b = "%PDF-1.4\n"; off = []
for i, o in enumerate(objs):
    off.append(len(b)); b += "%d 0 obj\n%s\nendobj\n" % (i + 1, o)
x = len(b)
b += "xref\n0 %d\n0000000000 65535 f \n" % (len(objs) + 1) + "".join("%010d 00000 n \n" % o for o in off) + "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objs) + 1, x)
open(sys.argv[1], "wb").write(b.encode("latin1"))
