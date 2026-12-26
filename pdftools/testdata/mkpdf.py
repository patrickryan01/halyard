objs=[]
def add(s): objs.append(s); return len(objs)
# 1 catalog 2 pages 3 page1 4 font 5 content 6 tf 7 cb 8 link 9 hl 10 sig 11 sigdict 12 page2 13 content2
cat=add("<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [6 0 R 7 0 R 10 0 R] /DA (/Helv 0 Tf 0 g) /DR << /Font << /Helv 4 0 R >> >> /SigFlags 3 >> >>")
pg=add("<< /Type /Pages /Kids [3 0 R 12 0 R] /Count 2 >>")
add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Rotate 90 /Contents 5 0 R /Resources << /Font << /F1 4 0 R /Helv 4 0 R >> >> /Annots [6 0 R 7 0 R 8 0 R 9 0 R 10 0 R] >>")
add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
c=b"BT /F1 18 Tf 72 700 Td (Fillable form with a signature) Tj ET 0 0.5 0 rg 72 600 200 40 re f"
add("<< /Length %d >>\nstream\n%s\nendstream"%(len(c),c.decode()))
add("<< /Type /Annot /Subtype /Widget /FT /Tx /T (name) /V (Jeff Example) /Rect [72 650 300 670] /F 4 /DA (/Helv 12 Tf 0 g) /P 3 0 R >>")
add("<< /Type /Annot /Subtype /Widget /FT /Btn /T (agree) /V /Yes /AS /Yes /Rect [72 620 90 638] /F 4 /P 3 0 R >>")
add("<< /Type /Annot /Subtype /Link /Rect [72 560 200 580] /Border [0 0 0] /A << /S /URI /URI (https://example.com/) >> >>")
add("<< /Type /Annot /Subtype /Highlight /Rect [72 700 250 720] /QuadPoints [72 720 250 720 72 700 250 700] /C [1 1 0] /Contents (Highlight note) /F 4 >>")
add("<< /Type /Annot /Subtype /Widget /FT /Sig /T (Signature1) /V 11 0 R /Rect [320 500 520 560] /F 4 /P 3 0 R >>")
add("<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /Contents <00112233445566778899> /ByteRange [0 0 0 0] /M (D:20261226120000Z) /Name (Signer) >>")
add("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /CropBox [20 20 575 822] /Contents 13 0 R /Resources << /Font << /F1 4 0 R >> >> >>")
c2=b"BT /F1 14 Tf 72 700 Td (Second page A4 with crop box) Tj ET"
add("<< /Length %d >>\nstream\n%s\nendstream"%(len(c2),c2.decode()))
out=b"%PDF-1.7\n"; offs=[]
for i,o in enumerate(objs,1):
    offs.append(len(out)); out+=b"%d 0 obj\n%s\nendobj\n"%(i,o.encode())
x=len(out); out+=b"xref\n0 %d\n0000000000 65535 f \n"%(len(objs)+1)
for o in offs: out+=b"%010d 00000 n \n"%o
out+=b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n"%(len(objs)+1,x)
open('form-signed.pdf','wb').write(out)
